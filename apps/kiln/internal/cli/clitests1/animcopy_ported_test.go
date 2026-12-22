package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func acppWriteTestGLB(t *testing.T, path string) {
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
	idleT := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	idleV := addFloatAcc([]float32{0, 0, 0, 0, 0.2, 0, 0, 0, 0}, "VEC3", 3, false)
	walkT := addFloatAcc([]float32{0, 0.25, 0.5, 0.75, 1.0}, "SCALAR", 1, true)
	walkV := addFloatAcc([]float32{0, 0, 0, 0, 0, 1, 0, 0, 2, 0, 0, 3, 0, 0, 4}, "VEC3", 3, false)
	dbgTimes := make([]float32, 32)
	dbgVals := make([]float32, 32*4)
	for i := range dbgTimes {
		dbgTimes[i] = float32(i) * 0.1
		dbgVals[i*4+3] = 1
	}
	dbgT := addFloatAcc(dbgTimes, "SCALAR", 1, true)
	dbgV := addFloatAcc(dbgVals, "VEC4", 4, false)
	// Hold has a single key, so it spans no time and -drop-empty drops it.
	holdT := addFloatAcc([]float32{0}, "SCALAR", 1, true)
	holdV := addFloatAcc([]float32{0, 1, 0}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Spine"},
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
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": idleT, "output": idleV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Walk",
				"samplers": []map[string]any{
					{"input": walkT, "output": walkV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Debug_TPose",
				"samplers": []map[string]any{
					{"input": dbgT, "output": dbgV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "Hold",
				"samplers": []map[string]any{
					{"input": holdT, "output": holdV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}},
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

// TestAnimCopyCLIPortedFromAnimdrop holds what animdrop brought to animcopy: globs and indices in -clips and -exclude, -drop-empty and dropping every clip.
func TestAnimCopyCLIPortedFromAnimdrop(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "pruned.glb")
	acppWriteTestGLB(t, inPath)

	names := func(args ...string) []string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"animcopy", inPath}, args...), "-o", outPath, "-json")...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit=%d stderr=%s stdout=%s", args, code, stderr, stdout)
		}
		var resp struct {
			OutputClips  int `json:"outputClips"`
			DroppedClips int `json:"droppedClips"`
		}
		if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
			t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("%v: load output: %v", args, err)
		}
		got := []string{}
		for _, a := range doc.Animations {
			got = append(got, a.Name)
		}
		if resp.OutputClips != len(got) || resp.DroppedClips != 4-len(got) {
			t.Fatalf("%v: report %+v for clips %v", args, resp, got)
		}
		return got
	}

	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"-exclude", "Debug_*"}, []string{"Idle", "Walk", "Hold"}},
		{[]string{"-clips", "W*,0"}, []string{"Walk", "Idle"}},
		{[]string{"-exclude", "2", "-drop-empty"}, []string{"Idle", "Walk"}},
		{[]string{"-exclude", "*"}, []string{}},
	} {
		if got := names(tc.args...); !slices.Equal(got, tc.want) {
			t.Errorf("%v: clips %v, want %v", tc.args, got, tc.want)
		}
	}

	for _, args := range [][]string{
		{"-clips", "W*=Run"},
		{"-clips", "Z*"},
		{"-exclude", "["},
	} {
		if code, _, _ := clitest1.RunCapture(t, append(append([]string{"animcopy", inPath}, args...), "-o", outPath)...); code != clicore.ExitFailed {
			t.Errorf("%v: exit %d, want failure", args, code)
		}
	}
}
