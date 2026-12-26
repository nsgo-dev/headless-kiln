package clitests10

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smear"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func runSmear(t *testing.T, args ...string) cliuv.SmearResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"smear", "-json"}, args...)...)
	var r cliuv.SmearResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitOK || !r.OK {
		t.Fatalf("smear %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

// smearRig makes the skinned template's rig with a one-second attack and returns the directory, the rig and a threshold a third of the clip's fastest vertex speed, at which its fastest frames smear fully.
func smearRig(t *testing.T) (string, string, float64) {
	t.Helper()
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "attack", "-duration", "1")
	rig := filepath.Join(dir, "rig.glb")
	calm := filepath.Join(dir, "calm.glb")
	r := runSmear(t, rig, "-threshold", "1000", "-o", calm)
	if r.Clip != "attack" || len(r.Smeared) != 0 || r.Morphs != 0 || !(r.MaxSpeed > 0) || len(r.Warnings) != 1 {
		t.Fatalf("below the threshold: %+v", r.Report)
	}
	sc, _, err := climesh.LoadMeshInput(calm)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range sc.Built.Drawables {
		if len(d.MorphTargetNames()) != 0 {
			t.Fatalf("below the threshold %s gained targets %q", d.Object, d.MorphTargetNames())
		}
	}
	return dir, rig, r.MaxSpeed / 3
}

func TestSmearCLIStretchRoundTrip(t *testing.T) {
	dir, rig, thr := smearRig(t)
	out := filepath.Join(dir, "stretch.glb")
	r := runSmear(t, rig, "-threshold", clitest2.Ftoa(thr), "-fps", "12", "-o", out)
	if len(r.Smeared) == 0 || r.Morphs == 0 || r.Morphs > len(r.Smeared) || len(r.Drawables) == 0 || r.Smeared[0].Frame == 0 {
		t.Fatalf("report %+v", r.Report)
	}

	// The file carries the targets Apply writes and its clip turns the target each frame plays on at that frame, at the frame's weight.
	want, _, err := climesh.LoadMeshInput(rig)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := smear.Apply(want.Built, smear.Options{Clip: "attack", FPS: 12, Threshold: thr}); err != nil {
		t.Fatal(err)
	}
	got, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	clips, _ := scenefbx.ModelClips(got.Built, 12)
	byName := map[string]*scenemodel.Drawable{}
	for _, d := range got.Built.Drawables {
		byName[d.Node.Name] = d
	}
	checked := 0
	for _, wd := range want.Built.Drawables {
		names := wd.MorphTargetNames()
		if len(names) == 0 {
			continue
		}
		gd := byName[wd.Node.Name]
		if gd == nil {
			t.Fatalf("the file has no %s", wd.Node.Name)
		}
		if !slices.Equal(gd.MorphTargetNames(), names) {
			t.Fatalf("%s: targets %q, want %q", wd.Object, gd.MorphTargetNames(), names)
		}
		for pi := range wd.Parts {
			wt, gt := wd.MorphTargets(pi), gd.MorphTargets(pi)
			for ti := range wt {
				for v := range wt[ti].Positions {
					if d := wt[ti].Positions[v].Sub(gt[ti].Positions[v]).Len(); d > 1e-5 {
						t.Fatalf("%s part %d target %s vertex %d: %v, want %v", wd.Object, pi, names[ti], v, gt[ti].Positions[v], wt[ti].Positions[v])
					}
				}
			}
		}
		first := slices.IndexFunc(names, func(n string) bool { return strings.HasPrefix(n, "attack_smear_") })
		if first < 0 {
			continue
		}
		var ch *scenemodel.GLBChannel
		var times []float32
		for _, mc := range clips {
			for ci := range mc.Animation.Channels {
				c := &mc.Animation.Channels[ci]
				if mc.Animation.Name == "attack" && c.Path == scenemodel.GLBPathWeights && c.Node == gd.Node {
					ch, times = c, mc.Animation.Times
				}
			}
		}
		if ch == nil {
			t.Fatalf("%s: attack has no weights channel", wd.Object)
		}
		for _, f := range r.Smeared {
			k := slices.IndexFunc(times, func(x float32) bool { return math.Abs(float64(x)-f.Time) < 1e-5 })
			if k < 0 {
				t.Fatalf("no key at frame %d (%v s)", f.Frame, f.Time)
			}
			for j, w := range ch.Weights[k][first:] {
				want := 0.0
				if names[first+j] == f.Morph {
					want = f.Weight
				}
				if math.Abs(float64(w)-want) > 1e-6 {
					t.Fatalf("%s at %v s: smear weights %v, want %s at %v", wd.Object, f.Time, ch.Weights[k][first:], f.Morph, f.Weight)
				}
			}
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no drawable gained targets")
	}

	again := filepath.Join(dir, "again.glb")
	runSmear(t, rig, "-threshold", clitest2.Ftoa(thr), "-fps", "12", "-o", again)
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Fatal("two bakes differ")
	}

	if r.Morphs > 1 {
		capped := runSmear(t, rig, "-threshold", clitest2.Ftoa(thr), "-fps", "12", "-max-targets", "1", "-o", filepath.Join(dir, "capped.glb"))
		if capped.Morphs != 1 || len(capped.Dropped) == 0 || len(capped.Smeared)+len(capped.Dropped) != len(r.Smeared) {
			t.Fatalf("-max-targets 1: %+v", capped.Report)
		}
	}

	arm := runSmear(t, rig, "-threshold", clitest2.Ftoa(thr), "-fps", "12", "-joints", "upperarm_r", "-o", filepath.Join(dir, "arm.glb"))
	if arm.Vertices == 0 || arm.Vertices >= r.Vertices {
		t.Fatalf("-joints upperarm_r lets %d of %d vertices smear", arm.Vertices, r.Vertices)
	}
}

func TestSmearCLIGhostsGolden(t *testing.T) {
	dir, rig, thr := smearRig(t)
	out := filepath.Join(dir, "smeared.glb")
	r := runSmear(t, rig, "-style", "ghosts", "-ghosts", "3", "-ghost-opacity", "0.7", "-threshold", clitest2.Ftoa(thr), "-fps", "12", "-o", out)
	if r.GhostNode != "attack_smear_ghosts" || r.Triangles == 0 || len(r.Smeared) == 0 || len(r.Drawables) != 0 {
		t.Fatalf("report %+v", r.Report)
	}
	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	var ghost *scenemodel.Drawable
	for _, d := range sc.Built.Drawables {
		if d.Node.Name == r.GhostNode {
			ghost = d
		}
	}
	if ghost == nil || len(ghost.Parts) == 0 || len(ghost.Parts)%3 != 0 || len(ghost.MorphTargetNames()) != r.Morphs {
		t.Fatalf("ghost drawable %+v", ghost)
	}

	// The frame with the most smeared triangles, rendered with and without its ghosts.
	best := r.Smeared[0]
	for _, f := range r.Smeared {
		if f.Vertices > best.Vertices {
			best = f
		}
	}
	base, err := os.ReadFile(filepath.Join(dir, "skinned.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// The camera looks from the rig's right side, across the arc the arm swings.
	front := "        x: 1.6\n        \"y\": 1.1\n        posZ: 2.6\n        rotX: -0.1\n        rotY: 0.55\n"
	side := "        x: 2.6\n        \"y\": 1.2\n        posZ: 0\n        rotX: -0.05\n        rotY: 1.5708\n"
	if !strings.Contains(string(base), "model: rig.glb") || !strings.Contains(string(base), front) {
		t.Fatalf("the template scene changed its model or camera:\n%s", base)
	}
	plainScene := strings.Replace(string(base), front, side, 1)
	clitest1.WriteTestFile(t, filepath.Join(dir, "plain.scene.yaml"), plainScene)
	clitest1.WriteTestFile(t, filepath.Join(dir, "smeared.scene.yaml"), strings.Replace(plainScene, "model: rig.glb", "model: smeared.glb", 1))
	render := func(sceneFile string) string {
		cut := filepath.Join(dir, strings.TrimSuffix(sceneFile, ".scene.yaml")+".cutscene.yaml")
		clitest1.WriteTestFile(t, cut, fmt.Sprintf("version: 2\nkind: timeline\nscene: %s\nlength: 1s\ntracks:\n  - id: play\n    kind: animation\n    target: hero\n    clips:\n      - {start: 0s, duration: 1s, gltfClip: attack}\n", sceneFile))
		png := strings.TrimSuffix(cut, ".cutscene.yaml") + ".png"
		if code, _, stderr := clitest1.RunCapture(t, "render", filepath.Join(dir, sceneFile), "-anim", cut, "-t", clitest2.Ftoa(best.Time), "-size", "64x36", "-device", "cpu", "-o", png); code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d\n%s", sceneFile, code, stderr)
		}
		return png
	}
	plain, got := clitest1.ReadPNG(t, render("plain.scene.yaml")), clitest1.ReadPNG(t, render("smeared.scene.yaml"))
	if bytes.Equal(plain.Pix, got.Pix) {
		t.Fatalf("the ghosts at %v s change no pixel", best.Time)
	}
	golden := filepath.Join("testdata", "golden", "smear-ghosts.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(golden, got); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)
}

func TestSmearCLIUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{}, "one model"},
		{[]string{"a.glb", "-style", "blur"}, "-style"},
		{[]string{"a.glb", "-ghosts", "2"}, "-style ghosts"},
		{[]string{"a.glb", "-threshold", "0"}, "-threshold"},
		{[]string{"a.glb", "-length", "17"}, "-length"},
		{[]string{"a.glb", "-fps", "0"}, "-fps"},
		{[]string{"a.glb", "-style", "ghosts", "-ghosts", "9"}, "-ghosts"},
		{[]string{"a.glb", "-style", "ghosts", "-ghost-opacity", "1.5"}, "-ghost-opacity"},
		{[]string{"a.glb", "-o", "x.fbx"}, ".glb"},
		{[]string{"a.glb", "-max-targets", "-1"}, "-max-targets"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"smear"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("smear %v: exit %d stderr %q, want usage error containing %q", tc.args, code, stderr, tc.want)
		}
	}
}
