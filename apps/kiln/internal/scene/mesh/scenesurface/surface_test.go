package scenesurface

import (
	"bytes"
	"context"
	"image"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestClassify(t *testing.T) {
	flat := func(name string, r, g, b, metallic, roughness float32) *scenemodel.Material {
		m := &scenemodel.Material{Name: name}
		m.BaseColor = math3d.Vec4{X: r, Y: g, Z: b, W: 1}
		m.Metallic, m.Roughness = metallic, roughness
		return m
	}
	for _, c := range []struct {
		m    *scenemodel.Material
		want Surface
	}{
		{flat("oak", 0.3, 0.15, 0.05, 0, 0.7), Wood},
		{flat("cast_iron", 0.1, 0.1, 0.1, 1, 0.5), Metal},
		{flat("ironBand", 0.1, 0.1, 0.1, 1, 0.5), Metal},
		{flat("wood_stain_red", 0.4, 0.05, 0.05, 0, 0.7), Wood},
		{flat("window_glass", 0.4, 0.5, 0.6, 0, 0.05), Plain},
		{flat("seat leather", 0.2, 0.1, 0.05, 0, 0.6), Leather},
		{flat("mat_3", 0.4, 0.4, 0.4, 1, 0.4), Metal},
		{flat("mat_4", 0.25, 0.11, 0.04, 0, 0.8), Wood},
		{flat("mat_5", 0.3, 0.3, 0.3, 0, 0.9), Stone},
		{flat("mat_7", 0.05, 0.15, 0.03, 0, 0.85), Foliage},
		{flat("mat_6", 0.02, 0.1, 0.6, 0, 0.4), Paint},
		{flat("rock_moss", 0.1, 0.2, 0.05, 0, 0.95), Moss},
		{flat("dry_dirt", 0.2, 0.12, 0.06, 0, 0.95), Soil},
		{flat("brick_a", 0.3, 0.1, 0.06, 0, 0.9), Brick},
		{flat("wall_stone", 0.3, 0.3, 0.3, 0, 0.9), Masonry},
		{flat("stone", 0.3, 0.3, 0.3, 0, 0.9), Stone},
		{flat("brick_masonry", 0.3, 0.1, 0.06, 0, 0.9), Brick},
		{flat("tree_bark", 0.1, 0.06, 0.04, 0, 0.9), Bark},
		{flat("trunk", 0.1, 0.06, 0.04, 0, 0.9), Bark},
		{flat("luggage_trunk", 0.1, 0.06, 0.04, 0, 0.9), Wood},
	} {
		if got := Classify(c.m); got != c.want {
			t.Errorf("%s: %s, want %s", c.m.Name, got, c.want)
		}
	}
	glow := flat("iron", 0.1, 0.1, 0.1, 1, 0.5)
	glow.Emissive = math3d.Vec3{X: 1}
	if got := Classify(glow); got != Plain {
		t.Errorf("an emissive material is %s, want plain", got)
	}
}

// TestProjectBoard checks that a board turned any way carries V along its length at the tile's scale, and that no face shows the tile mirrored.
func TestProjectBoard(t *testing.T) {
	const repeat = 0.5
	mesh := box(0.1, 1.2, 0.03)
	for _, turn := range []math3d.Quat{{W: 1}, math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 1.1), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2)} {
		world := math3d.TRS(math3d.Vec3{X: 3}, turn, math3d.Vec3{X: 1, Y: 1, Z: 1})
		pos, tri, n := corners(mesh, world)
		if n != 1 {
			t.Fatalf("a box is %d shells, want 1", n)
		}
		uv := project(pos, tri, layOut(pos, tri, n, 1), repeat).UV2
		along := world.TransformPoint(math3d.Vec3{Y: 1})
		origin := world.TransformPoint(math3d.Vec3{})
		length := vec{float64(along.X - origin.X), float64(along.Y - origin.Y), float64(along.Z - origin.Z)}
		for c := 0; c < len(pos); c += 3 {
			e1, e2 := sub(pos[c+1], pos[c]), sub(pos[c+2], pos[c])
			normal := unit(cross(e1, e2))
			du1, dv1 := float64(uv[c+1].X-uv[c].X), float64(uv[c+1].Y-uv[c].Y)
			du2, dv2 := float64(uv[c+2].X-uv[c].X), float64(uv[c+2].Y-uv[c].Y)
			// V runs down the image, so an unmirrored face turns the other way in UV space than it does seen from outside.
			if area := du1*dv2 - du2*dv1; area >= 0 {
				t.Errorf("corner %d: the face's UV area is %g, mirrored", c, area)
			}
			if math.Abs(dot(normal, length)) > 0.5 {
				continue // the board's ends
			}
			for _, e := range []struct {
				e  vec
				dv float64
			}{{e1, dv1}, {e2, dv2}} {
				if want := math.Abs(dot(e.e, length)) / repeat; math.Abs(math.Abs(e.dv)-want) > 1e-4 {
					t.Errorf("corner %d: V moves %g along an edge that runs %g repeats along the board", c, e.dv, want)
				}
			}
		}
	}
}

func box(w, h, d float32) render3d.Mesh {
	x, y, z := w/2, h/2, d/2
	quad := func(a, b, c, e math3d.Vec3) []math3d.Vec3 { return []math3d.Vec3{a, b, c, a, c, e} }
	v := func(sx, sy, sz float32) math3d.Vec3 { return math3d.Vec3{X: sx * x, Y: sy * y, Z: sz * z} }
	var m render3d.Mesh
	for _, q := range [][]math3d.Vec3{
		quad(v(-1, -1, 1), v(1, -1, 1), v(1, 1, 1), v(-1, 1, 1)),
		quad(v(1, -1, -1), v(-1, -1, -1), v(-1, 1, -1), v(1, 1, -1)),
		quad(v(1, -1, 1), v(1, -1, -1), v(1, 1, -1), v(1, 1, 1)),
		quad(v(-1, -1, -1), v(-1, -1, 1), v(-1, 1, 1), v(-1, 1, -1)),
		quad(v(-1, 1, 1), v(1, 1, 1), v(1, 1, -1), v(-1, 1, -1)),
		quad(v(-1, -1, -1), v(1, -1, -1), v(1, -1, 1), v(-1, -1, 1)),
	} {
		m.Positions = append(m.Positions, q...)
	}
	return m
}

func TestFinish(t *testing.T) {
	for _, c := range []struct {
		name      string
		roughness float32
		want      Surface
	}{{"steel", 0.2, Polished}, {"steel", 0.5, Brushed}, {"steel", 0.7, Cast}, {"cast_iron", 0.3, Cast}, {"chrome_trim", 0.5, Polished}, {"brushed_gold", 0.3, Brushed}, {"iron", 0.5, Cast}, {"RustyIron", 0.4, Worn}, {"brushed_aluminium", 0.2, Brushed}} {
		m := &scenemodel.Material{Name: c.name}
		m.BaseColor, m.Metallic, m.Roughness = math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, 1, c.roughness
		if got := Finish(m); got != c.want {
			t.Errorf("%s at roughness %g is %s, want %s", c.name, c.roughness, got, c.want)
		}
	}
}

// model puts each mesh in a part of its own, of a material with the name given for it.
func model(names []string, meshes ...render3d.Mesh) *scenemodel.Built {
	node := scene3d.NewNode("m")
	d := &scenemodel.Drawable{Node: node, Object: "m"}
	for i, m := range meshes {
		p := scenemodel.Part{Mesh: m, MeshID: uint32(i + 1), MaterialID: uint32(i + 1)}
		p.Material.Name, p.Material.BaseColor, p.Material.Roughness = names[i], math3d.Vec4{X: 0.3, Y: 0.3, Z: 0.3, W: 1}, 0.3
		d.Parts = append(d.Parts, p)
	}
	return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": node}, Objects: map[string]*scene3d.Node{"m": node}, Drawables: []*scenemodel.Drawable{d}}
}

func dress(t *testing.T, b *scenemodel.Built, o Options) *Result {
	t.Helper()
	o.Size = 64
	res, err := Dress(context.Background(), b, o, func(p *scenemodel.Part) string { return p.Material.Name })
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// chamfered is a box with its four upright edges cut off by strips c wide.
func chamfered(w, h, c float32) render3d.Mesh {
	ring := []math3d.Vec2{{X: w - c, Y: -w}, {X: w, Y: c - w}, {X: w, Y: w - c}, {X: w - c, Y: w}, {X: c - w, Y: w}, {X: -w, Y: w - c}, {X: -w, Y: c - w}, {X: c - w, Y: -w}}
	var m render3d.Mesh
	for _, p := range ring {
		m.Positions = append(m.Positions, math3d.Vec3{X: p.X, Y: 0, Z: p.Y}, math3d.Vec3{X: p.X, Y: h, Z: p.Y})
	}
	n := uint32(len(ring))
	for i := range n {
		a, b := 2*i, 2*((i+1)%n)
		m.Indices = append(m.Indices, a, a+1, b+1, a, b+1, b)
		if i > 0 && i+1 < n {
			m.Indices = append(m.Indices, 0, 2*i, 2*(i+1), 1, 2*(i+1)+1, 2*i+1)
		}
	}
	return m
}

func TestPolishedStaysSmooth(t *testing.T) {
	b := model([]string{"polished_steel", "cast_steel"}, box(1, 1, 1), box(1, 1, 1))
	res := dress(t, b, Options{Strength: 1})
	if res.Slots[0].Surface != Polished || res.Slots[1].Surface != Cast {
		t.Fatalf("surfaces %v", res.Slots)
	}
	m := b.Drawables[0].Parts[0].Material
	if m.NormalTexture != nil || m.BaseColorTexture != nil {
		t.Error("polished metal has bumps or stains painted on")
	}
	pix := m.MetallicRoughnessTexture.Image.(*image.NRGBA).Pix
	for i := 0; i < len(pix); i += 4 {
		if r := float32(pix[i+1]) / 255 * m.Roughness; r < 0.25 || r > 0.35 {
			t.Fatalf("roughness %.3f strays from the material's 0.3", r)
		}
	}
	if b.Drawables[0].Parts[1].Material.NormalTexture == nil {
		t.Error("cast metal is as smooth as polished")
	}
}

func TestOnlySkipAsStrength(t *testing.T) {
	fresh := func() *scenemodel.Built {
		return model([]string{"oak_top", "oak_leg", "steel"}, chamfered(0.5, 1, 0.03), box(1, 1, 1), box(1, 1, 1))
	}
	b, plain := fresh(), fresh()
	res := dress(t, b, Options{Strength: 1, Skip: []string{"OAK_*"}, As: []As{{"steel", Moss}}})
	if want := []Slot{{Material: "oak_top", Surface: Kept}, {Material: "oak_leg", Surface: Kept}, {Material: "steel", Surface: Moss, Repeat: 0.4}}; !slices.Equal(res.Slots, want) {
		t.Errorf("slots %v, want %v", res.Slots, want)
	}
	for i := range 2 {
		if !reflect.DeepEqual(b.Drawables[0].Parts[i], plain.Drawables[0].Parts[i]) {
			t.Errorf("skipped part %d changed", i)
		}
	}
	b = fresh()
	if res = dress(t, b, Options{Strength: 1, Only: []string{"steel"}}); res.Slots[0].Surface != Kept || res.Slots[2].Surface != Polished {
		t.Errorf("slots %v with only steel", res.Slots)
	}
	b = fresh()
	dress(t, b, Options{})
	for _, p := range b.Drawables[0].Parts[:2] {
		pix := p.Material.BaseColorTexture.Image.(*image.NRGBA).Pix
		if p.VertexColors != nil || p.Material.NormalScale != 0 || !bytes.Equal(pix[:4], pix[len(pix)-4:]) {
			t.Errorf("%s shows detail at strength 0", p.Material.Name)
		}
	}
	if res = dress(t, fresh(), Options{As: []As{{"pine", Wood}, {"steel", Brushed}}}); len(res.Unused) != 1 || res.Unused[0].Material != "pine" {
		t.Errorf("unused pairs %v, want that of pine", res.Unused)
	}
	for _, o := range []Options{{Only: []string{"pine"}}, {Skip: []string{"pine"}}, {As: []As{{"steel", "cheese"}}}, {Skip: []string{"["}}} {
		if _, err := Dress(context.Background(), fresh(), o, func(p *scenemodel.Part) string { return p.Material.Name }); err == nil {
			t.Errorf("%+v is accepted", o)
		}
	}
}

// TestShadeFollowsShape checks that a bevel wears lighter than the faces beside it without a triangle more, and that a joint is darker than open ground.
func TestShadeFollowsShape(t *testing.T) {
	post := chamfered(0.5, 2, 0.04)
	b := model([]string{"oak"}, post)
	dress(t, b, Options{Strength: 1})
	p := &b.Drawables[0].Parts[0]
	whole := 0
	for _, q := range b.Drawables[0].Parts {
		whole += len(q.Mesh.Indices)
	}
	if whole != len(post.Indices) {
		t.Fatalf("%d indices, want %d", whole, len(post.Indices))
	}
	if len(p.VertexColors) != len(p.Mesh.Positions) || len(p.Mesh.Normals) > 0 && len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
		t.Fatal("the split vertices miss attributes")
	}
	var strip, face []float32
	for i := 0; i < len(p.Mesh.Indices); i += 3 {
		var c, w float32
		for k := range 3 {
			c += p.VertexColors[p.Mesh.Indices[i+k]].X / 3
			q := p.Mesh.Positions[p.Mesh.Indices[i+(k+1)%3]].Sub(p.Mesh.Positions[p.Mesh.Indices[i+k]])
			w = max(w, max(q.X, -q.X), max(q.Z, -q.Z))
		}
		if w < 0.05 {
			strip = append(strip, c)
		} else {
			face = append(face, c)
		}
	}
	if len(strip) != 8 || slices.Min(strip) < slices.Max(face)*1.15 {
		t.Errorf("bevels %v are not lighter than faces %v", strip, face)
	}

	// A sheet fine enough to show it, with a block standing in its middle.
	var sheet render3d.Mesh
	const n = 40
	for j := range n + 1 {
		for i := range n + 1 {
			sheet.Positions = append(sheet.Positions, math3d.Vec3{X: float32(i)/n*2 - 1, Z: float32(j)/n*2 - 1})
			sheet.Normals = append(sheet.Normals, math3d.Vec3{Y: 1})
			if i < n && j < n {
				a := uint32(j*(n+1) + i)
				sheet.Indices = append(sheet.Indices, a, a+n+1, a+1, a+1, a+n+1, a+n+2)
			}
		}
	}
	b = model([]string{"stone", "stone_block"}, sheet, box(0.6, 1, 0.6))
	dress(t, b, Options{Strength: 1})
	p = &b.Drawables[0].Parts[0]
	var near, far float32 = 1, 1
	for i, q := range p.Mesh.Positions {
		if d := max(q.X, -q.X, q.Z, -q.Z); d > 0.31 && d < 0.4 {
			near = min(near, p.VertexColors[i].X)
		} else if d > 0.8 {
			far = min(far, p.VertexColors[i].X)
		}
	}
	if near > far*0.92 {
		t.Errorf("at the block's foot the sheet has %.3f of its colour and far away %.3f", near, far)
	}
}
