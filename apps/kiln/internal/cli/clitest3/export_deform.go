package clitest3

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

// writeControlRigGLB writes a skinned bar whose weighted bones lower > upper hang under the animated, unweighted control bone ctrl, beside the animated IK target ik_upper, with the unweighted socket tip under upper, and one clip, swing.
func WriteControlRigGLB(t *testing.T, path string) {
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
	rest, err := modelfile.Load(clitest1.PackAnimTestGLB(doc0, nil), nil)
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
	if err := os.WriteFile(path, clitest1.PackAnimTestGLB(jb, bin), 0o644); err != nil {
		t.Fatal(err)
	}
}
