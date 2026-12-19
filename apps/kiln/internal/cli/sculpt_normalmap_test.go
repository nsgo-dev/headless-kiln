package cli

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// ribbedBallYAML is a ball whose horizontal ribs exist only as a normal layer, sampled coarsely and decimated, so only a baked normal map carries them.
const ribbedBallYAML = `version: 1
name: ball
resolution: 40
triangles: 600
color: '#c8b8a0'
primitives:
  - shape: sphere
    pos: [0, 0.3, 0]
    radius: 0.3
    detail:
      - type: stripes
        layer: %s
        amplitude: 0.02
        scale: 0.15
        dir: [0, 1, 0]
`

// TestSculptNormalMapGLB bakes the ribbed ball's normal layer at 128 texels: the .glb carries a 128x128 normalTexture and TANGENT on every primitive, -json reports normalMap, and the clay preview shows the ribs: it differs clearly from the preview of the same ball with the layer unbaked.
func TestSculptNormalMapGLB(t *testing.T) {
	dir := t.TempDir()
	preview := filepath.Join(dir, "ball.png")
	sr, _ := sculptIn(t, dir, "ball", strings.ReplaceAll(ribbedBallYAML, "%s", "normal"), filepath.Join(dir, "ball.glb"), "-normal-map", "128", "-preview", preview, "-size", "64x36")
	nm := sr.NormalMap
	// Coverage depends on how the charts pack, which fused multiply-adds shift between architectures (about 0.21 on arm64, 0.19 on amd64), so it only has to show the map is not nearly empty.
	if nm == nil || nm.Size != 128 || nm.Coverage <= 0.1 || nm.Cage <= 0 || nm.Misses != 0 {
		t.Fatalf("normalMap = %+v, want a 128-texel map covering the charts with no misses", nm)
	}
	for _, d := range sr.Diagnostics {
		if d.Code == diag.CodeSculptDetailUnbaked || d.Code == diag.CodeSculptNormalMapMiss {
			t.Errorf("unexpected %s", d.String())
		}
	}
	gdoc, err := gltf.LoadFS(os.DirFS(dir), "ball.glb")
	if err != nil {
		t.Fatal(err)
	}
	if len(gdoc.Materials) == 0 {
		t.Fatal("no materials")
	}
	for _, m := range gdoc.Materials {
		if m.NormalTexture == nil {
			t.Fatalf("material %q has no normalTexture", m.Name)
		}
		img, err := gdoc.DecodeImage(gdoc.Textures[m.NormalTexture.TextureIndex].ImageIndex())
		if err != nil {
			t.Fatal(err)
		}
		if b := img.Bounds(); b.Dx() != 128 || b.Dy() != 128 {
			t.Fatalf("normal map is %v, want 128x128", b)
		}
	}
	for _, m := range gdoc.Meshes {
		for _, p := range m.Primitives {
			if _, ok := p.Attributes["TANGENT"]; !ok {
				t.Fatalf("mesh %q has no TANGENT", m.Name)
			}
		}
	}
	// The baked map follows the chart packing, which fused multiply-adds shift between architectures, so no pixel golden holds it across GOARCH; instead the preview must differ clearly from the same ball with the layer left unbaked, where the ribs exist nowhere.
	flatPreview := filepath.Join(dir, "flat.png")
	sculptIn(t, dir, "flat", strings.ReplaceAll(ribbedBallYAML, "%s", "normal"), filepath.Join(dir, "flat.glb"), "-normal-map", "off", "-preview", flatPreview, "-size", "64x36")
	ribbed, flat := readPNG(t, preview), readPNG(t, flatPreview)
	// The preview has an opaque backdrop, so the ball is where the unbaked preview differs from its corner pixel.
	var changed, covered int
	for i := 0; i+3 < len(flat.Pix); i += 4 {
		if flat.Pix[i] == flat.Pix[0] && flat.Pix[i+1] == flat.Pix[1] && flat.Pix[i+2] == flat.Pix[2] {
			continue
		}
		covered++
		for c := range 3 {
			if d := int(ribbed.Pix[i+c]) - int(flat.Pix[i+c]); d > 8 || d < -8 {
				changed++
				break
			}
		}
	}
	if covered == 0 || changed*3 < covered {
		t.Errorf("baked normal map changes %d of the ball's %d preview pixels by more than 8, want at least a third (about two thirds on arm64 and amd64): the ribs do not show", changed, covered)
	}
}

// TestSculptNormalMapUnbaked checks the sculpt-detail-unbaked warning when a normal layer is not baked, with -normal-map off and for an .obj, and that auto bakes the normal layer into a .glb, starting at 1024, but bakes nothing for mesh detail alone.
func TestSculptNormalMapUnbaked(t *testing.T) {
	dir := t.TempDir()
	normal := strings.ReplaceAll(ribbedBallYAML, "%s", "normal")
	unbaked := func(sr sculptResult) bool {
		for _, d := range sr.Diagnostics {
			if d.Code == diag.CodeSculptDetailUnbaked {
				return d.Severity == diag.Warning
			}
		}
		return false
	}
	if sr, _ := sculptIn(t, dir, "off", normal, filepath.Join(dir, "off.glb"), "-normal-map", "off"); !unbaked(sr) || sr.NormalMap != nil {
		t.Errorf("-normal-map off: %+v, want sculpt-detail-unbaked and no normal map", sr.Diagnostics)
	}
	if sr, _ := sculptIn(t, dir, "obj", normal, filepath.Join(dir, "obj.obj")); !unbaked(sr) || sr.NormalMap != nil {
		t.Errorf(".obj: %+v, want sculpt-detail-unbaked and no normal map", sr.Diagnostics)
	}
	if sr, _ := sculptIn(t, dir, "auto", normal, filepath.Join(dir, "auto.glb")); unbaked(sr) || sr.NormalMap == nil || sr.NormalMap.Size != 1024 {
		t.Errorf("auto with a normal layer: normalMap %+v, diagnostics %+v, want a 1024 bake", sr.NormalMap, sr.Diagnostics)
	}
	if sr, _ := sculptIn(t, dir, "mesh", strings.ReplaceAll(ribbedBallYAML, "%s", "mesh"), filepath.Join(dir, "mesh.glb")); unbaked(sr) || sr.NormalMap != nil || sr.UVCharts != 0 {
		t.Errorf("auto with mesh detail only: normalMap %+v, %d UV charts, want no bake and no unwrap", sr.NormalMap, sr.UVCharts)
	}
}

// TestSculptNormalMapUsage checks the usage errors: a size that is not a power of two from 64 to 2048, a size different from -color-texture's, and a size for an output that carries no materials.
func TestSculptNormalMapUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "ball.sculpt.yaml")
	writeFile(t, in, strings.ReplaceAll(ribbedBallYAML, "%s", "normal"))
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-normal-map", "100"}, "-normal-map must be auto, off or a power of two"},
		{[]string{"-normal-map", "256", "-color-texture", "512"}, "must be the same size"},
		{[]string{"-normal-map", "256", "-o", filepath.Join(dir, "ball.obj")}, "-normal-map 256 needs a .glb, .fbx or USD output"},
	} {
		args := append([]string{"sculpt", in, "-o", filepath.Join(dir, "ball.glb")}, c.args...)
		code, _, stderr := runCapture(t, args...)
		if code != ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stderr %q, want a usage error mentioning %q", c.args, code, stderr, c.want)
		}
	}
}

// litFrame renders the scene a .glb sculpt is placed in through NSGo Game's lit renderer in the given render shading ("" for lit), after edit changes the loaded scene.
func litFrame(t *testing.T, dir, glb, shading string, w, h int, edit func(*sceneclothedit1.Scene)) *image.RGBA {
	t.Helper()
	path := filepath.Join(dir, strings.TrimSuffix(glb, ".glb")+".scene.yaml")
	writeFile(t, path, `version: 4
name: Lit
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.3
        posZ: 1.3
        camera:
          fov: 40
          current: true
      - id: key
        "y": 5
        rotX: -0.5
        rotY: 0.4
        light:
          kind: directional
      - id: hero
        model: `+glb+"\n")
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil || sc == nil || diag.HasErrors(ds) {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	if edit != nil {
		edit(sc)
	}
	sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: w, H: h, Shading: shading})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	cam, ok := sc.Built.ActiveCamera(float32(w) / float32(h))
	if !ok {
		t.Fatal("no camera")
	}
	img, _, err := sess.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// meanDiff is the mean absolute difference of two images' colour channels.
func meanDiff(a, b *image.RGBA) float64 {
	var sum float64
	for i := 0; i < len(a.Pix); i += 4 {
		for c := range 3 {
			sum += math.Abs(float64(a.Pix[i+c]) - float64(b.Pix[i+c]))
		}
	}
	return sum / float64(len(a.Pix)/4*3)
}

// TestSculptNormalMapHandedness renders the ribbed ball through NSGo Game's lit renderer three ways: with the ribs baked into a normal map and loaded back from the .glb with its TANGENT, with the same normal map's green channel flipped (the other handedness), and with the ribs meshed at a high resolution. The baked ribs must look like the meshed ones, and much more so than the flipped ones, so the bake, the exported tangents and the renderer agree on glTF's frame.
func TestSculptNormalMapHandedness(t *testing.T) {
	dir := t.TempDir()
	sculptIn(t, dir, "baked", strings.ReplaceAll(ribbedBallYAML, "%s", "normal"), filepath.Join(dir, "baked.glb"), "-normal-map", "512")
	meshed := strings.ReplaceAll(strings.ReplaceAll(ribbedBallYAML, "%s", "mesh"), "resolution: 40\ntriangles: 600\n", "resolution: 160\n")
	sculptIn(t, dir, "meshed", meshed, filepath.Join(dir, "meshed.glb"))
	const w, h = 160, 90
	want := litFrame(t, dir, "meshed.glb", "", w, h, nil)
	baked := litFrame(t, dir, "baked.glb", "", w, h, nil)
	flipped := litFrame(t, dir, "baked.glb", "", w, h, func(sc *sceneclothedit1.Scene) {
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				tex := d.Parts[i].Material.NormalTexture
				if tex == nil {
					t.Fatal("the loaded .glb part has no normal map")
				}
				b := tex.Image.Bounds()
				out := image.NewNRGBA(b)
				for y := b.Min.Y; y < b.Max.Y; y++ {
					for x := b.Min.X; x < b.Max.X; x++ {
						r, g, bl, a := tex.Image.At(x, y).RGBA()
						o := out.PixOffset(x, y)
						out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = uint8(r>>8), 255-uint8(g>>8), uint8(bl>>8), uint8(a>>8)
					}
				}
				cp := *tex
				cp.Image = out
				d.Parts[i].Material.NormalTexture = &cp
			}
		}
	})
	good, bad := meanDiff(baked, want), meanDiff(flipped, want)
	t.Logf("mean channel difference from the meshed ribs: baked %.3f, flipped %.3f", good, bad)
	if good > 0.6*bad {
		t.Fatalf("the baked ribs differ from the meshed ones by %.3f, the flipped bake by %.3f: the bake's handedness does not match the renderer's", good, bad)
	}
}

// TestSculptNormalMapClay renders the ribbed ball with its ribs baked into a normal map under -shading clay: the clay material keeps the map, so the frame shows the ribs, close to the meshed ribs in clay and far from the same baked ball with its map dropped.
func TestSculptNormalMapClay(t *testing.T) {
	dir := t.TempDir()
	sculptIn(t, dir, "baked", strings.ReplaceAll(ribbedBallYAML, "%s", "normal"), filepath.Join(dir, "baked.glb"), "-normal-map", "512")
	meshed := strings.ReplaceAll(strings.ReplaceAll(ribbedBallYAML, "%s", "mesh"), "resolution: 40\ntriangles: 600\n", "resolution: 160\n")
	sculptIn(t, dir, "meshed", meshed, filepath.Join(dir, "meshed.glb"))
	const w, h = 160, 90
	want := litFrame(t, dir, "meshed.glb", rendercore.ShadingClay, w, h, nil)
	baked := litFrame(t, dir, "baked.glb", rendercore.ShadingClay, w, h, nil)
	bare := litFrame(t, dir, "baked.glb", rendercore.ShadingClay, w, h, func(sc *sceneclothedit1.Scene) {
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				if d.Parts[i].Material.NormalTexture == nil {
					t.Fatal("the loaded .glb part has no normal map")
				}
				d.Parts[i].Material.NormalTexture = nil
			}
		}
	})
	good, bad := meanDiff(baked, want), meanDiff(bare, want)
	t.Logf("mean channel difference from the meshed ribs in clay: baked %.3f, map dropped %.3f", good, bad)
	if good > 0.6*bad {
		t.Fatalf("in clay the baked ribs differ from the meshed ones by %.3f, the ball without its map by %.3f: clay does not draw the normal map", good, bad)
	}
}

// eyeYAML is a 0.6 m body with a 3 cm eye whose fine wrinkles exist only as a normal layer, so the map must give the small eye enough texels.
const eyeYAML = `version: 1
name: eye
resolution: 64
triangles: 3000
color: '#b0a090'
primitives:
  - shape: ellipsoid
    pos: [0, 0.3, 0]
    radii: [0.3, 0.2, 0.25]
  - shape: sphere
    pos: [0.2, 0.4, 0.15]
    radius: 0.03
    k: 0.005
    detail:
      - type: ridged
        layer: normal
        amplitude: 0.0004
        scale: 0.0016
        octaves: 1
`

// TestSculptNormalMapDensity checks that -normal-map auto grows to 2048 texels when 1024 would give a small part's normal layer fewer than two texels across its finest octave, that -json reports how many texels each normal layer gets, at least twice as many at 1024 as at 512, and that a map too coarse for a layer is a sculpt-normal-map-coarse warning on the layer's line naming the size that carries it.
func TestSculptNormalMapDensity(t *testing.T) {
	dir := t.TempDir()
	auto, _ := sculptIn(t, dir, "auto", eyeYAML, filepath.Join(dir, "auto.glb"))
	if auto.NormalMap == nil || auto.NormalMap.Size != 2048 || len(auto.NormalMap.Layers) != 1 {
		t.Fatalf("auto: normalMap %+v, want a 2048 bake measuring one layer", auto.NormalMap)
	}
	if l := auto.NormalMap.Layers[0]; l.Path != "primitives[1].detail[0]" || l.Texels < scenesculpt.SculptNormalMinTexels {
		t.Errorf("auto: layer %+v, want primitives[1].detail[0] with at least %d texels", l, scenesculpt.SculptNormalMinTexels)
	}
	coarse := func(sr sculptResult) *diag.Diagnostic {
		for i, d := range sr.Diagnostics {
			if d.Code == diag.CodeSculptNormalMapCoarse {
				return &sr.Diagnostics[i]
			}
		}
		return nil
	}
	if d := coarse(auto); d != nil {
		t.Errorf("auto: %s", d.Message)
	}
	small, _ := sculptIn(t, dir, "small", eyeYAML, filepath.Join(dir, "small.glb"), "-normal-map", "512")
	mid, _ := sculptIn(t, dir, "mid", eyeYAML, filepath.Join(dir, "mid.glb"), "-normal-map", "1024")
	if len(small.NormalMap.Layers) != 1 || len(mid.NormalMap.Layers) != 1 {
		t.Fatalf("layers at 256 %+v and at 1024 %+v, want one each", small.NormalMap.Layers, mid.NormalMap.Layers)
	}
	// The charts' padding takes a larger share of a smaller map, so the ratio is at least the 2 of the sizes.
	if r := mid.NormalMap.Layers[0].Texels / small.NormalMap.Layers[0].Texels; r < 1.9 || r > 3 {
		t.Errorf("1024 gives %v texels and 512 %v, a ratio of %.2f, want about 2", mid.NormalMap.Layers[0].Texels, small.NormalMap.Layers[0].Texels, r)
	}
	d := coarse(small)
	if d == nil || d.Severity != diag.Warning || d.Field != "primitives[1].detail[0]" || d.Line != 15 || !strings.Contains(d.Fix, "-normal-map 2048") {
		t.Fatalf("512: %+v, want a sculpt-normal-map-coarse warning on line 15 whose fix names -normal-map 2048", d)
	}
	// The ribbed ball's coarse ribs keep the 1024 start.
	if sr, _ := sculptIn(t, dir, "ball", strings.ReplaceAll(ribbedBallYAML, "%s", "normal"), filepath.Join(dir, "ball.glb")); sr.NormalMap == nil || sr.NormalMap.Size != 1024 || coarse(sr) != nil {
		t.Errorf("ribbed ball: %+v, want a 1024 bake without a coarse warning", sr.NormalMap)
	}
}
