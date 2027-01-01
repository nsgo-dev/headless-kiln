package clitests9

import (
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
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
		if !warned(doc.Diagnostics, "blend-rigid-body", want) {
			t.Errorf("no warning of %q in %+v", want, doc.Diagnostics)
		}
	}
}

// warned reports whether ds holds a warning of code whose message contains want.
func warned(ds []diag.Diagnostic, code, want string) bool {
	return slices.ContainsFunc(ds, func(d diag.Diagnostic) bool {
		return d.Severity == diag.Warning && d.Code == code && strings.Contains(d.Message, want)
	})
}

// strengthOf returns the strength of the first field of type typ, NaN for none.
func strengthOf(fields []scenesculpt.ForceField, typ string) float64 {
	for _, f := range fields {
		if f.Type == typ {
			return f.Strength
		}
	}
	return math.NaN()
}

// TestBlendFieldsAndLiquid runs kiln rigidbody, softbody and liquidsim on a .blend file with force fields of every type, a soft body, a rigid body world and a liquid domain: the fields weighed by each simulation's effector weights, the liquid's objects and settings standing for the globs and flags, and what each leaves out reported.
func TestBlendFieldsAndLiquid(t *testing.T) {
	dir := t.TempDir()
	sims, err := filepath.Abs(blendSims)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(sims, "fields_b52.blend")

	rb := clitest4.RunRigidbody(t, in, "-frames", "2", "-o", filepath.Join(dir, "rigid.glb"))
	if len(rb.Fields) != 6 || math.Abs(strengthOf(rb.Fields, scenesculpt.ForceFieldWind)-1.6) > 1e-6 {
		t.Errorf("rigidbody fields %+v, want 6 with wind at 0.8 of 2", rb.Fields)
	}
	if !warned(rb.Diagnostics, "blend-rigid-body", "no Magnetic force field") {
		t.Errorf("rigidbody: no magnetic field warning in %+v", rb.Diagnostics)
	}

	code, sb, out := clitest3.RunSoftBody(t, in, "-json", "-frames", "2", "-o", filepath.Join(dir, "soft.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("softbody exited %d: %s", code, out)
	}
	if len(sb.Fields) != 6 || math.Abs(strengthOf(sb.Fields, scenesculpt.ForceFieldWind)-1) > 1e-6 {
		t.Errorf("softbody fields %+v, want 6 with wind at 0.5 of 2", sb.Fields)
	}
	for _, want := range []string{"Floor: kiln softbody collides with its ground alone", "acts on both sides of its plane"} {
		if !warned(sb.Diagnostics, "blend-force-field", want) {
			t.Errorf("softbody: no warning of %q in %+v", want, sb.Diagnostics)
		}
	}

	code, stdout, stderr := clitest1.RunCapture(t, "liquidsim", "-json", "-sheet", "none", "-frames", "2", "-o", filepath.Join(dir, "liquid.glb"), in)
	if code != clicore.ExitOK {
		t.Fatalf("liquidsim exited %d: %s %s", code, stderr, stdout)
	}
	var lq cliassemble3.LiquidsimResult
	if err := json.Unmarshal([]byte(stdout), &lq); err != nil {
		t.Fatal(err)
	}
	st := lq.Stats
	if st == nil || st.Domain != "Tank" || !slices.Equal(st.Liquids, []string{"Water"}) || !slices.Equal(st.Inflows, []string{"Tap"}) || !slices.Equal(st.Obstacles, []string{"Rock"}) || st.Grid != [3]int{16, 16, 16} || st.FPS != 24 || st.Frames != 2 {
		t.Fatalf("liquidsim stats %+v", st)
	}
	for _, want := range []string{"Drain: kiln liquidsim has no outflow", "Guide: kiln liquidsim has no guide effectors", "the Wind field is left out"} {
		if !warned(lq.Diagnostics, "blend-liquid", want) {
			t.Errorf("liquidsim: no warning of %q in %+v", want, lq.Diagnostics)
		}
	}
}

// TestBlendLiquidMovesItsEffector runs kiln liquidsim on a .blend file whose effector, a board, has an action and rides a cart that has another: both play, and the board moves.
func TestBlendLiquidMovesItsEffector(t *testing.T) {
	in := filepath.Join(blendSims, "liquid_push_b52.blend")
	code, stdout, stderr := clitest1.RunCapture(t, "liquidsim", "-json", "-sheet", "none", "-o", filepath.Join(t.TempDir(), "push.glb"), in)
	if code != clicore.ExitOK {
		t.Fatalf("liquidsim exited %d: %s %s", code, stderr, stdout)
	}
	var doc cliassemble3.LiquidsimResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.Stats.Moving, []string{"Board"}) || !strings.Contains(doc.Moved, "BoardAction") || !strings.Contains(doc.Moved, "CartAction") || doc.Stats.Frames != 12 {
		t.Errorf("%q moved %v over %d frames, want both actions to move Board over 12: %+v", doc.Moved, doc.Stats.Moving, doc.Stats.Frames, doc.Diagnostics)
	}
}

// TestSoftbodyBlendSimulatesSoftBodiesAlone holds kiln softbody to simulating only a .blend file's objects with a Soft Body modifier, as Blender does: in the fields scene the 42-vertex icosphere Jelly, and not its floor, rigid body crate, liquid tank and flows. A file without a soft body fails.
func TestSoftbodyBlendSimulatesSoftBodiesAlone(t *testing.T) {
	dir := t.TempDir()
	sims, err := filepath.Abs(blendSims)
	if err != nil {
		t.Fatal(err)
	}
	code, sb, out := clitest3.RunSoftBody(t, filepath.Join(sims, "fields_b52.blend"), "-json", "-frames", "2", "-o", filepath.Join(dir, "soft.glb"))
	if code != clicore.ExitOK {
		t.Fatalf("softbody exited %d: %s", code, out)
	}
	if st := sb.Stats; st == nil || st.Particles != 42 || st.Triangles != 80 {
		t.Fatalf("softbody simulated %+v, want Jelly's 42 points and 80 triangles alone", sb.Stats)
	}
	if code, _, out := clitest3.RunSoftBody(t, filepath.Join(sims, "rigid_b52.blend"), "-json", "-frames", "2", "-o", filepath.Join(dir, "none.glb")); code == clicore.ExitOK || !strings.Contains(out, "no object with a Soft Body modifier") {
		t.Fatalf("softbody on a file without a soft body exited %d: %s", code, out)
	}
}
