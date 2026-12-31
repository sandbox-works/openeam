package lang

// Tests of the language layer alone (language files, fallback, language
// choice, messages), without model, store and server. In package lang.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// withTestLang adds a language only for the duration of the test.
func withTestLang(t *testing.T, lng string, m map[string]string) {
	t.Helper()
	Texts()[lng] = m
	t.Cleanup(func() { delete(Texts(), lng) })
}

// TestLanguageFiles checks every language file against the German one. German
// is complete. A language with _meta.complete "true" has exactly the keys of
// the German one, one with "false" may leave out keys (then German applies)
// but must not have its own. Per key the same placeholders, no empty text;
// _meta complete and _meta.date a valid date pattern.
func TestLanguageFiles(t *testing.T) {
	de := Texts()[Default]
	if de["_meta.complete"] != "true" {
		t.Errorf("lang/de.json: _meta.complete must be \"true\"")
	}
	if len(Texts()) < 2 {
		t.Fatalf("only %d language files, expected at least de and en", len(Texts()))
	}
	for lng, m := range Texts() {
		for _, p := range checkLangFile(m, de) {
			t.Errorf("lang/%s.json: %s", lng, p.In(Default))
		}
	}
}

// TestLanguageFallback: if a key is missing in a language, German applies;
// if it is missing there too, the key itself. _meta applies per language (date).
func TestLanguageFallback(t *testing.T) {
	en := Texts()["en"]
	if en == nil {
		t.Fatal("lang/en.json missing")
	}
	if en["_meta.locale"] != "en-GB" {
		t.Errorf("English: _meta.locale = %q, expected en-GB", en["_meta.locale"])
	}
	var missing string
	for k := range Texts()[Default] {
		if _, ok := en[k]; !ok && !strings.HasPrefix(k, "_meta.") {
			missing = k
			break
		}
	}
	if en["_meta.complete"] == "false" {
		if missing == "" {
			t.Fatal("English is marked as incomplete but has all keys")
		}
		if got, want := T("en", missing), Texts()[Default][missing]; got != want {
			t.Errorf("fallback: T(en, %q) = %q, expected German %q", missing, got, want)
		}
	} else if missing != "" {
		t.Errorf("English is marked as complete, but %q is missing", missing)
	}
	// Fallback of an incomplete language (English is complete): a copy of the
	// English one without one key
	part := map[string]string{}
	for k, v := range en {
		part[k] = v
	}
	part["_meta.complete"] = "false"
	delete(part, "gap.no_owner.text")
	withTestLang(t, "xx", part)
	if got, want := T("xx", "gap.no_owner.text"), Texts()[Default]["gap.no_owner.text"]; got != want {
		t.Errorf("fallback: T(xx, gap.no_owner.text) = %q, expected German %q", got, want)
	}
	if got := T("xx", "gap.no_relation.text"); got != en["gap.no_relation.text"] {
		t.Errorf("T(xx, gap.no_relation.text) = %q, expected the text of the language", got)
	}
	if len(checkLangFile(part, Texts()[Default])) != 0 {
		t.Errorf("incomplete language rejected: %v", checkLangFile(part, Texts()[Default]))
	}
	if got := T("en", "gibt.es.nicht"); got != "gibt.es.nicht" {
		t.Errorf("unknown key: %q", got)
	}
	if got := formatDate("en", "2026-12-31"); got != "31/12/2026" {
		t.Errorf("date English: %q", got)
	}
	if got := formatDate(Default, "2026-12-31"); got != "31.12.2026" {
		t.Errorf("date German: %q", got)
	}
	// Message with values: date, quotation marks, list, embedded
	m := NewMsg("fmt.quote", "v", ListArg([]Arg{DateArg("2026-12-31"), ArgOf(NewMsg("fmt.empty")), QuoteArg("")}))
	if got := m.In(Default); got != "„31.12.2026, (leer) und (leer)“" {
		t.Errorf("message: %q", got)
	}
}

// TestLanguagePick: account before Accept-Language before German.
func TestLanguagePick(t *testing.T) {
	for _, c := range []struct{ account, accept, want string }{
		{"", "", "de"},
		{"", "en-GB,en;q=0.9", "en"},
		{"", "en-US", "en"},
		{"", "fr-FR, en;q=0.5", "en"},
		{"", "fr-FR", "de"},
		{"", "de;q=0.2, en;q=0.8", "en"},
		{"", "en;q=0", "de"},
		{"de", "en-GB", "de"},
		{"en", "", "en"},
		{"xx", "en", "en"},
	} {
		if got := Pick(c.account, c.accept); got != c.want {
			t.Errorf("pickLang(%q, %q) = %q, expected %q", c.account, c.accept, got, c.want)
		}
	}
	if l := Languages(); len(l) < 2 || l[0].Code != Default || !l[0].Complete {
		t.Errorf("languages: %+v", l)
	}
}

// TestLanguageFilesInDataDir: additional languages from data/languages/ are
// checked at start; only those without errors are loaded, German is never
// replaced, errors appear in the output.
func TestLanguageFilesInDataDir(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, m map[string]string) {
		t.Helper()
		b, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	good := map[string]string{"_meta.name": "Probe", "_meta.locale": "de-DE", "_meta.date": "02.01.2006", "_meta.complete": "false",
		"type.application": "Anwendungen (Probe)", "err.api.element_unknown": `Kein Element "{key}".`}
	write("zz.json", good)
	bad := map[string]string{"_meta.name": "Kaputt", "_meta.locale": "xx", "_meta.date": "02.01.2006", "_meta.complete": "false",
		"gibt.es.nicht": "x", "err.api.element_unknown": "ohne Platzhalter"}
	write("yy.json", bad)
	write("de.json", good)
	os.WriteFile(filepath.Join(dir, "kaputt.json"), []byte("{"), 0o600)
	os.WriteFile(filepath.Join(dir, "liesmich.txt"), []byte("x"), 0o600)
	defer func() { delete(Texts(), "zz"); delete(Texts(), "yy"); delete(Texts(), "kaputt") }()

	out := strings.Join(LoadDir(dir), "\n")
	if Texts()["zz"]["type.application"] != "Anwendungen (Probe)" || T("zz", "type.it_system") != "IT-Systeme" {
		t.Errorf("valid file not loaded:\n%s", out)
	}
	if Texts()["yy"] != nil || Texts()["kaputt"] != nil || Texts()[Default]["type.application"] != "Anwendungssysteme" {
		t.Errorf("faulty file or German taken over:\n%s", out)
	}
	for _, want := range []string{"zz.json geladen (Probe)", "yy.json nicht geladen, 2 Fehler", "gibt.es.nicht", "{key}",
		"de.json nicht geladen", "kaputt.json nicht geladen"} {
		if !strings.Contains(out, want) {
			t.Errorf("output without %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "liesmich") {
		t.Errorf("other files do not belong in the output:\n%s", out)
	}
	if l := Languages(); !slices.ContainsFunc(l, func(x Info) bool { return x.Code == "zz" && x.Name == "Probe" && !x.Complete }) {
		t.Errorf("language missing in the choice: %+v", l)
	}
	if out := LoadDir(filepath.Join(dir, "gibt-es-nicht")); len(out) != 0 {
		t.Errorf("without folder: %v", out)
	}
}

// TestPlaceholdersOnePass: an inserted value that itself looks like a
// placeholder is not replaced again.
func TestPlaceholdersOnePass(t *testing.T) {
	got := T(Default, "cli.lang.placeholders", "key", "x.y", "have", "{want}", "want", "{key}")
	if want := `"x.y" hat die Platzhalter "{want}", Deutsch "{key}"`; got != want {
		t.Errorf("T = %q, expected %q", got, want)
	}
}

// TestLongListsShortened: lists with more than listMax entries show the first
// ones and "and n more", in every language in its own form.
func TestLongListsShortened(t *testing.T) {
	var l []string
	for i := 1; i <= 25; i++ {
		l = append(l, fmt.Sprintf("A-%03d", i))
	}
	got := ListArg(l[:listMax]).In(Default)
	if !strings.HasSuffix(got, "A-009 und A-010") || strings.Contains(got, "weitere") {
		t.Errorf("exactly listMax: %q", got)
	}
	got = ListArg(l).In(Default)
	if !strings.HasPrefix(got, "A-001, A-002") || !strings.HasSuffix(got, "A-009 und 16 weitere") || strings.Contains(got, "A-010") {
		t.Errorf("shortened: %q", got)
	}
	got = NewMsg("gap.support.used_by", "names", l).In(Default)
	if !strings.Contains(got, "16 weitere") {
		t.Errorf("in a message: %q", got)
	}
}

// TestPluralWithNumber: texts with a number are in the language file with .one/.other,
// also when several numbers occur (partial texts fmt.count.*).
// Spellings such as "Zeile(n)" do not exist. Old audit log entries with
// the former keys (audit.import, audit.api.batch, audit.reset_all)
// still show their text.
func TestPluralWithNumber(t *testing.T) {
	count := func(key string, n int) Msg { return NewMsg(key, "n", n) }
	cases := []struct {
		m    Msg
		want string
	}{
		{NewMsg("audit.element_deleted", "element", "X", "n", 1), "X, 1 Beziehung mitgelöscht"},
		{NewMsg("audit.element_deleted", "element", "X", "n", 2), "X, 2 Beziehungen mitgelöscht"},
		{NewMsg("audit.element_deleted", "element", "X", "n", 0), "X, 0 Beziehungen mitgelöscht"},
		{NewMsg("audit.reset_all_summary", "elements", count("fmt.count.elements", 1), "relations", count("fmt.count.relations", 1)),
			"1 Element und 1 Beziehung gelöscht; Konten, Zugangsschlüssel und Protokoll bleiben"},
		{NewMsg("audit.reset_all_summary", "elements", count("fmt.count.elements", 41), "relations", count("fmt.count.relations", 69)),
			"41 Elemente und 69 Beziehungen gelöscht; Konten, Zugangsschlüssel und Protokoll bleiben"},
		{NewMsg("audit.import_summary", "target", "T", "source", "excel", "priority", 50, "new", 1, "changed", 0, "unchanged", 0,
			"errors", 0, "conflicts", count("fmt.count.conflicts", 1)), "T, Quelle „excel“ (50): 1 neu, 0 geändert, 0 unverändert, 0 Fehler, 1 Konflikt"},
		{NewMsg("audit.api.batch_summary", "source", "m", "new", 0, "changed", 2, "unchanged", 0, "errors", 0,
			"conflicts", count("fmt.count.conflicts", 2)), "Sammellieferung, Quelle „m“: 0 neu, 2 geändert, 0 unverändert, 0 Fehler, 2 Konflikte"},
		{NewMsg("err.import.atomic_failed", "n", 1), "„Alles oder nichts“ ist eingeschaltet: 1 Zeile mit Fehlern, darum wurde nichts übernommen. Der Fehler steht in der Vorschau."},
		{NewMsg("err.api.import.atomic", "n", 1), "Fehlerhaft: 1 Zeile. Mit atomic wurde nichts übernommen."},
		{NewMsg("err.api.bulk_atomic", "errors", 1, "n", 1), "Fehlerhaft: 1 von 1 Eintrag. Mit „atomic“ wurde nichts übernommen."},
		{NewMsg("err.api.bulk_atomic", "errors", 1, "n", 3), "Fehlerhaft: 1 von 3 Einträgen. Mit „atomic“ wurde nichts übernommen."},
		// old entries: stored keys with numbers instead of partial texts
		{NewMsg("audit.reset_all", "elements", 41, "relations", 69), "41 Elemente und 69 Beziehungen gelöscht; Konten, Zugangsschlüssel und Protokoll bleiben"},
		{NewMsg("audit.import", "target", "T", "source", "excel", "priority", 50, "new", 9, "changed", 0, "unchanged", 0, "errors", 0, "conflicts", 0),
			"T, Quelle „excel“ (50): 9 neu, 0 geändert, 0 unverändert, 0 Fehler, 0 Konflikte"},
	}
	for _, c := range cases {
		if got := c.m.In(Default); got != c.want {
			t.Errorf("%s %v:\n %q\nexpected\n %q", c.m.Key, c.m.Args, got, c.want)
		}
	}
	for _, key := range []string{"warn.import.prefix", "warn.import.order"} {
		if got := Tr(Default, key, "count", 1, "n", 1, "parts", "x", "type", "t", "keys", "A-1"); !strings.HasPrefix(got, "1 von 1 Kennung ") {
			t.Errorf("%s with 1 of 1: %q", key, got)
		}
		if got := Tr(Default, key, "count", 2, "n", 3, "parts", "x", "type", "t", "keys", "A-1"); !strings.HasPrefix(got, "2 von 3 Kennungen ") {
			t.Errorf("%s with 2 of 3: %q", key, got)
		}
	}
	paren := regexp.MustCompile(`\pL\((n|e|en|s|er)\)`)
	for lng, m := range Texts() {
		for k, v := range m {
			if paren.MatchString(v) {
				t.Errorf("%s: %q = %q: singular and plural with .one/.other instead of %q", lng, k, v, paren.FindString(v))
			}
		}
	}
}
