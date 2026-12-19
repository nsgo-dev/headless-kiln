package scenecore8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// qzTestGLB writes a triangle mesh drawn by a node with a matrix transform and a second triangle mesh drawn by a skinned node.
func qzTestGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accs []map[string]any
	add := func(raw []byte, ct int, typ string, count int, extra map[string]any) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(raw)})
		bin = append(bin, raw...)
		a := map[string]any{"bufferView": len(views) - 1, "componentType": ct, "count": count, "type": typ}
		for k, v := range extra {
			a[k] = v
		}
		accs = append(accs, a)
		return len(accs) - 1
	}
	f32 := func(vals ...float32) []byte {
		var b []byte
		for _, v := range vals {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		return b
	}
	pos := add(f32(1, 2, 3, 4, 2, 3, 1, 7, 3), 5126, "VEC3", 3, map[string]any{"min": []float32{1, 2, 3}, "max": []float32{4, 7, 3}})
	nrm := add(f32(0, 0, 1, 0, 0, 1, 0, 0, 1), 5126, "VEC3", 3, nil)
	pos2 := add(f32(0, 0, 0, 1, 0, 0, 0, 1, 0), 5126, "VEC3", 3, map[string]any{"min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}})
	joints := add([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, 5121, "VEC4", 3, nil)
	weights := add(f32(1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0), 5126, "VEC4", 3, nil)
	ibm := add(f32(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1), 5126, "MAT4", 1, nil)
	// A quarter turn about Z, then a move by (10, 0, 0), column-major.
	matrix := []float32{0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1, 0, 10, 0, 0, 1}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1, 2}}},
		"nodes": []any{
			map[string]any{"name": "tri", "mesh": 0, "matrix": matrix},
			map[string]any{"name": "body", "mesh": 1, "skin": 0},
			map[string]any{"name": "bone"},
		},
		"meshes": []any{
			map[string]any{"name": "tri", "primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": pos, "NORMAL": nrm}}}},
			map[string]any{"name": "body", "primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": pos2, "JOINTS_0": joints, "WEIGHTS_0": weights}}}},
		},
		"skins":       []any{map[string]any{"joints": []int{2}, "inverseBindMatrices": ibm}},
		"accessors":   accs,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(js, bin)
}

func TestQuantizeGLBFoldsMatrixAndKeepsSkinnedFloat(t *testing.T) {
	in := qzTestGLB(t)
	out, rep, err := QuantizeGLB(in)
	if err != nil {
		t.Fatal(err)
	}
	again, _, _ := QuantizeGLB(in)
	if !bytes.Equal(out, again) {
		t.Error("two runs differ")
	}
	if rep.Positions != 1 || rep.Normals != 1 || !slices.Equal(rep.FloatPositions, []string{"body: body skins it"}) {
		t.Errorf("report %+v", rep)
	}
	before, err := gltf.Load(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load quantized: %v", err)
	}
	for ni := range 2 {
		bp := before.Meshes[before.Nodes[ni].Mesh].Primitives[0].Positions
		ap := after.Meshes[after.Nodes[ni].Mesh].Primitives[0].Positions
		for v := range bp {
			a := before.Nodes[ni].WorldMatrix.TransformPoint(bp[v])
			b := after.Nodes[ni].WorldMatrix.TransformPoint(ap[v])
			if a.Sub(b).Len() > 1e-3 {
				t.Errorf("node %d vertex %d: %v, want %v", ni, v, b, a)
			}
		}
	}
	if n := after.Meshes[0].Primitives[0].Normals[0]; math.Abs(float64(n.Z)-1) > 1e-6 {
		t.Errorf("normal %v, want +Z", n)
	}

	// A model with nothing to rewrite comes back as it was.
	same, rep, err := QuantizeGLB(out)
	if err != nil || !bytes.Equal(same, out) || rep.Positions+rep.Normals != 0 {
		t.Errorf("second pass changed the file: %v, %+v", err, rep)
	}
}
