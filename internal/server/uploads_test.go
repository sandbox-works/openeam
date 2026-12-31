package server

// Tests of the upload limits (uploads.go): uploads per account, memory of all
// uploads, lifetime and cleanup on a timer, the same limits for POST
// /api/v1/imports, 413 for a file beyond the read limits.

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
)

// hugeRowXLSX is the small file of the review: one cell in row 300 000 000.
func hugeRowXLSX(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="A" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="300000000"><c r="A300000000" t="inlineStr"><is><t>x</t></is></c></row></sheetData></worksheet>`,
	} {
		w, _ := z.Create(name)
		w.Write([]byte(body))
	}
	z.Close()
	return b.Bytes()
}

// uploadRaw uploads in the UI and returns the response.
func uploadRaw(h http.Handler, filename string, data []byte, t *testing.T) (int, string, http.Header) {
	t.Helper()
	body, ct := multipartBody(t, nil, filename, data)
	rec := call(h, "POST", "/api/import/upload", body, func(r *http.Request) { r.Header.Set("Content-Type", ct) })
	return rec.Code, rec.Body.String(), rec.Header()
}

// kept reports whether upload id is still held.
func kept(sv *Server, id string) bool {
	s := sv.uploadStore()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.items[id] != nil
}

// TestUploadPerAccount: an account keeps at most two uploads; a third one
// replaces its oldest, uploads of other accounts stay.
func TestUploadPerAccount(t *testing.T) {
	f := v1Setup(t)
	csv := testFile(t, "quelle-monitoring.csv")
	anna := asUser(t, f.h, f.r, "anna", model.RoleArchitect)
	bernd := asUser(t, f.h, f.r, "bernd", model.RoleArchitect)
	b1 := uiUpload(t, bernd, "quelle-monitoring.csv", csv)
	a1 := uiUpload(t, anna, "quelle-monitoring.csv", csv)
	time.Sleep(2 * time.Millisecond)
	a2 := uiUpload(t, anna, "quelle-monitoring.csv", csv)
	time.Sleep(2 * time.Millisecond)
	a3 := uiUpload(t, anna, "quelle-monitoring.csv", csv)
	if kept(f.sv, a1) || !kept(f.sv, a2) || !kept(f.sv, a3) || !kept(f.sv, b1) || f.sv.uploadStore().count() != 3 {
		t.Fatalf("kept: a1 %v a2 %v a3 %v b1 %v, %d uploads", kept(f.sv, a1), kept(f.sv, a2), kept(f.sv, a3), kept(f.sv, b1), f.sv.uploadStore().count())
	}
	// the replaced upload is gone for the import as well
	rec := call(anna, "POST", "/api/import/preview", `{"uploadId":"`+a1+`","sheet":"CSV","target":"update","keyColumn":"Kennung","mapping":{},"source":"x","priority":40}`, nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "nicht mehr vorhanden") {
		t.Errorf("replaced upload: %d %s", rec.Code, rec.Body.String())
	}
}

// TestUploadTotalMemory: all uploads together get at most the memory of
// the limit (429 with Retry-After, the text in the language of the
// request); one file that alone needs more gets 413; a file larger than
// the request limit gets 413.
func TestUploadTotalMemory(t *testing.T) {
	f := v1Setup(t)
	csv := testFile(t, "quelle-monitoring.csv")
	sh, err := importer.ReadSheets("quelle-monitoring.csv", csv)
	if err != nil {
		t.Fatal(err)
	}
	size := uploadSize(sh)
	lim := defaultUploadLimits
	lim.total = size + size/2
	f.sv.uploads = newUploadStore(lim)
	anna := asUser(t, f.h, f.r, "anna", model.RoleArchitect)
	bernd := asUser(t, f.h, f.r, "bernd", model.RoleArchitect)
	uiUpload(t, anna, "quelle-monitoring.csv", csv)
	code, body, hdr := uploadRaw(bernd, "quelle-monitoring.csv", csv, t)
	if code != 429 || hdr.Get("Retry-After") == "" || !strings.Contains(body, "Speicher für hochgeladene Dateien ist gerade voll") {
		t.Errorf("second upload: %d %s", code, body)
	}
	// in English after Accept-Language
	bodyMP, ct := multipartBody(t, nil, "quelle-monitoring.csv", csv)
	rec := call(bernd, "POST", "/api/import/upload", bodyMP, func(r *http.Request) {
		r.Header.Set("Content-Type", ct)
		r.Header.Set("Accept-Language", "en")
	})
	if rec.Code != 429 || !strings.Contains(rec.Body.String(), "memory for uploaded files is full") {
		t.Errorf("English: %d %s", rec.Code, rec.Body.String())
	}

	lim.total = size / 2
	f.sv.uploads = newUploadStore(lim)
	if code, body, _ := uploadRaw(anna, "quelle-monitoring.csv", csv, t); code != 413 || !strings.Contains(body, "mehr Speicher") {
		t.Errorf("file alone too large: %d %s", code, body)
	}
	lim = defaultUploadLimits
	lim.file = 1 << 10
	f.sv.uploads = newUploadStore(lim)
	if code, body, _ := uploadRaw(anna, "gross.csv", bytes.Repeat([]byte("a;b\n"), 1000), t); code != 413 || !strings.Contains(body, "zu groß") {
		t.Errorf("request too large: %d %s", code, body)
	}
}

// TestUploadReadLimit: the file of the review is refused with 413 in the UI
// and over /api/v1, and the server keeps answering.
func TestUploadReadLimit(t *testing.T) {
	f := v1Setup(t)
	anna := asUser(t, f.h, f.r, "anna", model.RoleArchitect)
	data := hugeRowXLSX(t)
	if code, body, _ := uploadRaw(anna, "bombe.xlsx", data, t); code != 413 || !strings.Contains(body, "Zeilennummer") {
		t.Errorf("UI: %d %s", code, body)
	}
	code, raw := importVia(t, f.h, f.deliver, map[string]string{"target": "update"}, "bombe.xlsx", data, nil)
	wantCode(t, "v1", code, raw, 413, "payload_too_large")
	if rec := call(f.h, "GET", "/api/v1/health", "", nil); rec.Code != 200 {
		t.Errorf("health: %d", rec.Code)
	}
	if f.sv.uploadStore().count() != 0 || f.sv.uploadStore().busy != 0 || len(f.sv.uploadStore().running) != 0 {
		t.Errorf("something left: %+v", f.sv.uploadStore())
	}
}

// TestV1ImportLimits: file imports over /api/v1 count against the same
// memory and run at most twice at the same time per account (429).
func TestV1ImportLimits(t *testing.T) {
	f := v1Setup(t)
	csv := testFile(t, "quelle-monitoring.csv")
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "Monitoring alle Typen", Role: model.TokenDeliver, Source: "Monitoring"})
	s := f.sv.uploadStore()
	s1, _ := s.begin(f.delAcc.ID)
	s2, _ := s.begin(f.delAcc.ID)
	code, raw := importVia(t, f.h, all, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, nil)
	wantCode(t, "two running", code, raw, 429, "rate_limited")
	s1.done()
	s2.done()
	s1.done() // twice changes nothing

	sh, _ := importer.ReadSheets("quelle-monitoring.csv", csv)
	lim := defaultUploadLimits
	lim.total = uploadSize(sh) + 10
	f.sv.uploads = newUploadStore(lim)
	anna := asUser(t, f.h, f.r, "anna", model.RoleArchitect)
	uiUpload(t, anna, "quelle-monitoring.csv", csv)
	code, raw = importVia(t, f.h, all, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, nil)
	wantCode(t, "memory full", code, raw, 429, "rate_limited")
	// without the upload: mapping_missing as before, nothing reserved after
	f.sv.uploads = newUploadStore(lim)
	code, raw = importVia(t, f.h, all, map[string]string{"target": "update"}, "quelle-monitoring.csv", csv, nil)
	wantCode(t, "free", code, raw, 400, "mapping_missing")
	if s := f.sv.uploadStore(); s.busy != 0 || len(s.running) != 0 {
		t.Errorf("reserved after the import: %d %v", s.busy, s.running)
	}
}

// TestUploadCleanupOnTimer: expired uploads go without a new upload, by
// the timer of WatchUploads, which ends with its context; an expired
// upload is gone for the import even before the timer.
func TestUploadCleanupOnTimer(t *testing.T) {
	sv := &Server{}
	lim := defaultUploadLimits
	lim.ttl, lim.sweep = 50*time.Millisecond, 5*time.Millisecond
	sv.uploads = newUploadStore(lim)
	s := sv.uploads
	if err := s.put("a", &Upload{UserID: "u1", Size: 10}); err != nil {
		t.Fatal(err)
	}
	if s.get("a", "u1", 0) == nil || s.get("a", "u2", 0) != nil || s.get("a", "u1", 7) != nil {
		t.Fatal("get checks account and tenant")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { sv.WatchUploads(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for s.count() > 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if s.count() != 0 {
		t.Fatal("expired upload not removed by the timer")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("WatchUploads did not end with its context")
	}
	// expired but not yet swept: not handed out any more
	s.lim.ttl = time.Minute
	s.set("b", &Upload{UserID: "u1", Created: time.Now().Add(-2 * time.Minute)})
	if s.get("b", "u1", 0) != nil {
		t.Error("expired upload handed out")
	}
	if defaultUploadLimits.ttl != 30*time.Minute || defaultUploadLimits.perAccount != 2 || defaultUploadLimits.total != 256<<20 {
		t.Errorf("limits of the program changed: %+v", defaultUploadLimits)
	}
}
