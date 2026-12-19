package scenetoonface

import (
	"image"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFaceShadowFromFaceFollowsTheFace(t *testing.T) {
	// A face quad whose map holds 200 on its left half's texels and 40 at their mirrors, and a decal quad lying on it.
	face := scenefbx.FaceShadowSurface{
		World: [][3]float64{{-1, 0, 0}, {1, 0, 0}, {1, 1, 0}, {-1, 1, 0}},
		Uvs:   []math3d.Vec2{{X: 0.05, Y: 0.9}, {X: 0.45, Y: 0.9}, {X: 0.45, Y: 0.1}, {X: 0.05, Y: 0.1}},
		Idx:   []uint32{0, 1, 2, 0, 2, 3},
	}
	fm := image.NewGray(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			fm.Pix[y*32+x] = map[bool]uint8{true: 200, false: 40}[x < 16]
		}
	}
	pos := [][3]float64{{-0.5, 0.2, 0.01}, {0.5, 0.2, 0.01}, {0.5, 0.8, 0.01}, {-0.5, 0.8, 0.01}}
	uvs := []math3d.Vec2{{X: 0.1, Y: 0.8}, {X: 0.4, Y: 0.8}, {X: 0.4, Y: 0.2}, {X: 0.1, Y: 0.2}}
	mp := FaceShadowFromFace(16, 16, []uint32{0, 1, 2, 0, 2, 3}, uvs, pos, []scenefbx.FaceShadowSurface{face}, fm)
	if r, l := mp.GrayAt(4, 8).Y, mp.GrayAt(11, 8).Y; r != 200 || l != 40 {
		t.Errorf("decal thresholds %d on the right and %d on the left, want the face's 200 and 40", r, l)
	}
}
