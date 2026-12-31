package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestArchives packs a stand-in for the program for every system: all files
// are there in one folder, the program may be run, the instructions fit the
// system, and the same input gives the same archive.
func TestArchives(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(bin, []byte("program"), 0o755); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC)
	for _, tg := range targets {
		files, err := contents("../..", tg, "1.2.3", bin)
		if err != nil {
			t.Fatal(err)
		}
		data, err := pack(tg, "1.2.3", files, when)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := pack(tg, "1.2.3", files, when); err != nil || !bytes.Equal(data, again) {
			t.Errorf("%s: packed twice, different archives (%v)", tg.name, err)
		}
		got := unpack(t, tg.archive("1.2.3"), data)
		dir := "openeam-1.2.3-" + tg.goos + "-" + tg.goarch + "/"
		want := []string{tg.program(), "LIESMICH.txt", "README.txt", "LICENSE", "NOTICE", "THIRD-PARTY-NOTICES.md"}
		for _, s := range sampleFiles {
			want = append(want, "nordwind/"+s)
		}
		if len(got) != len(want) {
			t.Errorf("%s: %d files, want %d", tg.name, len(got), len(want))
		}
		for _, w := range want {
			f, ok := got[dir+w]
			if !ok || len(f.data) == 0 {
				t.Errorf("%s: %s missing or empty", tg.name, w)
			}
			if f.exec != (w == tg.program()) {
				t.Errorf("%s: %s may be run: %v", tg.name, w, f.exec)
			}
		}
		for _, name := range []string{"LIESMICH.txt", "README.txt"} {
			text := string(got[dir+name].data)
			for _, w := range []string{"1.2.3", tg.program(), "http://127.0.0.1:8080", "THIRD-PARTY-NOTICES.md"} {
				if !strings.Contains(text, w) {
					t.Errorf("%s %s without %q", tg.name, name, w)
				}
			}
			if strings.Contains(text, "{{") || strings.Contains(text, "<no value>") {
				t.Errorf("%s %s: placeholder left", tg.name, name)
			}
			if strings.Contains(text, "\r\n") != (tg.goos == "windows") {
				t.Errorf("%s %s: wrong line ends", tg.name, name)
			}
			note := map[string]string{"LIESMICH.txt": "noch nicht geprüft", "README.txt": "not yet tested"}[name]
			if strings.Contains(text, note) != tg.unchecked {
				t.Errorf("%s %s: note on an untested system wrong", tg.name, name)
			}
		}
	}
}

// unpack reads an archive back, as a user would.
func unpack(t *testing.T, name string, data []byte) map[string]file {
	t.Helper()
	out := map[string]file{}
	if strings.HasSuffix(name, ".zip") {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			out[f.Name] = file{f.Name, b, f.Mode()&0o100 != 0}
		}
		return out
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if h.Uname != "" || h.Gname != "" || h.Uid != 0 {
			t.Errorf("%s names an account of this computer", h.Name)
		}
		out[h.Name] = file{h.Name, b, h.Mode&0o100 != 0}
	}
}

// TestSampleFilesComplete: every Nordwind file in testdata/ travels with the
// program.
func TestSampleFilesComplete(t *testing.T) {
	for _, pattern := range []string{"nordwind-*.xlsx", "quelle-*.csv"} {
		m, err := filepath.Glob(filepath.Join("..", "..", "testdata", pattern))
		if err != nil || len(m) == 0 {
			t.Fatalf("%s: %v %v", pattern, m, err)
		}
		for _, p := range m {
			if !slices.Contains(sampleFiles, filepath.Base(p)) {
				t.Errorf("%s is missing in sampleFiles", filepath.Base(p))
			}
		}
	}
}
