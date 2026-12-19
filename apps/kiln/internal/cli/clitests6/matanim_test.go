package clitests6

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestMatanimCLI(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "rune.glb"), filepath.Join(dir, "out.glb")
	clitest2.MatanimTestGLB(t, in)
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
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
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
	clitest2.MatanimTestGLB(t, in)
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-key", "material:Rune.glow = 0:1"}, clicore.ExitUsage, "unknown material property"},
		{[]string{"-key", "material:Rune.emissiveFactor = 0:1"}, clicore.ExitUsage, "takes 3"},
		{[]string{"-key", "material:Rune.baseColorFactor = 0:1,1,1"}, clicore.ExitUsage, "takes 4"},
		{[]string{}, clicore.ExitUsage, "needs -spec"},
		{[]string{"-key", "light:Torch.intensity = 0:1", "-fps", "500"}, clicore.ExitUsage, "-fps"},
		{[]string{"-key", "material:Lava.emissiveFactor = 0:1,0,0"}, clicore.ExitFailed, `no material named \"Lava\" (have \"Rune\")`},
		{[]string{"-key", "camera:Torch.yfov = 0:1"}, clicore.ExitFailed, "has no camera"},
	} {
		args := append([]string{"matanim", in, "-o", out, "-json"}, c.args...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != c.code || !strings.Contains(stdout+stderr, c.want) {
			t.Errorf("%v: code %d, want %d with %q; stdout %s stderr %s", c.args, code, c.code, c.want, stdout, stderr)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("a failed run wrote the output")
	}
}
