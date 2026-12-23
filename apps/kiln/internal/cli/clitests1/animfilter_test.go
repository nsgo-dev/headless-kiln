package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func afltWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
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
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	tAcc := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{0, 0, 0, 0, 1, 0, 0, 0, 0}, "VEC3", 3, false)
	rotAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0.258819, 0, 0.965926, 0, 0, 0, 1}, "VEC4", 4, false)
	scaleAcc := addFloatAcc([]float32{1, 1, 1, 1.2, 1.2, 1.2, 1, 1, 1}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "children": []int{1, 3}},
			{"name": "Spine", "children": []int{2}},
			{"name": "RightArm"},
			{"name": "LeftLeg"},
		},
		"meshes": []map[string]any{
			{
				"name": "Mesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "run",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": scaleAcc, "interpolation": "STEP"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 2, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 3, "path": "rotation"}},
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

func TestAnimFilterCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outJSON := filepath.Join(dir, "upper_json.glb")
	outText := filepath.Join(dir, "upper_text.glb")
	afltWriteTestGLB(t, inPath)

	// 1. JSON mode with -include, -include-descendants, -append, -name.
	code, stdout, stderr := clitest1.RunCapture(t, "animfilter", inPath,
		"-clip", "run",
		"-name", "run_upper",
		"-joints", "Spine",
		"-joints-descendants",
		"-append",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animfilter json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK              bool   `json:"ok"`
		Command         string `json:"command"`
		Output          string `json:"output"`
		TotalAnimations int    `json:"totalAnimations"`
		KeptChannels    int    `json:"keptChannels"`
		RemovedChannels int    `json:"removedChannels"`
		Clips           []struct {
			SourceClip       string   `json:"sourceClip"`
			OutputClip       string   `json:"outputClip"`
			OriginalChannels int      `json:"originalChannels"`
			KeptChannels     int      `json:"keptChannels"`
			RemovedChannels  int      `json:"removedChannels"`
			KeptNodes        []string `json:"keptNodes"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animfilter" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.TotalAnimations != 2 || resp.KeptChannels != 2 || resp.RemovedChannels != 2 {
		t.Fatalf("unexpected totals: %+v", resp)
	}
	if len(resp.Clips) != 1 || resp.Clips[0].OutputClip != "run_upper" {
		t.Fatalf("unexpected clip report: %+v", resp.Clips)
	}
	if !slices.Equal(resp.Clips[0].KeptNodes, []string{"RightArm", "Spine"}) {
		t.Fatalf("keptNodes = %v, want [RightArm Spine]", resp.Clips[0].KeptNodes)
	}

	glbBytes, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 2 || doc.Animations[1].Name != "run_upper" {
		t.Fatalf("expected 2 animations with run_upper, got %d", len(doc.Animations))
	}

	// 2. Text mode with -paths rotation and -exclude.
	code, stdout, stderr = clitest1.RunCapture(t, "animfilter", inPath,
		"-joints-exclude", "*leg*",
		"-channels", "rotation",
		"-o", outText,
	)
	if code != clicore.ExitOK {
		t.Fatalf("animfilter text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animfilter:") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text stdout: %s", stdout)
	}
}

func TestAnimFilterCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "out.glb")
	afltWriteTestGLB(t, inPath)

	// Missing -o.
	code, _, _ := clitest1.RunCapture(t, "animfilter", inPath)
	if code != clicore.ExitUsage {
		t.Fatalf("missing -o exit=%d, want ExitUsage", code)
	}

	// Invalid -paths.
	code, _, _ = clitest1.RunCapture(t, "animfilter", inPath, "-channels", "bogus", "-o", outPath)
	if code != clicore.ExitUsage {
		t.Fatalf("invalid -paths exit=%d, want ExitUsage", code)
	}

	// Empty result without -allow-empty fails with ExitFailed and JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animfilter", inPath, "-joints", "NoSuchBone", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("empty filter exit=%d, want ExitFailed", code)
	}
	var errResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errResp); err != nil {
		t.Fatalf("unmarshal error json: %v\nstdout=%s", err, stdout)
	}
	if errResp.OK || !strings.Contains(errResp.Error, "0 channels") {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}
