package server

import (
	"archive/zip"
	"bytes"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
	"github.com/sandbox-works/openeam/internal/importer"
	"github.com/sandbox-works/openeam/internal/model"
	"github.com/sandbox-works/openeam/internal/store"
	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// templateLangs lists the languages of the templates (built-in language files;
// like tmplLangs in importer_test.go).
var templateLangs = []string{lang.Default, "en"}

// writeTemplates: go test -run TestTemplateFilesCurrent <package folder> -args -write-templates
// (rewriteCmd gives the command with the right folder)
// rewrites the files under testdata/templates/.
var writeTemplates = flag.Bool("write-templates", false, "rewrite the import templates under testdata/templates/")

// zipParts returns the content of all parts of an xlsx archive. The content is
// compared, not the packed bytes, so that another Go version with
// different compression does not break the test.
func zipParts(t *testing.T, b []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(body)
	}
	return out
}

// rewriteCmd returns the command to rewrite the templates, with this test's
// folder from the root folder.
func rewriteCmd(t *testing.T) string {
	wd, _ := os.Getwd()
	rel, err := filepath.Rel(testkit.Root(t), wd)
	if err != nil {
		rel = "."
	}
	if rel != "." {
		rel = "./" + filepath.ToSlash(rel)
	}
	return "go test -run TestTemplateFilesCurrent " + rel + " -args -write-templates"
}

// TestTemplateFilesCurrent checks that the files under testdata/templates/ are
// the ones the program produces today.
func TestTemplateFilesCurrent(t *testing.T) {
	files := map[string]bool{}
	for _, lng := range templateLangs {
		for _, tp := range importer.Templates {
			path := testkit.Path(t, "testdata", "templates", tp.FileName(lng))
			if files[path] {
				t.Errorf("%s: two templates with the same file name", path)
			}
			files[path] = true
			b, err := tp.Build(lng)
			if err != nil {
				t.Fatal(err)
			}
			if *writeTemplates {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, b, 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			old, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v; rewrite with: %s", err, rewriteCmd(t))
			}
			want, got := zipParts(t, b), zipParts(t, old)
			if len(want) != len(got) {
				t.Errorf("%s: %d parts, would produce %d", path, len(got), len(want))
			}
			for name, body := range want {
				if got[name] != body {
					t.Errorf("%s: part %s is outdated; rewrite with: %s", path, name, rewriteCmd(t))
				}
			}
		}
	}
	// no leftover files
	if !*writeTemplates {
		entries, _ := os.ReadDir(testkit.Path(t, "testdata", "templates"))
		for _, e := range entries {
			if !files[testkit.Path(t, "testdata", "templates", e.Name())] {
				t.Errorf("testdata/templates/%s belongs to no template", e.Name())
			}
		}
	}
}

// TestTemplateDownload: GET /api/templates returns the template as a file
// to download; an unknown level gives 400.
func TestTemplateDownload(t *testing.T) {
	sv := &Server{repo: testkit.NewRepo(t)}
	h := loggedIn(t, sv, model.RoleArchitect)
	for _, tp := range importer.Templates {
		rec := call(h, "GET", "/api/templates?level="+tp.ID, "", nil)
		want, _ := tp.Build(lang.Default)
		if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Fatalf("%s: %d, %d Byte", tp.ID, rec.Code, rec.Body.Len())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
			t.Errorf("%s: Content-Type %q", tp.ID, ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="`+tp.FileName(lang.Default)+`"` {
			t.Errorf("%s: Content-Disposition %q", tp.ID, cd)
		}
		// English: by the browser, by lang=…, by the account
		wantEN, _ := tp.Build("en")
		for name, rq := range map[string]struct {
			path string
			prep func(*http.Request)
		}{
			"Browser": {"/api/templates?level=" + tp.ID, func(r *http.Request) { r.Header.Set("Accept-Language", "en-GB,en;q=0.9") }},
			"lang":    {"/api/templates?level=" + tp.ID + "&lang=en", nil},
		} {
			rec := call(h, "GET", rq.path, "", rq.prep)
			if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), wantEN) {
				t.Errorf("%s English (%s): %d, %d bytes", tp.ID, name, rec.Code, rec.Body.Len())
			}
			if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="`+tp.FileName("en")+`"` {
				t.Errorf("%s English (%s): Content-Disposition %q", tp.ID, name, cd)
			}
		}
		// lang=… takes precedence over the browser
		if rec := call(h, "GET", "/api/templates?level="+tp.ID+"&lang=de", "", func(r *http.Request) { r.Header.Set("Accept-Language", "en") }); !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("%s: lang=de not before the browser", tp.ID)
		}
	}
	if importer.TmplSimple.FileName("en") == importer.TmplSimple.FileName(lang.Default) {
		t.Errorf("English file name same as the German one")
	}
	if rec := call(h, "GET", "/api/templates?level=voll", "", nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), "simple, standard") {
		t.Errorf("unknown level: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(loggedIn(t, sv, model.RoleReader), "GET", "/api/templates?level=simple", "", nil); rec.Code != 403 {
		t.Errorf("reader: %d", rec.Code)
	}
}

// TestTemplateAPIImport: a template goes through POST /api/v1/imports without
// a stored and without a sent mapping (mapping
// ‘template’); a stored mapping takes precedence.
func TestTemplateAPIImport(t *testing.T) {
	f := v1Setup(t)
	_, all := v1Key(t, f.r, f.adm, accounts.NewTokenRequest{UserID: f.delAcc.ID, Label: "Vorlagen", Role: model.TokenDeliver, Source: "Monitoring"})
	for _, lng := range templateLangs {
		for _, tp := range importer.Templates {
			b, err := tp.Build(lng)
			if err != nil {
				t.Fatal(err)
			}
			var res APIImportResult
			code, raw := importVia(t, f.h, all, map[string]string{"sheet": "all", "preview": "true"}, tp.FileName(lng), b, &res)
			if code != 200 || len(res.Sheets) != len(tp.Sheets) || res.Errors != 0 {
				t.Fatalf("%s/%s: %d %s", lng, tp.ID, code, raw)
			}
			for _, s := range res.Sheets {
				if s.Mapping != model.MapTemplate {
					t.Errorf("%s/%s/%s: mapping %q, want ‘template’", lng, tp.ID, s.Sheet, s.Mapping)
				}
			}
		}
	}
	// stored mapping takes precedence
	ts := importer.TmplSimple.Sheets[0]
	if err := f.r.Update(func(tx store.Tx) error {
		return tx.SetMapping(importer.MappingKey(ts.Target, ts.Headers(lang.Default)), map[string]string{"\x00key": ts.Header(lang.Default, importer.TmplKeyCol), lang.AttrLabel(lang.Default, model.AttrName): model.AttrName})
	}); err != nil {
		t.Fatal(err)
	}
	b, _ := importer.TmplSimple.Build(lang.Default)
	var res APIImportResult
	if code, raw := importVia(t, f.h, all, map[string]string{"sheet": ts.Name(lang.Default), "preview": "true"}, importer.TmplSimple.FileName(lang.Default), b, &res); code != 200 ||
		res.Sheets[0].Mapping != model.MapSaved {
		t.Errorf("stored mapping: %d %s", code, raw)
	}
}
