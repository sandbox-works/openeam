package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandbox-works/openeam/internal/testkit"
)

// guideText returns the user guide in one language as one text: the overview
// page and the pages under it, with the README of that language.
func guideText(t *testing.T, lng string) string {
	t.Helper()
	patterns := map[string][]string{
		"de": {"README.md", "docs/anleitung.md", "docs/anleitung/*.md"},
		"en": {"README.en.md", "docs/en/user-guide.md", "docs/en/user-guide/*.md"},
	}[lng]
	var sb strings.Builder
	for _, p := range patterns {
		files, err := filepath.Glob(testkit.Path(t, p))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			sb.Write(b)
		}
	}
	if sb.Len() < 100_000 {
		t.Fatalf("guide %s too short (%d bytes); are the paths right?", lng, sb.Len())
	}
	return sb.String()
}

// TestGuideLimitsMatchCode checks the numbers of the server that the user
// guide names: size of an upload and of a request to /api/v1, lifetime of an
// upload, time to finish running requests, status checks and reads per minute.
// A changed limit must change the guide in both languages.
func TestGuideLimitsMatchCode(t *testing.T) {
	lim := defaultUploadLimits
	want := map[string][]string{
		"de": {
			fmt.Sprintf("höchstens %d MB", lim.file>>20),
			fmt.Sprintf("über die Schnittstelle %d MB", apiMaxBody>>20),
			fmt.Sprintf("%d Minuten", int(lim.ttl.Minutes())),
			fmt.Sprintf("bis zu %d Sekunden", int(ShutdownGrace.Seconds())),
			fmt.Sprintf("höchstens %d-mal je Minute", healthLimit),
			fmt.Sprintf("%d Anfragen je Minute", apiRateLimits[rateRead]),
		},
		"en": {
			fmt.Sprintf("at most %d MB", lim.file>>20),
			fmt.Sprintf("%d MB through the API", apiMaxBody>>20),
			fmt.Sprintf("%d minutes", int(lim.ttl.Minutes())),
			fmt.Sprintf("up to %d seconds", int(ShutdownGrace.Seconds())),
			fmt.Sprintf("at most %d times per minute", healthLimit),
			fmt.Sprintf("%d requests per minute", apiRateLimits[rateRead]),
		},
	}
	for lng, phrases := range want {
		text := guideText(t, lng)
		for _, p := range phrases {
			if !strings.Contains(text, p) {
				t.Errorf("guide %s: %q missing; does it still match the code?", lng, p)
			}
		}
	}
}
