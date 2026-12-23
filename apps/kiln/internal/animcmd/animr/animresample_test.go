package animr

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

func arsmWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{0, 0, 0, 2, 4, 6}, "VEC3", 3, false)
	half90 := math.Pi / 4.0
	rotAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, float32(math.Sin(half90)), float32(math.Cos(half90))}, "VEC4", 4, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Root", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]any{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "Walk",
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
		t.Fatalf("marshal glTF JSON: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	totalLen := uint32(12 + 8 + len(jb) + 8 + len(bin))
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, totalLen)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(jb)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, jb...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)

	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestAnimResampleCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outText := filepath.Join(dir, "out-text.glb")
	outJSON := filepath.Join(dir, "out-json.glb")
	arsmWriteTestGLB(t, inPath)

	// Text mode.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"animresample", "-fps", "10", "-o", outText, inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "animresample: fps=10") {
		t.Fatalf("unexpected text stdout: %s", stdout.String())
	}

	// JSON mode.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"animresample", "-fps", "10", "-clip", "Walk", "-include-end", "-keep-step=false", "-json", "-o", outJSON, inPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("json mode exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var parsed struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		FPS             float64 `json:"fps"`
		ProcessedClips  int     `json:"processedClips"`
		InputKeyframes  int     `json:"inputKeyframes"`
		OutputKeyframes int     `json:"outputKeyframes"`
		Clips           []struct {
			Name              string  `json:"name"`
			Duration          float64 `json:"duration"`
			Channels          int     `json:"channels"`
			InputKeyframes    int     `json:"inputKeyframes"`
			OutputKeyframes   int     `json:"outputKeyframes"`
			SamplesPerChannel int     `json:"samplesPerChannel"`
		} `json:"clips"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("decode JSON stdout: %v\nraw: %s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "animresample" || parsed.FPS != 10 || parsed.ProcessedClips != 1 {
		t.Fatalf("unexpected JSON payload: %+v", parsed)
	}
	if parsed.InputKeyframes != 4 || parsed.OutputKeyframes != 22 || len(parsed.Clips) != 1 || parsed.Clips[0].SamplesPerChannel != 11 {
		t.Fatalf("unexpected clip counts in JSON payload: %+v", parsed)
	}

	rawOut, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	doc, err := gltf.Load(rawOut, nil)
	if err != nil {
		t.Fatalf("load output GLB: %v", err)
	}
	if len(doc.Animations[0].Channels[0].Times) != 11 {
		t.Fatalf("expected 11 keyframes in output GLB, got %d", len(doc.Animations[0].Channels[0].Times))
	}
}

func TestAnimResampleCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	arsmWriteTestGLB(t, inPath)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_input", []string{"animresample", "-o", outPath}, ExitUsage},
		{"missing_output", []string{"animresample", inPath}, ExitUsage},
		{"bad_fps_zero", []string{"animresample", "-fps", "0", "-o", outPath, inPath}, ExitUsage},
		{"bad_fps_high", []string{"animresample", "-fps", "300", "-o", outPath, inPath}, ExitUsage},
		{"bad_input_ext", []string{"animresample", "-o", outPath, filepath.Join(dir, "in.txt")}, ExitUsage},
		{"bad_output_ext", []string{"animresample", "-o", filepath.Join(dir, "out.obj"), inPath}, ExitUsage},
		{"unknown_clip_json", []string{"animresample", "-clip", "Missing", "-json", "-o", outPath, inPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("case %s: want exit=%d, got %d (stdout=%q stderr=%q)", tc.name, tc.wantCode, code, stdout.String(), stderr.String())
			}
			if tc.name == "unknown_clip_json" {
				var res struct {
					OK    bool   `json:"ok"`
					Error string `json:"error"`
				}
				if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
					t.Fatalf("expected JSON error payload: %v", err)
				}
				if res.OK || res.Error == "" {
					t.Fatalf("expected ok=false and non-empty error, got %+v", res)
				}
			}
		})
	}
}
