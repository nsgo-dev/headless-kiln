package clitests7

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestMorphCLIFacialPackAuditAndReload(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "head.glb")
	out := filepath.Join(dir, "head-facial.glb")
	clitest2.WriteMorphTestHeadGLB(t, src, true)

	// Generate facial pack with JSON output.
	code, stdout, stderr := clitest1.RunCapture(t, "morph", "-pack", "facial", "-o", out, "-json", src)
	if code != clicore.ExitOK {
		t.Fatalf("morph -pack facial failed (%d): %s", code, stderr)
	}
	var genRes clipose.MorphResult
	if err := json.Unmarshal([]byte(stdout), &genRes); err != nil {
		t.Fatalf("unmarshal morph json: %v\n%s", err, stdout)
	}
	if !genRes.OK || genRes.File != out || genRes.Bytes <= 0 {
		t.Fatalf("unexpected morph result: %+v", genRes)
	}
	if len(genRes.Generated) != len(authormorph.FacialMorphNames) {
		t.Fatalf("generated %d targets, want %d", len(genRes.Generated), len(authormorph.FacialMorphNames))
	}

	// The preexisting target and the facial targets pass the audit in the saved GLB.
	code, stdout, stderr = clitest1.RunCapture(t, "shape", "check", "-set", "none", "-json", out)
	if code != clicore.ExitOK {
		t.Fatalf("shape check -set none failed (%d): %s", code, stderr)
	}
	var check climesh.ShapeResult
	if err := json.Unmarshal([]byte(stdout), &check); err != nil {
		t.Fatalf("unmarshal check json: %v\n%s", err, stdout)
	}
	if !check.OK || check.Audit == nil || !check.Audit.Passed || len(check.Audit.Targets) != len(authormorph.FacialMorphNames)+1 {
		t.Fatalf("reloaded GLB audit failed: %+v", check.Audit)
	}
	for _, st := range check.Audit.Targets {
		if !st.Finite || st.AffectedVertices == 0 || st.MaxDelta <= 0 {
			t.Errorf("reloaded target %q has invalid stats: %+v", st.Name, st)
		}
	}
}

func TestMorphCLIDamagePackAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "prop.glb")
	out1 := filepath.Join(dir, "prop-dmg-1.glb")
	out2 := filepath.Join(dir, "prop-dmg-2.glb")
	clitest2.WriteMorphTestHeadGLB(t, src, false)

	code, _, stderr := clitest1.RunCapture(t, "morph", "-pack", "damage", "-seed", "77", "-strength", "0.8", "-o", out1, src)
	if code != clicore.ExitOK {
		t.Fatalf("morph damage run 1 failed (%d): %s", code, stderr)
	}
	code, _, stderr = clitest1.RunCapture(t, "morph", "-pack", "damage", "-seed", "77", "-strength", "0.8", "-o", out2, src)
	if code != clicore.ExitOK {
		t.Fatalf("morph damage run 2 failed (%d): %s", code, stderr)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("morph -pack damage output GLB is not deterministic across identical runs")
	}

	// Verify explicit -targets works and validates usage errors.
	outCustom := filepath.Join(dir, "prop-custom.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "morph", "-targets", "dent,twist", "-seed", "77", "-o", outCustom, "-json", src)
	if code != clicore.ExitOK {
		t.Fatalf("morph -targets failed (%d): %s", code, stderr)
	}
	var res clipose.MorphResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(res.Generated) != 2 || res.Generated[0] != "dent" || res.Generated[1] != "twist" {
		t.Fatalf("unexpected generated list: %v", res.Generated)
	}

	// Missing action flag -> usage error.
	code, _, _ = clitest1.RunCapture(t, "morph", src)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage when no action flag given, got %d", code)
	}
}
