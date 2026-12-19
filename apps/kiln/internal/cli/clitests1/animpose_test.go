package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func aposWriteTestGLB(t *testing.T, path string) {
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
	walkTimes := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{
		0, 0, 0,
		2, 0, 0,
		4, 0, 0,
	}, "VEC3", 3, false)

	idleTimes := addFloatAcc([]float32{0.0, 2.0}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 1, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimes, "output": idleTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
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

func TestAnimPoseCLIClipAndRestModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outClip := filepath.Join(dir, "pose_clip.glb")
	outReplace := filepath.Join(dir, "pose_replace.glb")
	outRest := filepath.Join(dir, "pose_rest.glb")
	aposWriteTestGLB(t, inPath)

	// Default clip mode with -phase 0.5 and -json.
	code, stdout, stderr := clitest1.RunCapture(t, "animpose", inPath, "-clip", "walk", "-phase", "0.5", "-o", outClip, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animpose clip exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		SourceClip      string  `json:"sourceClip"`
		SampleTime      float64 `json:"sampleTime"`
		SamplePhase     float64 `json:"samplePhase"`
		Mode            string  `json:"mode"`
		OutputClip      string  `json:"outputClip"`
		Append          bool    `json:"append"`
		ChannelsPosed   int     `json:"channelsPosed"`
		NodesPosed      int     `json:"nodesPosed"`
		TotalAnimations int     `json:"totalAnimations"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animpose" || resp.Mode != "clip" || resp.SourceClip != "walk" || resp.OutputClip != "walk_pose" || !resp.Append || resp.TotalAnimations != 3 {
		t.Fatalf("unexpected json response: %+v", resp)
	}
	if math.Abs(resp.SampleTime-0.5) > 1e-5 || math.Abs(resp.SamplePhase-0.5) > 1e-5 {
		t.Fatalf("unexpected sample time/phase: %+v", resp)
	}

	// Clip mode with -append=false, -name, -duration, text output.
	code, stdout, stderr = clitest1.RunCapture(t, "animpose", inPath, "-clip", "idle", "-time", "1.0", "-name", "aim_idle", "-duration", "0.05", "-append=false", "-o", outReplace)
	if code != clicore.ExitOK {
		t.Fatalf("animpose replace exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "aim_idle") || !strings.Contains(stdout, "total=1") {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}

	// Rest mode with -strip-anims.
	code, stdout, stderr = clitest1.RunCapture(t, "animpose", inPath, "-clip", "walk", "-phase", "0.5", "-mode", "rest", "-strip-anims", "-o", outRest)
	if code != clicore.ExitOK {
		t.Fatalf("animpose rest exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "mode=rest") || !strings.Contains(stdout, "stripAnims=true") || !strings.Contains(stdout, "total=0") {
		t.Fatalf("unexpected rest output:\n%s", stdout)
	}
	b, err := os.ReadFile(outRest)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 0 {
		t.Fatalf("expected 0 animations, got %d", len(doc.Animations))
	}
	if math.Abs(float64(doc.Nodes[0].Translation.X)-2.0) > 1e-4 {
		t.Fatalf("Root.Translation.X = %v, want 2.0", doc.Nodes[0].Translation.X)
	}
}

func TestAnimPoseCLIUsageAndError(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	aposWriteTestGLB(t, inPath)

	if code, _, _ := clitest1.RunCapture(t, "animpose", inPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing -o, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "animpose", inPath, "-time", "0.2", "-phase", "0.5", "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for mutually exclusive -time and -phase, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "animpose", inPath, "-phase", "1.5", "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for -phase 1.5, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "animpose", inPath, "-mode", "bad", "-o", outPath); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for bad mode, got %d", code)
	}

	code, stdout, _ := clitest1.RunCapture(t, "animpose", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed for missing clip, got %d", code)
	}
	var errResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errResp); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout)
	}
	if errResp.OK || !strings.Contains(errResp.Error, "missing") {
		t.Fatalf("unexpected error response: %+v", errResp)
	}
}
