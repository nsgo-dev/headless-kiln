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

func astrWriteTestGLB(t *testing.T, path string) {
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
	t4 := addFloatAcc([]float32{0, 0.25, 0.5, 1.0}, "SCALAR", 1, true)
	constScale := addFloatAcc([]float32{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, "VEC3", 3, false)
	unnormRot := addFloatAcc([]float32{0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 2}, "VEC4", 4, false)
	activeTrans := addFloatAcc([]float32{0, 0, 0, 0, 0, 1, 0, 0, 2, 0, 0, 3}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Spine"},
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
					{"input": t4, "output": constScale, "interpolation": "LINEAR"},
					{"input": t4, "output": unnormRot, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": t4, "output": activeTrans, "interpolation": "LINEAR"},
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

func TestAnimStripCLIBasicAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "stripped.glb")
	astrWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animstrip", inPath, "-keep-clips", "idle", "-drop-scale", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                        bool   `json:"ok"`
		Command                   string `json:"command"`
		ClipsBefore               int    `json:"clipsBefore"`
		ClipsAfter                int    `json:"clipsAfter"`
		ChannelsBefore            int    `json:"channelsBefore"`
		ChannelsAfter             int    `json:"channelsAfter"`
		KeysBefore                int    `json:"keysBefore"`
		KeysAfter                 int    `json:"keysAfter"`
		ScaleChannelsDropped      int    `json:"scaleChannelsDropped"`
		ConstantChannelsCollapsed int    `json:"constantChannelsCollapsed"`
		QuatsNormalized           int    `json:"quatsNormalized"`
		BytesBefore               int    `json:"bytesBefore"`
		BytesAfter                int    `json:"bytesAfter"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animstrip" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.ClipsBefore != 2 || resp.ClipsAfter != 1 {
		t.Fatalf("clips: %d -> %d, want 2 -> 1", resp.ClipsBefore, resp.ClipsAfter)
	}
	if resp.ScaleChannelsDropped != 1 || resp.ConstantChannelsCollapsed != 1 || resp.QuatsNormalized != 4 {
		t.Fatalf("unexpected report: %+v", resp)
	}
	if resp.ChannelsAfter != 1 || resp.KeysAfter != 2 {
		t.Fatalf("unexpected channels/keys: %+v", resp)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "idle" {
		t.Fatalf("unexpected animations: %+v", doc.Animations)
	}
}

func TestAnimStripCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "out.glb")
	astrWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animstrip", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Mutually exclusive -keep-clips and -drop-clips -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animstrip", inPath, "-keep-clips", "idle", "-drop-clips", "walk", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "mutually exclusive") {
		t.Fatalf("mutually exclusive flags: code=%d stderr=%s", code, stderr)
	}

	// Negative -constant-tol -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animstrip", inPath, "-constant-tol", "-0.1", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-constant-tol") {
		t.Fatalf("negative tolerance: code=%d stderr=%s", code, stderr)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	missing := filepath.Join(dir, "missing.glb")
	code, stdout, _ := clitest1.RunCapture(t, "animstrip", missing, "-o", outPath, "-json")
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
