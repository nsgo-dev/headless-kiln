package clitests10

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestSoftBodyCLIDropMorph(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "jelly.glb")
	out := filepath.Join(dir, "jelly_soft.glb")
	clitest3.WriteSoftBodyTestCube(t, in)

	code, doc, msg := clitest3.RunSoftBody(t, in, "-drop-height", "0.8", "-frames", "12", "-pull", "0.7", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("softbody exit %d: %s", code, msg)
	}
	if !doc.OK || doc.Format != "morph" || doc.Stats == nil || doc.Stats.MorphTargets != 12 || doc.Stats.Frames != 12 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Stats.GroundY == nil || doc.Stats.BoundsMin[1] < *doc.Stats.GroundY || doc.Stats.BoundsMax[1] > 1.8+1e-6 {
		t.Fatalf("drop left the ground-to-drop-height range: %+v", doc.Stats)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Meshes[0].Primitives[0].Targets) != 12 || len(loaded.Animations) != 1 {
		t.Fatalf("want 12 morph targets and one weights clip, got %d targets and %d clips", len(loaded.Meshes[0].Primitives[0].Targets), len(loaded.Animations))
	}
}

func TestSoftBodyCLIFollowsClipIntoVAT(t *testing.T) {
	dir := t.TempDir()
	rig := clitest3.WriteTestRiggedGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "vat")

	code, doc, msg := clitest3.RunSoftBody(t, rig, "-goal", "1", "-fps", "10", "-ground", "none", "-format", "vat", "-out-dir", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("softbody exit %d: %s", code, msg)
	}
	s := doc.Stats
	if s.Clip != "walk" || s.Frames != 11 || s.MaxGoalDeviation != 0 || s.PinnedParticles != s.Particles || s.GroundY != nil {
		t.Fatalf("goal 1 should replay the clip exactly: %+v", s)
	}
	if doc.VAT == nil || doc.VAT.Frames != 11 || doc.VAT.VertexCount != 4 {
		t.Fatalf("unexpected VAT metadata: %+v", doc.VAT)
	}
	for _, f := range []string{doc.PosTexture, doc.NormTexture, doc.MetadataFile, doc.File} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("missing bundle file: %v", err)
		}
	}
}

func TestSoftBodyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "jelly.glb")
	clitest3.WriteSoftBodyTestCube(t, in)
	out := filepath.Join(dir, "o.glb")
	for _, args := range [][]string{
		{},
		{in},
		{in, "-o", filepath.Join(dir, "o.obj")},
		{in, "-o", out, "-format", "fbx"},
		{in, "-o", out, "-ground", "lava"},
		{in, "-o", out, "-velocity", "1,2"},
		{in, "-o", out, "-goal", "0.5", "-goal-gradient", "y"},
		{in, "-o", out, "-goal-vcolor", "r", "-goal-gradient", "y"},
	} {
		if code, _, msg := clitest3.RunSoftBody(t, args...); code != clicore.ExitUsage {
			t.Errorf("softbody %v: exit %d, want usage error: %s", args, code, msg)
		}
	}
	if code, _, _ := clitest3.RunSoftBody(t, in, "-o", out, "-goal", "1.5"); code == clicore.ExitOK {
		t.Error("-goal 1.5 should fail")
	}
}
