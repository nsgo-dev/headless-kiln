package clitests9

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// The tests run from internal/cli (TestMain).
var blendSims = filepath.Join("..", "formats", "blendsim", "testdata")

// TestRigidbodyBlendWorld bakes a .blend file's rigid body world with kiln rigidbody: its bodies and constraints, frame rate, frame range and substeps standing for -bodies and the flags, its other objects left out, and what it approximates reported.
func TestRigidbodyBlendWorld(t *testing.T) {
	dir := t.TempDir()
	sims, err := filepath.Abs(blendSims)
	if err != nil {
		t.Fatal(err)
	}
	doc := clitest4.RunRigidbody(t, filepath.Join(sims, "rigid_b52.blend"), "-o", filepath.Join(dir, "pile.glb"))
	if doc.Active != 4 || doc.Passive != 1 || doc.FPS != 24 || doc.Frames != 15 || doc.Substeps != 10 || doc.Iterations != 10 || doc.Keys != 16 {
		t.Fatalf("pile: %+v", doc)
	}

	doc = clitest4.RunRigidbody(t, filepath.Join(sims, "joints_b52.blend"), "-frames", "12", "-o", filepath.Join(dir, "joints.glb"))
	if doc.Active != 8 || doc.Passive != 2 || doc.Frames != 12 || len(doc.Constraints) != 8 {
		t.Fatalf("joints: %d active, %d passive, %d frames, constraints %+v", doc.Active, doc.Passive, doc.Frames, doc.Constraints)
	}
	for _, want := range []string{"no cylinder shape", "collision margin", "turned, so its limits", "part of the compound body"} {
		if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool {
			return d.Severity == diag.Warning && d.Code == "blend-rigid-body" && strings.Contains(d.Message, want)
		}) {
			t.Errorf("no warning of %q in %+v", want, doc.Diagnostics)
		}
	}
}
