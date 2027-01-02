package furcoat

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// pet builds a white ball 1 m across whose upper half follows the joint head, with a shape that puffs it and an eye of its own material in its front.
func pet(t *testing.T) *scenemodel.Built {
	t.Helper()
	ball, err := scenemodel.PrimitiveMesh(sceneformat.MeshSphere)
	if err != nil {
		t.Fatal(err)
	}
	root, node := scene3d.NewNode("main"), scene3d.NewNode("pet")
	body, head := scene3d.NewNode("body"), scene3d.NewNode("head")
	for _, e := range [][2]*scene3d.Node{{root, node}, {root, body}, {body, head}} {
		if err := e[0].AddChild(e[1]); err != nil {
			t.Fatal(err)
		}
	}
	d := &scenemodel.Drawable{Node: node, Object: "pet", Skin: &scenemodel.Skin{Name: "pet", Joints: []*scene3d.Node{body, head}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}}
	weigh := func(m []math3d.Vec3) *scenemodel.PartSkin {
		ps := &scenemodel.PartSkin{}
		for _, p := range m {
			up := min(max(p.Y*2+0.5, 0), 1)
			ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{0, 1}), append(ps.Weights, math3d.Vec4{X: 1 - up, Y: up})
		}
		return ps
	}
	eye := ball
	eye.Positions = nil
	for _, p := range ball.Positions {
		eye.Positions = append(eye.Positions, math3d.Vec3{X: p.X * 0.2, Y: p.Y * 0.2, Z: p.Z*0.2 + 0.45})
	}
	d.Parts = []scenemodel.Part{
		{Mesh: ball, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "white", BaseColor: math3d.Vec4{X: 0.9, Y: 0.9, Z: 0.9, W: 1}, Roughness: 0.8}, Skin: weigh(ball.Positions)},
		{Mesh: eye, MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "eye", BaseColor: math3d.Vec4{W: 1}, Roughness: 0.1}, Skin: weigh(eye.Positions)},
	}
	puff := scenemodel.MorphTarget{Name: "puff"}
	for _, p := range ball.Positions {
		puff.Positions = append(puff.Positions, math3d.Vec3{X: p.X * 0.2, Y: p.Y * 0.2, Z: p.Z * 0.2})
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{puff}); err != nil {
		t.Fatal(err)
	}
	return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"pet": node}, Drawables: []*scenemodel.Drawable{d}, Skins: []*scenemodel.Skin{d.Skin}, Meshes: 2, Materials: 2}
}

func onBody(pi, _ int) Cover {
	if pi == 0 {
		return Cover{Share: 1}
	}
	return Cover{}
}

func grow(t *testing.T, b *scenemodel.Built, o Options) Stats {
	t.Helper()
	st, err := Grow(b, b.Drawables[0], onBody, o)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// TestGrow checks a coat's one part: as many equal layers as shells, each with the skin weights and the shape of the surface, no shell over the eye, and white fur that is white to its roots.
func TestGrow(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	st := grow(t, b, Options{Length: 0.05, Clump: DefaultClump, Variation: DefaultVariation, Comb: [3]float64{0, -0.4, -0.7}})
	if len(d.Parts) != 3 || Shells(&d.Parts[2]) != st.Shells || Shells(&d.Parts[0]) != 0 || st.Shells < DefaultShells {
		t.Fatalf("%d parts, a coat of %d shells, %+v", len(d.Parts), Shells(&d.Parts[len(d.Parts)-1]), st)
	}
	p := &d.Parts[2]
	n := len(p.Mesh.Positions) / st.Shells
	if st.Triangles > DefaultTriangles*11/10 || st.MeanLength <= 0.03 || st.MeanLength > 0.05 {
		t.Errorf("stats %+v", st)
	}
	eye := array(math3d.Vec3{Z: 0.45})
	for v := range p.Mesh.Positions {
		if p.Skin.Joints[v] != p.Skin.Joints[v%n] || p.Skin.Weights[v] != p.Skin.Weights[v%n] {
			t.Fatalf("vertex %d of shell %d does not move with its root", v%n, v/n)
		}
		r := norm(array(p.Mesh.Positions[v]))
		if r < 0.48 || r > 0.557 {
			t.Fatalf("vertex %d of shell %d is %.3f m from the middle of a ball of 0.5 m with fur of 0.05 m", v%n, v/n, r)
		}
		if out := norm(sub(array(p.Mesh.Positions[v]), eye)); out < 0.1 && r > 0.515 {
			t.Fatalf("fur stands %.3f m over the eye", r-0.5)
		}
		c := p.VertexColors[v]
		if c.X != c.Y || c.Y != c.Z || v/n == st.Shells-1 && c.X < 0.85 {
			t.Fatalf("white fur is %v in shell %d", c, v/n)
		}
	}
	if got := d.MorphTargets(2); len(got) != 1 || got[0].Name != "puff" || len(got[0].Positions) != len(p.Mesh.Positions) {
		t.Fatalf("the coat has %d shapes", len(got))
	}

	again := pet(t)
	grow(t, again, Options{Length: 0.05, Clump: DefaultClump, Variation: DefaultVariation, Comb: [3]float64{0, -0.4, -0.7}})
	q := &again.Drawables[0].Parts[2]
	if !reflect.DeepEqual(p.Mesh, q.Mesh) || !reflect.DeepEqual(p.VertexColors, q.VertexColors) || !reflect.DeepEqual(p.Material.BaseColorTexture.Image, q.Material.BaseColorTexture.Image) {
		t.Error("two runs grew different coats")
	}
}

// TestCoatFollowsPose turns the head and puffs the ball: every root stays on the surface, and no shell leaves it by more than the fur's length.
func TestCoatFollowsPose(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	st := grow(t, b, Options{Length: 0.04, Clump: 0.3})
	if err := d.SetMorphWeights([]float32{1}); err != nil {
		t.Fatal(err)
	}
	d.Skin.Joints[1].SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 0.9))
	var jm []math3d.Mat4
	skin := scenecore6.PartWorldPositions(d, 0, &jm)
	var tris [][3][3]float64
	each(d.Parts[0].Mesh.Indices, len(skin), func(i, j, k int32) {
		tris = append(tris, [3][3]float64{array(skin[i]), array(skin[j]), array(skin[k])})
	})
	bvh := scenecore8.NewSurfaceBVH(tris)
	coat := scenecore6.PartWorldPositions(d, 2, &jm)
	n := len(coat) / st.Shells
	for v, p := range coat {
		_, away := bvh.Closest(array(p), nil)
		most := 0.045 * (float64(v/n) + 1 + swell) / float64(st.Shells)
		if away > most+0.012 {
			t.Fatalf("shell %d of %d is %.4f m off the posed surface, want at most %.4f", v/n+1, st.Shells, away, most)
		}
	}
}

// TestCoatParts checks what else handles a coat's part: taking it off and putting it back, giving it a new skin's weights, and wearing fewer shells from afar.
func TestCoatParts(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	st := grow(t, b, Options{Length: 0.05, Shells: 16})
	dress := Undress(b)
	if len(d.Parts) != 2 {
		t.Fatalf("%d parts without the coat", len(d.Parts))
	}
	dress()
	if len(d.Parts) != 3 || len(d.MorphTargets(2)) != 1 {
		t.Fatal("the coat did not come back whole")
	}

	was := d.Parts[2].Skin
	d.Parts[2].Skin = nil
	if !Follow(&d.Parts[2], b.Drawables) {
		t.Fatal("the coat found no skin to follow")
	}
	for v, w := range d.Parts[2].Skin.Weights {
		if math.Abs(float64(w.X-was.Weights[v].X)) > 0.03 && d.Parts[2].Skin.Joints[v] == was.Joints[v] {
			t.Fatalf("vertex %d has weights %v, had %v", v, w, was.Weights[v])
		}
	}

	if err := Thin(d, 2, 0.5, 9); err != nil {
		t.Fatal(err)
	}
	p := &d.Parts[2]
	if got := Shells(p); got != 8 || p.MeshID != 9 || len(p.Mesh.Indices) != 8*3*st.SkinTriangles || len(d.MorphTargets(2)[0].Positions) != len(p.Mesh.Positions) || len(p.Skin.Weights) != len(p.Mesh.Positions) {
		t.Fatalf("half the shells of 16 are %d, %d triangles", got, len(p.Mesh.Indices)/3)
	}
	if top := norm(array(p.Mesh.Positions[len(p.Mesh.Positions)-1])); top < 0.5 {
		t.Errorf("the outermost shell is %.3f m from the middle", top)
	}
	if err := Thin(d, 2, 0.1, 10); err != nil {
		t.Fatal(err)
	}
	if len(d.Parts) != 3 || len(d.Parts[2].Mesh.Positions) != 0 {
		t.Error("a distant model still wears its fur")
	}
}

// TestBareNames checks which names keep fur off.
func TestBareNames(t *testing.T) {
	for name, bare := range map[string]bool{"eye": true, "Eyes": true, "left_eye": true, "LeftEye": true, "claws": true, "collar.001": true, "fur": false, "cream": false, "default": false, "skin": false, "light_brown": false, "Eyrie": false} {
		if BareName(name) != bare {
			t.Errorf("BareName(%q) = %t", name, !bare)
		}
	}
	if !Named([]string{"tail*", "head"}, "Tail_02") || Named([]string{"tail*"}, "detail") {
		t.Error("name patterns match the wrong names")
	}
}

// TestOptions checks the limits and how the budget is shared.
func TestOptions(t *testing.T) {
	for _, o := range []Options{{}, {Length: math.NaN()}, {Length: 1, Clump: 1.1}, {Length: 1, Ticked: 1.1}, {Length: 1, Flat: -0.1}, {Length: 1, Variation: -1}, {Length: 1, Density: -1}, {Length: 1, Comb: [3]float64{3}}, {Length: 1, Shells: 3}, {Length: 1, Triangles: -1}} {
		if o.Validate() == nil {
			t.Errorf("%+v passes", o)
		}
	}
	for _, c := range [][5]int{{0, 60000, 100000, DefaultShells, 60000 / DefaultShells}, {0, 60000, 3500, 17, 3500}, {0, 60000, 500, 20, 500}, {32, 64000, 5000, 32, 2000}, {0, 1000, 5000, 5, 200}} {
		if shells, each := split(c[0], c[1], c[2]); shells != c[3] || each != c[4] {
			t.Errorf("split(%d, %d, %d) = %d shells of %d, want %d of %d", c[0], c[1], c[2], shells, each, c[3], c[4])
		}
	}
}

// TestNoBaldPatches grows a coat far coarser than the skin it grows on: the lowest shell still lies over all of it.
func TestNoBaldPatches(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	st := grow(t, b, Options{Length: 0.05, Triangles: 4 * MaxShells, Shells: MinShells})
	p := &d.Parts[len(d.Parts)-1]
	n := len(p.Mesh.Indices) / st.Shells
	var flat [][3][3]float64
	for i := 0; i < n; i += 3 {
		var tri [3][3]float64
		for k := range 3 {
			tri[k] = array(p.Mesh.Positions[p.Mesh.Indices[i+k]])
		}
		flat = append(flat, tri)
	}
	if 3*len(flat) >= len(d.Parts[0].Mesh.Indices) {
		t.Fatalf("a shell of %d triangles is no simplification", len(flat))
	}
	shell := scenecore8.NewSurfaceBVH(flat)
	for _, v := range d.Parts[0].Mesh.Positions {
		q := array(v)
		if q[2] > 0.25 {
			// The eye keeps the fur round it down.
			continue
		}
		ti, _ := shell.Closest(q, nil)
		f := &flat[ti]
		if out := dot(unit(cross(sub(f[1], f[0]), sub(f[2], f[0]))), sub(q, f[0])); out > 1e-3 {
			t.Fatalf("the skin at %v stands %.4f out of the fur", q, out)
		}
	}
}

// shelf is a store in memory that counts what was found in it.
type shelf struct {
	data  map[string][]byte
	found int
}

func (s *shelf) Kept(name string) ([]byte, bool) {
	d, ok := s.data[name]
	if ok {
		s.found++
	}
	return d, ok
}

func (s *shelf) Keep(name string, data []byte) { s.data[name] = data }

// TestKeptCoat checks that a coat grown where an earlier one lay is the one grown afresh, that an edit of colours takes it up, and that one of the surface, of what is furry or of the length does not.
func TestKeptCoat(t *testing.T) {
	kept := &shelf{data: map[string][]byte{}}
	o := Options{Length: 0.05, Clump: DefaultClump, Variation: DefaultVariation, Comb: [3]float64{0, -0.4, -0.7}, Triangles: 6000}
	tip := [3]float64{0.2, 0.3, 0.9}
	for _, c := range []struct {
		name  string
		edit  func(b *scenemodel.Built, cover *Cover, o *Options)
		found int
	}{
		{"first", func(*scenemodel.Built, *Cover, *Options) {}, 0},
		{"again", func(*scenemodel.Built, *Cover, *Options) {}, 1},
		{"colour", func(b *scenemodel.Built, _ *Cover, _ *Options) {
			b.Drawables[0].Parts[0].Material.BaseColor = math3d.Vec4{X: 0.5, Y: 0.1, Z: 0.2, W: 1}
		}, 1},
		{"tip", func(_ *scenemodel.Built, cover *Cover, _ *Options) { cover.Tip = &tip }, 1},
		{"strands", func(_ *scenemodel.Built, _ *Cover, o *Options) { o.Clump, o.Comb = 0.9, [3]float64{1, 0, 0} }, 1},
		{"surface", func(b *scenemodel.Built, _ *Cover, _ *Options) {
			m := &b.Drawables[0].Parts[0].Mesh
			m.Positions = append([]math3d.Vec3(nil), m.Positions...)
			for i := range m.Positions {
				m.Positions[i].X *= 1.01
			}
		}, 0},
		{"share", func(_ *scenemodel.Built, cover *Cover, _ *Options) { cover.Share = 0.8 }, 0},
		{"length", func(_ *scenemodel.Built, _ *Cover, o *Options) { o.Length = 0.04 }, 0},
		{"triangles", func(_ *scenemodel.Built, _ *Cover, o *Options) { o.Triangles = 5000 }, 0},
		{"line near", func(_ *scenemodel.Built, cover *Cover, _ *Options) { cover.Line = 0.5 }, 0},
		{"line", func(_ *scenemodel.Built, cover *Cover, _ *Options) { cover.Line = 0.85 }, 0},
		{"line again", func(_ *scenemodel.Built, cover *Cover, _ *Options) { cover.Line = 0.85 }, 1},
		{"bare", func(_ *scenemodel.Built, cover *Cover, _ *Options) { cover.Bare = 0.3 }, 0},
		{"bare again", func(_ *scenemodel.Built, cover *Cover, o *Options) { cover.Bare, o.Comb = 0.3, [3]float64{0, -1, 0} }, 1},
		{"flat", func(_ *scenemodel.Built, _ *Cover, o *Options) { o.Flat = 1 }, 0},
		{"flat another way", func(_ *scenemodel.Built, _ *Cover, o *Options) { o.Flat, o.Comb = 1, [3]float64{0, 0, 1} }, 0},
		// Half a record, which every one is by now, is found and says nothing.
		{"damaged", func(*scenemodel.Built, *Cover, *Options) {
			for name, data := range kept.data {
				kept.data[name] = data[:len(data)/2]
			}
		}, 1},
	} {
		var coats [2]*scenemodel.Built
		var stats [2]Stats
		kept.found = 0
		for i := range coats {
			b, cover, opts := pet(t), Cover{Share: 1}, o
			if c.edit(b, &cover, &opts); i == 1 {
				opts.Kept = kept
			}
			var err error
			if stats[i], err = Grow(b, b.Drawables[0], func(pi, _ int) Cover {
				if pi == 0 {
					return cover
				}
				return Cover{}
			}, opts); err != nil {
				t.Fatal(err)
			}
			coats[i] = b
		}
		if stats[0].SkinTriangles >= stats[0].SourceTriangles {
			t.Fatalf("%s: a skin of %d triangles on %d simplifies nothing", c.name, stats[0].SkinTriangles, stats[0].SourceTriangles)
		}
		if kept.found != c.found {
			t.Errorf("%s: %d kept coats taken up, want %d", c.name, kept.found, c.found)
		}
		p, q := &coats[0].Drawables[0].Parts[2], &coats[1].Drawables[0].Parts[2]
		if stats[0] != stats[1] || !reflect.DeepEqual(p, q) || !reflect.DeepEqual(coats[0].Drawables[0].MorphTargets(2), coats[1].Drawables[0].MorphTargets(2)) {
			t.Errorf("%s: the coat differs from one grown afresh", c.name)
		}
	}
}

// TestFurInsideAnotherPiece checks that fur on the part of a piece that lies inside another does not come out through its skin, and that the fur outside keeps its length.
func TestFurInsideAnotherPiece(t *testing.T) {
	b := pet(t)
	d := b.Drawables[0]
	// A second furry ball, half in the first.
	paw := &d.Parts[1]
	for i, p := range d.Parts[0].Mesh.Positions {
		paw.Mesh.Positions[i] = math3d.Vec3{X: p.X * 0.5, Y: p.Y*0.5 - 0.5, Z: p.Z * 0.5}
	}
	all := func(int, int) Cover { return Cover{Share: 1} }
	if _, err := Grow(b, d, all, Options{Length: 0.1, Triangles: 24000}); err != nil {
		t.Fatal(err)
	}
	coat := &d.Parts[len(d.Parts)-1]
	n := len(coat.Mesh.Positions) / Shells(coat)
	out, long := 0, 0.0
	for v := range n {
		root, tip := coat.Mesh.Positions[v], coat.Mesh.Positions[len(coat.Mesh.Positions)-n+v]
		if root.Len() < 0.45 && tip.Len() > 0.5 {
			out++
		}
		if root.Y < -0.7 {
			long = max(long, float64(tip.Sub(root).Len()))
		}
	}
	if out > 0 || long < 0.05 {
		t.Errorf("%d hairs of the paw come out of the body, and those outside are %.3f long", out, long)
	}
}
