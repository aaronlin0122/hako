// Package publicnet is how friends reach hako from the internet: the public
// host name (the router's DDNS name), its Let's Encrypt certificate and a
// check that the name leads here.
//
// The router forwards TCP 443 to this computer. Certificates are obtained
// with the TLS-ALPN-01 challenge on that same port, so port 80 stays closed.
package publicnet

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/secret"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

const hostSetting = "public_host"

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
	listenErr *apperr.Error
}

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
	return s, nil
}

// Host is the public host name, or "" while none is set.
func (s *Service) Host() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.host
}

// SetHost changes the public host name; "" turns the public address off.
// A certificate for a new name is requested in the background.
func (s *Service) SetHost(ctx context.Context, host string) error {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host != "" && !hostRe.MatchString(host) {
		return ErrInvalidHost
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, hostSetting, host); err != nil {
		return err
	}
	s.mu.Lock()
	s.host, s.lastErr, s.lastErrAt = host, "", time.Time{}
	s.mu.Unlock()
	if host != "" {
		go s.Prefetch()
	}
	return nil
}

func (s *Service) allowHost(_ context.Context, host string) error {
	if h := s.Host(); h == "" || host != h {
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
			cert, err := s.manager.GetCertificate(hello)
			// Strangers scanning the address with other names, or none,
			// are not a certificate problem.
			if err != nil && hello.ServerName != "" && hello.ServerName == s.Host() {
				s.mu.Lock()
				s.lastErr, s.lastErrAt = certProblem(err), time.Now()
				s.mu.Unlock()
			}
			return cert, err
		},
	}
}

// Prefetch obtains the certificate now rather than on the first visit, so
// a problem shows in the settings at once. It asks for the ECDSA certificate
// that browsers use.
func (s *Service) Prefetch() {
	host := s.Host()
	if host == "" {
		return
	}
	_, _ = s.TLSConfig().GetCertificate(&tls.ClientHelloInfo{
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
// overdue: ten days of renewal tries have failed.
const overdue = 20 * 24 * time.Hour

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
