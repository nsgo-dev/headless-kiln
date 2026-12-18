package cmdg

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func glbbTestWriteSampleGLB(t *testing.T, dir, name string, primCount int) string {
	t.Helper()
	posBytes := make([]byte, 8*12)
	idxBytes := make([]byte, 36*2)
	bin := append(append([]byte(nil), posBytes...), idxBytes...)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	prims := make([]map[string]any, 0, primCount)
	for i := 0; i < primCount; i++ {
		prims = append(prims, map[string]any{
			"attributes": map[string]any{"POSITION": 0},
			"indices":    1,
			"material":   0,
		})
	}

	doc := map[string]any{
		"asset":   map[string]any{"version": "2.0"},
		"buffers": []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": len(posBytes)},
			{"buffer": 0, "byteOffset": len(posBytes), "byteLength": len(idxBytes)},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": 8, "type": "VEC3"},
			{"bufferView": 1, "componentType": 5123, "count": 36, "type": "SCALAR"},
		},
		"meshes":    []map[string]any{{"name": "Box", "primitives": prims}},
		"materials": []map[string]any{{"name": "Mat0"}},
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal glTF json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, 0x20)
	}

	totalLen := 12 + 8 + len(jsonBytes) + 8 + len(bin)
	glb := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(glb[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(glb[4:8], 2)
	binary.LittleEndian.PutUint32(glb[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(glb[pos:pos+4], uint32(len(jsonBytes)))
	binary.LittleEndian.PutUint32(glb[pos+4:pos+8], 0x4E4F534A)
	pos += 8
	copy(glb[pos:], jsonBytes)
	pos += len(jsonBytes)

	binary.LittleEndian.PutUint32(glb[pos:pos+4], uint32(len(bin)))
	binary.LittleEndian.PutUint32(glb[pos+4:pos+8], 0x004E4942)
	pos += 8
	copy(glb[pos:], bin)

	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
	return p
}

func TestGLBBudgetCLI(t *testing.T) {
	dir := t.TempDir()
	glbPath := glbbTestWriteSampleGLB(t, dir, "box.glb", 1)

	// 1. Human-readable pass on mobile.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"glbbudget", "-profile", "mobile", glbPath}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("glbbudget mobile exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "PASS") {
		t.Fatalf("expected PASS in output, got: %s", stdout.String())
	}

	// 2. JSON pass on default profile (web).
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"glbbudget", "-json", glbPath}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("glbbudget -json exit=%d, stderr=%s", code, stderr.String())
	}
	var passDoc struct {
		OK        bool   `json:"ok"`
		Command   string `json:"command"`
		Profile   string `json:"profile"`
		Triangles int    `json:"triangles"`
		DrawCalls int    `json:"drawCalls"`
		Pass      bool   `json:"pass"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &passDoc); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
	}
	if !passDoc.OK || passDoc.Command != "glbbudget" || passDoc.Profile != "web" || !passDoc.Pass || passDoc.Triangles != 12 || passDoc.DrawCalls != 1 {
		t.Fatalf("unexpected pass JSON: %+v", passDoc)
	}

	// 3. Budget violation without -strict still exits 0, reports pass=false.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"glbbudget", "-max-tris", "6", "-json", glbPath}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("glbbudget non-strict violation exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	var nonStrictDoc struct {
		OK         bool `json:"ok"`
		Pass       bool `json:"pass"`
		Violations []struct {
			Metric string `json:"metric"`
		} `json:"violations"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &nonStrictDoc); err != nil {
		t.Fatalf("unmarshal non-strict json: %v", err)
	}
	if !nonStrictDoc.OK || nonStrictDoc.Pass || len(nonStrictDoc.Violations) != 1 || nonStrictDoc.Violations[0].Metric != "triangles" {
		t.Fatalf("unexpected non-strict JSON: %+v", nonStrictDoc)
	}

	// 4. Budget violation with -strict exits non-zero.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"glbbudget", "-max-tris", "6", "-strict", "-json", glbPath}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("glbbudget -strict violation exit=%d, want %d", code, ExitFailed)
	}
	var strictDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
		Pass  bool   `json:"pass"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &strictDoc); err != nil {
		t.Fatalf("unmarshal strict json: %v", err)
	}
	if strictDoc.OK || strictDoc.Pass || strictDoc.Error == "" {
		t.Fatalf("unexpected strict JSON: %+v", strictDoc)
	}
}

func TestGLBBudgetCLIUsageAndErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer

	// Missing positional arg.
	if code := Run([]string{"glbbudget"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing arg exit=%d, want %d", code, ExitUsage)
	}

	// Invalid profile.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"glbbudget", "-profile", "unknown", "a.glb"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid profile exit=%d, want %d", code, ExitUsage)
	}

	// Negative override.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"glbbudget", "-max-tris", "-1", "a.glb"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("negative max-tris exit=%d, want %d", code, ExitUsage)
	}

	// Non-existent file.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"glbbudget", filepath.Join(t.TempDir(), "missing.glb")}, strings.NewReader(""), &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing file exit=%d, want %d", code, ExitFailed)
	}
}
