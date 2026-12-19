package authormeshlightmap

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func minstBuildCubeGLB(t *testing.T) []byte {
	t.Helper()
	// Build a single-node unit cube GLB (8 vertices, 12 triangles = 36 indices).
	positions := [][3]float32{
		{-0.5, -0.5, -0.5},
		{0.5, -0.5, -0.5},
		{0.5, 0.5, -0.5},
		{-0.5, 0.5, -0.5},
		{-0.5, -0.5, 0.5},
		{0.5, -0.5, 0.5},
		{0.5, 0.5, 0.5},
		{-0.5, 0.5, 0.5},
	}
	indices := []uint16{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		2, 3, 7, 2, 7, 6,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
	}

	var bin bytes.Buffer
	for _, p := range positions {
		for _, v := range p {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
	}
	idxOffset := bin.Len()
	for _, idx := range indices {
		_ = binary.Write(&bin, binary.LittleEndian, idx)
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	binBytes := bin.Bytes()

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"mesh": 0, "name": "cube"},
		},
		"meshes": []map[string]any{
			{
				"name": "cube_mesh",
				"primitives": []map[string]any{
					{
						"attributes": map[string]any{"POSITION": 0},
						"indices":    1,
						"material":   0,
					},
				},
			},
		},
		"materials": []map[string]any{
			{
				"name": "cube_mat",
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor": []float32{0.8, 0.2, 0.1, 1},
					"metallicFactor":  0.1,
					"roughnessFactor": 0.7,
				},
			},
		},
		"buffers": []map[string]any{
			{"byteLength": len(binBytes)},
		},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": idxOffset, "target": 34962},
			{"buffer": 0, "byteOffset": idxOffset, "byteLength": len(indices) * 2, "target": 34963},
		},
		"accessors": []map[string]any{
			{
				"bufferView":    0,
				"componentType": 5126,
				"count":         len(positions),
				"type":          "VEC3",
				"min":           []float32{-0.5, -0.5, -0.5},
				"max":           []float32{0.5, 0.5, 0.5},
			},
			{
				"bufferView":    1,
				"componentType": 5123,
				"count":         len(indices),
				"type":          "SCALAR",
			},
		},
	}

	rawJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal cube json: %v", err)
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawJSON, &rawMap); err != nil {
		t.Fatalf("unmarshal rawMap: %v", err)
	}
	glb, err := minstPackGLB(&minstGLBContainer{
		doc: rawMap,
		extraChunks: []minstChunk{
			{ChunkType: minstChunkBIN, Data: binBytes},
		},
	})
	if err != nil {
		t.Fatalf("pack cube glb: %v", err)
	}
	return glb
}

func TestMeshInstGridZeroDuplication(t *testing.T) {
	cubeGLB := minstBuildCubeGLB(t)
	inCont, err := minstUnpackGLB(cubeGLB)
	if err != nil {
		t.Fatalf("unpack input cube: %v", err)
	}

	opts := DefaultMeshInstOptions() // grid 3x3, spacing 2.0
	outGLB, rep, err := InstanceMeshGLBBytes(cubeGLB, opts)
	if err != nil {
		t.Fatalf("InstanceMeshGLBBytes grid: %v", err)
	}

	if rep.InstanceCount != 9 {
		t.Fatalf("InstanceCount = %d, want 9", rep.InstanceCount)
	}
	if rep.MeshCount != 1 {
		t.Fatalf("MeshCount = %d, want 1", rep.MeshCount)
	}
	if rep.NodeCount != 9 {
		t.Fatalf("NodeCount = %d, want 9", rep.NodeCount)
	}
	if rep.Layout != "grid" {
		t.Fatalf("Layout = %q, want grid", rep.Layout)
	}
	if rep.InputBytes != len(cubeGLB) || rep.OutputBytes != len(outGLB) {
		t.Fatalf("byte counts mismatch: rep=(%d,%d) actual=(%d,%d)", rep.InputBytes, rep.OutputBytes, len(cubeGLB), len(outGLB))
	}

	// Zero vertex duplication: output grows by less than 2 KB for 9 instances.
	growth := rep.OutputBytes - rep.InputBytes
	if growth <= 0 || growth > 2048 {
		t.Fatalf("unexpected byte growth %d (in=%d, out=%d); expected small JSON-only overhead", growth, rep.InputBytes, rep.OutputBytes)
	}

	// Verify BIN chunk is byte-for-byte identical.
	outCont, err := minstUnpackGLB(outGLB)
	if err != nil {
		t.Fatalf("unpack output glb: %v", err)
	}
	if len(outCont.extraChunks) != len(inCont.extraChunks) || !bytes.Equal(outCont.extraChunks[0].Data, inCont.extraChunks[0].Data) {
		t.Fatal("BIN chunk was modified; expected lossless zero-duplication preservation")
	}

	// Verify gltf.Load parses all 9 instances cleanly referencing mesh 0.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Meshes) != 1 {
		t.Fatalf("loaded Meshes = %d, want 1", len(doc.Meshes))
	}
	if len(doc.Nodes) != 9 {
		t.Fatalf("loaded Nodes = %d, want 9", len(doc.Nodes))
	}
	for i, n := range doc.Nodes {
		if n.Mesh != 0 {
			t.Fatalf("node[%d].Mesh = %d, want 0", i, n.Mesh)
		}
		row := i / 3
		col := i % 3
		wantX := float32((col - 1) * 2)
		wantZ := float32((row - 1) * 2)
		if math.Abs(float64(n.Translation.X-wantX)) > 1e-4 ||
			math.Abs(float64(n.Translation.Y)) > 1e-4 ||
			math.Abs(float64(n.Translation.Z-wantZ)) > 1e-4 {
			t.Fatalf("node[%d] translation = %+v, want (%v, 0, %v)", i, n.Translation, wantX, wantZ)
		}
	}
}

func TestMeshInstCircleAndLine(t *testing.T) {
	cubeGLB := minstBuildCubeGLB(t)

	// Circle: Count=6, Radius=2.0
	circleOpts := MeshInstOptions{
		Layout: "circle",
		Count:  6,
		Radius: 2.0,
	}
	outCircle, rep, err := InstanceMeshGLBBytes(cubeGLB, circleOpts)
	if err != nil {
		t.Fatalf("circle layout: %v", err)
	}
	if rep.InstanceCount != 6 || rep.MeshCount != 1 || rep.NodeCount != 6 || rep.Layout != "circle" {
		t.Fatalf("unexpected circle report: %+v", rep)
	}
	doc, err := gltf.Load(outCircle, nil)
	if err != nil {
		t.Fatalf("gltf.Load circle: %v", err)
	}
	if len(doc.Nodes) != 6 {
		t.Fatalf("circle nodes = %d, want 6", len(doc.Nodes))
	}
	for i, n := range doc.Nodes {
		r := math.Hypot(float64(n.Translation.X), float64(n.Translation.Z))
		if math.Abs(r-2.0) > 1e-4 {
			t.Fatalf("circle node[%d] radius = %v, want 2.0 (pos=%+v)", i, r, n.Translation)
		}
		if math.Abs(float64(n.Translation.Y)) > 1e-5 {
			t.Fatalf("circle node[%d] Y = %v, want 0", i, n.Translation.Y)
		}
	}

	// Line: Count=4, Spacing=1.5
	lineOpts := MeshInstOptions{
		Layout:  "line",
		Count:   4,
		Spacing: 1.5,
	}
	outLine, repLine, err := InstanceMeshGLBBytes(cubeGLB, lineOpts)
	if err != nil {
		t.Fatalf("line layout: %v", err)
	}
	if repLine.InstanceCount != 4 || repLine.Layout != "line" {
		t.Fatalf("unexpected line report: %+v", repLine)
	}
	docLine, err := gltf.Load(outLine, nil)
	if err != nil {
		t.Fatalf("gltf.Load line: %v", err)
	}
	for i, n := range docLine.Nodes {
		wantX := float32(i) * 1.5
		if math.Abs(float64(n.Translation.X-wantX)) > 1e-4 {
			t.Fatalf("line node[%d] X = %v, want %v", i, n.Translation.X, wantX)
		}
	}
}

func TestMeshInstTransformsJSONAndCSV(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	if err := os.WriteFile(inPath, minstBuildCubeGLB(t), 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	// JSON transforms file
	jsonPath := filepath.Join(dir, "transforms.json")
	jsonContent := `[
  {"name": "pillar_a", "translate": [1, 2, 3], "rotate": [0, 90, 0], "scale": [2, 3, 4]},
  {"name": "pillar_b", "translate": [-5, 0, 1.5], "rotate": [90, 0, 0]}
]`
	if err := os.WriteFile(jsonPath, []byte(jsonContent), 0o644); err != nil {
		t.Fatalf("write json transforms: %v", err)
	}

	outJSONPath := filepath.Join(dir, "out_json.glb")
	repJSON, err := InstanceMeshGLB(inPath, outJSONPath, MeshInstOptions{TransformsPath: jsonPath})
	if err != nil {
		t.Fatalf("InstanceMeshGLB json: %v", err)
	}
	if repJSON.InstanceCount != 2 || repJSON.MeshCount != 1 || repJSON.Layout != "transforms" {
		t.Fatalf("unexpected json report: %+v", repJSON)
	}
	rawJSONOut, err := os.ReadFile(outJSONPath)
	if err != nil {
		t.Fatalf("read out_json.glb: %v", err)
	}
	docJSON, err := gltf.Load(rawJSONOut, nil)
	if err != nil {
		t.Fatalf("gltf.Load out_json.glb: %v", err)
	}
	if len(docJSON.Nodes) != 2 {
		t.Fatalf("json nodes = %d, want 2", len(docJSON.Nodes))
	}
	n0 := docJSON.Nodes[0]
	if n0.Name != "pillar_a" {
		t.Fatalf("node[0].Name = %q, want pillar_a", n0.Name)
	}
	if math.Abs(float64(n0.Translation.X-1)) > 1e-4 || math.Abs(float64(n0.Translation.Y-2)) > 1e-4 || math.Abs(float64(n0.Translation.Z-3)) > 1e-4 {
		t.Fatalf("node[0].Translation = %+v, want (1,2,3)", n0.Translation)
	}
	wantSin45 := float32(math.Sin(math.Pi / 4))
	wantCos45 := float32(math.Cos(math.Pi / 4))
	if math.Abs(float64(n0.Rotation.X)) > 1e-4 ||
		math.Abs(float64(n0.Rotation.Y-wantSin45)) > 1e-4 ||
		math.Abs(float64(n0.Rotation.Z)) > 1e-4 ||
		math.Abs(float64(n0.Rotation.W-wantCos45)) > 1e-4 {
		t.Fatalf("node[0].Rotation = %+v, want (0, %v, 0, %v)", n0.Rotation, wantSin45, wantCos45)
	}
	if math.Abs(float64(n0.Scale.X-2)) > 1e-4 || math.Abs(float64(n0.Scale.Y-3)) > 1e-4 || math.Abs(float64(n0.Scale.Z-4)) > 1e-4 {
		t.Fatalf("node[0].Scale = %+v, want (2,3,4)", n0.Scale)
	}
	n1 := docJSON.Nodes[1]
	if n1.Name != "pillar_b" || math.Abs(float64(n1.Scale.X-1)) > 1e-4 || math.Abs(float64(n1.Rotation.X-wantSin45)) > 1e-4 {
		t.Fatalf("node[1] unexpected: name=%q scale=%+v rot=%+v", n1.Name, n1.Scale, n1.Rotation)
	}

	// CSV transforms file (with header, comment, 3-col, 6-col, 9-col, 10-col rows)
	csvPath := filepath.Join(dir, "transforms.csv")
	csvContent := `# instance transforms
tx,ty,tz,rx,ry,rz,sx,sy,sz,name
1,0,0
2,0,0,0,180,0
3,1,2,0,0,90,0.5,0.5,0.5
4,5,6,0,0,0,2,2,2,crate_top
`
	if err := os.WriteFile(csvPath, []byte(csvContent), 0o644); err != nil {
		t.Fatalf("write csv transforms: %v", err)
	}
	outCSVPath := filepath.Join(dir, "out_csv.glb")
	repCSV, err := InstanceMeshGLB(inPath, outCSVPath, MeshInstOptions{TransformsPath: csvPath})
	if err != nil {
		t.Fatalf("InstanceMeshGLB csv: %v", err)
	}
	if repCSV.InstanceCount != 4 || repCSV.MeshCount != 1 {
		t.Fatalf("unexpected csv report: %+v", repCSV)
	}
	rawCSVOut, err := os.ReadFile(outCSVPath)
	if err != nil {
		t.Fatalf("read out_csv.glb: %v", err)
	}
	docCSV, err := gltf.Load(rawCSVOut, nil)
	if err != nil {
		t.Fatalf("gltf.Load out_csv.glb: %v", err)
	}
	if len(docCSV.Nodes) != 4 {
		t.Fatalf("csv nodes = %d, want 4", len(docCSV.Nodes))
	}
	if docCSV.Nodes[3].Name != "crate_top" || math.Abs(float64(docCSV.Nodes[3].Translation.X-4)) > 1e-4 || math.Abs(float64(docCSV.Nodes[3].Scale.X-2)) > 1e-4 {
		t.Fatalf("csv node[3] unexpected: %+v", docCSV.Nodes[3])
	}
	if math.Abs(float64(docCSV.Nodes[2].Rotation.Z-wantSin45)) > 1e-4 || math.Abs(float64(docCSV.Nodes[2].Scale.X-0.5)) > 1e-4 {
		t.Fatalf("csv node[2] unexpected rot=%+v scale=%+v", docCSV.Nodes[2].Rotation, docCSV.Nodes[2].Scale)
	}
}

func TestMeshInstRandomVariationDeterminism(t *testing.T) {
	cubeGLB := minstBuildCubeGLB(t)
	opts := MeshInstOptions{
		Layout:      "grid",
		Cols:        2,
		Rows:        2,
		Spacing:     3.0,
		Seed:        42,
		RandomYaw:   true,
		ScaleJitter: 0.2,
	}

	outA, _, err := InstanceMeshGLBBytes(cubeGLB, opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	outB, _, err := InstanceMeshGLBBytes(cubeGLB, opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(outA, outB) {
		t.Fatal("same seed produced non-deterministic GLB bytes")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	outC, _, err := InstanceMeshGLBBytes(cubeGLB, optsDiff)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(outA, outC) {
		t.Fatal("different seeds unexpectedly produced identical GLB bytes")
	}

	doc, err := gltf.Load(outA, nil)
	if err != nil {
		t.Fatalf("gltf.Load varied: %v", err)
	}
	for i, n := range doc.Nodes {
		if n.Scale.X < 0.8-1e-4 || n.Scale.X > 1.2+1e-4 {
			t.Fatalf("node[%d] scale %v out of [0.8, 1.2]", i, n.Scale.X)
		}
	}
}

func TestMeshInstMultiNodeHierarchy(t *testing.T) {
	tri := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	root := scene3d.NewNode("root")
	childA := scene3d.NewNode("part_a")
	childB := scene3d.NewNode("part_b")
	root.AddChild(childA)
	root.AddChild(childB)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"part_a": childA, "part_b": childB},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   childA,
				Object: "part_a",
				Parts:  []scenemodel.Part{{Mesh: tri, MeshID: 0, MaterialID: 0, Material: scenemodel.Material{Name: "m0", BaseColor: math3d.Vec4{X: 1, W: 1}}}},
			},
			{
				Node:   childB,
				Object: "part_b",
				Parts:  []scenemodel.Part{{Mesh: tri, MeshID: 1, MaterialID: 0, Material: scenemodel.Material{Name: "m0", BaseColor: math3d.Vec4{X: 1, W: 1}}}},
			},
		},
		Meshes:    2,
		Materials: 1,
	}
	inGLB, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export multi-node glb: %v", err)
	}

	outGLB, rep, err := InstanceMeshGLBBytes(inGLB, MeshInstOptions{Layout: "line", Count: 3, Spacing: 2})
	if err != nil {
		t.Fatalf("instance multi-node glb: %v", err)
	}
	if rep.InstanceCount != 3 || rep.MeshCount != 2 {
		t.Fatalf("unexpected multi-node report: %+v", rep)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load multi-node output: %v", err)
	}
	if len(doc.Meshes) != 2 {
		t.Fatalf("loaded Meshes = %d, want 2", len(doc.Meshes))
	}
}

func TestMeshInstInvalidOptions(t *testing.T) {
	cubeGLB := minstBuildCubeGLB(t)
	cases := []struct {
		name string
		opts MeshInstOptions
	}{
		{"bad_layout", MeshInstOptions{Layout: "spiral"}},
		{"neg_cols", MeshInstOptions{Layout: "grid", Cols: -1}},
		{"neg_rows", MeshInstOptions{Layout: "grid", Rows: -2}},
		{"neg_count", MeshInstOptions{Layout: "circle", Count: -3}},
		{"neg_spacing", MeshInstOptions{Layout: "line", Spacing: -1}},
		{"neg_spacing_z", MeshInstOptions{Layout: "grid", SpacingZ: -1}},
		{"neg_radius", MeshInstOptions{Layout: "circle", Radius: -2}},
		{"jitter_too_high", MeshInstOptions{Layout: "grid", ScaleJitter: 0.95}},
		{"jitter_negative", MeshInstOptions{Layout: "grid", ScaleJitter: -0.1}},
		{"missing_transforms_file", MeshInstOptions{TransformsPath: "/nonexistent/path/transforms.json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := InstanceMeshGLBBytes(cubeGLB, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, _, err := InstanceMeshGLBBytes([]byte("not a glb"), DefaultMeshInstOptions()); err == nil {
		t.Fatal("expected error for invalid GLB bytes")
	}
	if _, err := InstanceMeshGLB("", "out.glb", DefaultMeshInstOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := InstanceMeshGLB("in.glb", "", DefaultMeshInstOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
