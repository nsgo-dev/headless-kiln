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

func ablnWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1}, "SCALAR", 1, true)
	half90 := float32(math.Sin(math.Pi / 4))
	cos90 := float32(math.Cos(math.Pi / 4))

	idleLegT := addFloatAcc([]float32{0, 0, 0, 0, 0, 0}, "VEC3", 3, false)
	idleLegR := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1}, "VEC4", 4, false)
	idleArmT := addFloatAcc([]float32{0, 1, 0, 0, 1, 0}, "VEC3", 3, false)
	idleArmR := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1}, "VEC4", 4, false)

	walkLegT := addFloatAcc([]float32{2, 0, 0, 2, 0, 0}, "VEC3", 3, false)
	walkLegR := addFloatAcc([]float32{0, half90, 0, cos90, 0, half90, 0, cos90}, "VEC4", 4, false)
	walkArmT := addFloatAcc([]float32{0, 3, 0, 0, 3, 0}, "VEC3", 3, false)
	walkArmR := addFloatAcc([]float32{0, half90, 0, cos90, 0, half90, 0, cos90}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Leg_L", "mesh": 0, "children": []int{1}},
			{"name": "Arm_R"},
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
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": idleLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleArmR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": walkLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkArmR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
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

// TestClipLayerMixCLI runs what the message of the removed animblend names on a model without a skin, by index and with a mask.
func TestClipLayerMixCLI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "char.glb")
	ablnWriteTestGLB(t, path)
	layer := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"clip", "layer", path, "-clip", "0", "-overlay", "1", "-weight", "0.5", "-hold", "-overlay-events=false", "-springs", "off", "-o", path}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d %s%s", args, code, stdout, stderr)
		}
		return stdout
	}
	var resp struct {
		Clip string
		NLA  struct {
			Base, Overlay string
			Duration      float64
			Frames        int
		}
	}
	if stdout := layer("-fps", "20", "-json"); json.Unmarshal([]byte(stdout), &resp) != nil || resp.Clip != "idle_walk" || resp.NLA.Duration != 1 || resp.NLA.Frames != 21 {
		t.Fatalf("unexpected response: %s", stdout)
	}
	layer("-mask", "Arm*", "-mask-children=false", "-name", "upper")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 4 || doc.Animations[2].Name != "idle_walk" || doc.Animations[3].Name != "upper" {
		t.Fatalf("got %d clips, want idle, walk, idle_walk and upper", len(doc.Animations))
	}
	for _, ch := range doc.Animations[3].Channels {
		if ch.TargetNode == 0 {
			t.Errorf("the masked mix moves the leg: %s %v", ch.Path, ch.Values[:ch.Stride])
		}
	}
}
