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

func asclWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1.0}, "SCALAR", 1, true)
	sin45 := float32(math.Sin(math.Pi / 4))
	cos45 := float32(math.Cos(math.Pi / 4))

	transAcc := addFloatAcc([]float32{100, 0, 0, 200, 0, 0}, "VEC3", 3, false)
	rotAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, sin45, 0, cos45}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "translation": []float32{100, 0, 0}},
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

func TestAnimScaleCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outJSON := filepath.Join(dir, "scaled.glb")
	outText := filepath.Join(dir, "text.glb")
	asclWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animscale", inPath, "-clip", "run", "-pos-scale", "0.01", "-rot-scale", "0.5", "-o", outJSON, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animscale exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK             bool    `json:"ok"`
		Command        string  `json:"command"`
		ClipsProcessed int     `json:"clipsProcessed"`
		PosScale       float64 `json:"posScale"`
		RotScale       float64 `json:"rotScale"`
		ClipReports    []struct {
			Name                 string  `json:"name"`
			TranslationModified  int     `json:"translationModified"`
			RotationModified     int     `json:"rotationModified"`
			MaxRotationDegBefore float64 `json:"maxRotationDegBefore"`
			MaxRotationDegAfter  float64 `json:"maxRotationDegAfter"`
			MaxTranslationBefore float64 `json:"maxTranslationBefore"`
			MaxTranslationAfter  float64 `json:"maxTranslationAfter"`
		} `json:"clipReports"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animscale" || resp.ClipsProcessed != 1 || len(resp.ClipReports) != 1 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	cr := resp.ClipReports[0]
	if cr.TranslationModified != 1 || cr.RotationModified != 1 {
		t.Fatalf("unexpected channel counts: %+v", cr)
	}
	if math.Abs(cr.MaxTranslationBefore-200.0) > 1e-4 || math.Abs(cr.MaxTranslationAfter-2.0) > 1e-4 {
		t.Fatalf("unexpected translation magnitudes: %+v", cr)
	}
	if math.Abs(cr.MaxRotationDegBefore-90.0) > 1e-2 || math.Abs(cr.MaxRotationDegAfter-45.0) > 1e-2 {
		t.Fatalf("unexpected rotation angles: %+v", cr)
	}

	// Text mode with -around-rest and -node.
	code, stdout, stderr = clitest1.RunCapture(t, "animscale", inPath, "-joints", "Root", "-pos-scale", "2.0", "-around-rest", "-o", outText)
	if code != clicore.ExitOK {
		t.Fatalf("animscale text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animscale:") || !strings.Contains(stdout, "wrote") {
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
	// Rest=(100,0,0), key1=(200,0,0) -> (300,0,0).
	if math.Abs(float64(doc.Animations[0].Channels[0].Values[3])-300.0) > 1e-3 {
		t.Fatalf("expected scaled translation 300, got %v", doc.Animations[0].Channels[0].Values)
	}
}

func TestAnimScaleCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	asclWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animscale", inPath, "-pos-scale", "0.5")
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Negative -rot-scale -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animscale", inPath, "-rot-scale", "-0.5", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-rot-scale") {
		t.Fatalf("negative rot-scale: code=%d stderr=%s", code, stderr)
	}

	// Missing clip -> ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animscale", inPath, "-clip", "missing", "-pos-scale", "2", "-o", outPath, "-json")
	if code != clicore.ExitUsage {
		t.Fatalf("missing clip: code=%d want %d", code, clicore.ExitUsage)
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
