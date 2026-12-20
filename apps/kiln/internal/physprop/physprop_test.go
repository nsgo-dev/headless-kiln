package physprop

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// tprim is one test primitive: corners and outward counter-clockwise triangles, with a material index or -1.
type tprim struct {
	pos      [][3]float32
	idx      []uint32
	material int
}

// tnode is one test node; rot is x, y, z, w and zero for none.
type tnode struct {
	name     string
	mesh     int
	children []int
	t        [3]float64
	rot      [4]float64
}

// boxPrim is the box from lo to hi, wound outward.
func boxPrim(lo, hi [3]float32, material int) tprim {
	p := tprim{material: material}
	for k := range 2 {
		for j := range 2 {
			for i := range 2 {
				p.pos = append(p.pos, [3]float32{[]float32{lo[0], hi[0]}[i], []float32{lo[1], hi[1]}[j], []float32{lo[2], hi[2]}[k]})
			}
		}
	}
	for _, q := range [][4]uint32{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}} {
		p.idx = append(p.idx, q[0], q[1], q[2], q[0], q[2], q[3])
	}
	return p
}

// prismPrim is a regular n-gon prism of circumradius r around the Y axis from y0 to y1, centred on x, z, with cap centres so it closes.
func prismPrim(n int, r, x, z, y0, y1 float64) tprim {
	p := tprim{material: -1}
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		px, pz := float32(x+r*math.Cos(a)), float32(z+r*math.Sin(a))
		p.pos = append(p.pos, [3]float32{px, float32(y0), pz}, [3]float32{px, float32(y1), pz})
	}
	bot, top := uint32(2*n), uint32(2*n+1)
	p.pos = append(p.pos, [3]float32{float32(x), float32(y0), float32(z)}, [3]float32{float32(x), float32(y1), float32(z)})
	for i := range n {
		b0, t0 := uint32(2*i), uint32(2*i+1)
		b1, t1 := uint32(2*((i+1)%n)), uint32(2*((i+1)%n)+1)
		// Angles run from +X toward +Z, clockwise seen from above, so the outward side runs b0, t0, t1.
		p.idx = append(p.idx, b0, t0, t1, b0, t1, b1, top, t1, t0, bot, b0, b1)
	}
	return p
}

// writeTestGLB writes a binary glTF of nodes over meshes of primitives, with materials tagged with the given surfaces.
func writeTestGLB(t *testing.T, path string, nodes []tnode, meshes [][]tprim, surfaces []string) {
	t.Helper()
	var bin bytes.Buffer
	var views, accessors, jmeshes []map[string]any
	for _, m := range meshes {
		var prims []map[string]any
		for _, p := range m {
			lo, hi := [3]float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}, [3]float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
			off := bin.Len()
			for _, v := range p.pos {
				for i := range 3 {
					lo[i], hi[i] = min(lo[i], v[i]), max(hi[i], v[i])
				}
				_ = binary.Write(&bin, binary.LittleEndian, v)
			}
			views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 12 * len(p.pos)})
			accessors = append(accessors, map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(p.pos), "type": "VEC3", "min": lo, "max": hi})
			off = bin.Len()
			_ = binary.Write(&bin, binary.LittleEndian, p.idx)
			views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(p.idx)})
			accessors = append(accessors, map[string]any{"bufferView": len(views) - 1, "componentType": 5125, "count": len(p.idx), "type": "SCALAR"})
			prim := map[string]any{"attributes": map[string]int{"POSITION": len(accessors) - 2}, "indices": len(accessors) - 1}
			if p.material >= 0 {
				prim["material"] = p.material
			}
			prims = append(prims, prim)
		}
		jmeshes = append(jmeshes, map[string]any{"primitives": prims})
	}
	var jnodes []map[string]any
	child := map[int]bool{}
	for _, n := range nodes {
		jn := map[string]any{"name": n.name, "translation": n.t}
		if n.mesh >= 0 {
			jn["mesh"] = n.mesh
		}
		if n.rot != [4]float64{} {
			jn["rotation"] = n.rot
		}
		if len(n.children) > 0 {
			jn["children"] = n.children
			for _, c := range n.children {
				child[c] = true
			}
		}
		jnodes = append(jnodes, jn)
	}
	var roots []int
	for i := range nodes {
		if !child[i] {
			roots = append(roots, i)
		}
	}
	var mats []map[string]any
	for _, s := range surfaces {
		mats = append(mats, map[string]any{"name": s, "extras": map[string]string{"kiln_surface": s}})
	}
	doc := map[string]any{
		"asset": map[string]string{"version": "2.0"}, "scene": 0, "scenes": []map[string]any{{"nodes": roots}},
		"nodes": jnodes, "meshes": jmeshes, "accessors": accessors, "bufferViews": views,
		"buffers": []map[string]int{{"byteLength": bin.Len()}},
	}
	if len(mats) > 0 {
		doc["materials"] = mats
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	glb, err := packGLB(mustRaw(t, raw), bin.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustRaw(t *testing.T, raw []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func relErr(got, want float64) float64 {
	if want == 0 {
		return math.Abs(got)
	}
	return math.Abs(got-want) / math.Abs(want)
}

// tensor rebuilds a body's inertia tensor in node space from its principal moments and orientation.
func tensor(b Body) [3][3]float64 {
	r := quatMat(b.InertiaOrientation)
	d := [3][3]float64{{b.InertiaDiagonal[0], 0, 0}, {0, b.InertiaDiagonal[1], 0}, {0, 0, b.InertiaDiagonal[2]}}
	return mulMat(mulMat(r, d), transpose(r))
}

// checkTensor compares the tensors within tol of the largest moment.
func checkTensor(t *testing.T, name string, got, want [3][3]float64, tol float64) {
	t.Helper()
	scale := 0.0
	for i := range 3 {
		scale = max(scale, math.Abs(want[i][i]))
	}
	for i := range 3 {
		for j := range 3 {
			if math.Abs(got[i][j]-want[i][j]) > tol*scale {
				t.Errorf("%s inertia[%d][%d] = %.12g, want %.12g", name, i, j, got[i][j], want[i][j])
			}
		}
	}
}

func analyze(t *testing.T, path string, opts Options) *Analysis {
	t.Helper()
	doc, err := gltf.LoadFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	an, err := Analyze(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	return an
}

func TestMassBox(t *testing.T) {
	in := filepath.Join(t.TempDir(), "box.glb")
	writeTestGLB(t, in, []tnode{{name: "Box", mesh: 0, t: [3]float64{1, 2, 3}}}, [][]tprim{{boxPrim([3]float32{-0.5, -1, -0.125}, [3]float32{0.5, 1, 0.125}, -1)}}, nil)
	an := analyze(t, in, Options{Density: 600})
	if len(an.Bodies) != 1 {
		t.Fatalf("bodies = %+v", an.Bodies)
	}
	b := an.Bodies[0]
	a, h, d := 1.0, 2.0, 0.25
	m := 600 * a * h * d
	if relErr(b.Mass, m) > 1e-6 || relErr(b.Volume, a*h*d) > 1e-6 || b.Source != "mesh" {
		t.Errorf("mass %v volume %v source %s, want %v %v mesh", b.Mass, b.Volume, b.Source, m, a*h*d)
	}
	want := [3]float64{m / 12 * (h*h + d*d), m / 12 * (a*a + d*d), m / 12 * (a*a + h*h)}
	for i := range 3 {
		if relErr(b.InertiaDiagonal[i], want[i]) > 1e-6 {
			t.Errorf("inertia %v, want %v", b.InertiaDiagonal, want)
		}
	}
	if b.InertiaOrientation != [4]float64{0, 0, 0, 1} || b.CenterOfMass != [3]float64{} || b.WorldCenterOfMass != [3]float64{1, 2, 3} {
		t.Errorf("orientation %v, centre %v, world centre %v", b.InertiaOrientation, b.CenterOfMass, b.WorldCenterOfMass)
	}
}

func TestMassCylinder(t *testing.T) {
	in := filepath.Join(t.TempDir(), "barrel.glb")
	const n, r, x, z, y0, y1 = 48, 0.5, 0.25, -0.75, 0.0, 1.25
	writeTestGLB(t, in, []tnode{{name: "Barrel", mesh: 0}}, [][]tprim{{prismPrim(n, r, x, z, y0, y1)}}, nil)
	an := analyze(t, in, Options{})
	b := an.Bodies[0]
	// The faceted barrel is a regular 48-gon prism: area A = n r² sin θ / 2 and polar moment J = n r⁴ sin θ (2 + cos θ) / 12 with θ = 2π/n, the in-plane moments J/2 each.
	th := 2 * math.Pi / n
	h := y1 - y0
	area := n * r * r * math.Sin(th) / 2
	polar := n * math.Pow(r, 4) * math.Sin(th) * (2 + math.Cos(th)) / 12
	rho := float64(DefaultDensity)
	m := rho * area * h
	axial := rho * h * polar
	across := rho * (h*polar/2 + area*h*h*h/12)
	if relErr(b.Mass, m) > 1e-6 {
		t.Errorf("mass %v, want %v", b.Mass, m)
	}
	for i, w := range []float64{x, (y0 + y1) / 2, z} {
		if math.Abs(b.WorldCenterOfMass[i]-w) > 1e-6 {
			t.Errorf("centre %v, want %v, %v, %v", b.WorldCenterOfMass, x, (y0+y1)/2, z)
		}
	}
	checkTensor(t, "barrel", tensor(b), [3][3]float64{{across, 0, 0}, {0, axial, 0}, {0, 0, across}}, 1e-6)
	// A true cylinder of the same radius differs by the facets alone.
	if cyl := math.Pi * r * r * h * rho; relErr(b.Mass, cyl) > 0.01 {
		t.Errorf("mass %v strays from the cylinder's %v", b.Mass, cyl)
	}
}

func TestMassCompositeOffCentre(t *testing.T) {
	in := filepath.Join(t.TempDir(), "crate.glb")
	// A wooden cube with a steel block bolted to one side, the node turned 90 degrees about Y and moved: its moments in node space are the local ones.
	s := math.Sqrt(0.5)
	writeTestGLB(t, in, []tnode{{name: "Crate", mesh: 0, t: [3]float64{2, 0, -1}, rot: [4]float64{0, s, 0, s}}}, [][]tprim{{
		boxPrim([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, 0),
		boxPrim([3]float32{1, 0, 0}, [3]float32{1.5, 0.5, 0.5}, 1),
	}}, []string{"wood", "metal"})
	an := analyze(t, in, Options{})
	b := an.Bodies[0]
	type cuboid struct {
		rho    float64
		lo, hi [3]float64
	}
	parts := []cuboid{{700, [3]float64{0, 0, 0}, [3]float64{1, 1, 1}}, {7850, [3]float64{1, 0, 0}, [3]float64{1.5, 0.5, 0.5}}}
	var m float64
	var first [3]float64
	for _, p := range parts {
		v := (p.hi[0] - p.lo[0]) * (p.hi[1] - p.lo[1]) * (p.hi[2] - p.lo[2])
		m += p.rho * v
		for i := range 3 {
			first[i] += p.rho * v * (p.lo[i] + p.hi[i]) / 2
		}
	}
	com := [3]float64{first[0] / m, first[1] / m, first[2] / m}
	// Each cuboid's own tensor about its centre, moved to the shared centre of mass by the parallel axis theorem.
	var want [3][3]float64
	for _, p := range parts {
		var dim, c [3]float64
		for i := range 3 {
			dim[i], c[i] = p.hi[i]-p.lo[i], (p.lo[i]+p.hi[i])/2-com[i]
		}
		pm := p.rho * dim[0] * dim[1] * dim[2]
		for i := range 3 {
			j, k := (i+1)%3, (i+2)%3
			want[i][i] += pm/12*(dim[j]*dim[j]+dim[k]*dim[k]) + pm*(c[j]*c[j]+c[k]*c[k])
			for jj := range 3 {
				if jj != i {
					want[i][jj] -= pm * c[i] * c[jj]
				}
			}
		}
	}
	if relErr(b.Mass, m) > 1e-6 || !slices.Equal(b.Surfaces, []string{"metal", "wood"}) {
		t.Errorf("mass %v surfaces %v, want %v metal and wood", b.Mass, b.Surfaces, m)
	}
	for i := range 3 {
		if math.Abs(b.CenterOfMass[i]-com[i]) > 1e-6*math.Abs(com[0]) {
			t.Errorf("node-space centre %v, want %v", b.CenterOfMass, com)
		}
	}
	// World centre: turned 90 degrees about Y (x, z -> z, -x) and moved.
	wc := [3]float64{com[2] + 2, com[1], -com[0] - 1}
	for i := range 3 {
		if math.Abs(b.WorldCenterOfMass[i]-wc[i]) > 1e-6 {
			t.Errorf("world centre %v, want %v", b.WorldCenterOfMass, wc)
		}
	}
	checkTensor(t, "composite", tensor(b), want, 1e-6)
	if b.InertiaOrientation == [4]float64{0, 0, 0, 1} {
		t.Errorf("an off-centre composite has turned principal axes, got the identity")
	}
}

func TestMassOpenMeshFallsBackToHull(t *testing.T) {
	in := filepath.Join(t.TempDir(), "open.glb")
	p := boxPrim([3]float32{0, 0, 0}, [3]float32{1, 1, 1}, -1)
	p.idx = p.idx[:30] // the +Z face missing
	writeTestGLB(t, in, []tnode{{name: "Open", mesh: 0}}, [][]tprim{{p}}, nil)
	an := analyze(t, in, Options{Masses: []MassRule{{Glob: "Op*", Mass: 5}}})
	b := an.Bodies[0]
	if b.Source != "hull" || relErr(b.Mass, 5) > 1e-9 || relErr(b.Volume, 1) > 1e-6 || len(an.Warnings) != 1 {
		t.Errorf("body %+v warnings %v, want a 5 kg unit-cube hull", b, an.Warnings)
	}
	if relErr(b.InertiaDiagonal[0], 5.0/6) > 1e-6 {
		t.Errorf("inertia %v, want 5/6 about each axis", b.InertiaDiagonal)
	}
}

// doorModel is a 0.9 m by 2 m door hung in a frame, with a handle near its +X edge on its +Z face.
func doorModel(t *testing.T, path string, handle bool) {
	door := []tprim{boxPrim([3]float32{0, 0, -0.025}, [3]float32{0.9, 2, 0.025}, 0)}
	if handle {
		door = append(door, boxPrim([3]float32{0.75, 0.95, 0.025}, [3]float32{0.85, 1.0, 0.1}, 1))
	}
	frame := []tprim{
		boxPrim([3]float32{-0.1, 0, -0.05}, [3]float32{0, 2.1, 0.05}, 0),
		boxPrim([3]float32{0.9, 0, -0.05}, [3]float32{1.0, 2.1, 0.05}, 0),
		boxPrim([3]float32{0, 2, -0.05}, [3]float32{0.9, 2.1, 0.05}, 0),
	}
	writeTestGLB(t, path, []tnode{{name: "House", mesh: -1, children: []int{1, 2}}, {name: "Frame", mesh: 0}, {name: "Door", mesh: 1}}, [][]tprim{frame, door}, []string{"wood", "metal"})
}

func TestAutoHingeDoor(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "door.glb")
	doorModel(t, in, true)
	spec, err := ParseJointFlag("hinge:Door,to=Frame,axis=auto,limits=0,110,spring=20,2")
	if err != nil {
		t.Fatal(err)
	}
	an := analyze(t, in, Options{Joints: []JointSpec{spec}})
	if len(an.Bodies) != 1 || an.Bodies[0].Node != "Door" || len(an.Statics) != 1 || an.Statics[0].Node != "Frame" {
		t.Fatalf("bodies %+v statics %+v: want the door moving and the frame static", an.Bodies, an.Statics)
	}
	j := an.Joints[0]
	// The handle is at +X, so the hinge is the X = 0 edge; the free edge swinging toward +Z turns about -Y.
	if j.AxisFrom != "auto:door" || j.Confidence != "high" || j.Axis != [3]float64{0, -1, 0} || j.Pivot[0] != 0 || j.Pivot[1] != 1 {
		t.Errorf("joint %+v, want a door hinge about -Y on the X = 0 edge at mid-height", j)
	}
	if j.Name != "Door_hinge" || j.To != "Frame" {
		t.Errorf("joint %s to %s", j.Name, j.To)
	}

	in2 := filepath.Join(dir, "plain.glb")
	doorModel(t, in2, false)
	spec.Spring = nil
	an = analyze(t, in2, Options{Joints: []JointSpec{spec}})
	if j := an.Joints[0]; j.Confidence != "low" || j.Pivot[0] != 0 {
		t.Errorf("a door with no handle: %+v, want the X = 0 edge at low confidence", j)
	}
}

func TestAutoHingeLidAndSign(t *testing.T) {
	in := filepath.Join(t.TempDir(), "props.glb")
	writeTestGLB(t, in, []tnode{{name: "Lid", mesh: 0}, {name: "Sign", mesh: 1}}, [][]tprim{
		{boxPrim([3]float32{-0.5, 0.6, -0.3}, [3]float32{0.5, 0.65, 0.3}, -1)},
		{boxPrim([3]float32{2, 1, -0.02}, [3]float32{3, 1.5, 0.02}, -1)},
	}, nil)
	an := analyze(t, in, Options{Joints: []JointSpec{{Type: Hinge, Node: "Lid", Axis: Vec{Auto: true}}, {Type: Hinge, Node: "Sign", Axis: Vec{Auto: true}}}})
	lid, sign := an.Joints[0], an.Joints[1]
	// The lid hinges on its back (-Z) edge and lifts its front: about -X.
	if lid.AxisFrom != "auto:lid" || lid.Axis != [3]float64{-1, 0, 0} || lid.Pivot[2] != -0.3 {
		t.Errorf("lid %+v", lid)
	}
	// The sign hangs from its top edge and swings its bottom toward +Z: about -X.
	if sign.AxisFrom != "auto:sign" || sign.Axis != [3]float64{-1, 0, 0} || sign.Pivot[1] != 1.5 {
		t.Errorf("sign %+v", sign)
	}
}

func TestParseJoints(t *testing.T) {
	s, err := ParseJointFlag("slider:Drawer*,to=Desk,axis=0,0,2,limits=0,0.4,motor=0.2,50")
	if err != nil {
		t.Fatal(err)
	}
	if s.Type != Slider || s.Node != "Drawer*" || s.To != "Desk" || *s.Axis.V != [3]float64{0, 0, 2} || *s.Limits != [2]float64{0, 0.4} || *s.Motor != (Motor{Velocity: 0.2, MaxForce: 50}) {
		t.Errorf("spec %+v", s)
	}
	for _, bad := range []string{"hinge", "hinge:", "spin:Door", "fixed:Door,axis=0,1,0", "slider:Drawer,axis=auto", "hinge:Door,limits=10,0", "hinge:Door,motor=1,5,spring=3,1", "hinge:Door,colour=red", "hinge:Door,axis=0,0,0", "hinge:Door,limits=0,90,limits=0,10", "hinge:Door,5"} {
		if _, err := ParseJointFlag(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	specs, err := ParseJointsFile([]byte("joints:\n  - {type: hinge, node: Lid, to: Chest, axis: auto, limits: [0, 100]}\n  - {type: fixed, node: Plank}\n"))
	if err != nil || len(specs) != 2 || !specs[0].Axis.Auto || specs[1].Type != Fixed {
		t.Errorf("file specs %+v, %v", specs, err)
	}
	if _, err := ParseJointsFile([]byte("joints:\n  - {type: hinge, node: Lid, hinge: 1}\n")); err == nil {
		t.Error("an unknown key: want an error")
	}
}

// writeDoor runs Write on the door model with every engine, into dir.
func writeDoor(t *testing.T, dir string) Report {
	t.Helper()
	in := filepath.Join(dir, "door.glb")
	doorModel(t, in, true)
	opts := Options{Engines: Engines, Joints: []JointSpec{
		{Type: Hinge, Node: "Door", To: "Frame", Axis: Vec{Auto: true}, Limits: &[2]float64{0, 110}, Motor: &Motor{Velocity: 45, MaxForce: 30}},
	}}
	rep, err := Write(in, filepath.Join(dir, "out", "door.glb"), opts)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestWriteKHRPhysics(t *testing.T) {
	dir := t.TempDir()
	rep := writeDoor(t, dir)
	glb, err := os.ReadFile(rep.Output)
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := splitGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	var used, required []string
	_ = json.Unmarshal(doc["extensionsUsed"], &used)
	_ = json.Unmarshal(doc["extensionsRequired"], &required)
	if !slices.Contains(used, Extension) || slices.Contains(required, Extension) {
		t.Errorf("extensionsUsed %v, extensionsRequired %v", used, required)
	}
	var nodes []struct {
		Name       string `json:"name"`
		Extensions map[string]struct {
			Motion *struct {
				Mass               *float64  `json:"mass"`
				CenterOfMass       []float64 `json:"centerOfMass"`
				InertiaDiagonal    []float64 `json:"inertiaDiagonal"`
				InertiaOrientation []float64 `json:"inertiaOrientation"`
			} `json:"motion"`
			Collider *struct {
				Geometry        map[string]json.RawMessage `json:"geometry"`
				PhysicsMaterial *int                       `json:"physicsMaterial"`
			} `json:"collider"`
			Joint *struct {
				ConnectedNode *int `json:"connectedNode"`
				Joint         *int `json:"joint"`
			} `json:"joint"`
		} `json:"extensions"`
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	var root struct {
		KHR struct {
			PhysicsMaterials []map[string]any `json:"physicsMaterials"`
			PhysicsJoints    []struct {
				Limits []map[string]json.RawMessage `json:"limits"`
				Drives []map[string]json.RawMessage `json:"drives"`
			} `json:"physicsJoints"`
		} `json:"KHR_physics_rigid_bodies"`
	}
	if err := json.Unmarshal(doc["extensions"], &root); err != nil {
		t.Fatal(err)
	}
	// The schema's required fields and ranges (node.KHR_physics_rigid_bodies.*.schema.json and glTF.KHR_physics_rigid_bodies.*.schema.json).
	var motions, colliders, joints int
	for i, n := range nodes {
		e, ok := n.Extensions[Extension]
		if !ok {
			continue
		}
		if m := e.Motion; m != nil {
			motions++
			if m.Mass == nil || *m.Mass <= 0 || len(m.CenterOfMass) != 3 || len(m.InertiaDiagonal) != 3 || len(m.InertiaOrientation) != 4 {
				t.Errorf("node %d motion %+v", i, m)
			}
			for _, d := range m.InertiaDiagonal {
				if d <= 0 {
					t.Errorf("node %d inertia %v must be > 0", i, m.InertiaDiagonal)
				}
			}
			q := m.InertiaOrientation
			if math.Abs(q[0]*q[0]+q[1]*q[1]+q[2]*q[2]+q[3]*q[3]-1) > 1e-6 {
				t.Errorf("node %d inertia orientation %v is not a unit quaternion", i, q)
			}
		}
		if c := e.Collider; c != nil {
			colliders++
			_, hasShape := c.Geometry["shape"]
			raw, hasNode := c.Geometry["node"]
			var gn int
			if hasShape == hasNode || json.Unmarshal(raw, &gn) != nil || gn < 0 || gn >= len(nodes) {
				t.Errorf("node %d collider geometry %s: want exactly one of shape and node, a node index", i, raw)
			}
			if c.PhysicsMaterial != nil && *c.PhysicsMaterial >= len(root.KHR.PhysicsMaterials) {
				t.Errorf("node %d physicsMaterial %d out of range", i, *c.PhysicsMaterial)
			}
		}
		if j := e.Joint; j != nil {
			joints++
			if j.ConnectedNode == nil || j.Joint == nil || *j.ConnectedNode < 0 || *j.ConnectedNode >= len(nodes) || *j.Joint < 0 || *j.Joint >= len(root.KHR.PhysicsJoints) {
				t.Errorf("node %d joint %+v: connectedNode and joint are required indices", i, j)
			}
		}
	}
	if motions != 1 || colliders != 2 || joints != 1 {
		t.Errorf("%d motions, %d colliders, %d joints: want the door moving, both colliding and one hinge", motions, colliders, joints)
	}
	for _, pj := range root.KHR.PhysicsJoints {
		for _, l := range pj.Limits {
			lin, ang := l["linearAxes"], l["angularAxes"]
			if (lin == nil) == (ang == nil) {
				t.Errorf("limit %v: want linearAxes or angularAxes", l)
			}
			var axes []int
			_ = json.Unmarshal(append(lin, ang...), &axes)
			if len(axes) < 1 || len(axes) > 3 || slices.ContainsFunc(axes, func(a int) bool { return a < 0 || a > 2 }) {
				t.Errorf("limit %v: axes must be 1 to 3 of 0, 1 and 2", l)
			}
		}
		if len(pj.Drives) != 1 {
			t.Fatalf("drives %v, want the motor", pj.Drives)
		}
		for _, k := range []string{"type", "mode", "axis"} {
			if _, ok := pj.Drives[0][k]; !ok {
				t.Errorf("drive %v lacks %s", pj.Drives[0], k)
			}
		}
	}

	// NSGo Game's loader still opens the model, and the joint's two frames sit at the pivot with X along the axis.
	gd, err := gltf.LoadFS(os.DirFS(filepath.Dir(rep.Output)), filepath.Base(rep.Output))
	if err != nil {
		t.Fatal(err)
	}
	j := rep.Joints[0]
	for _, name := range []string{"Door_hinge_frame", "Door_hinge_attach"} {
		i := slices.IndexFunc(gd.Nodes, func(n gltf.Node) bool { return n.Name == name })
		if i < 0 {
			t.Fatalf("no node %s", name)
		}
		w := nodeWorld(gd.Nodes[i])
		x := [3]float64{w[0], w[1], w[2]}
		for k := range 3 {
			if math.Abs(w[12+k]-j.Pivot[k]) > 1e-5 || math.Abs(x[k]-j.Axis[k]) > 1e-5 {
				t.Errorf("%s at %v along %v, want %v along %v", name, w[12:15], x, j.Pivot, j.Axis)
			}
		}
	}
	if gd.Nodes[slices.IndexFunc(gd.Nodes, func(n gltf.Node) bool { return n.Name == "Door_hinge_frame" })].Parent != 1 {
		t.Error("the joint frame belongs under Frame")
	}
	if _, err := Write(rep.Output, filepath.Join(dir, "again.glb"), Options{}); err == nil || !strings.Contains(err.Error(), Extension) {
		t.Errorf("a second run on the output: %v, want a refusal", err)
	}
}

func TestEngineFiles(t *testing.T) {
	dir := t.TempDir()
	rep := writeDoor(t, dir)
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "out", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	scs := map[string]Sidecar{}
	for _, e := range append([]string{""}, Engines...) {
		if e == "nsgo" {
			// NSGo Game takes a prefab, not a sidecar.
			continue
		}
		name := "door.physprop." + e + ".json"
		if e == "" {
			name = "door.physprop.json"
		}
		var sc Sidecar
		if err := json.Unmarshal(read(name), &sc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if sc.Version != SidecarVersion || len(sc.Bodies) != 1 || len(sc.Joints) != 1 || len(sc.Statics) != 1 || sc.Bodies[0].Colliders[0] != "Door" {
			t.Errorf("%s: %+v", name, sc)
		}
		scs[e] = sc
	}
	g, u, ue := scs[""].Joints[0], scs["unity"].Joints[0], scs["unreal"].Joints[0]
	// Unity mirrors X, turning the hinge's axis over; Unreal swaps Y and Z in centimetres.
	if u.Pivot != [3]float64{-g.Pivot[0], g.Pivot[1], g.Pivot[2]} || u.Axis != [3]float64{g.Axis[0], -g.Axis[1], -g.Axis[2]} {
		t.Errorf("unity joint %+v from %+v", u, g)
	}
	near := func(a, b [3]float64) bool {
		return math.Abs(a[0]-b[0]) < 1e-9 && math.Abs(a[1]-b[1]) < 1e-9 && math.Abs(a[2]-b[2]) < 1e-9
	}
	if !near(ue.Pivot, [3]float64{100 * g.Pivot[0], 100 * g.Pivot[2], 100 * g.Pivot[1]}) || ue.Center != 55 || ue.Half != 55 {
		t.Errorf("unreal joint %+v from %+v", ue, g)
	}
	if b := scs["unreal"].Bodies[0]; relErr(b.InertiaDiagonal[0], 1e4*scs[""].Bodies[0].InertiaDiagonal[0]) > 1e-9 {
		t.Errorf("unreal inertia %v, want kg·cm²", b.InertiaDiagonal)
	}

	cs := string(read("KilnPhysPropImporter.cs"))
	py := string(read("door_physprop_unreal.py"))
	if strings.Count(cs, "{") != strings.Count(cs, "}") || !strings.Contains(cs, "HingeJoint") || !strings.Contains(cs, "inertiaTensorRotation") {
		t.Error("the Unity script is unbalanced or lacks its components")
	}
	if strings.Count(py, "(") != strings.Count(py, ")") || !strings.Contains(py, `"door.physprop.unreal.json"`) || !strings.Contains(py, "PhysicsConstraintActor") {
		t.Error("the Unreal script is unbalanced or lacks its sidecar")
	}

	// The Godot scene: every section header parses, the bodies follow the imported nodes and the hinge holds the door.
	tscn := string(read("door.physprop.tscn"))
	types := map[string]int{}
	for _, line := range strings.Split(tscn, "\n") {
		if !strings.HasPrefix(line, "[") {
			if line != "" && !strings.Contains(line, " = ") {
				t.Errorf("tscn line %q is not key = value", line)
			}
			continue
		}
		if !strings.HasSuffix(line, "]") {
			t.Errorf("tscn header %q", line)
		}
		if _, rest, ok := strings.Cut(line, "type=\""); ok {
			typ, _, _ := strings.Cut(rest, "\"")
			types[typ]++
		}
	}
	if types["RigidBody3D"] != 1 || types["HingeJoint3D"] != 1 || types["ConvexPolygonShape3D"] != 1 || types["RemoteTransform3D"] != 1 {
		t.Errorf("tscn node types %v", types)
	}
	for _, want := range []string{`path="door.glb"`, `remote_path = NodePath("../../Model/House/Door")`, `node_a = NodePath("../Door_body")`, "angular_limit/upper = 1.919862", "motor/enable = true"} {
		if !strings.Contains(tscn, want) {
			t.Errorf("tscn lacks %s:\n%s", want, tscn)
		}
	}
	if strings.Contains(tscn, "node_b") {
		t.Error("a static frame is the world to Godot: no node_b")
	}
	if len(rep.Written) != 10 {
		t.Errorf("written %v", rep.Written)
	}
}

func TestWriteDeterministic(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	ra, rb := writeDoor(t, a), writeDoor(t, b)
	if len(ra.Written) != len(rb.Written) {
		t.Fatalf("%d and %d files", len(ra.Written), len(rb.Written))
	}
	for i := range ra.Written {
		da, err := os.ReadFile(ra.Written[i])
		if err != nil {
			t.Fatal(err)
		}
		db, err := os.ReadFile(rb.Written[i])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(da, db) {
			t.Errorf("%s differs between runs", filepath.Base(ra.Written[i]))
		}
	}
}

func TestSliderAndFixedDescriptions(t *testing.T) {
	slider := jointDescription(Joint{Type: Slider, Limits: &[2]float64{0, 0.4}, Spring: &Spring{Stiffness: 100, Damping: 5}})
	if len(slider.Limits) != 3 || slider.Limits[2].LinearAxes[0] != 0 || *slider.Limits[2].Max != 0.4 || len(slider.Drives) != 1 || slider.Drives[0].Type != "linear" || slider.Drives[0].Stiffness != 100 {
		t.Errorf("slider %+v", slider)
	}
	fixed := jointDescription(Joint{Type: Fixed})
	if len(fixed.Limits) != 2 || len(fixed.Limits[0].LinearAxes) != 3 || len(fixed.Limits[1].AngularAxes) != 3 || fixed.Drives != nil {
		t.Errorf("fixed %+v", fixed)
	}
	hinge := jointDescription(Joint{Type: Hinge, Motor: &Motor{Velocity: 90, MaxForce: 10}})
	if d := hinge.Drives[0]; d.Type != "angular" || math.Abs(*d.VelocityTarget-math.Pi/2) > 1e-9 || d.Damping != 10 || len(hinge.Limits) != 2 {
		t.Errorf("hinge %+v", hinge)
	}
}
