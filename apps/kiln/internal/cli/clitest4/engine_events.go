package clitest4

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// engxRig is the skinned template's rig with an idle carrying three events.
func EngxRig(t *testing.T) string {
	t.Helper()
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	rig := filepath.Join(dir, "rig.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-clip", "idle", "-clear", "-add", "0.25:footstep_l,0.5:hit:heavy,0.75:footstep_r", "-o", rig, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("clip events -add: exit %d\n%s\n%s", code, stdout, stderr)
	}
	return dir
}
