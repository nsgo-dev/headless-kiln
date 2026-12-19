package cli

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animconstraints"
)

// writeControlRigGLB writes a skinned bar whose weighted bones lower > upper hang under the animated, unweighted control bone ctrl, beside the animated IK target ik_upper, with the unweighted socket tip under upper, and one clip, swing.
func writeControlRigGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	var bvs, accs []map[string]any
	add := func(vals []float32, typ string, count int, extra map[string]any) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		bvs = append(bvs, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": 4 * len(vals)})
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		acc := map[string]any{"bufferView": len(bvs) - 1, "componentType": 5126, "count": count, "type": typ}
		for k, v := range extra {
			acc[k] = v
		}
		accs = append(accs, acc)
		return len(accs) - 1
	}
	quat := func(axis int, deg float64) []float32 {
		q := []float32{0, 0, 0, float32(math.Cos(deg * math.Pi / 360))}
		q[axis] = float32(math.Sin(deg * math.Pi / 360))
		return q
	}
	// Two quads up the bar: y 0..1 on lower, y 1..2 on upper.
	pos := []float32{-0.1, 0, 0, 0.1, 0, 0, 0.1, 1, 0, -0.1, 0, 0, 0.1, 1, 0, -0.1, 1, 0, -0.1, 1, 0, 0.1, 1, 0, 0.1, 2, 0, -0.1, 1, 0, 0.1, 2, 0, -0.1, 2, 0}
	posAcc := add(pos, "VEC3", 12, map[string]any{"min": []float32{-0.1, 0, 0}, "max": []float32{0.1, 2, 0}})
	// Joint slots: 0 ctrl, 1 lower, 2 upper, 3 ik_upper, 4 tip; weights on lower and upper only.
	var joints []uint16
	var weights []float32
	for v := range 12 {
		y := pos[v*3+1]
		switch {
		case y < 0.5:
			joints, weights = append(joints, 1, 0, 4, 0), append(weights, 1, 0, 0, 0)
		case y < 1.5:
			joints, weights = append(joints, 1, 2, 0, 0), append(weights, 0.5, 0.5, 0, 0)
		default:
			joints, weights = append(joints, 2, 0, 0, 0), append(weights, 1, 0, 0, 0)
		}
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	bvs = append(bvs, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": 2 * len(joints)})
	for _, j := range joints {
		bin = binary.LittleEndian.AppendUint16(bin, j)
	}
	accs = append(accs, map[string]any{"bufferView": len(bvs) - 1, "componentType": 5123, "count": 12, "type": "VEC4"})
	jointAcc := len(accs) - 1
	weightAcc := add(weights, "VEC4", 12, nil)

	// Rest worlds: ctrl at (0,0.2,0) turned 30 deg about Y; lower at ctrl + (0,-0.2,0) so it sits at the origin; upper 1 above lower.
	ctrlRot := quat(1, 30)
	nodes := []map[string]any{
		{"name": "Rig", "children": []int{1}},
		{"name": "ctrl", "translation": []float32{0, 0.2, 0}, "rotation": ctrlRot, "children": []int{2, 4}},
		{"name": "lower", "translation": []float32{0, -0.2, 0}, "rotation": quat(1, -30), "children": []int{3}},
		{"name": "upper", "translation": []float32{0, 1, 0}, "children": []int{5}},
		{"name": "ik_upper", "translation": []float32{0, 1.8, 0.3}},
		{"name": "tip", "translation": []float32{0, 1, 0}},
		{"name": "Bar", "mesh": 0, "skin": 0},
	}
	doc0, err := json.Marshal(map[string]any{"asset": map[string]any{"version": "2.0"}, "nodes": nodes[:6], "scenes": []map[string]any{{"nodes": []int{0}}}})
	if err != nil {
		t.Fatal(err)
	}
	rest, err := gltf.Load(packAnimTestGLB(doc0, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	nodes[0]["children"] = []int{1, 6}
	var ibm []float32
	for _, j := range []int{1, 2, 3, 4, 5} {
		inv, _ := rest.Nodes[j].WorldMatrix.Inverse()
		ibm = append(ibm, inv[:]...)
	}
	ibmAcc := add(ibm, "MAT4", 5, nil)

	times := []float32{0, 0.5, 1}
	tAcc := add(times, "SCALAR", 3, map[string]any{"min": []float32{0}, "max": []float32{1}})
	ctrlR := slices.Concat(ctrlRot, quat(1, 75), quat(1, 10))
	ctrlT := []float32{0, 0.2, 0, 0.3, 0.4, 0, 0, 0.2, 0.1}
	upperR := slices.Concat(quat(2, 0), quat(2, 40), quat(2, -20))
	ikT := []float32{0, 1.8, 0.3, 0.4, 1.6, 0.3, 0, 1.8, 0.3}
	samplers := []map[string]any{
		{"input": tAcc, "output": add(ctrlR, "VEC4", 3, nil)},
		{"input": tAcc, "output": add(ctrlT, "VEC3", 3, nil)},
		{"input": tAcc, "output": add(upperR, "VEC4", 3, nil)},
		{"input": tAcc, "output": add(ikT, "VEC3", 3, nil)},
	}
	channels := []map[string]any{
		{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
		{"sampler": 1, "target": map[string]any{"node": 1, "path": "translation"}},
		{"sampler": 2, "target": map[string]any{"node": 3, "path": "rotation"}},
		{"sampler": 3, "target": map[string]any{"node": 4, "path": "translation"}},
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0}}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc, "JOINTS_0": jointAcc, "WEIGHTS_0": weightAcc}}}}},
		"skins":       []map[string]any{{"joints": []int{1, 2, 3, 4, 5}, "inverseBindMatrices": ibmAcc}},
		"animations":  []map[string]any{{"name": "swing", "samplers": samplers, "channels": channels}},
		"accessors":   accs,
		"bufferViews": bvs,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, packAnimTestGLB(jb, bin), 0o644); err != nil {
		t.Fatal(err)
	}
}

func packAnimTestGLB(js, bin []byte) []byte {
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	total := 12 + 8 + len(js)
	if len(bin) > 0 {
		total += 8 + len(bin)
	}
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(js)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, js...)
	if len(bin) > 0 {
		out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
		out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
		out = append(out, bin...)
	}
	return out
}

func deformTestPose(t *testing.T, path string, tm float32) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range doc.Animations {
		if doc.Animations[i].Name == "swing" {
			doc.Animations[i].Apply(doc, tm)
		}
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// deformTestSkinned is the skinned position of every vertex of doc's skinned mesh.
func deformTestSkinned(doc *gltf.Document) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || n.Skin < 0 {
			continue
		}
		sk := doc.Skins[n.Skin]
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for v, pos := range p.Positions {
				var acc math3d.Vec3
				w := p.Weights0[v]
				for c, wc := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if wc != 0 {
						k := p.Joints0[v][c]
						acc = acc.Add(doc.Nodes[sk.Joints[k]].WorldMatrix.Mul(sk.InverseBindMatrices[k]).TransformPoint(pos).Scale(wc))
					}
				}
				out = append(out, acc)
			}
		}
	}
	return out
}

func TestExportDeformOnly(t *testing.T) {
	dir := t.TempDir()
	writeControlRigGLB(t, filepath.Join(dir, "rig.glb"))
	scenePath := filepath.Join(dir, "rig.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: Rig\nlayers:\n  - name: main\n    objects:\n      - id: rig\n        model: rig.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dir, "full.glb")
	if code, stdout, stderr := runCapture(t, "export", scenePath, "-o", full, "-json"); code != ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	game := filepath.Join(dir, "game.glb")
	code, stdout, stderr := runCapture(t, "export", scenePath, "-o", game, "-deform-only", "-keep-bones", "tip", "-json")
	if code != ExitOK {
		t.Fatalf("export -deform-only: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res exportResult
	decodeOne(t, stdout, &res)
	if res.DeformOnly == nil || !slices.Equal(res.DeformOnly.Removed, []string{"ctrl", "ik_upper"}) || !slices.Equal(res.DeformOnly.Kept, []string{"tip"}) {
		t.Fatalf("deformOnly report %+v, want ctrl and ik_upper removed and tip kept", res.DeformOnly)
	}
	if res.Animations != 1 {
		t.Fatalf("animations %d, want the swing clip", res.Animations)
	}

	out := deformTestPose(t, game, 0)
	names := map[string]bool{}
	for _, n := range out.Nodes {
		names[n.Name] = true
	}
	if names["ctrl"] || names["ik_upper"] || !names["tip"] || !names["lower"] || !names["upper"] {
		t.Fatalf("nodes %v, want lower, upper and tip without ctrl and ik_upper", names)
	}
	if len(out.Skins) != 1 || len(out.Skins[0].Joints) != 3 {
		t.Fatalf("skins %+v, want 3 joints", out.Skins)
	}
	for _, tm := range []float32{0, 0.5, 1} {
		a, b := deformTestPose(t, full, tm), deformTestPose(t, game, tm)
		for _, n := range b.Nodes {
			i := slices.IndexFunc(a.Nodes, func(m gltf.Node) bool { return m.Name == n.Name })
			if i < 0 {
				t.Fatalf("node %q is not in the full export", n.Name)
			}
			for k := range n.WorldMatrix {
				if d := n.WorldMatrix[k] - a.Nodes[i].WorldMatrix[k]; d > 1e-5 || d < -1e-5 {
					t.Fatalf("t=%g %s world %v, want %v", tm, n.Name, n.WorldMatrix, a.Nodes[i].WorldMatrix)
				}
			}
		}
		pa, pb := deformTestSkinned(a), deformTestSkinned(b)
		if len(pa) != len(pb) || len(pa) == 0 {
			t.Fatalf("t=%g: %d and %d skinned vertices", tm, len(pa), len(pb))
		}
		for v := range pa {
			if d := pa[v].Sub(pb[v]).Len(); d > 1e-5 {
				t.Fatalf("t=%g vertex %d moved %g", tm, v, d)
			}
		}
	}
}

func TestExportDeformOnlyNoOpAndUsage(t *testing.T) {
	dir := t.TempDir()
	scenePath := writeSkinnedPBRScene(t, dir)
	plain := filepath.Join(dir, "plain.glb")
	if code, stdout, stderr := runCapture(t, "export", scenePath, "-o", plain); code != ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	if _, rep, err := animconstraints.DeformOnlyGLB(data, animconstraints.DeformOnlyOptions{}); err != nil || len(rep.Removed) != 0 {
		t.Fatalf("the skinned scene has unweighted joints %v (err %v), so it cannot show the no-op", rep.Removed, err)
	}
	game := filepath.Join(dir, "game.glb")
	if code, stdout, stderr := runCapture(t, "export", scenePath, "-o", game, "-deform-only"); code != ExitOK {
		t.Fatalf("export -deform-only: exit %d\n%s\n%s", code, stdout, stderr)
	}
	got, err := os.ReadFile(game)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatal("-deform-only changed a model whose every bone deforms")
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-keep-bones", "tip", "-o", game}, "-keep-bones needs -deform-only"},
		{[]string{"-deform-only", "-o", filepath.Join(dir, "game.stl")}, "not .stl"},
		{[]string{"-deform-only", "-keep-bones", "no_such_bone", "-o", game}, "no_such_bone"},
	} {
		code, _, stderr := runCapture(t, append([]string{"export", scenePath}, tc.args...)...)
		if code != ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}
