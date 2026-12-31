package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// selfSigned writes a self-signed certificate for localhost and
// 127.0.0.1 with the given validity into the test folder.
func selfSigned(t *testing.T, from, to time.Time) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: from, NotAfter: to, DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "test.crt"), filepath.Join(dir, "test.key")
	os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	return certFile, keyFile
}

// Start guard: without HTTPS only on the own machine; there is no
// switch that bypasses it.
func TestStartGuard(t *testing.T) {
	now := time.Now()
	cert, key := selfSigned(t, now.Add(-time.Hour), now.Add(365*24*time.Hour))
	soon, soonKey := selfSigned(t, now.Add(-time.Hour), now.Add(10*24*time.Hour))
	old, oldKey := selfSigned(t, now.Add(-48*time.Hour), now.Add(-24*time.Hour))
	local, _ := ParseProxies("127.0.0.1,::1")
	for _, c := range []struct {
		name string
		cfg  NetConfig
		err  string // empty: start allowed
		note string
	}{
		{"lokal IPv4", NetConfig{Addr: "127.0.0.1:8080"}, "", ""},
		{"lokal IPv6", NetConfig{Addr: "[::1]:8080"}, "", ""},
		{"localhost", NetConfig{Addr: "localhost:8080"}, "", ""},
		{"Loopback-Netz", NetConfig{Addr: "127.0.0.2:8080"}, "", ""},
		{"alle Karten", NetConfig{Addr: ":8080"}, "nur auf dem eigenen Rechner", ""},
		{"0.0.0.0", NetConfig{Addr: "0.0.0.0:8080"}, "nur auf dem eigenen Rechner", ""},
		{"Netzadresse", NetConfig{Addr: "192.168.1.5:8080"}, "nur auf dem eigenen Rechner", ""},
		{"Rechnername", NetConfig{Addr: "landkarte.firma:8080"}, "nur auf dem eigenen Rechner", ""},
		{"ohne Port", NetConfig{Addr: "127.0.0.1"}, "Port", ""},
		{"HTTPS im Netz", NetConfig{Addr: ":8443", TLSCert: cert, TLSKey: key}, "", ""},
		{"nur Zertifikat", NetConfig{Addr: ":8443", TLSCert: cert}, "beides", ""},
		{"nur Schlüssel", NetConfig{Addr: ":8443", TLSKey: key}, "beides", ""},
		{"vertauscht", NetConfig{Addr: ":8443", TLSCert: key, TLSKey: cert}, "lässt sich nicht laden", ""},
		{"fehlt", NetConfig{Addr: ":8443", TLSCert: "gibt-es-nicht.crt", TLSKey: key}, "lässt sich nicht laden", ""},
		{"abgelaufen", NetConfig{Addr: ":8443", TLSCert: old, TLSKey: oldKey}, "abgelaufen", ""},
		{"läuft bald ab", NetConfig{Addr: ":8443", TLSCert: soon, TLSKey: soonKey}, "", "läuft am"},
		{"Webserver lokal", NetConfig{Addr: "127.0.0.1:8080", Proxies: local}, "", ""},
		{"Webserver, Programm im Netz", NetConfig{Addr: ":8080", Proxies: local}, "hinter einem Webserver", ""},
		{"Webserver anderer Rechner mit HTTPS", NetConfig{Addr: ":8443", TLSCert: cert, TLSKey: key, Proxies: local}, "", ""},
	} {
		notes, err := CheckStart(c.cfg, now)
		switch {
		case c.err == "" && err != nil:
			t.Errorf("%s: rejected: %v", c.name, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s: expected error with %q, got %v", c.name, c.err, err)
		case c.note != "" && (len(notes) != 1 || !strings.Contains(notes[0], c.note)):
			t.Errorf("%s: note %v", c.name, notes)
		}
	}
	// Start options and environment variables only in config.go: no other
	// program file reads the environment (testkit is for tests only), main.go
	// defines no option of its own, and there is no switch for running without
	// HTTPS on the network. The list of options itself is checked by
	// TestStartOptions in main_test.go.
	for _, f := range testkit.ProgramFiles(t) {
		src, _ := os.ReadFile(testkit.Path(t, f))
		for _, bad := range []string{"os.Getenv", "os.LookupEnv", "os.Environ", "syscall.Getenv"} {
			if strings.Contains(string(src), bad) && f != "config.go" && !strings.HasPrefix(f, "internal/testkit/") {
				t.Errorf("%s reads the environment (%s); only config.go may", f, bad)
			}
		}
		if f == "main.go" || f == "config.go" {
			for _, bad := range []string{"unsicher", "insecure", "flag.String(", "flag.Bool(", "flag.Parse("} {
				if strings.Contains(string(src), bad) {
					t.Errorf("%s contains %q", f, bad)
				}
			}
		}
	}
}

func TestBehindProxyList(t *testing.T) {
	ps, err := ParseProxies(" 127.0.0.1, ::1 ,10.0.0.0/24")
	if err != nil || len(ps) != 3 || ps[2].String() != "10.0.0.0/24" {
		t.Errorf("%v %v", ps, err)
	}
	for _, bad := range []string{"proxy.firma", "0.0.0.0/0", "::/0", "10.0.0.0/33", "1.2.3"} {
		if _, err := ParseProxies(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// Sender from X-Forwarded-For: only behind trusted web servers,
// read from the right; what the browser enters itself does not count.
func TestClientBehindProxy(t *testing.T) {
	ps, _ := ParseProxies("127.0.0.1,10.0.0.0/24")
	peer := netip.MustParseAddr("127.0.0.1")
	for _, c := range []struct {
		xff  []string
		want string
	}{
		{[]string{"203.0.113.9"}, "203.0.113.9"},
		{[]string{"1.2.3.4, 203.0.113.9"}, "203.0.113.9"},              // browser forges 1.2.3.4
		{[]string{"1.2.3.4", "203.0.113.9"}, "203.0.113.9"},            // as its own header line
		{[]string{"203.0.113.9, 10.0.0.7"}, "203.0.113.9"},             // two web servers in a row
		{[]string{"127.0.0.1, 10.0.0.5"}, "127.0.0.1"},                 // only web servers: the leftmost
		{[]string{"[2001:db8::1]:4711"}, "2001:db8::1"},                // with port
		{[]string{"::ffff:203.0.113.9"}, "203.0.113.9"},                // IPv4 in IPv6
		{[]string{"10.0.0.9, 198.51.100.1, 10.0.0.3"}, "198.51.100.1"}, // anything left of it does not count
	} {
		got, err := forwardedClient(c.xff, peer, ps)
		if err != nil || got.String() != c.want {
			t.Errorf("%v: %v %v, expected %s", c.xff, got, err, c.want)
		}
	}
	if _, err := forwardedClient([]string{"irgendwas"}, peer, ps); err == nil {
		t.Error("invalid entry accepted")
	}
}

// Behind the web server over HTTP: only the web server may connect, with
// X-Forwarded-For and X-Forwarded-Proto https; cookie __Host-session with
// Secure, HSTS; lockout and audit log by the real sender address.
func TestOperationBehindProxy(t *testing.T) {
	r := testkit.NewRepo(t)
	ps, _ := ParseProxies("127.0.0.1")
	sv := &Server{repo: r, proxies: ps}
	h := sv.Routes()
	testkit.TestUser(t, r, "max", model.RoleAdmin, testPassword)
	via := func(client string, proto string) func(*http.Request) {
		return func(req *http.Request) {
			req.RemoteAddr = "127.0.0.1:50000"
			if client != "" {
				req.Header.Set("X-Forwarded-For", client)
			}
			if proto != "" {
				req.Header.Set("X-Forwarded-Proto", proto)
			}
		}
	}
	login := func(client, pw string, prep func(*http.Request)) *httptest.ResponseRecorder {
		if prep == nil {
			prep = via(client, "https")
		}
		return call(h, "POST", "/api/auth/login", `{"username":"max","password":"`+pw+`"}`, prep)
	}
	// directly (not via the web server), without sender, without HTTPS: rejected
	if rec := call(h, "GET", "/", "", nil); rec.Code != 403 || !strings.Contains(rec.Body.String(), "nur über den Webserver") {
		t.Errorf("direct: %d %s", rec.Code, rec.Body.String())
	}
	if rec := login("", testPassword, via("", "https")); rec.Code != 400 || !strings.Contains(rec.Body.String(), "X-Forwarded-For") {
		t.Errorf("without X-Forwarded-For: %d %s", rec.Code, rec.Body.String())
	}
	if rec := login("", testPassword, via("203.0.113.9", "http")); rec.Code != 403 || !strings.Contains(rec.Body.String(), "HTTPS") {
		t.Errorf("web server without HTTPS: %d %s", rec.Code, rec.Body.String())
	}
	// correct: cookie for HTTPS, HSTS
	rec := login("203.0.113.9", testPassword, nil)
	cs := rec.Result().Cookies()
	if rec.Code != 200 || len(cs) != 1 || cs[0].Name != "__Host-session" || !cs[0].Secure || !cs[0].HttpOnly ||
		cs[0].Path != "/" || cs[0].Domain != "" {
		t.Fatalf("login via the web server: %d %+v", rec.Code, cs)
	}
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("no HSTS via the web server")
	}
	// Lockout: 5 failed attempts from machine A lock A, not B, even if A
	// poses as B
	for i := 0; i < 5; i++ {
		login("198.51.100.20", "falsch-falsch-falsch", via("203.0.113.9, 198.51.100.20", "https")) // A enters B itself
	}
	if rec := login("198.51.100.20", testPassword, nil); rec.Code != 429 {
		t.Errorf("A not locked: %d", rec.Code)
	}
	if rec := login("203.0.113.9", testPassword, nil); rec.Code != 200 {
		t.Errorf("B locked: %d %s", rec.Code, rec.Body.String())
	}
	testkit.View(t, r, func(tx store.Tx) error {
		au, _ := tx.Audit()
		var remotes []string
		for _, e := range au {
			remotes = append(remotes, e.Remote)
		}
		got := strings.Join(remotes, " ")
		if strings.Contains(got, "127.0.0.1") || !strings.Contains(got, "198.51.100.20") || !strings.Contains(got, "203.0.113.9") {
			t.Errorf("addresses in the audit log: %s", got)
		}
		return nil
	})
}

// Without HTTPS (local): cookie without Secure, no HSTS.
func TestNoHSTSWithoutHTTPS(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	testkit.TestUser(t, sv.repo, "max", model.RoleAdmin, testPassword)
	rec := call(sv.Routes(), "POST", "/api/auth/login", `{"username":"max","password":"`+testPassword+`"}`, nil)
	cs := rec.Result().Cookies()
	if rec.Code != 200 || cs[0].Name != "session" || cs[0].Secure || rec.Header().Get("Strict-Transport-Security") != "" {
		t.Errorf("local: %d %+v HSTS=%q", rec.Code, cs, rec.Header().Get("Strict-Transport-Security"))
	}
}

// Built-in HTTPS with a self-signed certificate: real TLS server with
// the settings from NewHTTPServer.
func TestBuiltInHTTPS(t *testing.T) {
	now := time.Now()
	certFile, keyFile := selfSigned(t, now.Add(-time.Hour), now.Add(24*time.Hour))
	cfg := NetConfig{Addr: "127.0.0.1:0", TLSCert: certFile, TLSKey: keyFile}
	if _, err := CheckStart(cfg, now); err != nil {
		t.Fatal(err)
	}
	sv := &Server{repo: testkit.NewRepo(t)}
	testkit.TestUser(t, sv.repo, "max", model.RoleAdmin, testPassword)
	srv := NewHTTPServer(cfg, sv.Routes())
	if srv.ReadHeaderTimeout != 10*time.Second || srv.ReadTimeout == 0 || srv.WriteTimeout == 0 || srv.IdleTimeout == 0 ||
		srv.MaxHeaderBytes != 64<<10 || srv.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Errorf("server settings: %+v", srv)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.ServeTLS(ln, certFile, keyFile)
	t.Cleanup(func() { srv.Close() })
	base := "https://" + ln.Addr().String()

	pool := x509.NewCertPool()
	pem, _ := os.ReadFile(certFile)
	pool.AppendCertsFromPEM(pem)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	res, err := client.Post(base+"/api/auth/login", "application/json",
		strings.NewReader(`{"username":"max","password":"`+testPassword+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	cs := res.Cookies()
	if res.StatusCode != 200 || len(cs) != 1 || cs[0].Name != "__Host-session" || !cs[0].Secure {
		t.Errorf("login via HTTPS: %d %+v", res.StatusCode, cs)
	}
	if res.Header.Get("Strict-Transport-Security") != "max-age=31536000" {
		t.Errorf("HSTS: %q", res.Header.Get("Strict-Transport-Security"))
	}
	// old TLS version is rejected
	old := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MaxVersion: tls.VersionTLS11}}}
	if res, err := old.Get(base + "/"); err == nil {
		res.Body.Close()
		t.Error("TLS 1.1 accepted")
	}
	// HTTP on the HTTPS port does not get through
	if res, err := http.Get("http://" + ln.Addr().String() + "/api/auth/status"); err == nil {
		if res.StatusCode == 200 {
			t.Error("unencrypted HTTP answered on the HTTPS port")
		}
		res.Body.Close()
	}
}
