package clitests15

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestLevelToolsWriteScenesThatCheck marks up a level that is a model, for which kiln spawns and kiln vcams write a new scene: kiln check, which kiln sends their readers to, finds a camera, a light and no error in it. kiln navmesh writes a scene of the navigation mesh alone, and says so.
func TestLevelToolsWriteScenesThatCheck(t *testing.T) {
	t.Chdir(t.TempDir())
	run := func(args string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, strings.Fields(args)...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", args, code, stdout, stderr)
		}
		return stdout
	}
	run("gen kit dungeon -size 16x16 -rooms 4 -seed 5 -o level.glb")
	run("spawns level.glb -spawns 2 -respawns 1 -pickups 3 -engine nsgo -o marked.glb")
	run("vcams level.glb -o cameras.scene.yaml")
	for _, scene := range []string{"level.spawns.scene.yaml", "cameras.scene.yaml"} {
		run("check " + scene)
	}
	var doc struct {
		Diagnostics []diag.Diagnostic
	}
	clitest1.DecodeOne(t, run("navmesh level.glb -engine nsgo -o nav.json -json"), &doc)
	if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Severity == diag.Info && strings.Contains(d.Message, "holds only the navMesh")
	}) {
		t.Errorf("kiln navmesh says %+v, not what its scene leaves out", doc.Diagnostics)
	}
}
