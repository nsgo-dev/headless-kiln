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

func adrpWriteTestGLB(t *testing.T, path string) {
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
	idleT := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	idleV := addFloatAcc([]float32{0, 0, 0, 0, 0.2, 0, 0, 0, 0}, "VEC3", 3, false)
	walkT := addFloatAcc([]float32{0, 0.25, 0.5, 0.75, 1.0}, "SCALAR", 1, true)
	walkV := addFloatAcc([]float32{0, 0, 0, 0, 0, 1, 0, 0, 2, 0, 0, 3, 0, 0, 4}, "VEC3", 3, false)
	dbgTimes := make([]float32, 32)
	dbgVals := make([]float32, 32*4)
	for i := range dbgTimes {
		dbgTimes[i] = float32(i) * 0.1
		dbgVals[i*4+3] = 1
	}
	dbgT := addFloatAcc(dbgTimes, "SCALAR", 1, true)
	dbgV := addFloatAcc(dbgVals, "VEC4", 4, false)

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
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": idleT, "output": idleV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Walk",
				"samplers": []map[string]any{
					{"input": walkT, "output": walkV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Debug_TPose",
				"samplers": []map[string]any{
					{"input": dbgT, "output": dbgV, "interpolation": "LINEAR"},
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

func TestAnimDropCLIBasicAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "pruned.glb")
	adrpWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animdrop", inPath, "-drop", "Debug_*", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK               bool     `json:"ok"`
		Command          string   `json:"command"`
		InputClips       int      `json:"inputClips"`
		OutputClips      int      `json:"outputClips"`
		DroppedCount     int      `json:"droppedCount"`
		KeptNames        []string `json:"keptNames"`
		DroppedNames     []string `json:"droppedNames"`
		InputBytes       int      `json:"inputBytes"`
		OutputBytes      int      `json:"outputBytes"`
		BytesSaved       int      `json:"bytesSaved"`
		RemovedAccessors int      `json:"removedAccessors"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animdrop" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.InputClips != 3 || resp.OutputClips != 2 || resp.DroppedCount != 1 {
		t.Fatalf("unexpected clip counts: %+v", resp)
	}
	if !slices.Equal(resp.KeptNames, []string{"Idle", "Walk"}) {
		t.Fatalf("KeptNames = %v, want [Idle Walk]", resp.KeptNames)
	}
	if !slices.Equal(resp.DroppedNames, []string{"Debug_TPose"}) {
		t.Fatalf("DroppedNames = %v, want [Debug_TPose]", resp.DroppedNames)
	}
	if resp.BytesSaved <= 0 || resp.OutputBytes >= resp.InputBytes || resp.RemovedAccessors != 2 {
		t.Fatalf("unexpected compaction stats: %+v", resp)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Animations) != 2 || doc.Animations[0].Name != "Idle" || doc.Animations[1].Name != "Walk" {
		t.Fatalf("unexpected animations: %+v", doc.Animations)
	}
}

func TestAnimDropCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	adrpWriteTestGLB(t, inPath)

	// Missing -o.
	code, _, stderr := clitest1.RunCapture(t, "animdrop", inPath, "-drop", "Idle")
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Neither -drop, -keep, -all, nor -drop-empty.
	code, _, stderr = clitest1.RunCapture(t, "animdrop", inPath, "-o", outPath)
	if code != clicore.ExitUsage {
		t.Fatalf("missing selection: code=%d stderr=%s", code, stderr)
	}

	// Both -drop and -keep.
	code, _, stderr = clitest1.RunCapture(t, "animdrop", inPath, "-drop", "Idle", "-keep", "Walk", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "mutually exclusive") {
		t.Fatalf("both -drop and -keep: code=%d stderr=%s", code, stderr)
	}

	// Non-existent input with -json returns ExitFailed and valid JSON error envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animdrop", filepath.Join(dir, "missing.glb"), "-all", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing input: code=%d stdout=%s", code, stdout)
	}
	var errResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errResp); err != nil || errResp.OK || errResp.Error == "" {
		t.Fatalf("expected JSON error envelope, got: %s", stdout)
	}
}
