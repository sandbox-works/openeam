// Package main starts OpenEAM (start options, start guard,
// emergency access, assembly); it is the top layer, above server. The server with all
// endpoints is in package server (internal/server/); here only what belongs to the start.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // time zones without an operating system, so that TZ works in the container

	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/server"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// startText returns a text for the terminal at start, always German (like cli in the
// server; at start there is no account and no browser yet).
func startText(key string, kv ...any) string { return lang.Tr(lang.Default, key, kv...) }

// dataDirName is the data folder next to the program.
const dataDirName = "data"

// defaultBase: by default the data lies next to the program, so that it
// does not matter from which folder it is started. With "go run" (temporary
// program directory) the current folder is used.
func defaultBase() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if !strings.Contains(dir, "go-build") && !strings.HasPrefix(dir, os.TempDir()) {
			return dir
		}
	}
	return "."
}

// dataPathIn returns the database in base when -data is not given:
// data/openeam.db. It creates nothing.
func dataPathIn(base string) string {
	return filepath.Join(base, dataDirName, store.DBFileName)
}

// version is the program version, set at build time for a release: go build
// -ldflags "-X main.version=0.9.0". Empty for every other build.
var version string

// versionOf returns the version to show: the one set at build time, otherwise
// "dev+" and the first 7 characters of the Git revision embedded by go build,
// with "-dirty" for uncommitted changes, otherwise "dev".
func versionOf(set string, info *debug.BuildInfo, ok bool) string {
	if set != "" {
		return set
	}
	if !ok || info == nil {
		return "dev"
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if dirty {
		rev += "-dirty"
	}
	return "dev+" + rev
}

// programVersion returns the version of this program (versionOf with the build info).
func programVersion() string {
	info, ok := debug.ReadBuildInfo()
	return versionOf(version, info, ok)
}

// langDirName is the folder for additional language files next to the
// database.
const langDirName = "languages"

func main() {
	cfg, err := parseConfig(os.Args[1:], environ(), os.Stdout)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, startText("cli.start_aborted", "error", err))
		}
		os.Exit(2)
	}
	if cfg.help {
		return
	}
	if err := checkOneJob(cfg); err != nil { // before -version and -health, which answer at once
		fmt.Fprintln(os.Stderr, startText("cli.start_aborted", "error", err))
		os.Exit(2)
	}
	if cfg.version {
		fmt.Println(startText("cli.version", "subtitle", startText("ui.label.subtitle"), "version", programVersion(), "schema", store.LatestSchema()))
		return
	}
	if cfg.health {
		os.Exit(runHealth(cfg, os.Stdout, os.Stderr))
	}
	// Serving, every line is an event in the operations log; jobs and
	// emergency access answer plainly in the terminal.
	o := output{serving: !cfg.backup && cfg.restore == "" && cfg.resetPassword == "" && cfg.unlock == ""}
	if o.serving {
		oplog.Setup(os.Stderr, cfg.logFormat)
	}
	proxies, err := server.ParseProxies(cfg.proxy)
	if err != nil {
		o.exit(2, oplog.Failed, err)
	}
	addr, resetPw, unlock := &cfg.addr, &cfg.resetPassword, &cfg.unlock
	data := &cfg.data
	netCfg := server.NetConfig{Addr: cfg.addr, TLSCert: cfg.tlsCert, TLSKey: cfg.tlsKey, Proxies: proxies}
	if *data == "" {
		base := defaultBase()
		if abs, err := filepath.Abs(base); err == nil {
			base = abs
		}
		*data = dataPathIn(base)
	}
	if abs, err := filepath.Abs(*data); err == nil {
		*data = abs
	}
	if cfg.tenantJob() || cfg.template != "" || cfg.user != "" || cfg.role != "" { // multi-tenant mode
		os.Exit(runTenantJob(cfg, *data, os.Stdout, os.Stderr))
	}
	if err := checkMode(cfg, *data); err != nil {
		o.exit(2, oplog.StartFailed, err)
	}
	if cfg.backup || cfg.restore != "" { // jobs on the file; never upgrade it
		if cfg.multiTenant { // one file is not the whole installation
			o.exit(2, oplog.StartFailed, errors.New(startText("cli.tenant.backup_whole_folder", "dir", filepath.Dir(*data))))
		}
		os.Exit(runBackupJob(cfg, *data))
	}
	isEmergency := *resetPw != "" || *unlock != ""
	if !isEmergency { // start guard before opening the data; a certificate that
		// expires soon is reported by the daily check at the start (cert_expiring)
		if _, err = server.CheckStart(netCfg, time.Now()); err != nil {
			o.exit(2, oplog.StartFailed, err)
		}
	}
	for _, l := range lang.LoadDir(filepath.Join(filepath.Dir(*data), langDirName)) {
		o.say(oplog.LanguageFile, "text", l)
	}
	if isEmergency { // only while the program is stopped
		os.Exit(runEmergency(cfg, *data, os.Stdout, os.Stderr))
	}
	running, err := store.LockRunning(*data) // held while serving, so that -restore waits
	if err != nil {
		o.exit(1, oplog.StartFailed, err)
	}
	repo, err := openData(cfg, *data)
	if err != nil {
		o.exit(1, oplog.Failed, err)
	}
	if p, from, to := repo.MigrationBackup(); p != "" {
		o.say(oplog.Migration, "from", from, "to", to, "path", p)
	}
	sv := server.NewServer(repo, proxies)
	var pool *store.TenantFiles
	if cfg.multiTenant {
		pool = store.NewTenantFiles(filepath.Dir(*data), tenantPoolSize, store.OpenTenantRepo, server.TenantMirror(repo))
		sv = server.NewMultiServer(repo, pool, proxies)
		if err := sv.PrepareTenants(); err != nil { // archived and deleted tenants stay closed
			o.exit(1, oplog.Failed, err)
		}
	}
	sv.Version = programVersion()
	code, err := sv.PrepareSetup()
	if err != nil {
		o.exit(1, oplog.Failed, err)
	}
	scheme := "http"
	if netCfg.TLS() {
		scheme = "https"
	}
	schema, _ := repo.SchemaVersion()
	if showWelcome(cfg, isTerminal(os.Stderr)) {
		fmt.Fprint(os.Stderr, welcome(sv.Version, scheme+"://"+*addr, code, *data))
	}
	oplog.Start.Log("version", sv.Version, "schema", schema, "url", scheme+"://"+*addr, "data", *data)
	if len(proxies) > 0 {
		oplog.BehindProxy.Log("proxies", cfg.proxy)
	}
	if cfg.multiTenant {
		oplog.MultiTenant.Log("dir", tenantsDir(*data), "open", tenantPoolSize)
	}
	oplog.Settings.Log("list", strings.Join(cfg.sources, startText("fmt.join.groups")))
	if code != "" {
		oplog.SetupCode.Log("code", code) // the one secret in the log: valid only for this run
	}
	sv.WatchTokenExpiry()
	sv.WatchBackups(cfg.backupKeep)
	srv := server.NewHTTPServer(netCfg, sv.Routes())
	// Ctrl+C and SIGTERM (docker stop) end the program cleanly.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go sv.WatchUploads(ctx) // removes expired uploads until the end
	if pool != nil {
		go pool.WatchIdle(ctx, store.IdleAfter, store.IdleEvery) // closes tenant files nobody uses
	}
	served := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			oplog.Stopping.Log("seconds", int(server.ShutdownGrace.Seconds()))
			stop() // a second Ctrl+C ends the program at once
		case <-served: // start failed, no signal
		}
	}()
	err = server.Serve(ctx, srv, netCfg, server.ShutdownGrace)
	close(served)
	// No file opens any more; running transactions get store.CloseGrace,
	// tenant files and central file together, so that with ShutdownGrace the
	// end stays below the 10 seconds of docker stop.
	closeBy := time.Now().Add(store.CloseGrace)
	if pool != nil {
		pool.CloseWithin(time.Until(closeBy))
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		oplog.StopForced.Log()
	case err != nil:
		repo.Close()
		o.exit(1, oplog.Failed, err)
	}
	if err := repo.CloseWithin(time.Until(closeBy)); err != nil {
		o.exit(1, oplog.Failed, err)
	}
	running.Close()
	oplog.Stopped.Log()
}

// isTerminal says whether f is a window in which somebody reads, not a file,
// a pipe or the log of a service.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// showWelcome says whether the start prints the welcome lines: only in a
// terminal, in the text format and for the own computer. With HTTPS or behind
// a web server the address for the browser is another one, and whoever sets
// that up reads the operations log.
func showWelcome(cfg *config, terminal bool) bool {
	return terminal && cfg.logFormat == "text" && cfg.tlsCert == "" && cfg.proxy == ""
}

// welcome returns the plain lines above the operations log for people who
// start the program with a double-click: address, setup code (empty once
// there is an account), place of the data and how to stop.
func welcome(version, url, code, data string) string {
	lines := []string{"", startText("cli.welcome.running", "version", version), "", startText("cli.welcome.open", "url", url)}
	if code != "" {
		lines = append(lines, startText("cli.welcome.code", "code", code))
	}
	lines = append(lines, startText("cli.welcome.data", "path", data), startText("cli.welcome.stop"), "", startText("cli.welcome.log"), "", "")
	return strings.Join(lines, "\n")
}

// output writes the lines of the start: as events in the operations log
// while serving, otherwise as plain text in the terminal.
type output struct{ serving bool }

// say writes event e with the values kv.
func (o output) say(e oplog.Event, kv ...any) {
	if o.serving {
		e.Log(kv...)
		return
	}
	if e.Level() >= slog.LevelError {
		fmt.Fprintln(os.Stderr, startText(e.Key(), kv...))
		return
	}
	fmt.Println(startText(e.Key(), kv...))
}

// exit writes the error event e and ends the program with code.
func (o output) exit(code int, e oplog.Event, err error) {
	o.say(e, "error", err)
	os.Exit(code)
}

// runBackupJob runs -backup or -restore on the database at data and returns
// the exit code. Neither opens the database for the program, so neither
// upgrades it.
func runBackupJob(cfg *config, data string) int {
	if err := checkOneJob(cfg); err != nil { // main checked it already; kept for direct calls
		fmt.Fprintln(os.Stderr, startText("cli.start_aborted", "error", err))
		return 2
	}
	now := time.Now()
	if cfg.backup {
		b, err := store.BackupFile(data, now)
		if err != nil {
			fmt.Fprintln(os.Stderr, startText("cli.error", "error", err))
			return 1
		}
		fmt.Println(startText("cli.backup.done", "path", b.Path, "kb", (b.Size+1023)/1024, "schema", b.Schema, "elements", b.Elements, "relations", b.Relations))
		return 0
	}
	res, err := store.Restore(cfg.restore, data, now)
	if err != nil {
		fmt.Fprintln(os.Stderr, startText("cli.error", "error", err))
		return 1
	}
	r := res.Restored
	fmt.Println(startText("cli.restore.done", "backup", cfg.restore, "schema", r.Schema, "elements", r.Elements, "relations", r.Relations, "path", r.Path))
	if res.Replaced != "" {
		fmt.Println(startText("cli.restore.replaced", "path", res.Replaced))
	}
	if r.Schema < store.LatestSchema() {
		fmt.Println(startText("cli.restore.upgrade"))
	}
	return 0
}

// healthTimeout is how long -health waits for the answer.
const healthTimeout = 5 * time.Second

// healthURL returns the address of the status check of the program that
// listens on addr (-addr): without a host, or with 0.0.0.0 or ::, the own
// computer.
func healthURL(addr string, https bool) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", err
	}
	if ip, err := netip.ParseAddr(host); host == "" || (err == nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
		if err == nil && ip.Is6() {
			host = "::1"
		}
	}
	scheme := "http"
	if https {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/api/v1/health", nil
}

// runHealth asks the status check of the program running with the same
// settings and returns the exit code: 0 if it answers 200 with status "ok",
// otherwise 1 (HEALTHCHECK of the container). It only ever asks its own
// address, so with HTTPS the certificate is not checked (it names the public
// host, not 127.0.0.1). Behind a web server it sends the headers the program
// expects from it; that works only if the list of -behind-proxy contains the
// own computer, as in deploy/compose.yaml.
func runHealth(cfg *config, out, errOut io.Writer) int {
	u, err := healthURL(cfg.addr, cfg.tlsCert != "")
	if err != nil {
		fmt.Fprintln(errOut, startText("cli.health.failed", "url", cfg.addr, "error", err))
		return 1
	}
	client := &http.Client{
		Timeout:       healthTimeout,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, // own address only, see above
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		fmt.Fprintln(errOut, startText("cli.health.failed", "url", u, "error", err))
		return 1
	}
	if cfg.proxy != "" {
		req.Header.Set("X-Forwarded-For", req.URL.Hostname())
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintln(errOut, startText("cli.health.failed", "url", u, "error", err))
		return 1
	}
	defer resp.Body.Close()
	var h server.APIHealth
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&h)
	if resp.StatusCode != http.StatusOK || h.Status != server.HealthOK {
		fmt.Fprintln(errOut, startText("cli.health.bad", "url", u, "status", resp.StatusCode, "answer", h.Status))
		return 1
	}
	fmt.Fprintln(out, startText("cli.health.ok", "url", u, "version", h.Version))
	return 0
}

// jobNames returns the options of the jobs and emergency accesses given in
// c, in the order of the help; template, user and role belong to their
// tenant job and do not count.
func jobNames(c *config) []string {
	var given []string
	for _, o := range []struct {
		set  bool
		name string
	}{
		{c.resetPassword != "", "-reset-password"}, {c.unlock != "", "-unlock"},
		{c.backup, "-backup"}, {c.restore != "", "-restore"}, {c.version, "-version"}, {c.health, "-health"},
		{c.tenantList, "-tenant-list"}, {c.tenantCreate != "", "-tenant-create"}, {c.tenantMember != "", "-tenant-member"},
	} {
		if o.set {
			given = append(given, o.name)
		}
	}
	return given
}

// checkOneJob refuses a call with more than one job or emergency access:
// every call does exactly one thing, none is left out without a word.
func checkOneJob(c *config) error {
	if given := jobNames(c); len(given) > 1 {
		return lang.NewError("cli.jobs_together", "jobs", strings.Join(given, ", "))
	}
	return nil
}

// runEmergency runs -reset-password or -unlock on the database at data and
// returns the exit code. Like -restore it needs the program stopped: it takes
// the lock of the running program first, so that it never opens (and perhaps
// upgrades) the file under a running server.
func runEmergency(cfg *config, data string, out, errOut io.Writer) int {
	running, err := store.LockRunning(data)
	if err != nil {
		fmt.Fprintln(errOut, startText("cli.error", "error", err))
		return 1
	}
	defer running.Close()
	repo, err := openData(cfg, data)
	if err != nil {
		fmt.Fprintln(errOut, startText("cli.error", "error", err))
		return 1
	}
	defer repo.Close()
	if p, from, to := repo.MigrationBackup(); p != "" {
		fmt.Fprintln(errOut, startText("cli.migration_backup", "from", from, "to", to, "path", p))
	}
	switch {
	case cfg.resetPassword != "":
		pw, err := server.EmergencyResetPassword(repo, cfg.resetPassword, time.Now())
		if err != nil {
			fmt.Fprintln(errOut, startText("cli.error", "error", err))
			return 1
		}
		fmt.Fprintln(out, startText("cli.reset.done", "name", strings.ToLower(strings.TrimSpace(cfg.resetPassword)), "password", pw))
	default:
		if err := server.EmergencyUnlock(repo, cfg.unlock, time.Now()); err != nil {
			fmt.Fprintln(errOut, startText("cli.error", "error", err))
			return 1
		}
		fmt.Fprintln(out, startText("cli.unlock.done", "name", strings.ToLower(strings.TrimSpace(cfg.unlock))))
	}
	return 0
}
