package clitest3

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// exportGLB runs kiln export with args and returns its JSON result and the written file.
func ExportGLB(t *testing.T, dir, out string, args ...string) (clibakemaps.ExportResult, *gltf.Document) {
	t.Helper()
	full := append([]string{"export"}, args...)
	full = append(full, "-o", filepath.Join(dir, out), "-json")
	code, stdout, stderr := clitest1.RunCapture(t, full...)
	if code != clicore.ExitOK {
		t.Fatalf("%v: exit %d\n%s\n%s", full, code, stdout, stderr)
	}
	var res clibakemaps.ExportResult
	clitest1.DecodeOne(t, stdout, &res)
	gdoc, err := modelfile.LoadFS(os.DirFS(dir), out)
	if err != nil {
		t.Fatalf("load %s: %v", out, err)
	}
	return res, gdoc
}
