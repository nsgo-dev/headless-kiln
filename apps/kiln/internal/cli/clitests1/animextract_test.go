package clitests1

import (
	"bytes"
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

func aextWriteCLITestGLB(t *testing.T, path string) {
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

	meshPos := make([]float32, 3*200)
	posAcc := addFloatAcc(meshPos, "VEC3", 3, false)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	imgOff := len(bin)
	bin = append(bin, bytes.Repeat([]byte{0xAA}, 1024)...)
	imgBV := len(bufferViews)
	bufferViews = append(bufferViews, map[string]any{
		"buffer":     0,
		"byteOffset": imgOff,
		"byteLength": 1024,
	})

	tAcc := addFloatAcc([]float32{0.25, 0.75, 1.25}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{0, 0, 0, 0, 1, 0, 0, 0, 0}, "VEC3", 3, false)
	rotAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0.258819, 0, 0.965926, 0, 0, 0, 1}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "children": []int{1}},
			{"name": "Spine"},
		},
		"materials": []map[string]any{{"name": "Mat0"}},
		"images":    []map[string]any{{"bufferView": imgBV, "mimeType": "image/png"}},
		"meshes": []map[string]any{
			{
				"name": "Mesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": rotAcc, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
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

func TestAnimExtractCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outJSON := filepath.Join(dir, "upper_json.glb")
	outText := filepath.Join(dir, "lower_text.glb")
	aextWriteCLITestGLB(t, inPath)

	// 1. JSON mode with -clip, -mask, -strip-meshes, -zero-start, -rename.
	code, stdout, stderr := clitest1.RunCapture(t, "animextract", inPath,
		"-clip", "walk",
		"-mask", "Spine",
		"-channels", "rotation",
		"-strip-meshes",
		"-zero-start",
		"-rename", "walk_upper",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animextract json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var payload struct {
		OK             bool    `json:"ok"`
		Command        string  `json:"command"`
		ClipsBefore    int     `json:"clipsBefore"`
		ClipsAfter     int     `json:"clipsAfter"`
		ChannelsBefore int     `json:"channelsBefore"`
		ChannelsAfter  int     `json:"channelsAfter"`
		MeshesStripped int     `json:"meshesStripped"`
		InputBytes     int     `json:"inputBytes"`
		OutputBytes    int     `json:"outputBytes"`
		Duration       float64 `json:"duration"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !payload.OK || payload.Command != "animextract" {
		t.Fatalf("unexpected header: %+v", payload)
	}
	if payload.ClipsBefore != 2 || payload.ClipsAfter != 1 {
		t.Fatalf("unexpected clip counts: %+v", payload)
	}
	if payload.ChannelsBefore != 3 || payload.ChannelsAfter != 1 {
		t.Fatalf("unexpected channel counts: %+v", payload)
	}
	if payload.MeshesStripped != 1 {
		t.Fatalf("MeshesStripped=%d, want 1", payload.MeshesStripped)
	}
	if payload.OutputBytes >= payload.InputBytes {
		t.Fatalf("expected OutputBytes (%d) < InputBytes (%d)", payload.OutputBytes, payload.InputBytes)
	}
	if math.Abs(payload.Duration-1.0) > 1e-4 {
		t.Fatalf("Duration=%v, want 1.0", payload.Duration)
	}

	rawOut, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(rawOut, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 0 || len(doc.Animations) != 1 || doc.Animations[0].Name != "walk_upper" {
		t.Fatalf("unexpected output GLB: meshes=%d anims=%d", len(doc.Meshes), len(doc.Animations))
	}

	// 2. Text mode with -invert-mask.
	code, stdout, stderr = clitest1.RunCapture(t, "animextract", inPath,
		"-clip", "walk",
		"-mask", "Spine",
		"-invert-mask",
		"-o", outText,
	)
	if code != clicore.ExitOK {
		t.Fatalf("animextract text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animextract: clips=2->1") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text output: %s", stdout)
	}
}

func TestAnimExtractCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "out.glb")
	aextWriteCLITestGLB(t, inPath)

	// Missing -o -> ExitUsage.
	code, _, _ := clitest1.RunCapture(t, "animextract", inPath)
	if code != clicore.ExitUsage {
		t.Fatalf("missing -o: exit=%d, want %d", code, clicore.ExitUsage)
	}

	// Bad input extension -> ExitUsage.
	code, _, _ = clitest1.RunCapture(t, "animextract", filepath.Join(dir, "rig.obj"), "-o", outPath)
	if code != clicore.ExitUsage {
		t.Fatalf("non-glb input: exit=%d, want %d", code, clicore.ExitUsage)
	}

	// Runtime error in JSON mode -> ExitFailed with ok=false JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animextract", inPath, "-clip", "nonexistent", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing clip: exit=%d, want %d", code, clicore.ExitFailed)
	}
	var errPayload struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errPayload); err != nil {
		t.Fatalf("unmarshal error json: %v\nstdout=%s", err, stdout)
	}
	if errPayload.OK || !strings.Contains(errPayload.Error, "not found") {
		t.Fatalf("unexpected error payload: %+v", errPayload)
	}
}
