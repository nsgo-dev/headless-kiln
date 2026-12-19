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
