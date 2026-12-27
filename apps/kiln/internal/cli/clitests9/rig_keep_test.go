package clitests9

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// rigKeepCheck bakes the walk of rig and out at several times and checks every out vertex is want(rig vertex) within 1e-4 times scale.
func rigKeepCheck(t *testing.T, dir, rig, out string, scale float64, want func([3]float64) [3]float64) {
	t.Helper()
	for _, at := range []float64{0, 0.37, 0.81} {
		a, b := clitest4.PoseBakeWorld(t, dir, rig, at), clitest4.PoseBakeWorld(t, dir, out, at)
		if len(a) == 0 || len(a) != len(b) {
			t.Fatalf("t=%g: %d vs %d baked coordinates", at, len(a), len(b))
		}
		worst := 0.0
		for i := 0; i < len(a); i += 3 {
			w := want([3]float64{float64(a[i]), float64(a[i+1]), float64(a[i+2])})
			for k := range 3 {
				worst = math.Max(worst, math.Abs(w[k]-float64(b[i+k])))
			}
		}
		if worst > 1e-4*scale {
			t.Errorf("t=%g: walk off by %g (tolerance %g)", at, worst, 1e-4*scale)
		}
	}
}

func rotY(p [3]float64, deg float64) [3]float64 {
	s, c := math.Sincos(deg * math.Pi / 180)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

// TestPivotAboutKeepsWalkCLI converts the template rig's walk to centimetres and turns it a quarter about its bottom center: bones, bind matrices and keys move with the vertices, so the walk lands where the turned, 100 times larger walk does.
func TestPivotAboutKeepsWalkCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "rig.cm.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "pivot", rig, "-units", "m-to-cm", "-rotate", "0,90,0", "-origin", "keep", "-about", "bottom-center", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pivot: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res struct {
		RigKept   bool                          `json:"rigKept"`
		OldBounds struct{ Min, Max [3]float64 } `json:"oldBounds"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || !res.RigKept {
		t.Fatalf("unexpected pivot result %v: %s", err, stdout)
	}
	lo, hi := res.OldBounds.Min, res.OldBounds.Max
	pv := [3]float64{(lo[0] + hi[0]) / 2, lo[1], (lo[2] + hi[2]) / 2}
	rigKeepCheck(t, dir, rig, out, 100, func(p [3]float64) [3]float64 {
		r := rotY([3]float64{p[0] - pv[0], p[1] - pv[1], p[2] - pv[2]}, 90)
		return [3]float64{pv[0] + 100*r[0], pv[1] + 100*r[1], pv[2] + 100*r[2]}
	})
}

// TestPivotKeepsWalkCLI converts the walk from centimetres, turns it and moves its bottom center to the origin without dropping the clip.
func TestPivotKeepsWalkCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "rig.pivot.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "pivot", rig, "-units", "cm-to-m", "-rotate-y", "90", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pivot: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res clipose.PivotResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || !res.RigKept || res.ScaleApplied != 0.01 {
		t.Fatalf("unexpected pivot result %v: %s", err, stdout)
	}
	sh := res.Shift
	rigKeepCheck(t, dir, rig, out, 0.01, func(p [3]float64) [3]float64 {
		r := rotY(p, 90)
		return [3]float64{sh[0] + 0.01*r[0], sh[1] + 0.01*r[1], sh[2] + 0.01*r[2]}
	})
}

// TestPivotFitKeepsWalkCLI fits a Z-up reading of the walk to one metre and grounds it without dropping the clip.
func TestPivotFitKeepsWalkCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "rig.fit.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "pivot", rig, "-fit-height", "1", "-axis-convert", "z-up-to-y-up", "-rotate-y", "30", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pivot: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res clipose.PivotResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || !res.RigKept {
		t.Fatalf("unexpected pivot result %v: %s", err, stdout)
	}
	s, tr := res.ScaleApplied, res.Shift
	rigKeepCheck(t, dir, rig, out, s, func(p [3]float64) [3]float64 {
		r := rotY([3]float64{p[0], p[2], -p[1]}, 30)
		return [3]float64{tr[0] + s*r[0], tr[1] + s*r[1], tr[2] + s*r[2]}
	})
}

// TestRigKeepRefusesNonUniformCLI checks scales a rig cannot follow are usage errors that point at pose rescale, and a snapped pivot is refused rather than baked.
func TestRigKeepRefusesNonUniformCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	out := filepath.Join(dir, "out.glb")
	for _, tc := range []struct {
		name, want string
		args       []string
	}{
		{"pivot sy", "pose rescale", []string{"pivot", rig, "-scale", "1,2,1", "-o", out}},
		{"pivot mirror", "pose rescale", []string{"pivot", rig, "-scale", "-1", "-o", out}},
		{"pivot stretch", "pose rescale", []string{"pivot", rig, "-fit-box", "1,2,3", "-stretch", "-o", out}},
		{"pivot stretch dae", "pose rescale", []string{"pivot", rig, "-fit-box", "1,2,3", "-stretch", "-o", filepath.Join(dir, "out.dae")}},
		{"pivot stretch usda", "pose rescale", []string{"pivot", rig, "-fit-box", "1,2,3", "-stretch", "-o", filepath.Join(dir, "out.usda")}},
		{"pivot snap", "-snap-grid", []string{"pivot", rig, "-snap-grid", "0.1", "-o", out}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, _, stderr := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, want usage error mentioning %q:\n%s", code, tc.want, stderr)
			}
		})
	}
}

// TestPivotWarnsDroppedRigCLI checks a format that cannot carry the rig warns instead of dropping it silently.
func TestPivotWarnsDroppedRigCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	code, stdout, stderr := clitest1.RunCapture(t, "pivot", filepath.Join(dir, "rig.glb"), "-o", filepath.Join(dir, "rig.obj"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pivot: exit %d\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "model-dropped-content") || !strings.Contains(stdout, "1 clip") {
		t.Fatalf("missing dropped-rig warning: %s", stdout)
	}
}

// TestSplitKeepsWalkCLI splits the walk into one file and into a recentred part: both keep the skin and the clip, and the part's bones and bind matrices move with its vertices.
func TestSplitKeepsWalkCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	one := filepath.Join(dir, "one.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "split", rig, "-o", one, "-out-dir", dir, "-recenter", "bottom", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("split: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res struct {
		Parts []struct {
			File           string     `json:"file"`
			Skins          int        `json:"skins"`
			Clips          int        `json:"clips"`
			OriginalOffset [3]float64 `json:"originalOffset"`
		} `json:"parts"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || len(res.Parts) != 1 || res.Parts[0].Skins != 1 || res.Parts[0].Clips != 1 {
		t.Fatalf("want one part with a skin and a clip (%v): %s", err, stdout)
	}
	rigKeepCheck(t, dir, rig, one, 1, func(p [3]float64) [3]float64 { return p })
	o := res.Parts[0].OriginalOffset
	if o == ([3]float64{}) {
		t.Fatalf("the part was not moved: %s", stdout)
	}
	rigKeepCheck(t, dir, rig, filepath.Join(dir, res.Parts[0].File), 1, func(p [3]float64) [3]float64 {
		return [3]float64{p[0] - o[0], p[1] - o[1], p[2] - o[2]}
	})
}
