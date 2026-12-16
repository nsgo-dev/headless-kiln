package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// matanimTestGLB writes a triangle with material Rune, a point light on node Torch, a camera on node Cam and a node clip Idle.
func matanimTestGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 0.5, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	doc := map[string]any{
		"asset":          map[string]any{"version": "2.0"},
		"extensionsUsed": []string{"KHR_lights_punctual"},
		"scene":          0,
		"scenes":         []any{map[string]any{"nodes": []int{0, 1, 2}}},
		"nodes": []any{
			map[string]any{"name": "Body", "mesh": 0},
			map[string]any{"name": "Torch", "extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}},
			map[string]any{"name": "Cam", "camera": 0},
		},
		"meshes":     []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "material": 0}}}},
		"materials":  []any{map[string]any{"name": "Rune", "emissiveFactor": []float32{1, 0.5, 0}}},
		"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{map[string]any{"type": "point", "intensity": 5}}}},
		"cameras":    []any{map[string]any{"type": "perspective", "perspective": map[string]any{"yfov": 0.8, "znear": 0.1}}},
		"animations": []any{map[string]any{
			"name":     "Idle",
			"channels": []any{map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
			"samplers": []any{map[string]any{"input": 1, "output": 2}},
		}},
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 36}, map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 8}, map[string]any{"buffer": 0, "byteOffset": 44, "byteLength": 24}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{0}, "max": []float32{1}},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 2, "type": "VEC3"},
		},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(12+8+len(js)+8+len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(js)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, js...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMatanimCLI(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "rune.glb"), filepath.Join(dir, "out.glb")
	matanimTestGLB(t, in)
	spec := filepath.Join(dir, "fx.yaml")
	if err := os.WriteFile(spec, []byte("clip: Idle\ncurves:\n  - target: camera:Cam.yfov\n    keys: [{t: 0, value: 0.8, ease: bezier}, {t: 2, value: 0.4}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"matanim", in, "-spec", spec,
		"-key", "material:Rune.emissiveStrength = 0:1; 0.5:6; 1:1",
		"-key", "light:Torch.intensity = 0:5; 1:5 | noise:strength=2,scale=3",
		"-o", out, "-json"}
	var runs [2][]byte
	for i := range runs {
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("matanim: %d %s %s", code, stdout, stderr)
		}
		var rep struct {
			OK       bool   `json:"ok"`
			Clip     string `json:"clip"`
			Created  bool   `json:"created"`
			Channels []struct {
				Pointer  string `json:"pointer"`
				Accessor string `json:"accessorType"`
			} `json:"channels"`
			Baked []string `json:"baked"`
		}
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil || !rep.OK || rep.Clip != "Idle" || rep.Created || len(rep.Channels) != 3 || len(rep.Baked) != 2 {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		if rep.Channels[0].Pointer != "/cameras/0/perspective/yfov" || rep.Channels[1].Pointer != "/materials/0/extensions/KHR_materials_emissive_strength/emissiveStrength" || rep.Channels[2].Accessor != "SCALAR" {
			t.Fatalf("channels %+v", rep.Channels)
		}
		var err error
		if runs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(runs[0], runs[1]) {
		t.Fatal("two runs differ")
	}
	var doc struct {
		ExtensionsUsed []string `json:"extensionsUsed"`
		Animations     []struct {
			Name     string `json:"name"`
			Channels []struct {
				Target struct {
					Node *int   `json:"node"`
					Path string `json:"path"`
				} `json:"target"`
			} `json:"channels"`
		} `json:"animations"`
	}
	jLen := binary.LittleEndian.Uint32(runs[0][12:16])
	if err := json.Unmarshal(runs[0][20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 4 || doc.Animations[0].Channels[0].Target.Path != "translation" || *doc.Animations[0].Channels[0].Target.Node != 0 {
		t.Fatalf("animations %+v", doc.Animations)
	}
	if strings.Join(doc.ExtensionsUsed, ",") != "KHR_lights_punctual,KHR_animation_pointer,KHR_materials_emissive_strength" {
		t.Fatalf("extensionsUsed %v", doc.ExtensionsUsed)
	}
}

func TestMatanimCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "rune.glb"), filepath.Join(dir, "out.glb")
	matanimTestGLB(t, in)
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-key", "material:Rune.glow = 0:1"}, ExitUsage, "unknown material property"},
		{[]string{"-key", "material:Rune.emissiveFactor = 0:1"}, ExitUsage, "takes 3"},
		{[]string{"-key", "material:Rune.baseColorFactor = 0:1,1,1"}, ExitUsage, "takes 4"},
		{[]string{}, ExitUsage, "needs -spec"},
		{[]string{"-key", "light:Torch.intensity = 0:1", "-fps", "500"}, ExitUsage, "-fps"},
		{[]string{"-key", "material:Lava.emissiveFactor = 0:1,0,0"}, ExitFailed, `no material named \"Lava\" (have \"Rune\")`},
		{[]string{"-key", "camera:Torch.yfov = 0:1"}, ExitFailed, "has no camera"},
	} {
		args := append([]string{"matanim", in, "-o", out, "-json"}, c.args...)
		code, stdout, stderr := runCapture(t, args...)
		if code != c.code || !strings.Contains(stdout+stderr, c.want) {
			t.Errorf("%v: code %d, want %d with %q; stdout %s stderr %s", c.args, code, c.code, c.want, stdout, stderr)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a failed run wrote the output")
	}
}
