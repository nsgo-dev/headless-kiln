package clitests1

import (
	"bytes"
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

func afppWriteCLITestGLB(t *testing.T, path string) {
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

	meshPos := make([]float32, 3*200)
	posAcc := addFloatAcc(meshPos, "VEC3", 3, false)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	imgOff := len(bin)
	bin = append(bin, bytes.Repeat([]byte{0xAA}, 1024)...)
	imgBV := len(bufferViews)
	bufferViews = append(bufferViews, map[string]any{
		"buffer":     0,
		"byteOffset": imgOff,
		"byteLength": 1024,
	})

	tAcc := addFloatAcc([]float32{0.25, 0.75, 1.25}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{0, 0, 0, 0, 1, 0, 0, 0, 0}, "VEC3", 3, false)
	rotAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0.258819, 0, 0.965926, 0, 0, 0, 1}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "children": []int{1}},
			{"name": "Spine"},
		},
		"materials": []map[string]any{{"name": "Mat0"}},
		"images":    []map[string]any{{"bufferView": imgBV, "mimeType": "image/png"}},
		"meshes": []map[string]any{
			{
				"name": "Mesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": rotAcc, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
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

// TestAnimFilterCLIPortedFromAnimextract holds what animextract brought to animfilter: -clip by index, -drop-others, -zero-start and -strip-meshes.
func TestAnimFilterCLIPortedFromAnimextract(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "upper.glb")
	afppWriteCLITestGLB(t, inPath)

	// Clip 0 is walk, keyed on 0.25..1.25: keep only its Spine rotation, drop idle, start it at 0 and strip the mesh.
	code, stdout, stderr := clitest1.RunCapture(t, "animfilter", inPath, "-clip", "0", "-joints", "*Spine*", "-channels", "rotation", "-drop-others", "-zero-start", "-strip-meshes", "-name", "walk_upper", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		TotalAnimations int `json:"totalAnimations"`
		KeptChannels    int `json:"keptChannels"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout)
	}
	if resp.TotalAnimations != 1 || resp.KeptChannels != 1 {
		t.Fatalf("unexpected report: %+v", resp)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 0 || len(doc.Materials) != 0 || len(doc.Animations) != 1 || doc.Animations[0].Name != "walk_upper" {
		t.Fatalf("unexpected output: meshes=%d materials=%d anims=%+v", len(doc.Meshes), len(doc.Materials), doc.Animations)
	}
	ch := doc.Animations[0].Channels
	if len(ch) != 1 || ch[0].Path != gltf.PathRotation || ch[0].Times[0] != 0 || math.Abs(float64(ch[0].Times[len(ch[0].Times)-1])-1.0) > 1e-5 {
		t.Fatalf("unexpected channels: %+v", ch)
	}

	// Without -drop-others or -strip-meshes the other clip and the mesh stay.
	kept := filepath.Join(dir, "kept.glb")
	if code, _, stderr := clitest1.RunCapture(t, "animfilter", inPath, "-clip", "walk", "-channels", "all", "-zero-start", "-o", kept); code != clicore.ExitOK {
		t.Fatalf("-zero-start: exit=%d stderr=%s", code, stderr)
	}
	raw, err = os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if doc, err = gltf.Load(raw, nil); err != nil || len(doc.Meshes) != 1 || len(doc.Animations) != 2 || doc.Animations[0].Channels[0].Times[0] != 0 || doc.Animations[1].Channels[0].Times[0] != 0.25 {
		t.Fatalf("-zero-start alone: err=%v %+v", err, doc)
	}

	if code, _, stderr := clitest1.RunCapture(t, "animfilter", inPath, "-drop-others", "-o", out); code != clicore.ExitUsage || !strings.Contains(stderr, "-drop-others") {
		t.Fatalf("-drop-others without -clip: exit=%d stderr=%s", code, stderr)
	}
}
