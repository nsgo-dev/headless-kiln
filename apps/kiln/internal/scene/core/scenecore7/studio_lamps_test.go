package scenecore7

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// laid is the light room and the lamps of b lay on a surface that faces n.
func laid(b *scenemodel.Built, room *render3d.HDRCubemap, n math3d.Vec3) math3d.Vec3 {
	var sum math3d.Vec3
	eachTexel(room, func(c *[3]float32, toward math3d.Vec3, solid float32) {
		if cos := toward.Dot(n); cos > 0 {
			sum = sum.Add(math3d.Vec3{X: c[0], Y: c[1], Z: c[2]}.Scale(cos * solid * b.Environment.IBLIntensity))
		}
	})
	for _, l := range b.Lights {
		if lamp, ok := lampOf(l); ok {
			sum = sum.Add(lamp.light.Scale(max(0, lamp.toward.Dot(n))))
		}
	}
	return sum
}

// TestTracedStudioKeepsTheLight checks that hanging the lamps of a studio as softboxes and spreading its panels out lays as much light on every side of a matte model as the bare lamps and the room did.
func TestTracedStudioKeepsTheLight(t *testing.T) {
	for _, preset := range scenecore5.StudioPresets {
		for _, paper := range []math3d.Vec3{{}, {X: 0.6, Y: 0.6, Z: 0.6}} {
			b := &scenemodel.Built{}
			ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: preset, Softbox: true})
			if paper != (math3d.Vec3{}) {
				StandOnPaper(b, paper)
			}
			before := StudioRoom(b)
			studio, room, lamps := TracedStudio(b, false, StudioLook{}, math3d.Vec3{})
			if before == nil || room == nil || lamps == nil || len(studio.Lights) > 0 || len(b.Lights) == 0 {
				t.Fatalf("%s: the lamps do not hang in the room", preset)
			}
			for _, n := range []math3d.Vec3{{Y: 1}, {Z: 1}, {X: 1}, {X: -1}, {Z: -1}, {X: 0.5, Y: 0.6, Z: 0.62}, {X: -0.5, Y: 0.6, Z: 0.62}} {
				was, is := laid(b, before, n.Norm()), laid(studio, room, n.Norm())
				if ratio := is.Y / was.Y; ratio < 0.88 || ratio > 1.12 {
					t.Errorf("%s, paper %v: a surface that faces %v gets %.2f times the light it did (%v, was %v)", preset, paper.X, n, ratio, is, was)
				}
			}
			if bare, same, lamps := TracedStudio(b, true, StudioLook{}, math3d.Vec3{}); same != before || lamps != nil || len(bare.Lights) != len(b.Lights) {
				t.Errorf("%s: caustics lost the lamps their photons start from", preset)
			}
			if _, again, _ := TracedStudio(b, false, StudioLook{}, math3d.Vec3{}); again != room {
				t.Errorf("%s: the next frame builds the room anew", preset)
			}
		}
	}
}

// TestStudioSoftboxIsCrisp checks the key's softbox as gloss shows it: as bright as makes a 4 % reflection nearly white all over, and dark a degree beside it.
func TestStudioSoftboxIsCrisp(t *testing.T) {
	b := &scenemodel.Built{}
	ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: scenecore3.StudioPreset3Point, Softbox: true})
	_, room, _ := TracedStudio(b, false, StudioLook{}, math3d.Vec3{})
	key, ok := lampOf(b.Lights[0])
	if !ok {
		t.Fatal("the key is no lamp a softbox can replace")
	}
	right := (math3d.Vec3{Y: 1}).Cross(key.toward).Norm()
	at := func(degrees float32) float32 {
		return room.Sample(key.toward.Add(right.Scale(degrees * 0.01745)).Norm())[1] * b.Environment.IBLIntensity
	}
	for _, d := range []float32{-7, 0, 7} {
		if v := at(d); v < 0.8*keyBoxRadiance || v > 1.3*keyBoxRadiance {
			t.Errorf("%v degrees from its middle the softbox of the key has radiance %.1f, want about %v", d, v, keyBoxRadiance)
		}
	}
	for _, d := range []float32{-10.5, 10.5} {
		if v := at(d); v > 4 {
			t.Errorf("%v degrees from its middle, beside the softbox of the key, the room has radiance %.1f", d, v)
		}
	}
}
