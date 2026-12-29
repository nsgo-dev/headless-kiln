package animwarp

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// Warp is the reference algorithm engines implement: the root step of one frame, from t0 to t1 seconds, for a root at root when w's target is at target in the world. Outside the window it is the authored step; inside, it is WarpStep's.
func Warp(w Window, tr *Track, root, target Transform, t0, t1 float64) Step {
	return WarpStep([]Window{w}, tr, root, map[string]Transform{w.Target: target}, t0, t1)
}

// WarpStep is the root step from t0 to t1 for a root at root, warped by every window of windows that has a target in targets; windows without one play as authored, as do frames outside every window.
//
// The step is split at window edges. In each piece [a, b] of a window ending at e:
//
//   - Rotation: the turn still needed, wrap(target yaw - root yaw - authored turn from a to e), is spread over what is left of the window in proportion to the authored turn of the piece, |turn(a, b)| / |turn(a, e)|, or to its time when the authored root does not turn.
//   - Translation: the root's end goal is the target minus the window's target offset turned to the root's yaw at e. The error between that goal and where the authored motion from a to e would take the root, turned to the root's current yaw, is spread in proportion to the authored path of the piece, |path(a, b)| / |path(a, e)|, along the ground for xy and in height for z, or to its time when the root does not move that way. Components the window does not warp keep the authored motion.
//
// The last piece of a window has a share of 1, so a root that plays the window frame by frame lands its target offset exactly on the target, at whatever distance and heading the target is, and with rotation faces the target's yaw. The goal's yaw counts a rotation window's pending turn when that window ends no later than the translation window, which holds for every window that warps both.
func WarpStep(windows []Window, tr *Track, root Transform, targets map[string]Transform, t0, t1 float64) Step {
	if t1 <= t0 {
		return Step{}
	}
	type active struct {
		w      Window
		m      Mode
		target Transform
	}
	var act []active
	cuts := []float64{t0, t1}
	for _, w := range windows {
		tgt, ok := targets[w.Target]
		m, err := w.Mode()
		if !ok || err != nil || w.End <= t0 || w.Start >= t1 || w.End <= w.Start {
			continue
		}
		act = append(act, active{w, m, tgt})
		for _, c := range []float64{w.Start, w.End} {
			if c > t0 && c < t1 {
				cuts = append(cuts, c)
			}
		}
	}
	if len(act) == 0 {
		return tr.Delta(t0, t1)
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	cur := root
	for i := 1; i < len(cuts); i++ {
		a, b := cuts[i-1], cuts[i]
		var in []active
		for _, x := range act {
			if x.w.Start <= a && b <= x.w.End {
				in = append(in, x)
			}
		}
		auth := tr.Delta(a, b)
		out := auth
		// pending is each rotation window's turn still to make, by window end.
		type pend struct{ end, turn float64 }
		var pending []pend
		for _, x := range in {
			if !x.m.Yaw {
				continue
			}
			rem := tr.Delta(a, x.w.End)
			corr := wrapPi(x.target.Yaw - cur.Yaw - rem.Yaw)
			pending = append(pending, pend{x.w.End, corr})
			out.Yaw += corr * share(tr.TurnLength(a, b), tr.TurnLength(a, x.w.End), a, b, x.w.End)
		}
		world := rotY(auth.Translation, cur.Yaw)
		for _, x := range in {
			if !x.m.Translation() {
				continue
			}
			e := x.w.End
			rem := tr.Delta(a, e)
			endYaw := cur.Yaw + rem.Yaw
			for _, p := range pending {
				if p.end <= e {
					endYaw += p.turn
				}
			}
			off := rotY(x.w.TargetOffset, endYaw)
			goal := sub(x.target.Pos, off)
			ahead := rotY(rem.Translation, cur.Yaw)
			corr := sub(sub(goal, cur.Pos), ahead)
			if x.m.XY {
				f := share(tr.PathLength(a, b, true, false), tr.PathLength(a, e, true, false), a, b, e)
				world[0] += corr[0] * f
				world[2] += corr[2] * f
			}
			if x.m.Z {
				f := share(tr.PathLength(a, b, false, true), tr.PathLength(a, e, false, true), a, b, e)
				world[1] += corr[1] * f
			}
		}
		out.Translation = rotY(world, -cur.Yaw)
		cur = cur.Apply(out)
	}
	return root.StepTo(cur)
}

// share is the part of what is left of a window, from a to its end e, that the piece [a, b] makes up: its authored motion over the motion left, or its time over the time left when the root does not move that way.
func share(piece, left, a, b, e float64) float64 {
	if b >= e {
		return 1
	}
	if left > 1e-9 {
		return math.Min(1, piece/left)
	}
	return (b - a) / (e - a)
}

// Simulate plays the clip from start at fps with windows warping toward targets and returns the root at every frame time, the first being start at time 0.
func Simulate(windows []Window, tr *Track, start Transform, targets map[string]Transform, fps float64) ([]float64, []Transform) {
	n := len(tr.Times)
	if n == 0 || fps <= 0 {
		return nil, nil
	}
	dur := tr.Times[n-1]
	steps := max(1, scenecore2.FramesCovering(dur, fps))
	times := []float64{0}
	roots := []Transform{start}
	cur := start
	for k := 1; k <= steps; k++ {
		t0, t1 := float64(k-1)/fps, min(dur, float64(k)/fps)
		cur = cur.Apply(WarpStep(windows, tr, cur, targets, t0, t1))
		times = append(times, t1)
		roots = append(roots, cur)
	}
	return times, roots
}
