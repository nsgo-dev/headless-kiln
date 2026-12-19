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

func writeAnimLoopTestGLB(t *testing.T, path string) {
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
	transAcc := addFloatAcc([]float32{0, 0, 0, 0.25, 0, 0, 0.5, 0, 0}, "VEC3", 3, false)
	rad12 := 12.5 * math.Pi / 180.0
	rad25 := 25.0 * math.Pi / 180.0
	rotAcc := addFloatAcc([]float32{
		0, 0, 0, 1,
		0, float32(math.Sin(rad12 / 2)), 0, float32(math.Cos(rad12 / 2)),
		0, float32(math.Sin(rad25 / 2)), 0, float32(math.Cos(rad25 / 2)),
	}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0},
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

func TestAnimLoopCLICheckAndClose(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "walk_loop.glb")
	writeAnimLoopTestGLB(t, inPath)

	// 1. -check mode with -json.
	code, stdout, stderr := clitest1.RunCapture(t, "animloop", inPath, "-clip", "walk", "-check", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("check exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var checkResp struct {
		OK                  bool    `json:"ok"`
		Command             string  `json:"command"`
		Check               bool    `json:"check"`
		Clip                string  `json:"clip"`
		MaxPosSeamErrBefore float64 `json:"maxPosSeamErrBefore"`
		MaxRotSeamDegBefore float64 `json:"maxRotSeamDegBefore"`
		IsSeamlessBefore    bool    `json:"isSeamlessBefore"`
	}
	if err := json.Unmarshal([]byte(stdout), &checkResp); err != nil {
		t.Fatalf("parse check json: %v\nstdout=%s", err, stdout)
	}
	if !checkResp.OK || checkResp.Command != "animloop" || !checkResp.Check || checkResp.Clip != "walk" {
		t.Fatalf("unexpected check envelope: %+v", checkResp)
	}
	if math.Abs(checkResp.MaxPosSeamErrBefore-0.5) > 1e-3 || math.Abs(checkResp.MaxRotSeamDegBefore-25.0) > 1e-2 || checkResp.IsSeamlessBefore {
		t.Fatalf("unexpected seam audit: %+v", checkResp)
	}

	// 2. Close loop + repeat 3 cycles with -json.
	code, stdout, stderr = clitest1.RunCapture(t, "animloop", inPath, "-clip", "walk", "-blend-pct", "0.2", "-cycles", "3", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("close exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var closeResp struct {
		OK                 bool    `json:"ok"`
		Command            string  `json:"command"`
		Output             string  `json:"output"`
		DurationBefore     float64 `json:"durationBefore"`
		DurationAfter      float64 `json:"durationAfter"`
		Cycles             int     `json:"cycles"`
		MaxPosSeamErrAfter float64 `json:"maxPosSeamErrAfter"`
		MaxRotSeamDegAfter float64 `json:"maxRotSeamDegAfter"`
		IsSeamlessAfter    bool    `json:"isSeamlessAfter"`
	}
	if err := json.Unmarshal([]byte(stdout), &closeResp); err != nil {
		t.Fatalf("parse close json: %v\nstdout=%s", err, stdout)
	}
	if !closeResp.OK || closeResp.Command != "animloop" || closeResp.Output != outPath {
		t.Fatalf("unexpected close envelope: %+v", closeResp)
	}
	if closeResp.Cycles != 3 || math.Abs(closeResp.DurationAfter-3.0) > 1e-4 {
		t.Fatalf("unexpected cycles/duration: %+v", closeResp)
	}
	if closeResp.MaxPosSeamErrAfter >= 1e-4 || closeResp.MaxRotSeamDegAfter >= 1e-3 || !closeResp.IsSeamlessAfter {
		t.Fatalf("expected seamless output: %+v", closeResp)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "walk" {
		t.Fatalf("unexpected output animations: %d", len(doc.Animations))
	}
}

func TestAnimLoopCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	writeAnimLoopTestGLB(t, inPath)

	// Missing -o when -check is false -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animloop", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Out-of-range -blend-pct -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animloop", inPath, "-blend-pct", "0.9", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-blend-pct") {
		t.Fatalf("bad -blend-pct: code=%d stderr=%s", code, stderr)
	}

	// Invalid -cycles -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animloop", inPath, "-cycles", "0", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-cycles") {
		t.Fatalf("bad -cycles: code=%d stderr=%s", code, stderr)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	missing := filepath.Join(dir, "missing.glb")
	code, stdout, _ := clitest1.RunCapture(t, "animloop", missing, "-check", "-json")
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
