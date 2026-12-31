package lang

// Server messages: every text the server produces for people is a message made
// of a key and values (Msg). The language file supplies the sentence, with
// named placeholders ({name}), so that each language has its own word order.
// Only at the edge (HTTP response, audit log page, terminal) does the message
// become text in the language of the reader (Msg.In). Values are data
// (unchanged), a date (after _meta.date of the language), an embedded text
// (such as the display text of a field), a value in quotation marks or a list.
//
// The language of a request: setting on the account, else Accept-Language
// of the browser, else German (Pick). /api/v1 follows only
// Accept-Language.

import (
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Msg is a message as a key of the language file and values for the
// placeholders. It can be stored as JSON (audit log).
type Msg struct {
	Key  string         `json:"key"`
	Args map[string]Arg `json:"args,omitempty"`
}

// Arg is a value for a placeholder.
type Arg struct {
	Kind  string `json:"k,omitempty"` // "" data, argDate, argQuote, argList, argJoin, argMsg
	V     string `json:"v,omitempty"`
	M     *Msg   `json:"m,omitempty"`
	Items []Arg  `json:"items,omitempty"` // argList: entries; argQuote: exactly one
}

const (
	argDate  = "date"
	argQuote = "quote"
	argList  = "list"
	argMsg   = "msg"
	argJoin  = "join"
)

// quoteMax: longer values in quotation marks are shortened (audit log).
const quoteMax = 80

// NewMsg builds a message; kv are pairs of placeholder and value. A value
// is string, int, Msg, Arg, error, []string, []Msg or []Arg.
func NewMsg(key string, kv ...any) Msg {
	m := Msg{Key: key}
	for i := 0; i+1 < len(kv); i += 2 {
		if m.Args == nil {
			m.Args = map[string]Arg{}
		}
		m.Args[kv[i].(string)] = ArgOf(kv[i+1])
	}
	return m
}

// ArgOf turns a value of one of the kinds accepted by NewMsg into an Arg.
func ArgOf(v any) Arg {
	switch x := v.(type) {
	case Arg:
		return x
	case string:
		return Arg{V: x}
	case int:
		return Arg{V: strconv.Itoa(x)}
	case int64:
		return Arg{V: strconv.FormatInt(x, 10)}
	case Msg:
		return Arg{Kind: argMsg, M: &x}
	case error:
		var me MsgError
		if errors.As(x, &me) {
			m := me.Message()
			return Arg{Kind: argMsg, M: &m}
		}
		return Arg{V: x.Error()}
	case []string:
		return ListArg(x)
	case []Msg:
		return ListArg(x)
	case []Arg:
		return Arg{Kind: argList, Items: x}
	}
	panic("msg: unknown kind of value")
}

// DateArg is an ISO date (YYYY-MM-DD), shown after _meta.date of the language.
func DateArg(iso string) Arg { return Arg{Kind: argDate, V: iso} }

// QuoteArg is a value in the quotation marks of the language (fmt.quote),
// empty as fmt.empty, shortened after quoteMax characters.
func QuoteArg(v any) Arg { return Arg{Kind: argQuote, Items: []Arg{ArgOf(v)}} }

// JoinArg is values joined only with fmt.list.sep ('a, b, c'), for example
// for allowed values.
func JoinArg(l []Arg) Arg { return Arg{Kind: argJoin, Items: l} }

// JoinArgSep is like JoinArg with the separator from the key sep (such as
// fmt.join.groups '; ').
func JoinArgSep(sep string, l []Arg) Arg { return Arg{Kind: argJoin, V: sep, Items: l} }

// MsgArgs returns messages as values.
func MsgArgs(l []Msg) []Arg {
	out := make([]Arg, len(l))
	for i, m := range l {
		out[i] = ArgOf(m)
	}
	return out
}

// ListArg is a list 'a, b and c' (fmt.list.and of the language).
func ListArg[T any](l []T) Arg {
	a := Arg{Kind: argList, Items: []Arg{}}
	for _, x := range l {
		a.Items = append(a.Items, ArgOf(x))
	}
	return a
}

// In returns the message as text in language lng. With the value n it
// chooses the singular (key.one) or plural (key.other) if the language
// file has them.
func (m Msg) In(lng string) string {
	key := m.Key
	if n, ok := m.Args["n"]; ok && n.Kind == "" && HasText(key+".one") {
		if n.V == "1" {
			key += ".one"
		} else {
			key += ".other"
		}
	}
	kv := make([]string, 0, 2*len(m.Args))
	for name, a := range m.Args {
		kv = append(kv, name, a.In(lng))
	}
	return T(lng, key, kv...)
}

// In returns the value as text in language lng.
func (a Arg) In(lng string) string {
	switch a.Kind {
	case argDate:
		return formatDate(lng, a.V)
	case argMsg:
		if a.M == nil {
			return ""
		}
		return a.M.In(lng)
	case argQuote:
		v := ""
		if len(a.Items) > 0 {
			v = a.Items[0].In(lng)
		}
		if v == "" {
			return T(lng, "fmt.empty")
		}
		if utf8.RuneCountInString(v) > quoteMax {
			v = string([]rune(v)[:quoteMax-1]) + "…"
		}
		return T(lng, "fmt.quote", "v", v)
	case argList:
		items := a.Items
		more := 0
		if len(items) > listMax {
			items, more = items[:listMax-1], len(items)-(listMax-1)
		}
		l := make([]string, 0, len(items)+1)
		for _, x := range items {
			l = append(l, x.In(lng))
		}
		if more > 0 {
			l = append(l, NewMsg("fmt.list.more", "n", more).In(lng))
		}
		return joinList(lng, l)
	case argJoin:
		l := make([]string, len(a.Items))
		for i, x := range a.Items {
			l[i] = x.In(lng)
		}
		sep := "fmt.list.sep"
		if a.V != "" {
			sep = a.V
		}
		return strings.Join(l, T(lng, sep))
	}
	return a.V
}

// listMax is the longest list in a message; longer ones show the first
// listMax-1 entries and 'and n more'.
const listMax = 10

// joinList returns 'a, b and c' in language lng.
func joinList(lng string, l []string) string {
	if len(l) <= 1 {
		return strings.Join(l, "")
	}
	return strings.Join(l[:len(l)-1], T(lng, "fmt.list.sep")) + T(lng, "fmt.list.and") + l[len(l)-1]
}

// formatDate returns an ISO date in the pattern of the language (_meta.date, Go layout).
func formatDate(lng, iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format(T(lng, "_meta.date"))
}

// Tr returns the text of a key with values in language lng.
func Tr(lng, key string, kv ...any) string { return NewMsg(key, kv...).In(lng) }

// HasText reports whether the key is in the German language file (the
// complete one; other languages fall back to it).
func HasText(key string) bool { _, ok := texts[Default][key]; return ok }

// MsgError is an error whose text is a message. At the edge it is shown in
// the language of the request (ErrorText).
type MsgError interface {
	error
	Message() Msg
}

// textError is an error with a message and no field; Err is the wrapped
// error (errors.Is/As find it).
type textError struct {
	M   Msg
	Err error
}

func (e *textError) Error() string { return e.M.In(Default) }
func (e *textError) Message() Msg  { return e.M }
func (e *textError) Unwrap() error { return e.Err }

// NewError returns an error with a message from the language file.
func NewError(key string, kv ...any) error { return &textError{M: NewMsg(key, kv...)} }

// WrapError is like NewError, wraps err and passes it as placeholder
// {error}.
func WrapError(err error, key string, kv ...any) error {
	return &textError{M: NewMsg(key, append(kv, "error", err)...), Err: err}
}

// ErrorText returns the text of an error in language lng; errors without
// a message (such as from the database) show their own text.
func ErrorText(lng string, err error) string {
	var me MsgError
	if errors.As(err, &me) {
		return me.Message().In(lng)
	}
	return err.Error()
}

// ---------------------------------------------------------------------------
// Choice of language
// ---------------------------------------------------------------------------

// Info is an available language for the selection.
type Info struct {
	Code     string `json:"code"`     // name of the language file, such as "de", "en"
	Name     string `json:"name"`     // _meta.name, in its own language
	Locale   string `json:"locale"`   // _meta.locale, such as "de-DE", "en-GB"
	Complete bool   `json:"complete"` // _meta.complete; otherwise German fills the gaps
}

// Languages returns all languages of the language files, German first.
func Languages() []Info {
	var out []Info
	for code, m := range texts {
		out = append(out, Info{Code: code, Name: m["_meta.name"], Locale: m["_meta.locale"],
			Complete: m["_meta.complete"] == "true"})
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Code == Default) != (out[j].Code == Default) {
			return out[i].Code == Default
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// Known reports whether there is a language file for code.
func Known(code string) bool { _, ok := texts[code]; return ok }

// Pick returns the setting on the account, else the first matching language
// from Accept-Language (exact, else by the main language: 'en-GB' and
// 'en-US' find 'en'), else German.
func Pick(account, acceptLanguage string) string {
	if account != "" && Known(account) {
		return account
	}
	type cand struct {
		tag string
		q   float64
	}
	var cs []cand
	for i, part := range strings.Split(acceptLanguage, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" || tag == "*" {
			continue
		}
		q := 1.0
		for _, p := range strings.Split(params, ";") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(p), "q="); ok {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					q = f
				}
			}
		}
		if q <= 0 {
			continue
		}
		cs = append(cs, cand{tag, q - float64(i)*1e-6}) // equal weight: order counts
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].q > cs[j].q })
	for _, c := range cs {
		for code := range texts {
			if strings.ToLower(code) == c.tag {
				return code
			}
		}
		main, _, _ := strings.Cut(c.tag, "-")
		if Known(main) {
			return main
		}
	}
	return Default
}

// String returns the message as JSON (key and values), for example for logs.
func (m Msg) String() string {
	b, _ := json.Marshal(m)
	return string(b)
}
