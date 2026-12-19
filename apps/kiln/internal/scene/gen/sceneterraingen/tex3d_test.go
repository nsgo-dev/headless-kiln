package sceneterraingen

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestUVCubeBuilt builds a 6-face unit cube [-0.5, 0.5]^3 with non-overlapping UV islands
// laid out in a 3x2 grid with padding between islands so dilation and per-face masks can be tested cleanly.
func makeTestUVCubeBuilt() *scenemodel.Built {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
		col   int
		row   int
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		// +Y top (slope = 1, height = 1)
		{n: math3d.Vec3{Y: 1}, verts: [4]math3d.Vec3{v3(-0.5, 0.5, 0.5), v3(0.5, 0.5, 0.5), v3(0.5, 0.5, -0.5), v3(-0.5, 0.5, -0.5)}, col: 0, row: 0},
		// -Y bottom (slope = 0, height = 0)
		{n: math3d.Vec3{Y: -1}, verts: [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(0.5, -0.5, -0.5), v3(0.5, -0.5, 0.5), v3(-0.5, -0.5, 0.5)}, col: 1, row: 0},
		// +Z front (slope = 0, height 0..1)
		{n: math3d.Vec3{Z: 1}, verts: [4]math3d.Vec3{v3(-0.5, -0.5, 0.5), v3(0.5, -0.5, 0.5), v3(0.5, 0.5, 0.5), v3(-0.5, 0.5, 0.5)}, col: 2, row: 0},
		// -Z back
		{n: math3d.Vec3{Z: -1}, verts: [4]math3d.Vec3{v3(0.5, -0.5, -0.5), v3(-0.5, -0.5, -0.5), v3(-0.5, 0.5, -0.5), v3(0.5, 0.5, -0.5)}, col: 0, row: 1},
		// +X right
		{n: math3d.Vec3{X: 1}, verts: [4]math3d.Vec3{v3(0.5, -0.5, 0.5), v3(0.5, -0.5, -0.5), v3(0.5, 0.5, -0.5), v3(0.5, 0.5, 0.5)}, col: 1, row: 1},
		// -X left
		{n: math3d.Vec3{X: -1}, verts: [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(-0.5, -0.5, 0.5), v3(-0.5, 0.5, 0.5), v3(-0.5, 0.5, -0.5)}, col: 2, row: 1},
	}

	var m render3d.Mesh
	cellW, cellH := float32(1.0/3.0), float32(0.5)
	pad := float32(0.04)
	for _, f := range faces {
		base := uint32(len(m.Positions))
		u0 := float32(f.col)*cellW + pad
		u1 := float32(f.col+1)*cellW - pad
		v0 := float32(f.row)*cellH + pad
		v1 := float32(f.row+1)*cellH - pad
		uvs := [4]math3d.Vec2{{X: u0, Y: v0}, {X: u1, Y: v0}, {X: u1, Y: v1}, {X: u0, Y: v1}}
		for k := range 4 {
			m.Positions = append(m.Positions, f.verts[k])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[k])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("cube")
	_ = root.AddChild(obj)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
					Roughness: 0.5,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestTex3DFieldsDeterministicAndRange(t *testing.T) {
	pts := [][3]float64{
		{0, 0, 0}, {0.37, -1.25, 2.81}, {-4.2, 3.1, -0.7}, {1.5, 2.5, 3.5},
	}
	for _, p := range pts {
		p1 := Perlin3(p[0], p[1], p[2], 42)
		p2 := Perlin3(p[0], p[1], p[2], 42)
		if p1 != p2 || p1 < 0 || p1 > 1 {
			t.Fatalf("Perlin3(%v) = %v / %v", p, p1, p2)
		}
		f1 := FBM3(p[0], p[1], p[2], 4, 2.0, 0.5, 42)
		if f1 != FBM3(p[0], p[1], p[2], 4, 2.0, 0.5, 42) || f1 < 0 || f1 > 1 {
			t.Fatalf("FBM3(%v) = %v", p, f1)
		}
		vf1, vedge, vcell := Voronoi3(p[0], p[1], p[2], 42)
		vf1b, vedgeb, vcellb := Voronoi3(p[0], p[1], p[2], 42)
		if vf1 != vf1b || vedge != vedgeb || vcell != vcellb {
			t.Fatalf("Voronoi3 not deterministic")
		}
		if vf1 < 0 || vf1 > 1 || vedge < 0 || vedge > 1 || vcell < 0 || vcell > 1 {
			t.Fatalf("Voronoi3 out of [0,1]: %v %v %v", vf1, vedge, vcell)
		}
		r1 := Ridged3(p[0], p[1], p[2], 4, 2.0, 0.5, 42)
		if r1 != Ridged3(p[0], p[1], p[2], 4, 2.0, 0.5, 42) || r1 < 0 || r1 > 1 {
			t.Fatalf("Ridged3(%v) = %v", p, r1)
		}
		s1 := Stripes3(p[0], p[1], p[2], 3.0, 0.5, 42)
		if s1 != Stripes3(p[0], p[1], p[2], 3.0, 0.5, 42) || s1 < 0 || s1 > 1 {
			t.Fatalf("Stripes3(%v) = %v", p, s1)
		}
		w1 := Wave3(p[0], p[1], p[2], 3.0, 1.0, false, 42)
		w2 := Wave3(p[0], p[1], p[2], 3.0, 1.0, true, 42)
		if w1 < 0 || w1 > 1 || w2 < 0 || w2 > 1 {
			t.Fatalf("Wave3 out of [0,1]: %v %v", w1, w2)
		}
	}
	if Perlin3(0.4, 0.7, 1.3, 1) == Perlin3(0.4, 0.7, 1.3, 2) {
		t.Fatalf("expected different seeds to produce different Perlin3 values")
	}
}

func TestTex3DZeroUVSeam(t *testing.T) {
	// Construct two coplanar quads meeting along x=0, y in [-0.5, 0.5], z=0, with identical
	// normal (0,0,1), but placed on opposite UV islands (left island [0.05..0.35], right island [0.65..0.95]).
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			// Left quad: x in [-0.5, 0]
			v3(-0.5, -0.5, 0), v3(0, -0.5, 0), v3(0, 0.5, 0), v3(-0.5, 0.5, 0),
			// Right quad: x in [0, 0.5]
			v3(0, -0.5, 0), v3(0.5, -0.5, 0), v3(0.5, 0.5, 0), v3(0, 0.5, 0),
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.05, Y: 0.1}, {X: 0.35, Y: 0.1}, {X: 0.35, Y: 0.9}, {X: 0.05, Y: 0.9},
			{X: 0.65, Y: 0.1}, {X: 0.95, Y: 0.1}, {X: 0.95, Y: 0.9}, {X: 0.65, Y: 0.9},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("seam_plane")
	_ = root.AddChild(obj)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"seam_plane": obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "seam_plane",
			Parts:  []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	const size = 128
	res, err := Bake3DAtlas(built, Bake3DOptions{
		Size:          size,
		Margin:        4,
		MarginSet:     true,
		Seed:          7,
		SmartMaterial: SmartMatMossyStone,
	})
	if err != nil {
		t.Fatalf("Bake3DAtlas smart material: %v", err)
	}

	// Compare the right edge of the left UV island (u=0.35 -> x=44) with the left edge of the
	// right UV island (u=0.65 -> x=83) at v=0.5 (y=64), which map to nearly the same 3D point (0, 0, 0).
	cLeft := res.BaseColor.NRGBAAt(44, 64)
	cRight := res.BaseColor.NRGBAAt(83, 64)
	maxDiff := max(
		math.Abs(float64(cLeft.R)-float64(cRight.R)),
		max(math.Abs(float64(cLeft.G)-float64(cRight.G)), math.Abs(float64(cLeft.B)-float64(cRight.B))),
	)
	if maxDiff > 12 {
		t.Fatalf("UV seam discontinuity too large: left=%v right=%v (maxDiff=%v)", cLeft, cRight, maxDiff)
	}
}

func TestSmartMaterialPresets(t *testing.T) {
	built := makeTestUVCubeBuilt()
	const size = 128

	// Sample the center of a UV island at grid (col, row) in our 3x2 cube layout.
	sampleFace := func(res *Bake3DResult, col, row int) (r, g, b, ao, rough, metal float64) {
		u := (float64(col) + 0.5) / 3.0
		v := (float64(row) + 0.5) / 2.0
		x := int(u * size)
		y := int(v * size)
		bc := res.BaseColor.NRGBAAt(x, y)
		orm := res.ORM.NRGBAAt(x, y)
		return float64(bc.R) / 255, float64(bc.G) / 255, float64(bc.B) / 255,
			float64(orm.R) / 255, float64(orm.G) / 255, float64(orm.B) / 255
	}

	for _, preset := range []SmartMaterialPreset{SmartMatWornMetal, SmartMatMossyStone, SmartMatSnowyRock, SmartMatMuddyProp} {
		r1, err := Bake3DAtlas(built, Bake3DOptions{Size: size, Seed: 11, SmartMaterial: preset})
		if err != nil {
			t.Fatalf("preset %s failed: %v", preset, err)
		}
		r2, err := Bake3DAtlas(built, Bake3DOptions{Size: size, Seed: 11, SmartMaterial: preset})
		if err != nil {
			t.Fatalf("preset %s repeat failed: %v", preset, err)
		}
		if !bytes.Equal(r1.BaseColor.Pix, r2.BaseColor.Pix) ||
			!bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) ||
			!bytes.Equal(r1.ORM.Pix, r2.ORM.Pix) {
			t.Fatalf("preset %s is not deterministic", preset)
		}
		if r1.UVCoverage <= 0.4 {
			t.Fatalf("preset %s unexpected UV coverage %v", preset, r1.UVCoverage)
		}

		switch preset {
		case SmartMatWornMetal:
			if r1.MeanMetallic < 0.7 {
				t.Fatalf("worn-metal mean metallic = %.3f, want >= 0.7", r1.MeanMetallic)
			}
		case SmartMatMossyStone:
			// Top face (col=0, row=0) has slope=1 -> green moss (G > R and G > B).
			tr, tg, tb, _, _, _ := sampleFace(r1, 0, 0)
			if !(tg > tr && tg > tb) {
				t.Fatalf("mossy-stone top face not green enough: rgb=(%.2f, %.2f, %.2f)", tr, tg, tb)
			}
			// Bottom face (col=1, row=0) has height=0 -> dark damp dirt.
			br, bg, bb, _, _, _ := sampleFace(r1, 1, 0)
			if (br+bg+bb)/3 > 0.35 {
				t.Fatalf("mossy-stone bottom face not dark damp dirt: rgb=(%.2f, %.2f, %.2f)", br, bg, bb)
			}
		case SmartMatSnowyRock:
			// Top face (slope=1) should be bright snow; front side face (col=2, row=0, slope=0) should be dark rock.
			tr, tg, tb, _, _, _ := sampleFace(r1, 0, 0)
			sr, sg, sb, _, _, _ := sampleFace(r1, 2, 0)
			topLum := (tr + tg + tb) / 3
			sideLum := (sr + sg + sb) / 3
			if topLum < 0.75 || sideLum > 0.45 {
				t.Fatalf("snowy-rock topLum=%.2f sideLum=%.2f, want bright snow on top and dark rock on side", topLum, sideLum)
			}
		case SmartMatMuddyProp:
			// Bottom face (height=0) should be rougher and darker than top face (height=1).
			tr, tg, tb, _, tRough, _ := sampleFace(r1, 0, 0)
			br, bg, bb, _, bRough, _ := sampleFace(r1, 1, 0)
			if bRough <= tRough+0.15 {
				t.Fatalf("muddy-prop bottom rough=%.2f should be rougher than top rough=%.2f", bRough, tRough)
			}
			if (br+bg+bb)/3 >= (tr+tg+tb)/3 {
				t.Fatalf("muddy-prop bottom should be darker than top: bottom=(%.2f,%.2f,%.2f) top=(%.2f,%.2f,%.2f)", br, bg, bb, tr, tg, tb)
			}
		}
	}
}

func TestTex3DTriplanarTextureStack(t *testing.T) {
	yamlSrc := `version: 1
name: test_slate
color: '#4a4e54'
roughness: 0.7
layers:
  - pattern: fbm
    period: 6
    color: ['#32363b', '#6c727a']
    height: 0.4
`
	st, ds := sceneassembly.ParseTexture("test_slate.texture.yaml", []byte(yamlSrc))
	if len(ds) > 0 {
		t.Fatalf("ParseTexture diagnostics: %v", ds)
	}
	built := makeTestUVCubeBuilt()
	r1, err := Bake3DAtlas(built, Bake3DOptions{Size: 128, Seed: 3, Scale: 1.5, Stack: st})
	if err != nil {
		t.Fatalf("Bake3DAtlas triplanar stack: %v", err)
	}
	r2, err := Bake3DAtlas(built, Bake3DOptions{Size: 128, Seed: 3, Scale: 1.5, Stack: st})
	if err != nil {
		t.Fatalf("Bake3DAtlas triplanar stack repeat: %v", err)
	}
	if !bytes.Equal(r1.BaseColor.Pix, r2.BaseColor.Pix) || !bytes.Equal(r1.Normal.Pix, r2.Normal.Pix) {
		t.Fatalf("triplanar Bake3DAtlas not deterministic")
	}
	if r1.Name != "test_slate" || r1.Width != 128 || r1.Height != 128 {
		t.Fatalf("unexpected Bake3DResult metadata: name=%q size=%dx%d", r1.Name, r1.Width, r1.Height)
	}
}
