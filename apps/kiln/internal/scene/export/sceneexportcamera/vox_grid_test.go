package sceneexportcamera

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// TestVoxGrid places a two-voxel bar turned 90 degrees about MagicaVoxel's Z and a voxel 3 up as cells in glTF's axes: the bar's -X voxel turns to MagicaVoxel -Y, which is glTF +Z, and the palette comes back exactly.
func TestVoxGrid(t *testing.T) {
	var e voxEnc
	e.model([3]int32{2, 1, 1}, [4]uint8{0, 0, 0, 1}, [4]uint8{1, 0, 0, 2})
	e.model([3]int32{1, 1, 1}, [4]uint8{0, 0, 0, 3})
	e.palette(map[int][4]uint8{1: {200, 10, 20, 255}, 2: {30, 180, 40, 255}, 3: {17, 34, 251, 255}})
	e.trn(0, 1, -1, nil)
	e.grp(1, 2, 4)
	e.trn(2, 3, 0, nil, voxKV{"_r", "17"})
	e.shp(3, 0)
	e.trn(4, 5, 0, nil, voxKV{"_t", "0 0 3"})
	e.shp(5, 1)
	g, err := sceneboids.ReadVoxGrid(e.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if g.Size != [3]int{2, 4, 2} {
		t.Fatalf("size %v, want [2 4 2]", g.Size)
	}
	want := map[[3]int]uint8{{0, 0, 1}: 1, {0, 0, 0}: 2, {1, 3, 0}: 3}
	filled := 0
	for y := range g.Size[1] {
		for z := range g.Size[2] {
			for x := range g.Size[0] {
				got := g.At(x, y, z)
				if got != want[[3]int{x, y, z}] {
					t.Errorf("cell (%d %d %d) = %d, want %d", x, y, z, got, want[[3]int{x, y, z}])
				}
				if got != 0 {
					filled++
				}
			}
		}
	}
	if filled != 3 || g.Report.Voxels != 3 {
		t.Errorf("%d filled cells, report %+v", filled, g.Report)
	}
	if g.Palette[3] != [4]uint8{17, 34, 251, 255} || g.Palette[1] != [4]uint8{200, 10, 20, 255} {
		t.Errorf("palette 1 %v, 3 %v", g.Palette[1], g.Palette[3])
	}
}
