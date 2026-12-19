package animc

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

func writeAnimClampTestGLB(t *testing.T, path string) {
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
	morphAcc := addFloatAcc([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", 3, false)
	tAcc := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, -0.4, 0,
		0, 0.5, 0,
		0, -0.2, 0,
	}, "VEC3", 3, false)

	// 120 deg around Y at key 1
	s60 := float32(math.Sin(60.0 * math.Pi / 180.0))
	c60 := float32(math.Cos(60.0 * math.Pi / 180.0))
	rotAcc := addFloatAcc([]float32{
		0, 0, 0, 1,
		0, s60, 0, c60,
		0, 0, 0, 1,
	}, "VEC4", 4, false)
	scaleAcc := addFloatAcc([]float32{
		0.1, 1.0, 1.0,
		1.0, 1.0, 1.0,
		3.0, 1.0, 1.0,
	}, "VEC3", 3, false)
	weightsAcc := addFloatAcc([]float32{-0.2, 0.5, 1.3}, "SCALAR", 1, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "LeftFoot", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets":    []map[string]int{{"POSITION": morphAcc}},
					},
				},
				"weights": []float32{0},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": weightsAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 0, "path": "weights"}},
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

func TestAnimClampCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimClampTestGLB(t, in)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animclamp",
		"-min-y", "0",
		"-max-rot", "45",
		"-min-scale", "0.5",
		"-max-scale", "2",
		"-clamp-weights",
		"-o", out,
		"-json",
		in,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var got struct {
		OK                  bool    `json:"ok"`
		Command             string  `json:"command"`
		ClipsProcessed      int     `json:"clipsProcessed"`
		ChannelsInspected   int     `json:"channelsInspected"`
		KeyframesClamped    int     `json:"keyframesClamped"`
		TranslationsClamped int     `json:"translationsClamped"`
		RotationsClamped    int     `json:"rotationsClamped"`
		ScalesClamped       int     `json:"scalesClamped"`
		WeightsClamped      int     `json:"weightsClamped"`
		MaxCorrection       float64 `json:"maxCorrection"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout.String())
	}
	if !got.OK || got.Command != "animclamp" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
	if got.ClipsProcessed != 1 || got.ChannelsInspected != 4 {
		t.Fatalf("ClipsProcessed=%d ChannelsInspected=%d, want 1/4", got.ClipsProcessed, got.ChannelsInspected)
	}
	if got.TranslationsClamped != 2 || got.RotationsClamped != 1 || got.ScalesClamped != 2 || got.WeightsClamped != 2 {
		t.Fatalf("unexpected clamp counts: %+v", got)
	}
	if got.KeyframesClamped != 7 {
		t.Fatalf("KeyframesClamped=%d, want 7", got.KeyframesClamped)
	}

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 4 {
		t.Fatalf("unexpected animations in output glb")
	}
	// Verify translation Y was clamped >= 0.
	trans := doc.Animations[0].Channels[0]
	for k := range len(trans.Times) {
		if trans.Values[k*3+1] < 0 {
			t.Errorf("translation key %d Y = %v, want >= 0", k, trans.Values[k*3+1])
		}
	}
}

func TestAnimClampCLIHumanOutput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimClampTestGLB(t, in)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"animclamp", "-min-y", "0", "-o", out, in}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "animclamp:") || !strings.Contains(stdout.String(), "wrote ") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestAnimClampCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimClampTestGLB(t, in)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing output",
			args:     []string{"animclamp", "-min-y", "0", in},
			wantCode: ExitUsage,
		},
		{
			name:     "no limit flags",
			args:     []string{"animclamp", "-o", out, in},
			wantCode: ExitUsage,
		},
		{
			name:     "min-y > max-y",
			args:     []string{"animclamp", "-min-y", "2", "-max-y", "1", "-o", out, in},
			wantCode: ExitUsage,
		},
		{
			name:     "max-rot <= 0",
			args:     []string{"animclamp", "-max-rot", "0", "-o", out, in},
			wantCode: ExitUsage,
		},
		{
			name:     "non-glb input",
			args:     []string{"animclamp", "-min-y", "0", "-o", out, filepath.Join(dir, "in.obj")},
			wantCode: ExitUsage,
		},
		{
			name:     "missing clip with json",
			args:     []string{"animclamp", "-clip", "missing", "-min-y", "0", "-o", out, "-json", in},
			wantCode: ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit=%d, want %d (stderr=%s stdout=%s)", code, tc.wantCode, stderr.String(), stdout.String())
			}
		})
	}
}
