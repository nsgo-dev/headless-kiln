package clitests9

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestRigWeightTransfer(t *testing.T) {
	dir := t.TempDir()
	srcGLB, srcRep := clitest4.RigModel(t, dir, clitest2.RigHuman)

	outGLB := filepath.Join(dir, "transferred.glb")
	code, st, stderr := clitest1.RunCapture(t, "rig", clitest2.RigHuman, "-transfer-weights", srcGLB, "-o", outGLB, "-json")
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitOK {
		t.Fatalf("rig -transfer-weights: exit %d\n%s\n%s", code, st, stderr)
	}
	if rr.Weights == nil || rr.Weights.Transferred == 0 || rr.Weights.Vertices != srcRep.Vertices {
		t.Fatalf("weights report = %+v, want transferred > 0 and vertices = %d", rr.Weights, srcRep.Vertices)
	}
	if len(rr.Bones) != len(srcRep.Bones) {
		t.Fatalf("transferred bones = %d, want %d", len(rr.Bones), len(srcRep.Bones))
	}
	doc, err := gltf.LoadFS(os.DirFS(dir), filepath.Base(outGLB))
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != len(srcRep.Bones) {
		t.Fatalf("exported skins = %d (%d joints), want 1 (%d joints)", len(doc.Skins), len(doc.Skins[0].Joints), len(srcRep.Bones))
	}
}

func TestRigWeightToolsOnSkinnedGLB(t *testing.T) {
	dir := t.TempDir()
	srcGLB, srcRep := clitest4.RigModel(t, dir, clitest2.RigHuman)

	outGLB := filepath.Join(dir, "edited.glb")
	code, st, stderr := clitest1.RunCapture(t, "rig", srcGLB,
		"-smooth-weights", "2",
		"-smooth-factor", "0.5",
		"-mirror-weights", "x",
		"-mirror-dir", "+to-",
		"-clean-weights", "0.01",
		"-limit-weights", "2",
		"-normalize-weights",
		"-o", outGLB,
		"-json",
	)
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitOK {
		t.Fatalf("rig weight tools: exit %d\n%s\n%s", code, st, stderr)
	}
	if rr.Weights == nil {
		t.Fatal("expected non-nil weights report")
	}
	if rr.Weights.Smoothed != srcRep.Vertices || rr.Weights.SmoothIterations != 2 {
		t.Errorf("smooth = %+v, want smoothed=%d iterations=2", rr.Weights, srcRep.Vertices)
	}
	if rr.Weights.Mirrored == 0 || rr.Weights.MirroredBones == 0 {
		t.Errorf("mirror = %+v, want mirrored > 0 and mirroredBones > 0", rr.Weights)
	}
	if w := rr.Weights; w.MirrorExact+w.MirrorNearest == 0 || len(w.NoMirror) != min(w.MirrorNearest+w.MirrorMissing, 32) {
		t.Errorf("mirror matches = %d exact, %d nearest, %d missing, %d listed", w.MirrorExact, w.MirrorNearest, w.MirrorMissing, len(w.NoMirror))
	}
	if rr.Weights.Normalized != srcRep.Vertices {
		t.Errorf("normalized = %d, want %d", rr.Weights.Normalized, srcRep.Vertices)
	}
	if rr.MaxInfluences > 2 || rr.Weights.MaxInfluences > 2 {
		t.Errorf("maxInfluences = %d (weights=%d), want <= 2", rr.MaxInfluences, rr.Weights.MaxInfluences)
	}

	code, st, stderr = clitest1.RunCapture(t, "rig", srcGLB, "-mirror-weights", "x", "-o", filepath.Join(dir, "mirrored.glb"))
	if code != clicore.ExitOK || !strings.Contains(st, "bone pairs:") || !strings.Contains(st, " exact, ") {
		t.Errorf("rig -mirror-weights: exit %d, want a mirror line\n%s\n%s", code, st, stderr)
	}

	// Verify the exported GLB actually respects the 2-influence limit and unit weight sum.
	sc := clitest2.LoadRestScene(t, outGLB)
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			ps := d.Parts[pi].Skin
			if ps == nil {
				continue
			}
			for v, w := range ps.Weights {
				nz := 0
				for _, c := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if c > 0 {
						nz++
					}
				}
				if nz > 2 {
					t.Fatalf("v%d has %d nonzero influences, want <= 2", v, nz)
				}
				sum := float64(w.X + w.Y + w.Z + w.W)
				if math.Abs(sum-1.0) > 1e-5 {
					t.Fatalf("v%d weight sum = %g, want 1.0", v, sum)
				}
			}
		}
	}
}

func TestRigWeightToolsFlagValidation(t *testing.T) {
	cases := [][]string{
		{"rig", clitest2.RigHuman, "-limit-weights", "5"},
		{"rig", clitest2.RigHuman, "-clean-weights", "-0.1"},
		{"rig", clitest2.RigHuman, "-smooth-weights", "-1"},
		{"rig", clitest2.RigHuman, "-smooth-factor", "1.5"},
		{"rig", clitest2.RigHuman, "-mirror-weights", "w"},
		{"rig", clitest2.RigHuman, "-mirror-dir", "left"},
		{"rig", clitest2.RigHuman, "-mirror-weights", "x", "-mirror-tolerance", "0"},
		{"rig", clitest2.RigHuman, "-mirror-weights", "x", "-mirror-tolerance", "NaN"},
		{"rig", clitest2.RigHuman, "-transfer-weights", "not-a-glb.obj"},
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("%v: exit = %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

func TestRigWeightLocksAndLevels(t *testing.T) {
	dir := t.TempDir()
	srcGLB, srcRep := clitest4.RigModel(t, dir, clitest2.RigHuman)

	outGLB := filepath.Join(dir, "levelled.glb")
	code, st, stderr := clitest1.RunCapture(t, "rig", srcGLB,
		"-lock-weights", "Hips",
		"-levels-weights", "0,1.5",
		"-levels-bones", "Spine",
		"-smooth-weights", "2",
		"-normalize-weights",
		"-o", outGLB,
		"-json",
	)
	var rr clitintmask.RigResult
	clitest1.DecodeOne(t, st, &rr)
	if code != clicore.ExitOK {
		t.Fatalf("rig -lock-weights -levels-weights: exit %d\n%s\n%s", code, st, stderr)
	}
	if rr.Weights == nil || rr.Weights.Levelled == 0 || rr.Weights.Normalized != srcRep.Vertices {
		t.Fatalf("weights report = %+v, want levelled > 0 and normalized = %d", rr.Weights, srcRep.Vertices)
	}

	// Every vertex keeps the weight it gave the locked Hips, where the locks could hold.
	hipsWeights := func(path string) []float64 {
		sc := clitest2.LoadRestScene(t, path)
		var out []float64
		for _, d := range sc.Built.Drawables {
			hips := -1
			for k, j := range d.Skin.Joints {
				if j.Name == "Hips" {
					hips = k
				}
			}
			for pi := range d.Parts {
				ps := d.Parts[pi].Skin
				if ps == nil || hips < 0 {
					continue
				}
				for v, w := range ps.Weights {
					s := 0.0
					for k, c := range [4]float32{w.X, w.Y, w.Z, w.W} {
						if int(ps.Joints[v][k]) == hips {
							s += float64(c)
						}
					}
					out = append(out, s)
				}
			}
		}
		return out
	}
	before, after := hipsWeights(srcGLB), hipsWeights(outGLB)
	if len(before) != len(after) || len(before) == 0 {
		t.Fatalf("hips weights: %d before, %d after", len(before), len(after))
	}
	moved := 0
	for v := range before {
		if math.Abs(before[v]-after[v]) > 1e-5 {
			moved++
		}
	}
	if moved > rr.Weights.LockConflicts {
		t.Errorf("%d vertices changed their Hips weight, more than the %d lock conflicts", moved, rr.Weights.LockConflicts)
	}

	for _, args := range [][]string{
		{"rig", srcGLB, "-lock-weights", "Hips"},
		{"rig", srcGLB, "-levels-bones", "Spine"},
		{"rig", srcGLB, "-levels-weights", "0.1"},
		{"rig", srcGLB, "-levels-weights", "2,1"},
		{"rig", srcGLB, "-levels-weights", "0,-1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit = %d, want %d", args, code, clicore.ExitUsage)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "rig", srcGLB, "-lock-weights", "NoSuchBone", "-normalize-weights", "-o", filepath.Join(dir, "bad.glb")); code == clicore.ExitOK {
		t.Error("-lock-weights naming no bone should fail")
	}
}
