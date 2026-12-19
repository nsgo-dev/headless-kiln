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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBakemapsCustomCageLightingAndVColorCLI(t *testing.T) {
	dir := t.TempDir()
	highPath := filepath.Join(dir, "high.glb")
	lowPath := filepath.Join(dir, "low.glb")
	cagePath := filepath.Join(dir, "cage.glb")

	clitest1.WriteTestBoxGLB(t, highPath, "high", 0.56, math3d.Vec4{X: 0.85, Y: 0.25, Z: 0.2, W: 1})
	clitest1.WriteTestBoxGLB(t, lowPath, "low", 0.50, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	clitest1.WriteTestBoxGLB(t, cagePath, "cage", 0.68, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})

	out := filepath.Join(dir, "baked.glb")
	mapsDir := filepath.Join(dir, "maps")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"bakemaps", highPath,
		"-low", lowPath,
		"-cage", cagePath,
		"-o", out,
		"-size", "64",
		"-maps", "world-normal,combined,diffuse-light,shadow,ao",
		"-maps-dir", mapsDir,
		"-ao-samples", "8",
		"-bake-to-vcolor", "combined",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps with -cage failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("expected ok=true, got %+v", doc)
	}
	if !doc.CustomCage || doc.CageInput != cagePath {
		t.Fatalf("expected customCage=true cageInput=%q, got customCage=%v cageInput=%q", cagePath, doc.CustomCage, doc.CageInput)
	}
	if doc.BakeToVColor != "combined" {
		t.Fatalf("expected bakeToVColor=combined, got %q", doc.BakeToVColor)
	}
	if doc.RayHitRate < 0.99 {
		t.Fatalf("expected ~100%% ray hit rate with custom cage, got %.4f", doc.RayHitRate)
	}
	for _, want := range []string{"world-normal", "combined", "diffuse-light", "shadow", "ao"} {
		p, ok := doc.MapFiles[want]
		if !ok {
			t.Errorf("missing map file for %q in %v", want, doc.MapFiles)
			continue
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("stat %s: %v", p, err)
		}
	}

	// Reload exported GLB and verify COLOR_0 vertex colors were written.
	reloaded, _, _, err := clibakemaps.LoadBakeInput(out)
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload baked glb: err=%v", err)
	}
	foundVCol := false
	for _, d := range reloaded.Built.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.VertexColors) > 0 {
				foundVCol = true
			}
		}
	}
	if !foundVCol {
		t.Fatal("expected COLOR_0 vertex colors in exported baked .glb")
	}

	// Usage validation: -cage without -low and invalid -bake-to-vcolor.
	for _, bad := range [][]string{
		{"bakemaps", "-cage", cagePath, highPath, "-json"},
		{"bakemaps", "-bake-to-vcolor", "invalid", highPath, "-json"},
	} {
		stdout.Reset()
		stderr.Reset()
		if c := cliassetgraph.Run(bad, nil, &stdout, &stderr); c != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage (%d)", bad, c, clicore.ExitUsage)
		}
	}
}
