package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// storeUse finds the store types a file names (store.Tx, store.DataTx, ...).
var storeUse = regexp.MustCompile(`\bstore\.(Tx|DataTx|AccountTx|AccountReader|AuditTx|Repository|DataStore|AccountStore|SQLiteRepo)\b`)

// repoUse finds direct uses of the server's single file.
var repoUse = regexp.MustCompile(`\bsv\.repo\b`)

// programFiles returns the program files (no tests) of a folder with their
// paths from the root.
func programFiles(t *testing.T, dir string) map[string]string {
	files, err := filepath.Glob(filepath.Join(testkit.Root(t), dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[dir+"/"+filepath.Base(f)] = string(b)
	}
	if len(out) == 0 {
		t.Fatalf("no program files in %s", dir)
	}
	return out
}

// checkStoreCut (multi-tenant mode, part of TestLayers): the domain packages
// see only the landscape (store.DataTx); the account package sees the accounts
// (store.AccountTx), the audit log and, for summary texts, the landscape. The
// server takes the landscape only from sv.data(r) and the accounts only from
// sv.accounts(); the single file (sv.repo, store.Tx) appears only where listed
// here: the accessors, the backups as file operations and access keys with the
// priority of their source (sv.joint, until keys belong to the tenant).
func checkStoreCut(t *testing.T) {
	allowed := map[string][]string{
		"internal/analysis":    {"DataTx"},
		"internal/importer":    {"DataTx"},
		"internal/maintenance": {"DataTx"},
		"internal/accounts":    {"AccountTx", "AccountReader", "AuditTx", "DataTx"},
		"internal/server":      {"AccountTx", "DataTx", "AccountStore", "DataStore", "Repository", "SQLiteRepo", "TenantFiles"},
	}
	// whole file (store.Tx) on purpose: file -> number of uses
	wholeFile := map[string]int{
		"internal/accounts/tokens.go":  1, // CreateAPIToken: key and priority of its source
		"internal/server/tokenhttp.go": 1, // single mode: new delivery key with a new source over sv.joint
	}
	// sv.repo: file -> number of uses
	repo := map[string]int{
		"internal/server/server.go":     4, // the accessors accounts, data, joint and the schema check of the central file
		"internal/server/autobackup.go": 1, // file copy of the automatic backup
		"internal/server/domainhttp.go": 1, // file copy of POST /api/backup
		"internal/server/tokenhttp.go":  1, // sourcesOf in single mode (overview of the keys)
	}
	for dir, ok := range allowed {
		for rel, src := range programFiles(t, dir) {
			whole := 0
			for _, m := range storeUse.FindAllStringSubmatch(src, -1) {
				switch {
				case m[1] == "Tx":
					whole++
				case !slices.Contains(ok, m[1]):
					t.Errorf("%s uses store.%s; allowed here: %v", rel, m[1], ok)
				}
			}
			if whole != wholeFile[rel] {
				t.Errorf("%s uses store.Tx %d times, expected %d (whole file only where listed)", rel, whole, wholeFile[rel])
			}
			if n := len(repoUse.FindAllString(src, -1)); n != repo[rel] {
				t.Errorf("%s uses sv.repo %d times, expected %d (handlers take sv.data(r) or sv.accounts())", rel, n, repo[rel])
			}
		}
	}
}
