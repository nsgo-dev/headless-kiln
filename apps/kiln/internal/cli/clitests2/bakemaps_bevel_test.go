package clitests2

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

const testBevelBoxScene = "version: 4\nname: Box\nlayers:\n  - name: main\n    objects:\n      - id: box\n        mesh: box\n"

// TestBakemapsBevelSelfBake bakes a -low box against itself with -bevel-radius: no high-poly input, flat face centres and bent texels near the edges.
func TestBakemapsBevelSelfBake(t *testing.T) {
	dir := t.TempDir()
	low := filepath.Join(dir, "box.scene.yaml")
	if err := os.WriteFile(low, []byte(testBevelBoxScene), 0o644); err != nil {
		t.Fatal(err)
	}
	mapsDir := filepath.Join(dir, "maps")
	code, stdout, stderr := clitest1.RunCapture(t, "bakemaps", "-low", low, "-unwrap-uv", "-bevel-radius", "0.1", "-maps", "normal", "-size", "64", "-maps-dir", mapsDir, "-o", filepath.Join(dir, "out.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -low -bevel-radius failed (exit %d): %s\n%s", code, stderr, stdout)
	}
	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.BevelRadius != 0.1 || doc.Input != low || doc.LowInput != low {
		t.Fatalf("unexpected result: ok=%v bevelRadius=%v input=%q lowInput=%q", doc.OK, doc.BevelRadius, doc.Input, doc.LowInput)
	}
	f, err := os.Open(doc.MapFiles["normal"])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	flat, bent := 0, 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			r, g, bl = r>>8, g>>8, bl>>8
			switch {
			case r == 128 && g == 128 && bl == 255:
				flat++
			case r < 108 || r > 148 || g < 108 || g > 148:
				bent++
			}
		}
	}
	if flat < 200 || bent < 50 {
		t.Fatalf("normal map has %d flat and %d bent texels, want both a flat face interior and bent edges", flat, bent)
	}
}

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
