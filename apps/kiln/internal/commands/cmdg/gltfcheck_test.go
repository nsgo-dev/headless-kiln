package cmdg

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

// gltfcheckTriangle writes a GLB of one triangle whose POSITION accessor declares min as given.
func gltfcheckTriangle(t *testing.T, dir, name string, minX float64) string {
	t.Helper()
	var bin []byte
	for _, f := range []float32{1, 0, 0, 0, 1, 0, 0, 0, 1} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
	}
	bin = append(bin, 0, 0, 1, 0, 2, 0, 0, 0)
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []any{map[string]any{"byteLength": 42}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 36, "target": 34962}, map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 6, "target": 34963}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float64{minX, 0, 0}, "max": []float64{1, 1, 1}},
			map[string]any{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"},
		},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "indices": 1}}}},
		"nodes":  []any{map[string]any{"mesh": 0}},
		"scenes": []any{map[string]any{"nodes": []any{0}}},
		"scene":  0,
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var out bytes.Buffer
	out.WriteString("glTF")
	for _, v := range []uint32{2, uint32(12 + 8 + len(js) + 8 + len(bin)), uint32(len(js)), 0x4E4F534A} {
		binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write(js)
	for _, v := range []uint32{uint32(len(bin)), 0x004E4942} {
		binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write(bin)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGltfcheckCLI(t *testing.T) {
	dir := t.TempDir()
	good := gltfcheckTriangle(t, dir, "good.glb", 0)
	bad := gltfcheckTriangle(t, dir, "bad.glb", -1)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gltfcheck", good}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("valid file: exit %d; stdout %s stderr %s", code, stdout.String(), stderr.String())
	}
	if want := good + ": 0 errors, 0 warnings, 0 infos, 0 hints\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gltfcheck", good, bad}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid file: exit %d, want %d", code, ExitFailed)
	}
	if !strings.Contains(stdout.String(), "error   ACCESSOR_MIN_MISMATCH /accessors/0/min/0") || !strings.Contains(stderr.String(), "1 error(s) in 1 of 2 file(s)") {
		t.Errorf("stdout %q stderr %q", stdout.String(), stderr.String())
	}

	stdout.Reset()
	if code := Run([]string{"gltfcheck", "-json", bad}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("-json invalid file: exit %d", code)
	}
	var doc struct {
		OK    bool `json:"ok"`
		Files []struct {
			URI    string `json:"uri"`
			Issues struct {
				NumErrors int `json:"numErrors"`
				Messages  []struct {
					Code     string `json:"code"`
					Severity int    `json:"severity"`
					Pointer  string `json:"pointer"`
				} `json:"messages"`
			} `json:"issues"`
			Info struct {
				DrawCallCount int `json:"drawCallCount"`
			} `json:"info"`
		} `json:"files"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("-json output: %v\n%s", err, stdout.String())
	}
	if doc.OK || len(doc.Files) != 1 || doc.Files[0].Issues.NumErrors != 1 || doc.Files[0].Issues.Messages[0].Code != "ACCESSOR_MIN_MISMATCH" || doc.Files[0].Info.DrawCallCount != 1 {
		t.Errorf("-json document = %s", stdout.String())
	}

	if code := Run([]string{"gltfcheck", "-ignore", "ACCESSOR_MIN_MISMATCH", bad}, nil, &stdout, &stderr); code != ExitOK {
		t.Errorf("-ignore of the only error: exit %d", code)
	}
	if code := Run([]string{"gltfcheck", "-ignore", "NOT_A_CODE", bad}, nil, &stdout, &stderr); code != ExitUsage {
		t.Errorf("-ignore of an unknown code: exit %d, want %d", code, ExitUsage)
	}
	if code := Run([]string{"gltfcheck", "-max-severity", "loud", good}, nil, &stdout, &stderr); code != ExitUsage {
		t.Errorf("bad -max-severity: exit %d, want %d", code, ExitUsage)
	}
	if code := Run([]string{"gltfcheck"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Errorf("no files: exit %d, want %d", code, ExitUsage)
	}
	stdout.Reset()
	if code := Run([]string{"gltfcheck", "-json", filepath.Join(dir, "missing.glb")}, nil, &stdout, &stderr); code != ExitFailed || !strings.Contains(stdout.String(), `"code": "IO_ERROR"`) {
		t.Errorf("missing file: exit %d, stdout %s", code, stdout.String())
	}
}
