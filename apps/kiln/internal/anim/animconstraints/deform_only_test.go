package animconstraints

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// dfoBuilder assembles a small GLB from JSON sections and float/byte payloads.
type dfoBuilder struct {
	bin  []byte
	bvs  []map[string]any
	accs []map[string]any
}

func (b *dfoBuilder) Add(raw []byte, compType int, typ string, count int, extra map[string]any) int {
	for len(b.bin)%4 != 0 {
		b.bin = append(b.bin, 0)
	}
	b.bvs = append(b.bvs, map[string]any{"buffer": 0, "byteOffset": len(b.bin), "byteLength": len(raw)})
	b.bin = append(b.bin, raw...)
	acc := map[string]any{"bufferView": len(b.bvs) - 1, "componentType": compType, "count": count, "type": typ}
	for k, v := range extra {
		acc[k] = v
	}
	b.accs = append(b.accs, acc)
	return len(b.accs) - 1
}

func (b *dfoBuilder) floats(vals []float32, typ string, comps int, extra map[string]any) int {
	raw := make([]byte, 0, 4*len(vals))
	for _, v := range vals {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
	}
	return b.Add(raw, 5126, typ, len(vals)/comps, extra)
}

func (b *dfoBuilder) times(ts ...float32) int {
	return b.floats(ts, "SCALAR", 1, map[string]any{"min": []float32{ts[0]}, "max": []float32{ts[len(ts)-1]}})
}

type dfoNode struct {
	name     string
	t        [3]float32
	r        [4]float32
	s        float32
	children []int
}

type dfoChannel struct {
	node   int
	path   string
	interp string
	times  []float32
	values []float32
}

func dfoQuat(axis [3]float64, deg float64) []float32 {
	h := deg * math.Pi / 360
	l := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	s := math.Sin(h) / l
	return []float32{float32(axis[0] * s), float32(axis[1] * s), float32(axis[2] * s), float32(math.Cos(h))}
}

// dfoRigGLB builds a rig whose deforming chain spine > arm > hand sits under the unweighted control parent ctrl_root, with the unweighted twist helper mch_twist between spine and arm, the IK target ik_hand and pole under ctrl_root, and the socket socket_weapon under hand. Skin joint order is ctrl_root, spine, mch_twist, arm, hand, ik_hand, pole, socket_weapon; the body mesh weights spine, arm and hand and also lists zero-weight influences on ctrl_root and socket_weapon.
func dfoRigGLB(t *testing.T, allDeform bool) []byte {
	t.Helper()
	q := func(axis [3]float64, deg float64) [4]float32 {
		v := dfoQuat(axis, deg)
		return [4]float32{v[0], v[1], v[2], v[3]}
	}
	nodes := []dfoNode{
		{name: "Armature", r: [4]float32{0, 0, 0, 1}, s: 1, children: []int{1, 9}},
		{name: "ctrl_root", t: [3]float32{0, 0.5, 0}, r: q([3]float64{0, 1, 0}, 20), s: 1, children: []int{2, 6, 7}},
		{name: "spine", t: [3]float32{0, 1, 0}, r: q([3]float64{1, 0, 0}, 10), s: 1, children: []int{3}},
		{name: "mch_twist", t: [3]float32{0, 0.5, 0}, r: q([3]float64{0, 1, 0}, 35), s: 1.2, children: []int{4}},
		{name: "arm", t: [3]float32{0.3, 0.2, 0}, r: q([3]float64{0, 0, 1}, -40), s: 1, children: []int{5}},
		{name: "hand", t: [3]float32{0, 0.6, 0}, r: [4]float32{0, 0, 0, 1}, s: 1, children: []int{8}},
		{name: "ik_hand", t: [3]float32{0.5, 1, 0}, r: [4]float32{0, 0, 0, 1}, s: 1},
		{name: "pole", t: [3]float32{0, 1, -1}, r: [4]float32{0, 0, 0, 1}, s: 1},
		{name: "socket_weapon", t: [3]float32{0, 0.1, 0.05}, r: q([3]float64{1, 0, 0}, 90), s: 1},
	}
	joints := []int{1, 2, 3, 4, 5, 6, 7, 8}

	var b dfoBuilder
	positions := []float32{
		0, 1.4, 0, 0.1, 1.6, 0, -0.1, 1.5, 0.1,
		0.3, 2.0, 0, 0.4, 2.3, 0.1, 0.2, 2.6, -0.1,
		0.5, 2.8, 0, 0.6, 2.9, 0.1, 0.4, 3.0, 0,
	}
	pos := b.floats(positions, "VEC3", 3, map[string]any{"min": []float32{-0.1, 1.4, -0.1}, "max": []float32{0.6, 3.0, 0.1}})
	// Joint slots: 1 spine, 3 arm, 4 hand; slots 0 (ctrl_root) and 7 (socket_weapon) appear with zero weight.
	js := [][4]byte{{1, 0, 7, 0}, {1, 3, 0, 0}, {1, 3, 7, 0}, {3, 1, 0, 0}, {3, 4, 0, 0}, {3, 0, 0, 0}, {4, 3, 7, 0}, {4, 0, 0, 0}, {4, 3, 0, 0}}
	ws := [][4]float32{{1, 0, 0, 0}, {0.7, 0.3, 0, 0}, {0.5, 0.5, 0, 0}, {0.8, 0.2, 0, 0}, {0.6, 0.4, 0, 0}, {1, 0, 0, 0}, {0.9, 0.1, 0, 0}, {1, 0, 0, 0}, {0.5, 0.5, 0, 0}}
	if allDeform {
		js = [][4]byte{{1, 0, 0, 0}, {3, 0, 0, 0}, {4, 0, 0, 0}, {2, 0, 0, 0}, {5, 0, 0, 0}, {6, 0, 0, 0}, {7, 0, 0, 0}, {0, 0, 0, 0}, {4, 0, 0, 0}}
		ws = make([][4]float32, len(js))
		for i := range ws {
			ws[i] = [4]float32{1, 0, 0, 0}
		}
	}
	var jraw []byte
	var wvals []float32
	for i := range js {
		jraw = append(jraw, js[i][:]...)
		wvals = append(wvals, ws[i][:]...)
	}
	jacc := b.Add(jraw, 5121, "VEC4", len(js), nil)
	wacc := b.floats(wvals, "VEC4", 4, nil)

	// Inverse bind matrices from the rest world transforms.
	parent := make([]int, len(nodes))
	for i := range parent {
		parent[i] = -1
	}
	for i, n := range nodes {
		for _, c := range n.children {
			if c < len(nodes) {
				parent[c] = i
			}
		}
	}
	world := make([]math3d.Mat4, len(nodes))
	var worldOf func(i int) math3d.Mat4
	worldOf = func(i int) math3d.Mat4 {
		n := nodes[i]
		l := math3d.TRS(math3d.Vec3{X: n.t[0], Y: n.t[1], Z: n.t[2]}, math3d.Quat{X: n.r[0], Y: n.r[1], Z: n.r[2], W: n.r[3]}, math3d.Vec3{X: n.s, Y: n.s, Z: n.s})
		if parent[i] < 0 {
			return l
		}
		return worldOf(parent[i]).Mul(l)
	}
	var ibm []float32
	for i := range nodes {
		world[i] = worldOf(i)
	}
	for _, j := range joints {
		inv, ok := world[j].Inverse()
		if !ok {
			t.Fatal("singular rest matrix")
		}
		ibm = append(ibm, inv[:]...)
	}
	ibmAcc := b.floats(ibm, "MAT4", 16, nil)

	rot := func(axis [3]float64, degs ...float64) []float32 {
		var v []float32
		for _, d := range degs {
			v = append(v, dfoQuat(axis, d)...)
		}
		return v
	}
	clips := []struct {
		name     string
		channels []dfoChannel
	}{
		{"act", []dfoChannel{
			{1, "translation", "LINEAR", []float32{0, 0.5, 1}, []float32{0, 0.5, 0, 0.2, 0.6, -0.1, 0.4, 0.5, 0}},
			{1, "rotation", "LINEAR", []float32{0, 1}, rot([3]float64{0, 1, 0}, 20, 80)},
			{2, "rotation", "LINEAR", []float32{0, 0.25, 1}, rot([3]float64{0, 0, 1}, 0, 25, -30)},
			{3, "rotation", "LINEAR", []float32{0, 0.6, 1}, rot([3]float64{0, 1, 0}, 35, 90, 10)},
			{3, "scale", "LINEAR", []float32{0, 1}, []float32{1.2, 1.2, 1.2, 1.5, 1.5, 1.5}},
			{4, "rotation", "LINEAR", []float32{0, 1}, rot([3]float64{0, 0, 1}, -40, 15)},
			{5, "translation", "LINEAR", []float32{0, 0.5}, []float32{0, 0.6, 0, 0.1, 0.7, 0}},
			{6, "translation", "LINEAR", []float32{0, 1}, []float32{0.5, 1, 0, 0.8, 1.4, 0.2}},
		}},
		{"ik_only", []dfoChannel{
			{6, "translation", "LINEAR", []float32{0, 1}, []float32{0.5, 1, 0, 0.9, 1, 0}},
			{7, "translation", "LINEAR", []float32{0, 1}, []float32{0, 1, -1, 0, 1.2, -1}},
		}},
		{"hop", []dfoChannel{
			{1, "translation", "STEP", []float32{0, 0.4, 0.8}, []float32{0, 0.5, 0, 0, 0.9, 0, 0, 0.5, 0}},
		}},
	}
	var anims []map[string]any
	for _, c := range clips {
		var samplers, channels []map[string]any
		for _, ch := range c.channels {
			comps, typ := 3, "VEC3"
			if ch.path == "rotation" {
				comps, typ = 4, "VEC4"
			}
			samplers = append(samplers, map[string]any{"input": b.times(ch.times...), "output": b.floats(ch.values, typ, comps, nil), "interpolation": ch.interp})
			channels = append(channels, map[string]any{"sampler": len(samplers) - 1, "target": map[string]any{"node": ch.node, "path": ch.path}})
		}
		anims = append(anims, map[string]any{"name": c.name, "samplers": samplers, "channels": channels, "extras": map[string]any{"loop": c.name == "act"}})
	}

	var jnodes []map[string]any
	for _, n := range nodes {
		m := map[string]any{"name": n.name, "translation": n.t, "rotation": n.r, "scale": [3]float32{n.s, n.s, n.s}}
		if len(n.children) > 0 {
			m["children"] = n.children
		}
		jnodes = append(jnodes, m)
	}
	jnodes = append(jnodes, map[string]any{"name": "Body", "mesh": 0, "skin": 0})
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0}}},
		"nodes":       jnodes,
		"meshes":      []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]any{"POSITION": pos, "JOINTS_0": jacc, "WEIGHTS_0": wacc}}}}},
		"skins":       []map[string]any{{"joints": joints, "inverseBindMatrices": ibmAcc, "skeleton": 1}},
		"animations":  anims,
		"accessors":   b.accs,
		"bufferViews": b.bvs,
		"buffers":     []map[string]any{{"byteLength": len(b.bin)}},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, b.bin)
}

func dfoLoad(t *testing.T, glb []byte) *gltf.Document {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return doc
}

// dfoPose loads glb posed by its clip named clip at time tm (rest when clip is empty or missing).
func dfoPose(t *testing.T, glb []byte, clip string, tm float32) *gltf.Document {
	t.Helper()
	doc := dfoLoad(t, glb)
	for i := range doc.Animations {
		if doc.Animations[i].Name == clip {
			doc.Animations[i].Apply(doc, tm)
		}
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

func dfoNodeByName(doc *gltf.Document, name string) int {
	return slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
}

// dfoSkinned returns the skinned positions of doc's first skinned mesh node.
func dfoSkinned(t *testing.T, doc *gltf.Document) []math3d.Vec3 {
	t.Helper()
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || n.Skin < 0 {
			continue
		}
		sk := doc.Skins[n.Skin]
		var out []math3d.Vec3
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for v, pos := range p.Positions {
				var acc math3d.Vec3
				w := p.Weights0[v]
				ws := [4]float32{w.X, w.Y, w.Z, w.W}
				for c := range 4 {
					if ws[c] == 0 {
						continue
					}
					k := p.Joints0[v][c]
					m := doc.Nodes[sk.Joints[k]].WorldMatrix.Mul(sk.InverseBindMatrices[k])
					acc = acc.Add(m.TransformPoint(pos).Scale(ws[c]))
				}
				out = append(out, acc)
			}
		}
		return out
	}
	t.Fatal("no skinned mesh")
	return nil
}

func dfoClipTimes(doc *gltf.Document, clip string) []float32 {
	var ts []float32
	for _, a := range doc.Animations {
		if a.Name != clip {
			continue
		}
		for _, ch := range a.Channels {
			ts = append(ts, ch.Times...)
		}
	}
	slices.Sort(ts)
	return slices.Compact(ts)
}

func dfoMatClose(a, b math3d.Mat4, tol float32) bool {
	for i := range a {
		if d := a[i] - b[i]; d > tol || d < -tol {
			return false
		}
	}
	return true
}

func TestDeformOnlyStripsControlBonesAndKeepsMotion(t *testing.T) {
	in := dfoRigGLB(t, false)
	out, rep, err := DeformOnlyGLB(in, DeformOnlyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	wantRemoved := []string{"ctrl_root", "mch_twist", "ik_hand", "pole", "socket_weapon"}
	if !slices.Equal(rep.Removed, wantRemoved) {
		t.Fatalf("removed %v, want %v", rep.Removed, wantRemoved)
	}
	if rep.Joints != 3 || !slices.Equal(rep.DroppedClips, []string{"ik_only"}) {
		t.Fatalf("report %+v, want 3 joints and the ik_only clip dropped", rep)
	}
	od := dfoLoad(t, out)
	for _, name := range wantRemoved {
		if dfoNodeByName(od, name) >= 0 {
			t.Errorf("node %q survived", name)
		}
	}
	if len(od.Skins) != 1 || len(od.Skins[0].Joints) != 3 || len(od.Skins[0].InverseBindMatrices) != 3 {
		t.Fatalf("skins %+v, want one skin with 3 joints and inverse bind matrices", od.Skins)
	}
	for k, want := range []string{"spine", "arm", "hand"} {
		if got := od.Nodes[od.Skins[0].Joints[k]].Name; got != want {
			t.Errorf("joint %d is %q, want %q", k, got, want)
		}
	}
	if sk := od.Skins[0].Skeleton; sk < 0 || od.Nodes[sk].Name != "Armature" {
		t.Errorf("skin skeleton %d, want Armature (the nearest surviving ancestor of ctrl_root)", sk)
	}
	if p := od.Nodes[dfoNodeByName(od, "spine")].Parent; p < 0 || od.Nodes[p].Name != "Armature" {
		t.Errorf("spine parent %d, want Armature", p)
	}
	if p := od.Nodes[dfoNodeByName(od, "arm")].Parent; p < 0 || od.Nodes[p].Name != "spine" {
		t.Errorf("arm parent %d, want spine", p)
	}
	var names []string
	for _, a := range od.Animations {
		names = append(names, a.Name)
		for _, ch := range a.Channels {
			if ch.TargetNode < 0 || ch.TargetNode >= len(od.Nodes) {
				t.Fatalf("clip %s targets node %d", a.Name, ch.TargetNode)
			}
		}
		if a.Name == "hop" {
			for _, ch := range a.Channels {
				if ch.Interpolation != gltf.InterpolationStep {
					t.Errorf("hop baked %s with %s, want STEP", ch.Path, ch.Interpolation)
				}
			}
		}
	}
	if !slices.Equal(names, []string{"act", "hop"}) {
		t.Fatalf("clips %v, want act and hop", names)
	}
	var extras map[string]any
	if err := json.Unmarshal(od.Animations[0].Extras, &extras); err != nil || extras["loop"] != true {
		t.Errorf("act extras %s, want the input's", od.Animations[0].Extras)
	}

	// Every surviving node keeps its world transform at every key time, and the skin deforms the same.
	ref := dfoLoad(t, in)
	for _, clip := range []string{"", "act", "hop"} {
		ts := dfoClipTimes(ref, clip)
		if clip == "" {
			ts = []float32{0}
		}
		for _, tm := range ts {
			a, b := dfoPose(t, in, clip, tm), dfoPose(t, out, clip, tm)
			for _, n := range b.Nodes {
				i := dfoNodeByName(a, n.Name)
				if !dfoMatClose(a.Nodes[i].WorldMatrix, n.WorldMatrix, 1e-5) {
					t.Errorf("clip %q t=%g: %s world\n%v\nwant\n%v", clip, tm, n.Name, n.WorldMatrix, a.Nodes[i].WorldMatrix)
				}
			}
			pa, pb := dfoSkinned(t, a), dfoSkinned(t, b)
			for v := range pa {
				if d := pa[v].Sub(pb[v]).Len(); d > 1e-5 {
					t.Errorf("clip %q t=%g: vertex %d moved %g", clip, tm, v, d)
				}
			}
		}
	}

	// Re-running finds nothing left to strip.
	again, rep2, err := DeformOnlyGLB(out, DeformOnlyOptions{})
	if err != nil || !bytes.Equal(again, out) || len(rep2.Removed) != 0 {
		t.Fatalf("second pass changed the model: removed %v, err %v", rep2.Removed, err)
	}
}

func TestDeformOnlyKeepsNamedBones(t *testing.T) {
	in := dfoRigGLB(t, false)
	out, rep, err := DeformOnlyGLB(in, DeformOnlyOptions{Keep: []string{"socket_weapon", "ik_hand"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rep.Kept, []string{"ik_hand", "socket_weapon"}) || slices.Contains(rep.Removed, "socket_weapon") {
		t.Fatalf("report %+v, want socket_weapon and ik_hand kept", rep)
	}
	od := dfoLoad(t, out)
	if len(od.Skins[0].Joints) != 5 {
		t.Fatalf("skin has %d joints, want 5", len(od.Skins[0].Joints))
	}
	sock := dfoNodeByName(od, "socket_weapon")
	if sock < 0 || od.Nodes[od.Nodes[sock].Parent].Name != "hand" {
		t.Fatalf("socket_weapon missing or not under hand")
	}
	ik := dfoNodeByName(od, "ik_hand")
	if ik < 0 || od.Nodes[od.Nodes[ik].Parent].Name != "Armature" {
		t.Fatalf("ik_hand missing or not reparented to Armature")
	}
	ref := dfoLoad(t, in)
	for _, tm := range dfoClipTimes(ref, "ik_only") {
		a, b := dfoPose(t, in, "ik_only", tm), dfoPose(t, out, "ik_only", tm)
		if !dfoMatClose(a.Nodes[dfoNodeByName(a, "ik_hand")].WorldMatrix, b.Nodes[ik].WorldMatrix, 1e-5) {
			t.Errorf("ik_only t=%g: kept ik_hand moved", tm)
		}
	}
	if _, _, err := DeformOnlyGLB(in, DeformOnlyOptions{Keep: []string{"Body"}}); !errors.Is(err, ErrNotAJoint) {
		t.Fatalf("keeping a non-joint: err %v", err)
	}
}

func TestDeformOnlyNoOpWhenEveryBoneDeforms(t *testing.T) {
	in := dfoRigGLB(t, true)
	out, rep, err := DeformOnlyGLB(in, DeformOnlyOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(in, out) || len(rep.Removed) != 0 || rep.Joints != 8 {
		t.Fatalf("every bone deforms but the output changed: %+v", rep)
	}
}
