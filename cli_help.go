package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/lang"
)

// The help of the command line: -h short with one line per option, -help-all
// with text, example, variable and default. Both come from the language files;
// the program shows them in German like every other text at start (startText).

// helpGroup is a group of options in the help.
type helpGroup struct {
	head  string   // text key of the heading
	names []string // the options in the order of the help
}

// helpGroups are the groups of the help; every option is in exactly one
// (TestHelpGroups).
var helpGroups = []helpGroup{
	{"cli.help.group.operation", []string{"data", "addr", "log-format", "backup-keep"}},
	{"cli.help.group.network", []string{"tls-cert", "tls-key", "behind-proxy"}},
	{"cli.help.group.multi_tenant", []string{"multi-tenant", "tenant-list", "tenant-create", "template", "tenant-member", "user", "role"}},
	{"cli.help.group.backup", []string{"backup", "restore"}},
	{"cli.help.group.status", []string{"version", "health"}},
	{"cli.help.group.emergency", []string{"reset-password", "unlock"}},
	{"cli.help.group.help", []string{"h", "help-all"}},
}

// commonCalls are the common calls at the top of the help; title and call
// are cli.common.title.<id> and cli.common.call.<id> (TestHelpCallsValid).
var commonCalls = []string{"start_single", "start_network", "start_multi", "tenant_create", "tenant_member", "backup", "reset_password"}

// optDoc describes an option for the help.
type optDoc struct {
	name, id, env, def string // id: the part of the text keys after cli.flag.
	isBool             bool
}

// optionDoc returns the description of the option name: a setting, an
// emergency access, a job, -h or -help-all.
func optionDoc(name string) optDoc {
	for _, s := range settings {
		if s.name == name {
			return optDoc{s.name, strings.TrimPrefix(s.help, "cli.flag."), s.env, s.def, s.isBool}
		}
	}
	for _, t := range append(slices.Clone(emergencies), jobs...) {
		if t.name == name {
			return optDoc{name: t.name, id: strings.TrimPrefix(t.help, "cli.flag."), isBool: t.isBool}
		}
	}
	switch name {
	case "h":
		return optDoc{name: name, id: "help", isBool: true}
	case "help-all":
		return optDoc{name: name, id: "help_all", isBool: true}
	}
	return optDoc{name: name}
}

// helpText returns a text of the help with the name of the database filled in.
func helpText(lng, key string, kv ...any) string {
	return lang.Tr(lng, key, append([]any{"file", store.DBFileName}, kv...)...)
}

// optionHead returns "-name" and, for an option with a value, its placeholder.
func optionHead(lng string, d optDoc) string {
	if d.isBool {
		return "-" + d.name
	}
	return "-" + d.name + " " + helpText(lng, "cli.value."+d.id)
}

// pad fills s with spaces to n characters.
func pad(s string, n int) string {
	return s + strings.Repeat(" ", max(0, n-utf8.RuneCountInString(s)))
}

// helpWidth is the width at which the long help breaks its texts.
const helpWidth = 100

// wrap breaks text into lines of at most helpWidth characters, each line
// starting with indent; a single longer word stays whole.
func wrap(indent, text string) []string {
	var out []string
	cur := indent
	for _, w := range strings.Fields(text) {
		if cur != indent && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(w) > helpWidth {
			out, cur = append(out, cur), indent
		}
		if cur != indent {
			cur += " "
		}
		cur += w
	}
	return append(out, cur)
}

// writeHelp writes the short help (-h) or the long one (-help-all) in the
// language lng.
func writeHelp(out io.Writer, lng string, long bool) {
	line := func(s string) { fmt.Fprintln(out, s) }
	line(helpText(lng, "cli.help.intro", "subtitle", lang.T(lng, "ui.label.subtitle"), "version", programVersion()))
	line(helpText(lng, "cli.help.intro_default"))
	line("")
	line(helpText(lng, "cli.help.common"))
	width := 0
	for _, id := range commonCalls {
		width = max(width, utf8.RuneCountInString(helpText(lng, "cli.common.title."+id)))
	}
	for _, id := range commonCalls {
		line("  " + pad(helpText(lng, "cli.common.title."+id), width) + "  " + helpText(lng, "cli.common.call."+id))
	}
	if long {
		for _, l := range wrap("", helpText(lng, "cli.help.common_note")) {
			line(l)
		}
	}
	line(helpText(lng, "cli.help.data_note"))
	width = 0
	for _, g := range helpGroups {
		for _, n := range g.names {
			width = max(width, utf8.RuneCountInString(optionHead(lng, optionDoc(n))))
		}
	}
	for _, g := range helpGroups {
		line("")
		line(helpText(lng, g.head))
		for _, n := range g.names {
			d := optionDoc(n)
			if !long {
				s := "  " + pad(optionHead(lng, d), width) + "  " + helpText(lng, "cli.short."+d.id)
				if d.env != "" {
					s += "  [" + d.env + "]"
				}
				line(s)
				continue
			}
			line("  " + optionHead(lng, d))
			for _, l := range wrap("      ", helpText(lng, "cli.flag."+d.id)) {
				line(l)
			}
			if d.id != "help" && d.id != "help_all" {
				line("      " + helpText(lng, "cli.help.example", "call", helpText(lng, "cli.example."+d.id)))
			}
			if d.env != "" {
				s := helpText(lng, "cli.help.env", "name", d.env)
				if d.def != "" {
					s += helpText(lng, "fmt.join.groups") + helpText(lng, "cli.help.default", "value", d.def)
				}
				line("      " + s)
			}
		}
	}
	line("")
	if long {
		for _, l := range wrap("", helpText(lng, "cli.help.env_note_long")) {
			line(l)
		}
	} else {
		line(helpText(lng, "cli.help.env_note"))
		line(helpText(lng, "cli.help.more"))
	}
	line(helpText(lng, "cli.help.footer"))
}
