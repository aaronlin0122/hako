// Package publicnet is how friends reach hako from the internet: the public
// host name (the router's DDNS name), its Let's Encrypt certificate and a
// check that the name leads here.
//
// The router forwards TCP 443 to this computer. Certificates are obtained
// with the TLS-ALPN-01 challenge on that same port, so port 80 stays closed.
package publicnet

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/secret"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
	"golang.org/x/net/idna"
)

const (
	hostSetting = "public_host"
	// failedSetting is the last failed order: "<unix time> <certProblem>".
	failedSetting = "public_cert_failed"
)

// ErrInvalidHost means the name is not a plain DNS host name.
var ErrInvalidHost = apperr.New(apperr.Invalid, "invalid_host")

// hostRe accepts DNS names with at least one dot, like "hako.asuscomm.com".
var hostRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// Service keeps the public host name and its certificate.
type Service struct {
	db      *sql.DB
	manager *autocert.Manager

	mu        sync.Mutex
	host      string
	lastErr   string
	lastErrAt time.Time
	// failed is set when getting the certificate failed, until it is got:
	// visits then wait failedWait before asking again.
	failed    error
	listenErr *apperr.Error
}

// failedWait is how long after a failure to get the certificate a visit
// leaves it be: each try is an order from Let's Encrypt, which refuses a
// name after five failed in an hour, and strangers can visit at will.
const failedWait = 15 * time.Minute

// ecdsaOnly stands for the certificates hako serves, to ask a client
// whether it takes one: Let's Encrypt would issue a second, RSA one for a
// client that does not, which every browser of the last decade does.
var ecdsaOnly = func() *tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}()

// Options configure New.
type Options struct {
	// CertDir is where certificates and their keys are kept, sealed with
	// Box.
	CertDir string
	Box     *secret.Box
	// Directory is the ACME server; "" means Let's Encrypt.
	Directory string
}

// New returns a Service, reading the public name from the settings.
func New(ctx context.Context, db *sql.DB, opts Options) (*Service, error) {
	s := &Service{db: db}
	cache := sealedCache{dir: autocert.DirCache(opts.CertDir), box: opts.Box}
	if err := cache.sealPlain(ctx); err != nil {
		return nil, err
	}
	s.manager = &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      cache,
		HostPolicy: s.allowHost,
	}
	if opts.Directory != "" {
		s.manager.Client = &acme.Client{DirectoryURL: opts.Directory}
	}
	err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, hostSetting).Scan(&s.host)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err := s.loadFailure(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// Host is the public host name, or "" while none is set.
func (s *Service) Host() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.host
}

// SetHost changes the public host name; "" turns the public address off.
// A certificate for a new name is requested in the background; saving the
// same name again changes nothing.
func (s *Service) SetHost(ctx context.Context, host string) error {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host != "" && !hostRe.MatchString(host) {
		return ErrInvalidHost
	}
	if host == s.Host() {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, hostSetting, host); err != nil {
		return err
	}
	s.mu.Lock()
	s.host, s.lastErr, s.lastErrAt, s.failed = host, "", time.Time{}, nil
	s.saveFailure(ctx)
	s.mu.Unlock()
	if host != "" {
		go s.Prefetch()
	}
	return nil
}

func (s *Service) allowHost(_ context.Context, host string) error {
	if h := s.Host(); h == "" || canonical(host) != h {
		return fmt.Errorf("host %q is not hako's public name", host)
	}
	return nil
}

// TLSConfig serves the public name's certificate and answers Let's
// Encrypt's TLS-ALPN challenges.
func (s *Service) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1", acme.ALPNProto},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			return s.certificate(hello)
		},
	}
}

// takesECDSA reports whether the client would take hako's certificate,
// whatever its name: ecdsaOnly is made out to none.
func takesECDSA(hello *tls.ClientHelloInfo) bool {
	anyName := *hello
	anyName.ServerName = ""
	return anyName.SupportsCertificate(ecdsaOnly) == nil
}

// challenge reports whether hello is Let's Encrypt checking a TLS-ALPN
// challenge: autocert answers it from the challenge it set up, and anyone
// can send one, so it says nothing about the certificate.
func challenge(hello *tls.ClientHelloInfo) bool {
	return len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == acme.ALPNProto
}

// canonical is a server name as autocert reads it: "HAKO.example.com." and
// "hako.example.com" are one name.
func canonical(name string) string {
	ascii, err := idna.Lookup.ToASCII(strings.TrimSuffix(name, "."))
	if err != nil {
		return ""
	}
	return strings.ToLower(ascii)
}

// certificate gets the certificate for hello. After a failed order for the
// public name, neither a visit nor Prefetch orders again for failedWait.
func (s *Service) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	// Strangers scanning the address with other names, or none, are not a
	// certificate problem; autocert refuses them itself.
	host := s.Host()
	if challenge(hello) || host == "" || canonical(hello.ServerName) != host {
		return s.manager.GetCertificate(hello)
	}
	if !takesECDSA(hello) {
		return nil, errors.New("publicnet: the client takes no ECDSA certificate")
	}
	if err := s.waiting(); err != nil {
		return nil, err
	}
	cert, err := s.manager.GetCertificate(hello)
	s.record(err)
	return cert, err
}

// waiting returns the last failure while it is under failedWait old.
func (s *Service) waiting() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed != nil && time.Since(s.lastErrAt) < failedWait {
		return s.failed
	}
	return nil
}

// record keeps how getting the public name's certificate went, across
// restarts too: a service restarting after a failure does not order again
// at once.
func (s *Service) record(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err == nil {
		if s.failed != nil {
			s.lastErr, s.lastErrAt, s.failed = "", time.Time{}, nil
			s.saveFailure(ctx)
		}
		return
	}
	s.lastErr, s.lastErrAt, s.failed = certProblem(err), time.Now(), err
	s.saveFailure(ctx)
}

// saveFailure stores the last failure, or its absence; s.mu is held.
func (s *Service) saveFailure(ctx context.Context) {
	var err error
	if s.failed == nil {
		_, err = s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, failedSetting)
	} else {
		_, err = s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
			failedSetting, fmt.Sprintf("%d %s", s.lastErrAt.Unix(), s.lastErr))
	}
	if err != nil {
		slog.Warn("certificate failure not saved", "err", err)
	}
}

// loadFailure reads the failure saveFailure stored.
func (s *Service) loadFailure(ctx context.Context) error {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, failedSetting).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	at, problem, _ := strings.Cut(v, " ")
	unix, err := strconv.ParseInt(at, 10, 64)
	if err != nil || problem == "" {
		return nil
	}
	s.lastErr, s.lastErrAt = problem, time.Unix(unix, 0)
	s.failed = fmt.Errorf("publicnet: getting the certificate failed: %s", problem)
	return nil
}

// Prefetch obtains the certificate now rather than on the first visit, so
// a problem shows in the settings at once and autocert starts renewing a
// certificate it has. It asks for the ECDSA certificate that browsers use.
func (s *Service) Prefetch() {
	host := s.Host()
	if host == "" {
		return
	}
	_, _ = s.certificate(&tls.ClientHelloInfo{
		ServerName:        host,
		SignatureSchemes:  []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
		SupportedCurves:   []tls.CurveID{tls.CurveP256},
		CipherSuites:      []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
		SupportedVersions: []uint16{tls.VersionTLS13, tls.VersionTLS12},
	})
}

// Why the HTTPS port is not open.
var (
	ErrHTTPSOff        = apperr.New(apperr.Unavailable, "https_off")
	ErrPortUnavailable = apperr.New(apperr.Unavailable, "https_port_unavailable")
)

// SetListenError records why the HTTPS port could not be opened; nil means
// it is open.
func (s *Service) SetListenError(err *apperr.Error) {
	s.mu.Lock()
	s.listenErr = err
	s.mu.Unlock()
}

// overdue is how long before its end a certificate still not renewed is
// overdue: renewal starts 30 days before and is tried about every hour,
// so five days of tries have failed.
const overdue = 25 * 24 * time.Hour

// Status is what the settings page shows about the public address.
type Status struct {
	Host string
	// ListenError says why port 443 is not open; nil when it is.
	ListenError *apperr.Error
	// CertExpires is when the certificate in use ends; zero without one.
	CertExpires time.Time
	CertIssuer  string
	// CertOverdue: the certificate should have been renewed by now. Renewal
	// starts 30 days before it ends and retries on its own, quietly; this is
	// the sign that it keeps failing.
	CertOverdue bool
	// LastError is why the latest attempt to get a certificate failed, as
	// certProblem names it; "" when none did.
	LastError   string
	LastErrorAt time.Time
}

// Status reports the public address and its certificate.
func (s *Service) Status(ctx context.Context) Status {
	s.mu.Lock()
	st := Status{Host: s.host, ListenError: s.listenErr, LastError: s.lastErr, LastErrorAt: s.lastErrAt}
	s.mu.Unlock()
	if st.Host == "" {
		return st
	}
	if leaf := s.cachedLeaf(ctx, st.Host); leaf != nil {
		st.CertExpires, st.CertIssuer = leaf.NotAfter, leaf.Issuer.CommonName
		st.CertOverdue = time.Until(leaf.NotAfter) < overdue
	}
	return st
}

// cachedLeaf reads the certificate autocert keeps for host, preferring the
// ECDSA one browsers use.
func (s *Service) cachedLeaf(ctx context.Context, host string) *x509.Certificate {
	for _, name := range []string{host, host + "+rsa"} {
		data, err := s.manager.Cache.Get(ctx, name)
		if err != nil {
			continue
		}
		for len(data) > 0 {
			var block *pem.Block
			block, data = pem.Decode(data)
			if block == nil {
				break
			}
			if block.Type != "CERTIFICATE" {
				continue
			}
			if leaf, err := x509.ParseCertificate(block.Bytes); err == nil {
				return leaf
			}
			break
		}
	}
	return nil
}

// Check is what a connection test found.
type Check struct {
	// Addresses are what the host name resolves to.
	Addresses []string
	// ResolveError says why the name did not resolve.
	ResolveError string
	// Reached is true when a TLS connection to the name succeeded with a
	// valid certificate.
	Reached      bool
	ConnectError string
}

// Test resolves the public name and opens a TLS connection to it from this
// computer. Some routers cannot connect from inside the home to their own
// public address, so a failed connection does not prove that friends cannot
// reach it.
func (s *Service) Test(ctx context.Context) Check {
	var c Check
	host := s.Host()
	if host == "" {
		return c
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		c.ResolveError = resolveProblem(err)
		return c
	}
	c.Addresses = addrs
	d := tls.Dialer{Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, "443"))
	if err != nil {
		c.ConnectError = connectProblem(err)
		return c
	}
	conn.Close()
	c.Reached = true
	return c
}

// certProblem names why a certificate could not be had: rate_limited (Let's
// Encrypt allows only so many tries), unreachable (it could not reach this
// computer on port 443 by the name), timeout, or failed.
func certProblem(err error) string {
	var authz *acme.AuthorizationError
	if errors.As(err, &authz) {
		return "unreachable"
	}
	var ae *acme.Error
	if errors.As(err, &ae) {
		switch {
		case strings.HasSuffix(ae.ProblemType, ":rateLimited"):
			return "rate_limited"
		case strings.HasSuffix(ae.ProblemType, ":connection"), strings.HasSuffix(ae.ProblemType, ":unauthorized"),
			strings.HasSuffix(ae.ProblemType, ":dns"), strings.HasSuffix(ae.ProblemType, ":tls"):
			return "unreachable"
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return "timeout"
	}
	return "failed"
}

// resolveProblem names why a host name did not resolve: not_found, timeout,
// or failed.
func resolveProblem(err error) string {
	var dns *net.DNSError
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		return "not_found"
	case errors.As(err, &dns) && dns.IsTimeout, errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	return "failed"
}

// wsaeConnRefused is Windows' "connection refused", which syscall.ECONNREFUSED
// does not match there.
const wsaeConnRefused = syscall.Errno(10061)

// connectProblem names why an HTTPS connection failed: refused (nothing
// listens there), timeout, certificate (it is not valid for the name), or
// failed.
func connectProblem(err error) string {
	var cert *tls.CertificateVerificationError
	var timeout interface{ Timeout() bool }
	switch {
	case errors.As(err, &cert):
		return "certificate"
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, wsaeConnRefused):
		return "refused"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return "timeout"
	}
	return "failed"
}
