package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"os"
	"sync"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/lang"
)

// Certificate without restart: the program reloads certificate and key when
// the files have changed, looking at most once a minute; a faulty new pair is
// discarded with an entry in the log and the old one stays. Once a day, and
// right at the start, a warning from 30 days before expiry.

const (
	certCheckEvery = time.Minute         // look at the files at most this often
	certWarnBefore = 30 * 24 * time.Hour // warn from this long before expiry
	certWarnEvery  = 24 * time.Hour
)

// fileStamp tells whether a file has changed.
type fileStamp struct {
	mod  time.Time
	size int64
}

func stampOf(p string) fileStamp {
	fi, err := os.Stat(p)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{fi.ModTime(), fi.Size()}
}

// certReloader holds the certificate in use and reloads it on change.
type certReloader struct {
	certFile, keyFile string

	mu      sync.Mutex
	cert    *tls.Certificate
	leaf    *x509.Certificate
	stamps  [2]fileStamp // of both files at the last load or attempt
	checked time.Time    // last look at the files
}

// loadPair reads and checks a pair: it must load, match and be valid at now.
func loadPair(certFile, keyFile string, now time.Time) (*tls.Certificate, *x509.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, nil, lang.WrapError(err, "cli.tls.load")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, nil, lang.WrapError(err, "cli.tls.parse")
	}
	switch {
	case now.After(leaf.NotAfter):
		return nil, nil, lang.NewError("cli.tls.expired", "date", accounts.DayArg(leaf.NotAfter))
	case now.Before(leaf.NotBefore):
		return nil, nil, lang.NewError("cli.tls.not_yet", "date", accounts.DayArg(leaf.NotBefore))
	}
	pair.Leaf = leaf
	return &pair, leaf, nil
}

// newCertReloader loads the pair once (the start guard has checked it).
func newCertReloader(certFile, keyFile string, now time.Time) (*certReloader, error) {
	c := &certReloader{certFile: certFile, keyFile: keyFile, checked: now}
	c.stamps = [2]fileStamp{stampOf(certFile), stampOf(keyFile)}
	cert, leaf, err := loadPair(certFile, keyFile, now)
	if err != nil {
		return nil, err
	}
	c.cert, c.leaf = cert, leaf
	return c, nil
}

// reload looks at the files if the last look is a minute ago; a changed and
// valid pair replaces the one in use, a faulty one is logged and discarded.
func (c *certReloader) reload(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.Sub(c.checked) < certCheckEvery {
		return
	}
	c.checked = now
	st := [2]fileStamp{stampOf(c.certFile), stampOf(c.keyFile)}
	if st == c.stamps {
		return
	}
	c.stamps = st // a faulty pair is tried again only after the next change
	cert, leaf, err := loadPair(c.certFile, c.keyFile, now)
	if err != nil {
		oplog.CertReloadFailed.Log("file", c.certFile, "error", err, "until", accounts.DayArg(c.leaf.NotAfter))
		return
	}
	c.cert, c.leaf = cert, leaf
	oplog.CertReloaded.Log("file", c.certFile, "until", accounts.DayArg(leaf.NotAfter))
}

// getCertificate is tls.Config.GetCertificate: the pair in use, reloaded
// first if the files changed.
func (c *certReloader) getCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.reload(time.Now())
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cert, nil
}

// warnExpiry logs a warning when the certificate in use expires within 30
// days, an error when it has expired.
func (c *certReloader) warnExpiry(now time.Time) {
	c.mu.Lock()
	leaf := c.leaf
	c.mu.Unlock()
	date := accounts.DayArg(leaf.NotAfter)
	switch left := leaf.NotAfter.Sub(now); {
	case left <= 0:
		oplog.CertExpired.Log("file", c.certFile, "date", date)
	case left < certWarnBefore:
		oplog.CertExpiring.Log("file", c.certFile, "date", date, "n", int(left.Hours()/24))
	}
}

// watch looks once a day: reload if changed, then warn about expiry.
func (c *certReloader) watch(ctx context.Context) {
	check := func() {
		now := time.Now()
		c.reload(now)
		c.warnExpiry(now)
	}
	check()
	t := time.NewTicker(certWarnEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			check()
		}
	}
}
