package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/lang"
)

// ---------------------------------------------------------------------------
// Operation in the network
//
// Three ways to start:
//   - locally without HTTPS: only on 127.0.0.1, ::1 or localhost;
//   - with its own HTTPS: -tls-cert and -tls-key, any address;
//   - behind a web server with HTTPS: -behind-proxy with the addresses of the
//     web server. Without its own HTTPS the program must then listen on a
//     loopback address; if the web server runs on another
//     machine, -tls-cert/-tls-key as well.
// There is no switch that bypasses the start guard.
//
// Sender address behind the web server: X-Forwarded-For counts only if the
// connection comes from one of the given web server addresses. It is read
// from the right; the first entry that is not a trusted web server
// is the sender. What a browser writes into the header itself is
// to the left of it and is never reached. Connections from other addresses
// are rejected.
// ---------------------------------------------------------------------------

// NetConfig holds the start options for operation.
type NetConfig struct {
	Addr    string
	TLSCert string
	TLSKey  string
	Proxies []netip.Prefix // trusted web servers (-behind-proxy)
}

// TLS reports whether the program serves HTTPS itself (-tls-cert given).
func (c NetConfig) TLS() bool { return c.TLSCert != "" }

// ParseProxies reads the list for -behind-proxy: IP addresses or networks
// (CIDR), comma-separated. Names and "all addresses" are not allowed.
func ParseProxies(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(part, "/") {
			var err error
			if p, err = netip.ParsePrefix(part); err != nil {
				return nil, lang.NewError("cli.proxy.not_net", "value", part)
			}
		} else {
			a, err := netip.ParseAddr(part)
			if err != nil {
				return nil, lang.NewError("cli.proxy.not_ip", "value", part)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		p = p.Masked()
		if p.Bits() == 0 {
			return nil, lang.NewError("cli.proxy.all", "value", part)
		}
		out = append(out, p)
	}
	return out, nil
}

// loopbackAddr reports whether the address listens only on the own machine.
// An empty host name (":8080") means all network interfaces, so no.
func loopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}

// CheckStart is the start guard: without HTTPS only on the own machine.
// Returns notes for the terminal (for example a certificate that
// expires soon).
func CheckStart(c NetConfig, now time.Time) ([]string, error) {
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, lang.NewError("cli.tls.both")
	}
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return nil, lang.NewError("cli.addr.invalid", "addr", c.Addr)
	}
	var notes []string
	if c.TLS() {
		pair, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey)
		if err != nil {
			return nil, lang.WrapError(err, "cli.tls.load")
		}
		cert, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return nil, lang.WrapError(err, "cli.tls.parse")
		}
		switch {
		case now.After(cert.NotAfter):
			return nil, lang.NewError("cli.tls.expired", "date", accounts.DayArg(cert.NotAfter))
		case now.Before(cert.NotBefore):
			return nil, lang.NewError("cli.tls.not_yet", "date", accounts.DayArg(cert.NotBefore))
		case cert.NotAfter.Sub(now) < 30*24*time.Hour:
			notes = append(notes, lang.Tr(lang.Default, "cli.tls.expiring", "date", accounts.DayArg(cert.NotAfter)))
		}
		return notes, nil
	}
	if !loopbackAddr(c.Addr) {
		if len(c.Proxies) > 0 {
			return nil, lang.NewError("cli.start.proxy_loopback", "addr", c.Addr)
		}
		return nil, lang.NewError("cli.start.loopback_only", "addr", c.Addr)
	}
	return notes, nil
}

// NewHTTPServer returns a server with time limits against hanging or slow
// connections, a limit for headers and at least TLS 1.2.
func NewHTTPServer(c NetConfig, h http.Handler) *http.Server {
	return &http.Server{Addr: c.Addr, Handler: h,
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute,
		WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 64 << 10,
		TLSConfig:      &tls.Config{MinVersion: tls.VersionTLS12},
		ErrorLog:       log.New(oplog.HTTPServer.Writer(), "", 0)}
}

// ShutdownGrace is the time running requests get to finish when the program
// stops: below the 10 seconds after which docker stop kills.
const ShutdownGrace = 8 * time.Second

// Serve runs the HTTP server until ctx ends (Ctrl+C or SIGTERM in main), then
// stops it cleanly: no new connections, running requests get up to grace to
// finish. Returns the error of the start (for example a port in use), nil
// after a clean stop, or context.DeadlineExceeded if requests were still
// running after grace; they are then cut off.
func Serve(ctx context.Context, srv *http.Server, c NetConfig, grace time.Duration) error {
	errc := make(chan error, 1)
	if c.TLS() { // certificate reloaded on change, expiry warned daily (certs.go)
		cr, err := newCertReloader(c.TLSCert, c.TLSKey, time.Now())
		if err != nil {
			return err
		}
		if srv.TLSConfig == nil {
			srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		srv.TLSConfig.GetCertificate = cr.getCertificate
		go cr.watch(ctx)
	}
	go func() {
		if c.TLS() {
			errc <- srv.ListenAndServeTLS("", "")
			return
		}
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := srv.Shutdown(sctx)
	if errors.Is(err, context.DeadlineExceeded) {
		srv.Close()
	}
	if serr := <-errc; !errors.Is(serr, http.ErrServerClosed) && err == nil {
		err = serr
	}
	return err
}

// ---------------------------------------------------------------------------
// Sender and HTTPS per request
// ---------------------------------------------------------------------------

type netInfo struct {
	client string // sender address for lockout and audit log
	secure bool   // browser speaks HTTPS (directly or via the web server)
}

type netCtxKey struct{}

func trusted(proxies []netip.Prefix, a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range proxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// parseHostAddr returns the IP address from "1.2.3.4", "1.2.3.4:5678", "[::1]:80" or "::1".
func parseHostAddr(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	a, err := netip.ParseAddr(strings.Trim(s, "[]"))
	return a.Unmap(), err == nil
}

// forwardedClient determines the sender from X-Forwarded-For and the
// peer of the connection (peer, a trusted web server).
// Read from the right, the first entry that is not a trusted
// web server is the sender.
func forwardedClient(xff []string, peer netip.Addr, proxies []netip.Prefix) (netip.Addr, error) {
	var chain []netip.Addr
	for _, line := range xff {
		for _, part := range strings.Split(line, ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			a, ok := parseHostAddr(part)
			if !ok {
				return netip.Addr{}, lang.NewError("err.net.forwarded_entry", "value", strings.TrimSpace(part))
			}
			chain = append(chain, a)
		}
	}
	chain = append(chain, peer)
	for i := len(chain) - 1; i > 0; i-- {
		if !trusted(proxies, chain[i]) {
			return chain[i], nil
		}
	}
	return chain[0], nil
}

// withNetwork determines sender and HTTPS of every request. With -behind-proxy
// it accepts only connections from the web servers that send X-Forwarded-For and
// X-Forwarded-Proto: https.
func (sv *Server) withNetwork(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := netInfo{secure: r.TLS != nil}
		peer, ok := parseHostAddr(r.RemoteAddr)
		info.client = r.RemoteAddr
		if ok {
			info.client = peer.String()
		}
		if len(sv.proxies) > 0 {
			lng := apiLang(r) // before login: Accept-Language only
			if !ok || !trusted(sv.proxies, peer) {
				http.Error(w, lang.Tr(lng, "err.net.proxy_only"), http.StatusForbidden)
				return
			}
			xff := r.Header.Values("X-Forwarded-For")
			if len(xff) == 0 {
				http.Error(w, lang.Tr(lng, "err.net.no_forwarded_for"), http.StatusBadRequest)
				return
			}
			client, err := forwardedClient(xff, peer, sv.proxies)
			if err != nil {
				http.Error(w, lang.ErrorText(lng, err), http.StatusBadRequest)
				return
			}
			protos := strings.Split(strings.Join(r.Header.Values("X-Forwarded-Proto"), ","), ",")
			if r.TLS == nil && !strings.EqualFold(strings.TrimSpace(protos[len(protos)-1]), "https") {
				http.Error(w, lang.Tr(lng, "err.net.https_needed"), http.StatusForbidden)
				return
			}
			info = netInfo{client: client.String(), secure: true}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), netCtxKey{}, info)))
	})
}

func requestNet(r *http.Request) (netInfo, bool) {
	info, ok := r.Context().Value(netCtxKey{}).(netInfo)
	return info, ok
}

// isSecure reports whether the connection to the browser uses HTTPS.
func isSecure(r *http.Request) bool {
	if info, ok := requestNet(r); ok {
		return info.secure
	}
	return r.TLS != nil
}
