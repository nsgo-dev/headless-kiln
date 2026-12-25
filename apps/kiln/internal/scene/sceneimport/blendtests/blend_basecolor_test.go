package blendtests

import (
	"bytes"
	"image"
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

// TestConvertBlendOcclusionMatchesBlender converts the occlusion fixture (testdata/gen/make_occlusion_fixtures.py), whose materials feed the Occlusion input of the glTF Material Output group, and holds each material's occlusion texture, its strength and the red the occlusion is read from to Blender's glTF export of it, with whether it is the metallic-roughness texture too. The images used as they are keep their bytes, and an occlusion the same all over, which glTF cannot hold, is reported.
func TestConvertBlendOcclusionMatchesBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "occlusion_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 1 || rep.Dropped[0].Target != "flat" {
		t.Errorf("reported %+v, want the occlusion of flat alone", rep.Dropped)
	}
	wantData, err := os.ReadFile(dir + "occlusion_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	type occlusion struct {
		strength float32
		packed   bool
		img      glbImage
	}
	read := func(glb []byte) map[string]*occlusion {
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		images := glbImages(t, glb)
		source := func(r *gltf.TextureRef) int { return doc.Textures[r.TextureIndex].Source }
		out := map[string]*occlusion{}
		for _, m := range doc.Materials {
			out[m.Name] = nil
			if o := m.OcclusionTexture; o != nil {
				mr := m.MetallicRoughnessTexture
				out[m.Name] = &occlusion{strength: o.Strength, packed: mr != nil && source(mr) == source(o), img: images[doc.Images[source(o)].Name]}
			}
		}
		return out
	}
	got, want := read(glb), read(wantData)
	if len(want) != 6 {
		t.Fatalf("Blender's export has %d materials, want 6", len(want))
	}
	for name, w := range want {
		g, ok := got[name]
		if !ok || (g == nil) != (w == nil) {
			t.Errorf("%s: occlusion %+v, Blender's %+v", name, g, w)
			continue
		}
		if w == nil {
			continue
		}
		if math.Abs(float64(g.strength-w.strength)) > 1e-6 || g.packed != w.packed {
			t.Errorf("%s: strength %v, shared with the metallic-roughness texture %v; Blender's %v, %v", name, g.strength, g.packed, w.strength, w.packed)
		}
		if name != "green" {
			if !bytes.Equal(g.img.data, w.img.data) {
				t.Errorf("%s: the image is not the material's own", name)
			}
			continue
		}
		gp, _, err := image.Decode(bytes.NewReader(g.img.data))
		if err != nil {
			t.Fatal(err)
		}
		wp, _, err := image.Decode(bytes.NewReader(w.img.data))
		if err != nil {
			t.Fatal(err)
		}
		if gp.Bounds() != wp.Bounds() {
			t.Fatalf("%s: the image is %v, Blender's %v", name, gp.Bounds(), wp.Bounds())
		}
		for y := range gp.Bounds().Dy() {
			for x := range gp.Bounds().Dx() {
				gr, _, _, _ := gp.At(x, y).RGBA()
				wr, _, _, _ := wp.At(x, y).RGBA()
				if d := int(gr>>8) - int(wr>>8); d < -1 || d > 1 {
					t.Fatalf("%s: occlusion %d at %d, %d, Blender's %d", name, gr>>8, x, y, wr>>8)
				}
			}
		}
	}
}
