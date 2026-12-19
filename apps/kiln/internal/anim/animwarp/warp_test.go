package animwarp

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animwarp/animwarptest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func loadClip(t *testing.T, c animwarptest.Clip) *Clip {
	t.Helper()
	doc, err := gltf.Load(animwarptest.GLB(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := LoadClip(doc, 0, "", 60)
	if err != nil {
		t.Fatal(err)
	}
	return clip
}

func near(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol || math.IsNaN(got) {
		t.Errorf("%s = %.6f, want %.6f (tol %g)", label, got, want, tol)
	}
}

func nearVec(t *testing.T, label string, got, want [3]float64, tol float64) {
	t.Helper()
	for i := range got {
		near(t, label+"["+string(rune('0'+i))+"]", got[i], want[i], tol)
	}
}

// turnRun is a 1 s clip whose root travels +z at 2 m/s in the world while it turns 90 degrees left at a constant rate.
func turnRun() animwarptest.Clip {
	times := animwarptest.Times(1, 60)
	root := animwarptest.Node{Name: "Root", Parent: -1}
	for _, tm := range times {
		root.Translation = append(root.Translation, [3]float64{0, 0, 2 * tm})
		root.Yaw = append(root.Yaw, math.Pi/2*tm)
	}
	return animwarptest.Clip{Name: "turnrun", Times: times, Nodes: []animwarptest.Node{root}}
}

func TestDeltaOfKnownRootMotion(t *testing.T) {
	c := loadClip(t, turnRun())
	if c.Root != "Root" || c.Duration != 1 {
		t.Fatalf("root %q duration %g", c.Root, c.Duration)
	}
	w, err := c.WindowFromSpec(Spec{Target: "all", Start: 0, End: 1, Mode: Mode{XY: true, Yaw: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	nearVec(t, "whole translation", w.RootDelta.Translation, [3]float64{0, 0, 2}, 1e-4)
	near(t, "whole yaw", w.RootDelta.YawDegrees, 90, 1e-3)
	// From 0.5 s the root faces 45 degrees left, so world +z reads as forward and to its right (-x).
	w, err = c.WindowFromSpec(Spec{Target: "late", Start: 0.5, End: 1, Mode: Mode{XY: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := math.Sqrt(0.5)
	nearVec(t, "late translation", w.RootDelta.Translation, [3]float64{-h, 0, h}, 1e-4)
	near(t, "late yaw", w.RootDelta.YawDegrees, 45, 1e-3)
	if !slicesEqual(w.Warp, []string{CompXY}) || w.Source != SourceManual {
		t.Errorf("warp %v source %q", w.Warp, w.Source)
	}
}

func slicesEqual(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") }

// straightTrack is a 1.6 s track that runs +z at 3 m/s, rises 0.4 m between 0.4 s and 0.8 s and turns 30 degrees left over the same span, sampled at 60 Hz.
func straightTrack() *Track {
	tr := &Track{}
	for k := 0; k <= 96; k++ {
		tm := float64(k) / 60
		u := math.Min(1, math.Max(0, (tm-0.4)/0.4))
		tr.Times = append(tr.Times, tm)
		tr.Pos = append(tr.Pos, [3]float64{0, 0.4 * u, 3 * tm})
		tr.Yaw = append(tr.Yaw, math.Pi/6*u)
	}
	return tr
}

// play steps the root through the clip at 30 Hz, so frames straddle the window's edges, and returns the root at the window's end and at the clip's end with the steps taken.
func play(ws []Window, tr *Track, targets map[string]Transform, end float64) (atEnd Transform, last Transform, times []float64, roots []Transform) {
	times, roots = Simulate(ws, tr, Transform{}, targets, 30)
	for i, tm := range times {
		if math.Abs(tm-end) < 1e-9 {
			atEnd = roots[i]
		}
	}
	return atEnd, roots[len(roots)-1], times, roots
}

func TestWarpLandsOnTarget(t *testing.T) {
	tr := straightTrack()
	// The window ends on a 30 Hz frame so the root can be read there; it starts between frames.
	base := Window{Target: "ledge", Start: 0.25, End: 0.8, TargetOffset: [3]float64{0.1, 0.5, 0.3}}
	authEnd := tr.At(base.End)
	authTarget := func() [3]float64 {
		o := rotY(base.TargetOffset, authEnd.Yaw)
		return [3]float64{authEnd.Pos[0] + o[0], authEnd.Pos[1] + o[1], authEnd.Pos[2] + o[2]}
	}()
	cases := []struct {
		name   string
		mode   string
		target Transform
	}{
		{"translation farther", "translation", Transform{Pos: [3]float64{0.6, 1.1, 3.4}}},
		{"translation closer", "translation", Transform{Pos: [3]float64{-0.3, 0.7, 1.2}}},
		{"rotation", "rotation", Transform{Yaw: -0.7}},
		{"both farther", "both", Transform{Pos: [3]float64{1.2, 0.2, 4}, Yaw: 1.1}},
		{"both closer", "both", Transform{Pos: [3]float64{0.2, 0.9, 1.5}, Yaw: -0.4}},
		{"both behind", "both", Transform{Pos: [3]float64{-1, 0.9, -0.5}, Yaw: math.Pi}},
		{"scale-xy", "scale-xy", Transform{Pos: [3]float64{0.8, 5, 2.9}}},
		{"scale-z", "scale-z", Transform{Pos: [3]float64{9, 1.3, 9}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, err := ParseMode(tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			w := base
			w.Warp = m.Components()
			if !m.Translation() {
				w.TargetOffset = [3]float64{}
			}
			end, _, _, _ := play([]Window{w}, tr, map[string]Transform{w.Target: tc.target}, w.End)
			o := rotY(w.TargetOffset, end.Yaw)
			got := [3]float64{end.Pos[0] + o[0], end.Pos[1] + o[1], end.Pos[2] + o[2]}
			if m.XY {
				near(t, "x", got[0], tc.target.Pos[0], 1e-9)
				near(t, "z", got[2], tc.target.Pos[2], 1e-9)
			}
			if m.Z {
				near(t, "y", got[1], tc.target.Pos[1], 1e-9)
			} else if m.Translation() {
				near(t, "unwarped y", got[1], authTarget[1], 1e-9)
			}
			if m.Yaw {
				near(t, "yaw", wrapPi(end.Yaw-tc.target.Yaw), 0, 1e-9)
			} else {
				near(t, "unwarped yaw", end.Yaw, authEnd.Yaw, 1e-9)
			}
		})
	}
}

func TestWarpLeavesMotionOutsideWindowUnchanged(t *testing.T) {
	tr := straightTrack()
	w := Window{Target: "t", Start: 0.25, End: 0.8, Warp: []string{CompXY, CompZ, CompYaw}}
	target := Transform{Pos: [3]float64{1.5, 1, 5}, Yaw: 0.9}
	_, _, times, roots := play([]Window{w}, tr, map[string]Transform{"t": target}, w.End)
	for k := 1; k < len(times); k++ {
		t0, t1 := times[k-1], times[k]
		if t1 > w.Start && t0 < w.End {
			continue
		}
		got := roots[k-1].StepTo(roots[k])
		want := tr.Delta(t0, t1)
		nearVec(t, "step translation", got.Translation, want.Translation, 1e-9)
		near(t, "step yaw", got.Yaw, want.Yaw, 1e-9)
	}
	// Warp itself passes frames outside the window through, and a frame inside it does change.
	root := Transform{Pos: [3]float64{4, 0, 4}, Yaw: 2}
	if got, want := Warp(w, tr, root, target, 0.85, 0.9), tr.Delta(0.85, 0.9); got != want {
		t.Errorf("after the window: %+v, want %+v", got, want)
	}
	if got, want := Warp(w, tr, root, target, 0.1, 0.2), tr.Delta(0.1, 0.2); got != want {
		t.Errorf("before the window: %+v, want %+v", got, want)
	}
	if got, want := Warp(w, tr, root, target, 0.5, 0.55), tr.Delta(0.5, 0.55); got == want {
		t.Error("a frame inside the window played as authored")
	}
	// No target for the window plays it as authored.
	if got, want := WarpStep([]Window{w}, tr, root, nil, 0.5, 0.55), tr.Delta(0.5, 0.55); got != want {
		t.Errorf("without a target: %+v, want %+v", got, want)
	}
}

func TestWarpMatchesAuthoredTargetAsAuthored(t *testing.T) {
	tr := straightTrack()
	w := Window{Target: "t", Start: 0.25, End: 0.8, Warp: []string{CompXY, CompZ, CompYaw}}
	end := tr.At(w.End)
	_, last, _, _ := play([]Window{w}, tr, map[string]Transform{"t": end}, w.End)
	want := tr.At(tr.Times[len(tr.Times)-1])
	nearVec(t, "end", last.Pos, want.Pos, 1e-9)
	near(t, "end yaw", last.Yaw, want.Yaw, 1e-9)
}

func TestDetectContactOnVault(t *testing.T) {
	c := loadClip(t, animwarptest.Vault())
	ws, notes, err := c.DetectContact(DetectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 {
		t.Fatalf("windows %+v notes %v", ws, notes)
	}
	w := ws[0]
	if w.Target != "contact" || w.Source != SourceContact || w.Start != 0 || !slicesEqual(w.Warp, []string{CompXY, CompZ, CompYaw}) {
		t.Errorf("window %+v", w)
	}
	if !slicesEqual(w.Effectors, []string{"LeftHand", "RightHand"}) {
		t.Errorf("effectors %v", w.Effectors)
	}
	// The hands plant at 0.6 s; central differences see them still from the frame after.
	near(t, "end", w.End, 0.6+1.0/60, 1.0/60+1e-6)
	// The plant point is the box's top edge, 1 m up and 2.1 m ahead, which the root reaches 3.5 m/s after the start.
	end := c.Track.At(w.End)
	nearVec(t, "target offset", w.TargetOffset, rotY(sub([3]float64{0, 1, 2.1}, end.Pos), -end.Yaw), 1e-4)
	near(t, "root delta z", w.RootDelta.Translation[2], 3.5*w.End, 1e-4)
	if err := Validate(ws, c.Duration, c.Track); err != nil {
		t.Error(err)
	}
	// The lunge detector finds no lunge in the vault's steady run.
	if ls, _, _ := c.DetectLunge(DetectOptions{}); len(ls) != 0 {
		t.Errorf("lunges in a vault: %+v", ls)
	}
}

func TestDetectLunge(t *testing.T) {
	c := loadClip(t, animwarptest.Lunge())
	ws, notes, err := c.DetectLunge(DetectOptions{Effector: "RightHand"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 {
		t.Fatalf("windows %+v notes %v", ws, notes)
	}
	w := ws[0]
	if w.Target != "lunge" || w.Source != SourceLunge || !slicesEqual(w.Warp, []string{CompXY, CompYaw}) {
		t.Errorf("window %+v", w)
	}
	// Speed is at least half its 4 m/s peak where sin^2 >= 0.46, about 0.38 s to 0.62 s.
	near(t, "start", w.Start, 0.38, 0.03)
	near(t, "end", w.End, 0.62, 0.03)
	if w.RootDelta.YawDegrees < 8 || w.RootDelta.YawDegrees > 20 {
		t.Errorf("yaw %g", w.RootDelta.YawDegrees)
	}
	nearVec(t, "hand offset", w.TargetOffset, [3]float64{-0.3, 1.3, 0.4}, 1e-4)
	if ws, _, _ := c.DetectContact(DetectOptions{Effectors: []string{"RightHand"}}); len(ws) != 0 {
		t.Errorf("contacts in a lunge: %+v", ws)
	}
}

func TestValidate(t *testing.T) {
	tr := straightTrack()
	idle := &Track{Times: []float64{0, 1}, Pos: [][3]float64{{}, {}}, Yaw: []float64{0, 0}}
	win := func(name string, s, e float64, warp ...string) Window {
		return Window{Target: name, Start: s, End: e, Warp: warp}
	}
	cases := []struct {
		name string
		ws   []Window
		tr   *Track
		want string
	}{
		{"fine", []Window{win("a", 0, 0.5, CompXY, CompYaw), win("b", 0.5, 1, CompXY)}, tr, ""},
		{"overlap on other components", []Window{win("a", 0, 0.8, CompXY), win("b", 0.4, 1, CompYaw, CompZ)}, tr, ""},
		{"past the end", []Window{win("a", 1, 1.7, CompXY)}, tr, "outside the clip"},
		{"before the start", []Window{win("a", -0.1, 0.5, CompXY)}, tr, "outside the clip"},
		{"empty", []Window{win("a", 0.5, 0.5, CompXY)}, tr, "ends before it starts"},
		{"reversed", []Window{win("a", 0.6, 0.5, CompXY)}, tr, "ends before it starts"},
		{"overlap", []Window{win("a", 0, 0.8, CompXY, CompYaw), win("b", 0.4, 1, CompYaw)}, tr, `windows "a" [0s, 0.8s] and "b" [0.4s, 1s] overlap and both warp yaw`},
		{"no motion", []Window{win("a", 0, 1, CompXY)}, idle, "does not move along the ground"},
		{"no height change", []Window{win("a", 0, 0.3, CompZ)}, tr, "does not move up or down"},
		{"rotation without motion", []Window{win("a", 0, 1, CompYaw)}, idle, ""},
		{"no components", []Window{win("a", 0, 1)}, tr, "lists no components"},
		{"bad component", []Window{win("a", 0, 1, "roll")}, tr, `unknown warp component "roll"`},
		{"no name", []Window{win(" ", 0, 1, CompXY)}, tr, "name is empty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.ws, tc.tr.Times[len(tc.tr.Times)-1], tc.tr)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("error %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseSpec(t *testing.T) {
	sp, err := ParseSpec("vault:6f:0.5:scale-xy+rotation", 30)
	if err != nil {
		t.Fatal(err)
	}
	if sp.Target != "vault" || sp.Start != 0.2 || sp.End != 0.5 || sp.Mode != (Mode{XY: true, Yaw: true}) {
		t.Errorf("%+v", sp)
	}
	if sp, _ := ParseSpec("x:0:1", 30); sp.Mode != (Mode{XY: true, Z: true, Yaw: true}) {
		t.Errorf("default mode %+v", sp.Mode)
	}
	for _, bad := range []string{"x:0", ":0:1", "x:a:1", "x:0:1:twist", "x:0:1:both:extra"} {
		if _, err := ParseSpec(bad, 30); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}
