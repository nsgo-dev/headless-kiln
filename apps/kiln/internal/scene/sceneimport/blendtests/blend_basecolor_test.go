package blendtests

import (
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendBaseColorAboveOneMatchesBlender converts the base colour fixture (testdata/gen/make_basecolor_fixtures.py), whose materials take a constant base colour above 1 from an RGB node, a socket, a Blackbody, a Light Falloff and an adding Mix node, and holds each material's base colour and emission factors to Blender's glTF export of it, which clamps the base colour to [0, 1], and the clamps kiln reports to the materials it clamped.
func TestConvertBlendBaseColorAboveOneMatchesBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "basecolor_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var clamped []string
	for _, d := range rep.Dropped {
		if d.Kind != blendshader.KindClamp {
			t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
			continue
		}
		clamped = append(clamped, d.Target)
	}
	slices.Sort(clamped)
	if want := []string{"blackbody", "falloff", "mix_add", "rgb", "rgb_emission", "socket"}; !slices.Equal(clamped, want) {
		t.Errorf("reported clamps of %v, want %v", clamped, want)
	}
	wantData, err := os.ReadFile(dir + "basecolor_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	got := map[string]gltf.Material{}
	for _, m := range gotDoc.Materials {
		got[m.Name] = m
	}
	if len(wantDoc.Materials) != 7 {
		t.Fatalf("Blender's export has %d materials, want 7", len(wantDoc.Materials))
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= 1e-5 }
	for _, w := range wantDoc.Materials {
		g, ok := got[w.Name]
		if !ok {
			t.Errorf("no material %s", w.Name)
			continue
		}
		gc, wc := g.BaseColorFactor, w.BaseColorFactor
		if !near(gc.X, wc.X) || !near(gc.Y, wc.Y) || !near(gc.Z, wc.Z) || !near(gc.W, wc.W) {
			t.Errorf("%s: base colour %v, Blender's %v", w.Name, gc, wc)
		}
		if ge, we := g.EmissiveFactor, w.EmissiveFactor; !near(ge.X, we.X) || !near(ge.Y, we.Y) || !near(ge.Z, we.Z) {
			t.Errorf("%s: emission %v, Blender's %v", w.Name, ge, we)
		}
	}
}
