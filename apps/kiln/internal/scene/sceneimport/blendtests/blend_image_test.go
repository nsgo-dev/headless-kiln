package blendtests

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// blendImages holds the image fixtures, which the shader bakes are checked against.
const blendImages = "../../../formats/blendshader/testdata/images/"

// baseColorImage decodes the base colour texture of the material named name, nil when there is none.
func baseColorImage(t *testing.T, doc *gltf.Document, images map[string]glbImage, name string) image.Image {
	t.Helper()
	for _, m := range doc.Materials {
		if m.Name != name || m.BaseColorTexture == nil {
			continue
		}
		img := doc.Images[doc.Textures[m.BaseColorTexture.TextureIndex].Source]
		pix, _, err := image.Decode(bytes.NewReader(images[img.Name].data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return pix
	}
	return nil
}

// TestConvertBlendImages converts the image fixture, whose images are read from files beside it, and compares it with Blender's glTF export: a UDIM material is split into a material per tile, named as Blender names them, its faces' UVs moved into the unit square and its base colour each tile's picture; a generated image becomes a texture; and the image sequence, the movie, the colour grid's labels and a colour space kiln does not convert are reported.
func TestConvertBlendImages(t *testing.T) {
	data, err := os.ReadFile(blendImages + "images_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(blendImages), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := os.ReadFile(blendImages + "images_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	gotImages, wantImages := glbImages(t, glb), glbImages(t, wantData)

	// The UDIM object's primitives: their materials and the range of their UVs.
	prims := func(doc *gltf.Document) map[string][4]float32 {
		out := map[string][4]float32{}
		for _, n := range doc.Nodes {
			if n.Name != "udim" || n.Mesh < 0 {
				continue
			}
			for _, p := range doc.Meshes[n.Mesh].Primitives {
				r := [4]float32{math.MaxFloat32, math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
				for _, uv := range p.TexCoords0 {
					r = [4]float32{min(r[0], uv.X), min(r[1], uv.Y), max(r[2], uv.X), max(r[3], uv.Y)}
				}
				out[doc.Materials[p.Material].Name] = r
			}
		}
		return out
	}
	got, want := prims(gotDoc), prims(wantDoc)
	t.Logf("udim primitives' UV ranges %v, Blender's %v", got, want)
	if len(got) != 2 || len(want) != 2 {
		t.Fatalf("udim primitives %v, Blender's %v", got, want)
	}
	for name, w := range want {
		g, ok := got[name]
		if !ok {
			t.Errorf("udim: no material %s; have %v", name, got)
			continue
		}
		for i := range 4 {
			if math.Abs(float64(g[i]-w[i])) > 1e-4 || g[i] < 0 || g[i] > 1 {
				t.Errorf("udim %s: UVs span %v, Blender's %v", name, g, w)
				break
			}
		}
		gi, wi := baseColorImage(t, gotDoc, gotImages, name), baseColorImage(t, wantDoc, wantImages, name)
		if gi == nil || wi == nil || gi.Bounds() != wi.Bounds() {
			t.Errorf("udim %s: base colour %v, Blender's %v", name, gi, wi)
			continue
		}
		for y := range wi.Bounds().Dy() {
			for x := range wi.Bounds().Dx() {
				gc, wc := color.NRGBAModel.Convert(gi.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(wi.At(x, y)).(color.NRGBA)
				if d := max(absDiff(gc.R, wc.R), absDiff(gc.G, wc.G), absDiff(gc.B, wc.B)); d > 1 {
					t.Fatalf("udim %s: pixel %d,%d %v, Blender's %v", name, x, y, gc, wc)
				}
			}
		}
	}

	for _, name := range []string{"gen_uv", "gen_color_f", "normal_map", "cs_acescg"} {
		if slices.IndexFunc(gotDoc.Materials, func(m gltf.Material) bool {
			return m.Name == name && (m.BaseColorTexture != nil || m.NormalTexture != nil)
		}) < 0 {
			t.Errorf("material %s has no texture", name)
		}
	}

	var dropped []string
	for _, d := range rep.Dropped {
		dropped = append(dropped, d.Kind+" "+d.Target+": "+d.Detail)
	}
	for _, want := range []string{"image sequence seq plays its frames 1 to 3", "movie", "colour grid gen_color is drawn without", `"AgX Log", which is read as sRGB`} {
		if !slices.ContainsFunc(dropped, func(d string) bool { return strings.Contains(d, want) }) {
			t.Errorf("no report of %q in %v", want, dropped)
		}
	}
	for _, d := range dropped {
		if strings.Contains(d, "udim") || strings.Contains(d, "not found") {
			t.Errorf("reported %s", d)
		}
	}
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
