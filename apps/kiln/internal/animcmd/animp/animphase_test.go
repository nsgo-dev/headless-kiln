package animp

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func aphsWriteTestGLB(t *testing.T, path string) {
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
	const numKeys = 31
	times := make([]float32, numKeys)
	trans := make([]float32, 0, numKeys*3)
	for k := range numKeys {
		u := float64(k) / float64(numKeys-1)
		times[k] = float32(u)
		trans = append(trans, float32(math.Sin(2*math.Pi*u)), 0, 0)
	}
	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(trans, "VEC3", 3, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Root", "mesh": 0}},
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

func TestAnimPhaseCLIShiftAndVariants(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	aphsWriteTestGLB(t, inPath)

	// 1. Single-clip phase shift with -json.
	outShift := filepath.Join(dir, "shifted.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"animphase", "-clip", "walk", "-phase", "0.5", "-o", outShift, "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("animphase -phase 0.5 exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res struct {
		OK              bool     `json:"ok"`
		Command         string   `json:"command"`
		Clip            string   `json:"clip"`
		Phase           float64  `json:"phase"`
		ShiftSec        float64  `json:"shiftSec"`
		VariantsCreated int      `json:"variantsCreated"`
		TotalAnimations int      `json:"totalAnimations"`
		CreatedClips    []string `json:"createdClips"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !res.OK || res.Command != "animphase" || res.Clip != "walk" || math.Abs(res.Phase-0.5) > 1e-6 || res.TotalAnimations != 1 {
		t.Fatalf("unexpected json result: %+v", res)
	}

	// 2. Variants mode with -json.
	outCrowd := filepath.Join(dir, "crowd.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"animphase", "-variants", "4", "-fps", "30", "-o", outCrowd, "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("animphase -variants 4 exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal variants json: %v", err)
	}
	if !res.OK || res.VariantsCreated != 4 || res.TotalAnimations != 5 || len(res.CreatedClips) != 4 {
		t.Fatalf("unexpected variants result: %+v", res)
	}
	crowdBytes, err := os.ReadFile(outCrowd)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(crowdBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load crowd: %v", err)
	}
	if len(doc.Animations) != 5 {
		t.Fatalf("expected 5 animations in crowd.glb, got %d", len(doc.Animations))
	}

	// 3. Plain-text output with -shift-sec.
	outSec := filepath.Join(dir, "sec.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"animphase", "-shift-sec", "0.25", "-o", outSec, inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("animphase -shift-sec exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "animphase:") || !strings.Contains(stdout.String(), "wrote ") {
		t.Fatalf("unexpected text stdout: %s", stdout.String())
	}
}

func TestAnimPhaseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	aphsWriteTestGLB(t, inPath)

	cases := [][]string{
		{"animphase"},
		{"animphase", inPath},
		{"animphase", "-phase", "0.25", "-shift-sec", "0.25", "-o", outPath, inPath},
		{"animphase", "-variants", "1", "-o", outPath, inPath},
		{"animphase", "-variants", "3", "-phase", "0.25", "-o", outPath, inPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
