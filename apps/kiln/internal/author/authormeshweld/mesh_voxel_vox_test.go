package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestMeshVoxelVox writes two unit cubes of an emissive red and a metallic blue material as a .vox: every voxel reads back in place in its material's exact colour, the two materials become MagicaVoxel emissive and metal entries, and the bytes repeat.
func TestMeshVoxelVox(t *testing.T) {
	dir := t.TempDir()
	b := mvxlMakeTwoMaterialBuilt()
	parts := b.Drawables[0].Parts
	parts[0].Material.BaseColor = math3d.Vec4{X: 0.5, Y: 0.05, Z: 0.05, W: 1}
	parts[0].Material.Emissive = math3d.Vec3{X: 1, Y: 0.1, Z: 0.1}
	parts[1].Material.Metallic = 1
	parts[1].Material.Roughness = 0.3
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "blocks.glb")
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultMeshVoxelOptions()
	opts.Resolution = 4
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, "blocks"+string(rune('a'+i))+".vox")
		rep, err := VoxelMeshFile(in, out, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Vox == nil || rep.Vox.Models != 1 || rep.Vox.Voxels != rep.VoxelsOccupied || rep.Vox.Palette != 2 || rep.Vox.Materials != 2 || rep.Vox.PaletteError.Max != 0 {
			t.Fatalf("report %+v, vox %+v", rep, rep.Vox)
		}
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("two .vox writes differ")
	}
	g, err := sceneboids.ReadVoxGrid(outs[0])
	if err != nil {
		t.Fatal(err)
	}
	if g.Size != [3]int{4, 2, 2} {
		t.Fatalf("read back size %v, want 4x2x2", g.Size)
	}
	// The emissive colour outshines the base, so the red voxels take it, in sRGB.
	red, blue := [4]uint8{255, 89, 89, 255}, [4]uint8{0, 0, 255, 255}
	for y := range 2 {
		for z := range 2 {
			for x := range 4 {
				// The middle voxels touch both cubes' shared face and take whichever triangle is nearest; the outer ones are each cube's own.
				got := g.Palette[g.At(x, y, z)]
				want := red
				if x == 3 || x != 0 && got == blue {
					want = blue
				}
				if got != want {
					t.Fatalf("voxel (%d, %d, %d) colour %v, want %v", x, y, z, got, want)
				}
			}
		}
	}
	built, _, err := sceneboids.ReadVox(outs[0], sceneboids.VoxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var metal, emit bool
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			m := p.Material
			metal = metal || m.Metallic == 1 && math.Abs(float64(m.Roughness)-0.3) < 1e-6
			emit = emit || math.Abs(float64(m.Emissive.X)-1) < 1e-3
		}
	}
	if !metal || !emit {
		t.Fatalf("read back metal %v, emissive %v", metal, emit)
	}
}
