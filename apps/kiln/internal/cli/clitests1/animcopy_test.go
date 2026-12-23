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

func acpyWriteCLITestGLB(t *testing.T, path string) {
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
				"name": "Mesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": rotAcc, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
			{
				"name": "attack",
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

func TestAnimCopyCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outJSON := filepath.Join(dir, "sub_json.glb")
	outText := filepath.Join(dir, "sub_text.glb")
	acpyWriteCLITestGLB(t, inPath)

	// 1. JSON mode with -clips (reorder + rename), -clone, -sort.
	code, stdout, stderr := clitest1.RunCapture(t, "animcopy", inPath,
		"-clips", "idle,walk=loco_walk",
		"-clone", "idle=idle_combat",
		"-sort",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animcopy json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var payload struct {
		OK           bool   `json:"ok"`
		Command      string `json:"command"`
		InputClips   int    `json:"inputClips"`
		OutputClips  int    `json:"outputClips"`
		ClonedClips  int    `json:"clonedClips"`
		DroppedClips int    `json:"droppedClips"`
		Clips        []struct {
			SourceName string `json:"sourceName"`
			OutputName string `json:"outputName"`
			Cloned     bool   `json:"cloned"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !payload.OK || payload.Command != "animcopy" {
		t.Fatalf("unexpected header: %+v", payload)
	}
	if payload.InputClips != 3 || payload.OutputClips != 3 || payload.ClonedClips != 1 || payload.DroppedClips != 1 {
		t.Fatalf("unexpected counts: %+v", payload)
	}
	gotNames := make([]string, len(payload.Clips))
	for i, c := range payload.Clips {
		gotNames[i] = c.OutputName
	}
	wantNames := []string{"idle", "idle_combat", "loco_walk"}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("sorted names=%v, want %v", gotNames, wantNames)
	}

	rawOut, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(rawOut, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 3 || doc.Animations[1].Name != "idle_combat" {
		t.Fatalf("unexpected output animations: len=%d", len(doc.Animations))
	}

	// 2. Text mode with -exclude and -dedup.
	code, stdout, stderr = clitest1.RunCapture(t, "animcopy", inPath,
		"-exclude", "attack",
		"-clone", "idle=walk",
		"-dedup",
		"-o", outText,
	)
	if code != clicore.ExitOK {
		t.Fatalf("animcopy text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animcopy: clips=3->3") || !strings.Contains(stdout, "walk_2") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}
}

func TestAnimCopyCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "out.glb")
	acpyWriteCLITestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, _ := clitest1.RunCapture(t, "animcopy", inPath)
	if code != clicore.ExitUsage {
		t.Fatalf("missing -o exit=%d, want %d", code, clicore.ExitUsage)
	}

	// Wrong input extension -> usage error.
	code, _, _ = clitest1.RunCapture(t, "animcopy", filepath.Join(dir, "rig.txt"), "-o", outPath)
	if code != clicore.ExitUsage {
		t.Fatalf("wrong ext exit=%d, want %d", code, clicore.ExitUsage)
	}

	// Duplicate with -dedup=false in -json mode -> ExitFailed with JSON error.
	code, stdout, _ := clitest1.RunCapture(t, "animcopy", inPath,
		"-clone", "idle=walk",
		"-dedup=false",
		"-o", outPath,
		"-json",
	)
	if code != clicore.ExitFailed {
		t.Fatalf("duplicate exit=%d, want %d", code, clicore.ExitFailed)
	}
	var errDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\nstdout=%s", err, stdout)
	}
	if errDoc.OK || !strings.Contains(errDoc.Error, "duplicate output clip name") {
		t.Fatalf("unexpected error json: %+v", errDoc)
	}
}
