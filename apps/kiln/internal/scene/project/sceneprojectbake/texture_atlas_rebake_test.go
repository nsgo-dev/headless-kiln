package sceneprojectbake

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// checkerTexture is a 2x2-cell black and white checker, 8 texels a cell, read with a nearest, repeating sampler.
func checkerTexture() *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			c := color.NRGBA{A: 255}
			if (x/8+y/8)%2 == 1 {
				c = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return &scenemodel.Texture{Name: "checker.png", Image: img, Sampler: render3d.SamplerOptions{
		MinFilter: gpu.FilterNearest, MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat,
	}}
}

// tiledPlankScene is a 4 m by 1 m quad whose UVs run 0..4 along X, so its checker repeats four times, beside a 1 m gold quad.
func tiledPlankScene() *scenemodel.Built {
	root := scene3d.NewNode("root")
	plankN := scene3d.NewNode("Plank")
	_ = root.AddChild(plankN)
	trimN := scene3d.NewNode("Trim")
	trimN.SetPosition(math3d.Vec3{Y: 2})
	_ = root.AddChild(trimN)
	plank := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0}, {X: 4}, {X: 4, Y: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 1}, {X: 4, Y: 1}, {X: 4, Y: 0}, {X: 0, Y: 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: plankN, Object: "Plank", Parts: []scenemodel.Part{{Mesh: plank, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Checker", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5, BaseColorTexture: checkerTexture()}}}},
			{Node: trimN, Object: "Trim", Parts: []scenemodel.Part{{Mesh: makeAtlasTestQuad(0), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "Gold", BaseColor: math3d.Vec4{X: 1, Y: 0.7, Z: 0.1, W: 1}, Roughness: 0.5, Metallic: 1}}}},
		},
		Meshes:    2,
		Materials: 2,
		Objects:   map[string]*scene3d.Node{"Plank": plankN, "Trim": trimN},
	}
}

// atlasAtSurface returns the atlas texel the part drawn at world point (x, y) on the z = 0 plane samples, found through the triangle of the part's mesh that covers the point.
func atlasAtSurface(t *testing.T, b *scenemodel.Built, img *image.NRGBA, x, y float64) color.NRGBA {
	t.Helper()
	for _, d := range b.Drawables {
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			for i := 0; i+2 < len(m.Indices); i += 3 {
				var px, py [3]float64
				var uv [3]math3d.Vec2
				for k := range 3 {
					vi := m.Indices[i+k]
					w := wm.TransformPoint(m.Positions[vi])
					px[k], py[k] = float64(w.X), float64(w.Y)
					uv[k] = m.UVs[vi]
				}
				den := (py[1]-py[2])*(px[0]-px[2]) + (px[2]-px[1])*(py[0]-py[2])
				if den == 0 {
					continue
				}
				l0 := ((py[1]-py[2])*(x-px[2]) + (px[2]-px[1])*(y-py[2])) / den
				l1 := ((py[2]-py[0])*(x-px[2]) + (px[0]-px[2])*(y-py[2])) / den
				l2 := 1 - l0 - l1
				if l0 < -1e-9 || l1 < -1e-9 || l2 < -1e-9 {
					continue
				}
				u := l0*float64(uv[0].X) + l1*float64(uv[1].X) + l2*float64(uv[2].X)
				v := l0*float64(uv[0].Y) + l1*float64(uv[1].Y) + l2*float64(uv[2].Y)
				s := img.Bounds().Dx()
				ix := min(max(int(u*float64(s)), 0), s-1)
				iy := min(max(int(v*float64(s)), 0), s-1)
				return img.NRGBAAt(ix, iy)
			}
		}
	}
	t.Fatalf("no part covers (%v, %v)", x, y)
	return color.NRGBA{}
}

// plankCells reads the plank's checker cells along its lower row: true where the atlas shows white.
func plankCells(t *testing.T, b *scenemodel.Built, img *image.NRGBA) []bool {
	t.Helper()
	cells := make([]bool, 8)
	for k := range cells {
		c := atlasAtSurface(t, b, img, (float64(k)+0.5)/2, 0.75)
		switch {
		case c.R > 215 && c.G > 215 && c.B > 215:
			cells[k] = true
		case c.R < 40 && c.G < 40 && c.B < 40:
		default:
			t.Errorf("plank cell %d is %v, want black or white", k, c)
		}
	}
	return cells
}

func TestMaterialAtlasRebakeKeepsTiling(t *testing.T) {
	b := tiledPlankScene()
	res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 256, Margin: 4, JoinParts: true, Mode: scenelod.MaterialAtlasRebake})
	if err != nil {
		t.Fatal(err)
	}
	rep := res.Report
	if rep.Mode != "rebake" || rep.MaterialsBefore != 2 || rep.MaterialsAfter != 1 || rep.DrawCallsAfter != 1 {
		t.Fatalf("report = %+v, want rebake with 2 -> 1 materials and one draw call", rep)
	}
	if res.BaseColor == nil || res.BaseColor.Bounds().Dx() != 256 || res.ORM == nil || res.Normal != nil {
		t.Fatalf("atlases: basecolor %v, orm %v, normal %v; want a 256 px basecolor and orm and no normal", res.BaseColor != nil, res.ORM != nil, res.Normal != nil)
	}
	// Four repeats of a two-cell checker alternate eight times along the plank.
	cells := plankCells(t, b, res.BaseColor)
	for k := range cells {
		if want := k%2 == 1; cells[k] != want {
			t.Fatalf("plank cells = %v, want four clean black-white repeats", cells)
		}
	}
	gold := atlasAtSurface(t, b, res.BaseColor, 0.5, 2.5)
	if atlasAbsDiffU8(gold.R, 255) > 3 || atlasAbsDiffU8(gold.G, scenesculpt.LinearToSRGBByte(0.7)) > 3 || atlasAbsDiffU8(gold.B, scenesculpt.LinearToSRGBByte(0.1)) > 3 {
		t.Errorf("gold texel = %v", gold)
	}
	orm := atlasAtSurface(t, b, res.ORM, 0.5, 2.5)
	if orm.R < 250 || orm.B < 250 {
		t.Errorf("gold ORM texel = %v, want unoccluded and metallic", orm)
	}
	p := b.Drawables[0].Parts[0]
	if p.Material.BaseColorTexture == nil || p.Material.BaseColorTexture.Image != res.BaseColor {
		t.Error("the joined part does not draw with the baked basecolor atlas")
	}
	for i, uv := range p.Mesh.UVs {
		if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("vertex %d UV %v leaves the atlas", i, uv)
		}
	}

	// The default remap squeezes the plank's UVs into one tile, so the checker repeats once.
	rb := tiledPlankScene()
	rres, err := sceneperf.BuildMaterialAtlas(rb, scenelod.MaterialAtlasOptions{Size: 256, Margin: 4, JoinParts: true})
	if err != nil {
		t.Fatal(err)
	}
	flips := 0
	rc := plankCells(t, rb, rres.BaseColor)
	for k := 1; k < len(rc); k++ {
		if rc[k] != rc[k-1] {
			flips++
		}
	}
	if flips > 1 {
		t.Fatalf("remap plank cells = %v, expected the single smeared repeat the rebake fixes", rc)
	}
}

func TestMaterialAtlasRebakeDeterministic(t *testing.T) {
	run := func() scenelod.MaterialAtlasResult {
		res, err := sceneperf.BuildMaterialAtlas(tiledPlankScene(), scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true, Mode: scenelod.MaterialAtlasRebake, Emissive: true, Opacity: true})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	a, b := run(), run()
	for name, pair := range map[string][2]*image.NRGBA{"basecolor": {a.BaseColor, b.BaseColor}, "orm": {a.ORM, b.ORM}, "emissive": {a.Emissive, b.Emissive}, "opacity": {a.Opacity, b.Opacity}} {
		if pair[0] == nil || !bytes.Equal(pair[0].Pix, pair[1].Pix) {
			t.Errorf("%s atlas differs between identical rebakes", name)
		}
	}
}

func TestMaterialAtlasEmissiveOpacity(t *testing.T) {
	glow := func() *scenemodel.Built {
		b := tiledPlankScene()
		m := &b.Drawables[1].Parts[0].Material
		m.Emissive = math3d.Vec3{X: 2, Y: 1, Z: 0}
		m.BaseColor.W = 0.5
		m.AlphaMode = render3d.AlphaBlend
		return b
	}
	for _, mode := range []scenelod.MaterialAtlasMode{scenelod.MaterialAtlasRemap, scenelod.MaterialAtlasRebake} {
		t.Run(string(mode), func(t *testing.T) {
			b := glow()
			res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true, Mode: mode, Emissive: true, Opacity: true})
			if err != nil {
				t.Fatal(err)
			}
			if res.Emissive == nil || res.Opacity == nil || !res.Report.HasEmissive || !res.Report.HasOpacity {
				t.Fatalf("emissive %v, opacity %v; want both atlases", res.Emissive != nil, res.Opacity != nil)
			}
			mat := b.Drawables[0].Parts[0].Material
			if mat.EmissiveTexture == nil || mat.EmissiveTexture.Image != res.Emissive || mat.Emissive.X != 2 {
				t.Fatalf("combined material emissive = %v with texture %v, want factor 2 on the emissive atlas", mat.Emissive, mat.EmissiveTexture != nil)
			}
			e := atlasAtSurface(t, b, res.Emissive, 0.5, 2.5)
			if e.R < 250 || atlasAbsDiffU8(e.G, scenesculpt.LinearToSRGBByte(0.5)) > 3 || e.B > 3 {
				t.Errorf("gold emissive texel = %v, want (255, %d, 0) over factor 2", e, scenesculpt.LinearToSRGBByte(0.5))
			}
			if dark := atlasAtSurface(t, b, res.Emissive, 0.25, 0.75); dark.R > 3 || dark.G > 3 || dark.B > 3 {
				t.Errorf("plank emissive texel = %v, want black", dark)
			}
			if o := atlasAtSurface(t, b, res.Opacity, 0.5, 2.5); atlasAbsDiffU8(o.R, 128) > 3 {
				t.Errorf("gold opacity texel = %v, want about 128", o)
			}
			if o := atlasAtSurface(t, b, res.Opacity, 0.25, 0.75); o.R < 252 {
				t.Errorf("plank opacity texel = %v, want opaque", o)
			}
		})
	}
}

// twoSkinnedPartsScene draws two quads on separate nodes skinned to one two-joint skeleton.
func twoSkinnedPartsScene() *scenemodel.Built {
	root := scene3d.NewNode("root")
	j0 := scene3d.NewNode("j0")
	_ = root.AddChild(j0)
	j1 := scene3d.NewNode("j1")
	j1.SetPosition(math3d.Vec3{Y: 1})
	_ = j0.AddChild(j1)
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4FromCols(math3d.Vec4{X: 1}, math3d.Vec4{Y: 1}, math3d.Vec4{Z: 1}, math3d.Vec4{Y: -1, W: 1})}}
	var ds []*scenemodel.Drawable
	objects := map[string]*scene3d.Node{"j0": j0, "j1": j1}
	for i, name := range []string{"Torso", "Arm"} {
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		objects[name] = n
		m := makeAtlasTestQuad(float32(2 * i))
		ps := &scenemodel.PartSkin{}
		for _, p := range m.Positions {
			j := uint16(0)
			if p.Y > 0.5 {
				j = 1
			}
			ps.Joints = append(ps.Joints, [4]uint16{j})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		}
		col := math3d.Vec4{X: float32(i), Y: 0.5, Z: 1 - float32(i), W: 1}
		ds = append(ds, &scenemodel.Drawable{Node: n, Object: name, Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Skin: ps, Material: scenemodel.Material{Name: name, BaseColor: col, Roughness: 0.5}}}})
	}
	return &scenemodel.Built{Drawables: ds, Meshes: 2, Materials: 2, Objects: objects}
}

func TestMaterialAtlasKeepSkinsJoinsSkinnedParts(t *testing.T) {
	for _, mode := range []scenelod.MaterialAtlasMode{scenelod.MaterialAtlasRemap, scenelod.MaterialAtlasRebake} {
		t.Run(string(mode), func(t *testing.T) {
			b := twoSkinnedPartsScene()
			skin := b.Drawables[0].Skin
			res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true, KeepSkins: true, Mode: mode})
			if err != nil {
				t.Fatal(err)
			}
			if res.Report.DrawCallsAfter != 1 || len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != 1 {
				t.Fatalf("draw calls = %d over %d drawables, want one skinned part", res.Report.DrawCallsAfter, len(b.Drawables))
			}
			d := b.Drawables[0]
			p := d.Parts[0]
			if d.Skin != skin || p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) || len(p.Skin.Weights) != len(p.Mesh.Positions) {
				t.Fatalf("joined part lost its skin: drawable skin %v, part skin %v", d.Skin == skin, p.Skin != nil)
			}
			upper := 0
			for i, pos := range p.Mesh.Positions {
				if want := pos.Y > 0.5; (p.Skin.Joints[i][0] == 1) != want {
					t.Fatalf("vertex %d at %v bound to joint %d", i, pos, p.Skin.Joints[i][0])
				}
				if pos.Y > 0.5 {
					upper++
				}
			}
			if upper == 0 || upper == len(p.Mesh.Positions) {
				t.Fatalf("joined part has %d of %d vertices on the upper joint", upper, len(p.Mesh.Positions))
			}
		})
	}

	// Without -keep-skins the skinned parts stay apart, as before.
	b := twoSkinnedPartsScene()
	if _, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true}); err != nil {
		t.Fatal(err)
	}
	if len(b.Drawables) != 2 {
		t.Fatalf("drawables = %d, want the two skinned parts kept apart", len(b.Drawables))
	}
}

// TestMaterialAtlasRebakeGolden renders the plank's surface through each mode's atlas, rebake above remap, 64 texels a row along its 4 m.
func TestMaterialAtlasRebakeGolden(t *testing.T) {
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for row, mode := range []scenelod.MaterialAtlasMode{scenelod.MaterialAtlasRebake, scenelod.MaterialAtlasRemap} {
		b := tiledPlankScene()
		res, err := sceneperf.BuildMaterialAtlas(b, scenelod.MaterialAtlasOptions{Size: 128, Margin: 2, JoinParts: true, Mode: mode})
		if err != nil {
			t.Fatal(err)
		}
		for y := range 16 {
			for x := range 64 {
				sheet.SetNRGBA(x, 16*row+y, atlasAtSurface(t, b, res.BaseColor, (float64(x)+0.5)/16, 1-(float64(y)+0.5)/16))
			}
		}
	}
	path := filepath.Join("testdata", "golden", "atlas-rebake-plank.png")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(path, sheet); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, sheet, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
