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

func writeAnimShiftTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, 0, 0,
		1, 0.5, 0,
		2, 1.0, 0,
	}, "VEC3", 3, false)
	rotAcc := addFloatAcc([]float32{
		0, 0, 0, 1,
		0, 0, 0, 1,
		0, 0, 0, 1,
	}, "VEC4", 4, false)
	scaleAcc := addFloatAcc([]float32{
		1, 1, 1,
		1, 1, 1,
		1, 1, 1,
	}, "VEC3", 3, false)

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
					{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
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

func TestAnimShiftCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "walk_shifted.glb")
	writeAnimShiftTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t,
		"animshift", inPath,
		"-joints", "Hips",
		"-tx", "1", "-ty", "0.08", "-tz", "-0.5",
		"-ry", "90", "-rotate-order", "post",
		"-sx", "2", "-sy", "2", "-sz", "2",
		"-scale-translation",
		"-o", outPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animshift exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                bool       `json:"ok"`
		Command           string     `json:"command"`
		ClipsProcessed    int        `json:"clipsProcessed"`
		ChannelsModified  int        `json:"channelsModified"`
		KeyframesModified int        `json:"keyframesModified"`
		Translate         [3]float64 `json:"translate"`
		RotateDeg         [3]float64 `json:"rotateDeg"`
		Scale             [3]float64 `json:"scale"`
		RotateOrder       string     `json:"rotateOrder"`
		ScaleTranslation  bool       `json:"scaleTranslation"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animshift" || resp.ClipsProcessed != 1 || resp.ChannelsModified != 3 || resp.KeyframesModified != 9 {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.RotateOrder != "post" || !resp.ScaleTranslation || resp.Translate != ([3]float64{1, 0.08, -0.5}) || resp.RotateDeg != ([3]float64{0, 90, 0}) || resp.Scale != ([3]float64{2, 2, 2}) {
		t.Fatalf("unexpected shift parameters: %+v", resp)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	// Keyframe 1 translation: (1, 0.5, 0) * 2 + (1, 0.08, -0.5) = (3, 1.08, -0.5).
	gotT := doc.Animations[0].Channels[0].Values
	if math.Abs(float64(gotT[3]-3.0)) > 1e-4 || math.Abs(float64(gotT[4]-1.08)) > 1e-4 || math.Abs(float64(gotT[5]+0.5)) > 1e-4 {
		t.Fatalf("unexpected shifted translation key 1: %v", gotT[3:6])
	}
}

func TestAnimShiftCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	writeAnimShiftTestGLB(t, inPath)

	code, _, stderr := clitest1.RunCapture(t, "animshift", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = clitest1.RunCapture(t, "animshift", inPath, "-sx", "0", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-sx") {
		t.Fatalf("zero -sx: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = clitest1.RunCapture(t, "animshift", inPath, "-sy", "-1", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-sy") {
		t.Fatalf("negative -sy: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = clitest1.RunCapture(t, "animshift", inPath, "-tx", "1", "-rotate-order", "bogus", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-rotate-order") {
		t.Fatalf("bad -rotate-order: code=%d stderr=%s", code, stderr)
	}

	code, stdout, _ := clitest1.RunCapture(t, "animshift", inPath, "-clip", "missing", "-ty", "0.1", "-o", outPath, "-json")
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
