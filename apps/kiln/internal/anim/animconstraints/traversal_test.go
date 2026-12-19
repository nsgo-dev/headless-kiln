package animconstraints

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// traversalRun is a traversal generated on the test rig with its plan and every key's local transforms.
type traversalRun struct {
	an     scenecore4.GLBNodeAnimation
	rep    animcore.GaitReport
	tv     *animbvh.Traversal
	rp     *animclipedit.RigPose
	frames [][]math3d.Transform
}

func runTraversal(t *testing.T, doc *gltf.Document, o animcore.GaitOptions) traversalRun {
	t.Helper()
	if o.FPS == 0 {
		o.FPS = 30
	}
	an, rep, err := animbvh.Gait(doc, o)
	if err != nil {
		t.Fatalf("%s: %v", o.Kind, err)
	}
	g, _, _, err := animbvh.PrepareGait(doc, o)
	if err != nil {
		t.Fatal(err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := animbvh.ClipFrames(rp, an)
	if err != nil {
		t.Fatal(err)
	}
	return traversalRun{an: an, rep: rep, tv: g.Act.Trav, rp: rp, frames: frames}
}

// held returns the spans, in seconds, in which the side's hand holds the obstacle, from its plant and release events.
func held(rep animcore.GaitReport, side string, end float64) [][2]float64 {
	var spans [][2]float64
	for _, e := range rep.Events {
		if e.Payload != side {
			continue
		}
		switch e.Name {
		case "hand_plant":
			spans = append(spans, [2]float64{e.Time, end})
		case "hand_release":
			if n := len(spans); n > 0 && spans[n-1][1] == end {
				spans[n-1][1] = e.Time
			} else {
				spans = append(spans, [2]float64{0, e.Time})
			}
		}
	}
	return spans
}

// checkTraversal holds every traversal to its contract: feet and toes never inside the obstacle, planted feet and held hands on their marks, and each hand on the top edge, at the obstacle's height, throughout the frames it holds it.
func checkTraversal(t *testing.T, name string, r traversalRun) {
	t.Helper()
	if r.rep.PlantError > 1e-3 {
		t.Errorf("%s: plant error %g, want <= 1e-3", name, r.rep.PlantError)
	}
	if r.rep.HandError > 1e-3 {
		t.Errorf("%s: hand error %g, want <= 1e-3", name, r.rep.HandError)
	}
	tv := r.tv
	top := tv.Ground + tv.Height
	var feet []int
	for _, n := range []string{"LeftFoot", "RightFoot", "LeftToes", "RightToes"} {
		feet = append(feet, boneOf(t, r.rp, n))
	}
	hands := [2]int{boneOf(t, r.rp, "LeftHand"), boneOf(t, r.rp, "RightHand")}
	const eps = 1e-3
	for f, fr := range r.frames {
		gl := r.rp.Globals(fr)
		for _, j := range feet {
			p := gl[j].Pos
			if float64(p.Z) > tv.Front+eps && float64(p.Z) < tv.Front+tv.Depth-eps && float64(p.Y) < top-eps {
				t.Errorf("%s frame %d: %s at %v is inside the obstacle (front %.3f, depth %.3f, top %.3f)", name, f, r.rp.Rig.BoneName(j), p, tv.Front, tv.Depth, top)
			}
			if float64(p.Y) < tv.Ground-0.02 {
				t.Errorf("%s frame %d: %s at %v is below the ground %.3f", name, f, r.rp.Rig.BoneName(j), p, tv.Ground)
			}
		}
	}
	end := r.rep.Duration
	for i, side := range []string{"left", "right"} {
		spans := held(r.rep, side, end)
		if len(spans) == 0 {
			t.Fatalf("%s: the %s hand never holds the obstacle: %+v", name, side, r.rep.Events)
		}
		for f, fr := range r.frames {
			tt := float64(r.an.Times[f])
			in := false
			for _, s := range spans {
				in = in || tt >= s[0]+1e-4 && tt <= s[1]-1e-4
			}
			if !in {
				continue
			}
			p := r.rp.Globals(fr)[hands[i]].Pos
			if math.Abs(float64(p.Y)-top) > 2e-3 {
				t.Errorf("%s at %.3f s: %s hand at height %.4f, want the obstacle's %.4f", name, tt, side, p.Y, top)
			}
			if float64(p.Z) < tv.Front || float64(p.Z) > tv.Front+tv.Depth {
				t.Errorf("%s at %.3f s: %s hand at z %.4f is off the top, %.4f to %.4f", name, tt, side, p.Z, tv.Front, tv.Front+tv.Depth)
			}
		}
	}
}

func TestTraversalVault(t *testing.T) {
	doc := vrmRig(t)
	for _, o := range []animcore.GaitOptions{{Kind: animbvh.GaitVault}, {Kind: animbvh.GaitVault, ObstacleHeight: 0.6, ObstacleDepth: 0.6}, {Kind: animbvh.GaitVault, ObstacleHeight: 1.1, ObstacleDepth: 0.2}} {
		r := runTraversal(t, doc, o)
		name := "vault " + strings.TrimSpace(strings.Join([]string{ftoa(o.ObstacleHeight), ftoa(o.ObstacleDepth)}, " "))
		checkTraversal(t, name, r)
		hips := boneOf(t, r.rp, "Hips")
		start, end := r.rp.Globals(r.frames[0])[hips].Pos, r.rp.Globals(r.frames[len(r.frames)-1])[hips].Pos
		if travel := float64(end.Z - start.Z); travel < r.tv.Front+r.tv.Depth {
			t.Errorf("%s: hips travel %.3f m, short of the obstacle's far side at %.3f m", name, travel, r.tv.Front+r.tv.Depth)
		}
		if math.Abs(float64(end.Y-start.Y)) > 1e-4 || math.Abs(float64(end.Z-start.Z)-r.rep.Distance) > 1e-3 {
			t.Errorf("%s: hips moved %v, report says %.4f m forward and %.4f up", name, end.Sub(start), r.rep.Distance, r.rep.Rise)
		}
		want := []string{"hand_plant", "hand_plant", "foot_release", "foot_release", "hand_release", "hand_release", "foot_plant", "foot_plant"}
		if got := eventNames(r.rep.Events); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s events = %v, want %v", name, got, want)
		}
	}
}

func TestTraversalMantle(t *testing.T) {
	doc := vrmRig(t)
	for _, tc := range []struct {
		o       animcore.GaitOptions
		variant string
	}{{animcore.GaitOptions{Kind: animbvh.GaitMantle, ObstacleHeight: 0.6}, "low"}, {animcore.GaitOptions{Kind: animbvh.GaitMantle}, "low"}, {animcore.GaitOptions{Kind: animbvh.GaitMantle, ObstacleHeight: 1.5, ObstacleDepth: 0.4}, "high"}} {
		r := runTraversal(t, doc, tc.o)
		name := "mantle " + ftoa(tc.o.ObstacleHeight)
		checkTraversal(t, name, r)
		if r.rep.Variant != tc.variant {
			t.Errorf("%s: variant %q, want %q", name, r.rep.Variant, tc.variant)
		}
		if math.Abs(r.rep.Rise-r.tv.Height) > 1e-4 {
			t.Errorf("%s: hips rise %.4f m, want the obstacle's %.4f", name, r.rep.Rise, r.tv.Height)
		}
		// Both feet end standing on the top.
		last := r.rp.Globals(r.frames[len(r.frames)-1])
		for _, n := range []string{"LeftToes", "RightToes"} {
			p := last[boneOf(t, r.rp, n)].Pos
			if float64(p.Z) < r.tv.Front || float64(p.Z) > r.tv.Front+r.tv.Depth || float64(p.Y) < r.tv.Ground+r.tv.Height-1e-3 {
				t.Errorf("%s: %s ends at %v, not on the top", name, n, p)
			}
		}
	}
}

func TestTraversalLedge(t *testing.T) {
	doc := vrmRig(t)
	hang := runTraversal(t, doc, animcore.GaitOptions{Kind: animbvh.GaitLedgeHang})
	checkTraversal(t, "ledge_hang", hang)
	if got := eventNames(hang.rep.Events); strings.Join(got, " ") != "foot_release foot_release hand_plant hand_plant" {
		t.Errorf("ledge_hang events = %v", got)
	}
	for _, side := range []string{"left", "right"} {
		sh := runTraversal(t, doc, animcore.GaitOptions{Kind: animbvh.GaitShimmy, Side: side})
		checkTraversal(t, "shimmy "+side, sh)
		if sh.rep.Side != side {
			t.Errorf("shimmy %s: side %q", side, sh.rep.Side)
		}
		hips := boneOf(t, sh.rp, "Hips")
		start, end := sh.rp.Globals(sh.frames[0])[hips].Pos, sh.rp.Globals(sh.frames[len(sh.frames)-1])[hips].Pos
		dir := float32(1)
		if side == "right" {
			dir = -1
		}
		if d := end.Sub(start); math.Abs(float64(d.X*dir)-sh.rep.Distance) > 1e-4 || d.Y != 0 || d.Z != 0 || sh.rep.Distance <= 0 {
			t.Errorf("shimmy %s: hips moved %v, want %.4f m along X", side, d, sh.rep.Distance)
		}
		// The shimmy starts in ledge_hang's last pose.
		a, b := hang.rp.Globals(hang.frames[len(hang.frames)-1]), sh.rp.Globals(sh.frames[0])
		for j := range a {
			if pe, _, _ := animbvh.TransformDelta(a[j], b[j]); pe > 0.01 {
				t.Errorf("shimmy %s starts with %s %.4f m from where ledge_hang leaves it", side, sh.rp.Rig.BoneName(j), pe)
			}
		}
	}
}

func TestTraversalLimits(t *testing.T) {
	doc := vrmRig(t)
	for _, tc := range []struct {
		o   animcore.GaitOptions
		msg string
	}{
		{animcore.GaitOptions{Kind: animbvh.GaitVault, ObstacleHeight: 3}, "outside"},
		{animcore.GaitOptions{Kind: animbvh.GaitVault, ObstacleDepth: 3}, "mantle onto it"},
		{animcore.GaitOptions{Kind: animbvh.GaitMantle, ObstacleHeight: 4}, "out of reach"},
		{animcore.GaitOptions{Kind: animbvh.GaitMantle, ObstacleDepth: 0.05}, "shallower"},
		{animcore.GaitOptions{Kind: animbvh.GaitLedgeHang, ObstacleHeight: 1}, "on the ground"},
		{animcore.GaitOptions{Kind: animbvh.GaitLedgeHang, ObstacleHeight: 4}, "out of reach"},
		{animcore.GaitOptions{Kind: animbvh.GaitShimmy, Distance: 2}, "longer reach"},
	} {
		tc.o.FPS = 30
		if _, _, err := animbvh.Gait(doc, tc.o); err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%+v: err %v, want one mentioning %q", tc.o, err, tc.msg)
		}
	}
}

// TestTraversalPoseGoldens holds the vault and the high mantle to their poses within goldenTol on every architecture.
func TestTraversalPoseGoldens(t *testing.T) {
	doc := vrmRig(t)
	path := filepath.Join("testdata", "golden", "traversal.pose.json")
	var got []poseGolden
	for _, kind := range []string{animbvh.GaitVault, animbvh.GaitMantle} {
		r := runTraversal(t, doc, animcore.GaitOptions{Kind: kind})
		g := poseGolden{Scene: "vrmRig", Cutscene: kind}
		n := len(r.frames)
		for _, f := range []int{0, n / 4, n / 2, 3 * n / 4, n - 1} {
			gl := r.rp.Globals(r.frames[f])
			p := poseAt{T: animcore.R6(float64(r.an.Times[f]))}
			for j, w := range gl {
				q := w.Rot
				if q.W < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				p.Nodes = append(p.Nodes, nodePose{ID: r.rp.Rig.BoneName(j), Pos: [3]float32{w.Pos.X, w.Pos.Y, w.Pos.Z}, Rot: [4]float32{q.X + 0, q.Y + 0, q.Z + 0, q.W + 0}, Scale: [3]float32{w.Scale.X, w.Scale.Y, w.Scale.Z}})
			}
			g.Poses = append(g.Poses, p)
		}
		got = append(got, g)
	}
	if *update {
		var b strings.Builder
		b.WriteString("[\n")
		for i, g := range got {
			b.Write(encodeGolden(t, g))
			if i < len(got)-1 {
				b.WriteString(",\n")
			}
		}
		b.WriteString("]\n")
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/anim -run TestTraversalPoseGoldens -update)", err)
	}
	var want []poseGolden
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(got) {
		t.Fatalf("%s holds %d clips, want %d", path, len(want), len(got))
	}
	for i := range got {
		if bad := comparePoses(got[i], want[i], goldenTol); len(bad) > 0 {
			t.Errorf("%s: %d differences from %s beyond %g (rerun with -update if the change is intended):\n%s", got[i].Cutscene, len(bad), path, goldenTol, strings.Join(bad, "\n"))
		}
	}
}

func TestTraversalDeterminism(t *testing.T) {
	doc := vrmRig(t)
	for _, kind := range animbvh.TraversalKinds {
		a1, _, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: kind, FPS: 30})
		if err != nil {
			t.Fatal(err)
		}
		a2, _, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: kind, FPS: 30})
		if err != nil {
			t.Fatal(err)
		}
		if len(a1.Channels) != len(a2.Channels) {
			t.Fatalf("%s: %d channels then %d", kind, len(a1.Channels), len(a2.Channels))
		}
		for i := range a1.Channels {
			for j := range a1.Channels[i].Values {
				if math.Float32bits(a1.Channels[i].Values[j]) != math.Float32bits(a2.Channels[i].Values[j]) {
					t.Fatalf("%s channel %d value %d differs between runs", kind, i, j)
				}
			}
		}
	}
}

func eventNames(evs []animcore.GaitEvent) []string {
	var out []string
	for _, e := range evs {
		out = append(out, e.Name)
	}
	return out
}

func ftoa(v float64) string {
	if v == 0 {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}
