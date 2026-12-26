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

func ablnWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1}, "SCALAR", 1, true)
	half90 := float32(math.Sin(math.Pi / 4))
	cos90 := float32(math.Cos(math.Pi / 4))

	idleLegT := addFloatAcc([]float32{0, 0, 0, 0, 0, 0}, "VEC3", 3, false)
	idleLegR := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1}, "VEC4", 4, false)
	idleArmT := addFloatAcc([]float32{0, 1, 0, 0, 1, 0}, "VEC3", 3, false)
	idleArmR := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1}, "VEC4", 4, false)

	walkLegT := addFloatAcc([]float32{2, 0, 0, 2, 0, 0}, "VEC3", 3, false)
	walkLegR := addFloatAcc([]float32{0, half90, 0, cos90, 0, half90, 0, cos90}, "VEC4", 4, false)
	walkArmT := addFloatAcc([]float32{0, 3, 0, 0, 3, 0}, "VEC3", 3, false)
	walkArmR := addFloatAcc([]float32{0, half90, 0, cos90, 0, half90, 0, cos90}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Leg_L", "mesh": 0, "children": []int{1}},
			{"name": "Arm_R"},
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
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": idleLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleArmR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": walkLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkArmR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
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

func TestAnimBlendCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outHalf := filepath.Join(dir, "half.glb")
	outMix := filepath.Join(dir, "mix.glb")
	ablnWriteTestGLB(t, inPath)

	// By index, with JSON output.
	code, stdout, stderr := clitest1.RunCapture(t, "animblend", inPath, "-clip-a", "0", "-clip-b", "1", "-weight", "0.5", "-fps", "20", "-o", outHalf, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mix exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		ClipA           string  `json:"clipA"`
		ClipB           string  `json:"clipB"`
		OutName         string  `json:"outName"`
		Duration        float64 `json:"duration"`
		Channels        int     `json:"channels"`
		Keyframes       int     `json:"keyframes"`
		TotalAnimations int     `json:"totalAnimations"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animblend" || resp.ClipA != "idle" || resp.ClipB != "walk" || resp.OutName != "idle_mix_walk" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if math.Abs(resp.Duration-1) > 1e-5 || resp.Channels != 4 || resp.TotalAnimations != 3 {
		t.Fatalf("unexpected metrics: %+v", resp)
	}

	// Mix with mask-prefix and text output.
	code, stdout, stderr = clitest1.RunCapture(t, "animblend", inPath, "-weight", "0.5", "-joints", "Arm*", "-name", "upper_blend", "-o", outMix)
	if code != clicore.ExitOK {
		t.Fatalf("mix exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "upper_blend") || !strings.Contains(stdout, "wrote") {
		t.Fatalf("unexpected stdout: %s", stdout)
	}

	raw, err := os.ReadFile(outMix)
	if err != nil {
		t.Fatalf("read mix output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load mix output: %v", err)
	}
	if len(doc.Animations) != 3 || doc.Animations[2].Name != "upper_blend" {
		t.Fatalf("unexpected animations: %d", len(doc.Animations))
	}
}

func TestAnimBlendCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	ablnWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animblend", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// The crossfade moved to animconcat: its flags, and a call that relied on it being the default, name it.
	for _, args := range [][]string{{"-mode", "crossfade"}, {"-blend-sec", "0.4"}, {}} {
		code, _, stderr = clitest1.RunCapture(t, append([]string{"animblend", inPath, "-o", outPath}, args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "kiln animconcat") {
			t.Fatalf("crossfade %v: code=%d stderr=%s", args, code, stderr)
		}
	}

	// Out-of-range weight -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animblend", inPath, "-weight", "1.5", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-weight") {
		t.Fatalf("invalid weight: code=%d stderr=%s", code, stderr)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	missing := filepath.Join(dir, "missing.glb")
	code, stdout, _ := clitest1.RunCapture(t, "animblend", missing, "-weight", "0.5", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing input: code=%d want %d", code, clicore.ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("expected error json, got %+v", failDoc)
	}
}
