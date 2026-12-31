package server

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/sandbox-works/openeam/internal/oplog"
	"github.com/sandbox-works/openeam/internal/store"
)

// hookBody is a request body that runs hook at its first read: after the
// checks of session, tenant and right, before the transaction.
type hookBody struct {
	io.Reader
	once sync.Once
	hook func()
}

func (b *hookBody) Read(p []byte) (int, error) {
	b.once.Do(b.hook)
	return b.Reader.Read(p)
}

// callDuring sends a JSON request whose body runs hook at its first read.
func callDuring(h http.Handler, method, path, body string, hook func(), prep func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, &hookBody{Reader: strings.NewReader(body), hook: hook})
	req.Header.Set("Content-Type", "application/json")
	if prep != nil {
		prep(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestTenantClosedDuringRequest: the tenant is archived, deleted or becomes
// unavailable while a write of the UI runs, between the check of the
// session and the transaction. The answer is the one of /api/v1 (409 for
// archived and deleted, 503 for unavailable), never 500 with an entry
// ui_error in the operations log, and nothing is stored. With -short the
// archived tenant gets all requests, the deleted and the unavailable one
// only v1, element and import (16 of 30 cases).
func TestTenantClosedDuringRequest(t *testing.T) {
	var logs bytes.Buffer
	oplog.Setup(&logs, "text")
	t.Cleanup(func() { oplog.Setup(os.Stderr, "text") })

	const upload = "UPLOAD" // replaced by the ID of an upload
	single := `{"uploadId":"` + upload + `","sheet":"CSV","target":"application","keyColumn":"Kennung","mapping":{"Name":"name"},"source":"liste","priority":40}`
	batch := `{"uploadId":"` + upload + `","source":"liste","priority":40,"items":[{"sheet":"CSV","target":"application","keyColumn":"Kennung","mapping":{"Name":"name"}}]}`
	requests := []struct{ name, method, path, body string }{
		{"v1", "PUT", "/api/v1/elements/N-1", `{"type":"application","attrs":{"name":"Neu"}}`},
		{"element", "POST", "/api/manual/element", `{"type":"application","key":"N-1","name":"Neu"}`},
		{"attr", "POST", "/api/manual/attr", `{"key":"A-1","attr":"name","value":"Neu"}`},
		{"attr preview", "POST", "/api/manual/attr", `{"key":"V-1","attr":"end","value":"2027-03-01","preview":true}`},
		{"dates", "POST", "/api/manual/dates", `{"key":"V-1","start":"2027-01-01","end":"2027-02-01"}`},
		{"dates preview", "POST", "/api/manual/dates", `{"key":"V-1","start":"2027-01-01","end":"2027-02-01","preview":true}`},
		{"import preview", "POST", "/api/import/preview", single},
		{"import", "POST", "/api/import/commit", single},
		{"batch preview", "POST", "/api/import/batch/preview", batch},
		{"batch", "POST", "/api/import/batch/commit", batch},
	}
	for _, c := range []struct {
		name         string
		status       int
		codeV1, inUI string
		close        func(t *testing.T, e *archiveEnv)
	}{
		{"archived", 409, `"code":"tenant_archived"`, `"tenantArchived":true`, func(t *testing.T, e *archiveEnv) {
			if r := e.step("archive", 1, ""); r.code != 200 {
				t.Errorf("archive: %+v", r)
			}
		}},
		{"deleted", 409, `"code":"tenant_archived"`, `"tenantArchived":true`, func(t *testing.T, e *archiveEnv) {
			if r := e.step("archive", 1, ""); r.code != 200 {
				t.Errorf("archive: %+v", r)
			}
			if r := e.step("delete", 1, `,"name":"Alpha"`); r.code != 200 {
				t.Errorf("delete: %+v", r)
			}
		}},
		{"unavailable", 503, `"code":"tenant_unavailable"`, "nicht verfügbar", func(t *testing.T, e *archiveEnv) {
			e.pool.Close()
		}},
	} {
		for _, q := range requests {
			if testing.Short() && c.name != "archived" && q.name != "v1" && q.name != "element" && q.name != "import" {
				continue
			}
			t.Run(c.name+"/"+q.name, func(t *testing.T) {
				e := newArchiveEnv(t)
				if rec := call(e.ha, "POST", "/api/manual/element", `{"type":"initiative","key":"V-1","name":"Vorhaben"}`, nil); rec.Code != 200 {
					t.Fatalf("initiative: %d %s", rec.Code, rec.Body.String())
				}
				h, want := e.ha, c.inUI
				var prep func(*http.Request)
				if q.name == "v1" {
					h, want, prep = e.h, c.codeV1, keyAuth(e.deliver)
				}
				body := q.body
				if strings.Contains(body, upload) {
					body = strings.Replace(body, upload, uiUpload(t, e.ha, "liste.csv", []byte("Kennung;Name\nN-1;Neu\n")), 1)
				}
				file, _ := store.TenantPath(e.dir, 1)
				var before []byte
				ran := false
				logs.Reset()
				rec := callDuring(h, q.method, q.path, body, func() {
					ran = true
					c.close(t, e)
					before, _ = os.ReadFile(file)
				}, prep)
				if !ran {
					t.Fatalf("the request ended before its body was read: %d %s", rec.Code, rec.Body.String())
				}
				if rec.Code != c.status || !strings.Contains(rec.Body.String(), want) {
					t.Errorf("%d %s, want %d with %s", rec.Code, rec.Body.String(), c.status, want)
				}
				if l := logs.String(); strings.Contains(l, "ui_error") || strings.Contains(l, "api_error") {
					t.Errorf("operations log: %s", l)
				}
				if after, _ := os.ReadFile(file); !bytes.Equal(after, before) || (len(before) == 0) != (c.name == "deleted") {
					t.Errorf("data file changed: %d bytes, before %d", len(after), len(before))
				}
			})
		}
	}
}
