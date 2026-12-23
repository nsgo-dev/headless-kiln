package clitests12

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

func readVoxGrid(t *testing.T, path string) *sceneboids.VoxGrid {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := sceneboids.ReadVoxGrid(data)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestVoxelizeVox writes kiln voxelize's voxels as a .vox, the same bytes every run, that reads back with every voxel and the palette exact, and refuses -baked-ao, which only shades a mesh.
func TestVoxelizeVox(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "corner.glb")
	clitest2.WriteHitboxTestBoxesGLB(t, in, [][6]float32{{0, 0, 0, 2.0, 0.5, 2.0}, {0, 0.5, 0, 0.5, 2.0, 2.0}})
	var runs [2][]byte
	for i := range runs {
		out := filepath.Join(dir, "corner"+string(rune('a'+i))+".vox")
		code, stdout, stderr := clitest1.RunCapture(t, "voxelize", in, "-resolution", "12", "-palette", "8", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("voxelize: exit %d\n%s\n%s", code, stdout, stderr)
		}
		var rep clitexpack.VoxelizeCommandResult
		clitest1.DecodeOne(t, stdout, &rep)
		v := rep.Vox
		if v == nil || v.Voxels != rep.VoxelCount || v.Models != 1 || v.Palette != rep.PaletteSize || v.PaletteError.Max != 0 || rep.Bytes == 0 {
			t.Fatalf("result %+v, vox %+v", rep, v)
		}
		g := readVoxGrid(t, out)
		filled := 0
		for _, c := range g.Cells {
			if c != 0 {
				filled++
			}
		}
		if filled != rep.VoxelCount || g.Size != rep.GridDims {
			t.Fatalf("read back %d voxels in %v, want %d in %v", filled, g.Size, rep.VoxelCount, rep.GridDims)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		runs[i] = data
	}
	if !bytes.Equal(runs[0], runs[1]) {
		t.Fatal("two voxelize .vox runs differ")
	}
	for _, args := range [][]string{{in, "-baked-ao", "-o", filepath.Join(dir, "x.vox")}, {in, "-o", filepath.Join(dir, "x.obj")}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"voxelize"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("voxelize %v: exit %d, want usage error\n%s", args, code, stderr)
		}
	}
}

// TestSpritestackVoxOut writes a stack's voxels as a .vox: a .vox sliced at scale 1 reads back the same voxels in the same colours, and scaled by 65 it is 260 voxels tall, split into two models that read back every voxel in place.
func TestSpritestackVoxOut(t *testing.T) {
	dir := t.TempDir()
	palette := [4][3]uint8{{201, 13, 77}, {12, 250, 3}, {91, 92, 93}, {1, 2, 254}}
	in := filepath.Join(dir, "checker.vox")
	if err := os.WriteFile(in, stackVox(palette), 0o644); err != nil {
		t.Fatal(err)
	}
	src := readVoxGrid(t, in)
	for _, tc := range []struct {
		scale  string
		n      int
		models int
	}{{"1", 1, 1}, {"65", 65, 2}} {
		out := filepath.Join(dir, "out", "checker-"+tc.scale+".vox")
		doc, _, _ := runStack(t, in, "-vox-scale", tc.scale, "-vox", out, "-o", filepath.Join(dir, "checker-"+tc.scale+".png"))
		if doc.VoxFile != out || doc.Vox == nil || doc.Vox.Models != tc.models || doc.Vox.Voxels != doc.Voxels || doc.Vox.Palette != 4 {
			t.Fatalf("scale %s: result %+v, vox %+v", tc.scale, doc, doc.Vox)
		}
		g := readVoxGrid(t, out)
		if g.Size != [3]int{src.Size[0] * tc.n, src.Size[1] * tc.n, src.Size[2] * tc.n} {
			t.Fatalf("scale %s: read back size %v of %v", tc.scale, g.Size, src.Size)
		}
		for y := range g.Size[1] {
			for z := range g.Size[2] {
				for x := range g.Size[0] {
					want := src.At(x/tc.n, y/tc.n, z/tc.n)
					got := g.At(x, y, z)
					if (want == 0) != (got == 0) || want != 0 && g.Palette[got] != src.Palette[want] {
						t.Fatalf("scale %s: voxel (%d, %d, %d) is %v, want %v", tc.scale, x, y, z, g.Palette[got], src.Palette[want])
					}
				}
			}
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "spritestack", in, "-vox", filepath.Join(dir, "x.glb")); code != clicore.ExitUsage {
		t.Errorf("spritestack -vox x.glb: exit %d, want usage error\n%s", code, stderr)
	}
}
