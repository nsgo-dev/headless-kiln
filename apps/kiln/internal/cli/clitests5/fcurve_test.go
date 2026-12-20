package clitests5

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func TestFCurveCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "walk_twos.glb")
	clitest1.WriteAnimSnapTestGLB(t, in)

	code, stdout, stderr := clitest1.RunCapture(t, "fcurve", in, "-mod", "stepped:step=2", "-mod", "noise:strength=0.02", "-node", "Ro*", "-path", "translation", "-fps", "24", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("fcurve exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK               bool   `json:"ok"`
		Command          string `json:"command"`
		ChannelsModified int    `json:"channelsModified"`
		Modifiers        []struct {
			Kind string `json:"kind"`
		} `json:"modifiers"`
		Clips []struct {
			Name string  `json:"name"`
			FPS  float64 `json:"fps"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "fcurve" || resp.ChannelsModified != 1 || len(resp.Modifiers) != 2 || resp.Modifiers[1].Kind != "noise" {
		t.Fatalf("unexpected report: %+v", resp)
	}
	if len(resp.Clips) != 1 || resp.Clips[0].Name != "walk" || resp.Clips[0].FPS != 24 {
		t.Fatalf("unexpected clips: %+v", resp.Clips)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	if ch := doc.Animations[0].Channels[0]; ch.Interpolation != gltf.InterpolationStep {
		t.Fatalf("interpolation = %v, want STEP", ch.Interpolation)
	}
}

func TestFCurveCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.WriteAnimSnapTestGLB(t, in)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{in, "-mod", "stepped"}, "-o"},
		{[]string{in, "-o", out}, "-mod"},
		{[]string{in, "-mod", "limits:max=1", "-o", out}, "-mod"},
		{[]string{in, "-mod", "stepped:step=-2", "-o", out}, "-mod"},
		{[]string{in, "-mod", "cycles:mode=pingpong", "-o", out}, "-mod"},
		{[]string{in, "-mod", "noise", "-path", "color", "-o", out}, "-path"},
		{[]string{in, "-mod", "noise", "-node", "[", "-o", out}, "-node"},
		{[]string{in, "-mod", "noise", "-fps", "500", "-o", out}, "-fps"},
		{[]string{in, "-mod", "noise", "-end", "-1", "-o", out}, "-end"},
		{[]string{"walk.gltf", "-mod", "noise", "-o", out}, ".glb"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"fcurve"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("fcurve %v: code=%d stderr=%s, want usage error naming %s", tc.args, code, stderr, tc.want)
		}
	}

	code, stdout, _ := clitest1.RunCapture(t, "fcurve", in, "-mod", "noise", "-clip", "missing", "-o", out, "-json")
	var fail struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &fail); err != nil || code != clicore.ExitFailed || fail.OK || !strings.Contains(fail.Error, "missing") {
		t.Fatalf("missing clip: code=%d doc=%+v err=%v", code, fail, err)
	}
}

// TestFCurveCLIExportNSGo writes -key curves as NSGo Game curve resources: an exact one with its endless cycles as extrapolate, and one whose quart easing and noise are baked, each reported with its measured error.
func TestFCurveCLIExportNSGo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "curves")
	code, stdout, stderr := clitest1.RunCapture(t, "fcurve", "-export", "nsgo", "-key", "jump = 0:0; 0.3:1@bezier; 0.6:0.2@back-out; 1:0 | cycles:mode=mirror", "-key", "shake = 0:0@quart-out; 1:1 | noise:strength=0.2,scale=8", "-fps", "60", "-seed", "7", "-o", dir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("fcurve -export exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK     bool `json:"ok"`
		Curves []struct {
			Name        string   `json:"name"`
			File        string   `json:"file"`
			Keys        int      `json:"keys"`
			Extrapolate string   `json:"extrapolate"`
			Exact       bool     `json:"exact"`
			Baked       []string `json:"baked"`
			MaxError    float64  `json:"maxError"`
		} `json:"curves"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || len(resp.Curves) != 2 {
		t.Fatalf("report %s", stdout)
	}
	jump, shake := resp.Curves[0], resp.Curves[1]
	if jump.File != filepath.Join(dir, "jump.curve.yaml") || jump.Keys != 4 || jump.Extrapolate != "pingPong" || !jump.Exact || jump.MaxError > 1e-5 {
		t.Errorf("jump %+v", jump)
	}
	if shake.Exact || len(shake.Baked) != 1 || shake.Keys != 61 || shake.MaxError > 1e-3 {
		t.Errorf("shake %+v", shake)
	}
	for _, c := range resp.Curves {
		data, err := os.ReadFile(c.File)
		if err != nil {
			t.Fatal(err)
		}
		curve, err := resource.ParseAs[*resource.Curve](data)
		if err != nil || curve.Name != c.Name || len(curve.Keys) != c.Keys {
			t.Errorf("%s: %v\n%s", c.File, err, data)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-export", "godot", "-key", "a = 0:0", "-o", dir}, "-export"},
		{[]string{"-export", "nsgo", "-o", dir}, "-key"},
		{[]string{"-key", "a = 0:0", "-o", dir}, "-export"},
		{[]string{"-export", "nsgo", "-key", "a = 0:0,1", "-o", dir}, "-key"},
		{[]string{"-export", "nsgo", "-key", "a = 0:0", "-node", "Root", "-o", dir}, "-node"},
		{[]string{"-export", "nsgo", "-key", "a = 0:0"}, "-o"},
		{[]string{"walk.glb", "-export", "nsgo", "-key", "a = 0:0", "-o", dir}, "-key"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"fcurve"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("fcurve %v: code=%d stderr=%s, want usage error naming %s", tc.args, code, stderr, tc.want)
		}
	}
}
