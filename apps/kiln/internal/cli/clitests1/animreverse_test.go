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

func arevWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.0, 0.25, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 3, 0, 0}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Door", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "DoorMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "open",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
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

func TestAnimReverseCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "door.glb")
	outJSON := filepath.Join(dir, "pingpong.glb")
	outText := filepath.Join(dir, "close.glb")
	arevWriteTestGLB(t, inPath)

	// 1. JSON mode: -pingpong -append -name open_loop.
	code, stdout, stderr := clitest1.RunCapture(t, "animreverse", inPath, "-clip", "open", "-pingpong", "-append", "-name", "open_loop", "-o", outJSON, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animreverse json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK              bool   `json:"ok"`
		Command         string `json:"command"`
		PingPong        bool   `json:"pingPong"`
		Append          bool   `json:"append"`
		TotalAnimations int    `json:"totalAnimations"`
		ClipsProcessed  int    `json:"clipsProcessed"`
		Clips           []struct {
			SourceClip       string  `json:"sourceClip"`
			OutputClip       string  `json:"outputClip"`
			OriginalDuration float64 `json:"originalDuration"`
			OutputDuration   float64 `json:"outputDuration"`
			KeyframesBefore  int     `json:"keyframesBefore"`
			KeyframesAfter   int     `json:"keyframesAfter"`
			PingPong         bool    `json:"pingPong"`
			Appended         bool    `json:"appended"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animreverse" || !resp.PingPong || !resp.Append || resp.TotalAnimations != 2 || len(resp.Clips) != 1 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	cr := resp.Clips[0]
	if cr.SourceClip != "open" || cr.OutputClip != "open_loop" || cr.OriginalDuration != 1.0 || cr.OutputDuration != 2.0 || cr.KeyframesBefore != 3 || cr.KeyframesAfter != 5 {
		t.Fatalf("unexpected clip report: %+v", cr)
	}

	// 2. Text mode: in-place reverse.
	code, stdout, stderr = clitest1.RunCapture(t, "animreverse", inPath, "-o", outText)
	if code != clicore.ExitOK {
		t.Fatalf("animreverse text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animreverse: mode=reverse") || !strings.Contains(stdout, "wrote") {
		t.Fatalf("unexpected stdout: %s", stdout)
	}
	raw, err := os.ReadFile(outText)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Original [0, 0.25, 1.0] -> reversed [0, 0.75, 1.0] with values [3, 1, 0].
	ch := doc.Animations[0].Channels[0]
	if math.Abs(float64(ch.Times[1]-0.75)) > 1e-5 || math.Abs(float64(ch.Values[0]-3.0)) > 1e-5 {
		t.Fatalf("unexpected reversed channel: times=%v vals=%v", ch.Times, ch.Values)
	}
}

func TestAnimReverseCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "door.glb")
	outPath := filepath.Join(dir, "out.glb")
	arevWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animreverse", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Non-.glb input -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animreverse", filepath.Join(dir, "door.txt"), "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, ".glb") {
		t.Fatalf("bad ext: code=%d stderr=%s", code, stderr)
	}

	// Missing clip -> ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animreverse", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing clip: code=%d want %d", code, clicore.ExitFailed)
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
