package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// lipJawRun runs kiln lip with args on model, writing the clip and its timeline into dir under stem, and returns the report and the timeline.
func lipJawRun(t *testing.T, dir, stem, model string, args ...string) (string, cliassemble3.LipResult, authormorph.LipSyncTimeline) {
	t.Helper()
	out := filepath.Join(dir, stem+".glb")
	tl := filepath.Join(dir, stem+".json")
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"lip", model, "-o", out, "-timeline", tl, "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("lip %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var res cliassemble3.LipResult
	clitest1.DecodeOne(t, stdout, &res)
	var tim authormorph.LipSyncTimeline
	if err := json.Unmarshal(clitest3.ReadFile(t, tl), &tim); err != nil {
		t.Fatal(err)
	}
	if len(tim.Jaw) != 0 && len(tim.Jaw) != len(tim.Times) {
		t.Fatalf("%d jaw angles for %d frames", len(tim.Jaw), len(tim.Times))
	}
	return out, res, tim
}

// jawAt is the jaw angle at the frame nearest t.
func jawAt(tim authormorph.LipSyncTimeline, t float64) float64 {
	return tim.Jaw[int(math.Round(t*float64(tim.FPS)))]
}

// peakFrame is the frame in [from, to) seconds where curve is highest.
func peakFrame(times, curve []float64, from, to float64) int {
	best := -1
	for i, t := range times {
		if t >= from && t < to && (best < 0 || curve[i] > curve[best]) {
			best = i
		}
	}
	return best
}

// chinDrop is how far the clip at path, at frame, lowers a point 4 cm below and 5 cm in front of the jaw joint's pivot, in metres; negative when it rises.
func chinDrop(t *testing.T, path, clip string, frame int) float64 {
	t.Helper()
	doc, err := gltf.Load(clitest3.ReadFile(t, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	jaw := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Jaw" })
	if jaw < 0 {
		t.Fatal("no Jaw node")
	}
	var rot []float32
	for _, a := range doc.Animations {
		for _, c := range a.Channels {
			if a.Name == clip && c.TargetNode == jaw && c.Path == gltf.PathRotation {
				rot = c.Values[4*frame : 4*frame+4]
			}
		}
	}
	if rot == nil {
		t.Fatalf("clip %q has no jaw rotation", clip)
	}
	n := doc.Nodes[jaw]
	pivot := n.WorldMatrix.TransformPoint(math3d.Vec3{})
	inv, ok := n.WorldMatrix.Inverse()
	if !ok {
		t.Fatal("singular jaw matrix")
	}
	chin := pivot.Add(math3d.Vec3{Y: -0.04, Z: 0.05})
	local := inv.TransformPoint(chin)
	parent := doc.Nodes[n.Parent].WorldMatrix
	posed := parent.Mul(math3d.Transform{Pos: n.Translation, Rot: math3d.Quat{X: rot[0], Y: rot[1], Z: rot[2], W: rot[3]}, Scale: n.Scale}.ToMat4())
	return float64(chin.Y - posed.TransformPoint(local).Y)
}

// TestLipJaw drives the Jaw that kiln rig -face-bones fits on autorig's humanoid: closed in silence and on m/b/p, widest on open vowels and never past -jaw-max, peaking with the viseme shapes within a frame, lowering the chin, and halved by default beside viseme shapes. A rig without a jaw bakes no jaw track, -jaw on then fails, a clip that already turns the jaw is kept unless -jaw on, and the bake is deterministic.
func TestLipJaw(t *testing.T) {
	dir := t.TempDir()
	rig, _ := clitest4.RigModel(t, dir, clitest4.FaceHumanOBJ(t, dir), "-face-bones", "eyes,jaw,lids", "-mouth-line", "y=1.615")

	cues := "0.0:SIL,0.3:AA,0.5:PP,0.6:PP,0.8:OH,1.0:SIL,1.4:SIL,1.6:AA,1.8:SIL"
	out, res, tim := lipJawRun(t, dir, "cues", rig, "-cues", cues, "-no-blinks")
	if res.JawJoint != "Jaw" || res.JawAxis != "+x" || res.JawMax != authormorph.DefaultLipJawMax || len(res.MappedTargets) != 0 || len(tim.Jaw) == 0 {
		t.Fatalf("lip on a jaw-only rig: %+v", res)
	}
	for i, d := range tim.Jaw {
		if d < 0 || d > authormorph.DefaultLipJawMax {
			t.Errorf("jaw %.3f degrees at %.3fs, want within [0, %g]", d, tim.Times[i], authormorph.DefaultLipJawMax)
		}
		if tt := tim.Times[i]; (tt <= 0.01 || tt >= 1.1 && tt <= 1.4 || tt >= 1.95 || tt >= 0.5 && tt <= 0.6) && d != 0 {
			t.Errorf("jaw %.3f degrees at %.3fs, want shut in silence and on the closure", d, tt)
		}
	}
	if top := slices.Max(tim.Jaw); top < 0.99*authormorph.DefaultLipJawMax {
		t.Errorf("widest opening %.3f degrees, want the full %g on the lone aa", top, authormorph.DefaultLipJawMax)
	}
	if aa, oh := jawAt(tim, 1.6), jawAt(tim, 0.8); !(aa > oh && oh > 0) {
		t.Errorf("jaw %.3f on aa, %.3f on oh; want aa wider than oh, oh open", aa, oh)
	}
	peak := peakFrame(tim.Times, tim.Jaw, 1.4, 2)
	if d := chinDrop(t, out, authormorph.DefaultLipSyncClipName, peak); d < 0.005 {
		t.Errorf("the chin drops %.4f m at the peak, want it lowered", d)
	}

	again, _, _ := lipJawRun(t, t.TempDir(), "cues", rig, "-cues", cues, "-no-blinks")
	if !bytes.Equal(clitest3.ReadFile(t, out), clitest3.ReadFile(t, again)) {
		t.Error("two jaw bakes differ")
	}

	// A voice-over: the jaw rests in the silences around the vowel and opens on it.
	wav := filepath.Join(dir, "ah.wav")
	clitest2.WriteVoiceTestWAV(t, wav)
	_, _, tim = lipJawRun(t, dir, "audio", rig, "-audio", wav, "-text", "Ah.", "-jaw", "on", "-jaw-max", "12", "-jaw-axis", "x")
	if tim.JawMax != 12 || tim.JawAxis != "+x" {
		t.Fatalf("jaw %s, max %g; want +x and 12", tim.JawAxis, tim.JawMax)
	}
	if a, b, c := slices.Max(tim.Jaw[:int(0.2*float64(tim.FPS))]), jawAt(tim, 0.45), tim.Jaw[len(tim.Jaw)-1]; a != 0 || b < 6 || b > 12 || c != 0 {
		t.Errorf("jaw %.3f before the vowel, %.3f on it, %.3f after; want shut, open, shut", a, b, c)
	}

	// Beside viseme shapes the jaw opens half as far, in step with them.
	shaped := filepath.Join(dir, "visemes.glb")
	if code, st, stderr := clitest1.RunCapture(t, "mesh", rig, "-add-shapes", "visemes", "-o", shaped); code != clicore.ExitOK {
		t.Fatalf("mesh -add-shapes visemes: exit %d\n%s\n%s", code, st, stderr)
	}
	_, res, tim = lipJawRun(t, dir, "shaped", shaped, "-cues", cues, "-no-blinks")
	if res.JawJoint != "Jaw" || res.JawMax != authormorph.DefaultLipJawMax*authormorph.LipJawShapeFactor || res.Scheme != "visemes" || slices.Max(tim.Jaw) > res.JawMax {
		t.Fatalf("lip beside visemes: %+v, widest %.3f", res, slices.Max(tim.Jaw))
	}
	for _, w := range []struct {
		target   string
		from, to float64
	}{{"viseme_aa", 0, 0.5}, {"viseme_O", 0.6, 1.2}, {"viseme_aa", 1.2, 2}} {
		curve := tim.Curves[w.target]
		if curve == nil {
			t.Fatalf("no %s curve in %v", w.target, tim.MappedTargets)
		}
		j, s := peakFrame(tim.Times, tim.Jaw, w.from, w.to), peakFrame(tim.Times, curve, w.from, w.to)
		if j-s > 1 || s-j > 1 {
			t.Errorf("between %gs and %gs the jaw peaks at frame %d, %s at %d", w.from, w.to, j, w.target, s)
		}
	}
	if _, res, _ = lipJawRun(t, dir, "shaped-max", shaped, "-cues", cues, "-jaw-max", "12"); res.JawMax != 12 {
		t.Errorf("-jaw-max 12 beside visemes gave %g", res.JawMax)
	}

	// A clip that already turns the jaw is kept unless -jaw on replaces it.
	code, _, stderr := clitest1.RunCapture(t, "lip", out, "-cues", cues, "-o", filepath.Join(dir, "twice.glb"))
	if code != clicore.ExitFailed || !strings.Contains(stderr, "already animates the jaw joint Jaw") {
		t.Errorf("relipping a clip that turns the jaw: exit %d, %s", code, stderr)
	}
	if _, res, _ = lipJawRun(t, dir, "twice", out, "-cues", cues, "-jaw", "on"); !slices.Equal(res.Replaced, []string{authormorph.DefaultLipSyncClipName}) {
		t.Errorf("-jaw on replaced %v", res.Replaced)
	}

	// No jaw: shapes alone with auto, as with -jaw off, and a failure with on.
	head := filepath.Join(dir, "head.glb")
	clitest4.WriteVRMTestHeadGLB(t, head)
	autoOut, res, tim := lipJawRun(t, dir, "head-auto", head, "-cues", cues)
	if res.JawJoint != "" || tim.Jaw != nil || !slices.Equal(res.AnimatedNodes, []int{0}) {
		t.Errorf("lip on a head without a jaw: %+v", res)
	}
	offOut, _, _ := lipJawRun(t, dir, "head-off", head, "-cues", cues, "-jaw", "off")
	if !bytes.Equal(clitest3.ReadFile(t, autoOut), clitest3.ReadFile(t, offOut)) {
		t.Error("-jaw auto changes a head without a jaw")
	}
	if code, _, stderr := clitest1.RunCapture(t, "lip", head, "-cues", cues, "-jaw", "on", "-o", filepath.Join(dir, "on.glb")); code != clicore.ExitFailed || !strings.Contains(stderr, "no jaw joint") {
		t.Errorf("-jaw on without a jaw: exit %d, %s", code, stderr)
	}

	for _, args := range [][]string{{"-jaw", "maybe"}, {"-jaw-axis", "w"}, {"-jaw-max", "0"}, {"-jaw-max", "90"}} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"lip", head, "-cues", cues, "-o", filepath.Join(dir, "bad.glb")}, args...)...); code != clicore.ExitUsage {
			t.Errorf("lip %v: exit %d, want a usage error", args, code)
		}
	}
}
