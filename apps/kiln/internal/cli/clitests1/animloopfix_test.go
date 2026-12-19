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

func alfxWriteTestGLB(t *testing.T, path string) {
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
	const n = 11
	times := make([]float32, n)
	trans := make([]float32, n*3)
	rot := make([]float32, n*4)
	for k := range n {
		u := float64(k) / float64(n-1)
		times[k] = float32(u)
		trans[k*3+2] = float32(1.5 * u)
		half := (45.0 * u) * (math.Pi / 180.0) * 0.5
		rot[k*4+1] = float32(math.Sin(half))
		rot[k*4+3] = float32(math.Cos(half))
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(trans, "VEC3", 3, false)
	rotAcc := addFloatAcc(rot, "VEC4", 4, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Root", "mesh": 0}},
		"meshes": []map[string]any{{
			"name":       "Mesh",
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": posAcc}}},
		}},
		"animations": []map[string]any{{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
			},
		}},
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

func TestAnimLoopFixCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outJSON := filepath.Join(dir, "fixed_json.glb")
	outText := filepath.Join(dir, "fixed_text.glb")
	alfxWriteTestGLB(t, inPath)

	// 1. JSON mode with tail blend.
	code, stdout, stderr := clitest1.RunCapture(t, "animloopfix", inPath,
		"-mode", "tail",
		"-blend", "0.25",
		"-clip", "walk",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animloopfix json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK            bool    `json:"ok"`
		Command       string  `json:"command"`
		Mode          string  `json:"mode"`
		BlendFraction float64 `json:"blendFraction"`
		FixedClips    int     `json:"fixedClips"`
		Clips         []struct {
			Name               string  `json:"name"`
			Channels           int     `json:"channels"`
			ModifiedKeyframes  int     `json:"modifiedKeyframes"`
			MaxSeamDeltaBefore float64 `json:"maxSeamDeltaBefore"`
			MaxSeamDeltaAfter  float64 `json:"maxSeamDeltaAfter"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animloopfix" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Mode != "tail" || resp.BlendFraction != 0.25 || resp.FixedClips != 1 || len(resp.Clips) != 1 {
		t.Fatalf("unexpected report: %+v", resp)
	}
	if resp.Clips[0].MaxSeamDeltaBefore < 1.4 || resp.Clips[0].MaxSeamDeltaAfter >= 1e-5 {
		t.Fatalf("unexpected seam deltas: %+v", resp.Clips[0])
	}

	glbBytes, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "walk" {
		t.Fatalf("unexpected animations in output: %d", len(doc.Animations))
	}

	// 2. Text mode with symmetric + keep-root-translation.
	code, stdout, stderr = clitest1.RunCapture(t, "animloopfix", inPath,
		"-mode", "symmetric",
		"-blend", "0.3",
		"-keep-root-translation",
		"-o", outText,
	)
	if code != clicore.ExitOK {
		t.Fatalf("animloopfix text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animloopfix: mode=symmetric") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text output: %s", stdout)
	}
}

func TestAnimLoopFixCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	alfxWriteTestGLB(t, inPath)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing output", []string{"animloopfix", inPath}, clicore.ExitUsage},
		{"missing input", []string{"animloopfix", "-o", outPath}, clicore.ExitUsage},
		{"invalid mode", []string{"animloopfix", inPath, "-mode", "cubic", "-o", outPath}, clicore.ExitUsage},
		{"blend zero", []string{"animloopfix", inPath, "-blend", "0", "-o", outPath}, clicore.ExitUsage},
		{"blend too large", []string{"animloopfix", inPath, "-blend", "0.6", "-o", outPath}, clicore.ExitUsage},
		{"unknown clip", []string{"animloopfix", inPath, "-clip", "missing", "-o", outPath, "-json"}, clicore.ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("%s: got exit %d, want %d", tc.name, code, tc.wantCode)
			}
		})
	}
}
