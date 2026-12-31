package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeCalls rewrites testdata/cli/calls.txt from the current program; only
// for a deliberate change of what the program accepts.
var writeCalls = flag.Bool("write-calls", false, "rewrite testdata/cli/calls.txt")

// unchangedCalls are calls of the program in every form the package flag
// reads: -x, --x, -x=value, -x value, switches with =false, the separator --,
// empty values, repeated options, values that look like options, old names,
// environment variables, and calls that are refused.
var unchangedCalls = []struct {
	args []string
	env  []string
}{
	{nil, nil},
	{[]string{"-addr", "127.0.0.1:9000"}, nil},
	{[]string{"--addr", "127.0.0.1:9000"}, nil},
	{[]string{"-addr=127.0.0.1:9000"}, nil},
	{[]string{"--addr=127.0.0.1:9000"}, nil},
	{[]string{"-addr="}, nil},
	{[]string{"-addr", ""}, nil},
	{[]string{"-addr", "a:1", "-addr", "b:2"}, nil},
	{[]string{"-addr", "-data"}, nil},
	{[]string{"-addr"}, nil},
	{[]string{"-data", "x/openeam.db"}, nil},
	{[]string{"-data=x/openeam.db"}, nil},
	{[]string{"-data="}, nil},
	{[]string{"-data", "x/openeam.db", "x/tenants/000002.db"}, nil},
	{[]string{"-tls-cert", "c.pem", "-tls-key", "k.pem"}, nil},
	{[]string{"--tls-cert=c.pem", "--tls-key=k.pem"}, nil},
	{[]string{"-behind-proxy", "127.0.0.1"}, nil},
	{[]string{"-backup-keep", "7"}, nil},
	{[]string{"-backup-keep=3650"}, nil},
	{[]string{"-backup-keep", "0"}, nil},
	{[]string{"-backup-keep", "abc"}, nil},
	{[]string{"-backup-keep="}, nil},
	{[]string{"-log-format", "json"}, nil},
	{[]string{"-log-format", "xml"}, nil},
	{[]string{"-multi-tenant"}, nil},
	{[]string{"--multi-tenant"}, nil},
	{[]string{"-multi-tenant=true"}, nil},
	{[]string{"-multi-tenant=false"}, nil},
	{[]string{"-multi-tenant=1"}, nil},
	{[]string{"-multi-tenant=F"}, nil},
	{[]string{"-multi-tenant=ja"}, nil},
	{[]string{"-multi-tenant="}, nil},
	{[]string{"-multi-tenant", "true"}, nil},
	{[]string{"-multi-tenant", "data/tenants/000002.db"}, nil},
	{[]string{"-backup"}, nil},
	{[]string{"-backup=false"}, nil},
	{[]string{"-backup=TRUE"}, nil},
	{[]string{"-backup", "-data", "x/openeam.db"}, nil},
	{[]string{"-restore", "s.db"}, nil},
	{[]string{"-restore="}, nil},
	{[]string{"-version"}, nil},
	{[]string{"--version=t"}, nil},
	{[]string{"-health"}, nil},
	{[]string{"-reset-password", "max"}, nil},
	{[]string{"-unlock", "max"}, nil},
	{[]string{"-multi-tenant", "-tenant-list"}, nil},
	{[]string{"-tenant-list"}, nil},
	{[]string{"-multi-tenant", "-tenant-create", "Vertrieb"}, nil},
	{[]string{"-multi-tenant", "-tenant-create", "Vertrieb", "-template", "t.db"}, nil},
	{[]string{"-multi-tenant", "-tenant-member", "1", "-user", "max", "-role", "architect"}, nil},
	{[]string{"-multi-tenant", "-tenant-member", "1", "-user", "max"}, nil},
	{[]string{"-multi-tenant", "-tenant-member", "1", "-user", "max", "-role", "none"}, nil},
	{[]string{"-user", "max"}, nil},
	{[]string{"-template", "t.db"}, nil},
	{[]string{"-multi-tenant", "-tenant-list", "-tenant-create", "X"}, nil},
	{[]string{"-backup", "-restore", "x.db"}, nil},
	{[]string{"-backup", "-unlock", "max"}, nil},
	{[]string{"-backup", "-version"}, nil},
	{[]string{"-reset-password", "max", "-unlock", "max"}, nil},
	{[]string{"-version", "-health"}, nil},
	{[]string{"-multi-tenant", "-tenant-list", "-health"}, nil},
	{[]string{"--"}, nil},
	{[]string{"-addr", "127.0.0.1:9000", "--"}, nil},
	{[]string{"--", "-addr", "x"}, nil},
	{[]string{"-"}, nil},
	{[]string{"-version", "extra"}, nil},
	{[]string{"openeam.db", "-version"}, nil},
	{[]string{"-h"}, nil},
	{[]string{"-help"}, nil},
	{[]string{"--help"}, nil},
	{[]string{"-h=1"}, nil},
	{[]string{"-version", "-h"}, nil},
	{[]string{"-multi-tanant"}, nil},
	{[]string{"-Data", "x.db"}, nil},
	{[]string{"---addr", "x"}, nil},
	{[]string{"-=x"}, nil},
	{nil, []string{"EA_ADDR=127.0.0.1:9001", "EA_DATA=e/openeam.db", "EA_MULTI_TENANT=true"}},
	{[]string{"-addr", "127.0.0.1:9002"}, []string{"EA_ADDR=127.0.0.1:9001"}},
	{nil, []string{"EA_MULTI_TENANT=ja"}},
	{nil, []string{"EA_MULTI_TENANT="}},
	{nil, []string{"EA_BACKUP_KEEP=30", "EA_LOG_FORMAT=json", "EA_BEHIND_PROXY=127.0.0.1"}},
	{nil, []string{"EA_DATEN=x"}},
	{nil, []string{"EA_STORE=json"}},
	{nil, []string{"PATH=/bin", "LANG=en_GB.UTF-8"}},
}

// callOutcome says what the start does with a call, as far as it is decided
// before any file is opened: refused at parse (exit code 2), help shown
// (exit code 0), refused by the check of the tenant options or of the jobs
// as main does it (exit code 2), or accepted with these settings. Texts of
// messages are left out, they may change; only the decision counts.
func callOutcome(args, env []string) string {
	c, err := parseConfig(args, env, io.Discard)
	switch {
	case err != nil:
		return "refused (2)"
	case c.help:
		return "help (0)"
	}
	if err := checkOneJob(c); err != nil { // like main, before -version and -health
		return "refused, jobs together (2)"
	}
	if c.tenantJob() || c.template != "" || c.user != "" || c.role != "" {
		if err := checkTenantJob(c); err != nil {
			return "refused by tenant check (2)"
		}
	}
	return fmt.Sprintf("addr=%q data=%q given=%v cert=%q key=%q proxy=%q keep=%d log=%q mt=%v "+
		"reset=%q unlock=%q restore=%q version=%v backup=%v health=%v "+
		"tlist=%v tcreate=%q template=%q tmember=%q user=%q role=%q sources=%q",
		c.addr, c.data, c.dataGiven, c.tlsCert, c.tlsKey, c.proxy, c.backupKeep, c.logFormat, c.multiTenant,
		c.resetPassword, c.unlock, c.restore, c.version, c.backup, c.health,
		c.tenantList, c.tenantCreate, c.template, c.tenantMember, c.user, c.role, c.sources)
}

// TestCallsUnchanged checks that every call is accepted, refused or read
// exactly as recorded in testdata/cli/calls.txt (help and messages may change,
// what the program does with a call does not).
func TestCallsUnchanged(t *testing.T) {
	var b strings.Builder
	for _, c := range unchangedCalls {
		fmt.Fprintf(&b, "args=%q env=%q\n  %s\n", c.args, c.env, callOutcome(c.args, c.env))
	}
	path := filepath.Join("testdata", "cli", "calls.txt")
	if *writeCalls {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (write it with -args -write-calls)", err)
	}
	got := strings.Split(b.String(), "\n")
	for i, w := range strings.Split(string(want), "\n") {
		if i >= len(got) || got[i] != w {
			g := ""
			if i < len(got) {
				g = got[i]
			}
			t.Fatalf("line %d differs:\nwant %s\ngot  %s", i+1, w, g)
		}
	}
	if len(got) != len(strings.Split(string(want), "\n")) {
		t.Fatal("number of lines differs")
	}
}
