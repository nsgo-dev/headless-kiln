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

func arespWriteTestGLB(t *testing.T, path string) {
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

	const nKeys = 61
	times := make([]float32, nKeys)
	trans := make([]float32, 0, nKeys*3)
	rot := make([]float32, 0, nKeys*4)
	for i := range nKeys {
		u := float64(i) / float64(nKeys-1)
		times[i] = float32(u)
		trans = append(trans, float32(u), float32(0.25*math.Sin(2*math.Pi*u)), 0)
		half := 0.5 * (math.Pi / 2.0) * u
		rot = append(rot, 0, 0, float32(math.Sin(half)), float32(math.Cos(half)))
	}
	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(trans, "VEC3", 3, false)
	rotAcc := addFloatAcc(rot, "VEC4", 4, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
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
				"name": "run",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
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

func TestAnimResampCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outJSON := filepath.Join(dir, "out_json.glb")
	outText := filepath.Join(dir, "out_text.glb")
	arespWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animresamp", inPath, "-clip", "run", "-fps", "15", "-simplify=false", "-o", outJSON, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                bool    `json:"ok"`
		Command           string  `json:"command"`
		Input             string  `json:"input"`
		Output            string  `json:"output"`
		ClipsProcessed    int     `json:"clipsProcessed"`
		ChannelsProcessed int     `json:"channelsProcessed"`
		KeysBefore        int     `json:"keysBefore"`
		KeysAfter         int     `json:"keysAfter"`
		ReductionPct      float64 `json:"reductionPct"`
		FPS               float64 `json:"fps"`
		ClipReports       []struct {
			Name       string  `json:"name"`
			Duration   float64 `json:"duration"`
			Channels   int     `json:"channels"`
			KeysBefore int     `json:"keysBefore"`
			KeysAfter  int     `json:"keysAfter"`
		} `json:"clipReports"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animresamp" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.ClipsProcessed != 1 || resp.ChannelsProcessed != 2 {
		t.Fatalf("counts = clips:%d channels:%d, want 1/2", resp.ClipsProcessed, resp.ChannelsProcessed)
	}
	if resp.KeysBefore != 122 || resp.KeysAfter != 32 {
		t.Fatalf("keys = %d -> %d, want 122 -> 32", resp.KeysBefore, resp.KeysAfter)
	}
	if resp.FPS != 15 {
		t.Fatalf("fps = %g, want 15", resp.FPS)
	}
	if len(resp.ClipReports) != 1 || resp.ClipReports[0].Name != "run" {
		t.Fatalf("clipReports = %+v", resp.ClipReports)
	}

	outBytes, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 {
		t.Fatalf("unexpected output animations: %d", len(doc.Animations))
	}

	// Text mode with default -simplify=true and custom tolerances.
	code, stdout, stderr = clitest1.RunCapture(t, "animresamp", inPath, "-pos-tol", "0.005", "-rot-tol-deg", "0.5", "-o", outText)
	if code != clicore.ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animresamp:") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected stdout:\n%s", stdout)
	}
}

func TestAnimResampCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	arespWriteTestGLB(t, inPath)

	// Missing -o
	if code, _, _ := clitest1.RunCapture(t, "animresamp", inPath); code != clicore.ExitUsage {
		t.Errorf("missing -o exit=%d, want %d", code, clicore.ExitUsage)
	}
	// Negative -fps
	if code, _, _ := clitest1.RunCapture(t, "animresamp", inPath, "-fps", "-5", "-o", outPath); code != clicore.ExitUsage {
		t.Errorf("negative -fps exit=%d, want %d", code, clicore.ExitUsage)
	}
	// Unknown clip in JSON mode
	code, stdout, _ := clitest1.RunCapture(t, "animresamp", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Errorf("missing clip exit=%d, want %d", code, clicore.ExitFailed)
	}
	var env struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("json error envelope parse failed: %v\n%s", err, stdout)
	}
	if env.OK || !strings.Contains(env.Error, "missing") {
		t.Errorf("unexpected error envelope: %+v", env)
	}
}
