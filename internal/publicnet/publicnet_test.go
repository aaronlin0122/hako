package publicnet

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aaronlin0122/hako/internal/db"
	"github.com/aaronlin0122/hako/internal/secret"
	"golang.org/x/crypto/acme"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	certDir := t.TempDir()
	return newServiceIn(t, certDir), certDir
}

func newServiceIn(t *testing.T, certDir string) *Service {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	box, err := secret.OpenBox(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(t.Context(), conn, Options{CertDir: certDir, Box: box, Directory: "http://127.0.0.1:1/directory"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHostNames(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	for _, bad := range []string{"https://hako.example.com", "hako.example.com/x", "localhost", "a..b.com", "1.2.3.4", "host:443"} {
		if err := s.SetHost(ctx, bad); !errors.Is(err, ErrInvalidHost) {
			t.Errorf("SetHost(%q) = %v", bad, err)
		}
	}
	if err := s.SetHost(ctx, " Hako.Example.COM. "); err != nil {
		t.Fatal(err)
	}
	if s.Host() != "hako.example.com" {
		t.Fatalf("host = %q", s.Host())
	}
	if s.allowHost(ctx, "hako.example.com") != nil || s.allowHost(ctx, "other.example.com") == nil {
		t.Fatal("host policy should allow only the public name")
	}
	// The name is kept across restarts.
	again, err := New(ctx, s.db, Options{CertDir: t.TempDir()})
	if err != nil || again.Host() != "hako.example.com" {
		t.Fatalf("after restart: %q, %v", again.Host(), err)
	}
	if err := s.SetHost(ctx, ""); err != nil || s.Host() != "" {
		t.Fatalf("clearing: %q, %v", s.Host(), err)
	}
}

// TestServesCachedCertificate puts a certificate where autocert keeps it
// and checks that a TLS client asking for the public name gets it, and
// that the settings report when it expires.
func TestServesCachedCertificate(t *testing.T) {
	s, _ := newTestService(t)
	ctx := context.Background()
	const host = "hako.example.com"
	expires := time.Now().Add(60 * 24 * time.Hour).Truncate(time.Second)
	if err := s.manager.Cache.Put(ctx, host, testCert(t, host, expires)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHost(ctx, host); err != nil {
		t.Fatal(err)
	}

	st := s.Status(ctx)
	if !st.CertExpires.Equal(expires) || st.CertIssuer != "test CA" || st.CertOverdue {
		t.Fatalf("status = %+v", st)
	}

	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()
	go func() {
		srv := tls.Server(serverConn, s.TLSConfig())
		_ = srv.Handshake()
		srv.Close()
	}()
	c := tls.Client(clientConn, &tls.Config{ServerName: host, InsecureSkipVerify: true})
	if err := c.Handshake(); err != nil {
		t.Fatal(err)
	}
	if got := c.ConnectionState().PeerCertificates[0].NotAfter; !got.Equal(expires) {
		t.Fatalf("served certificate expires %v", got)
	}

	// A stranger asking for another name gets nothing, and it is not
	// reported as a certificate problem.
	serverConn, clientConn = net.Pipe()
	defer clientConn.Close()
	go func() {
		srv := tls.Server(serverConn, s.TLSConfig())
		_ = srv.Handshake()
		srv.Close()
	}()
	c = tls.Client(clientConn, &tls.Config{ServerName: "other.example.com", InsecureSkipVerify: true})
	if err := c.Handshake(); err == nil {
		t.Fatal("handshake for another name succeeded")
	}
	if st := s.Status(ctx); st.LastError != "" {
		t.Fatalf("stranger recorded as error: %q", st.LastError)
	}
}

// Certificates and keys an older hako kept as they were are sealed when it
// starts.
func TestSealsPlainCertificates(t *testing.T) {
	certDir := t.TempDir()
	const host = "hako.example.com"
	expires := time.Now().Add(60 * 24 * time.Hour).Truncate(time.Second)
	plain := testCert(t, host, expires)
	if err := os.WriteFile(filepath.Join(certDir, host), plain, 0o600); err != nil {
		t.Fatal(err)
	}
	s := newServiceIn(t, certDir)
	onDisk, err := os.ReadFile(filepath.Join(certDir, host))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(onDisk, []byte("PRIVATE KEY")) {
		t.Fatal("the key is still kept as it was")
	}
	if err := s.SetHost(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(t.Context()); !st.CertExpires.Equal(expires) {
		t.Fatalf("status = %+v", st)
	}
}

// A certificate this close to its end should have been renewed.
func TestCertOverdue(t *testing.T) {
	s, _ := newTestService(t)
	const host = "hako.example.com"
	if err := s.manager.Cache.Put(t.Context(), host, testCert(t, host, time.Now().Add(15*24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHost(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(t.Context()); !st.CertOverdue {
		t.Fatalf("status = %+v", st)
	}
}

// testCert is a self-signed certificate for host with its key, as autocert
// keeps one.
func testCert(t *testing.T, host string, notAfter time.Time) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: host},
		Issuer:       pkix.Name{CommonName: "test CA"},
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	parent := *tmpl
	parent.Subject = pkix.Name{CommonName: "test CA"}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, &parent, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
}

func TestProblems(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	_, err = net.Dial("tcp", addr)
	if got := connectProblem(err); got != "refused" {
		t.Errorf("closed port: %s (%v)", got, err)
	}
	if got := resolveProblem(&net.DNSError{IsNotFound: true}); got != "not_found" {
		t.Errorf("no such name: %s", got)
	}
	if got := certProblem(&acme.Error{ProblemType: "urn:ietf:params:acme:error:rateLimited"}); got != "rate_limited" {
		t.Errorf("rate limit: %s", got)
	}
	if got := certProblem(fmt.Errorf("x: %w", &acme.AuthorizationError{})); got != "unreachable" {
		t.Errorf("authorization: %s", got)
	}
	if got := certProblem(errors.New("other")); got != "failed" {
		t.Errorf("other: %s", got)
	}
}

// After a failure, neither visits nor Prefetch order again for failedWait,
// whatever case the name is in, and not after a restart either. A client
// that takes no ECDSA certificate asks for nothing. Success clears it.
func TestFailedCertificateWaits(t *testing.T) {
	s, _ := newTestService(t)
	const host = "hako.example.com"
	if err := s.SetHost(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for s.Status(t.Context()).LastError == "" {
		if time.Now().After(deadline) {
			t.Fatal("Prefetch did not fail")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ecdsaHello := &tls.ClientHelloInfo{ServerName: "HAKO.Example.com.", SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256},
		SupportedCurves: []tls.CurveID{tls.CurveP256}, CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
		SupportedVersions: []uint16{tls.VersionTLS12}}
	at := s.Status(t.Context()).LastErrorAt
	time.Sleep(5 * time.Millisecond)
	if _, err := s.certificate(ecdsaHello); err == nil || !s.Status(t.Context()).LastErrorAt.Equal(at) {
		t.Errorf("a visit asked again: %v", err)
	}
	rsaHello := &tls.ClientHelloInfo{ServerName: host, SignatureSchemes: []tls.SignatureScheme{tls.PKCS1WithSHA256},
		CipherSuites: []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256}, SupportedVersions: []uint16{tls.VersionTLS12}}
	if _, err := s.certificate(rsaHello); err == nil || !s.Status(t.Context()).LastErrorAt.Equal(at) {
		t.Errorf("an RSA-only client asked: %v", err)
	}
	s.Prefetch()
	if !s.Status(t.Context()).LastErrorAt.Equal(at) {
		t.Error("Prefetch asked again")
	}
	if err := s.SetHost(t.Context(), host); err != nil || !s.Status(t.Context()).LastErrorAt.Equal(at) {
		t.Errorf("saving the same name asked again: %v", err)
	}

	again, err := New(t.Context(), s.db, Options{CertDir: t.TempDir(), Box: nil, Directory: "http://127.0.0.1:1/directory"})
	if err != nil {
		t.Fatal(err)
	}
	if st := again.Status(t.Context()); st.LastError != s.Status(t.Context()).LastError || !st.LastErrorAt.Equal(at.Truncate(time.Second)) {
		t.Fatalf("after restart: %+v", st)
	}
	if _, err := again.certificate(ecdsaHello); err == nil || !again.Status(t.Context()).LastErrorAt.Equal(at.Truncate(time.Second)) {
		t.Errorf("a visit after restart asked again: %v", err)
	}

	s.record(nil)
	if st := s.Status(t.Context()); st.LastError != "" {
		t.Errorf("the failure was kept: %+v", st)
	}
	if fresh, err := New(t.Context(), s.db, Options{CertDir: t.TempDir()}); err != nil || fresh.Status(t.Context()).LastError != "" {
		t.Errorf("the failure was kept across a restart: %v", err)
	}
}

// Let's Encrypt's challenge connections, which anyone can send, are no
// certificate problem: one for the public name with no challenge waiting
// neither shows as a failure nor turns visitors away.
func TestChallengeHelloNotAFailure(t *testing.T) {
	s, _ := newTestService(t)
	const host = "hako.example.com"
	if err := s.manager.Cache.Put(t.Context(), host, testCert(t, host, time.Now().Add(60*24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHost(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	probe := &tls.ClientHelloInfo{ServerName: host, SupportedProtos: []string{acme.ALPNProto},
		SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256}, SupportedCurves: []tls.CurveID{tls.CurveP256},
		CipherSuites: []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256}, SupportedVersions: []uint16{tls.VersionTLS12}}
	if _, err := s.certificate(probe); err == nil {
		t.Fatal("a challenge with none waiting was answered")
	}
	visit := *probe
	visit.SupportedProtos = []string{"h2"}
	if _, err := s.certificate(&visit); err != nil {
		t.Fatalf("a visit after the probe: %v", err)
	}
	if st := s.Status(t.Context()); st.LastError != "" {
		t.Errorf("the probe showed as a failure: %+v", st)
	}
}
