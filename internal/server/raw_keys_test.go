package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// TestNoRawKeysInTexts: texts for people that the
// UI shows never name an English model key
// (field, choice value, type, relationship type, source 'manual', role, right,
// audit log action, gap kind, severity, status on write), but the
// display text from the language file. The run touches as many paths as possible:
// import with conflicts, changes, errors and warnings, manual maintenance with
// choice values and relationships, delivery via /api/v1, accounts, keys,
// target state, gaps, graph, audit log and rejected input. Every text in
// the responses of the UI endpoints is checked; fields that carry
// keys or data (keyFields) do not count.
//
// The run runs for each language (Accept-Language). Once with the real English
// file (no German text in the fields that are always text for people,
// germanMark) and once with a probe translation („[EN] “ before the German
// text): it shows that the texts really come from the file of the language. In
// no language does a placeholder such as {name} remain.
func TestNoRawKeysInTexts(t *testing.T) {
	t.Run("de", func(t *testing.T) { rawKeyCheck(t, lang.Default, false) })
	t.Run("en", func(t *testing.T) { rawKeyCheck(t, "en", false) })
	t.Run("en-probe", func(t *testing.T) {
		saved := lang.Texts()["en"]
		probe := map[string]string{}
		for k, v := range lang.Texts()[lang.Default] {
			probe[k] = v
			// forms made only of characters and placeholders stay, otherwise
			// „[EN] “ would be in the middle of the sentence.
			if !strings.HasPrefix(k, "_meta.") && !strings.HasPrefix(k, "alias.") &&
				(!strings.HasPrefix(k, "fmt.") || k == "fmt.source_value" || k == "fmt.empty") {
				probe[k] = enProbe + v
			}
		}
		for k, v := range saved {
			if strings.HasPrefix(k, "_meta.") {
				probe[k] = v
			}
		}
		lang.Texts()["en"] = probe
		defer func() { lang.Texts()["en"] = saved }()
		rawKeyCheck(t, "en", true)
	})
}

const enProbe = "[EN] "

// germanMark: characters and words that occur only in German texts
// (low quotation marks, common words); data such as names of the sample
// company do not contain them.
var germanMark = regexp.MustCompile(`(?i)„|\b(und|nicht|gibt|wird|werden|der|die|das|mit|von|bei|ohne|keine?|über|Fehler|Zeile|Blatt)\b`)

var quotedData = regexp.MustCompile(`‘[^’]*’`)

func rawKeyCheck(t *testing.T, lng string, withProbe bool) {
	r := testkit.NewRepo(t)
	testkit.FullImportInto(t, r)
	testkit.FBImport(t, r)
	sv := &Server{repo: r}
	inLang := func(inner http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if lng != lang.Default {
				req.Header.Set("Accept-Language", "en-GB,en;q=0.9")
			}
			inner.ServeHTTP(w, req)
		})
	}
	h := inLang(sv.Routes())
	adm := asUser(t, h, r, "max", model.RoleAdmin)
	admUser := userByName(t, r, "max")

	var bodies []namedBody
	keep := func(name string, code int, body string) {
		t.Helper()
		bodies = append(bodies, namedBody{name, body})
		_ = code
	}
	get := func(path string) {
		t.Helper()
		rec := call(adm, "GET", path, "", nil)
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		keep(path, rec.Code, rec.Body.String())
	}
	post := func(path, body string) string {
		t.Helper()
		rec := call(adm, "POST", path, body, nil)
		keep("POST "+path, rec.Code, rec.Body.String())
		return rec.Body.String()
	}

	// import with conflicts and changes (monitoring, priority 80 over excel 50)
	csv, err := os.ReadFile(testkit.Path(t, "testdata", "quelle-monitoring.csv"))
	if err != nil {
		t.Fatal(err)
	}
	up := uiUpload(t, adm, "quelle-monitoring.csv", csv)
	req := fmt.Sprintf(`{"uploadId":%q,"sheet":"CSV","target":"update","keyColumn":"Kennung","mapping":{"Name":"name","Version":"version","Betriebssystem und Version":"os_and_version"},"source":"Monitoring","priority":80}`, up)
	post("/api/import/preview", req)
	post("/api/import/commit", req)

	// manual maintenance: choice values, text, discard, relationship with attributes, element, priority
	post("/api/manual/attr", `{"key":"A-002","attr":"criticality","value":"business_critical"}`)
	post("/api/manual/attr", `{"key":"A-003","attr":"lifecycle_status","value":"phasing_out"}`)
	post("/api/manual/attr", `{"key":"I-002","attr":"os_and_version","value":"Windows Server 2022"}`)
	post("/api/manual/attr", `{"key":"A-001","attr":"version","value":"9.9"}`)
	post("/api/manual/discard", `{"key":"A-003","attr":"lifecycle_status"}`)
	post("/api/manual/relation", `{"type":"exchanges_data_with","from":"A-007","to":"A-005","attrs":{"direction":"A → B","protocol":"SFTP"}}`)
	post("/api/manual/relation", `{"type":"affects","from":"V-005","to":"A-007","attrs":{"effect":"retires"}}`)
	post("/api/manual/element", `{"type":"application","key":"A-099","name":"Zeiterfassung"}`)
	post("/api/manual/element/delete", `{"key":"A-099"}`)
	post("/api/manual/priority", `{"priority":95}`)
	// the preview once more: now the manual value wins
	post("/api/import/preview", req)
	// rejected input
	post("/api/manual/attr", `{"key":"A-002","attr":"criticality","value":"kritisch"}`)
	post("/api/manual/attr", `{"key":"A-002","attr":"maturity","value":"9"}`)
	post("/api/manual/relation", `{"type":"runs_on","from":"H-001","to":"I-001"}`)
	post("/api/manual/relation", `{"type":"exchanges_data_with","from":"A-007","to":"A-005"}`)

	// multi-sheet import with errors in choice values and relationship types
	bid := uiUpload(t, adm, "meldungen.xlsx", messagesWorkbook(t))
	post("/api/import/batch/preview", fmt.Sprintf(`{"uploadId":%q,"source":"datei","priority":50,"items":[{"sheet":"Fähigkeiten","target":"capability"},{"sheet":"Anwendungssysteme","target":"application"},{"sheet":"Beziehungen","target":"relations"}]}`, bid))

	// accounts and keys, delivery via /api/v1 with conflict
	post("/api/users", `{"username":"pia","displayName":"Pia","role":"maintainer"}`)
	post("/api/users", `{"username":"lea","displayName":"Lea","role":"reader"}`)
	acc := v1Account(t, r, admUser, "monitoring-dienst")
	_, key := v1Key(t, r, admUser, accounts.NewTokenRequest{UserID: acc.ID, Label: "Nachts", Role: model.TokenDeliver, Source: "Monitoring",
		Types: []string{model.TypeITSystem, model.TypeHardware}, Expires: time.Now().AddDate(0, 0, 20).Format("2006-01-02")})
	for _, b := range []string{`{"type":"it_system","attrs":{"lifecycle_status":"phasing_out","environment":"test","criticality":"important"}}`} {
		rec := call(h, "PUT", "/api/v1/elements/I-001", b, bearer(key))
		if rec.Code != 200 {
			t.Fatalf("delivery: %d %s", rec.Code, rec.Body.String())
		}
	}
	if rec := call(h, "PUT", "/api/v1/relations", `{"type":"runs_on","from":"I-001","to":"H-001","attrs":{"description":"vom Monitoring"}}`, bearer(key)); rec.Code >= 300 {
		t.Fatalf("delivery relationship: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, "DELETE", "/api/v1/elements/I-001", "", bearer(key)); rec.Code != 204 {
		t.Fatalf("withdrawal: %d %s", rec.Code, rec.Body.String())
	}
	call(h, "PUT", "/api/v1/elements/I-001", `{"type":"it_system","attrs":{"environment":"test"}}`, bearer(key))
	call(h, "GET", "/api/v1/elements", "", bearer("eak_AAAAAAAAAAAA_falsch")) // failed attempt for the audit log

	// views
	for _, p := range []string{"/api/state", "/api/state?lead=26&date=2027-02-01",
		"/api/portfolio", "/api/portfolio?mode=target&date=2027-12-31",
		"/api/picture", "/api/picture?mode=target&date=2027-12-31", "/api/picture?mode=target&date=2028-06-30",
		"/api/gaps", "/api/gaps?lead=26", "/api/gaps?date=2028-01-01&lead=26",
		"/api/graph?key=A-001&dir=down", "/api/graph?key=A-001&dir=up", "/api/graph?key=F-001&dir=up", "/api/graph?key=FB-002&dir=down",
		"/api/graph?key=I-002&dir=up&mode=target&date=2027-12-31",
		"/api/users", "/api/service-accounts", "/api/audit", "/api/audit?page=2"} {
		get(p)
	}

	// empty data: warning 'columns of another type'
	r2 := testkit.NewRepo(t)
	h2 := inLang((&Server{repo: r2}).Routes())
	adm2 := asUser(t, h2, r2, "max", model.RoleAdmin)
	up2 := uiUpload(t, adm2, "quelle-monitoring.csv", csv)
	rec := call(adm2, "POST", "/api/import/preview", fmt.Sprintf(`{"uploadId":%q,"sheet":"CSV","target":"application","keyColumn":"Kennung","mapping":{"Name":"name","Version":"version"},"source":"Monitoring","priority":80}`, up2), nil)
	keep("leere Datenbasis", rec.Code, rec.Body.String())

	// v1: error message by Accept-Language
	rec = call(h, "PUT", "/api/v1/elements/I-001", `{"type":"application","attrs":{}}`, bearer(key))
	keep("v1 PUT", rec.Code, rec.Body.String())

	word := regexp.MustCompile(`[A-Za-z_]+`)
	forbidden := modelKeyWords()
	// English: keys that are also English words of the language file
	// (such as „changed“, „account“) are no sign of a raw key there;
	// keys with an underscore stay forbidden.
	if lng != lang.Default {
		for _, v := range lang.Texts()[lng] {
			for _, w := range word.FindAllString(strings.ToLower(v), -1) {
				delete(forbidden, w)
			}
		}
	}
	placeholder := regexp.MustCompile(`\{[a-z_]+\}`)
	probes := 0
	onlyKeys := regexp.MustCompile(`^[a-z_*]+([>|,][a-z_*]+)*$`)
	var found []string
	texts := 0
	seen := map[string]bool{}
	for _, b := range bodies {
		var v any
		if err := json.Unmarshal([]byte(b.body), &v); err != nil {
			t.Fatalf("%s: %v", b.name, err)
		}
		walkTexts(v, "", func(path, s string) {
			texts++
			seen[b.name[:strings.IndexAny(b.name+" ?", " ?")]+" "+strings.TrimLeft(path[strings.LastIndex(path, "."):], ".")] = true
			// A value made only of keys (such as „runs_on“ or
			// „application>capability“) is a key field, except in
			// fields that are always text for people.
			if onlyKeys.MatchString(s) && !humanFields[path[strings.LastIndex(path, ".")+1:]] {
				return
			}
			for _, w := range word.FindAllString(s, -1) {
				if forbidden[w] {
					found = append(found, fmt.Sprintf("%s %s: %q in %q", b.name, path, w, s))
				}
			}
			if p := placeholder.FindString(s); p != "" {
				found = append(found, fmt.Sprintf("%s %s: Platzhalter %s in %q", b.name, path, p, s))
			}
			f := path[strings.LastIndex(path, ".")+1:]
			if strings.Contains(s, enProbe) {
				probes++
			} else if withProbe && s != "" && probeFields[f] {
				found = append(found, fmt.Sprintf("%s %s: nicht in der Sprache %s: %q", b.name, path, lng, s))
			}
			if lng != lang.Default && !withProbe && probeFields[f] {
				// quoted text (‘…’) is data, such as column names of the file
				if w := germanMark.FindString(quotedData.ReplaceAllString(s, "")); w != "" {
					found = append(found, fmt.Sprintf("%s %s: deutsches %q in %q", b.name, path, w, s))
				}
			}
		})
	}
	sort.Strings(found)
	found = compactStrings(found)
	if len(found) > 0 {
		t.Errorf("%d texts with raw keys:\n%s", len(found), strings.Join(found, "\n"))
	}
	// The run must really reach the visible texts: conflicts and
	// changes of the preview, error messages, warnings, audit log,
	// gap texts, reasons in the picture and in the graph.
	for _, need := range []string{"POST attrLabel", "POST winnerText", "POST othersText[]", "POST changesText[]",
		"POST error", "POST message", "leere warnings[]", "/api/audit detail", "/api/audit actionLabel",
		"/api/gaps text", "/api/gaps title", "/api/gaps rule", "/api/state text", "/api/picture text",
		"/api/picture via[]", "/api/graph summaryText", "/api/service-accounts typeLabels"} {
		if !seen[need] {
			t.Errorf("field %q not reached, the run covers too little", need)
		}
	}
	if texts < 1200 {
		t.Errorf("only %d texts checked", texts)
	}
	// Language: English comes from the English file (probe translation),
	// German never.
	if !withProbe && probes > 0 || withProbe && probes < 400 {
		t.Errorf("%s: %d of %d texts from the probe translation", lng, probes, texts)
	}
	// counter-check: the test detects German text in an English response
	for _, k := range []string{"gap.capability_unsupported.text", "gap.no_owner.text", "ui.text.empty_data"} {
		if !withProbe && (germanMark.FindString(lang.T(lang.Default, k)) == "" || germanMark.FindString(lang.T("en", k)) != "") {
			t.Errorf("counter-check German word: %q / %q", lang.T(lang.Default, k), lang.T("en", k))
		}
	}
	// counter-check: the test detects a raw key
	var probe []string
	walkTexts(map[string]any{"message": "os_and_version: alt → neu"}, "", func(_, s string) {
		for _, w := range word.FindAllString(s, -1) {
			if forbidden[w] {
				probe = append(probe, w)
			}
		}
	})
	if len(probe) != 1 {
		t.Errorf("counter-check: %v", probe)
	}
}

type namedBody struct{ name, body string }

// keyFields: fields of the responses that carry keys or data and
// are never shown unchanged (the UI translates them with t()).
var keyFields = map[string]bool{
	"key": true, "keys": true, "type": true, "types": true, "attr": true, "attrs": true, "v": true, "src": true,
	"source": true, "sources": true, "status": true, "kind": true, "kinds": true, "severity": true, "role": true,
	"id": true, "ID": true, "target": true, "targets": true, "action": true, "actions": true, "rights": true,
	"lifecycle": true, "effect": true, "value": true, "mode": true, "from": true, "to": true, "relType": true,
	"conflicts": false, "changes": true, "rel": true, "dir": true, "userId": true, "username": true,
	"enum": true, "name": false, "via_key": true, "texts": true, "keyColumn": true, "mapping": true,
	"crit": false, "areas": true, "users": false, "mine": true, "lc": true, "state": true, "maintainers": false,
	"tokenRole": true, "authSource": true, "wirkung": true, "level": true, "expires": true, "at": true,
	"axis": true, "decision": true, "suggestion": true,
	"createdBy": true, "revokedBy": true, "ownerId": true, "contributors": false,
}

// humanFields: fields that always carry text for people, even if the
// value is only one word.
var humanFields = map[string]bool{"attrLabel": true, "message": true, "detail": true, "text": true, "title": true,
	"label": true, "hint": true, "reason": true, "why": true, "winnerText": true, "changesText[]": true, "othersText[]": true,
	"warnings[]": true, "error": true, "roleLabel": true, "actionLabel": true, "hints[]": true}

// probeFields: fields that always come entirely from the language file; in the
// probe translation they carry „[EN] “.
var probeFields = map[string]bool{"attrLabel": true, "actionLabel": true, "roleLabel": true, "title": true, "rule": true,
	"summaryText": true, "changesText[]": true, "warnings[]": true, "error": true, "typeLabels[]": true, "detail": true,
	"winnerText": true, "othersText[]": true, "message": true, "hint": true, "reason": true}

// walkTexts calls fn for each string in a field for people.
// Exceptions: fields from keyFields, the keys of the language file (texts),
// the key table of the UI (keys) and a single „via“ as a
// string (path of a value); „via“ as a list are reasons for people.
func walkTexts(v any, path string, fn func(path, s string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			if k == "keys" || k == "texts" || keyFields[k] && !holdsObjects(sub) {
				continue
			}
			if k == "via" {
				if _, ok := sub.(string); ok {
					continue
				}
			}
			walkTexts(sub, path+"."+k, fn)
		}
	case []any:
		for _, sub := range x {
			walkTexts(sub, path+"[]", fn)
		}
	case string:
		fn(path, x)
	}
}

// holdsObjects reports whether a value is an object or a list with objects; such
// fields are searched even under a key name (such as „kinds“
// of the gap analysis with the gap texts).
func holdsObjects(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		return true
	case []any:
		for _, sub := range x {
			if holdsObjects(sub) {
				return true
			}
		}
	}
	return false
}

// modelKeyWords returns all English keys that have no place in a German
// text. Excluded are keys that are also a word of the
// display text (such as „normal“; „hardware“ in lower case does
// not occur, „import“ is also an audit log action).
func modelKeyWords() map[string]bool {
	out := map[string]bool{}
	add := func(ks ...string) {
		for _, k := range ks {
			out[k] = true
		}
	}
	for _, ty := range model.Types {
		add(ty.ID)
		for _, a := range ty.Attrs {
			add(a.Name)
			add(a.Enum...)
		}
	}
	for _, a := range model.RelAttrs {
		add(a.Name)
		add(a.Enum...)
	}
	add(model.RelTypeNames()...)
	add(model.GapSupport, model.GapCapability, model.GapApplication, model.GapNoRelation, model.GapConflict, model.GapNoOwner, model.GapValidity, model.GapNoBusinessUnit, model.GapRing)
	add(model.SevHigh, model.SevMedium, model.SevLow, model.WriteNew, model.WriteChanged, model.WriteUnchanged, model.WriteError)
	add(model.ManualSource, model.ViaDelivery, model.RoleReader, model.RoleArchitect, model.RoleAdmin, model.RoleMaintainer, model.TokenRead, model.TokenDeliver, model.KindService)
	add(store.MaintAccount, model.MaintUnit)
	for _, a := range accounts.AuditActions {
		add(a)
	}
	for a := range accounts.Rights {
		add(string(a))
	}
	// also words of the display text or data of the sample company
	for _, w := range []string{"normal", "import", "standard", "test", "name", "version", "status", "hardware", "ring", "support", "conflict", "backup", "view"} {
		delete(out, w)
	}
	return out
}

func compactStrings(s []string) []string {
	var out []string
	for i, x := range s {
		if i == 0 || x != s[i-1] {
			out = append(out, x)
		}
	}
	return out
}

func userByName(t *testing.T, r store.Repository, name string) *model.User {
	t.Helper()
	var u *model.User
	testkit.View(t, r, func(tx store.Tx) (err error) {
		u, err = tx.UserByName(name)
		return err
	})
	if u == nil {
		t.Fatalf("account %s missing", name)
	}
	return u
}

var _ http.Handler
