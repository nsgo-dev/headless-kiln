package scene

import (
	"errors"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// gltfSkinnedBuilt builds a glTF-style skinned sphere whose rest pose differs from its bind pose: joint j0 is turned 90 degrees about Z and moved, j1 hangs off it, the inverse bind matrices are the identity, and the skinned node's own transform (which glTF ignores) is far away. A rigid prop hangs off j1, and every vertex below the sphere's equator follows j0 alone while the rest blend j0 and j1.
func gltfSkinnedBuilt() *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	j0 := scene3d.NewNode("j0")
	j0.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 1}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = layer.AddChild(j0)
	j1 := scene3d.NewNode("j1")
	j1.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = j0.AddChild(j1)
	body := scene3d.NewNode("body")
	body.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 5, Y: 5, Z: 5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = layer.AddChild(body)
	prop := scene3d.NewNode("prop")
	prop.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	_ = j1.AddChild(prop)

	m, vc := coloredSphere(math3d.Vec3{Y: 0.5}, 0.5, 12, 8)
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		if p.Y < 0.5 {
			ps.Joints = append(ps.Joints, [4]uint16{0, 0, 0, 0})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		} else {
			ps.Joints = append(ps.Joints, [4]uint16{0, 1, 0, 0})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.5, Y: 0.5})
		}
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}
	bodyD := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, VertexColors: vc, Skin: ps}}}
	propMesh := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 0.2}, {Y: 0.2}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	propD := &scenemodel.Drawable{Node: prop, Object: "prop", Parts: []scenemodel.Part{{Mesh: propMesh, MeshID: 2, MaterialID: 1}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{bodyD, propD},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"j0": j0, "j1": j1, "body": body, "prop": prop},
	}
}

// restWorldVertices returns every visible vertex of b at rest in world space: skinned parts through upstream's Skin.JointMatrices and render3d.SkinVertex, rigid parts through their node.
func restWorldVertices(b *scenemodel.Built) [][]math3d.Vec3 {
	var out [][]math3d.Vec3
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			var vs []math3d.Vec3
			if d.Skin != nil && p.Skin != nil {
				jm := d.Skin.JointMatrices(nil, nil)
				for v, pos := range p.Mesh.Positions {
					sp, _ := render3d.SkinVertex(pos, math3d.Vec3{}, p.Skin.Joints[v], p.Skin.Weights[v], jm)
					vs = append(vs, sp)
				}
			} else {
				wm := d.Node.WorldMatrix()
				for _, pos := range p.Mesh.Positions {
					vs = append(vs, wm.TransformPoint(pos))
				}
			}
			out = append(out, vs)
		}
	}
	return out
}

func boundsOf(parts [][]math3d.Vec3) math3d.AABB {
	box := math3d.AABBEmpty()
	for _, vs := range parts {
		for _, v := range vs {
			box = box.ExpandPoint(v)
		}
	}
	return box
}

func assertVerticesNear(t *testing.T, label string, got, want [][]math3d.Vec3, tol float32) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d parts, want %d", label, len(got), len(want))
	}
	for pi := range want {
		if len(got[pi]) != len(want[pi]) {
			t.Fatalf("%s part %d: %d vertices, want %d", label, pi, len(got[pi]), len(want[pi]))
		}
		for v := range want[pi] {
			if d := got[pi][v].Sub(want[pi][v]); d.Len() > tol {
				t.Fatalf("%s part %d vertex %d at %v, want %v", label, pi, v, got[pi][v], want[pi][v])
			}
		}
	}
}

// TestSkinnedDeformInRestWorldSpace checks that a taper deforms a glTF-skinned part at its rest pose, through its joints rather than its node, keeps the joints where they were, and keeps a rigid prop under a joint in place relative to the tapered world.
func TestSkinnedDeformInRestWorldSpace(t *testing.T) {
	b := gltfSkinnedBuilt()
	before := restWorldVertices(b)
	bounds := boundsOf(before)
	jWorld := []math3d.Mat4{b.Objects["j0"].WorldMatrix(), b.Objects["j1"].WorldMatrix()}
	if _, err := ApplyMeshModifiers(b, MeshProcessOptions{Organic: OrganicDeformOptions{TaperAxis: "y", TaperFactor: -0.4}}); err != nil {
		t.Fatal(err)
	}
	want := make([][]math3d.Vec3, len(before))
	for pi := range before {
		for _, p := range before[pi] {
			want[pi] = append(want[pi], applyTaper(p, bounds, "y", -0.4))
		}
	}
	assertVerticesNear(t, "taper", restWorldVertices(b), want, 1e-4)
	for i, id := range []string{"j0", "j1"} {
		if !b.Objects[id].WorldMatrix().ApproxEqual(jWorld[i], 1e-6) {
			t.Errorf("joint %s moved: %v, want %v", id, b.Objects[id].WorldMatrix(), jWorld[i])
		}
	}
	if got := b.Drawables[0].Parts[0]; len(got.Skin.Joints) != len(got.Mesh.Positions) || len(got.VertexColors) != len(got.Mesh.Positions) {
		t.Errorf("skin or vertex colours lost their alignment: %d joints, %d colours, %d vertices", len(got.Skin.Joints), len(got.VertexColors), len(got.Mesh.Positions))
	}
}

// TestSkinnedSimilarityMovesJoints checks that -center -ground -normalize-size scale and shift a glTF-skinned part, its joints and a rigid prop under a joint together, with inverse bind matrices that keep J' * IBM' * v' = S * J * IBM * v.
func TestSkinnedSimilarityMovesJoints(t *testing.T) {
	b := gltfSkinnedBuilt()
	before := restWorldVertices(b)
	bounds := boundsOf(before)
	jWorld := []math3d.Mat4{b.Objects["j0"].WorldMatrix(), b.Objects["j1"].WorldMatrix()}
	rep, err := ApplyMeshModifiers(b, MeshProcessOptions{Center: true, Ground: true, NormalizeSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	sz := bounds.Size()
	s := 2 / max(sz.X, sz.Y, sz.Z)
	off := math3d.Vec3{X: -bounds.Center().X * s, Y: -bounds.Min.Y * s, Z: -bounds.Center().Z * s}
	if math.Abs(rep.ScaleApplied-float64(s)) > 1e-4 {
		t.Errorf("scaleApplied = %v, want %v", rep.ScaleApplied, s)
	}
	want := make([][]math3d.Vec3, len(before))
	for pi := range before {
		for _, p := range before[pi] {
			want[pi] = append(want[pi], p.Scale(s).Add(off))
		}
	}
	assertVerticesNear(t, "similarity", restWorldVertices(b), want, 1e-4)
	sm := math3d.Translate(off).Mul(math3d.Scale(math3d.Vec3{X: s, Y: s, Z: s}))
	for i, id := range []string{"j0", "j1"} {
		if got, w := b.Objects[id].WorldMatrix(), sm.Mul(jWorld[i]); !got.ApproxEqual(w, 1e-4) {
			t.Errorf("joint %s world %v, want S*J %v", id, got, w)
		}
		if sc := b.Objects[id].Local.Scale; math.Abs(float64(sc.X-sc.Y)) > 1e-5 || math.Abs(float64(sc.X-sc.Z)) > 1e-5 {
			t.Errorf("joint %s scale %v is not uniform", id, sc)
		}
	}
}

// TestSkinnedRefusals checks the modifiers ApplyMeshModifiers refuses before changing anything.
func TestSkinnedRefusals(t *testing.T) {
	cases := []struct {
		name     string
		edit     func(b *scenemodel.Built)
		opts     MeshProcessOptions
		modifier string
	}{
		{"mirror skinned", nil, MeshProcessOptions{Organic: OrganicDeformOptions{MirrorAxis: "x"}}, "-mirror"},
		{"unwrap textured", func(b *scenemodel.Built) {
			b.Drawables[1].Parts[0].Material.NormalTexture = &scenemodel.Texture{Name: "n"}
		}, MeshProcessOptions{UnwrapUV: true}, "-unwrap-uv"},
		{"mismatched skin", func(b *scenemodel.Built) {
			ps := b.Drawables[0].Parts[0].Skin
			ps.Weights = ps.Weights[:len(ps.Weights)-1]
		}, MeshProcessOptions{Organic: OrganicDeformOptions{SmoothIterations: 1}}, "-smooth"},
		{"singular rest matrix", func(b *scenemodel.Built) {
			b.Drawables[0].Skin.InverseBind[0] = math3d.Scale(math3d.Vec3{X: 1, Y: 0, Z: 1})
		}, MeshProcessOptions{Organic: OrganicDeformOptions{SmoothIterations: 1}}, "-smooth"},
	}
	for _, c := range cases {
		b := gltfSkinnedBuilt()
		if c.edit != nil {
			c.edit(b)
		}
		_, err := ApplyMeshModifiers(b, c.opts)
		me, ok := errors.AsType[*MeshModifierError](err)
		if !ok || me.Modifier != c.modifier {
			t.Errorf("%s: err = %v, want a MeshModifierError for %s", c.name, err, c.modifier)
		}
	}
}

// TestSubdivideSkinBlendsParentCorners checks a lone triangle, whose corners Loop subdivision keeps and whose edges are open borders: each edge vertex takes the even blend of its edge's corner influences and the corners keep their own.
func TestSubdivideSkinBlendsParentCorners(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	ps := &scenemodel.PartSkin{
		Joints:  [][4]uint16{{3, 0, 0, 0}, {1, 0, 0, 0}, {2, 5, 0, 0}},
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 0.5, Y: 0.5}},
	}
	sm, _, out, err := subdivideSkinnedPart(m, 1, ps, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Joints) != len(sm.Positions) || len(out.Weights) != len(sm.Positions) {
		t.Fatalf("subdivided skin has %d/%d entries for %d vertices", len(out.Joints), len(out.Weights), len(sm.Positions))
	}
	type infl map[uint16]float32
	get := func(v int) infl {
		r := infl{}
		ws := [4]float32{out.Weights[v].X, out.Weights[v].Y, out.Weights[v].Z, out.Weights[v].W}
		for k, j := range out.Joints[v] {
			if ws[k] > 0 {
				r[j] += ws[k]
			}
		}
		return r
	}
	find := func(p math3d.Vec3) int {
		best, bd := -1, float32(math.Inf(1))
		for i, q := range sm.Positions {
			if d := q.Sub(p).LenSq(); d < bd {
				best, bd = i, d
			}
		}
		return best
	}
	// A plane keeps its corners and puts edge vertices on the edge midpoints.
	for _, c := range []struct {
		at   math3d.Vec3
		want infl
	}{
		{math3d.Vec3{}, infl{3: 1}},
		{math3d.Vec3{X: 0.5}, infl{3: 0.5, 1: 0.5}},
		{math3d.Vec3{X: 0.5, Y: 0.5}, infl{1: 0.5, 2: 0.25, 5: 0.25}},
		{math3d.Vec3{Y: 0.5}, infl{3: 0.5, 2: 0.25, 5: 0.25}},
	} {
		got := get(find(c.at))
		if len(got) != len(c.want) {
			t.Errorf("vertex at %v: influences %v, want %v", c.at, got, c.want)
			continue
		}
		for j, w := range c.want {
			if math.Abs(float64(got[j]-w)) > 1e-5 {
				t.Errorf("vertex at %v: influences %v, want %v", c.at, got, c.want)
				break
			}
		}
	}
}

// TestDecimateSkinnedKeepsAttributes checks that decimating a skinned part keeps one influence, vertex colour and mesh colour per vertex, with normalised weights.
func TestDecimateSkinnedKeepsAttributes(t *testing.T) {
	b := gltfSkinnedBuilt()
	if _, err := ApplyMeshModifiers(b, MeshProcessOptions{DecimateRatio: 0.5}); err != nil {
		t.Fatal(err)
	}
	p := b.Drawables[0].Parts[0]
	n := len(p.Mesh.Positions)
	if len(p.Skin.Joints) != n || len(p.Skin.Weights) != n || len(p.VertexColors) != n || len(p.Mesh.Colors) != n {
		t.Fatalf("decimated part: %d vertices, %d joints, %d weights, %d vertex colours, %d mesh colours", n, len(p.Skin.Joints), len(p.Skin.Weights), len(p.VertexColors), len(p.Mesh.Colors))
	}
	for v, w := range p.Skin.Weights {
		if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-4 {
			t.Fatalf("vertex %d weights sum %v", v, s)
		}
	}
}

// skinnedSeamBuilt builds two stacked unit quads without UVs or colours whose vertices on the shared edge y=1 are duplicated: the lower quad is bound fully to joint 0 and the upper one to joint 1, as two rigid pieces touching at a seam are.
func skinnedSeamBuilt() *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	j0, j1 := scene3d.NewNode("j0"), scene3d.NewNode("j1")
	_ = layer.AddChild(j0)
	_ = layer.AddChild(j1)
	body := scene3d.NewNode("body")
	_ = layer.AddChild(body)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}, {Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 2}, {Y: 2}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}
	ps := &scenemodel.PartSkin{}
	for v := range m.Positions {
		j := uint16(0)
		if v >= 4 {
			j = 1
		}
		ps.Joints = append(ps.Joints, [4]uint16{j})
		ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}
	d := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"j0": j0, "j1": j1, "body": body},
	}
}

// TestSubdivideSkinWeldsSeam checks that subdividing a skinned part without UVs or colours gives co-located vertices bound to different joints the same influences, as render3d.SubdivideSkinned welds them, so the seam stays closed when posed, while the outer edges keep their own joint.
func TestSubdivideSkinWeldsSeam(t *testing.T) {
	b := skinnedSeamBuilt()
	if _, err := ApplyMeshModifiers(b, MeshProcessOptions{SubdivideLevels: 1}); err != nil {
		t.Fatal(err)
	}
	p := b.Drawables[0].Parts[0]
	m := p.Mesh
	if len(m.UVs) != 0 {
		t.Errorf("subdivision added %d UVs", len(m.UVs))
	}
	at := map[math3d.Vec3]int{}
	for v, pos := range m.Positions {
		w := p.Skin.Weights[v]
		if s := w.X + w.Y + w.Z + w.W; math.Abs(float64(s)-1) > 1e-4 {
			t.Fatalf("vertex %d weights sum %v", v, s)
		}
		if o, ok := at[pos]; ok && (p.Skin.Joints[o] != p.Skin.Joints[v] || p.Skin.Weights[o] != w) {
			t.Errorf("vertices %d and %d at %v have influences %v %v and %v %v", o, v, pos, p.Skin.Joints[o], p.Skin.Weights[o], p.Skin.Joints[v], w)
		}
		at[pos] = v
		want := -1
		switch pos.Y {
		case 0:
			want = 0
		case 2:
			want = 1
		}
		if want >= 0 && (p.Skin.Joints[v][0] != uint16(want) || w.X != 1) {
			t.Errorf("vertex %d at %v has influences %v %v, want joint %d only", v, pos, p.Skin.Joints[v], w, want)
		}
	}
}

// mirroredSkinBuilt builds a sphere skinned fully to one joint whose world matrix mirrors X.
func mirroredSkinBuilt() *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	j0 := scene3d.NewNode("j0")
	j0.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: -2, Y: 2, Z: 2}})
	_ = layer.AddChild(j0)
	body := scene3d.NewNode("body")
	_ = layer.AddChild(body)
	m, _ := coloredSphere(math3d.Vec3{}, 0.5, 12, 8)
	ps := &scenemodel.PartSkin{}
	for range m.Positions {
		ps.Joints = append(ps.Joints, [4]uint16{})
		ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0}, InverseBind: []math3d.Mat4{math3d.Mat4Identity()}}
	d := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"j0": j0, "body": body},
	}
}

// windingAgreement counts the non-degenerate triangles of m whose winding normal points the same way as the mean of their corners' normals, and those that point the other way.
func windingAgreement(m render3d.Mesh) (agree, disagree int) {
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		fn := m.Positions[b].Sub(m.Positions[a]).Cross(m.Positions[c].Sub(m.Positions[a]))
		vn := m.Normals[a].Add(m.Normals[b]).Add(m.Normals[c])
		if fn.LenSq() < 1e-12 {
			continue
		}
		if fn.Dot(vn) > 0 {
			agree++
		} else {
			disagree++
		}
	}
	return agree, disagree
}

// TestMirroredSkinKeepsNormals checks that the world-space deformers keep a mirrored rig's bind-space normals facing the way its winding does, and that the OBJ/STL rest mesh rewinds mirrored triangles to agree with their skinned normals.
func TestMirroredSkinKeepsNormals(t *testing.T) {
	if a, d := windingAgreement(mirroredSkinBuilt().Drawables[0].Parts[0].Mesh); d != 0 || a == 0 {
		t.Fatalf("fixture sphere: %d triangles agree with their normals, %d disagree", a, d)
	}
	for _, opts := range []MeshProcessOptions{
		{Organic: OrganicDeformOptions{SmoothIterations: 1}},
		{Organic: OrganicDeformOptions{TaperAxis: "y", TaperFactor: -0.2}},
	} {
		b := mirroredSkinBuilt()
		if _, err := ApplyMeshModifiers(b, opts); err != nil {
			t.Fatal(err)
		}
		if a, d := windingAgreement(b.Drawables[0].Parts[0].Mesh); d != 0 {
			t.Errorf("%s: %d triangles agree with their normals, %d disagree", opts.Organic.label(), a, d)
		}
	}
	b := mirroredSkinBuilt()
	rm, ok := skinnedRestMesh(b.Drawables[0], &b.Drawables[0].Parts[0], map[*scenemodel.Skin][]math3d.Mat4{})
	if !ok {
		t.Fatal("skinnedRestMesh did not treat the box as skinned")
	}
	if a, d := windingAgreement(rm); d != 0 {
		t.Errorf("rest mesh: %d triangles agree with their normals, %d disagree", a, d)
	}
}

// TestNormalizeHeightScalesYExtent checks that NormalizeHeight scales a model wider than it is tall, as a T-posed figure or one holding a staff sideways is, by its Y extent, where NormalizeSize would scale it by its width.
func TestNormalizeHeightScalesYExtent(t *testing.T) {
	b := makeBoxBuilt("wide", 1, 0.5, 0.2, scenemodel.Material{})
	rep, err := ApplyMeshModifiers(b, MeshProcessOptions{Center: true, Ground: true, NormalizeHeight: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	got := boundsOf(restWorldVertices(b))
	if sz := got.Size(); math.Abs(float64(sz.Y)-1.5) > 1e-4 || math.Abs(float64(sz.X)-3) > 1e-4 || math.Abs(float64(got.Min.Y)) > 1e-4 {
		t.Errorf("bounds %v..%v, want 1.5 m tall and 3 m wide from the ground", got.Min, got.Max)
	}
	if math.Abs(rep.ScaleApplied-1.5) > 1e-4 {
		t.Errorf("scaleApplied = %v, want 1.5", rep.ScaleApplied)
	}
}
