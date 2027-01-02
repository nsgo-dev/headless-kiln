package scenecore7

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

func coloured(r, g, b float32) scenemodel.Material {
	return scenemodel.Material{BaseColor: math3d.Vec4{X: r, Y: g, Z: b, W: 1}, Roughness: 0.6}
}

// TestPaperFor checks which paper each kind of model stands on, and that painting one part in twenty anew leaves it there.
func TestPaperFor(t *testing.T) {
	glass := matte(1)
	glass.Transmission = 1
	parts := []scenemodel.Material{matte(0.9), matte(0.01), coloured(0.7, 0.02, 0.02), coloured(0.75, 0.68, 0.55), glass}
	for _, c := range []struct {
		name string
		m    scenemodel.Material
		want paper
	}{
		{"ginger", coloured(0.6, 0.25, 0.06), slate},
		{"brick", coloured(0.45, 0.08, 0.05), slate},
		{"brown", coloured(0.03, 0.02, 0.012), oat},
		{"sea", coloured(0.03, 0.12, 0.3), oat},
		{"leaf", coloured(0.06, 0.2, 0.04), oat},
		{"clay", matte(0.3), oat},
		{"black", matte(0.01), oat},
		{"steel", metal(0.3), oat},
		{"white", matte(0.85), slate},
		{"plain white", matte(1), slate},
		{"light grey", matte(0.42), oat},
		{"linen", coloured(0.72, 0.66, 0.55), slate},
		{"tumbler", glass, mist},
	} {
		of := func(last scenemodel.Material) core.Color {
			materials := make([]scenemodel.Material, 20)
			for i := range materials {
				materials[i] = c.m
			}
			materials[19] = last
			return PaperFor(balls(t, scenecore3.StudioPreset3Point, materials...))
		}
		if got := of(c.m); got != c.want.color() {
			t.Errorf("%s stands on %v, want %v", c.name, got, c.want.color())
		}
		for i, part := range parts {
			if got := of(part); got != c.want.color() {
				t.Errorf("%s stands on %v once a twentieth of it has colour %d, want %v", c.name, got, i, c.want.color())
			}
		}
	}
	leaf, cream := coloured(0.06, 0.2, 0.04), coloured(0.75, 0.68, 0.55)
	if got := PaperFor(balls(t, scenecore3.StudioPreset3Point, leaf, leaf, leaf, cream)); got != slate.color() {
		t.Errorf("a plant in a cream pot stands on %v, want %v", got, slate.color())
	}
	if got := PaperFor(balls(t, scenecore3.StudioPreset3Point, leaf, leaf, leaf, leaf, leaf, leaf, cream)); got != oat.color() {
		t.Errorf("a figure in green with a fair face stands on %v, want %v", got, oat.color())
	}
	if b := balls(t, scenecore3.StudioPresetProduct, matte(0.3)); PaperFor(b) != StudioPaper(b) {
		t.Error("a studio that was asked for stands on another paper than its own")
	}
}

// TestDefaultStudioShapes checks the light a model file is shown in as the default camera sees it on a matte ball: the side toward the key is about three times as bright as the one away from it, and white just fits the picture there.
func TestDefaultStudioShapes(t *testing.T) {
	b := balls(t, scenecore3.StudioPreset3Point, matte(0.85))
	StandOnPaper(b, math3d.Vec3{X: 0.7, Y: 0.68, Z: 0.64})
	sin, cos := math.Sincos(32 * math.Pi / 180)
	// toward is the direction that is right to the right of the picture, up in it and the rest toward the camera.
	toward := func(right, up float64) math3d.Vec3 {
		out := math.Sqrt(1 - right*right - up*up)
		return math3d.Vec3{X: float32(right*cos + out*sin), Y: float32(up), Z: float32(out*cos - right*sin)}
	}
	lit, shade := luminance(laid(b, StudioRoom(b), toward(-0.48, 0.33))), luminance(laid(b, StudioRoom(b), toward(0.57, -0.24)))
	if ratio := lit / shade; ratio < 2.9 || ratio > 4 {
		t.Errorf("the lit side of a ball has %.1f times the light of its shadow side, want about 3.5", ratio)
	}
	if level := lit / math.Pi; level < 0.85 || level > 1.1 {
		t.Errorf("a white surface that faces the key has radiance %.2f, want about 1", level)
	}
}
