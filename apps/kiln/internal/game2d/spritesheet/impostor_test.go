package spritesheet

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestOctahedralHemiMapping(t *testing.T) {
	cases := []struct {
		u, v float64
		want math3d.Vec3
	}{
		{0.5, 0.5, math3d.Vec3{X: 0, Y: 1, Z: 0}},
		{1, 1, math3d.Vec3{X: 1, Y: 0, Z: 0}},
		{0, 0, math3d.Vec3{X: -1, Y: 0, Z: 0}},
		{1, 0, math3d.Vec3{X: 0, Y: 0, Z: 1}},
		{0, 1, math3d.Vec3{X: 0, Y: 0, Z: -1}},
	}
	for _, tc := range cases {
		got := OctahedralDecode(tc.u, tc.v, ImpostorModeHemi)
		if math.Abs(float64(got.X-tc.want.X)) > 1e-5 || math.Abs(float64(got.Y-tc.want.Y)) > 1e-5 || math.Abs(float64(got.Z-tc.want.Z)) > 1e-5 {
			t.Errorf("OctahedralDecode(%v, %v, hemi) = %v, want %v", tc.u, tc.v, got, tc.want)
		}
		eu, ev := OctahedralEncode(got, ImpostorModeHemi)
		if math.Abs(eu-tc.u) > 1e-5 || math.Abs(ev-tc.v) > 1e-5 {
			t.Errorf("OctahedralEncode(%v, hemi) = (%v, %v), want (%v, %v)", got, eu, ev, tc.u, tc.v)
		}
	}

	// Round-trip over an 8x8 grid and check unit length + upper hemisphere invariant.
	dirs := OctahedralGridDirections(8, ImpostorModeHemi)
	if len(dirs) != 64 {
		t.Fatalf("OctahedralGridDirections(8, hemi) len = %d, want 64", len(dirs))
	}
	for row := range 8 {
		v := float64(row) / 7.0
		for col := range 8 {
			u := float64(col) / 7.0
			d := dirs[row*8+col]
			if math.Abs(float64(d.Len()-1)) > 1e-5 {
				t.Errorf("cell (%d,%d): len = %v, want 1", col, row, d.Len())
			}
			if d.Y < -1e-6 {
				t.Errorf("cell (%d,%d): hemi dir has negative Y = %v", col, row, d.Y)
			}
			eu, ev := OctahedralEncode(d, ImpostorModeHemi)
			if math.Abs(eu-u) > 1e-5 || math.Abs(ev-v) > 1e-5 {
				t.Errorf("cell (%d,%d): round-trip (%v,%v) != (%v,%v)", col, row, eu, ev, u, v)
			}
		}
	}
}

func TestOctahedralFullMapping(t *testing.T) {
	cases := []struct {
		u, v float64
		want math3d.Vec3
	}{
		{0.5, 0.5, math3d.Vec3{X: 0, Y: 1, Z: 0}},
		{0, 0, math3d.Vec3{X: 0, Y: -1, Z: 0}},
		{1, 1, math3d.Vec3{X: 0, Y: -1, Z: 0}},
		{1, 0.5, math3d.Vec3{X: 1, Y: 0, Z: 0}},
		{0, 0.5, math3d.Vec3{X: -1, Y: 0, Z: 0}},
		{0.5, 1, math3d.Vec3{X: 0, Y: 0, Z: 1}},
		{0.5, 0, math3d.Vec3{X: 0, Y: 0, Z: -1}},
	}
	for _, tc := range cases {
		got := OctahedralDecode(tc.u, tc.v, ImpostorModeFull)
		if math.Abs(float64(got.X-tc.want.X)) > 1e-5 || math.Abs(float64(got.Y-tc.want.Y)) > 1e-5 || math.Abs(float64(got.Z-tc.want.Z)) > 1e-5 {
			t.Errorf("OctahedralDecode(%v, %v, full) = %v, want %v", tc.u, tc.v, got, tc.want)
		}
	}

	dirs := OctahedralGridDirections(6, ImpostorModeFull)
	if len(dirs) != 36 {
		t.Fatalf("OctahedralGridDirections(6, full) len = %d, want 36", len(dirs))
	}
	hasPosY, hasNegY := false, false
	for i, d := range dirs {
		if math.Abs(float64(d.Len()-1)) > 1e-5 {
			t.Errorf("dir[%d]: len = %v, want 1", i, d.Len())
		}
		if d.Y > 0.1 {
			hasPosY = true
		}
		if d.Y < -0.1 {
			hasNegY = true
		}
		eu, ev := OctahedralEncode(d, ImpostorModeFull)
		re := OctahedralDecode(eu, ev, ImpostorModeFull)
		if d.Sub(re).Len() > 1e-4 {
			t.Errorf("dir[%d] = %v: encode/decode round-trip gave %v", i, d, re)
		}
	}
	if !hasPosY || !hasNegY {
		t.Fatalf("full sphere grid should cover both hemispheres: hasPosY=%v hasNegY=%v", hasPosY, hasNegY)
	}
}

func TestEncodeCameraNormalAndPremul(t *testing.T) {
	right := math3d.Vec3{X: 1, Y: 0, Z: 0}
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	negFwd := math3d.Vec3{X: 0, Y: 0, Z: 1}

	r, g, b := encodeCameraNormal(math3d.Vec3{Z: 1}, right, up, negFwd)
	if r != 128 || g != 128 || b != 255 {
		t.Errorf("camera-facing normal = (%d,%d,%d), want (128,128,255)", r, g, b)
	}
	r, g, b = encodeCameraNormal(math3d.Vec3{X: 1}, right, up, negFwd)
	if r != 255 || g != 128 || b != 128 {
		t.Errorf("right-facing normal = (%d,%d,%d), want (255,128,128)", r, g, b)
	}
	r, g, b = encodeCameraNormal(math3d.Vec3{Y: 1}, right, up, negFwd)
	if r != 128 || g != 255 || b != 128 {
		t.Errorf("up-facing normal = (%d,%d,%d), want (128,255,128)", r, g, b)
	}

	pr, pg, pb, pa := premulRGBA(128, 128, 255, 128)
	if pa != 128 || pr > pa || pg > pa || pb > pa {
		t.Errorf("premulRGBA(128,128,255,128) = (%d,%d,%d,%d), channels must not exceed alpha", pr, pg, pb, pa)
	}
}

func TestImpostorCameraFitsSphere(t *testing.T) {
	center := math3d.Vec3{X: 1, Y: 2, Z: -0.5}
	radius := float32(1.5)
	for _, dir := range []math3d.Vec3{{X: 0, Y: 1, Z: 0}, {X: 0, Y: -1, Z: 0}, {X: 1, Y: 0.5, Z: 0.5}} {
		cam := ImpostorCamera(center, radius, dir, 1)
		if cam.Projection.OrthoHeight != radius*2 {
			t.Errorf("dir %v: OrthoHeight = %v, want %v", dir, cam.Projection.OrthoHeight, radius*2)
		}
		px, py, ok := project(cam, center, 64, 64)
		if !ok || math.Abs(px-32) > 1e-3 || math.Abs(py-32) > 1e-3 {
			t.Errorf("dir %v: center projected to (%v, %v, ok=%v), want (32, 32)", dir, px, py, ok)
		}
	}
}
