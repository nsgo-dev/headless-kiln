package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type maskDoc struct {
	OK              bool     `json:"ok"`
	Error           string   `json:"error"`
	File            string   `json:"file"`
	Mode            string   `json:"mode"`
	Bones           []string `json:"bones"`
	TrianglesBefore int      `json:"trianglesBefore"`
	TrianglesAfter  int      `json:"trianglesAfter"`
	VerticesAfter   int      `json:"verticesAfter"`
}

func runMask(t *testing.T, args ...string) (int, maskDoc, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"mask"}, args...), nil, &stdout, &stderr)
	var doc maskDoc
	if code != ExitUsage {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s\n%s", err, stdout.String(), stderr.String())
		}
	}
	return code, doc, stderr.String()
}

func TestMaskCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rig.glb")
	// Two triangles: the first weighted to Root, the second to Spine.
	glb := buildRigCheckTestGLB(t,
		[][4]uint16{{0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}},
		[][4]float32{{1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}},
		[]string{"Root", "Spine"},
	)
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"armature", []string{"-bones", "Root"}},
		{"vertex group inverted", []string{"-group", "joint:Spine", "-invert"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			code, doc, stderr := runMask(t, append([]string{in, "-o", out, "-json"}, tc.args...)...)
			if code != ExitOK || !doc.OK {
				t.Fatalf("exit %d: %+v %s", code, doc, stderr)
			}
			if doc.TrianglesBefore != 2 || doc.TrianglesAfter != 1 || doc.VerticesAfter != 3 {
				t.Fatalf("report %+v", doc)
			}
			// The kept half reads back, still skinned, and masks to nothing on the other joint.
			code, again, _ := runMask(t, out, "-bones", "Spine", "-o", filepath.Join(dir, "again.glb"), "-json")
			if code == ExitOK || again.OK || again.TrianglesBefore != 1 || again.TrianglesAfter != 0 {
				t.Fatalf("remasking: exit %d %+v", code, again)
			}
		})
	}

	for _, args := range [][]string{
		{in},
		{in, "-group", "joint:Root", "-bones", "Root"},
		{in, "-group", "joint:Root", "-children"},
		{in, "-bones", "Root", "-threshold", "1"},
		{in, "-bones", "Root", "-o", filepath.Join(dir, "x.obj")},
	} {
		if code, _, _ := runMask(t, args...); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}

	code, doc, _ := runMask(t, in, "-bones", "Tail", "-json")
	if code == ExitOK || doc.OK || doc.Error == "" {
		t.Fatalf("unknown bone: exit %d %+v", code, doc)
	}
}
