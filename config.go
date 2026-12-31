package main

import (
	"errors"
	"flag"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// Start options and environment variables. This file is the only place that
// reads the environment (TestStartGuard).

// setting is a start option that is a setting: it has an environment
// variable EA_… that the option overrides and a default.
type setting struct {
	name, env, def, help string
	isBool               bool // a switch: -name alone, variable true/false
}

// settings are the start options with an environment variable, in the order
// of the help.
var settings = []setting{
	{"addr", "EA_ADDR", "127.0.0.1:8080", "cli.flag.addr", false},
	{"data", "EA_DATA", "", "cli.flag.data", false},
	{"tls-cert", "EA_TLS_CERT", "", "cli.flag.tls_cert", false},
	{"tls-key", "EA_TLS_KEY", "", "cli.flag.tls_key", false},
	{"behind-proxy", "EA_BEHIND_PROXY", "", "cli.flag.proxy", false},
	{"backup-keep", "EA_BACKUP_KEEP", "14", "cli.flag.backup_keep", false},
	{"log-format", "EA_LOG_FORMAT", "text", "cli.flag.log_format", false},
	{"multi-tenant", "EA_MULTI_TENANT", "false", "cli.flag.multi_tenant", true},
}

// task is a start option without an environment variable: an emergency access
// or a job that does something once (a variable would run it on every restart
// of a container).
type task struct {
	name, help string
	isBool     bool
}

// emergencies are the emergency accesses; jobs the other jobs.
var (
	emergencies = []task{
		{"reset-password", "cli.flag.reset_password", false},
		{"unlock", "cli.flag.unlock", false},
	}
	jobs = []task{
		{"backup", "cli.flag.backup", true},
		{"restore", "cli.flag.restore", false},
		{"version", "cli.flag.version", true},
		{"health", "cli.flag.health", true},
		{"tenant-list", "cli.flag.tenant_list", true},
		{"tenant-create", "cli.flag.tenant_create", false},
		{"template", "cli.flag.template", false},
		{"tenant-member", "cli.flag.tenant_member", false},
		{"user", "cli.flag.user", false},
		{"role", "cli.flag.role", false},
	}
)

// envStore is the variable of the tests (EA_STORE=json); forbidden for the program.
const envStore = "EA_STORE"

// config holds the start options after reading options and environment.
type config struct {
	addr, data, tlsCert, tlsKey, proxy, logFormat string
	backupKeep                                    int
	resetPassword, unlock, restore                string
	version, backup, health                       bool
	multiTenant                                   bool // -multi-tenant
	// tenant jobs: list, create (with template), membership (user, role)
	tenantList                           bool
	tenantCreate, template, tenantMember string
	user, role                           string
	dataGiven                            bool     // -data or EA_DATA set
	sources                              []string // where every setting comes from
	help                                 bool     // -h or -help: help was shown
}

// newFlagSet defines every start option on a new flag set: the settings,
// the emergency accesses, the jobs and -help-all.
// The package flag writes nothing: parseConfig writes the help (writeHelp)
// and turns the errors of flag into its own messages (callError).
func newFlagSet() (*flag.FlagSet, map[string]*string, map[string]*bool) {
	fs := flag.NewFlagSet("openeam", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	vals := map[string]*string{}
	bools := map[string]*bool{}
	for _, s := range settings {
		if s.isBool {
			bools[s.name] = fs.Bool(s.name, false, "")
			vals[s.name] = new(string)
			continue
		}
		vals[s.name] = fs.String(s.name, s.def, "")
	}
	for _, t := range append(slices.Clone(emergencies), jobs...) {
		if t.isBool {
			bools[t.name] = fs.Bool(t.name, false, "")
		} else {
			vals[t.name] = fs.String(t.name, "", "")
		}
	}
	bools["help-all"] = fs.Bool("help-all", false, "")
	return fs, vals, bools
}

// parseConfig reads the start options args and the environment env
// ("KEY=value", as os.Environ). The option goes before the variable,
// the variable before the default. Unknown EA_… variables and EA_STORE stop
// the start. The help goes to out.
func parseConfig(args, env []string, out io.Writer) (*config, error) {
	fs, vals, bools := newFlagSet()
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			writeHelp(out, lang.Default, false)
			return &config{help: true}, nil
		}
		return nil, callError(fs, args, err)
	}
	if *bools["help-all"] {
		writeHelp(out, lang.Default, true)
		return &config{help: true}, nil
	}
	if fs.NArg() > 0 {
		return nil, extraArgsError(fs, args)
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	for _, s := range settings {
		if s.isBool {
			*vals[s.name] = strconv.FormatBool(*bools[s.name])
		}
	}
	c := &config{}
	// environment: only the variables of the settings
	vars := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(k, "EA_") {
			continue
		}
		if k == envStore {
			return nil, errors.New(startText("cli.env.store", "name", envStore))
		}
		if !slices.ContainsFunc(settings, func(s setting) bool { return s.env == k }) {
			known := strings.Join(envNames(), ", ")
			if sug := suggest(k, envNames()); len(sug) > 0 {
				return nil, errors.New(startText("cli.env.unknown_suggest", "name", k, "list", orList(sug), "known", known))
			}
			return nil, errors.New(startText("cli.env.unknown", "name", k, "known", known))
		}
		vars[k] = v
	}
	for _, s := range settings {
		src := startText("cli.source.default")
		switch v, ok := vars[s.env]; {
		case given[s.name]:
			src = startText("cli.source.option")
		case ok:
			*vals[s.name], src = v, s.env
		}
		shown := *vals[s.name]
		if shown == "" {
			shown = "–"
		}
		c.sources = append(c.sources, startText("cli.source", "option", "-"+s.name, "value", shown, "source", src))
	}
	c.addr, c.data, c.tlsCert, c.tlsKey = *vals["addr"], *vals["data"], *vals["tls-cert"], *vals["tls-key"]
	c.proxy, c.logFormat = *vals["behind-proxy"], *vals["log-format"]
	_, envData := vars["EA_DATA"]
	c.dataGiven = given["data"] || envData
	n, err := strconv.Atoi(strings.TrimSpace(*vals["backup-keep"]))
	if err != nil || n < 1 || n > 3650 {
		return nil, errors.New(startText("cli.backup_keep.invalid", "value", *vals["backup-keep"]))
	}
	c.backupKeep = n
	if c.logFormat != "text" && c.logFormat != "json" {
		return nil, errors.New(startText("cli.log_format.invalid", "value", c.logFormat))
	}
	mt, err := strconv.ParseBool(strings.TrimSpace(*vals["multi-tenant"]))
	if err != nil {
		return nil, errors.New(startText("cli.multi_tenant.invalid", "value", *vals["multi-tenant"]))
	}
	c.multiTenant = mt
	c.tenantList, c.tenantCreate, c.template = *bools["tenant-list"], *vals["tenant-create"], *vals["template"]
	c.tenantMember, c.user, c.role = *vals["tenant-member"], *vals["user"], *vals["role"]
	c.resetPassword, c.unlock, c.version = *vals["reset-password"], *vals["unlock"], *bools["version"]
	c.backup, c.restore, c.health = *bools["backup"], *vals["restore"], *bools["health"]
	return c, nil
}

// environ returns the environment of the process; the only place that reads it.
func environ() []string { return os.Environ() }

// envNames returns the allowed environment variables.
func envNames() []string {
	var out []string
	for _, s := range settings {
		out = append(out, s.env)
	}
	return out
}

// The messages for calls that the package flag refuses. flag still decides
// what is accepted; callError only finds the argument that flag refused and
// says what is expected instead of the message of flag.

// isSwitch says whether f is a switch (an option without a value).
func isSwitch(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// callError returns the message for the error err of fs.Parse(args): it
// reads args like the package flag and names the argument flag refused.
// An error it does not recognise is returned unchanged.
func callError(fs *flag.FlagSet, args []string, err error) error {
	for i := 0; i < len(args); i++ {
		s := args[i]
		if len(s) < 2 || s[0] != '-' {
			break
		}
		minus := 1
		if s[1] == '-' {
			minus++
			if len(s) == 2 {
				break
			}
		}
		name := s[minus:]
		if name == "" || name[0] == '-' || name[0] == '=' {
			return errors.New(startText("cli.call.syntax", "arg", s))
		}
		name, value, hasValue := strings.Cut(name, "=")
		f := fs.Lookup(name)
		switch {
		case f == nil:
			if sug := suggest(name, optionNames(fs)); len(sug) > 0 {
				return errors.New(startText("cli.call.unknown_suggest", "option", "-"+name, "list", orList(prefixed(sug))))
			}
			return errors.New(startText("cli.call.unknown", "option", "-"+name))
		case isSwitch(f):
			if _, perr := strconv.ParseBool(value); hasValue && perr != nil {
				return errors.New(startText("cli.call.switch_value", "option", "-"+name, "value", value))
			}
		case !hasValue && i+1 >= len(args):
			return errors.New(startText("cli.call.value_missing", "option", "-"+name, "example", exampleOf(name)))
		case !hasValue:
			i++
		}
	}
	return err
}

// extraArgsError returns the message for arguments after the options: the
// database is given with -data; after a switch it says that the switch
// takes no value, after -- that nothing follows.
func extraArgsError(fs *flag.FlagSet, args []string) error {
	first := len(args) - fs.NArg()
	extra := fs.Arg(0)
	if first > 0 {
		prev := args[first-1]
		if prev == "--" {
			return errors.New(startText("cli.call.after_separator", "arg", extra))
		}
		if strings.HasPrefix(prev, "-") && !strings.Contains(prev, "=") {
			if f := fs.Lookup(strings.TrimLeft(prev, "-")); f != nil && isSwitch(f) {
				return errors.New(startText("cli.call.extra_after_switch", "arg", extra, "option", "-"+f.Name, "file", store.DBFileName))
			}
		}
	}
	return errors.New(startText("cli.call.extra", "arg", extra, "file", store.DBFileName))
}

// exampleOf returns the example of the help for an option.
func exampleOf(name string) string {
	return helpText(lang.Default, "cli.example."+optionDoc(name).id)
}

// optionNames returns the names of all options defined on fs, and help.
func optionNames(fs *flag.FlagSet) []string {
	out := []string{"help"}
	fs.VisitAll(func(f *flag.Flag) { out = append(out, f.Name) })
	return out
}

// suggest returns at most two names from known close to name: an edit
// distance of at most two and less than half the length of name, the
// closest first.
func suggest(name string, known []string) []string {
	type hit struct {
		name string
		d    int
	}
	var hits []hit
	n := utf8.RuneCountInString(name)
	for _, k := range known {
		d := editDistance(strings.ToLower(name), strings.ToLower(k))
		if d > 2 || 2*d >= n {
			continue
		}
		hits = append(hits, hit{k, d})
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.d != b.d {
			return a.d - b.d
		}
		return strings.Compare(a.name, b.name)
	})
	var out []string
	for _, h := range hits {
		if !slices.Contains(out, h.name) && len(out) < 2 {
			out = append(out, h.name)
		}
	}
	return out
}

// editDistance returns the Levenshtein distance of a and b (insert, delete
// and replace one character each count 1).
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// prefixed returns the names with a leading "-".
func prefixed(names []string) []string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "-" + n
	}
	return out
}

// orList joins names with "oder" ("-a oder -b").
func orList(names []string) string {
	return strings.Join(names, startText("cli.call.or"))
}
