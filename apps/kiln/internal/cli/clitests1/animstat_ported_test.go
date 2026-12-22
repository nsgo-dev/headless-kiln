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
)

func astpWriteCLITestGLB(t *testing.T, path string, withAnim bool) {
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

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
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
	}

	if withAnim {
		const n = 11
		times := make([]float32, n)
		loopTrans := make([]float32, 0, n*3)
		openTrans := make([]float32, 0, n*3)
		for i := range n {
			u := float64(i) / float64(n-1)
			times[i] = float32(u)
			loopTrans = append(loopTrans, 0, float32(0.1*math.Sin(2*math.Pi*u)), 0)
			openTrans = append(openTrans, float32(u), 0, 0)
		}
		tAcc := addFloatAcc(times, "SCALAR", 1, true)
		loopAcc := addFloatAcc(loopTrans, "VEC3", 3, false)
		openAcc := addFloatAcc(openTrans, "VEC3", 3, false)

		doc["animations"] = []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": loopAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Dash",
				"samplers": []map[string]any{
					{"input": tAcc, "output": openAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		}
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["bufferViews"] = bufferViews
	doc["accessors"] = accessors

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

// TestAnimStatCLIPortedFromAniminfo holds what animinfo brought to animstat: -clip by index, -require-clips, -max-total-keyframes and the per-clip size and target fields.
func TestAnimStatCLIPortedFromAniminfo(t *testing.T) {
	dir := t.TempDir()
	animPath := filepath.Join(dir, "char.glb")
	staticPath := filepath.Join(dir, "static.glb")
	astpWriteCLITestGLB(t, animPath, true)
	astpWriteCLITestGLB(t, staticPath, false)

	type clip struct {
		Name                string   `json:"name"`
		Index               int      `json:"index"`
		MaxChannelKeyframes int      `json:"maxChannelKeyframes"`
		EstimatedBytes      int64    `json:"estimatedBytes"`
		TargetNodes         []string `json:"targetNodes"`
	}
	var resp struct {
		OK                 bool     `json:"ok"`
		Error              string   `json:"error"`
		ClipCount          int      `json:"clipCount"`
		TotalKeyframes     int      `json:"totalKeyframes"`
		JointCount         int      `json:"jointCount"`
		EstimatedAnimBytes int64    `json:"estimatedAnimBytes"`
		Clips              []clip   `json:"clips"`
		Violations         []string `json:"violations"`
	}
	run := func(want int, args ...string) {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"animstat"}, args...)...)
		if code != want {
			t.Fatalf("%v: exit %d, want %d: %s %s", args, code, want, stdout, stderr)
		}
		resp.Violations = nil
		if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
			t.Fatalf("parse json: %v\n%s", err, stdout)
		}
	}

	// One translation channel of 11 keys per clip: 11 times and 33 components at four bytes each.
	run(clicore.ExitOK, animPath, "-require-clips", "-max-total-keyframes", "22", "-json")
	if resp.ClipCount != 2 || resp.TotalKeyframes != 22 || resp.EstimatedAnimBytes != 352 || resp.JointCount != 0 {
		t.Fatalf("unexpected summary: %+v", resp)
	}
	for _, c := range resp.Clips {
		if c.MaxChannelKeyframes != 11 || c.EstimatedBytes != 176 || len(c.TargetNodes) != 1 || c.TargetNodes[0] != "Root" {
			t.Fatalf("unexpected clip: %+v", c)
		}
	}

	run(clicore.ExitOK, animPath, "-clip", "1", "-json")
	if resp.ClipCount != 1 || resp.Clips[0].Name != "Dash" || resp.Clips[0].Index != 1 {
		t.Fatalf("-clip 1: %+v", resp)
	}

	run(clicore.ExitFailed, animPath, "-max-total-keyframes", "21", "-json")
	if resp.OK || len(resp.Violations) != 1 || !strings.Contains(resp.Violations[0], "-max-total-keyframes 21") {
		t.Fatalf("-max-total-keyframes: %+v", resp)
	}

	run(clicore.ExitFailed, staticPath, "-require-clips", "-json")
	if resp.OK || len(resp.Violations) != 1 || !strings.Contains(resp.Violations[0], "-require-clips") {
		t.Fatalf("-require-clips: %+v", resp)
	}

	if code, _, _ := clitest1.RunCapture(t, "animstat", animPath, "-max-total-keyframes", "-5"); code != clicore.ExitUsage {
		t.Fatalf("negative -max-total-keyframes: exit %d, want usage", code)
	}
}
