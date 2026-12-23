package clitests1

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestAnimPropagateCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.AsmtWriteTestGLB(t, in)

	code, stdout, stderr := clitest1.RunCapture(t, "animpropagate", in, "-time", "0.2", "-mode", "to", "-to", "0.5", "-joints", "Hips", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK         bool   `json:"ok"`
		Command    string `json:"command"`
		Mode       string `json:"mode"`
		Source     string `json:"source"`
		KeysEdited int    `json:"keysEdited"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animpropagate" || resp.Mode != "to" || resp.Source != "pose" || resp.KeysEdited != 6 {
		t.Fatalf("unexpected report: %+v", resp)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "animpropagate", in, "-rest", "-mode", "keys", "-at", "0.4, 0.6", "-o", out)
	if code != clicore.ExitOK || !strings.Contains(stdout, "source=rest") || !strings.Contains(stdout, "keys=4") {
		t.Fatalf("rest exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
}

func TestAnimPropagateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.AsmtWriteTestGLB(t, in)
	for _, args := range [][]string{
		{in},
		{in, "-time", "0.2"},
		{in, "-time", "0.2", "-o", filepath.Join(dir, "out.gltf")},
		{in, "-o", out},
		{in, "-rest", "-o", out},
		{in, "-time", "0.2", "-mode", "to", "-o", out},
		{in, "-time", "0.2", "-to", "0.5", "-o", out},
		{in, "-time", "0.5", "-mode", "to", "-to", "0.2", "-o", out},
		{in, "-time", "0.2", "-mode", "keys", "-o", out},
		{in, "-time", "0.2", "-mode", "keys", "-at", "0.4,soon", "-o", out},
		{in, "-time", "0.2", "-mode", "sideways", "-o", out},
		{in, "-time", "0.2", "-channels", "colour", "-o", out},
		{in, in, "-time", "0.2", "-o", out},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"animpropagate"}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("args=%v exit=%d, want ExitUsage", args, code)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "animpropagate", in, "-time", "0.2", "-joints", "Tail", "-o", out, "-json")
	if code != clicore.ExitFailed || !strings.Contains(stdout, "no node matches Tail") {
		t.Fatalf("unknown joint exit=%d stdout=%s", code, stdout)
	}
}
