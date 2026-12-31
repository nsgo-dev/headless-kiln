package clitests8

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeUnreadyGLB writes two boxes with no UVs and two identical materials, one box mirrored and scaled: a model the game-readiness checks of kiln check -budget fail and -fix repairs.
func writeUnreadyGLB(t *testing.T, path string) {
	t.Helper()
	writeTwoBoxes(t, path, func(_, _ *scene3d.Node, _ *scenemodel.Material) {})
}

// writeTwoBoxes writes the boxes of writeUnreadyGLB after change has moved them or painted the second one.
func writeTwoBoxes(t *testing.T, path string, change func(first, second *scene3d.Node, mat *scenemodel.Material)) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: -0.5, Y: 0, Z: 0.5},
		{X: 0.5, Y: 0, Z: 0.5},
		{X: 0.5, Y: 1, Z: 0.5},
		{X: -0.5, Y: 1, Z: 0.5},
		{X: -0.5, Y: 0, Z: -0.5},
		{X: 0.5, Y: 0, Z: -0.5},
		{X: 0.5, Y: 1, Z: -0.5},
		{X: -0.5, Y: 1, Z: -0.5},
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		5, 4, 7, 5, 7, 6,
		4, 0, 3, 4, 3, 7,
		1, 5, 6, 1, 6, 2,
		3, 2, 6, 3, 6, 7,
		4, 5, 1, 4, 1, 0,
	}
	normals := make([]math3d.Vec3, len(positions))
	for i, p := range positions {
		normals[i] = math3d.Vec3{X: p.X, Y: p.Y - 0.5, Z: p.Z}.Norm()
	}
	meshNoUV := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}

	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("box_a")
	n1.SetScale(math3d.Vec3{X: -2, Y: 2, Z: 2})
	root.AddChild(n1)

	n2 := scene3d.NewNode("box_b")
	n2.SetPosition(math3d.Vec3{X: 3, Y: 0, Z: 0})
	root.AddChild(n2)

	mat1 := scenemodel.Material{
		Name:      "Paint_A",
		BaseColor: math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.8, W: 1},
		Roughness: 0.5,
	}
	mat2 := mat1
	mat2.Name = "Paint_B"
	change(n1, n2, &mat2)

	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box_a": n1, "box_b": n2},
		Drawables: []*scenemodel.Drawable{
			{Object: "box_a", Node: n1, Parts: []scenemodel.Part{{MeshID: 1, MaterialID: 1, Mesh: meshNoUV, Material: mat1}}},
			{Object: "box_b", Node: n2, Parts: []scenemodel.Part{{MeshID: 2, MaterialID: 2, Mesh: meshNoUV, Material: mat2}}},
		},
	}

	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func checkCodes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

// TestCheckBudgetGameReadyAndFix holds a model to a platform preset: the game-readiness checks kiln preflight ran report as findings with a score, and -fix repairs the model, writes it and checks the repaired one.
func TestCheckBudgetGameReadyAndFix(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "broken.glb")
	out := filepath.Join(dir, "fixed.glb")
	writeUnreadyGLB(t, in)

	code, stdout, stderr := clitest1.RunCapture(t, "check", in, "-budget", "mobile", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("check -budget mobile: exit %d, want %d; stderr=%s", code, clicore.ExitFailed, stderr)
	}
	var before cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &before)
	codes := checkCodes(before.Diagnostics)
	for _, want := range []string{diag.CodeAssetUnappliedTransform, diag.CodeAssetDuplicateMaterials, diag.CodeAssetMissingUV} {
		if !slices.Contains(codes, want) {
			t.Errorf("findings %v lack %s", codes, want)
		}
	}
	if before.BudgetScore == nil || *before.BudgetScore >= 100 {
		t.Fatalf("budgetScore = %v, want a score under 100", before.BudgetScore)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "check", in, "-budget", "mobile", "-fix", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("check -fix: exit %d; stdout=%s stderr=%s", code, stdout, stderr)
	}
	var fixed cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &fixed)
	if fixed.Fix == nil || fixed.Fix.File != out || len(fixed.Fix.FixedChecks) == 0 || len(fixed.Fix.AppliedFixes) == 0 {
		t.Fatalf("fix = %+v", fixed.Fix)
	}
	if fixed.BudgetScore == nil || *fixed.BudgetScore <= fixed.Fix.ScoreBefore || fixed.Fix.ScoreBefore != *before.BudgetScore {
		t.Errorf("score %v after -fix, %d before it, %v without it", fixed.BudgetScore, fixed.Fix.ScoreBefore, *before.BudgetScore)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}

	// The repaired .glb holds through a round trip.
	if code, stdout, stderr := clitest1.RunCapture(t, "check", out, "-budget", "mobile"); code != clicore.ExitOK || !strings.Contains(stdout, "budget mobile: score ") {
		t.Fatalf("check of the repaired model: exit %d; stdout=%s stderr=%s", code, stdout, stderr)
	}
}

// TestCheckFixSeparates holds that -fix lifts a surface off the one of another material it shares a plane with, and that the repaired model no longer z-fights.
func TestCheckFixSeparates(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
	writeTwoBoxes(t, in, func(first, second *scene3d.Node, mat *scenemodel.Material) {
		first.SetScale(math3d.Vec3{X: 2, Y: 2, Z: 2})
		second.SetPosition(math3d.Vec3{X: .5, Y: 1.5})
		second.SetScale(math3d.Vec3{X: .5, Y: .5, Z: .5})
		mat.BaseColor.X = 1
	})
	overlaps := func(args ...string) (n int, res cliassemble3.CheckResult) {
		_, stdout, stderr := clitest1.RunCapture(t, append([]string{"check", "-budget", "mobile", "-json"}, args...)...)
		if stdout == "" {
			t.Fatal(stderr)
		}
		clitest1.DecodeOne(t, stdout, &res)
		for _, c := range checkCodes(res.Diagnostics) {
			if c == diag.CodeCoplanarOverlap {
				n++
			}
		}
		return n, res
	}
	if n, _ := overlaps(in); n != 1 {
		t.Fatalf("%d overlaps before the repair, want 1", n)
	}
	n, res := overlaps(in, "-fix", "-o", out)
	if n != 0 || res.Fix == nil || !slices.ContainsFunc(res.Fix.AppliedFixes, func(f string) bool { return strings.HasPrefix(f, "lifted ") }) {
		t.Errorf("%d overlaps after the repair, fix %+v", n, res.Fix)
	}
	if n, _ := overlaps(out); n != 0 {
		t.Errorf("%d overlaps in the repaired file", n)
	}
}

// TestCheckGLBLimits holds a model's .glb to the file size, GPU memory and influence limits kiln glbbudget held it to.
func TestCheckGLBLimits(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	writeUnreadyGLB(t, in)
	code, stdout, stderr := clitest1.RunCapture(t, "check", in, "-max-file-mb", "0.0001", "-max-vram-mb", "0.0001", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want %d; stderr=%s", code, clicore.ExitFailed, stderr)
	}
	var doc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &doc)
	var msgs []string
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeBudgetExceeded {
			msgs = append(msgs, d.Message)
		}
	}
	if len(msgs) != 2 || !slices.ContainsFunc(msgs, func(m string) bool { return strings.HasPrefix(m, "file size ") }) || !slices.ContainsFunc(msgs, func(m string) bool { return strings.HasPrefix(m, "total VRAM ") }) {
		t.Errorf("budget findings %q, want the file size and the VRAM", msgs)
	}
	if doc.BudgetScore != nil {
		t.Errorf("budgetScore %d without a -budget preset", *doc.BudgetScore)
	}
	plain, _, _ := clitest1.RunCapture(t, "check", in)
	if code, stdout, _ := clitest1.RunCapture(t, "check", in, "-max-file-mb", "100", "-max-vram-mb", "100", "-max-influences", "4"); code != plain || strings.Contains(stdout, string(diag.CodeBudgetExceeded)) {
		t.Errorf("roomy limits: exit %d, want %d as without them, and no budget finding; stdout=%s", code, plain, stdout)
	}
}

func TestCheckBudgetUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	writeUnreadyGLB(t, in)
	scene := filepath.Join(dir, "a.scene.yaml")
	if err := os.WriteFile(scene, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{in, "-budget", "bogus"},
		{in, "-fix", "-o", filepath.Join(dir, "x.glb")},
		{in, "-o", filepath.Join(dir, "x.glb")},
		{in, "-budget", "nsgo", "-fix"},
		{in, "-budget", "nsgo", "-fix", "-o", filepath.Join(dir, "x.obj")},
		{scene, "-budget", "nsgo", "-fix", "-o", filepath.Join(dir, "x.glb")},
		{scene, "-max-file-mb", "1"},
		{in, in, "-budget", "nsgo", "-fix", "-o", filepath.Join(dir, "x.glb")},
		{in, "-max-vram-mb", "-1"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"check"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("check %v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr)
		}
	}
}
