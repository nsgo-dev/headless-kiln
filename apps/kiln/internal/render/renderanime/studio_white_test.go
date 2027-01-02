package renderanime

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/mesh3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestStudioKeepsWhiteShaded checks that a white ball does not burn out under any studio rig, and that a grey one is drawn as it is without the exposure for white.
func TestStudioKeepsWhiteShaded(t *testing.T) {
	ball, err := mesh3d.SphereMesh(1, 48, 24, mesh3d.SphereOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 1.6, Y: 1, Z: 3.2}, math3d.DegToRad(40), 1, 0.1, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	shot := func(preset string, grey float32, toneMap string, backdrop bool) []uint8 {
		b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "ball", Node: scene3d.NewNode("ball"), Parts: []scenemodel.Part{{Mesh: ball, Material: scenemodel.Material{Name: "paint", BaseColor: math3d.Vec4{X: grey, Y: grey, Z: grey, W: 1}, Roughness: 0.5}}}}}}
		scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: preset, Softbox: true})
		s := newSession(t, b, rendercore.Options{W: 64, H: 64, MSAA: 1, Transparent: !backdrop, ToneMap: toneMap})
		img, _, err := s.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	for _, preset := range scenecore5.StudioPresets {
		var covered, burnt int
		steps := map[uint8]bool{}
		for pix := shot(preset, 0.88, "", false); len(pix) > 0; pix = pix[4:] {
			if pix[3] < 255 {
				continue
			}
			covered++
			steps[pix[1]] = true
			if min(pix[0], pix[1], pix[2]) == 255 {
				burnt++
			}
		}
		if covered < 1000 || burnt*50 > covered || len(steps) < 40 {
			t.Errorf("%s: %d of the %d pixels of a white ball are plain white, and it has %d shades", preset, burnt, covered, len(steps))
		}
	}
	if !bytes.Equal(shot(scenecore3.StudioPresetProduct, 0.35, "", false), shot(scenecore3.StudioPresetProduct, 0.35, "none", false)) {
		t.Error("a grey ball is exposed as a white one is")
	}
	was, is := shot("", 0.88, "none", true), shot("", 0.88, "", true)
	for i := range 3 {
		if d := int(was[i]) - int(is[i]); d < -1 || d > 1 {
			t.Errorf("the backdrop of a white ball turns from %v to %v", was[:3], is[:3])
			break
		}
	}
}

// TestSessionsShareAWhiteModel draws a white ball from two sessions at a time, as kiln review does in two sizes: each gives the picture it gives alone, and the model keeps its backdrop.
func TestSessionsShareAWhiteModel(t *testing.T) {
	ball, err := mesh3d.SphereMesh(1, 24, 12, mesh3d.SphereOptions{})
	if err != nil {
		t.Fatal(err)
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 1.6, Y: 1, Z: 3.2}, math3d.DegToRad(40), 1, 0.1, 50)
	cam.LookAt(math3d.Vec3{}, math3d.Vec3{Y: 1})
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "ball", Node: scene3d.NewNode("ball"), Parts: []scenemodel.Part{{Mesh: ball, Material: scenemodel.Material{Name: "paint", BaseColor: math3d.Vec4{X: 0.88, Y: 0.88, Z: 0.88, W: 1}, Roughness: 0.5}}}}}}
	scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{Softbox: true})
	sky := b.Environment.SkyColor
	draw := func(s *Session) []uint8 {
		img, _, err := s.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Clone(img.Pix)
	}
	first := newSession(t, b, rendercore.Options{W: 32, H: 32, MSAA: 1})
	alone := draw(first)
	second := newSession(t, b, rendercore.Options{W: 32, H: 32, MSAA: 1})
	if !bytes.Equal(draw(first), alone) || !bytes.Equal(draw(second), alone) {
		t.Error("a white ball looks another way once a second session is open")
	}
	if b.Environment.SkyColor != sky {
		t.Errorf("the backdrop went from %v to %v", sky, b.Environment.SkyColor)
	}
}
