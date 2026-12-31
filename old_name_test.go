package main

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
	"github.com/sandbox-works/openeam/lang"
)

// oldNameIn returns the parts of a file that hold the earlier name of the
// program, in any case: the file itself or a part of an Excel file.
func oldNameIn(name string, data []byte) (places []string, err error) {
	old := []byte("kam" + "bei") // in two parts: this file is checked as well
	if bytes.Contains(bytes.ToLower(data), old) {
		places = append(places, name)
	}
	if !strings.HasSuffix(name, ".xlsx") {
		return places, nil
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, err
		}
		if bytes.Contains(bytes.ToLower(b), old) {
			places = append(places, name+" ("+f.Name+")")
		}
	}
	return places, nil
}

// TestNoOldName: the earlier name of the program stands in no file of the
// repository and in no file name, also not in Go files, tests and Excel
// files. There are no exceptions.
func TestNoOldName(t *testing.T) {
	for _, rel := range testkit.RepoFiles(t) {
		if strings.Contains(strings.ToLower(rel), "kam"+"bei") {
			t.Errorf("file name %s", rel)
		}
		data, err := os.ReadFile(testkit.Path(t, rel))
		if err != nil {
			t.Fatal(err)
		}
		places, err := oldNameIn(rel, data)
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		for _, p := range places {
			t.Errorf("earlier name in %s", p)
		}
	}
}

// TestNameAndSubtitle: name and subtitle are the same in both languages,
// and the version, the help and the title of the API description show both.
func TestNameAndSubtitle(t *testing.T) {
	for _, lng := range []string{"de", "en"} {
		subtitle := lang.T(lng, "ui.label.subtitle")
		if n := lang.T(lng, "ui.heading.app"); n != "OpenEAM" || subtitle != "Enterprise Architecture Management" {
			t.Errorf("%s: %q %q", lng, n, subtitle)
		}
		for _, key := range []string{"cli.version", "cli.help.intro", "spec.info.title"} {
			if s := lang.T(lng, key); !strings.HasPrefix(s, "OpenEAM") || !strings.Contains(s, "{subtitle}") {
				t.Errorf("%s %s: %q", lng, key, s)
			}
		}
	}
}
