package clitests1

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

func TestAnimBreakdownCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.AsmtWriteTestGLB(t, in)

	code, stdout, stderr := clitest1.RunCapture(t, "animbreakdown", in, "-time", "0.15", "-factor", "0.25", "-joints", "Hips", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK           bool   `json:"ok"`
		Command      string `json:"command"`
		Mode         string `json:"mode"`
		KeysInserted int    `json:"keysInserted"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animbreakdown" || resp.Mode != "breakdown" || resp.KeysInserted != 2 {
		t.Fatalf("unexpected report: %+v", resp)
	}
	glb, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(doc.Animations[0].Channels[0].Times); n != 10 {
		t.Fatalf("output has %d keys, want 10", n)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "animbreakdown", in, "-mode", "relax", "-from", "0.2", "-to", "0.5", "-factor", "1", "-o", out)
	if code != clicore.ExitOK || !strings.Contains(stdout, "mode=relax") || !strings.Contains(stdout, "keys=8") {
		t.Fatalf("relax exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
}

func TestAnimBreakdownCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.AsmtWriteTestGLB(t, in)
	for _, args := range [][]string{
		{in},
		{in, "-o", out},
		{in, "-time", "0.2", "-o", filepath.Join(dir, "out.gltf")},
		{in, "-time", "0.2", "-from", "0.1", "-to", "0.3", "-o", out},
		{in, "-mode", "push", "-from", "0.1", "-o", out},
		{in, "-from", "0.1", "-to", "0.3", "-o", out},
		{in, "-mode", "relax", "-from", "0.3", "-to", "0.1", "-o", out},
		{in, "-mode", "push", "-time", "0.2", "-factor", "1", "-o", out},
		{in, "-mode", "neighbor", "-time", "0.2", "-factor", "1.5", "-o", out},
		{in, "-mode", "wiggle", "-time", "0.2", "-o", out},
		{in, "-time", "0.2", "-channels", "colour", "-o", out},
		{in, in, "-time", "0.2", "-o", out},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"animbreakdown"}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("args=%v exit=%d, want ExitUsage", args, code)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "animbreakdown", in, "-time", "0.2", "-joints", "Tail", "-o", out, "-json")
	if code != clicore.ExitFailed || !strings.Contains(stdout, "no node matches Tail") {
		t.Fatalf("unknown joint exit=%d stdout=%s", code, stdout)
	}
}
