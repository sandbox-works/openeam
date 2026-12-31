package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// TestContainerFiles checks Dockerfile, .dockerignore and deploy/compose.yaml
// against the rules for the container: image
// without an operating system as user 65532 with the status check -health;
// only an allow list goes into the build, so data and keys never do; Caddy
// shares the network of the program, which listens only on 127.0.0.1 behind
// it; every EA_… variable is one the program knows (an unknown one stops the
// start).
func TestContainerFiles(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(testkit.Path(t, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	docker, ignore, compose := read("Dockerfile"), read(".dockerignore"), read("deploy/compose.yaml")
	read("deploy/Caddyfile")

	for _, want := range []string{"\nFROM scratch\n", "\nUSER 65532:65532\n", `CMD ["/openeam", "-health"]`, "CGO_ENABLED=0", "--chown=65532:65532 /out/data /data", "\nCOPY LICENSE NOTICE THIRD-PARTY-NOTICES.md /\n"} {
		if !strings.Contains(docker, want) {
			t.Errorf("Dockerfile without %q", want)
		}
	}
	if froms := regexp.MustCompile(`(?m)^FROM .*$`).FindAllString(docker, -1); len(froms) == 0 || froms[len(froms)-1] != "FROM scratch" {
		t.Errorf("Dockerfile: the image must be FROM scratch, got %q", froms)
	}

	var rules []string
	for _, l := range strings.Split(ignore, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			rules = append(rules, l)
		}
	}
	if len(rules) == 0 || rules[0] != "*" {
		t.Fatalf(".dockerignore must start with * (allow list), got %q", rules)
	}
	allowed := []string{"!go.mod", "!go.sum", "!*.go", "!internal/", "!lang/", "!web/", "!THIRD-PARTY-NOTICES.md", "!LICENSE", "!NOTICE"}
	for _, r := range rules[1:] {
		if strings.HasPrefix(r, "!") && !slices.Contains(allowed, r) {
			t.Errorf(".dockerignore allows %q; data, backups and keys must never reach the build", r)
		}
	}
	for _, deny := range []string{"**/*.db", "**/*.key", "**/*.crt"} {
		if !slices.Contains(rules, deny) {
			t.Errorf(".dockerignore without %q", deny)
		}
	}

	for _, want := range []string{`network_mode: "service:openeam"`, "EA_ADDR: 127.0.0.1:8080", "EA_BEHIND_PROXY: 127.0.0.1", "read_only: true", "openeam-data:/data", "caddy-data:/data", "condition: service_healthy", "restart: true"} {
		if !strings.Contains(compose, want) {
			t.Errorf("deploy/compose.yaml without %q", want)
		}
	}
	known := envNames()
	for _, v := range regexp.MustCompile(`\bEA_[A-Z_]+`).FindAllString(docker+compose, -1) {
		if !slices.Contains(known, v) {
			t.Errorf("container files use %s, which the program does not know (start would stop)", v)
		}
	}
}
