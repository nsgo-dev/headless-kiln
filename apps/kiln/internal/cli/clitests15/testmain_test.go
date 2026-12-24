package clitests15

import (
	"fmt"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestMain runs the tests from internal/cli, where they were written, under what kiln's command tests rely on: a mock keychain, a build cache of their own, and the test binary standing in for kiln and kiln-preview.
func TestMain(m *testing.M) {
	// go test starts the binary here; the kiln processes the tests start from it run where they are put
	if _, err := os.Stat("testmain_test.go"); err == nil {
		if err := os.Chdir(".."); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	clitest4.Main(m)
}
