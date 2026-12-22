package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func alppWriteTestGLB(t *testing.T, path string) {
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

// TestAnimLoopCLIPortedFromAnimloopfix holds what animloopfix brought to animloop: -mode tail, symmetric and snap, -all, -keep-root-translation and -root-node.
func TestAnimLoopCLIPortedFromAnimloopfix(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "fixed.glb")
	alppWriteTestGLB(t, inPath)

	type report struct {
		Clip                string  `json:"clip"`
		Mode                string  `json:"mode"`
		MaxPosSeamErrBefore float64 `json:"maxPosSeamErrBefore"`
		MaxPosSeamErrAfter  float64 `json:"maxPosSeamErrAfter"`
		MaxRotSeamDegAfter  float64 `json:"maxRotSeamDegAfter"`
	}
	var resp struct {
		report
		Clips []report `json:"clips"`
	}
	run := func(args ...string) {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"animloop", inPath}, args...), "-o", out, "-json")...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit=%d stderr=%s stdout=%s", args, code, stderr, stdout)
		}
		resp.Clips = nil
		resp.report = report{}
		if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
		}
	}

	run("-mode", "tail", "-blend-pct", "0.25", "-clip", "0")
	if resp.Clip != "walk" || resp.Mode != "tail" || resp.MaxPosSeamErrBefore < 1.4 || resp.MaxPosSeamErrAfter > 1e-4 || resp.MaxRotSeamDegAfter > 1e-2 {
		t.Fatalf("tail: %+v", resp)
	}

	// The root's translation stays open, so only the rotation seam closes.
	run("-all", "-mode", "symmetric", "-blend-pct", "0.3", "-keep-root-translation")
	if resp.Clip != "" || len(resp.Clips) != 1 || resp.Clips[0].Mode != "symmetric" || resp.Clips[0].MaxPosSeamErrAfter < 1.4 || resp.Clips[0].MaxRotSeamDegAfter > 1e-2 {
		t.Fatalf("-all -keep-root-translation: %+v", resp)
	}

	// Naming a node that is not the root keeps nothing open.
	run("-mode", "snap", "-keep-root-translation", "-root-node", "Other")
	if resp.Mode != "snap" || resp.MaxPosSeamErrAfter > 1e-4 {
		t.Fatalf("snap -root-node Other: %+v", resp)
	}

	doc, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if loaded, err := gltf.Load(doc, nil); err != nil || len(loaded.Animations) != 1 || loaded.Animations[0].Name != "walk" {
		t.Fatalf("output: %v", err)
	}

	for _, args := range [][]string{
		{"-mode", "cubic"},
		{"-all", "-clip", "walk"},
		{"-root-node", "Root"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append(append([]string{"animloop", inPath}, args...), "-o", out)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
