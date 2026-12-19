package clitest4

import (
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// graphRig is the skinned template's rig with in-place walk and run clips and an idle, and hero.animgraph.yaml beside it.
func GraphRig(t *testing.T) string {
	t.Helper()
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-in-place")
	clitest3.ClipRun(t, dir, "run", "-in-place")
	clitest3.ClipRun(t, dir, "idle", "-duration", "2")
	clitest1.WriteTestFile(t, filepath.Join(dir, "hero.animgraph.yaml"), clitest1.HeroGraph)
	return dir
}
