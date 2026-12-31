package meshformula

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// box is a box of size sx, sy and sz about the origin with nx, ny and nz squares along its sides, each side with its own vertices, normals and UVs.
func box(sx, sy, sz float32, nx, ny, nz int) render3d.Mesh {
	var m render3d.Mesh
	size, count := [3]float32{sx, sy, sz}, [3]int{nx, ny, nz}
	at := func(v [3]float32) math3d.Vec3 { return math3d.Vec3{X: v[0], Y: v[1], Z: v[2]} }
	for axis := range 3 {
		for _, side := range []float32{-1, 1} {
			// Along a and then b turns counter-clockwise seen from outside.
			a, b := (axis+1)%3, (axis+2)%3
			if side < 0 {
				a, b = b, a
			}
			first := uint32(len(m.Positions))
			for i := range count[a] + 1 {
				for j := range count[b] + 1 {
					u, v := float32(i)/float32(count[a]), float32(j)/float32(count[b])
					var p, n [3]float32
					p[axis], n[axis] = side*size[axis]/2, side
					p[a], p[b] = (u-0.5)*size[a], (v-0.5)*size[b]
					m.Positions = append(m.Positions, at(p))
					m.Normals = append(m.Normals, at(n))
					m.UVs = append(m.UVs, math3d.Vec2{X: u, Y: v})
				}
			}
			row := uint32(count[b] + 1)
			for i := range uint32(count[a]) {
				for j := range uint32(count[b]) {
					q := first + i*row + j
					m.Indices = append(m.Indices, q, q+row, q+row+1, q, q+row+1, q+1)
				}
			}
		}
	}
	return m
}

// post is a 1 x 2 x 1 m box standing on the ground at node "post", which is twice as large as its mesh and 3 m along X, with its upper half in a second material.
func post(t *testing.T) *scenemodel.Built {
	t.Helper()
	m := box(0.5, 1, 0.5, 4, 8, 4)
	for i := range m.Positions {
		m.Positions[i].Y += 0.5
	}
	low, high := m, m
	low.Indices, high.Indices = nil, nil
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		if y := m.Positions[tri[0]].Y + m.Positions[tri[1]].Y + m.Positions[tri[2]].Y; y < 1.5 {
			low.Indices = append(low.Indices, tri...)
		} else {
			high.Indices = append(high.Indices, tri...)
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("post")
	node.SetPosition(math3d.Vec3{X: 3})
	node.SetScale(math3d.Vec3{X: 2, Y: 2, Z: 2})
	root.AddChild(node)
	parts := []scenemodel.Part{{Mesh: used(low)}, {Mesh: used(high), MeshID: 1, MaterialID: 1}}
	for i, name := range []string{"wood", "paint"} {
		parts[i].Material = scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 0.5, Y: 0.4, Z: 0.3, W: 1}, Roughness: 0.9}
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"post": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "post", Parts: parts}},
		Meshes:    2, Materials: 2,
	}
}

// used returns m without the vertices no triangle has.
func used(m render3d.Mesh) render3d.Mesh {
	var src []int
	to := map[uint32]uint32{}
	var indices []uint32
	for _, i := range m.Indices {
		k, ok := to[i]
		if !ok {
			k = uint32(len(src))
			to[i] = k
			src = append(src, int(i))
		}
		indices = append(indices, k)
	}
	out := takeVerts(m, src)
	out.Indices = indices
	return out
}

func clone(m render3d.Mesh) render3d.Mesh {
	src := make([]int, len(m.Positions))
	for i := range src {
		src[i] = i
	}
	out := takeVerts(m, src)
	out.Indices = append([]uint32(nil), m.Indices...)
	return out
}

// skinned gives b's parts a skeleton of a lower and an upper joint, each vertex wholly on the one at its height.
func skinned(b *scenemodel.Built) {
	d := b.Drawables[0]
	low, high := scene3d.NewNode("Low"), scene3d.NewNode("Upper.Arm")
	d.Node.AddChild(low)
	low.AddChild(high)
	high.SetPosition(math3d.Vec3{Y: 0.5})
	d.Skin = &scenemodel.Skin{Joints: []*scene3d.Node{low, high}}
	for _, j := range d.Skin.Joints {
		// Bound where the mesh node is, so the rest pose is the mesh at its node.
		inv, _ := j.WorldMatrix().Inverse()
		d.Skin.InverseBind = append(d.Skin.InverseBind, inv.Mul(d.Node.WorldMatrix()))
	}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		p.Skin = &scenemodel.PartSkin{}
		for _, q := range p.Mesh.Positions {
			j := uint16(0)
			if q.Y > 0.5 {
				j = 1
			}
			p.Skin.Joints = append(p.Skin.Joints, [4]uint16{j})
			p.Skin.Weights = append(p.Skin.Weights, math3d.Vec4{X: 1})
		}
	}
}

func world(t *testing.T, b *scenemodel.Built, pi int) *surface {
	t.Helper()
	s, err := newSurface(b.Drawables[0], pi, 0, -1, false, map[*scenemodel.Skin][]math3d.Mat4{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func apply(t *testing.T, b *scenemodel.Built, opts Options) Report {
	t.Helper()
	r, err := Apply(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func near(a, b vec3, eps float64) bool { return length(sub(a, b)) <= eps }

// Position formulas are in world metres whatever the node's transform or the skeleton is, on both materials, and leave no crack between them.
func TestPositions(t *testing.T) {
	formulas := []string{"let t = deg(90)*h", "x = cx + (x-cx)*cos(t) + (z-cz)*sin(t)", "z = cz + (z-cz)*cos(t) - (x-cx)*sin(t)"}
	for _, rigged := range []bool{false, true} {
		b := post(t)
		if rigged {
			skinned(b)
		}
		var was []*surface
		for pi := range b.Drawables[0].Parts {
			was = append(was, world(t, b, pi))
		}
		r := apply(t, b, Options{Formulas: formulas})
		if r.Parts != 2 || r.Vertices != r.VerticesOut || r.Mirrored != 0 || !r.Changed() || r.Skinned != rigged {
			t.Fatalf("rigged %v: report %+v", rigged, r)
		}
		for pi, w := range was {
			is := world(t, b, pi)
			if len(is.pos) != len(w.pos) {
				t.Fatalf("part %d has %d vertices, had %d", pi, len(is.pos), len(w.pos))
			}
			for v, p := range w.pos {
				a := math.Pi / 2 * p[1] / 2
				want := vec3{3 + (p[0]-3)*math.Cos(a) + p[2]*math.Sin(a), p[1], p[2]*math.Cos(a) - (p[0]-3)*math.Sin(a)}
				if !near(is.pos[v], want, 1e-5) {
					t.Fatalf("rigged %v: vertex %d went from %v to %v, want %v", rigged, v, p, is.pos[v], want)
				}
				if l := length(is.normal[v]); math.Abs(l-1) > 1e-5 {
					t.Fatalf("normal %v", is.normal[v])
				}
			}
			for k, tri := range is.tris {
				f := unit(cross(sub(is.pos[tri[1]], is.pos[tri[0]]), sub(is.pos[tri[2]], is.pos[tri[0]])))
				for _, v := range tri {
					if dot(f, is.normal[v]) < 0.8 {
						t.Fatalf("part %d triangle %d: normal %v on a face of normal %v: a hard edge became smooth", pi, k, is.normal[v], f)
					}
				}
			}
		}
	}
}

// Moving along the normal keeps the box closed: every vertex of a corner goes the same way.
func TestNormalMoveKeepsClosed(t *testing.T) {
	b := post(t)
	was := []*surface{world(t, b, 0), world(t, b, 1)}
	n := weld(was)
	apply(t, b, Options{Formulas: []string{"x += 0.1*nx", "y += 0.1*ny", "z += 0.1*nz"}})
	is := []*surface{world(t, b, 0), world(t, b, 1)}
	if got := weld(is); got != n {
		t.Fatalf("%d places, had %d", got, n)
	}
	for k, s := range is {
		for v, p := range s.pos {
			if q := was[k].pos[v]; math.Abs(q[0]-3) == 0.5 && math.Abs(q[2]) == 0.5 && q[1] == 2 {
				if d := length(sub(p, q)); math.Abs(d-0.1) > 1e-5 {
					t.Fatalf("the corner at %v moved %v", q, d)
				}
			}
		}
	}
}

// A formula that changes nothing leaves the mesh as it is, bit for bit, and -where keeps the rest.
func TestWhere(t *testing.T) {
	b := post(t)
	b.Drawables[0].Parts[0].Mesh.Normals[0] = math3d.Vec3{X: 0.6, Y: 0.8}
	was := clone(b.Drawables[0].Parts[0].Mesh)
	r := apply(t, b, Options{Formulas: []string{"y = y + 0.5"}, Where: "y > 1.6"})
	if r.Selected == 0 || r.Selected >= r.Vertices {
		t.Fatalf("selected %d of %d", r.Selected, r.Vertices)
	}
	m := b.Drawables[0].Parts[0].Mesh
	for v := range was.Positions {
		if m.Positions[v] != was.Positions[v] || m.Normals[v] != was.Normals[v] {
			t.Fatalf("vertex %d below the selection changed", v)
		}
	}
	if r.BoundsMax[1] != 2.5 {
		t.Fatalf("top at %v, want 2.5", r.BoundsMax[1])
	}
	half := post(t)
	apply(t, half, Options{Formulas: []string{"y = y + 1"}, Where: "h/2"})
	if s := world(t, half, 1); maxY(s) != 2.5 {
		t.Fatalf("half an edit put the top at %v, want 2.5", maxY(s))
	}
}

func maxY(s *surface) float64 {
	top := math.Inf(-1)
	for _, p := range s.pos {
		top = math.Max(top, p[1])
	}
	return top
}

func TestWeights(t *testing.T) {
	b := post(t)
	skinned(b)
	was := world(t, b, 0)
	apply(t, b, Options{Formulas: []string{"weight:Upper.Arm = smoothstep(0, 1, h)"}})
	for pi := range 2 {
		p, s := &b.Drawables[0].Parts[pi], world(t, b, pi)
		for v, w := range p.Skin.Weights {
			h := s.pos[v][1] / 2
			want := h * h * (3 - 2*h)
			got := map[uint16]float64{p.Skin.Joints[v][0]: float64(w.X)}
			got[p.Skin.Joints[v][1]] += float64(w.Y)
			if math.Abs(got[1]-want) > 1e-6 || math.Abs(float64(w.X+w.Y+w.Z+w.W)-1) > 1e-6 {
				t.Fatalf("part %d at height %v: weights %v on %v, want %v on the upper joint", pi, h, w, p.Skin.Joints[v], want)
			}
		}
	}
	if s := world(t, b, 0); !near(s.pos[5], was.pos[5], 1e-5) {
		t.Fatalf("weights moved a vertex from %v to %v", was.pos[5], s.pos[5])
	}
	// The weights can be read back as w_ names, and used.
	r := apply(t, b, Options{Formulas: []string{"r = w_Upper_Arm", "g, b = 0"}})
	if r.Formulas[0].Max != 1 || r.Formulas[0].Min != 0 {
		t.Fatalf("read weights %+v", r.Formulas[0])
	}
}

func TestMorphTargets(t *testing.T) {
	b := post(t)
	d := b.Drawables[0]
	for pi := range d.Parts {
		n := len(d.Parts[pi].Mesh.Positions)
		grow := scenemodel.MorphTarget{Name: "grow", Positions: make([]math3d.Vec3, n), Normals: make([]math3d.Vec3, n)}
		for v, p := range d.Parts[pi].Mesh.Positions {
			grow.Positions[v] = math3d.Vec3{Y: p.Y}
		}
		if err := d.SetMorphTargets(pi, []scenemodel.MorphTarget{grow}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetMorphWeights([]float32{0.25}); err != nil {
		t.Fatal(err)
	}
	apply(t, b, Options{Formulas: []string{"y = y*y"}})
	if w := d.MorphWeights(); len(w) != 1 || w[0] != 0.25 {
		t.Fatalf("weights %v", w)
	}
	mt := d.MorphTargets(1)
	if len(mt) != 1 || mt[0].Name != "grow" {
		t.Fatalf("targets %v", mt)
	}
	s := world(t, b, 1)
	top := 0.0
	for v, p := range s.pos {
		top = math.Max(top, p[1]+2*float64(mt[0].Positions[v].Y))
	}
	// The top was at 2 m and at 4 m grown: 4 and 16 squared.
	if maxY(s) != 4 || math.Abs(top-16) > 1e-4 {
		t.Fatalf("top %v, grown %v, want 4 and 16", maxY(s), top)
	}
}

func TestLevelsFollow(t *testing.T) {
	b := post(t)
	d := b.Drawables[0]
	coarse := box(0.5, 1, 0.5, 1, 1, 1)
	p := &d.Parts[0]
	p.LODs = []scenemodel.PartLOD{{Mesh: p.Mesh, MeshID: p.MeshID, MinScreenRatio: 0.5}, {Mesh: coarse, MeshID: 7}}
	r := apply(t, b, Options{Formulas: []string{"x = x + 1"}})
	if r.Levels != 1 || len(p.LODs) != 2 || p.LODs[0].Mesh.Positions[0] != p.Mesh.Positions[0] {
		t.Fatalf("levels %+v, %d LODs", r, len(p.LODs))
	}
	for v, q := range p.LODs[1].Mesh.Positions {
		if q.X != coarse.Positions[v].X+0.5 {
			t.Fatalf("the coarse level's vertex %d is at %v", v, q)
		}
	}
}

func TestMirror(t *testing.T) {
	b := post(t)
	r := apply(t, b, Options{Formulas: []string{"x = -x"}})
	if r.Mirrored != 2 {
		t.Fatalf("mirrored %d parts", r.Mirrored)
	}
	for pi := range 2 {
		s := world(t, b, pi)
		for _, tri := range s.tris {
			f := unit(cross(sub(s.pos[tri[1]], s.pos[tri[0]]), sub(s.pos[tri[2]], s.pos[tri[0]])))
			if dot(f, sub(s.pos[tri[0]], vec3{-3, 1, 0})) < 0 || dot(f, s.normal[tri[0]]) < 0.9 {
				t.Fatalf("part %d faces inward: %v at %v with normal %v", pi, f, s.pos[tri[0]], s.normal[tri[0]])
			}
		}
	}
}

func TestCornersAndFaces(t *testing.T) {
	b := post(t)
	r := apply(t, b, Options{On: Face, Formulas: []string{"r = random(face)", "g, b = 0"}})
	p := &b.Drawables[0].Parts[0]
	for i := 0; i < len(p.Mesh.Indices); i += 3 {
		a, c, e := p.VertexColors[p.Mesh.Indices[i]], p.VertexColors[p.Mesh.Indices[i+1]], p.VertexColors[p.Mesh.Indices[i+2]]
		if a != c || a != e || a.Y != 0 || a.W != 1 {
			t.Fatalf("triangle %d has colours %v %v %v", i/3, a, c, e)
		}
	}
	if r.TrianglesOut != r.Triangles || r.VerticesOut != 3*r.Triangles {
		t.Fatalf("%+v", r)
	}
	b = post(t)
	r = apply(t, b, Options{On: Corner, Formulas: []string{"r = h"}})
	if r.VerticesOut != len(b.Drawables[0].Parts[0].Mesh.Positions)+len(b.Drawables[0].Parts[1].Mesh.Positions) || r.VerticesOut >= 3*r.Triangles {
		t.Fatalf("corners that agree stayed apart: %+v", r)
	}
	b = post(t)
	was := world(t, b, 1)
	apply(t, b, Options{On: Face, Formulas: []string{"x += 0.2*fnx", "y += 0.2*fny", "z += 0.2*fnz"}})
	is := world(t, b, 1)
	if len(is.tris) != len(was.tris) {
		t.Fatal("lost triangles")
	}
	for k, tri := range is.tris {
		o := was.tris[k]
		f := unit(cross(sub(was.pos[o[1]], was.pos[o[0]]), sub(was.pos[o[2]], was.pos[o[0]])))
		for c := range 3 {
			if !near(is.pos[tri[c]], add(was.pos[o[c]], scale(f, 0.2)), 1e-5) || !near(is.normal[tri[c]], f, 1e-5) {
				t.Fatalf("triangle %d corner %d is at %v facing %v", k, c, is.pos[tri[c]], is.normal[tri[c]])
			}
		}
	}
}

func TestDeleteAndAttributes(t *testing.T) {
	b := post(t)
	r := apply(t, b, Options{On: Face, Formulas: []string{"delete = y > 1.9"}})
	if r.TrianglesOut >= r.Triangles || r.BoundsMax[1] != 2 {
		t.Fatalf("%+v", r)
	}
	if s := world(t, b, 1); len(s.pos) >= r.Vertices {
		t.Fatal("no vertex went")
	}
	apply(t, b, Options{Formulas: []string{"_WIND = h", "u2 = u*2", "v2 = v"}, Part: "pa*"})
	if _, ok := b.Drawables[0].Parts[0].Mesh.Custom["_WIND"]; ok {
		t.Fatal("-part let the other material change")
	}
	m := b.Drawables[0].Parts[1].Mesh
	if a := m.Custom["_WIND"]; a.Components != 1 || len(a.Data) != len(m.Positions) || m.UV2s[3].X != 2*m.UVs[3].X {
		t.Fatalf("attributes %+v", a)
	}
	r = apply(t, b, Options{Formulas: []string{"r = _WIND"}, Part: "paint"})
	if r.Formulas[0].Max != 1 {
		t.Fatalf("%+v", r.Formulas[0])
	}
	if _, err := Apply(b, Options{Formulas: []string{"delete = 1"}}); err == nil {
		t.Fatal("deleting everything passed")
	}
}

func TestDistance(t *testing.T) {
	b, to := post(t), post(t)
	r := apply(t, b, Options{Formulas: []string{"x = x + 2"}})
	r = apply(t, b, Options{To: to, Formulas: []string{"r = dist < 1.5", "x = tx", "y = ty", "z = tz"}})
	if math.Abs(r.BoundsMax[0]-3.5) > 1e-6 {
		t.Fatalf("%+v", r)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		opts Options
		rig  bool
		want []string
	}{
		{Options{Formulas: []string{"y = y + foo*2"}}, false, []string{"column 9", `unknown name "foo"`, "\n          ^", "names: x, y, z"}},
		{Options{Formulas: []string{"y = y + nise(x,y,z)"}}, false, []string{"column 9", `did you mean "noise"`, "functions: sin"}},
		{Options{Formulas: []string{"y = smoothstep(1, x)"}}, false, []string{"expects 3"}},
		{Options{Formulas: []string{"y + 1"}}, false, []string{"write what it sets"}},
		{Options{Formulas: []string{"yy = 1"}}, false, []string{`cannot set "yy"`, "a formula sets: x, y, z"}},
		{Options{Formulas: []string{"y = 1", "x, y = 2"}}, false, []string{"column 4", "already set"}},
		{Options{Formulas: []string{"y = dist"}}, false, []string{"column 5", "-to <model>"}},
		{Options{Formulas: []string{"y = y + face"}}, false, []string{"column 9", "-on corner or -on face"}},
		{Options{Formulas: []string{"y = sqrt(cx - x)"}}, false, []string{"NaN", "post"}},
		{Options{Formulas: []string{"let x = 1", "y = x"}}, false, []string{"already means"}},
		{Options{Formulas: []string{"y = y"}, Where: "y = 1"}, false, []string{"write =="}},
		{Options{Formulas: []string{"y = y"}, Part: "steel"}, false, []string{"matches no part", "paint", "wood"}},
		{Options{Formulas: []string{"weight:Arm = 1"}}, false, []string{"no skin", "kiln help rig"}},
		{Options{Formulas: []string{"weight:Arm = 1"}}, true, []string{`no joint "Arm"`, "joints: Low, Upper.Arm"}},
		{Options{Formulas: []string{"r = w_Lo"}}, true, []string{`did you mean "w_Low"`, "joint weights: w_Low, w_Upper_Arm"}},
		{Options{Formulas: []string{"nx, ny, nz = 0"}}, false, []string{"no length"}},
	} {
		b := post(t)
		if tc.rig {
			skinned(b)
		}
		was := clone(b.Drawables[0].Parts[0].Mesh)
		_, err := Apply(b, tc.opts)
		if err == nil {
			t.Errorf("%q passed", tc.opts.Formulas)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q: error lacks %q:\n%v", tc.opts.Formulas, want, err)
			}
		}
		for v, p := range b.Drawables[0].Parts[0].Mesh.Positions {
			if p != was.Positions[v] {
				t.Errorf("%q changed the model before it failed", tc.opts.Formulas)
				break
			}
		}
	}
}
