package clitest4

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func WriteVariantFiles(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("rock.sculpt.yaml", []byte(clitest3.VariantSculpt), 0o644); err != nil {
		t.Fatal(err)
	}
}
