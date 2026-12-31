package main

import (
	"io"
	"regexp"
	"strings"
	"testing"
)

// refusedCall returns the message for a call that is refused, and what was
// written to the output on the way (nothing: no help after an error).
func refusedCall(t *testing.T, args, env []string) (msg, written string) {
	t.Helper()
	var b strings.Builder
	_, err := parseConfig(args, env, &b)
	if err == nil {
		t.Fatalf("%q %q: accepted, expected an error", args, env)
	}
	return err.Error(), b.String()
}

// suggestedRE: the options a message suggests.
var suggestedRE = regexp.MustCompile(`Meinten Sie ([^?]+)\?`)

// TestOptionSuggestions: a typo in an option or a variable gets one or two
// suggestions by the edit distance, and a name far from every option gets
// none.
func TestOptionSuggestions(t *testing.T) {
	for _, c := range []struct {
		args, env []string
		want      []string // suggested, in this order; nil: none
	}{
		{[]string{"-multi-tanant"}, nil, []string{"-multi-tenant"}},
		{[]string{"--multi-tanant"}, nil, []string{"-multi-tenant"}},
		{[]string{"-multitenant"}, nil, []string{"-multi-tenant"}},
		{[]string{"-dat", "x.db"}, nil, []string{"-data"}},
		{[]string{"-Data", "x.db"}, nil, []string{"-data"}},
		{[]string{"-tenant-creat", "X"}, nil, []string{"-tenant-create"}},
		{[]string{"-backpu"}, nil, []string{"-backup"}},
		{[]string{"-help-al"}, nil, []string{"-help-all"}},
		{[]string{"-verison"}, nil, []string{"-version"}},
		{[]string{"-reset-pasword", "max"}, nil, []string{"-reset-password"}},
		{[]string{"-behindproxy", "x"}, nil, []string{"-behind-proxy"}},
		{[]string{"-tls-crt", "c.pem"}, nil, []string{"-tls-cert"}},
		{[]string{"-xyz"}, nil, nil},
		{[]string{"-port", "8080"}, nil, nil},
		{nil, []string{"EA_DATEN=x"}, []string{"EA_DATA"}},
		{nil, []string{"EA_MULTITENANT=true"}, []string{"EA_MULTI_TENANT"}},
		{nil, []string{"EA_SCHLUESSEL=x"}, nil},
	} {
		msg, _ := refusedCall(t, c.args, c.env)
		var got []string
		if m := suggestedRE.FindStringSubmatch(msg); m != nil {
			got = strings.Split(m[1], " oder ")
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q %q: suggested %q, expected %q\n  %s", c.args, c.env, got, c.want, msg)
		}
		if len(got) > 2 {
			t.Errorf("%q: more than two suggestions", c.args)
		}
	}
}

// TestCallErrors: a refused call gets one line that says what is expected, in
// German, and no help follows. What is refused does not change
// (TestCallsUnchanged).
func TestCallErrors(t *testing.T) {
	for _, c := range []struct {
		args, env []string
		want      []string
	}{
		{[]string{"-multi-tanant"}, nil, []string{"-multi-tanant gibt es nicht", "-h"}},
		{[]string{"-xyz"}, nil, []string{"-xyz gibt es nicht", "alle Optionen mit -h"}},
		{[]string{"-addr"}, nil, []string{"-addr braucht einen Wert", "zum Beispiel -addr 127.0.0.1:9090"}},
		{[]string{"-data"}, nil, []string{"-data braucht einen Wert", "-data /srv/openeam/data/openeam.db"}},
		{[]string{"-multi-tenant=ja"}, nil, []string{"-multi-tenant ist ein Schalter", "„ja“", "-multi-tenant=false"}},
		{[]string{"-multi-tenant", "data/tenants/000002.db"}, nil, []string{"data/tenants/000002.db", "-multi-tenant ist ein Schalter ohne Wert", "-data data/openeam.db", "tenants/"}},
		{[]string{"-data", "x/openeam.db", "x/tenants/000002.db"}, nil, []string{"x/tenants/000002.db", "Angaben ohne Option", "-data data/openeam.db", "zentrale Datei"}},
		{[]string{"openeam.db"}, nil, []string{"openeam.db", "-data data/openeam.db"}},
		{[]string{"--", "-version"}, nil, []string{"-version", "nach --"}},
		{[]string{"---addr", "x"}, nil, []string{"---addr", "-addr"}},
		{[]string{"-=x"}, nil, []string{"-=x"}},
		{[]string{"-backup-keep", "abc"}, nil, []string{"-backup-keep", "1 bis 3650"}},
		{nil, []string{"EA_DATEN=x"}, []string{"EA_DATEN", "EA_DATA"}},
	} {
		msg, written := refusedCall(t, c.args, c.env)
		for _, w := range c.want {
			if !strings.Contains(msg, w) {
				t.Errorf("%q %q: %q missing in\n  %s", c.args, c.env, w, msg)
			}
		}
		if strings.Contains(msg, "\n") || written != "" {
			t.Errorf("%q: more than one line, or the help follows:\n%s%s", c.args, msg, written)
		}
		for _, english := range []string{"flag provided", "needs an argument", "invalid boolean", "bad flag syntax"} {
			if strings.Contains(msg, english) {
				t.Errorf("%q: message of the package flag: %s", c.args, msg)
			}
		}
	}
}

// TestOneJobPerCall: every call does exactly one job or emergency access.
// Two of them together are refused with one line that names both (exit
// code 2 in main), also when one of them is -version or -health, which
// would otherwise answer at once and leave the other out without a word.
func TestOneJobPerCall(t *testing.T) {
	for _, c := range []struct {
		kind string
		args []string
		want []string
	}{
		{"job with -version", []string{"-backup", "-version"}, []string{"-backup", "-version"}},
		{"job with -health", []string{"-restore", "x.db", "-health"}, []string{"-restore", "-health"}},
		{"-version with -health", []string{"-version", "-health"}, []string{"-version", "-health"}},
		{"two emergency accesses", []string{"-reset-password", "anna", "-unlock", "berta"}, []string{"-reset-password", "-unlock"}},
		{"emergency access with job", []string{"-unlock", "anna", "-backup"}, []string{"-unlock", "-backup"}},
		{"emergency access with -version", []string{"-reset-password", "anna", "-version"}, []string{"-reset-password", "-version"}},
		{"tenant job with emergency access", []string{"-multi-tenant", "-tenant-list", "-unlock", "anna"}, []string{"-unlock", "-tenant-list"}},
		{"tenant job with -health", []string{"-multi-tenant", "-tenant-member", "1", "-user", "anna", "-role", "reader", "-health"}, []string{"-health", "-tenant-member"}},
		{"two tenant jobs", []string{"-multi-tenant", "-tenant-list", "-tenant-create", "X"}, []string{"-tenant-list", "-tenant-create"}},
	} {
		cfg, err := parseConfig(c.args, nil, io.Discard)
		if err != nil {
			t.Fatalf("%s: %v", c.kind, err)
		}
		err = checkOneJob(cfg)
		if err == nil {
			t.Errorf("%s %q: accepted", c.kind, c.args)
			continue
		}
		msg := err.Error()
		for _, w := range append(c.want, "Nur einen Auftrag") {
			if !strings.Contains(msg, w) {
				t.Errorf("%s: %q missing in %q", c.kind, w, msg)
			}
		}
	}
	for _, args := range [][]string{
		{"-version"}, {"-health"}, {"-backup"}, {"-unlock", "anna"},
		{"-multi-tenant", "-tenant-create", "X", "-template", "a.db"},
		{"-multi-tenant", "-tenant-member", "1", "-user", "anna", "-role", "reader"},
		{"-addr", "127.0.0.1:9000"},
	} {
		cfg, err := parseConfig(args, nil, io.Discard)
		if err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		if err := checkOneJob(cfg); err != nil {
			t.Errorf("%q: one job refused: %v", args, err)
		}
	}
}
