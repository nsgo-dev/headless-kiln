package clitest2

import (
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// readSidecar parses the import sidecar at path with importsettings.Parse, as the engine does.
func ReadSidecar(t *testing.T, path string) *importsettings.File {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := importsettings.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v\n%s", path, err, data)
	}
	return f
}
