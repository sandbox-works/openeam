package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

// apacheLicenseSHA256 is the SHA-256 of the Apache License 2.0 as served at
// https://www.apache.org/licenses/LICENSE-2.0.txt (fetched 22.11.2026).
const apacheLicenseSHA256 = "cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30"

// TestLicenseFiles: LICENSE (the unchanged text of the Apache License 2.0)
// and NOTICE (name, copyright line, pointer to the third-party notices) lie
// in the root folder, as the image and every copy of the program need them.
func TestLicenseFiles(t *testing.T) {
	b, err := os.ReadFile("LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != apacheLicenseSHA256 {
		t.Errorf("LICENSE is not the unchanged Apache License 2.0 (SHA-256 %x)", sum)
	}
	n, err := os.ReadFile("NOTICE")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"OpenEAM\n", "\nCopyright 2026 ", "Apache License, Version 2.0", thirdPartyFile} {
		if !strings.Contains(string(n), want) {
			t.Errorf("NOTICE without %q", want)
		}
	}
}
