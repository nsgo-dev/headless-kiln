package sceneuvsets

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// quad is a flat tilted quad whose second UV set is turned and mirrored from its first.
func quad(t *testing.T) render3d.Mesh {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 2}, {X: 2, Y: 1, Z: 1}, {Y: 1, Z: 1}},
		UVs:       []math3d.Vec2{{Y: 1}, {X: 1, Y: 1}, {X: 1}, {}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	n := math3d.Vec3{Y: -1, Z: 1}.Norm()
	m.Normals = []math3d.Vec3{n, n, n, n}
	s, c := math.Sincos(0.6)
	for _, uv := range m.UVs {
		x, y := float64(uv.X), float64(uv.Y)
		m.UV2s = append(m.UV2s, math3d.Vec2{X: float32(0.3 - 0.8*(c*x-s*y)), Y: float32(0.1 + 0.8*(s*x+c*y))})
	}
	return m
}

func withTangents(t *testing.T, m render3d.Mesh, uvs []math3d.Vec2) []math3d.Vec4 {
	t.Helper()
	m.UVs, m.UV2s, m.Tangents = uvs, nil, nil
	if err := m.GenerateMikkTSpaceTangents(); err != nil {
		t.Fatal(err)
	}
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("%d tangents for %d vertices", len(m.Tangents), len(m.Positions))
	}
	return m.Tangents
}

func at(set uint8, off [2]float32, scale [2]float32, rot float32) render3d.TextureUV {
	return render3d.TextureUV{UVSet: set, Transform: render3d.UVTransform{Offset: off, Scale: scale, Rotation: rot}}
}

func tex(name string, c color.Color) *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := range 4 {
		img.Set(i%2, i/2, c)
	}
	return &scenemodel.Texture{Name: name, Image: img}
}

func built(parts ...scenemodel.Part) *scenemodel.Built {
	b := &scenemodel.Built{}
	for i, p := range parts {
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: fmt.Sprint("object", i), Parts: []scenemodel.Part{p}})
	}
	return b
}

// bump is where the renderer turns the direction m's normal map holds at vertex v: the map's tangents are those of its UV set before the transform, mirrored by the signs of the scale.
func bump(t *testing.T, mesh *render3d.Mesh, m *scenemodel.Material, v int) math3d.Vec3 {
	t.Helper()
	uv := Resolve(m, Normal)
	tan := mesh.Tangents[v]
	c := color.NRGBAModel.Convert(m.NormalTexture.Image.At(0, 0)).(color.NRGBA)
	x, y, z := float32(c.R)/255*2-1, float32(c.G)/255*2-1, float32(c.B)/255*2-1
	x, y = x*sign(uv.Transform.Scale[0]), y*sign(uv.Transform.Scale[1])
	dir := math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}
	bit := mesh.Normals[v].Cross(dir).Scale(tan.W)
	return dir.Scale(x).Add(bit.Scale(y)).Add(mesh.Normals[v].Scale(z)).Norm()
}

func near2(a, b math3d.Vec2) bool {
	return math.Abs(float64(a.X-b.X)) < 2e-5 && math.Abs(float64(a.Y-b.Y)) < 2e-5
}

var slotCases = []struct {
	name string
	base render3d.TextureUV
	norm render3d.TextureUV
	fits bool // the normal map is read where the base colour is
}{
	{"first", render3d.TextureUV{}, render3d.TextureUV{}, true},
	{"second", render3d.TextureUV{UVSet: 1}, render3d.TextureUV{UVSet: 1}, true},
	{"turned", at(0, [2]float32{0.2, 0.7}, [2]float32{2, 2}, 0.7), at(0, [2]float32{0.2, 0.7}, [2]float32{2, 2}, 0.7), true},
	{"mirrored on the second", at(1, [2]float32{1, 0}, [2]float32{-1, 1}, 0), at(1, [2]float32{1, 0}, [2]float32{-1, 1}, 0), true},
	{"turned and mirrored", at(0, [2]float32{}, [2]float32{3, -2}, -1.1), at(0, [2]float32{}, [2]float32{3, -2}, -1.1), true},
	{"base on the second, normal on the first", render3d.TextureUV{UVSet: 1}, render3d.TextureUV{}, false},
	{"base on the first, normal on the second", render3d.TextureUV{}, at(1, [2]float32{0.5, 0}, [2]float32{1, -1}, 0), false},
	{"both on the second at other scales", at(1, [2]float32{}, [2]float32{2, 2}, 0.3), at(1, [2]float32{0.1, 0}, [2]float32{4, 4}, 0.3), false},
	{"turned base, plain normal", at(0, [2]float32{0.5, 0.5}, [2]float32{1, 1}, 1), at(0, [2]float32{}, [2]float32{-2, 2}, 0), false},
}

func slotPart(t *testing.T, base, norm render3d.TextureUV) scenemodel.Part {
	mesh := quad(t)
	set := mesh.UVs
	if norm.UVSet == 1 {
		set = mesh.UV2s
	}
	mesh.Tangents = withTangents(t, mesh, set)
	m := scenemodel.Material{Name: "skin", BaseColorTexture: tex("base", color.White), NormalTexture: tex("normal", color.NRGBA{200, 90, 210, 255})}
	m.SlotUVs.BaseColor, m.SlotUVs.Normal = base, norm
	return scenemodel.Part{Mesh: mesh, MeshID: 3, Material: m, MaterialID: 5}
}

func TestToFirstKeepsEveryMap(t *testing.T) {
	for _, c := range slotCases {
		t.Run(c.name, func(t *testing.T) {
			b := built(slotPart(t, c.base, c.norm))
			p := &b.Drawables[0].Parts[0]
			was := *p
			was.Mesh.UVs, was.Mesh.UV2s, was.Mesh.Tangents = slices.Clone(p.Mesh.UVs), slices.Clone(p.Mesh.UV2s), slices.Clone(p.Mesh.Tangents)
			shares := p.Mesh
			if left := ToFirst(b, nil); len(left) > 0 {
				t.Fatalf("left out %v", left)
			}
			if uv := Resolve(&p.Material, BaseColor); uv != canonical(render3d.TextureUV{}) {
				t.Errorf("the base colour is read at %+v", uv)
			}
			for v := range p.Mesh.Positions {
				for _, s := range []Map{BaseColor, Normal} {
					if got, want := Of(&p.Mesh, &p.Material, s)[v], Of(&was.Mesh, &was.Material, s)[v]; !near2(got, want) {
						t.Errorf("vertex %d reads the %s map at %v, not %v", v, s, got, want)
					}
				}
				// Eight bits hold a direction to about half a degree.
				if d := bump(t, &p.Mesh, &p.Material, v).Dot(bump(t, &was.Mesh, &was.Material, v)); d < 0.9998 {
					t.Errorf("vertex %d: the normal map's direction moved by %.2f degrees", v, math.Acos(float64(d))*180/math.Pi)
				}
			}
			if !slices.Equal(shares.UVs, was.Mesh.UVs) || !slices.Equal(shares.UV2s, was.Mesh.UV2s) || !slices.Equal(shares.Tangents, was.Mesh.Tangents) {
				t.Error("the slices other parts may share changed")
			}
			if plain := c.name == "first" || strings.HasPrefix(c.name, "base on the first"); (p.MeshID == 3) != plain {
				t.Errorf("mesh id %d", p.MeshID)
			}
		})
	}
}

// leftOut lists the maps m has that now, the material OneSet made of it, lost.
func leftOut(m, now *scenemodel.Material) []Map {
	var out []Map
	for s := range numMaps {
		if s.used(m) && !s.used(now) {
			out = append(out, s)
		}
	}
	return out
}

func TestOneSet(t *testing.T) {
	for _, c := range slotCases {
		t.Run(c.name, func(t *testing.T) {
			b := built(slotPart(t, c.base, c.norm))
			src := b.Drawables[0].Parts[0]
			out := OneSet(b, false)
			if plain := c.name == "first"; (out == b) != plain {
				t.Fatalf("returned the scene itself: %v", out == b)
			}
			if now := b.Drawables[0].Parts[0]; now.Material.SlotUVs != src.Material.SlotUVs || now.Material.NormalTexture != src.Material.NormalTexture || &now.Mesh.UVs[0] != &src.Mesh.UVs[0] {
				t.Error("the scene changed")
			}
			p := &out.Drawables[0].Parts[0]
			for v := range p.Mesh.Positions {
				if want := Of(&src.Mesh, &src.Material, BaseColor)[v]; !near2(p.Mesh.UVs[v], want) {
					t.Errorf("vertex %d: %v, not %v", v, p.Mesh.UVs[v], want)
				}
			}
			if left := leftOut(&src.Material, &p.Material); c.fits != (len(left) == 0) || !c.fits && !slices.Equal(left, []Map{Normal}) {
				t.Errorf("left out %v", left)
			}
			if c.fits {
				if d := bump(t, &p.Mesh, &p.Material, 0).Dot(bump(t, &src.Mesh, &src.Material, 0)); d < 0.9998 {
					t.Errorf("the normal map's direction moved by %.2f degrees", math.Acos(float64(d))*180/math.Pi)
				}
			}
		})
	}
}

func TestOneSetScale(t *testing.T) {
	uv := at(0, [2]float32{0.25, 0}, [2]float32{4, 2}, 0)
	b := built(slotPart(t, uv, uv))
	p := OneSet(b, true).Drawables[0].Parts[0]
	if p.Material.UVTransform != uv.Transform || p.Material.SlotUVs != (render3d.MaterialSlotUVs{}) || p.Material.NormalTexture == nil || !slices.Equal(p.Mesh.UVs, b.Drawables[0].Parts[0].Mesh.UVs) {
		t.Errorf("got %+v over %v", p.Material.UVTransform, p.Mesh.UVs)
	}
	b.Drawables[0].Parts[0].Material.SlotUVs = render3d.MaterialSlotUVs{}
	b.Drawables[0].Parts[0].Material.UVTransform = uv.Transform
	if OneSet(b, true) != b {
		t.Error("a scale the format has was moved")
	}
}

// Without a base colour the coordinates most maps are read at win, the first of them on a tie.
func TestOneSetWithoutBaseColour(t *testing.T) {
	p := slotPart(t, render3d.TextureUV{}, render3d.TextureUV{})
	p.Material.BaseColorTexture = nil
	p.Material.OcclusionTexture = tex("ao", color.White)
	p.Material.SlotUVs.Occlusion.UVSet = 1
	left := func() string {
		var out []string
		for _, m := range leftOut(&p.Material, &OneSet(built(p), false).Drawables[0].Parts[0].Material) {
			out = append(out, m.String())
		}
		return strings.Join(out, ",")
	}
	if got := left(); got != "occlusion" {
		t.Errorf("a tie left out %q", got)
	}
	p.Material.EmissiveTexture = tex("glow", color.White)
	p.Material.SlotUVs.Emissive.UVSet = 1
	if got := left(); got != "normal" {
		t.Errorf("one against two left out %q", got)
	}
}

// Parts that share a mesh keep sharing it only when their materials read the same coordinates.
func TestToFirstSharedMesh(t *testing.T) {
	second, first := slotPart(t, render3d.TextureUV{UVSet: 1}, render3d.TextureUV{UVSet: 1}), slotPart(t, render3d.TextureUV{}, render3d.TextureUV{})
	first.MaterialID = 6
	b := built(second, first, second)
	ToFirst(b, nil)
	ids := [3]uint32{}
	for i, d := range b.Drawables {
		ids[i] = d.Parts[0].MeshID
	}
	if ids[0] != ids[2] || ids[0] == ids[1] || ids[1] != 3 {
		t.Errorf("mesh ids %v", ids)
	}
	if b.Drawables[0].Parts[0].MaterialID != b.Drawables[2].Parts[0].MaterialID {
		t.Error("one material became two")
	}
	// A part left out of the pick keeps its material, so the one moved is another.
	b = built(second, second)
	ToFirst(b, func(d *scenemodel.Drawable, _ *scenemodel.Part) bool { return d == b.Drawables[1] })
	if b.Drawables[0].Parts[0].MaterialID == b.Drawables[1].Parts[0].MaterialID {
		t.Error("a moved and an unmoved material have one id")
	}
}

func TestToFirstMorph(t *testing.T) {
	part := slotPart(t, at(1, [2]float32{0.5, 0}, [2]float32{2, 2}, math.Pi/2), render3d.TextureUV{UVSet: 1})
	b := built(part)
	d := b.Drawables[0]
	d0, d1 := []math3d.Vec2{{X: 0.1}, {}, {}, {}}, []math3d.Vec2{{}, {X: 0.1, Y: 0.2}, {}, {}}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Positions: make([]math3d.Vec3, 4), TexCoords: [][]math3d.Vec2{d0, d1}}}); err != nil {
		t.Fatal(err)
	}
	want := Of(&part.Mesh, &part.Material, BaseColor)
	ToFirst(b, nil)
	mt := d.MorphTargets(0)
	if len(mt) != 1 || len(mt[0].TexCoords) == 0 {
		t.Fatalf("targets %+v", mt)
	}
	for v, uv := range d.Parts[0].Mesh.UVs {
		if !near2(uv, want[v]) {
			t.Errorf("vertex %d at %v, not %v", v, uv, want[v])
		}
	}
	// Twice a quarter turn of (0.1, 0.2).
	if got := mt[0].TexCoords[0][1]; !near2(got, math3d.Vec2{X: 0.4, Y: -0.2}) {
		t.Errorf("the target moves vertex 1 by %v", got)
	}
}

func TestFreeSecond(t *testing.T) {
	turn := at(1, [2]float32{0.2, 0}, [2]float32{2, 1}, 0.5)
	b := built(slotPart(t, turn, render3d.TextureUV{UVSet: 1}))
	was := b.Drawables[0].Parts[0]
	if err := FreeSecond(b, nil); err != nil {
		t.Fatal(err)
	}
	p := b.Drawables[0].Parts[0]
	p.Mesh.UV2s = nil
	for v := range p.Mesh.Positions {
		for _, s := range []Map{BaseColor, Normal} {
			if got, want := Of(&p.Mesh, &p.Material, s)[v], Of(&was.Mesh, &was.Material, s)[v]; !near2(got, want) {
				t.Errorf("vertex %d reads the %s map at %v, not %v", v, s, got, want)
			}
		}
	}
	if !slices.Equal(p.Mesh.Tangents, was.Mesh.Tangents) {
		t.Error("the tangents changed")
	}

	b = built(slotPart(t, render3d.TextureUV{UVSet: 1}, render3d.TextureUV{UVSet: 1}), slotPart(t, render3d.TextureUV{}, render3d.TextureUV{UVSet: 1}))
	was = b.Drawables[0].Parts[0]
	err := FreeSecond(b, nil)
	if err == nil || !strings.Contains(err.Error(), "the normal map of material") || !strings.Contains(err.Error(), "the base colour map of material") {
		t.Errorf("maps at both sets: %v", err)
	}
	if now := b.Drawables[0].Parts[0]; now.Material.SlotUVs != was.Material.SlotUVs || &now.Mesh.UVs[0] != &was.Mesh.UVs[0] {
		t.Error("a part changed before the error")
	}
}

func TestSame(t *testing.T) {
	tr := render3d.UVTransform{Offset: [2]float32{0.5, 0}, Scale: [2]float32{2, 2}}
	slot := render3d.TextureUV{Transform: tr}
	base := func(edit func(*scenemodel.Material)) *scenemodel.Material {
		m := &scenemodel.Material{BaseColorTexture: tex("base", color.White)}
		edit(m)
		return m
	}
	global := base(func(m *scenemodel.Material) { m.UVTransform = tr })
	cases := []struct {
		name string
		a, b *scenemodel.Material
		want bool
	}{
		{"slot that repeats the material's transform", global, base(func(m *scenemodel.Material) { m.UVTransform, m.SlotUVs.BaseColor = tr, slot }), true},
		{"slot in place of the material's transform", global, base(func(m *scenemodel.Material) { m.SlotUVs.BaseColor = slot }), true},
		{"slot of a map that is not there", base(func(*scenemodel.Material) {}), base(func(m *scenemodel.Material) { m.SlotUVs.Normal.UVSet = 1 }), true},
		{"unit scale spelled out", base(func(*scenemodel.Material) {}), base(func(m *scenemodel.Material) { m.UVTransform = render3d.IdentityUVTransform() }), true},
		{"second set", base(func(*scenemodel.Material) {}), base(func(m *scenemodel.Material) { m.SlotUVs.BaseColor.UVSet = 1 }), false},
		{"second set for all", base(func(*scenemodel.Material) {}), base(func(m *scenemodel.Material) { m.UVTexCoord = 1 }), false},
		{"turn", base(func(*scenemodel.Material) {}), base(func(m *scenemodel.Material) { m.UVRotation = 1 }), false},
		{"transform a sheen map follows", base(func(m *scenemodel.Material) {
			m.SlotUVs.BaseColor, m.SheenColorTexture = slot, tex("sheen", color.White)
		}), base(func(m *scenemodel.Material) { m.UVTransform, m.SheenColorTexture = tr, tex("sheen", color.White) }), true},
		{"sheen map read elsewhere", global, base(func(m *scenemodel.Material) {
			m.UVTransform, m.SheenColorTexture, m.LobeUVs = tr, tex("sheen", color.White), &scenemodel.MaterialLobeUVs{}
		}), false},
		{"sheen map's own coordinates spelled out", base(func(m *scenemodel.Material) { m.UVTransform, m.SheenColorTexture = tr, tex("sheen", color.White) }), base(func(m *scenemodel.Material) {
			m.UVTransform, m.SheenColorTexture, m.LobeUVs = tr, tex("sheen", color.White), &scenemodel.MaterialLobeUVs{SheenColor: slot}
		}), true},
	}
	for _, c := range cases {
		if got := CoordinatesOf(c.a) == CoordinatesOf(c.b); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestRelative(t *testing.T) {
	uvs := []math3d.Vec2{{}, {X: 1}, {X: 0.3, Y: 0.8}}
	for _, c := range []struct {
		t, lead render3d.UVTransform
		ok      bool
	}{
		{at(0, [2]float32{1, 2}, [2]float32{2, 2}, 0.4).Transform, at(0, [2]float32{-1, 0}, [2]float32{0.5, 0.5}, -2).Transform, true},
		{at(0, [2]float32{}, [2]float32{-2, 3}, 0).Transform, at(0, [2]float32{0.1, 0.2}, [2]float32{4, 1}, 0).Transform, true},
		{render3d.UVTransform{Scale: [2]float32{1, 1}, Rotation: 1, Center: math3d.Vec2{X: 0.5, Y: 0.5}}, render3d.IdentityUVTransform(), true},
		{render3d.IdentityUVTransform(), at(0, [2]float32{}, [2]float32{4, 1}, 0.5).Transform, false},
	} {
		r, ok := relative(c.t, c.lead)
		if ok != c.ok {
			t.Errorf("%+v after %+v: %v", c.t, c.lead, ok)
			continue
		}
		for _, uv := range uvs {
			if got, want := r.Apply(c.lead.Apply(uv)), c.t.Apply(uv); ok && !near2(got, want) {
				t.Errorf("%+v after %+v reads %v at %v, not %v", c.t, c.lead, uv, got, want)
			}
		}
	}
}

// NormalTurn agrees with the tangents of the two sets.
func TestNormalTurn(t *testing.T) {
	mesh := quad(t)
	m := &scenemodel.Material{NormalTexture: tex("normal", color.White)}
	m.SlotUVs.Normal = at(1, [2]float32{}, [2]float32{1, -2}, 0.4)
	turn := NormalTurn(&mesh, m, [3]int{0, 1, 2})
	n := mesh.Normals[0]
	world := func(tan math3d.Vec4, x, y float32) math3d.Vec3 {
		dir := math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}
		return dir.Scale(x).Add(n.Cross(dir).Scale(tan.W * y))
	}
	x, y := float32(0.6), float32(-0.3)
	want := world(withTangents(t, mesh, mesh.UV2s)[0], x, -y)
	got := world(withTangents(t, mesh, mesh.UVs)[0], float32(turn[0])*x+float32(turn[1])*y, float32(turn[2])*x+float32(turn[3])*y)
	if got.Sub(want).Len() > 1e-4 {
		t.Errorf("%v, not %v", got, want)
	}
}
