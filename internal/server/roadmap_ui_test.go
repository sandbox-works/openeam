package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/web"
)

// funcBody returns the source of a top-level JavaScript function in
// web/app.js, from its first line up to the closing brace at line start.
func funcBody(t *testing.T, src, head string) string {
	t.Helper()
	i := strings.Index(src, head)
	if i < 0 {
		t.Fatalf("%s missing in web/app.js", head)
	}
	body := src[i:]
	return body[:strings.Index(body, "\n}\n")]
}

// TestRoadmapFiltersOwn: the filters of the roadmap share nothing with the
// filters of the map (F) and read only stored fields and the 'serves'
// relationships. A static check of web/app.js; the behaviour was checked in
// Firefox and Chromium.
func TestRoadmapFiltersOwn(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	body := funcBody(t, src, "function roadmapFilter(")
	if regexp.MustCompile(`\bF\.`).MatchString(body) {
		t.Error("roadmapFilter uses the map filters F")
	}
	for _, want := range []string{"RM.q", "RM.goal", "RM.adm", "RM.from", "RM.to", "RM.status", "RM.resp", "K.attr.adm_phase"} {
		if !strings.Contains(body, want) {
			t.Errorf("roadmapFilter: %q missing", want)
		}
	}
	if !strings.Contains(src, "const goalsOf = p => (outR[p.key] || []).filter(r => r.type === K.rel.serves)") {
		t.Error("goalsOf must read the 'serves' relationships as stored")
	}
}

// TestRoadmapGroups: groups read only stored fields and the 'serves'
// relationships, the grouping is remembered per browser and every access to
// the browser storage is guarded (blocked storage must not break the roadmap).
func TestRoadmapGroups(t *testing.T) {
	b, err := fs.ReadFile(web.Files, "app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	body := funcBody(t, src, "function roadmapGroups(")
	if regexp.MustCompile(`\bF\.`).MatchString(body) {
		t.Error("roadmapGroups uses the map filters F")
	}
	for _, want := range []string{"goalsOf(e)", "K.attr.status", "K.attr.responsible", "K.attr.adm_phase", "RM_NONE"} {
		if !strings.Contains(body, want) {
			t.Errorf("roadmapGroups: %q missing", want)
		}
	}
	for _, line := range strings.Split(src, "\n") {
		if strings.Contains(line, "localStorage.") && !strings.Contains(line, "try {") {
			t.Errorf("localStorage outside try: %s", strings.TrimSpace(line))
		}
	}
	if !strings.Contains(src, "const RM_GROUP_KEY = 'ea.roadmap.group';") {
		t.Error("grouping is not remembered per browser")
	}
}
