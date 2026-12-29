package clitests15

import (
	"image"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// TestFrameFoldersHoldTheirFrames packs the folder kiln turntable writes, whose contact sheet and depth pass lie beside its frames: each command that takes a folder of frames reads the frames and nothing else.
func TestFrameFoldersHoldTheirFrames(t *testing.T) {
	t.Chdir(t.TempDir())
	clitest3.WriteTestGLB(t, "cube.glb", "block", clitest1.MakeCLISharpCube(1), nil)
	run := func(args string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, strings.Fields(args)...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", args, code, stdout, stderr)
		}
		return stdout
	}
	run("turntable cube.glb -frames 4 -size 32x32 -transparent -device cpu -o turn")
	if out := run("texsheet -in-dir turn -o sheet.png"); !strings.Contains(out, "4 frames, cell=32x32") {
		t.Errorf("kiln texsheet packs %q, want the 4 frames in cells of their size", out)
	}
	if b := clitest1.ReadPNG(t, "sheet.png").Bounds(); b != image.Rect(0, 0, 64, 64) {
		t.Errorf("the sheet is %v, want 2 by 2 cells of 32", b)
	}
	if out := run("texatlas turn -o atlas"); !strings.Contains(out, "packed 4 sprites") {
		t.Errorf("kiln texatlas says %q, want 4 sprites", out)
	}
	run("spriteframes turn -loop none -o flip")
	run("flashcheck turn")
	if code, stdout, _ := clitest1.RunCapture(t, "pixellint", "turn"); code != clicore.ExitOK && code != clicore.ExitFailed || !strings.Contains(stdout, "frame-000004.png") || strings.Contains(stdout, "contact.png") {
		t.Errorf("kiln pixellint: exit %d, want findings on the frames alone\n%s", code, stdout)
	}
}
