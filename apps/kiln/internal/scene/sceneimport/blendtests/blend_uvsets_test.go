package blendtests

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendUVSetsMatchBlender converts the UV set fixture (testdata/gen/make_uvsets_fixtures.py) and holds each mesh's vertices, with every UV map they carry, to Blender's glTF export of it: the same vertices, split where any map splits them, and the same TEXCOORD sets. Blender writes the maps in their order and points textures at the render one; kiln writes the render map first, as TEXCOORD_0, and the others after it in their order, so Blender's sets are put in that order before they are compared.
func TestConvertBlendUVSetsMatchBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "uv/uvsets_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
	}
	wantData, err := os.ReadFile(dir + "uv/uvsets_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	// The index of each mesh's render UV map among its maps, as the fixture sets it.
	render := map[string]int{"grid": 0, "render_second": 1, "single": 0}
	wantSets := map[string]int{"grid": 3, "render_second": 2, "single": 1}
	for name, ri := range render {
		g, w := uvVertices(t, gotDoc, name, -1), uvVertices(t, wantDoc, name, ri)
		t.Logf("%s: %d vertices, Blender's %d", name, len(g), len(w))
		if len(w) == 0 || strings.Count(w[0], "|") != wantSets[name] {
			t.Fatalf("%s: Blender's vertices %v, want %d UV sets", name, w, wantSets[name])
		}
		if !slices.Equal(g, w) {
			t.Errorf("%s: vertices\n%v\nBlender's\n%v", name, g, w)
		}
	}
}

// uvVertices returns the vertices of the node's primitive, each its position and its UV sets, sorted. With render at 0 or more, the set of that index is put first, as kiln orders them.
func uvVertices(t *testing.T, doc *gltf.Document, name string, render int) []string {
	t.Helper()
	for _, n := range doc.Nodes {
		if n.Name != name || n.Mesh < 0 {
			continue
		}
		prims := doc.Meshes[n.Mesh].Primitives
		if len(prims) != 1 {
			t.Fatalf("%s: %d primitives", name, len(prims))
		}
		p := prims[0]
		sets := slices.Clone(p.TexCoords)
		if render > 0 {
			r := sets[render]
			sets = append([][]math3d.Vec2{r}, slices.Delete(sets, render, render+1)...)
		}
		r := func(v float32) string { return fmt.Sprintf("%.4f", math.Round(float64(v)*1e4)/1e4+0) }
		var out []string
		for i, v := range p.Positions {
			var b strings.Builder
			b.WriteString(r(v.X) + "," + r(v.Y) + "," + r(v.Z))
			for _, s := range sets {
				b.WriteString("|" + r(s[i].X) + "," + r(s[i].Y))
			}
			out = append(out, b.String())
		}
		slices.Sort(out)
		return out
	}
	t.Fatalf("no mesh node %s", name)
	return nil
}

// TestConvertBlendTiledTexturesMatchBlender converts the tiling fixture (testdata/gen/make_tiled_fixtures.py), whose materials sample their images through Mapping nodes. A material whose images share one Mapping keeps them as they are with the texture transform of Blender's glTF export. One that mixes a Mapping with the UV map as it is bakes the repeated image at every texel it repeats to, up to a size it is reported beyond.
func TestConvertBlendTiledTexturesMatchBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "tiled_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != blendshader.KindResolution || rep.Dropped[0].Target != "dense" || !strings.Contains(rep.Dropped[0].Detail, "-bake-size") {
		t.Errorf("reported %+v, want the resolution dense loses alone", rep.Dropped)
	}
	wantData, err := os.ReadFile(dir + "tiled_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	type slot struct {
		transform gltf.TextureTransform
		data      []byte
	}
	read := func(glb []byte) map[string]slot {
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		images := glbImages(t, glb)
		out := map[string]slot{}
		for _, m := range doc.Materials {
			for name, r := range map[string]*gltf.TextureRef{"color": m.BaseColorTexture, "rough": m.MetallicRoughnessTexture, "normal": m.NormalTexture} {
				if r == nil {
					continue
				}
				s := slot{transform: gltf.DefaultTextureTransform(), data: images[doc.Images[doc.Textures[r.TextureIndex].Source].Name].data}
				if r.Transform != nil {
					s.transform = *r.Transform
				}
				out[m.Name+" "+name] = s
			}
		}
		return out
	}
	decode := func(data []byte) image.Image {
		pix, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return pix
	}
	got, want := read(glb), read(wantData)
	for _, name := range []string{"tiled color", "tiled normal", "tiled rough", "turned color", "texture color"} {
		g, w := got[name], want[name]
		near := func(a, b float32) bool { return math.Abs(float64(a-b)) <= 1e-5 }
		gt, wt := g.transform, w.transform
		if !near(gt.Offset[0], wt.Offset[0]) || !near(gt.Offset[1], wt.Offset[1]) || !near(gt.Scale[0], wt.Scale[0]) || !near(gt.Scale[1], wt.Scale[1]) || !near(gt.Rotation, wt.Rotation) {
			t.Errorf("%s: transform %+v, Blender's %+v", name, gt, wt)
		}
		if name != "tiled rough" && !bytes.Equal(g.data, w.data) {
			t.Errorf("%s: the image is not the material's own", name)
		}
	}
	// The roughness is baked into glTF's green, over the image's own texels in tiled and over its 4 x 4 repeats in mixed.
	for name, n := range map[string]int{"tiled rough": 16, "mixed rough": 64} {
		g, w := decode(got[name].data), decode(want[name].data)
		if b := g.Bounds(); b.Dx() != n || b.Dy() != n {
			t.Errorf("%s: baked at %v, want %d x %d", name, b, n, n)
			continue
		}
		for y := range n {
			for x := range n {
				_, gg, _, _ := g.At(x, y).RGBA()
				_, wg, _, _ := w.At(x%16, y%16).RGBA()
				if d := int(gg>>8) - int(wg>>8); d < -1 || d > 1 {
					t.Fatalf("%s: roughness %d at %d, %d, Blender's %d", name, gg>>8, x, y, wg>>8)
				}
			}
		}
	}
	for _, name := range []string{"mixed color", "mixed rough", "dense color", "dense rough"} {
		if tr := got[name].transform; !tr.IsIdentity() {
			t.Errorf("%s: transform %+v, want none", name, tr)
		}
	}
	if b := decode(got["dense color"].data).Bounds(); b.Dx() != 4096 || b.Dy() != 16 {
		t.Errorf("dense: baked at %v, want 4096 x 16", b)
	}
}

// TestConvertBlendTexturesOnUVSetsMatchBlender converts the UV set texture fixture (testdata/gen/make_uvtextures_fixtures.py), whose materials sample their images on other UV maps than the render one. Each map that is an image as it is stays on the UV map, and through the transform, of Blender's glTF export, whichever index the UV map has on each mesh and wherever the material's other maps are. The others are baked over the render UV map: what is no image, an image on a third UV map, which NSGo Game's materials do not read, and a normal map the renderer would turn otherwise than Blender, as its tangents come from another UV map than its texture, a Mapping mirrors it, or anisotropic highlights follow the render UV map.
func TestConvertBlendTexturesOnUVSetsMatchBlender(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "uv/uvtextures_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
	}
	wantData, err := os.ReadFile(dir + "uv/uvtextures_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	type slot struct {
		set       int
		transform gltf.TextureTransform
		data      []byte
	}
	// The textures of each node's material by slot.
	read := func(glb []byte) map[string]map[string]slot {
		doc, err := gltf.Load(glb, nil)
		if err != nil {
			t.Fatal(err)
		}
		images := glbImages(t, glb)
		out := map[string]map[string]slot{}
		for _, n := range doc.Nodes {
			if n.Mesh < 0 {
				continue
			}
			m := doc.Materials[doc.Meshes[n.Mesh].Primitives[0].Material]
			refs := map[string]*gltf.TextureRef{"color": m.BaseColorTexture, "rough": m.MetallicRoughnessTexture, "emission": m.EmissiveTexture, "normal": m.NormalTexture, "occlusion": m.OcclusionTexture}
			if m.Clearcoat != nil {
				refs["coat"] = m.Clearcoat.Texture
			}
			slots := map[string]slot{}
			for name, r := range refs {
				if r == nil {
					continue
				}
				s := slot{set: r.EffectiveTexCoord(), transform: gltf.DefaultTextureTransform(), data: images[doc.Images[doc.Textures[r.TextureIndex].Source].Name].data}
				if r.Transform != nil {
					s.transform = *r.Transform
					s.transform.TexCoord = nil
				}
				slots[name] = s
			}
			out[n.Name] = slots
		}
		return out
	}
	got, want := read(glb), read(wantData)
	// The slots of each material that are images as they are, and those baked over the render UV map.
	for name, c := range map[string]struct{ kept, baked []string }{
		"second": {kept: []string{"color", "rough", "occlusion", "normal"}}, "swapped": {kept: []string{"color", "rough", "occlusion", "normal"}},
		"scaled": {kept: []string{"color", "normal"}}, "named": {kept: []string{"color"}}, "attribute": {kept: []string{"color"}},
		"both": {kept: []string{"color", "emission", "normal"}}, "tangents": {baked: []string{"normal"}}, "third": {baked: []string{"color"}},
		"part": {[]string{"color"}, []string{"rough"}}, "coat": {[]string{"color"}, []string{"coat"}}, "repeated": {[]string{"color", "emission"}, []string{"rough"}},
		"mirrored": {[]string{"color"}, []string{"normal"}}, "brushed": {[]string{"color"}, []string{"normal"}},
	} {
		g, w := got[name], want[name]
		if len(g) != len(c.kept)+len(c.baked) {
			t.Errorf("%s: %d textures, want %v and %v", name, len(g), c.kept, c.baked)
		}
		for _, k := range c.kept {
			gs, ok := g[k]
			ws, ok2 := w[k]
			if !ok || !ok2 || gs.set != ws.set || gs.transform != ws.transform {
				t.Errorf("%s %s: on UV set %d through %+v (%v), Blender's %d through %+v (%v)", name, k, gs.set, gs.transform, ok, ws.set, ws.transform, ok2)
			}
			if !bytes.Equal(gs.data, ws.data) {
				t.Errorf("%s %s: the image is not the material's own", name, k)
			}
		}
		for _, k := range c.baked {
			gs, ok := g[k]
			if !ok || gs.set != 0 || !gs.transform.IsIdentity() || bytes.Equal(gs.data, w[k].data) {
				t.Errorf("%s %s: on UV set %d through %+v (%v), want it baked over the render UV map", name, k, gs.set, gs.transform, ok)
			}
		}
	}
	// The maps baked beside a texture that repeats keep the size they have with it baked.
	if c, err := png.DecodeConfig(bytes.NewReader(got["repeated"]["rough"].data)); err != nil || c.Width != 8*16 {
		t.Errorf("repeated: baked at %d pixels, want the 128 of an image of 16 repeated 8 times (%v)", c.Width, err)
	}
}
