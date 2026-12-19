package authorsolidify

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// realizeTestGLB builds a one-triangle mesh on a node at x=10 whose EXT_mesh_gpu_instancing has three float translations and normalized SHORT rotations (no SCALE), with the extension listed as required.
func realizeTestGLB(t *testing.T, withExt bool) []byte {
	t.Helper()
	var bin bytes.Buffer
	var views []map[string]any
	addView := func(data []byte) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": bin.Len(), "byteLength": len(data)})
		bin.Write(data)
		return len(views) - 1
	}
	f32 := func(v ...float32) []byte {
		b := make([]byte, 4*len(v))
		for i, x := range v {
			binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
		}
		return b
	}
	i16 := func(v ...int16) []byte {
		b := make([]byte, 2*len(v))
		for i, x := range v {
			binary.LittleEndian.PutUint16(b[2*i:], uint16(x))
		}
		return b
	}
	accessors := []map[string]any{
		{"bufferView": addView(f32(0, 0, 0, 1, 0, 0, 0, 1, 0)), "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}},
		{"bufferView": addView(i16(0, 1, 2)), "componentType": 5123, "count": 3, "type": "SCALAR"},
	}
	node := map[string]any{"name": "props", "mesh": 0, "translation": []float32{10, 0, 0}}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
	}
	if withExt {
		accessors = append(accessors,
			map[string]any{"bufferView": addView(f32(0, 0, 0, 2, 0, 0, 0, 0, 3)), "componentType": 5126, "count": 3, "type": "VEC3"},
			// identity, 90 degrees about +Y, identity; 23170/32767 is 0.70711.
			map[string]any{"bufferView": addView(i16(0, 0, 0, 32767, 0, 23170, 0, 23170, 0, 0, 0, 32767)), "componentType": 5122, "normalized": true, "count": 3, "type": "VEC4"},
		)
		node["extensions"] = map[string]any{extGPUInstancing: map[string]any{"attributes": map[string]int{"TRANSLATION": 2, "ROTATION": 3}}}
		doc["extensionsUsed"] = []string{extGPUInstancing}
		doc["extensionsRequired"] = []string{extGPUInstancing}
	}
	doc["nodes"] = []any{node}
	doc["accessors"] = accessors
	doc["bufferViews"] = views
	doc["buffers"] = []any{map[string]any{"byteLength": bin.Len()}}

	raw := map[string]json.RawMessage{}
	for k, v := range doc {
		raw[k] = realizeJSON(v)
	}
	glb, err := mstpPackGLB(&mstpGLBContainer{doc: raw, binData: bin.Bytes(), hasBin: true})
	if err != nil {
		t.Fatal(err)
	}
	return glb
}

func TestRealizeInstancesGLB(t *testing.T) {
	out, rep, err := RealizeInstancesGLB(realizeTestGLB(t, true))
	if err != nil {
		t.Fatalf("RealizeInstancesGLB: %v", err)
	}
	if rep.InstancedNodes != 1 || rep.Instances != 3 || rep.NodesBefore != 1 || rep.NodesAfter != 4 {
		t.Fatalf("report = %+v, want 1 instanced node, 3 instances, 1 -> 4 nodes", rep)
	}
	if rep.RemovedAccessors != 2 || rep.RemovedBufferViews != 2 {
		t.Fatalf("removed %d accessors and %d views, want the 2 instance accessors and views", rep.RemovedAccessors, rep.RemovedBufferViews)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load realized GLB: %v", err)
	}
	if slices.Contains(doc.ExtensionsUsed, extGPUInstancing) || slices.Contains(doc.ExtensionsRequired, extGPUInstancing) {
		t.Fatalf("realized GLB still lists %s: used %v, required %v", extGPUInstancing, doc.ExtensionsUsed, doc.ExtensionsRequired)
	}
	if got := len(doc.DrawableNodes()); got != 3 {
		t.Fatalf("drawable nodes = %d, want 3", got)
	}
	if doc.Nodes[0].Mesh >= 0 || !slices.Equal(doc.Nodes[0].Children, []int{1, 2, 3}) {
		t.Fatalf("instanced node keeps mesh %d, children %v; want no mesh and children [1 2 3]", doc.Nodes[0].Mesh, doc.Nodes[0].Children)
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	wantPos := [][3]float32{{10, 0, 0}, {12, 0, 0}, {10, 0, 3}}
	for k, want := range wantPos {
		n := doc.Nodes[1+k]
		if n.Name != "props."+[]string{"0000", "0001", "0002"}[k] {
			t.Errorf("instance %d name = %q", k, n.Name)
		}
		w := n.WorldMatrix
		got := [3]float32{w[12], w[13], w[14]}
		for c := range 3 {
			if math.Abs(float64(got[c]-want[c])) > 1e-5 {
				t.Errorf("instance %d world position = %v, want %v", k, got, want)
				break
			}
		}
	}
	// The middle instance turns 90 degrees about +Y: its local +X maps to world -Z.
	if r := doc.Nodes[2].Rotation; math.Abs(float64(r.Y)-math.Sqrt2/2) > 1e-4 || math.Abs(float64(r.W)-math.Sqrt2/2) > 1e-4 {
		t.Errorf("instance 1 rotation = %+v, want 90 degrees about +Y", r)
	}
	if w := doc.Nodes[2].WorldMatrix; math.Abs(float64(w[2])+1) > 1e-4 {
		t.Errorf("instance 1 world X axis = (%v, %v, %v), want (0, 0, -1)", w[0], w[1], w[2])
	}

	again, _, err := RealizeInstancesGLB(realizeTestGLB(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, again) {
		t.Fatal("realizing the same GLB twice gave different bytes")
	}
}

func TestRealizeInstancesGLBWithoutInstances(t *testing.T) {
	_, _, err := RealizeInstancesGLB(realizeTestGLB(t, false))
	if err == nil || !strings.Contains(err.Error(), "nothing to realize") {
		t.Fatalf("err = %v, want a nothing-to-realize error", err)
	}
}
