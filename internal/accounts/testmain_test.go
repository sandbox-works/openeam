package accounts_test

import (
	"os"
	"testing"

	"github.com/sandbox-works/openeam/internal/accounts"
)

// TestMain lowers the hashing iterations for fast tests
// (the program has no switch for it). TestPasswordHash checks the
// program's value via prodIterations in auth_test.go.
func TestMain(m *testing.M) {
	accounts.PBKDF2Iterations = 1000
	os.Exit(m.Run())
}
