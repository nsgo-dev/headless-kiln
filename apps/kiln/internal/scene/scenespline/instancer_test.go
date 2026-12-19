package scenespline

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestUnitBoxGLB(t *testing.T, path string, half float32, color math3d.Vec4) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("box")
	_ = root.AddChild(n)

	h := half
	positions := []math3d.Vec3{
		{X: -h, Y: 0, Z: -h},
		{X: h, Y: 0, Z: -h},
		{X: h, Y: 0, Z: h},
		{X: -h, Y: 0, Z: h},
		{X: -h, Y: 2 * h, Z: -h},
		{X: h, Y: 2 * h, Z: -h},
		{X: h, Y: 2 * h, Z: h},
		{X: -h, Y: 2 * h, Z: h},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		2, 3, 7, 2, 7, 6,
		1, 2, 6, 1, 6, 5,
		3, 0, 4, 3, 4, 7,
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				Material: scenemodel.Material{
					Name:      "mat",
					BaseColor: color,
					Roughness: 0.6,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func loadTestInstancerScene(t *testing.T) (*sceneclothedit1.Scene, string) {
	t.Helper()
	dir := t.TempDir()
	makeTestUnitBoxGLB(t, filepath.Join(dir, "models", "tree.glb"), 0.5, math3d.Vec4{X: 0.2, Y: 0.7, Z: 0.2, W: 1})
	makeTestUnitBoxGLB(t, filepath.Join(dir, "models", "rock.glb"), 0.4, math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})

	yamlDoc := `version: 4
name: forest
layers:
  - name: main
    objects:
      - id: tree_0
        model: models/tree.glb
        x: 2
        posZ: 3
      - id: tree_1
        model: models/tree.glb
        x: 6
        posZ: 4
        rotY: 0.5
        scaleX: 1.2
        scaleY: 1.2
        scaleZ: 1.2
      - id: tree_2
        model: models/tree.glb
        x: 18
        posZ: 5
      - id: tree_3
        model: models/tree.glb
        x: 22
        posZ: 17
        rotY: 1.1
      - id: rock_0
        model: models/rock.glb
        x: -4
        posZ: -3
      - id: rock_1
        model: models/rock.glb
        x: -12
        posZ: 8
        scaleX: 1.5
        scaleY: 1.5
        scaleZ: 1.5
      - id: crate_0
        mesh: box
        x: 0
        posZ: 0
      - id: crate_1
        mesh: box
        x: 12
        posZ: 12
      - id: crate_2
        mesh: box
        x: 14
        posZ: 12
`
	scenePath := filepath.Join(dir, "forest.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(yamlDoc), 0o644); err != nil {
		t.Fatalf("write scene: %v", err)
	}
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("Load scene: %v (diags=%v)", err, ds)
	}
	return sc, dir
}

func TestBuildInstancerFromSceneGrouping(t *testing.T) {
	sc, _ := loadTestInstancerScene(t)

	res, err := BuildInstancerFromScene(sc, InstancerOptions{
		CellSize: 10,
		Layout:   InstancerLayoutTRS,
	})
	if err != nil {
		t.Fatalf("BuildInstancerFromScene: %v", err)
	}

	m := res.Manifest
	if m.TotalInstances != 9 {
		t.Fatalf("TotalInstances = %d, want 9", m.TotalInstances)
	}
	if m.PrototypeCount != 3 || len(m.Batches) != 3 {
		t.Fatalf("PrototypeCount = %d (batches=%d), want 3", m.PrototypeCount, len(m.Batches))
	}
	if m.BeforeDrawCalls != 9 || m.AfterDrawCalls != 3 {
		t.Fatalf("draw calls = %d -> %d, want 9 -> 3", m.BeforeDrawCalls, m.AfterDrawCalls)
	}
	if math.Abs(m.DrawCallReductionRatio-3.0) > 1e-4 {
		t.Fatalf("DrawCallReductionRatio = %v, want 3.0", m.DrawCallReductionRatio)
	}

	counts := map[string]int{}
	for _, b := range m.Batches {
		counts[b.PrototypeURI] = b.InstanceCount
		sumCell := 0
		for _, c := range b.Cells {
			if c.FirstInstance != sumCell {
				t.Errorf("batch %s cell %s FirstInstance=%d, want %d", b.PrototypeID, c.ID, c.FirstInstance, sumCell)
			}
			sumCell += c.InstanceCount
		}
		if sumCell != b.InstanceCount {
			t.Errorf("batch %s cell sum=%d, want %d", b.PrototypeID, sumCell, b.InstanceCount)
		}
		if len(b.Instances) != b.InstanceCount {
			t.Errorf("batch %s inline instances=%d, want %d", b.PrototypeID, len(b.Instances), b.InstanceCount)
		}
	}
	if counts["models/tree.glb"] != 4 || counts["models/rock.glb"] != 2 || counts["primitive:box"] != 3 {
		t.Fatalf("unexpected prototype counts: %+v", counts)
	}
}

func TestBuildInstancerProceduralScatterAndCluster(t *testing.T) {
	dir := t.TempDir()
	protoPath := filepath.Join(dir, "prop.glb")
	makeTestUnitBoxGLB(t, protoPath, 0.5, math3d.Vec4{X: 0.7, Y: 0.4, Z: 0.2, W: 1})
	protoScene, _, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "wrap.scene.yaml"), scenecore8.WrapModelYAML("prop", "prop", "prop.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("load prototype: %v", err)
	}

	res, err := BuildInstancerProcedural(ProceduralInstancerOptions{
		InstancerOptions: InstancerOptions{
			CellSize: 10,
			Layout:   InstancerLayoutTRS,
		},
		PrototypeID:  "prop",
		PrototypeURI: "prop.glb",
		Prototype:    protoScene,
		Count:        40,
		AreaW:        30,
		AreaD:        20,
		MinDist:      1.2,
		ScaleMin:     0.7,
		ScaleMax:     1.4,
		YawRandom:    true,
		Seed:         42,
		Cluster:      4,
	})
	if err != nil {
		t.Fatalf("BuildInstancerProcedural: %v", err)
	}

	if res.Manifest.PrototypeCount != 1 || len(res.Manifest.Batches) != 1 {
		t.Fatalf("expected 1 batch, got %d", len(res.Manifest.Batches))
	}
	b := res.Manifest.Batches[0]
	if b.InstanceCount != 40 {
		t.Fatalf("InstanceCount = %d, want 40", b.InstanceCount)
	}
	if b.BeforeDrawCalls != 40 || b.AfterDrawCalls != 1 {
		t.Fatalf("draw calls = %d -> %d, want 40 -> 1", b.BeforeDrawCalls, b.AfterDrawCalls)
	}

	hasNonIdentityYaw := false
	seenClusters := map[int]bool{}
	for i, inst := range b.Instances {
		if math.Abs(inst.Position[0]) > 15.0+1e-6 || math.Abs(inst.Position[2]) > 10.0+1e-6 {
			t.Errorf("instance %d out of area bounds: %v", i, inst.Position)
		}
		if inst.Scale[0] < 0.7-1e-6 || inst.Scale[0] > 1.4+1e-6 {
			t.Errorf("instance %d scale out of range: %v", i, inst.Scale)
		}
		qLen := math.Sqrt(inst.Rotation[0]*inst.Rotation[0] + inst.Rotation[1]*inst.Rotation[1] + inst.Rotation[2]*inst.Rotation[2] + inst.Rotation[3]*inst.Rotation[3])
		if math.Abs(qLen-1.0) > 1e-4 {
			t.Errorf("instance %d quaternion not unit: %v (len=%v)", i, inst.Rotation, qLen)
		}
		if math.Abs(inst.Rotation[1]) > 1e-3 {
			hasNonIdentityYaw = true
		}
		if inst.Cluster == nil || *inst.Cluster < 0 || *inst.Cluster >= 4 {
			t.Errorf("instance %d invalid cluster: %v", i, inst.Cluster)
		} else {
			seenClusters[*inst.Cluster] = true
		}
		for j := i + 1; j < len(b.Instances); j++ {
			dx := inst.Position[0] - b.Instances[j].Position[0]
			dz := inst.Position[2] - b.Instances[j].Position[2]
			d := math.Hypot(dx, dz)
			if d < 1.2-1e-5 {
				t.Fatalf("instances %d and %d violate min-dist: %v < 1.2", i, j, d)
			}
		}
	}
	if !hasNonIdentityYaw {
		t.Error("expected random yaw rotations with YawRandom=true")
	}
	if len(seenClusters) < 2 {
		t.Errorf("expected multiple clusters populated, got %d", len(seenClusters))
	}
}

func TestInstancerBinaryBufferTRSAndMat4(t *testing.T) {
	sc, _ := loadTestInstancerScene(t)

	for _, layout := range []InstancerLayout{InstancerLayoutTRS, InstancerLayoutMat4} {
		t.Run(string(layout), func(t *testing.T) {
			inlineRes, err := BuildInstancerFromScene(sc, InstancerOptions{
				CellSize: 10,
				Layout:   layout,
				Binary:   false,
			})
			if err != nil {
				t.Fatalf("inline build: %v", err)
			}
			binRes, err := BuildInstancerFromScene(sc, InstancerOptions{
				CellSize:   10,
				Layout:     layout,
				Binary:     true,
				BinaryFile: "instances.bin",
			})
			if err != nil {
				t.Fatalf("binary build: %v", err)
			}

			bufInfo := binRes.Manifest.Buffer
			if bufInfo == nil {
				t.Fatal("expected non-nil Buffer info")
			}
			wantStride := layout.StrideBytes()
			wantTotalBytes := binRes.Manifest.TotalInstances * wantStride
			if bufInfo.StrideBytes != wantStride || bufInfo.ByteLength != wantTotalBytes || len(binRes.Bin) != wantTotalBytes {
				t.Fatalf("buffer mismatch: info=%+v len(bin)=%d wantBytes=%d", bufInfo, len(binRes.Bin), wantTotalBytes)
			}

			for bi, batch := range binRes.Manifest.Batches {
				if len(batch.Instances) != 0 {
					t.Errorf("batch %d should omit inline instances when Binary=true", bi)
				}
				if batch.BufferOffset == nil {
					t.Fatalf("batch %d missing BufferOffset", bi)
				}
				if batch.BufferStride != wantStride || batch.BufferLength != batch.InstanceCount*wantStride {
					t.Fatalf("batch %d stride/len mismatch: %d/%d", bi, batch.BufferStride, batch.BufferLength)
				}

				refBatch := inlineRes.Manifest.Batches[bi]
				for ii, ref := range refBatch.Instances {
					off := *batch.BufferOffset + ii*wantStride
					readF32 := func(k int) float32 {
						return math.Float32frombits(binary.LittleEndian.Uint32(binRes.Bin[off+k*4:]))
					}
					if layout == InstancerLayoutTRS {
						want := [10]float32{
							float32(ref.Position[0]), float32(ref.Position[1]), float32(ref.Position[2]),
							float32(ref.Rotation[0]), float32(ref.Rotation[1]), float32(ref.Rotation[2]), float32(ref.Rotation[3]),
							float32(ref.Scale[0]), float32(ref.Scale[1]), float32(ref.Scale[2]),
						}
						for k, w := range want {
							if got := readF32(k); math.Float32bits(got) != math.Float32bits(w) {
								t.Fatalf("batch %d inst %d trs[%d] = %v, want %v", bi, ii, k, got, w)
							}
						}
					} else {
						wantM := instanceMat4(ref)
						for k := range 16 {
							if got := readF32(k); math.Float32bits(got) != math.Float32bits(wantM[k]) {
								t.Fatalf("batch %d inst %d mat4[%d] = %v, want %v", bi, ii, k, got, wantM[k])
							}
						}
					}
				}
			}
		})
	}
}

func TestExportInstancedGLBValidity(t *testing.T) {
	sc, _ := loadTestInstancerScene(t)
	res, err := BuildInstancerFromScene(sc, InstancerOptions{
		CellSize: 10,
		Layout:   InstancerLayoutTRS,
		Binary:   true,
	})
	if err != nil {
		t.Fatalf("BuildInstancerFromScene: %v", err)
	}

	glb, err := ExportInstancedGLB(res)
	if err != nil {
		t.Fatalf("ExportInstancedGLB: %v", err)
	}

	// Parse GLB header and chunks.
	if len(glb) < 28 {
		t.Fatalf("GLB too short: %d bytes", len(glb))
	}
	if magic := binary.LittleEndian.Uint32(glb[0:4]); magic != 0x46546C67 {
		t.Fatalf("bad GLB magic: 0x%x", magic)
	}
	if ver := binary.LittleEndian.Uint32(glb[4:8]); ver != 2 {
		t.Fatalf("bad GLB version: %d", ver)
	}
	if total := int(binary.LittleEndian.Uint32(glb[8:12])); total != len(glb) {
		t.Fatalf("GLB header length %d != actual %d", total, len(glb))
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		t.Fatal("missing JSON chunk")
	}
	rest := glb[20+jLen:]
	if len(rest) < 8 || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
		t.Fatal("missing BIN chunk")
	}
	bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
	bin := rest[8 : 8+bLen]

	var doc struct {
		ExtensionsUsed []string `json:"extensionsUsed"`
		Buffers        []struct {
			ByteLength int `json:"byteLength"`
		} `json:"buffers"`
		BufferViews []struct {
			Buffer     int `json:"buffer"`
			ByteOffset int `json:"byteOffset"`
			ByteLength int `json:"byteLength"`
			Target     int `json:"target"`
		} `json:"bufferViews"`
		Accessors []struct {
			BufferView    int       `json:"bufferView"`
			ComponentType int       `json:"componentType"`
			Count         int       `json:"count"`
			Type          string    `json:"type"`
			Min           []float32 `json:"min"`
			Max           []float32 `json:"max"`
		} `json:"accessors"`
		Nodes []struct {
			Name       string `json:"name"`
			Mesh       *int   `json:"mesh"`
			Extensions struct {
				GPUInstancing *struct {
					Attributes map[string]int `json:"attributes"`
				} `json:"EXT_mesh_gpu_instancing"`
			} `json:"extensions"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatalf("decode GLB JSON: %v", err)
	}

	foundExt := false
	for _, e := range doc.ExtensionsUsed {
		if e == "EXT_mesh_gpu_instancing" {
			foundExt = true
		}
	}
	if !foundExt {
		t.Fatalf("extensionsUsed missing EXT_mesh_gpu_instancing: %v", doc.ExtensionsUsed)
	}
	if len(doc.Buffers) == 0 || doc.Buffers[0].ByteLength > len(bin) {
		t.Fatalf("invalid buffer byteLength: %+v vs bin len %d", doc.Buffers, len(bin))
	}

	instancedNodes := 0
	for _, n := range doc.Nodes {
		if n.Extensions.GPUInstancing == nil {
			continue
		}
		instancedNodes++
		if n.Mesh == nil {
			t.Errorf("instanced node %q has no mesh", n.Name)
		}
		attrs := n.Extensions.GPUInstancing.Attributes
		for _, key := range []string{"TRANSLATION", "ROTATION", "SCALE"} {
			accIdx, ok := attrs[key]
			if !ok || accIdx < 0 || accIdx >= len(doc.Accessors) {
				t.Fatalf("node %q missing valid %s accessor: %+v", n.Name, key, attrs)
			}
			acc := doc.Accessors[accIdx]
			if acc.ComponentType != 5126 {
				t.Errorf("node %q %s componentType=%d, want 5126 (FLOAT)", n.Name, key, acc.ComponentType)
			}
			wantType := "VEC3"
			if key == "ROTATION" {
				wantType = "VEC4"
			}
			if acc.Type != wantType {
				t.Errorf("node %q %s type=%q, want %q", n.Name, key, acc.Type, wantType)
			}
			bv := doc.BufferViews[acc.BufferView]
			if bv.Target != 0 {
				t.Errorf("node %q %s bufferView has target=%d, want omitted (0)", n.Name, key, bv.Target)
			}
			if bv.ByteOffset%4 != 0 || bv.ByteOffset+bv.ByteLength > len(bin) {
				t.Errorf("node %q %s bufferView out of range or unaligned: %+v", n.Name, key, bv)
			}
		}
	}
	if instancedNodes != res.Manifest.PrototypeCount {
		t.Fatalf("found %d EXT_mesh_gpu_instancing nodes, want %d", instancedNodes, res.Manifest.PrototypeCount)
	}
}

func TestInstancerCullingSphereContainment(t *testing.T) {
	sc, _ := loadTestInstancerScene(t)
	res, err := BuildInstancerFromScene(sc, InstancerOptions{
		CellSize: 10,
		Layout:   InstancerLayoutTRS,
	})
	if err != nil {
		t.Fatalf("BuildInstancerFromScene: %v", err)
	}

	checkContains := func(label string, sphere [4]float64, aabb *scenecore4.Box, corners [][3]float64) {
		t.Helper()
		cx, cy, cz, r := sphere[0], sphere[1], sphere[2], sphere[3]
		for i, c := range corners {
			d := math.Sqrt((c[0]-cx)*(c[0]-cx) + (c[1]-cy)*(c[1]-cy) + (c[2]-cz)*(c[2]-cz))
			if d > r+1e-5 {
				t.Fatalf("%s corner %d %v outside bounding sphere %v (dist=%v > r=%v)", label, i, c, sphere, d, r)
			}
			if aabb != nil {
				if c[0] < aabb.Min[0]-1e-5 || c[0] > aabb.Max[0]+1e-5 ||
					c[1] < aabb.Min[1]-1e-5 || c[1] > aabb.Max[1]+1e-5 ||
					c[2] < aabb.Min[2]-1e-5 || c[2] > aabb.Max[2]+1e-5 {
					t.Fatalf("%s corner %d %v outside AABB %+v", label, i, c, aabb)
				}
			}
		}
	}

	var allCorners [][3]float64
	for bi, batch := range res.Manifest.Batches {
		proto := res.prototypes[bi]
		var batchCorners [][3]float64
		for _, cell := range batch.Cells {
			var cellCorners [][3]float64
			for idx := cell.FirstInstance; idx < cell.FirstInstance+cell.InstanceCount; idx++ {
				cs := instanceWorldCorners(proto.instances[idx], proto.localAABB, proto.hasLocalBox)
				cellCorners = append(cellCorners, cs...)
				batchCorners = append(batchCorners, cs...)
				allCorners = append(allCorners, cs...)
			}
			checkContains(fmt.Sprintf("batch[%d].cell[%s]", bi, cell.ID), cell.BoundingSphere, cell.Bounds, cellCorners)
		}
		checkContains(fmt.Sprintf("batch[%d]", bi), batch.BoundingSphere, batch.Bounds, batchCorners)
	}
	checkContains("manifest", res.Manifest.BoundingSphere, res.Manifest.Bounds, allCorners)
}

func TestInstancerDeterminism(t *testing.T) {
	sc, _ := loadTestInstancerScene(t)
	opts := InstancerOptions{
		CellSize: 8,
		Layout:   InstancerLayoutTRS,
		Binary:   true,
	}
	r1, err := BuildInstancerFromScene(sc, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := BuildInstancerFromScene(sc, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	j1, _ := json.Marshal(r1.Manifest)
	j2, _ := json.Marshal(r2.Manifest)
	if !bytes.Equal(j1, j2) {
		t.Fatal("scene instancer manifest is not deterministic")
	}
	if !bytes.Equal(r1.Bin, r2.Bin) {
		t.Fatal("scene instancer binary buffer is not deterministic")
	}
	g1, err := ExportInstancedGLB(r1)
	if err != nil {
		t.Fatalf("glb 1: %v", err)
	}
	g2, err := ExportInstancedGLB(r2)
	if err != nil {
		t.Fatalf("glb 2: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatal("EXT_mesh_gpu_instancing GLB is not deterministic")
	}
}
