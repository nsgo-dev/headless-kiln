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

func manmTestWriteMorphGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addVec3 := func(vals []float32) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		accIdx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / 3,
			"type":          "VEC3",
		})
		return accIdx
	}

	posAcc := addVec3([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0})
	t0Acc := addVec3([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0})
	t1Acc := addVec3([]float32{0, 0.2, 0, 0, 0.2, 0, 0, 0.2, 0})

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Head", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name":    "Face",
				"weights": []float32{0, 0},
				"extras":  map[string]any{"targetNames": []string{"blink", "smile"}},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": t0Acc},
							{"POSITION": t1Acc},
						},
					},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMorphAnimCLISuccessAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "face.glb")
	outPath := filepath.Join(dir, "face_anim.glb")
	manmTestWriteMorphGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"morphanim", inPath,
		"-clip", "happy",
		"-target", "smile",
		"-curve", "breathe",
		"-duration", "2.0",
		"-fps", "10",
		"-amp", "0.9",
		"-cycles", "1",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var parsed struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		Clip            string  `json:"clip"`
		TargetIndex     int     `json:"targetIndex"`
		TargetName      string  `json:"targetName"`
		TargetCount     int     `json:"targetCount"`
		Curve           string  `json:"curve"`
		Keyframes       int     `json:"keyframes"`
		TotalAnimations int     `json:"totalAnimations"`
		Duration        float64 `json:"duration"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("json.Unmarshal: %v\n%s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "morphanim" || parsed.Clip != "happy" || parsed.TargetIndex != 1 || parsed.TargetName != "smile" || parsed.TargetCount != 2 || parsed.TotalAnimations != 1 {
		t.Fatalf("unexpected json response: %+v", parsed)
	}

	// Append a second clip using -curve keys and -replace=false.
	outPath2 := filepath.Join(dir, "face_anim2.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"morphanim", outPath,
		"-clip", "wink",
		"-target", "0",
		"-curve", "keys",
		"-keys", "0:0,0.5:1,1.0:0",
		"-duration", "1.0",
		"-fps", "10",
		"-o", outPath2,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("keys exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "animations=2") {
		t.Fatalf("expected animations=2 in stdout, got %q", stdout.String())
	}

	b, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(doc.Animations))
	}
}

func TestMorphAnimCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "face.glb")
	outPath := filepath.Join(dir, "out.glb")
	manmTestWriteMorphGLB(t, inPath)

	badArgs := [][]string{
		{"morphanim"},
		{"morphanim", inPath},
		{"morphanim", inPath, "-o", outPath, "-curve", "bogus"},
		{"morphanim", inPath, "-o", outPath, "-curve", "keys"},
		{"morphanim", inPath, "-o", outPath, "-curve", "breathe", "-keys", "0:0,1:1"},
		{"morphanim", inPath, "-o", outPath, "-amp", "1.5"},
	}
	for _, args := range badArgs {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
