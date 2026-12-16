package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func mskfWriteTestRiggedGLB(t *testing.T, path string) {
	t.Helper()

	var bin bytes.Buffer
	var bufferViews []map[string]any
	var accessors []map[string]any

	appendBuf := func(raw []byte, compType int, accType string, count int) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		bin.Write(raw)
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(raw),
		})
		accIdx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    bvIdx,
			"componentType": compType,
			"count":         count,
			"type":          accType,
		})
		return accIdx
	}

	joints := [][4]uint16{
		{0, 1, 2, 3},
		{0, 1, 2, 3},
		{99, 1, 0, 0},
	}
	weights := [][4]float32{
		{0.4, 0.2, 0.0005, 0},
		{0, 0, 0, 0},
		{0.5, 0.25, 0, 0},
	}

	vCount := len(joints)
	posBytes := make([]byte, vCount*12)
	for i := 0; i < vCount; i++ {
		binary.LittleEndian.PutUint32(posBytes[i*12+0:], math.Float32bits(float32(i)))
	}
	posAcc := appendBuf(posBytes, 5126, "VEC3", vCount)

	jBytes := make([]byte, vCount*8)
	for i, j4 := range joints {
		binary.LittleEndian.PutUint16(jBytes[i*8+0:], j4[0])
		binary.LittleEndian.PutUint16(jBytes[i*8+2:], j4[1])
		binary.LittleEndian.PutUint16(jBytes[i*8+4:], j4[2])
		binary.LittleEndian.PutUint16(jBytes[i*8+6:], j4[3])
	}
	jAcc := appendBuf(jBytes, 5123, "VEC4", vCount)

	wBytes := make([]byte, vCount*16)
	for i, w4 := range weights {
		binary.LittleEndian.PutUint32(wBytes[i*16+0:], math.Float32bits(w4[0]))
		binary.LittleEndian.PutUint32(wBytes[i*16+4:], math.Float32bits(w4[1]))
		binary.LittleEndian.PutUint32(wBytes[i*16+8:], math.Float32bits(w4[2]))
		binary.LittleEndian.PutUint32(wBytes[i*16+12:], math.Float32bits(w4[3]))
	}
	wAcc := appendBuf(wBytes, 5126, "VEC4", vCount)

	ibmBytes := make([]byte, 4*64)
	id := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for i := 0; i < 4; i++ {
		for k := 0; k < 16; k++ {
			binary.LittleEndian.PutUint32(ibmBytes[i*64+k*4:], math.Float32bits(id[k]))
		}
	}
	ibmAcc := appendBuf(ibmBytes, 5126, "MAT4", 4)

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	root := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 4}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1}},
			{"name": "Spine", "children": []int{2}},
			{"name": "Chest", "children": []int{3}},
			{"name": "Head"},
			{"name": "Character", "mesh": 0, "skin": 0},
		},
		"skins": []map[string]any{
			{"name": "Rig", "joints": []int{0, 1, 2, 3}, "inverseBindMatrices": ibmAcc},
		},
		"meshes": []map[string]any{
			{
				"name": "Body",
				"primitives": []map[string]any{
					{
						"attributes": map[string]any{
							"POSITION":  posAcc,
							"JOINTS_0":  jAcc,
							"WEIGHTS_0": wAcc,
						},
					},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal test glb json: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, 0x20)
	}
	binBytes := bin.Bytes()
	total := 12 + 8 + len(jb) + 8 + len(binBytes)

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(total))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(binBytes)

	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshSkinFixCLIJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rigged.glb")
	outPath := filepath.Join(dir, "fixed.glb")
	mskfWriteTestRiggedGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshskinfix", inPath,
		"-prune", "0.001",
		"-max-influences", "2",
		"-fallback-joint", "0",
		"-sort",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskinfix exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mskfResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshskinfix" || doc.Output != outPath {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.SkinnedPrimitives != 1 || doc.SkinnedVertices != 3 ||
		doc.FixedZeroWeight != 1 || doc.FixedOutOfRangeJoint != 1 ||
		doc.MaxInfluences != 2 || doc.MaxWeightErrorAfter >= 1e-5 {
		t.Fatalf("unexpected report: %+v", doc.MeshSkinFixReport)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load output glb failed: %v", err)
	}
}

func TestMeshSkinFixCLIHumanOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rigged.glb")
	outPath := filepath.Join(dir, "fixed.glb")
	mskfWriteTestRiggedGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshskinfix", inPath, "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskinfix exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "1 skinned primitives, 3 vertices") {
		t.Fatalf("unexpected human output: %s", stdout.String())
	}
}

func TestMeshSkinFixCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rigged.glb")
	outPath := filepath.Join(dir, "out.glb")
	mskfWriteTestRiggedGLB(t, inPath)

	usageCases := [][]string{
		{"meshskinfix"},
		{"meshskinfix", inPath},
		{"meshskinfix", inPath, "-max-influences", "0", "-o", outPath},
		{"meshskinfix", inPath, "-max-influences", "5", "-o", outPath},
		{"meshskinfix", inPath, "-prune", "-0.1", "-o", outPath},
		{"meshskinfix", inPath, "-prune", "0.6", "-o", outPath},
		{"meshskinfix", inPath, "-fallback-joint", "-1", "-o", outPath},
		{"meshskinfix", inPath, "-mirror", "y", "-o", outPath},
		{"meshskinfix", inPath, "-mirror", "", "-o", outPath},
		{"meshskinfix", inPath, "-mirror-tolerance", "0.01", "-o", outPath},
		{"meshskinfix", inPath, "-mirror", "+x", "-mirror-tolerance", "0", "-o", outPath},
		{"meshskinfix", inPath, "-mirror", "+x", "-mirror-tolerance", "NaN", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	failCases := [][]string{
		{"meshskinfix", filepath.Join(dir, "missing.glb"), "-o", outPath},
	}
	for _, args := range failCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", args, code, ExitFailed, stderr.String())
		}
	}
}

func TestMeshSkinFixCLIMirrorReportsVerticesWithoutMirror(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rigged.glb")
	outPath := filepath.Join(dir, "mirrored.glb")
	mskfWriteTestRiggedGLB(t, inPath)

	// The vertices sit at x 0, 1 and 2: from -x, the centre-line one is the only thing to copy from.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshskinfix", inPath, "-mirror", "-x", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskinfix exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc struct {
		OK       bool   `json:"ok"`
		Mirror   string `json:"mirror"`
		Source   int    `json:"sourceVertices"`
		Nearest  int    `json:"nearestMirrors"`
		NoMirror []struct {
			Vertex   int     `json:"vertex"`
			Distance float64 `json:"distance"`
		} `json:"noMirror"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Mirror != "-x" || doc.Source != 0 || doc.Nearest != 2 || len(doc.NoMirror) != 2 || doc.NoMirror[1].Vertex != 2 || doc.NoMirror[1].Distance != 2 {
		t.Fatalf("unexpected mirror report: %s", stdout.String())
	}
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load output glb failed: %v", err)
	}

	stdout.Reset()
	if code := Run([]string{"meshskinfix", inPath, "-mirror", "-x", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskinfix exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mirror -x") || !strings.Contains(stdout.String(), "no mirror: mesh 0 primitive 0 vertex 2") {
		t.Fatalf("unexpected human output: %s", stdout.String())
	}
}
