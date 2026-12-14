package cli

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func asmtWriteTestGLB(t *testing.T, path string) {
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
	const n = 9
	times := make([]float32, n)
	trans := make([]float32, n*3)
	rot := make([]float32, n*4)
	for k := range n {
		times[k] = float32(k) * 0.1
		j := float32(0.2)
		if k%2 == 1 {
			j = -0.2
		}
		if k == 0 || k == n-1 {
			j = 0
		}
		trans[k*3+0] = float32(k) * 0.1
		trans[k*3+1] = j
		half := (float64(k)*5.0 + float64(j)*30.0) * (math.Pi / 180.0) * 0.5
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
		"nodes":  []map[string]any{{"name": "Hips", "mesh": 0}},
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

func TestAnimSmoothCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outJSON := filepath.Join(dir, "smooth_json.glb")
	outText := filepath.Join(dir, "smooth_text.glb")
	asmtWriteTestGLB(t, inPath)

	// 1. JSON mode with Gaussian smoothing.
	code, stdout, stderr := runCapture(t, "animsmooth", inPath,
		"-clip", "walk",
		"-method", "gaussian",
		"-window", "5",
		"-sigma", "1.2",
		"-iterations", "2",
		"-strength", "0.8",
		"-o", outJSON,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("animsmooth json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                  bool    `json:"ok"`
		Command             string  `json:"command"`
		Method              string  `json:"method"`
		Window              int     `json:"window"`
		Iterations          int     `json:"iterations"`
		Strength            float64 `json:"strength"`
		ClipsProcessed      int     `json:"clipsProcessed"`
		ChannelsSmoothed    int     `json:"channelsSmoothed"`
		KeyframesSmoothed   int     `json:"keyframesSmoothed"`
		MaxPositionDelta    float64 `json:"maxPositionDelta"`
		MaxRotationDegDelta float64 `json:"maxRotationDegDelta"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animsmooth" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Method != "gaussian" || resp.Window != 5 || resp.Iterations != 2 || resp.Strength != 0.8 {
		t.Fatalf("unexpected params in report: %+v", resp)
	}
	if resp.ClipsProcessed != 1 || resp.ChannelsSmoothed != 2 || resp.KeyframesSmoothed != 14 {
		t.Fatalf("unexpected counts: %+v", resp)
	}
	if resp.MaxPositionDelta <= 0 || resp.MaxRotationDegDelta <= 0 {
		t.Fatalf("expected positive deltas: %+v", resp)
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

	// 2. Text mode with box + loop + unlocked ends.
	code, stdout, stderr = runCapture(t, "animsmooth", inPath,
		"-method", "box",
		"-window", "3",
		"-lock-ends=false",
		"-loop",
		"-channels", "translation,rotation",
		"-o", outText,
	)
	if code != ExitOK {
		t.Fatalf("animsmooth text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animsmooth:") || !strings.Contains(stdout, "wrote "+outText) {
		t.Fatalf("unexpected text stdout: %s", stdout)
	}
}

func TestAnimSmoothCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "out.glb")
	asmtWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"animsmooth", inPath},
		{"animsmooth", inPath, "-window", "4", "-o", outPath},
		{"animsmooth", inPath, "-method", "bogus", "-o", outPath},
		{"animsmooth", inPath, "-sigma", "0", "-o", outPath},
		{"animsmooth", inPath, "-iterations", "25", "-o", outPath},
		{"animsmooth", inPath, "-strength", "0", "-o", outPath},
		{"animsmooth", inPath, "-strength", "1.5", "-o", outPath},
		{"animsmooth", inPath, "-channels", "bogus", "-o", outPath},
	}
	for _, args := range usageCases {
		code, _, _ := runCapture(t, args...)
		if code != ExitUsage {
			t.Fatalf("args=%v exit=%d, want ExitUsage", args, code)
		}
	}

	// Missing clip fails with ExitFailed and valid JSON envelope.
	code, stdout, _ := runCapture(t, "animsmooth", inPath, "-clip", "missing", "-o", outPath, "-json")
	if code != ExitFailed {
		t.Fatalf("missing clip exit=%d, want ExitFailed", code)
	}
	var errResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &errResp); err != nil {
		t.Fatalf("unmarshal error json: %v\nstdout=%s", err, stdout)
	}
	if errResp.OK || !strings.Contains(errResp.Error, "not found") {
		t.Fatalf("unexpected error envelope: %+v", errResp)
	}
}
