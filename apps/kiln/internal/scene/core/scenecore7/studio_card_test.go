package scenecore7

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// onGrey is b lit by the default studio on light grey paper.
func onGrey() (b *scenemodel.Built, key roomKey) {
	b = &scenemodel.Built{}
	ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: scenecore3.StudioPreset3Point, Softbox: true})
	StandOnPaper(b, math3d.Vec3{X: 0.63, Y: 0.63, Z: 0.64})
	key, _, _ = roomOf(b)
	return b, key
}

// TestCardRunsAcrossPlates checks that an upright plate mirrors a run from bright to dark by both renderers, from the usual cameras, where plain paper showed it one grey.
func TestCardRunsAcrossPlates(t *testing.T) {
	b, _ := onGrey()
	_, room, _ := TracedStudio(b, false, StudioLook{Card: 1}, math3d.Vec3{})
	_, drawn, _ := TracedStudio(b, false, StudioLook{Drawn: 1, Card: 1}, math3d.Vec3{})
	baked := func(toward math3d.Vec3) float32 {
		// Of its four levels the last is for a roughness of 1.
		return b.Environment.IBLPrefilter.SampleLOD(toward, 3*0.25)[1]
	}
	traced := func(room *render3d.HDRCubemap) func(math3d.Vec3) float32 {
		return func(toward math3d.Vec3) float32 { return room.Sample(toward)[1] }
	}
	for _, turn := range []float64{-40, 0, 30} {
		for _, up := range []float64{10, 20, 30} {
			// A plate that fills the picture of a 35 degree lens mirrors this much of the room.
			run := func(light func(math3d.Vec3) float32) float32 {
				lo, hi := float32(math.Inf(1)), float32(0)
				for d := -14.0; d <= 14; d++ {
					down, side := (up+d)*math.Pi/180, -turn*math.Pi/180
					v := light(math3d.Vec3{X: float32(math.Cos(down) * math.Sin(side)), Y: float32(-math.Sin(down)), Z: float32(math.Cos(down) * math.Cos(side))})
					lo, hi = min(lo, v), max(hi, v)
				}
				return hi / lo
			}
			if r := run(baked); r < 1.6 {
				t.Errorf("seen from %v, %v a plate drawn by the rasterizer runs over %.2f times its light", turn, up, r)
			}
			for name, room := range map[string]*render3d.HDRCubemap{"soft": room, "drawn": drawn} {
				if r := run(traced(room)); r < 2.2 {
					t.Errorf("seen from %v, %v a plate traced in the %s room runs over %.2f times its light", turn, up, name, r)
				}
			}
		}
	}
}

// TestCardLeavesMatteAlone checks that matte surfaces that face any way get the light plain paper gave them.
func TestCardLeavesMatteAlone(t *testing.T) {
	b, key := onGrey()
	plain := paperRoom(spreadRoom(softboxRoom(key.yaw).SkyCubemap), key.paper)
	carded := paperRoom(plain, key.paper)
	hangCard(carded, key, 1)
	for _, n := range []math3d.Vec3{{Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}, {X: 1}, {X: -1}, {X: 0.5, Y: 0.6, Z: 0.62}, {X: 0.5, Y: -0.6, Z: 0.62}, {X: -0.5, Y: -0.6, Z: -0.62}} {
		was, is := laid(b, plain, n.Norm()), laid(b, carded, n.Norm())
		if ratio := is.Y / was.Y; math.Abs(float64(ratio-1)) > 0.03 {
			t.Errorf("a matte surface that faces %v gets %.3f times the light it did", n, ratio)
		}
	}
}
