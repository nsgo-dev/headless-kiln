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

func aspdWriteCLITestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.5, 1.5, 2.5}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, 1, 0,
		1, 1.2, 2,
		3, 1.5, 4,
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
				"name": "run",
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

func TestAnimSpeedCLIBasicAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outPath := filepath.Join(dir, "run_inplace.glb")
	aspdWriteCLITestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animspeed", inPath,
		"-clip", "run",
		"-speed", "2.0",
		"-lock-root-xz",
		"-o", outPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK             bool    `json:"ok"`
		Command        string  `json:"command"`
		ClipsProcessed int     `json:"clipsProcessed"`
		Speed          float64 `json:"speed"`
		RootLockedXZ   bool    `json:"rootLockedXZ"`
		RootLockedY    bool    `json:"rootLockedY"`
		ClipReports    []struct {
			Name           string  `json:"name"`
			DurationBefore float64 `json:"durationBefore"`
			DurationAfter  float64 `json:"durationAfter"`
			Channels       int     `json:"channels"`
		} `json:"clipReports"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animspeed" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.ClipsProcessed != 1 || math.Abs(resp.Speed-2.0) > 1e-5 || !resp.RootLockedXZ || resp.RootLockedY {
		t.Fatalf("unexpected report: %+v", resp)
	}
	if len(resp.ClipReports) != 1 || resp.ClipReports[0].Name != "run" || math.Abs(resp.ClipReports[0].DurationAfter-1.0) > 1e-5 {
		t.Fatalf("unexpected clip reports: %+v", resp.ClipReports)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if math.Abs(float64(doc.Animations[0].Duration)-1.0) > 1e-5 {
		t.Fatalf("output duration = %v, want 1.0", doc.Animations[0].Duration)
	}
}

func TestAnimSpeedCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outPath := filepath.Join(dir, "out.glb")
	aspdWriteCLITestGLB(t, inPath)

	// Missing -o -> ExitUsage.
	code, _, stderr := clitest1.RunCapture(t, "animspeed", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Playing backwards is animreverse's.
	code, _, stderr = clitest1.RunCapture(t, "animspeed", inPath, "-reverse", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "kiln animreverse") {
		t.Fatalf("-reverse: code=%d stderr=%s", code, stderr)
	}

	// Mutually exclusive -duration and non-1.0 -speed -> ExitUsage.
	code, _, stderr = clitest1.RunCapture(t, "animspeed", inPath, "-speed", "2", "-duration", "1", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "mutually exclusive") {
		t.Fatalf("speed+duration: code=%d stderr=%s", code, stderr)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	missing := filepath.Join(dir, "missing.glb")
	code, stdout, _ := clitest1.RunCapture(t, "animspeed", missing, "-o", outPath, "-json")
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
