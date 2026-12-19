package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestBakemapsMarginType(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"bakemaps", cadPath, "-o", filepath.Join(dir, "baked.glb"), "-target-tris", "300", "-size", "64", "-maps", "normal,id", "-margin-type", "adjacent", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -margin-type adjacent failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.MarginType != "adjacent" {
		t.Fatalf("expected ok=true marginType=adjacent, got ok=%v marginType=%q", doc.OK, doc.MarginType)
	}
	stdout.Reset()
	stderr.Reset()
	if c := cliassetgraph.Run([]string{"bakemaps", "-margin-type", "mirror", cadPath, "-json"}, nil, &stdout, &stderr); c != clicore.ExitUsage {
		t.Fatalf("-margin-type mirror: got exit %d, want ExitUsage (%d)", c, clicore.ExitUsage)
	}
}
