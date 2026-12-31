package meshnodes

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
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

// post is a 1 x 2 x 1 m box standing on the ground at a node twice as large as its mesh, 3 m along X, its upper half in a second material; rigged gives it a joint per half and a morph target that lifts its top.
func post(t *testing.T, rigged bool) *scenemodel.Built {
	t.Helper()
	m := box(0.5, 1, 0.5, 2, 4, 2)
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
	root, node := scene3d.NewNode("root"), scene3d.NewNode("post")
	node.SetPosition(math3d.Vec3{X: 3})
	node.SetScale(math3d.Vec3{X: 2, Y: 2, Z: 2})
	root.AddChild(node)
	parts := []scenemodel.Part{{Mesh: low}, {Mesh: high, MeshID: 1, MaterialID: 1}}
	for i, name := range []string{"wood", "paint"} {
		parts[i].Material = scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 0.5, Y: 0.4, Z: 0.3, W: 1}, Roughness: 0.9}
	}
	d := &scenemodel.Drawable{Node: node, Object: "post", Parts: parts}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Meshes: 2, Materials: 2}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"post": node}
	if !rigged {
		return b
	}
	lower, upper := scene3d.NewNode("Lower"), scene3d.NewNode("Upper")
	node.AddChild(lower)
	lower.AddChild(upper)
	upper.SetPosition(math3d.Vec3{Y: 0.5})
	d.Skin = &scenemodel.Skin{Joints: []*scene3d.Node{lower, upper}}
	for _, j := range d.Skin.Joints {
		inv, _ := j.WorldMatrix().Inverse()
		d.Skin.InverseBind = append(d.Skin.InverseBind, inv.Mul(node.WorldMatrix()))
	}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		p.Skin = &scenemodel.PartSkin{}
		lift := scenemodel.MorphTarget{Name: "lift", Normals: make([]math3d.Vec3, len(p.Mesh.Positions))}
		for _, q := range p.Mesh.Positions {
			p.Skin.Joints = append(p.Skin.Joints, [4]uint16{0, 1})
			p.Skin.Weights = append(p.Skin.Weights, math3d.Vec4{X: 1 - q.Y, Y: q.Y})
			by := float32(0)
			if q.Y > 0.99 {
				by = 0.25
			}
			lift.Positions = append(lift.Positions, math3d.Vec3{Y: by})
		}
		if err := d.SetMorphTargets(pi, []scenemodel.MorphTarget{lift}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

// world returns the rest places in the world of the vertices of part pi of d.
func world(d *scenemodel.Drawable, pi int) []math3d.Vec3 {
	mats := scenecore5.RestVertexMatrices(d, &d.Parts[pi], map[*scenemodel.Skin][]math3d.Mat4{})
	var out []math3d.Vec3
	for v, p := range d.Parts[pi].Mesh.Positions {
		out = append(out, mats(v).TransformPoint(p))
	}
	return out
}

func run(t *testing.T, graph string, b *scenemodel.Built, o Options) (*scenemodel.Built, Report) {
	t.Helper()
	out, rep, err := Run([]byte(graph), b, o)
	if err != nil {
		t.Fatal(err)
	}
	return out, rep
}

// A graph that passes the model on leaves it as it was, down to its vertices.
func TestUntouched(t *testing.T) {
	for _, rigged := range []bool{false, true} {
		b := post(t, rigged)
		was := slices.Clone(b.Drawables[0].Parts)
		_, rep := run(t, "inputs: {model: geometry}\noutput: input.model\n", b, Options{})
		if len(rep.Edited)+len(rep.Added) != 0 || !reflect.DeepEqual(was, b.Drawables[0].Parts) {
			t.Errorf("rigged %v: edited %v, added %v", rigged, rep.Edited, rep.Added)
		}
		for _, n := range rep.Notes {
			t.Errorf("rigged %v: note %+v", rigged, n)
		}
	}
}

// bow moves every vertex along X by its height squared.
const bow = `inputs:
  model: geometry
  by: {type: float, default: 0.5}
nodes:
  place: Position
  height: {type: Separate XYZ, in: place}
  square: {type: Math, operation: MULTIPLY, in: [height.Z, height.Z]}
  far: {type: Math, operation: MULTIPLY, in: [square, input.by]}
  along: {type: Combine XYZ, in: {X: far}}
  moved: {type: Set Position, in: {Geometry: input.model, Offset: along}}
output: moved
`

// An edit lands in the model's own meshes, whatever their node and skeleton do to them, and its materials, weights and morph targets go along.
func TestEditInPlace(t *testing.T) {
	for _, rigged := range []bool{false, true} {
		was, b := post(t, rigged), post(t, rigged)
		_, rep := run(t, bow, b, Options{Set: map[string]string{"by": "1/4"}})
		d := b.Drawables[0]
		if !slices.Equal(rep.Edited, []string{"post"}) || len(b.Drawables) != 1 || len(d.Parts) != 2 {
			t.Fatalf("rigged %v: edited %v, %d drawables, %d parts", rigged, rep.Edited, len(b.Drawables), len(d.Parts))
		}
		for pi := range d.Parts {
			p, old := &d.Parts[pi], &was.Drawables[0].Parts[pi]
			if p.Material.Name != old.Material.Name || p.MaterialID != old.MaterialID {
				t.Errorf("part %d has the material %s", pi, p.Material.Name)
			}
			if len(p.Mesh.Indices) != len(old.Mesh.Indices) {
				t.Fatalf("part %d has %d indices, not %d", pi, len(p.Mesh.Indices), len(old.Mesh.Indices))
			}
			at, from := world(d, pi), world(was.Drawables[0], pi)
			for k, i := range p.Mesh.Indices {
				j := old.Mesh.Indices[k]
				q := from[j]
				want := math3d.Vec3{X: q.X + q.Y*q.Y/4, Y: q.Y, Z: q.Z}
				if at[i].Sub(want).Len() > 1e-4 {
					t.Fatalf("rigged %v part %d corner %d is at %v, not %v", rigged, pi, k, at[i], want)
				}
				if a, b := p.Mesh.UVs[i], old.Mesh.UVs[j]; math.Abs(float64(a.X-b.X))+math.Abs(float64(a.Y-b.Y)) > 1e-5 {
					t.Fatalf("part %d corner %d has the UV %v, not %v", pi, k, a, b)
				}
				if rigged {
					w, ow := weightOf(p, int(i), 1), weightOf(old, int(j), 1)
					if math.Abs(float64(w-ow)) > 1e-3 {
						t.Fatalf("part %d corner %d weighs %v on Upper, not %v", pi, k, w, ow)
					}
				}
			}
			if !rigged {
				continue
			}
			ms := d.MorphTargets(pi)
			if len(ms) != 1 || ms[0].Name != "lift" || len(ms[0].Positions) != len(at) {
				t.Fatalf("part %d: morph targets %v", pi, ms)
			}
			for v, by := range ms[0].Positions {
				// The top goes up by 0.5 m, where the bow is wider: 2.5^2/4 rather than 2^2/4.
				want := math3d.Vec3{}
				if at[v].Y > 1.99 {
					want = math3d.Vec3{X: 0.5625 / 2, Y: 0.25}
				}
				if by.Sub(want).Len() > 1e-3 {
					t.Fatalf("part %d vertex %d at %v moves %v, not %v", pi, v, at[v], by, want)
				}
			}
		}
	}
}

func weightOf(p *scenemodel.Part, v, joint int) float32 {
	w := p.Skin.Weights[v]
	var sum float32
	for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
		if int(p.Skin.Joints[v][k]) == joint {
			sum += x
		}
	}
	return sum
}

// Scattered copies made real and joined to a skinned mesh are part of it: weighted as the skin under them, in the graph's material.
func TestGrown(t *testing.T) {
	b := post(t, true)
	_, rep := run(t, `inputs: {model: geometry}
materials: {horn: '#e0d0a0'}
nodes:
  spots: {type: Distribute Points on Faces, in: {Mesh: input.model, Density: 4}}
  spike: {type: Cone, in: {Vertices: 5, Radius Bottom: 0.05, Depth: 0.2}}
  painted: {type: Set Material, in: {Geometry: spike, Material: horn}}
  put: {type: Instance on Points, in: {Points: spots, Instance: painted, Rotation: spots.Rotation}}
  real: {type: Realize Instances, in: put}
  both: {type: Join Geometry, in: {Geometry: [input.model, real]}}
output: both
`, b, Options{})
	d := b.Drawables[0]
	if len(b.Drawables) != 1 || len(d.Parts) != 3 || d.Parts[2].Material.Name != "horn" {
		t.Fatalf("%d drawables, %d parts, added %v", len(b.Drawables), len(d.Parts), rep.Added)
	}
	p := &d.Parts[2]
	if n := len(p.Mesh.Indices) / 3; n < 50 {
		t.Fatalf("%d triangles of spikes", n)
	}
	at := world(d, 2)
	low, high := false, false
	for v := range at {
		w := weightOf(p, v, 1)
		if math.Abs(float64(w)-float64(at[v].Y)/2) > 0.12 {
			t.Fatalf("a spike at height %v weighs %v on Upper", at[v].Y, w)
		}
		low, high = low || w < 0.3, high || w > 0.7
	}
	if !low || !high {
		t.Error("the spikes do not cover the post")
	}
	for _, ms := range [][]scenemodel.MorphTarget{d.MorphTargets(0), d.MorphTargets(2)} {
		if len(ms) != 1 {
			t.Errorf("%d morph targets", len(ms))
		}
	}
	for _, n := range rep.Notes {
		t.Logf("note %+v", n)
	}
}

// Instances of an object's model become nodes that share its mesh and keep its material.
func TestInstances(t *testing.T) {
	b := post(t, false)
	stone := post(t, false)
	stone.Drawables[0].Parts[0].Material.Metallic = 0.75
	_, rep := run(t, `inputs: {model: geometry}
objects: {stone: stone.glb}
nodes:
  stone: {type: Object Info, in: {Object: stone}}
  row: {type: Mesh Line, in: {Count: 3, Start Location: [0, 1, 0], Offset: [2, 0, 0]}}
  put: {type: Instance on Points, in: {Points: row, Instance: stone.Geometry, Scale: 0.5}}
  both: {type: Join Geometry, in: {Geometry: [input.model, put]}}
output: both
`, b, Options{Name: "row", Model: func(name string) (*scenemodel.Built, error) {
		if name != "stone.glb" {
			t.Errorf("read %s", name)
		}
		return stone, nil
	}})
	if rep.Instances != 3 || len(rep.Edited) != 0 || len(b.Drawables) != 4 {
		t.Fatalf("%d instances, edited %v, %d drawables", rep.Instances, rep.Edited, len(b.Drawables))
	}
	ids := map[uint32]bool{}
	for _, p := range b.Drawables[0].Parts {
		ids[p.MeshID] = true
	}
	for i, d := range b.Drawables[1:] {
		if ids[d.Parts[0].MeshID] || ids[d.Parts[1].MeshID] {
			t.Error("a stone has the ID of one of the model's meshes")
		}
		if !strings.HasPrefix(d.Node.Name, "row") {
			t.Errorf("a node is called %s", d.Node.Name)
		}
		if d.Parts[0].MeshID != b.Drawables[1].Parts[0].MeshID || d.Parts[1].MeshID == d.Parts[0].MeshID {
			t.Error("the instances do not share a mesh")
		}
		if m := d.Parts[0].Material; m.Metallic != 0.75 {
			t.Errorf("the stone's material is %+v", m)
		}
		lo, hi := math3d.AABBEmpty(), 0
		for pi := range d.Parts {
			for _, p := range world(d, pi) {
				lo = lo.ExpandPoint(p)
				hi++
			}
		}
		// The stone stands 3 m along X from its model's origin, Blender's Y is the model's -Z, and half of it is 1 m high.
		if c := lo.Center(); math.Abs(float64(c.X)-(1.5+2*float64(i))) > 1e-3 || math.Abs(float64(c.Z)+1) > 1e-3 || math.Abs(float64(lo.Max.Y)-1) > 1e-3 {
			t.Errorf("stone %d fills %v", i, lo)
		}
	}
}

// A graph without a geometry input makes a model by itself.
func TestAlone(t *testing.T) {
	b, rep := run(t, `inputs: {size: {type: float, default: 1}}
materials: {blue: '#0000ff', red: {color: '#ff0000', metallic: 0.5}, bare: '#ffffff'}
nodes:
  box: {type: Cube, in: {Size: input.size}}
  up: {type: Transform Geometry, in: {Geometry: box, Translation: [0, 0, 1]}}
  red: {type: Set Material, in: {Geometry: up, Material: red}}
  far: {type: Transform Geometry, in: {Geometry: box, Translation: [9, 0, 1]}}
  blue: {type: Set Material, in: {Geometry: far, Material: blue}}
  both: {type: Join Geometry, in: {Geometry: [red, blue]}}
output: both
`, nil, Options{Name: "crate", Set: map[string]string{"size": "2"}})
	if len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != 2 || rep.Triangles != 24 || !slices.Equal(rep.Added, []string{"crate"}) {
		t.Fatalf("%d drawables, %+v", len(b.Drawables), rep)
	}
	d := b.Drawables[0]
	if m := d.Parts[0].Material; d.Parts[0].SourceMaterialName() != "red" || m.BaseColor.X < 0.99 || m.BaseColor.Y != 0 || m.Metallic != 0.5 {
		t.Errorf("the material is %+v", m)
	}
	if m := d.Parts[1].Material; d.Parts[1].SourceMaterialName() != "blue" || m.BaseColor.X != 0 || m.BaseColor.Z < 0.99 {
		t.Errorf("the second material is %+v", m)
	}
	for _, p := range world(d, 0) {
		if math.Abs(math.Abs(float64(p.X))-1) > 1e-5 || math.Abs(math.Abs(float64(p.Y)-1)-1) > 1e-5 {
			t.Fatalf("a corner is at %v", p)
		}
	}
}

func TestRefusals(t *testing.T) {
	for _, c := range []struct {
		graph string
		model bool
		opts  Options
		want  []string
	}{
		{bow, false, Options{}, []string{"name the model"}},
		{"nodes: {box: Cube}\noutput: box\n", true, Options{}, []string{"no geometry input"}},
		{bow, true, Options{Part: "nobody"}, []string{"-part", "nobody"}},
		{bow, true, Options{Set: map[string]string{"bye": "1"}}, []string{"-set bye", `did you mean "by"`}},
		{strings.Replace(bow, "Offset: along", "Offse: along", 1), true, Options{}, []string{"line 10", "Offse", `did you mean "Offset"`}},
		{strings.Replace(bow, "output: moved", "output: move", 1), true, Options{}, []string{"line 11", `did you mean "moved"`}},
		{"inputs: {model: geometry}\nnodes:\n  cut: {type: Delete Geometry, in: input.model}\noutput: cut\n", true, Options{}, []string{"nothing to draw"}},
	} {
		var b *scenemodel.Built
		if c.model {
			b = post(t, false)
		}
		_, _, err := Run([]byte(c.graph), b, c.opts)
		if err == nil {
			t.Errorf("accepted:\n%s", c.graph)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%q does not say %q", err, w)
			}
		}
	}
}
