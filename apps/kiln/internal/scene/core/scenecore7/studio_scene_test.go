package scenecore7

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestStudioInAScene checks that the lamps of the default studio suit a scene that brings a sky or image-based light of its own: a sky cannot be exposed for the model, so the lamps burn as much brighter as they would be lifted, and light of the scene's own needs no stronger key beside it.
func TestStudioInAScene(t *testing.T) {
	keyIn := func(env scenemodel.Environment) (key, room float32) {
		b := &scenemodel.Built{Environment: env}
		ApplyStudioLightingWith(b, scenecore3.StudioOptions{Softbox: true})
		return *b.Lights[0].Doc.Intensity, b.Environment.IBLIntensity
	}
	key, room := keyIn(scenemodel.Environment{})
	if k, r := keyIn(scenemodel.Environment{Present: true, SkyKind: sceneformat.SkyColor}); k != key || r != room {
		t.Errorf("before a plain sky the key burns at %.2f and the room at %.2f, want %.2f and %.2f", k, r, key, room)
	}
	if k, r := keyIn(scenemodel.Environment{Present: true, SkyKind: sceneformat.SkyGradient}); math.Abs(float64(k/key-mostLift)) > 1e-3 || math.Abs(float64(r/room-mostLift)) > 1e-3 {
		t.Errorf("under a gradient sky the key burns at %.2f and the room at %.2f, want %.1f times %.2f and %.2f", k, r, mostLift, key, room)
	}
	beside := scenecore6.StudioRigFor(scenecore3.StudioPreset3Point).Lights[0].Beside
	if k, r := keyIn(scenemodel.Environment{Present: true, SkyKind: sceneformat.SkyGradient, IBLIntensity: 1}); math.Abs(float64(key/k-beside)) > 1e-3 || r != 1 {
		t.Errorf("beside image-based light of the scene the key burns at %.2f and that light at %.2f, want %.2f and 1", k, r, key/beside)
	}
}

// TestMetalBesideThePaper checks that metal on the paper of the default studio mirrors its softboxes as bright against the paper as in the other studios, whose room gives way to no key.
func TestMetalBesideThePaper(t *testing.T) {
	ratio := func(preset string) float32 {
		b := balls(t, preset, metal(0.05))
		StandOnPaper(b, math3d.Vec3{X: 0.6, Y: 0.6, Z: 0.6})
		key, _, ok := roomOf(b)
		if !ok {
			t.Fatalf("%s: the model stands in no room", preset)
		}
		return max(key.panels, 1) / key.paper.Y
	}
	even, keyed := ratio(scenecore3.StudioPresetProduct), ratio(scenecore3.StudioPreset3Point)
	if math.Abs(float64(keyed/even-1)) > 0.02 {
		t.Errorf("the softboxes stand at %.2f against the paper, and at %.2f in the product studio", keyed, even)
	}
}

// TestBlackGetsMoreFill checks that a model that is black nearly all over gets more light from the room and the lamps behind it and no more from the key, and that one with a few black parts is lit as any other.
func TestBlackGetsMoreFill(t *testing.T) {
	light := func(materials ...scenemodel.Material) (key, fill, rim, room float32) {
		b := balls(t, scenecore3.StudioPreset3Point, materials...)
		return *b.Lights[0].Doc.Intensity, *b.Lights[1].Doc.Intensity, *b.Lights[2].Doc.Intensity, b.Environment.IBLIntensity
	}
	key, fill, rim, room := light(matte(0.3))
	if k, f, r, i := light(matte(0.3), matte(0.3), matte(0.3), matte(0.01)); k != key || f != fill || r != rim || i != room {
		t.Errorf("one black part in four changes the light from %v, %v, %v, %v to %v, %v, %v, %v", key, fill, rim, room, k, f, r, i)
	}
	k, f, r, i := light(matte(0.01), matte(0.01), matte(0.01), matte(0.8))
	if k != key {
		t.Errorf("the key of a black model burns at %v, want %v", k, key)
	}
	for name, more := range map[string]float32{"fill": f / fill, "rim": r / rim, "room": i / room} {
		if more < 1.7 || more > 2 {
			t.Errorf("the %s of a black model gives %.2f times its light", name, more)
		}
	}
}
