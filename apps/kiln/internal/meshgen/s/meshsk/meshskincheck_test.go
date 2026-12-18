package meshsk

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mskcWriteTestGLB(t *testing.T, path string, jointNames []string, joints [][4]uint16, weights [][4]float32) {
	t.Helper()

	var bin bytes.Buffer
	type bv struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	type acc struct {
		BufferView    int    `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
	}

	var bvs []bv
	var accs []acc
	pad4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}

	vertCount := len(joints)
	if vertCount == 0 {
		vertCount = 3
	}
	posStart := bin.Len()
	for i := range vertCount {
		_ = binary.Write(&bin, binary.LittleEndian, float32(i))
		_ = binary.Write(&bin, binary.LittleEndian, float32(0))
		_ = binary.Write(&bin, binary.LittleEndian, float32(0))
	}
	bvs = append(bvs, bv{Buffer: 0, ByteOffset: posStart, ByteLength: bin.Len() - posStart})
	accs = append(accs, acc{BufferView: 0, ComponentType: 5126, Count: vertCount, Type: "VEC3"})
	pad4()

	attrs := map[string]int{"POSITION": 0}
	var nodes []map[string]any
	var skins []map[string]any

	if len(jointNames) > 0 {
		jStart := bin.Len()
		for _, jv := range joints {
			for k := range 4 {
				_ = binary.Write(&bin, binary.LittleEndian, jv[k])
			}
		}
		jBV := len(bvs)
		bvs = append(bvs, bv{Buffer: 0, ByteOffset: jStart, ByteLength: bin.Len() - jStart})
		jAcc := len(accs)
		accs = append(accs, acc{BufferView: jBV, ComponentType: 5123, Count: len(joints), Type: "VEC4"})
		attrs["JOINTS_0"] = jAcc
		pad4()

		wStart := bin.Len()
		for _, wv := range weights {
			for k := range 4 {
				_ = binary.Write(&bin, binary.LittleEndian, wv[k])
			}
		}
		wBV := len(bvs)
		bvs = append(bvs, bv{Buffer: 0, ByteOffset: wStart, ByteLength: bin.Len() - wStart})
		wAcc := len(accs)
		accs = append(accs, acc{BufferView: wBV, ComponentType: 5126, Count: len(weights), Type: "VEC4"})
		attrs["WEIGHTS_0"] = wAcc
		pad4()

		nodes = append(nodes, map[string]any{"name": "Character", "mesh": 0, "skin": 0})
		jointIndices := make([]int, len(jointNames))
		for i, name := range jointNames {
			jointIndices[i] = len(nodes)
			nodes = append(nodes, map[string]any{"name": name})
		}
		skins = append(skins, map[string]any{"name": "Rig", "joints": jointIndices})
	} else {
		nodes = append(nodes, map[string]any{"name": "StaticMesh", "mesh": 0})
	}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": bvs,
		"accessors":   accs,
		"meshes":      []map[string]any{{"name": "Mesh", "primitives": []map[string]any{{"attributes": attrs}}}},
		"nodes":       nodes,
	}
	if len(skins) > 0 {
		doc["skins"] = skins
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	binBytes := bin.Bytes()
	for len(binBytes)%4 != 0 {
		binBytes = append(binBytes, 0)
	}

	totalLen := uint32(12 + 8 + len(jsonBytes) + 8 + len(binBytes))
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, totalLen)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jsonBytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(binBytes)

	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
}

func TestMeshSkinCheckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	validPath := filepath.Join(dir, "valid.glb")
	mskcWriteTestGLB(t, validPath,
		[]string{"Hips", "Spine"},
		[][4]uint16{{0, 1, 0, 0}, {1, 0, 0, 0}},
		[][4]float32{{0.5, 0.5, 0, 0}, {1.0, 0, 0, 0}},
	)

	// 1. JSON pass.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshskincheck", "-max-joints", "64", "-require-skin", "-json", validPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskincheck json exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mskcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshskincheck" || !doc.Pass {
		t.Fatalf("unexpected doc status: %+v", doc)
	}
	if doc.SkinCount != 1 || doc.TotalJoints != 2 || doc.UsedJoints != 2 || doc.UnusedJoints != 0 {
		t.Fatalf("unexpected rig stats: %+v", doc)
	}

	// 2. Plain text pass.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", validPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskincheck plain exit=%d stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"meshskincheck: PASS", "Rig:", "Primitives:", "Weights:", "Influences:", "Hips, Spine"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plain output missing %q:\n%s", want, out)
		}
	}

	// 3. Budget gate failure (-max-joints 1) in JSON mode exits non-zero AND emits full JSON.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", "-max-joints", "1", "-json", validPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("max-joints fail exit=%d, want %d; stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	var failDoc mskcResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || len(failDoc.Violations) != 1 || failDoc.Error == "" {
		t.Fatalf("unexpected fail doc: %+v", failDoc)
	}

	// 4. Broken weights GLB fails with strict-weights (default), passes with -strict-weights=false.
	brokenPath := filepath.Join(dir, "broken.glb")
	mskcWriteTestGLB(t, brokenPath,
		[]string{"Root", "Tip"},
		[][4]uint16{{0, 1, 0, 0}, {0, 0, 0, 0}, {99, 0, 0, 0}},
		[][4]float32{{0.5, 0.2, 0, 0}, {0, 0, 0, 0}, {1.0, 0, 0, 0}},
	)
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", brokenPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("broken plain exit=%d, want %d; stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "meshskincheck: FAIL") || !strings.Contains(stdout.String(), "Violations:") {
		t.Fatalf("expected FAIL report with Violations, got:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", "-strict-weights=false", "-json", brokenPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("broken non-strict exit=%d, want %d; stdout=%s stderr=%s", code, ExitOK, stdout.String(), stderr.String())
	}

	// 5. Static GLB fails with -require-skin.
	staticPath := filepath.Join(dir, "static.glb")
	mskcWriteTestGLB(t, staticPath, nil, nil, nil)
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", "-require-skin", staticPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("static require-skin exit=%d, want %d", code, ExitFailed)
	}
}

func TestMeshSkinCheckCLIErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer

	if code := Run([]string{"meshskincheck"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("no args exit=%d, want %d", code, ExitUsage)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", "-tolerance", "0", "foo.glb"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("zero tolerance exit=%d, want %d", code, ExitUsage)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", "-max-joints", "-1", "foo.glb"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("negative max-joints exit=%d, want %d", code, ExitUsage)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshskincheck", filepath.Join(t.TempDir(), "missing.glb")}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing file exit=%d, want %d", code, ExitFailed)
	}
}
