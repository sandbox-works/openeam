package main

import (
	"go/parser"
	"go/token"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/server"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestVersionOf: version from the build flag, otherwise from the Git revision
// embedded by go build, otherwise "dev".
func TestVersionOf(t *testing.T) {
	info := func(kv ...string) *debug.BuildInfo {
		b := &debug.BuildInfo{}
		for i := 0; i < len(kv); i += 2 {
			b.Settings = append(b.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
		}
		return b
	}
	rev := "1b8aca5aed46765055abcb9128f2937910aeec28"
	for _, c := range []struct {
		name string
		set  string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"release", "0.9.0", info("vcs.revision", rev), true, "0.9.0"},
		{"git build", "", info("vcs.revision", rev, "vcs.modified", "false"), true, "dev+1b8aca5"},
		{"uncommitted changes", "", info("vcs.revision", rev, "vcs.modified", "true"), true, "dev+1b8aca5-dirty"},
		{"without git", "", info(), true, "dev"},
		{"without build info", "", nil, false, "dev"},
	} {
		if got := versionOf(c.set, c.info, c.ok); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestStartOptions: the start options and environment variables as decided. A
// new option changes this list deliberately.
func TestStartOptions(t *testing.T) {
	var names, envs []string
	for _, s := range settings {
		names, envs = append(names, s.name), append(envs, s.env)
	}
	for _, x := range append(slices.Clone(emergencies), jobs...) {
		names = append(names, x.name)
	}
	want := []string{"addr", "data", "tls-cert", "tls-key", "behind-proxy", "backup-keep", "log-format", "multi-tenant", "reset-password", "unlock", "backup", "restore", "version", "health",
		"tenant-list", "tenant-create", "template", "tenant-member", "user", "role"}
	if !slices.Equal(names, want) {
		t.Errorf("options %v, expected %v", names, want)
	}
	if want := []string{"EA_ADDR", "EA_DATA", "EA_TLS_CERT", "EA_TLS_KEY", "EA_BEHIND_PROXY", "EA_BACKUP_KEEP", "EA_LOG_FORMAT", "EA_MULTI_TENANT"}; !slices.Equal(envs, want) {
		t.Errorf("variables %v", envs)
	}
}

func parse(t *testing.T, args, env []string) *config {
	t.Helper()
	c, err := parseConfig(args, env, io.Discard)
	if err != nil {
		t.Fatalf("%v %v: %v", args, env, err)
	}
	return c
}

// TestConfigSources: option before variable before default; unknown EA_ variables and EA_STORE stop the start.
func TestConfigSources(t *testing.T) {
	c := parse(t, nil, []string{"HOME=/x", "PATH=/bin"})
	if c.addr != "127.0.0.1:8080" || c.data != "" || c.dataGiven || c.backupKeep != 14 || c.logFormat != "text" {
		t.Errorf("defaults %+v", c)
	}
	c = parse(t, []string{"-addr", "127.0.0.1:9000"}, []string{"EA_ADDR=127.0.0.1:7000", "EA_DATA=/srv/x.db", "EA_BACKUP_KEEP=30"})
	if c.addr != "127.0.0.1:9000" || c.data != "/srv/x.db" || !c.dataGiven || c.backupKeep != 30 {
		t.Errorf("option before variable %+v", c)
	}
	joined := strings.Join(c.sources, " | ")
	for _, w := range []string{"-addr 127.0.0.1:9000 (Option)", "-data /srv/x.db (EA_DATA)", "-tls-cert – (Vorgabe)", "-backup-keep 30 (EA_BACKUP_KEEP)"} {
		if !strings.Contains(joined, w) {
			t.Errorf("sources %q without %q", joined, w)
		}
	}
	for _, bad := range []struct {
		args, env []string
		want      string
	}{
		{nil, []string{"EA_ADRR=127.0.0.1:1"}, "EA_ADRR"},
		{nil, []string{"EA_STORE=json"}, "EA_STORE"},
		{nil, []string{"EA_RESET_PASSWORD=anna"}, "EA_RESET_PASSWORD"}, // no variable for emergency access
		{nil, []string{"EA_BACKUP_KEEP=0"}, "-backup-keep"},
		{[]string{"-log-format", "xml"}, nil, "-log-format"},
		{[]string{"-addr", "x", "rest"}, nil, "rest"},
		{[]string{"-hinter-proxy", "127.0.0.1"}, nil, "-hinter-proxy"}, // no German names
	} {
		_, err := parseConfig(bad.args, bad.env, io.Discard)
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%v %v: %v, expected error with %q", bad.args, bad.env, err, bad.want)
		}
	}
}

// tree lists every file and folder below dir (paths relative to dir).
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && p != dir {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

// TestNeverMovesFolders: the program never renames, moves, links or deletes
// whole folders. The only rename is the JSON store writing its own file
// through a temporary file (tests only, internal/store/store.go).
func TestNeverMovesFolders(t *testing.T) {
	for _, f := range testkit.ProgramFiles(t) {
		src, err := os.ReadFile(testkit.Path(t, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"os.Rename(", "os.RemoveAll(", "os.Link(", "os.Symlink(", "syscall.Rename", "unix.Rename"} {
			n := strings.Count(string(src), bad)
			if bad == "os.Rename(" && (f == "internal/store/store.go" || f == "internal/store/restore.go") {
				n-- // a file within its folder: jsonRepo tmp → store.json; restore tmp → database
			}
			if n != 0 {
				t.Errorf("%s: %s (%d×)", f, bad, n)
			}
		}
	}
}

// TestOneJobAtATime: -backup and -restore run on their own; together with
// another job nothing happens (exit code 2, no file touched).
func TestOneJobAtATime(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data", store.DBFileName)
	for _, c := range []config{
		{backup: true, restore: "x.db"},
		{backup: true, unlock: "anna"},
		{restore: "x.db", resetPassword: "anna"},
	} {
		if code := runBackupJob(&c, data); code != 2 {
			t.Errorf("%+v: exit code %d", c, code)
		}
	}
	if store.FileExists(filepath.Dir(data)) {
		t.Error("a job together with another touched the data folder")
	}
}

// TestHealthURL: -health asks the own computer, also when the program
// listens on all addresses.
func TestHealthURL(t *testing.T) {
	for _, c := range []struct {
		addr  string
		https bool
		want  string
	}{
		{"127.0.0.1:8080", false, "http://127.0.0.1:8080/api/v1/health"},
		{":8080", false, "http://127.0.0.1:8080/api/v1/health"},
		{"0.0.0.0:8443", true, "https://127.0.0.1:8443/api/v1/health"},
		{"[::]:8443", true, "https://[::1]:8443/api/v1/health"},
		{"localhost:9000", false, "http://localhost:9000/api/v1/health"},
	} {
		if got, err := healthURL(c.addr, c.https); err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.addr, got, err, c.want)
		}
	}
	if _, err := healthURL("8080", false); err == nil {
		t.Error("address without port accepted")
	}
}

// TestHealthJob: -health against a running server: 0 for ok, also with HTTPS
// and behind a web server on the own computer; 1 when nothing listens, when
// the database fails, or when the web server headers are missing.
func TestHealthJob(t *testing.T) {
	run := func(cfg *config) (int, string) {
		var out, errOut strings.Builder
		code := runHealth(cfg, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	addrOf := func(u string) string { return strings.TrimPrefix(strings.TrimPrefix(u, "http://"), "https://") }

	repo := testkit.NewRepo(t)
	sv := server.NewServer(repo, nil)
	sv.Version = "9.9.9"
	plain := httptest.NewServer(sv.Routes())
	defer plain.Close()
	if code, text := run(&config{addr: addrOf(plain.URL)}); code != 0 || !strings.Contains(text, "9.9.9") {
		t.Errorf("plain: %d %q", code, text)
	}

	secure := httptest.NewTLSServer(sv.Routes())
	defer secure.Close()
	if code, text := run(&config{addr: addrOf(secure.URL), tlsCert: "landkarte.crt"}); code != 0 {
		t.Errorf("https: %d %q", code, text)
	}

	proxies, err := server.ParseProxies("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	behind := httptest.NewServer(server.NewServer(repo, proxies).Routes())
	defer behind.Close()
	if code, text := run(&config{addr: addrOf(behind.URL), proxy: "127.0.0.1"}); code != 0 {
		t.Errorf("behind proxy: %d %q", code, text)
	}
	if code, _ := run(&config{addr: addrOf(behind.URL)}); code != 1 {
		t.Errorf("behind proxy without its headers: %d, want 1", code)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	free := ln.Addr().String()
	ln.Close()
	if code, text := run(&config{addr: free}); code != 1 || !strings.Contains(text, "http://"+free+"/api/v1/health") {
		t.Errorf("nothing listens: %d %q", code, text)
	}

	broken := testkit.OpenSQLite(t, filepath.Join(t.TempDir(), store.DBFileName)) // a closed database fails only in SQLite
	down := httptest.NewServer(server.NewServer(broken, nil).Routes())
	defer down.Close()
	broken.Close()
	if code, text := run(&config{addr: addrOf(down.URL)}); code != 1 || !strings.Contains(text, "503") {
		t.Errorf("database closed: %d %q", code, text)
	}
}

// TestTimeZonesEmbedded: main embeds time/tzdata, so that TZ works in an image
// without an operating system.
func TestTimeZonesEmbedded(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), testkit.Path(t, "main.go"), nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range f.Imports {
		if imp.Path.Value == `"time/tzdata"` {
			return
		}
	}
	t.Error("main.go does not import time/tzdata")
}

// TestDatabaseFileName: without -data the database is data/openeam.db,
// whatever else lies next to the program; looking for it creates nothing.
func TestDatabaseFileName(t *testing.T) {
	for _, dir := range []string{"", "data", "other"} {
		base := t.TempDir()
		if dir != "" {
			if err := os.MkdirAll(filepath.Join(base, dir), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		before := tree(t, base)
		if p := dataPathIn(base); p != filepath.Join(base, "data", "openeam.db") {
			t.Errorf("%q: %s", dir, p)
		}
		if after := tree(t, base); !slices.Equal(before, after) {
			t.Errorf("%q: looking changed the folder: %v → %v", dir, before, after)
		}
	}
}

// TestWelcome: the plain lines at the start name the address, the data, how
// to stop and, only without an account, the setup code; they appear only in a
// terminal, in the text format and for the own computer.
func TestWelcome(t *testing.T) {
	const url, code, data = "http://127.0.0.1:8080", "4821-7730", `C:\Users\Max Muster\openeam\data\openeam.db`
	first := welcome("1.2.3", url, code, data)
	for _, w := range []string{"OpenEAM 1.2.3 läuft.", url, code, data, "Strg+C"} {
		if !strings.Contains(first, w) {
			t.Errorf("first start without %q:\n%s", w, first)
		}
	}
	later := welcome("1.2.3", url, "", data)
	if strings.Contains(later, "Einrichtungscode") || !strings.Contains(later, url) {
		t.Errorf("later start:\n%s", later)
	}
	if !strings.HasSuffix(first, "\n\n") {
		t.Errorf("the log does not start on a line of its own: %q", first)
	}
	for _, c := range []struct {
		name     string
		cfg      config
		terminal bool
		want     bool
	}{
		{"terminal", config{logFormat: "text"}, true, true},
		{"service, file, container", config{logFormat: "text"}, false, false},
		{"json", config{logFormat: "json"}, true, false},
		{"https", config{logFormat: "text", tlsCert: "a.crt"}, true, false},
		{"behind a web server", config{logFormat: "text", proxy: "127.0.0.1"}, true, false},
	} {
		if got := showWelcome(&c.cfg, c.terminal); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if isTerminal(f) {
		t.Error("a file counts as a terminal")
	}
}
