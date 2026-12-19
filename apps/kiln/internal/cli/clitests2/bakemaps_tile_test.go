package clitests2

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// tileOBJ is a 1 x 1 m floor at y = 0 with a 0.2 m block standing across its right edge (x 0.9..1.1).
const tileOBJ = `v 0 0 0
v 1 0 0
v 1 0 1
v 0 0 1
v 0.9 0 0.4
v 1.1 0 0.4
v 1.1 0 0.6
v 0.9 0 0.6
v 0.9 0.08 0.4
v 1.1 0.08 0.4
v 1.1 0.08 0.6
v 0.9 0.08 0.6
f 1 3 2
f 1 4 3
f 9 11 10
f 9 12 11
f 5 6 10
f 5 10 9
f 6 7 11
f 6 11 10
f 7 8 12
f 7 12 11
f 8 5 9
f 8 9 12
`

func TestBakemapsTileWrapsAcrossEdge(t *testing.T) {
	dir := t.TempDir()
	high := filepath.Join(dir, "tile.obj")
	if err := os.WriteFile(high, []byte(tileOBJ), 0o644); err != nil {
		t.Fatal(err)
	}
	mapsDir := filepath.Join(dir, "maps")
	code, stdout, stderr := clitest1.RunCapture(t, "bakemaps", high, "-tile", "x", "-tile-bounds", "0,0,1,1", "-size", "64", "-maps", "normal,height,ao", "-ao-samples", "8",
		"-maps-dir", mapsDir, "-o", filepath.Join(dir, "tile.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Tile != "x" || doc.LowTriangles != 2 || doc.UVCoverage < 0.99 {
		t.Fatalf("tile %q, %d low triangles, coverage %v", doc.Tile, doc.LowTriangles, doc.UVCoverage)
	}
	f, err := os.Open(doc.MapFiles["height"])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	gray := func(x, y int) uint32 { r, _, _, _ := img.At(x, y).RGBA(); return r >> 8 }
	b := img.Bounds()
	// The block's top covers rows 26..37 of both wrapped edges, so both edges read its height, above the floor.
	floor := gray(32, 5)
	for _, x := range []int{0, b.Max.X - 1} {
		if got := gray(x, 32); got < floor+50 {
			t.Errorf("column %d height %d, floor %d: the block does not reach this edge", x, got, floor)
		}
	}
}

func TestBakemapsTileUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"bakemaps", "-tile", "z", "high.obj", "-json"},
		{"bakemaps", "-tile-bounds", "0,0,1,1", "high.obj", "-json"},
		{"bakemaps", "-tile", "x", "-tile-bounds", "0,0,1", "high.obj", "-json"},
		{"bakemaps", "-tile", "x", "-tile-bounds", "1,0,0,1", "high.obj", "-json"},
		{"bakemaps", "-tile", "x", "-low", "low.obj", "-tile-bounds", "0,0,1,1", "high.obj", "-json"},
		{"bakemaps", "-tile", "xy", "-target-tris", "100", "high.obj", "-json"},
		{"bakemaps", "-tile", "xy", "-lods", "1,0.5", "high.obj", "-json"},
	} {
		if code, stdout, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage\n%s", args, code, stdout)
		}
	}
}
