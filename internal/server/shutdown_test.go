package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// freeAddr returns a free address on the own machine.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// serveSlow starts Serve with a handler that needs d per request and waits
// until the server accepts connections.
func serveSlow(t *testing.T, d, grace time.Duration) (addr string, cancel context.CancelFunc, done chan error) {
	t.Helper()
	addr = freeAddr(t)
	cfg := NetConfig{Addr: addr}
	srv := NewHTTPServer(cfg, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(d)
		io.WriteString(w, "fertig")
	}))
	ctx, cancel := context.WithCancel(context.Background())
	done = make(chan error, 1)
	go func() { done <- Serve(ctx, srv, cfg, grace) }()
	for i := 0; ; i++ {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			c.Close()
			break
		}
		if i > 100 {
			t.Fatal("server does not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return addr, cancel, done
}

// TestShutdownLetsRequestsFinish: a running request finishes after the stop
// signal; afterwards the server accepts no new connections.
func TestShutdownLetsRequestsFinish(t *testing.T) {
	addr, cancel, done := serveSlow(t, 300*time.Millisecond, 5*time.Second)
	res := make(chan string, 1)
	go func() {
		r, err := http.Get("http://" + addr + "/")
		if err != nil {
			res <- "error: " + err.Error()
			return
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		res <- string(b)
	}()
	time.Sleep(100 * time.Millisecond) // request is running
	cancel()
	if got := <-res; got != "fertig" {
		t.Errorf("running request: %q", got)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve does not return")
	}
	if c, err := net.Dial("tcp", addr); err == nil {
		c.Close()
		t.Error("server still accepts connections")
	}
}

// TestShutdownGraceLimit: a request that takes longer than the grace time is
// cut off; Serve returns context.DeadlineExceeded soon after the grace time.
func TestShutdownGraceLimit(t *testing.T) {
	addr, cancel, done := serveSlow(t, 5*time.Second, 200*time.Millisecond)
	go http.Get("http://" + addr + "/")
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Serve: %v, want DeadlineExceeded", err)
		}
		if d := time.Since(start); d > 2*time.Second {
			t.Errorf("stop took %v", d)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("Serve does not return after the grace time")
	}
}

// TestServeStartError: a port in use returns the error at once.
func TestServeStartError(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	cfg := NetConfig{Addr: l.Addr().String()}
	err = Serve(context.Background(), NewHTTPServer(cfg, http.NotFoundHandler()), cfg, time.Second)
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		t.Errorf("port in use: %v", err)
	}
}
