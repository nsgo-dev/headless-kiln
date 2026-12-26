package clitests10

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// writeSpringCLITestGLB writes a minimal valid animated GLB with Hips -> Tail_0 -> Tail_1 -> Tail_2.
func writeSpringCLITestGLB(t *testing.T, path string) {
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
			lo := make([]float32, comps)
			hi := make([]float32, comps)
			copy(lo, vals[:comps])
			copy(hi, vals[:comps])
			for i := comps; i < len(vals); i += comps {
				for c := range comps {
					lo[c] = min(lo[c], vals[i+c])
					hi[c] = max(hi[c], vals[i+c])
				}
			}
			acc["min"] = lo
			acc["max"] = hi
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 0.5, 0, 0, 0, 0.5, 0}, "VEC3", 3, true)
	ibm := make([]float32, 0, 4*16)
	for range 4 {
		ibm = append(ibm,
			1, 0, 0, 0,
			0, 1, 0, 0,
			0, 0, 1, 0,
			0, 0, 0, 1,
		)
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	nKeys := 16
	times := make([]float32, nKeys)
	hipsPos := make([]float32, 0, nKeys*3)
	for k := range nKeys {
		u := float64(k) / float64(nKeys-1)
		times[k] = float32(u)
		hipsPos = append(hipsPos, float32(0.3*math.Sin(u*2*math.Pi)), float32(1.0+0.1*math.Sin(u*2*math.Pi)), 0)
	}
	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	hpAcc := addFloatAcc(hipsPos, "VEC3", 3, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 4}}},
		"nodes": []map[string]any{
			{"name": "Hips", "translation": []float32{0, 1.0, 0}, "children": []int{1}},
			{"name": "Tail_0", "translation": []float32{0, 0, -0.2}, "children": []int{2}},
			{"name": "Tail_1", "translation": []float32{0, 0, -0.2}, "children": []int{3}},
			{"name": "Tail_2", "translation": []float32{0, 0, -0.2}},
			{"name": "Body", "mesh": 0, "skin": 0},
		},
		"meshes":      []map[string]any{{"name": "Tri", "primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc}}}}},
		"skins":       []map[string]any{{"joints": []int{0, 1, 2, 3}, "inverseBindMatrices": ibmAcc}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
		"animations": []map[string]any{
			{
				"name":     "run",
				"samplers": []map[string]any{{"input": tAcc, "output": hpAcc, "interpolation": "LINEAR"}},
				"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
			},
		},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	totalLen := 12 + 8 + len(jb) + 8 + len(bin)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(bin)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(bin)

	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpringCLIJSONPresetAndBones(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	writeSpringCLITestGLB(t, inPath)

	// 1. Preset + -json + -joints
	outPath := filepath.Join(dir, "char.tail.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "spring", inPath, "-preset", "tail", "-joints", "Tail", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("spring failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var res clidraw.SpringResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Command != "spring" || res.SpringBakeReport == nil {
		t.Fatalf("unexpected spring result: %+v", res)
	}
	if res.Output != outPath || res.Clip != "run" || res.Preset != "tail" {
		t.Errorf("unexpected report fields: output=%q clip=%q preset=%q", res.Output, res.Clip, res.Preset)
	}
	if res.BonesBaked != 3 || res.MaxDeflectionDeg <= 1.0 || !res.Looped {
		t.Errorf("unexpected bake stats: bones=%d defl=%g looped=%t", res.BonesBaked, res.MaxDeflectionDeg, res.Looped)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// 2. Auto-detect + explicit wind + human output
	outPath2 := filepath.Join(dir, "char.auto.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "spring", inPath, "-wind", "5,0,0", "-max-angle", "30", "-o", outPath2)
	if code != clicore.ExitOK {
		t.Fatalf("spring auto-detect failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	if stdout == "" {
		t.Errorf("expected non-empty summary output")
	}
}

func TestSpringCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "a.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"spring"}},
		{"bad ext", []string{"spring", filepath.Join(dir, "a.yaml")}},
		{"bad preset", []string{"spring", glb, "-preset", "jelly"}},
		{"bad stiffness", []string{"spring", glb, "-stiffness", "1.5"}},
		{"bad damping", []string{"spring", glb, "-damping", "-0.1"}},
		{"bad max-angle", []string{"spring", glb, "-max-angle", "200"}},
		{"bad wind", []string{"spring", glb, "-wind", "1,2"}},
		{"bad fps", []string{"spring", glb, "-fps", "0"}},
		{"bad substeps", []string{"spring", glb, "-substeps", "0"}},
		{"bad -o ext", []string{"spring", glb, "-o", filepath.Join(dir, "out.obj")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("args %v: exit = %d, want %d (ExitUsage)", tc.args, code, clicore.ExitUsage)
			}
		})
	}
}
