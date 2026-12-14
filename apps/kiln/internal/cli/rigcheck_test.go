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
)

func buildRigCheckTestGLB(t *testing.T, joints0 [][4]uint16, weights0 [][4]float32, jointNames []string) []byte {
	t.Helper()
	var bin bytes.Buffer
	var bvs []map[string]any
	var accs []map[string]any

	addBuf := func(raw []byte, comp int, typ string, count int) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		bin.Write(raw)
		bv := len(bvs)
		bvs = append(bvs, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(raw)})
		acc := len(accs)
		accs = append(accs, map[string]any{"bufferView": bv, "componentType": comp, "count": count, "type": typ})
		return acc
	}

	vCount := len(joints0)
	posBytes := make([]byte, vCount*12)
	posAcc := addBuf(posBytes, 5126, "VEC3", vCount)

	jBytes := make([]byte, vCount*8)
	for i, j4 := range joints0 {
		binary.LittleEndian.PutUint16(jBytes[i*8+0:], j4[0])
		binary.LittleEndian.PutUint16(jBytes[i*8+2:], j4[1])
		binary.LittleEndian.PutUint16(jBytes[i*8+4:], j4[2])
		binary.LittleEndian.PutUint16(jBytes[i*8+6:], j4[3])
	}
	jAcc := addBuf(jBytes, 5123, "VEC4", vCount)

	wBytes := make([]byte, vCount*16)
	for i, w4 := range weights0 {
		binary.LittleEndian.PutUint32(wBytes[i*16+0:], math.Float32bits(w4[0]))
		binary.LittleEndian.PutUint32(wBytes[i*16+4:], math.Float32bits(w4[1]))
		binary.LittleEndian.PutUint32(wBytes[i*16+8:], math.Float32bits(w4[2]))
		binary.LittleEndian.PutUint32(wBytes[i*16+12:], math.Float32bits(w4[3]))
	}
	wAcc := addBuf(wBytes, 5126, "VEC4", vCount)

	ibmBytes := make([]byte, len(jointNames)*64)
	id := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for i := range jointNames {
		for k := 0; k < 16; k++ {
			binary.LittleEndian.PutUint32(ibmBytes[i*64+k*4:], math.Float32bits(id[k]))
		}
	}
	ibmAcc := addBuf(ibmBytes, 5126, "MAT4", len(jointNames))

	nodes := make([]map[string]any, 0, len(jointNames)+1)
	skinJoints := make([]int, len(jointNames))
	for i, name := range jointNames {
		nd := map[string]any{"name": name, "translation": []float64{0, float64(i) * 0.25, 0}}
		if i+1 < len(jointNames) {
			nd["children"] = []int{i + 1}
		}
		nodes = append(nodes, nd)
		skinJoints[i] = i
	}
	meshNodeIdx := len(nodes)
	nodes = append(nodes, map[string]any{"name": "Mesh", "mesh": 0, "skin": 0})

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	root := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0, meshNodeIdx}}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc, "JOINTS_0": jAcc, "WEIGHTS_0": wAcc}}}}},
		"skins":       []map[string]any{{"joints": skinJoints, "inverseBindMatrices": ibmAcc}},
		"bufferViews": bvs,
		"accessors":   accs,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
	}
	jb, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	totalLen := 12 + 8 + len(jb) + 8 + bin.Len()
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(bin.Bytes())
	return out.Bytes()
}

func TestRigCheckCLI(t *testing.T) {
	dir := t.TempDir()

	cleanPath := filepath.Join(dir, "clean.glb")
	cleanGLB := buildRigCheckTestGLB(t,
		[][4]uint16{{0, 1, 0, 0}, {1, 0, 0, 0}, {0, 0, 0, 0}},
		[][4]float32{{0.5, 0.5, 0, 0}, {0.8, 0.2, 0, 0}, {1, 0, 0, 0}},
		[]string{"Hips", "Spine"},
	)
	if err := os.WriteFile(cleanPath, cleanGLB, 0o644); err != nil {
		t.Fatalf("write clean glb: %v", err)
	}

	badPath := filepath.Join(dir, "bad.glb")
	badGLB := buildRigCheckTestGLB(t,
		[][4]uint16{{0, 1, 0, 0}, {0, 0, 0, 0}, {1, 1, 0, 0}},
		[][4]float32{{0.3, 0.2, 0, 0}, {0, 0, 0, 0}, {0.6, 0.4, 0, 0}},
		[]string{"Hips", "Spine"},
	)
	if err := os.WriteFile(badPath, badGLB, 0o644); err != nil {
		t.Fatalf("write bad glb: %v", err)
	}

	t.Run("clean_text", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"rigcheck", cleanPath}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("expected exit %d, got %d (stderr=%s)", ExitOK, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "OK") {
			t.Fatalf("expected OK in output, got: %s", stdout.String())
		}
	})

	t.Run("clean_json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"rigcheck", cleanPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("expected exit %d, got %d (stderr=%s)", ExitOK, code, stderr.String())
		}
		var doc struct {
			OK      bool   `json:"ok"`
			Command string `json:"command"`
			Status  string `json:"status"`
			Skins   int    `json:"skins"`
			Joints  int    `json:"joints"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "rigcheck" || doc.Status != "ok" || doc.Skins != 1 || doc.Joints != 2 {
			t.Fatalf("unexpected json doc: %+v", doc)
		}
	})

	t.Run("strict_fail_json", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"rigcheck", badPath, "-strict", "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitFailed {
			t.Fatalf("expected exit %d with -strict on failing rig, got %d", ExitFailed, code)
		}
		var doc struct {
			OK     bool   `json:"ok"`
			Error  string `json:"error"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal strict fail json: %v\nraw: %s", err, stdout.String())
		}
		if doc.OK || doc.Status != "fail" || doc.Error == "" {
			t.Fatalf("unexpected strict fail json: %+v", doc)
		}
	})

	t.Run("non_strict_fail_exits_zero", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"rigcheck", badPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("expected exit %d without -strict, got %d (stderr=%s)", ExitOK, code, stderr.String())
		}
		var doc struct {
			OK     bool   `json:"ok"`
			Status string `json:"status"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if !doc.OK || doc.Status != "fail" {
			t.Fatalf("expected ok=true status=fail, got %+v", doc)
		}
	})

	t.Run("fix_and_recheck_strict", func(t *testing.T) {
		fixedPath := filepath.Join(dir, "fixed.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"rigcheck", badPath, "-fix", "-o", fixedPath, "-strict", "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("expected exit %d after -fix, got %d (stdout=%s stderr=%s)", ExitOK, code, stdout.String(), stderr.String())
		}
		var doc struct {
			OK     bool   `json:"ok"`
			Output string `json:"output"`
			Status string `json:"status"`
			Fixed  *struct {
				RepairedPrimitives int `json:"repairedPrimitives"`
			} `json:"fixed"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal fix json: %v", err)
		}
		if !doc.OK || doc.Status != "ok" || doc.Output != fixedPath || doc.Fixed == nil || doc.Fixed.RepairedPrimitives != 1 {
			t.Fatalf("unexpected fix json doc: %+v", doc)
		}

		// Re-run rigcheck -strict on the written file.
		var reOut, reErr bytes.Buffer
		reCode := Run([]string{"rigcheck", fixedPath, "-strict"}, strings.NewReader(""), &reOut, &reErr)
		if reCode != ExitOK {
			t.Fatalf("recheck -strict expected exit %d, got %d (stdout=%s stderr=%s)", ExitOK, reCode, reOut.String(), reErr.String())
		}
	})

	t.Run("max_bones_and_humanoid", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"rigcheck", cleanPath, "-max-bones", "1", "-humanoid", "-strict", "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitFailed {
			t.Fatalf("expected exit %d when exceeding -max-bones, got %d", ExitFailed, code)
		}
		if !strings.Contains(stdout.String(), "bone_budget_exceeded") || !strings.Contains(stdout.String(), "missing_humanoid_bones") {
			t.Fatalf("expected bone_budget_exceeded and missing_humanoid_bones in JSON: %s", stdout.String())
		}
	})

	t.Run("usage_errors", func(t *testing.T) {
		cases := [][]string{
			{"rigcheck"},
			{"rigcheck", filepath.Join(dir, "foo.obj")},
			{"rigcheck", cleanPath, "-fix"},
			{"rigcheck", cleanPath, "-o", filepath.Join(dir, "out.glb")},
			{"rigcheck", cleanPath, "-fix", "-o", filepath.Join(dir, "out.obj")},
			{"rigcheck", cleanPath, "-max-bones", "0"},
			{"rigcheck", cleanPath, "-tolerance", "0"},
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			code := Run(args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
			}
		}
	})
}
