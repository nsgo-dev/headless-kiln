package scene

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func TestParseTextureSize(t *testing.T) {
	for _, tc := range []struct {
		in   string
		w, h int
		ok   bool
	}{
		{"512", 512, 512, true},
		{"4096", 4096, 4096, true},
		{"2048x512", 2048, 512, true},
		{" 64X4096 ", 64, 4096, true},
		{"8192", 0, 0, false},
		{"32", 0, 0, false},
		{"100x64", 0, 0, false},
		{"64x", 0, 0, false},
		{"big", 0, 0, false},
	} {
		w, h, err := ParseTextureSize(tc.in)
		if (err == nil) != tc.ok || w != tc.w || h != tc.h {
			t.Errorf("ParseTextureSize(%q) = %d, %d, %v", tc.in, w, h, err)
		}
	}
}

// TestNonSquareTextureTiles checks a wide texture keeps its size and wraps seamlessly on both axes.
func TestNonSquareTextureTiles(t *testing.T) {
	for _, p := range []ProcTexPreset{PresetBrick, PresetStone, PresetFabric} {
		res, err := SynthesizeProcTex(ProcTexOptions{Preset: p, Size: 256, Height: 64, Seed: 2})
		if err != nil {
			t.Fatal(err)
		}
		if b := res.BaseColor.Bounds(); res.Width != 256 || res.Height != 64 || b.Dx() != 256 || b.Dy() != 64 || res.HeightMap.Bounds() != b {
			t.Fatalf("%s: got %dx%d maps of %v", p, res.Width, res.Height, b)
		}
		img := res.HeightMap
		at := func(x, y int) float64 { return float64(img.Gray16At(x, y).Y) }
		var inner, seamX, seamY float64
		for y := range 64 {
			for x := range 255 {
				inner += math.Abs(at(x, y) - at(x+1, y))
			}
			seamX += math.Abs(at(255, y) - at(0, y))
		}
		for x := range 256 {
			seamY += math.Abs(at(x, 63) - at(x, 0))
		}
		inner /= 255 * 64
		seamX /= 64
		seamY /= 256
		if seamX > 3*inner || seamY > 3*inner {
			t.Errorf("%s: wrap steps %.0f across and %.0f down against %.0f inside", p, seamX, seamY, inner)
		}
	}
}

// TestTileProjectUV projects a 2 m x 1 m wall facing +Z and a 2 m x 0.5 m floor: each face's UVs span its size in repeats, the wall reads unmirrored with its top up, and the floor follows Z.
func TestTileProjectUV(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0}, {X: 2, Y: 0, Z: 0}, {X: 2, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0.5}, {X: 2, Y: 0, Z: 0.5}, {X: 2, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	res := TileProjectUV(m, math3d.Mat4Identity(), [2]float64{0.5, 0.25})
	if !res.PerCorner || len(res.UV2) != 12 {
		t.Fatalf("got %d UVs, per corner %v", len(res.UV2), res.PerCorner)
	}
	span := func(uvs []math3d.Vec2) (du, dv float32) {
		minU, maxU, minV, maxV := uvs[0].X, uvs[0].X, uvs[0].Y, uvs[0].Y
		for _, uv := range uvs {
			minU, maxU, minV, maxV = min(minU, uv.X), max(maxU, uv.X), min(minV, uv.Y), max(maxV, uv.Y)
		}
		return maxU - minU, maxV - minV
	}
	if du, dv := span(res.UV2[:6]); du != 4 || dv != 4 {
		t.Errorf("wall spans %v x %v repeats, want 4 x 4", du, dv)
	}
	if du, dv := span(res.UV2[6:]); du != 4 || dv != 2 {
		t.Errorf("floor spans %v x %v repeats, want 4 x 2", du, dv)
	}
	// Corner 1 is (2, 0) on the wall: right of corner 0 and below corner 2 in the image.
	if res.UV2[1].X <= res.UV2[0].X || res.UV2[1].Y <= res.UV2[2].Y {
		t.Errorf("wall UVs %v read mirrored or upside down", res.UV2[:3])
	}
}
