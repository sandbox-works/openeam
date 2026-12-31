// Package main is the command release: it builds the archives of a version
// for all systems, with checksums. It is a tool for developers only and part
// of no program file. It sets no tag and uploads nothing.
//
//	go run ./tools/release 1.2.3
//
// The result is a folder dist/openeam-1.2.3 with one archive per system (zip
// for Windows and macOS, tar.gz for Linux) and SHA256SUMS. Each archive holds
// the program, the licence files, the Nordwind sample data and short
// instructions in German and English. Neither zip nor tar need to be
// installed.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"text/template"
	"time"
)

// target is a system a version is built for. Unchecked: nobody has started
// the program there yet, and the instructions say so.
type target struct {
	goos, goarch string
	name         string // for people
	unchecked    bool
}

// targets are the systems of a release, the only list of them.
var targets = []target{
	{goos: "windows", goarch: "amd64", name: "Windows"},
	{goos: "darwin", goarch: "arm64", name: "macOS (Apple)", unchecked: true},
	{goos: "darwin", goarch: "amd64", name: "macOS (Intel)", unchecked: true},
	{goos: "linux", goarch: "amd64", name: "Linux"},
	{goos: "linux", goarch: "arm64", name: "Linux (ARM)", unchecked: true},
}

// program returns the name of the program file.
func (t target) program() string {
	n := "openeam-" + t.goos + "-" + t.goarch
	if t.goos == "windows" {
		n += ".exe"
	}
	return n
}

// archive returns the name of the archive.
func (t target) archive(version string) string {
	n := "openeam-" + version + "-" + t.goos + "-" + t.goarch
	if t.goos == "linux" {
		return n + ".tar.gz"
	}
	return n + ".zip"
}

// licenceFiles travel with every copy of the program.
var licenceFiles = []string{"LICENSE", "NOTICE", "THIRD-PARTY-NOTICES.md"}

// sampleFiles is the Nordwind sample data in both languages, in the folder
// nordwind of the archive.
var sampleFiles = []string{
	"nordwind-beispieldaten.xlsx", "nordwind-fachbereiche.xlsx", "nordwind-stakeholder.xlsx", "quelle-monitoring.csv",
	"nordwind-beispieldaten.en.xlsx", "nordwind-fachbereiche.en.xlsx", "nordwind-stakeholder.en.xlsx", "quelle-monitoring.en.csv",
}

//go:embed LIESMICH.txt README.txt
var instructions embed.FS

// file is one file of an archive.
type file struct {
	name string
	data []byte
	exec bool
}

// versionRE: a version number as in docs/versionen.md.
var versionRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func main() {
	dirty := flag.Bool("dirty", false, "also build with uncommitted changes (for trying out only)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "go run ./tools/release [-dirty] <version>, for example 1.2.3")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 || !versionRE.MatchString(flag.Arg(0)) {
		flag.Usage()
		os.Exit(2)
	}
	if err := release(flag.Arg(0), *dirty); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

// release builds everything into dist/openeam-<version>.
func release(version string, dirty bool) error {
	if _, err := os.Stat("tools/release/main.go"); err != nil {
		return errors.New("start it in the root folder of the repository")
	}
	status, err := output("git", "status", "--porcelain")
	if err != nil {
		return err
	}
	if status != "" && !dirty {
		return fmt.Errorf("uncommitted changes, so the version would not match a commit:\n%s", status)
	}
	stamp, err := output("git", "log", "-1", "--format=%ct")
	if err != nil {
		return err
	}
	sec, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return err
	}
	when := time.Unix(sec, 0).UTC() // the same commit gives the same archives

	out := filepath.Join("dist", "openeam-"+version)
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("%s exists already; remove it first", out)
	}
	work, err := os.MkdirTemp("", "openeam-release-")
	if err != nil {
		return err
	}
	defer func() { // only the files made here, then the empty folder
		for _, t := range targets {
			os.Remove(filepath.Join(work, t.program()))
		}
		os.Remove(work)
	}()

	var sums strings.Builder
	archives := map[string][]byte{}
	tried := false
	for _, t := range targets {
		bin := filepath.Join(work, t.program())
		if err := build(t, version, bin); err != nil {
			return err
		}
		if t.goos == runtime.GOOS && t.goarch == runtime.GOARCH {
			if err := checkVersion(bin, version); err != nil {
				return err
			}
			tried = true
		}
		files, err := contents(".", t, version, bin)
		if err != nil {
			return err
		}
		data, err := pack(t, version, files, when)
		if err != nil {
			return err
		}
		archives[t.archive(version)] = data
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), t.archive(version))
		fmt.Printf("%-40s %5.1f MB\n", t.archive(version), float64(len(data))/1e6)
	}
	if !tried {
		return fmt.Errorf("no program for this system (%s/%s), so the version number could not be checked", runtime.GOOS, runtime.GOARCH)
	}
	// only now, so that a failed run leaves nothing that looks finished
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	archives["SHA256SUMS"] = []byte(sums.String())
	for name, data := range archives {
		if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("version %s checked on %s/%s; files in %s\n", version, runtime.GOOS, runtime.GOARCH, out)
	return nil
}

// output runs a command and returns what it prints.
func output(name string, args ...string) (string, error) {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(b)), nil
}

// build builds the program of a system without a C compiler and without the
// paths of this computer, and checks that the file is for that system.
func build(t target, version, bin string) error {
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.version="+version, "-o", bin, ".")
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0", "GOOS="+t.goos, "GOARCH="+t.goarch)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build for %s/%s: %w", t.goos, t.goarch, err)
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return err
	}
	want := map[string]string{"GOOS": t.goos, "GOARCH": t.goarch, "CGO_ENABLED": "0", "-trimpath": "true"}
	for _, s := range info.Settings {
		if w, ok := want[s.Key]; ok && w == s.Value {
			delete(want, s.Key)
		}
	}
	if len(want) > 0 {
		return fmt.Errorf("%s was not built with %v", bin, want)
	}
	return nil
}

// checkVersion starts the program and checks the version it reports.
func checkVersion(bin, version string) error {
	got, err := output(bin, "-version")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(got, "OpenEAM "+version+" ") {
		return fmt.Errorf("the program reports %q instead of version %s", got, version)
	}
	return nil
}

// contents returns the files of the archive of a system; root is the root
// folder of the repository.
func contents(root string, t target, version, bin string) ([]file, error) {
	var out []file
	add := func(name, from string, exec bool) error {
		b, err := os.ReadFile(from)
		if err != nil {
			return err
		}
		out = append(out, file{name, b, exec})
		return nil
	}
	if err := add(t.program(), bin, true); err != nil {
		return nil, err
	}
	for _, name := range []string{"LIESMICH.txt", "README.txt"} {
		b, err := instruction(name, t, version)
		if err != nil {
			return nil, err
		}
		out = append(out, file{name, b, false})
	}
	for _, name := range licenceFiles {
		if err := add(name, filepath.Join(root, name), false); err != nil {
			return nil, err
		}
	}
	for _, name := range sampleFiles {
		if err := add("nordwind/"+name, filepath.Join(root, "testdata", name), false); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// instruction returns the short instructions for a system; for Windows with
// the line ends its editor expects.
func instruction(name string, t target, version string) ([]byte, error) {
	tpl, err := template.ParseFS(instructions, name)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = tpl.Execute(&b, map[string]any{"version": version, "os": t.goos, "system": t.name, "program": t.program(), "unchecked": t.unchecked})
	if err != nil {
		return nil, err
	}
	if t.goos == "windows" {
		return bytes.ReplaceAll(b.Bytes(), []byte("\n"), []byte("\r\n")), nil
	}
	return b.Bytes(), nil
}

// pack returns the archive of a system. All files lie in one folder named
// like the archive.
func pack(t target, version string, files []file, when time.Time) ([]byte, error) {
	var b bytes.Buffer
	name := t.archive(version)
	dir := strings.TrimSuffix(strings.TrimSuffix(name, ".zip"), ".tar.gz") + "/"
	mode := func(f file) os.FileMode {
		if f.exec {
			return 0o755
		}
		return 0o644
	}
	if strings.HasSuffix(name, ".zip") {
		z := zip.NewWriter(&b)
		for _, f := range files {
			h := &zip.FileHeader{Name: dir + f.name, Method: zip.Deflate, Modified: when}
			h.SetMode(mode(f)) // macOS needs the right to run the program
			w, err := z.CreateHeader(h)
			if err != nil {
				return nil, err
			}
			if _, err := w.Write(f.data); err != nil {
				return nil, err
			}
		}
		err := closeAll(z)
		return b.Bytes(), err
	}
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Name: dir + f.name, Mode: int64(mode(f)), Size: int64(len(f.data)), ModTime: when, Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := closeAll(tw, gz)
	return b.Bytes(), err
}

// closeAll closes in order and returns the first error.
func closeAll(cs ...io.Closer) error {
	for _, c := range cs {
		if err := c.Close(); err != nil {
			return err
		}
	}
	return nil
}
