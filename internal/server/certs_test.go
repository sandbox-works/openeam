package server

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/oplog"
)

// captureLog sends the operations log into a buffer for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	oplog.Setup(&b, "text")
	t.Cleanup(func() { oplog.Setup(os.Stderr, "text") })
	return &b
}

// putPair copies a certificate pair to the fixed place certFile, keyFile
// with the modification time at.
func putPair(t *testing.T, fromCert, fromKey, certFile, keyFile string, at time.Time) {
	t.Helper()
	for _, p := range [][2]string{{fromCert, certFile}, {fromKey, keyFile}} {
		b, err := os.ReadFile(p[0])
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p[1], b, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p[1], at, at)
	}
}

// TestCertReload: a changed pair is loaded at most once a minute; a faulty or
// expired new pair is discarded with an entry in the log and the old one
// stays; an unchanged faulty pair is not tried again.
func TestCertReload(t *testing.T) {
	logs := captureLog(t)
	now := time.Now()
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "landkarte.crt"), filepath.Join(dir, "landkarte.key")
	aCert, aKey := selfSigned(t, now.Add(-time.Hour), now.Add(10*24*time.Hour))
	bCert, bKey := selfSigned(t, now.Add(-time.Hour), now.Add(365*24*time.Hour))
	cCert, _ := selfSigned(t, now.Add(-time.Hour), now.Add(200*24*time.Hour))
	oldCert, oldKey := selfSigned(t, now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	putPair(t, aCert, aKey, certFile, keyFile, now.Add(-time.Hour))
	c, err := newCertReloader(certFile, keyFile, now)
	if err != nil {
		t.Fatal(err)
	}
	until := func() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.leaf.NotAfter }
	first := until()

	putPair(t, bCert, bKey, certFile, keyFile, now.Add(time.Second))
	c.reload(now.Add(30 * time.Second)) // within the minute: not looked at
	if !until().Equal(first) {
		t.Error("reloaded within the minute")
	}
	c.reload(now.Add(61 * time.Second))
	if until().Sub(now) < 300*24*time.Hour || !strings.Contains(logs.String(), "event=cert_reloaded") {
		t.Errorf("new pair not loaded: until %v, log %s", until(), logs)
	}
	second := until()

	// certificate and key do not match
	putPair(t, cCert, bKey, certFile, keyFile, now.Add(2*time.Minute))
	c.reload(now.Add(3 * time.Minute))
	if !until().Equal(second) || strings.Count(logs.String(), "event=cert_reload_failed") != 1 {
		t.Errorf("mismatched pair: until %v, log %s", until(), logs)
	}
	c.reload(now.Add(5 * time.Minute)) // files unchanged: no second attempt
	if strings.Count(logs.String(), "event=cert_reload_failed") != 1 {
		t.Error("unchanged faulty pair tried again")
	}
	// expired pair
	putPair(t, oldCert, oldKey, certFile, keyFile, now.Add(6*time.Minute))
	c.reload(now.Add(7 * time.Minute))
	if !until().Equal(second) || strings.Count(logs.String(), "event=cert_reload_failed") != 2 || !strings.Contains(logs.String(), "abgelaufen") {
		t.Errorf("expired pair: until %v, log %s", until(), logs)
	}
	if strings.Contains(logs.String(), "PRIVATE KEY") {
		t.Error("key in the log")
	}
}

// TestCertExpiryWarning: from 30 days before expiry a warning, after expiry
// an error, otherwise nothing.
func TestCertExpiryWarning(t *testing.T) {
	logs := captureLog(t)
	now := time.Now()
	cert, key := selfSigned(t, now.Add(-time.Hour), now.Add(10*24*time.Hour+time.Hour))
	c, err := newCertReloader(cert, key, now)
	if err != nil {
		t.Fatal(err)
	}
	c.warnExpiry(now.Add(-40 * 24 * time.Hour)) // 50 days left
	if logs.Len() != 0 {
		t.Errorf("warned 50 days before: %s", logs)
	}
	c.warnExpiry(now)
	if s := logs.String(); !strings.Contains(s, "event=cert_expiring") || !strings.Contains(s, "level=WARN") || !strings.Contains(s, "in 10 Tagen") || !strings.Contains(s, "n=10") {
		t.Errorf("10 days: %s", s)
	}
	logs.Reset()
	c.warnExpiry(now.Add(11 * 24 * time.Hour))
	if s := logs.String(); !strings.Contains(s, "event=cert_expired") || !strings.Contains(s, "level=ERROR") {
		t.Errorf("expired: %s", s)
	}
}

// TestCertReloadLive: a running HTTPS server hands out the new certificate
// to the next connection, without restart.
func TestCertReloadLive(t *testing.T) {
	captureLog(t)
	now := time.Now()
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "landkarte.crt"), filepath.Join(dir, "landkarte.key")
	aCert, aKey := selfSigned(t, now.Add(-time.Hour), now.Add(10*24*time.Hour))
	bCert, bKey := selfSigned(t, now.Add(-time.Hour), now.Add(365*24*time.Hour))
	putPair(t, aCert, aKey, certFile, keyFile, now.Add(-time.Hour))
	c, err := newCertReloader(certFile, keyFile, now)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewHTTPServer(NetConfig{Addr: "127.0.0.1:0"}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLSConfig.GetCertificate = c.getCertificate
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.ServeTLS(ln, "", "")
	t.Cleanup(func() { srv.Close() })
	served := func() time.Time {
		t.Helper()
		conn, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{InsecureSkipVerify: true}) // only the served certificate counts here
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		return conn.ConnectionState().PeerCertificates[0].NotAfter
	}
	leafOf := func(p string) *x509.Certificate {
		pair, _ := tls.LoadX509KeyPair(p, map[string]string{aCert: aKey, bCert: bKey}[p])
		l, _ := x509.ParseCertificate(pair.Certificate[0])
		return l
	}
	if !served().Equal(leafOf(aCert).NotAfter) {
		t.Fatal("first certificate not served")
	}
	putPair(t, bCert, bKey, certFile, keyFile, now)
	c.mu.Lock()
	c.checked = time.Time{} // as if a minute had passed
	c.mu.Unlock()
	if !served().Equal(leafOf(bCert).NotAfter) {
		t.Error("new certificate not served without restart")
	}
}

// TestServeTLSFaultyPair: Serve does not start with a pair it cannot load.
func TestServeTLSFaultyPair(t *testing.T) {
	cfg := NetConfig{Addr: "127.0.0.1:0", TLSCert: filepath.Join(t.TempDir(), "none.crt"), TLSKey: filepath.Join(t.TempDir(), "none.key")}
	srv := NewHTTPServer(cfg, http.NotFoundHandler())
	if err := Serve(t.Context(), srv, cfg, time.Second); err == nil {
		t.Error("started without certificate")
	}
}
