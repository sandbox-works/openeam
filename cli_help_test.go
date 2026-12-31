package main

import (
	"flag"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/lang"
)

// helpOf returns the short (-h) or the long help (-help-all) in a language.
func helpOf(lng string, long bool) string {
	var b strings.Builder
	writeHelp(&b, lng, long)
	return b.String()
}

// definedFlags returns every option the program defines.
func definedFlags(t *testing.T) (all []string) {
	t.Helper()
	fs, _, _ := newFlagSet()
	fs.VisitAll(func(f *flag.Flag) { all = append(all, f.Name) })
	if len(all) < 20 {
		t.Fatalf("only %d options defined", len(all))
	}
	return all
}

var (
	// helpOptionRE: an option named anywhere in a help text.
	helpOptionRE = regexp.MustCompile(`(?:^|[\s(,])-([a-z][a-z-]*)`)
	// helpEnvRE: an environment variable named in a help text.
	helpEnvRE = regexp.MustCompile(`\bEA_[A-Z_]+`)
)

// TestHelp checks both helps in both languages: -h and -help-all name every
// option once in its group with its variable; no help names an option or a
// variable that does not exist.
func TestHelp(t *testing.T) {
	for _, arg := range []string{"-h", "-help", "--help", "-help-all"} {
		var b strings.Builder
		c, err := parseConfig([]string{arg}, nil, &b)
		if err != nil || !c.help {
			t.Fatalf("%s: %v %+v", arg, err, c)
		}
		if want := helpOf(lang.Default, arg == "-help-all"); b.String() != want {
			t.Errorf("%s: not the expected help", arg)
		}
	}
	all := definedFlags(t)
	known := map[string]bool{"h": true, "help": true}
	for _, n := range all {
		known[n] = true
	}
	envs := map[string]bool{}
	for _, e := range envNames() {
		envs[e] = true
	}
	for _, lng := range []string{"de", "en"} {
		for _, long := range []bool{false, true} {
			help := helpOf(lng, long)
			name := lng + map[bool]string{false: " -h", true: " -help-all"}[long]
			if !strings.HasPrefix(help, lang.Tr(lng, "cli.help.intro", "subtitle", lang.T(lng, "ui.label.subtitle"), "version", programVersion())) {
				t.Errorf("%s: does not start with the version", name)
			}
			for _, n := range append(all, "h") {
				line := regexp.MustCompile(`(?m)^  -` + regexp.QuoteMeta(n) + `( |$)`)
				if k := len(line.FindAllString(help, -1)); k != 1 {
					t.Errorf("%s: -%s has %d lines of its own, expected 1", name, n, k)
				}
			}
			for _, e := range envNames() {
				if !strings.Contains(help, e) {
					t.Errorf("%s: %s missing", name, e)
				}
			}
			for _, m := range helpOptionRE.FindAllStringSubmatch(help, -1) {
				if !known[m[1]] {
					t.Errorf("%s: names -%s, which does not exist", name, m[1])
				}
			}
			for _, e := range helpEnvRE.FindAllString(help, -1) {
				if !envs[e] {
					t.Errorf("%s: names %s, which is not a variable of the program", name, e)
				}
			}
			if !long {
				lines := strings.Split(strings.TrimRight(help, "\n"), "\n")
				if len(lines) > 60 {
					t.Errorf("%s: %d lines; the short help should fit on one screen", name, len(lines))
				}
				for i, l := range lines {
					if n := utf8.RuneCountInString(l); n > 110 {
						t.Errorf("%s line %d: %d characters: %s", name, i+1, n, l)
					}
				}
			}
			if !strings.Contains(help, lang.Tr(lng, "cli.help.footer")) {
				t.Errorf("%s: footer missing", name)
			}
		}
	}
}

// TestHelpGroups: every option and -h is in exactly one group of the help, and
// the groups name nothing else.
func TestHelpGroups(t *testing.T) {
	all := definedFlags(t)
	count := map[string]int{}
	for _, g := range helpGroups {
		if g.head == "" || len(g.names) == 0 {
			t.Errorf("empty group %+v", g)
		}
		for _, n := range g.names {
			count[n]++
		}
	}
	for _, n := range append(all, "h") {
		if count[n] != 1 {
			t.Errorf("-%s is in %d groups", n, count[n])
		}
		delete(count, n)
	}
	for n := range count {
		t.Errorf("group names -%s, which does not exist", n)
	}
}

// helpCall splits a call from the help ("openeam -data x") into its options.
func helpCall(call string) []string {
	return slices.DeleteFunc(strings.Fields(call), func(s string) bool { return s == "openeam" })
}

// TestHelpCallsValid: every common call and every example of the help is
// accepted by the program as main would check it before opening a file, in
// both languages.
func TestHelpCallsValid(t *testing.T) {
	for _, lng := range []string{"de", "en"} {
		var calls []string
		for _, id := range commonCalls {
			calls = append(calls, lang.Tr(lng, "cli.common.call."+id))
		}
		for _, g := range helpGroups {
			for _, n := range g.names {
				if d := optionDoc(n); d.id != "help" && d.id != "help_all" {
					calls = append(calls, helpText(lng, "cli.example."+d.id))
				}
			}
		}
		if len(calls) < 25 {
			t.Fatalf("%s: only %d calls", lng, len(calls))
		}
		for _, call := range calls {
			if out := callOutcome(helpCall(call), nil); strings.Contains(out, "(2)") || strings.Contains(out, "help") {
				t.Errorf("%s: %q: %s", lng, call, out)
			}
		}
	}
}
