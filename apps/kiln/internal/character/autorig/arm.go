package autorig

import (
	"math"
	"slices"
	"strings"
)

// armAxis moves the shoulder of arm, the first point of its path outside the torso at plane x = edge from the body's middle cx, onto the line the upper arm runs along: the path, which keeps to the deepest voxels, leaves the arm's axis inside the shoulder to turn down into the chest. An arm hanging nearly straight down is hangingArm's.
func (f *fitter) armAxis(s int, arm [][3]float64, depth []float64, cx, edge float64) [3]float64 {
	arc := arcLengths(arm)
	total := arc[len(arc)-1]
	a, b := pointAt(arm, arc, 0.18*total), pointAt(arm, arc, 0.42*total)
	d := sub(b, a)
	l := length(d)
	if l <= 0 || sign(s)*d[0]/l < 0.35 {
		return arm[0]
	}
	d = scale(d, 1/l)
	t := (sign(s)*(a[0]-cx) - edge) / (sign(s) * d[0])
	p := sub(a, scale(d, t))
	i, j, k := f.g.cell(p)
	if !f.body[f.g.idx(i, j, k)] || length(sub(p, arm[0])) > 2.2*depth[0]*f.g.h {
		return arm[0]
	}
	return p
}

// armFit is an arm fitArm followed: its length from the shoulder to the hand tip, where both lie, and at what share of it the wrist is, shown in the arm or guessed.
type armFit struct {
	length        float64
	shoulder, tip [3]float64
	wristT        float64
	shown         bool
}

// agreeWrists puts the wrists of two arms that mirror each other at the same place: where the voxels show it on one side alone, there, and where they show it at two, such as the end of a sleeve and the heel of the hand past it, at the one nearer the shoulder.
func (f *fitter) agreeWrists() error {
	a, b := f.arms[0], f.arms[1]
	near := 0.05 * f.height()
	for _, p := range [2][2][3]float64{{a.shoulder, b.shoulder}, {a.tip, b.tip}} {
		p[1][0] = 2*f.x(f.cx) - p[1][0]
		if length(sub(p[0], p[1])) > near {
			return nil
		}
	}
	if !a.shown && !b.shown || a.shown == b.shown && math.Abs(a.wristT-b.wristT) < 0.02 {
		return nil
	}
	s := 0
	if !a.shown || b.shown && b.wristT < a.wristT {
		s = 1
	}
	// The other side is fitted again with this one's wrist.
	other := 1 - s
	suffix := sideName(other)
	f.warnings = slices.DeleteFunc(f.warnings, func(w Warning) bool {
		return slices.ContainsFunc(w.Landmarks, func(n string) bool {
			return strings.HasSuffix(n, suffix) && slices.Contains([]string{"shoulder", "elbow", "wrist", "handTip"}, strings.TrimSuffix(n, suffix))
		})
	})
	f.wristT = f.arms[s].wristT
	err := f.fitArm(other)
	f.wristT = 0
	return err
}

// agreeShoulders puts two shoulders that all but mirror each other both where the lower one is: each follows its own arm's voxels, and a curl of hair or a strap lying on one side draws that one up.
func (f *fitter) agreeShoulders() {
	names := [2]string{"shoulder" + sideName(0), "shoulder" + sideName(1)}
	for _, n := range names {
		if _, ok := f.over[n]; ok {
			return
		}
	}
	flip := func(p [3]float64) [3]float64 {
		p[0] = 2*f.x(f.cx) - p[0]
		return p
	}
	a, b := f.lm[names[0]], f.lm[names[1]]
	if length(sub(a.Pos, flip(b.Pos))) > 0.04*f.height() {
		return
	}
	if a.Pos[1] < b.Pos[1] {
		f.set(names[1], flip(a.Pos), b.Source)
	} else {
		f.set(names[0], flip(b.Pos), a.Source)
	}
}

// mirrorArm gives a side whose arm the fit guessed, or found much shorter than the other, as where it ends in a belt or a skirt the hand is one with, the other side's arm mirrored, when the body runs along it there too. Landmarks placed by hand stay.
func (f *fitter) mirrorArm() {
	joints := []string{"shoulder", "elbow", "wrist", "handTip"}
	path := func(s int) (pts [4][3]float64, long float64) {
		for i, n := range joints {
			pts[i] = f.lm[n+sideName(s)].Pos
			if i > 0 {
				long += length(sub(pts[i], pts[i-1]))
			}
		}
		return pts, long
	}
	for s := range 2 {
		o := 1 - s
		suffix, guessed := sideName(s), f.lm["shoulder"+sideName(s)].Source == Estimated
		pts, long := path(o)
		if _, short := path(s); f.lm["shoulder"+sideName(o)].Source == Estimated || !guessed && short >= 0.75*long {
			continue
		}
		if slices.ContainsFunc(joints, func(n string) bool { _, ok := f.over[n+suffix]; return ok }) {
			continue
		}
		// The torso's middle leans to an arm that is one with it, the legs' does not.
		found := false
		for _, mid := range []float64{f.x(f.cx), (f.lm["hip.L"].Pos[0] + f.lm["hip.R"].Pos[0]) / 2, (f.lm["ankle.L"].Pos[0] + f.lm["ankle.R"].Pos[0]) / 2} {
			at := pts
			for i := range at {
				at[i][0] = 2*mid - at[i][0]
			}
			if found = f.runsAlong(at[:]); found {
				pts = at
				break
			}
		}
		if !found {
			continue
		}
		f.warnings = slices.DeleteFunc(f.warnings, func(w Warning) bool {
			return len(w.Landmarks) > 0 && !slices.ContainsFunc(w.Landmarks, func(n string) bool {
				name, side, _ := strings.Cut(n, ".")
				return "."+side != suffix || name != "armpit" && !slices.Contains(joints, name)
			})
		})
		for i, n := range joints {
			f.set(n+suffix, pts[i], f.lm[n+sideName(o)].Source)
		}
		f.armpitJ[s], f.hw[s] = f.armpitJ[o], f.hw[o]
		if pit, ok := f.lm["armpit"+sideName(o)]; ok {
			pit.Pos[0] = pts[0][0] + f.lm["shoulder"+sideName(o)].Pos[0] - pit.Pos[0]
			f.set("armpit"+suffix, pit.Pos, pit.Source)
		}
		f.placeClavicles()
		return
	}
}

// runsAlong is whether the body runs along the line through pts, all but a twentieth of it within a voxel.
func (f *fitter) runsAlong(pts [][3]float64) bool {
	in, all := 0, 0
	for i := 1; i < len(pts); i++ {
		steps := max(1, int(math.Ceil(length(sub(pts[i], pts[i-1]))/f.g.h)))
		for q := range steps {
			ci, cj, ck := f.g.cell(lerp(pts[i-1], pts[i], float64(q)/float64(steps)))
			v := f.g.idx(ci, cj, ck)
			on := f.body[v]
			f.g.neighbours26(v, func(u int, _ float64) { on = on || f.body[u] })
			all++
			if on {
				in++
			}
		}
	}
	return float64(in) >= 0.95*float64(all)
}

// wristAt finds the wrist along arm, arc its arc lengths and n the points whose cross-section is the arm's own (see wristIn). It reports false when the arm shows none.
func (f *fitter) wristAt(arm [][3]float64, arc, depth []float64, n int) (float64, bool) {
	if arc[len(arc)-1] <= 0 || len(arm) < 8 {
		return 0, false
	}
	width := make([]float64, len(arm))
	for i := range arm {
		width[i] = f.widthAt(arm, i, depth[i])
	}
	return wristIn(arc, width, depth, n)
}

// wristIn finds the wrist between 58% and 88% of the way along an arm half width wide and depth thick at the lengths arc, whose first n points' cross-sections are the arm's own: where a sleeve ends and the bare hand comes out of it, or else where the arm is narrowest between a wider forearm and a wider palm, or else where a palm no wider than the forearm flattens.
func wristIn(arc, width, depth []float64, n int) (float64, bool) {
	total := arc[len(arc)-1]
	mean := func(t0, t1 float64) float64 {
		var sum float64
		c := 0
		for i, a := range arc {
			if t := a / total; t >= t0 && t <= t1 && i < n {
				sum += width[i]
				c++
			}
		}
		if c == 0 {
			return math.NaN()
		}
		return sum / float64(c)
	}
	least := func(t0, t1 float64) float64 {
		w := math.Inf(1)
		for i, a := range arc {
			if t := a / total; t >= t0 && t <= t1 && i < n {
				w = math.Min(w, width[i])
			}
		}
		return w
	}
	thick := func(t0, t1 float64) float64 {
		var sum float64
		c := 0
		for i, a := range arc {
			if t := a / total; t >= t0 && t <= t1 && i < n {
				sum += depth[i]
				c++
			}
		}
		return sum / math.Max(float64(c), 1)
	}
	// The end of a sleeve, or of a forearm drawn thicker than its hand: the steepest thinning within a tenth of the arm, which narrows it too.
	best, at := 0.75, -1.0
	for t := 0.58; t <= 0.8; t += 0.01 {
		if before := mean(t-0.06, t-0.02); before > 1.3*least(0.5, t-0.06) && thick(t-0.06, t-0.02) < thick(0.5, 0.6) {
			// What ends here has grown wider without growing thicker: the palm, not a sleeve.
			continue
		}
		narrower := mean(t+0.02, t+0.06) / mean(t-0.06, t-0.02)
		if r := narrower * thick(t+0.02, t+0.06) / thick(t-0.06, t-0.02); narrower < 0.87 && r < best {
			best, at = r, t+0.02
		}
	}
	if at > 0 {
		return at, true
	}
	// The last such place nearly as narrow as the narrowest: the forearm of a slim arm is as narrow near the elbow.
	type narrow struct{ t, w float64 }
	var waists []narrow
	narrowest := math.Inf(1)
	for t := 0.6; t <= 0.88; t += 0.01 {
		w := mean(t-0.015, t+0.015)
		before, after := 0.0, 0.0
		for i, a := range arc[:min(n, len(arc))] {
			switch u := a / total; {
			case u >= 0.4 && u < t:
				before = math.Max(before, width[i])
			case u > t && u < 0.97:
				after = math.Max(after, width[i])
			}
		}
		if w < 0.93*before && w < 0.9*after {
			waists, narrowest = append(waists, narrow{t, w}), math.Min(narrowest, w)
		}
	}
	for _, x := range waists {
		if x.w <= 1.08*narrowest {
			at = x.t
		}
	}
	// A slim palm is no wider than the forearm, but flatter: the steepest thinning of the arm.
	flat, best := -1.0, 0.8
	for t := 0.62; t <= 0.86; t += 0.01 {
		if r := thick(t+0.02, t+0.07) / thick(t-0.09, t-0.02); r > 0 && r < best {
			best, flat = r, t
		}
	}
	if at > 0 && flat >= at+0.04 && mean(flat-0.015, flat+0.015) <= 1.15*narrowest {
		// A forearm in a narrow sleeve is narrowest short of its cuff, and the hand that comes out of it little wider: the wrist is under the cuff, between there and where the palm is flat.
		return (at + flat) / 2, true
	}
	if at > 0 {
		return at, true
	}
	return flat, flat > 0
}

// widthAt is half the width, in voxels, of the body across arm at its point i: how far from that point its cross-section there reaches, over the voxels joined to it within the section, up to three times the arm's depth.
func (f *fitter) widthAt(arm [][3]float64, i int, depth float64) float64 {
	g := f.g
	a, b := arm[max(i-3, 0)], arm[min(i+3, len(arm)-1)]
	t := sub(b, a)
	l := length(t)
	if l <= 0 {
		return depth
	}
	t = scale(t, 1/l)
	p := arm[i]
	ci, cj, ck := g.cell(p)
	start := g.idx(ci, cj, ck)
	if !f.body[start] {
		return depth
	}
	limit := (3*depth + 2) * g.h
	seen := map[int]bool{start: true}
	stack := []int{start}
	far := 0.0
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := sub(g.center(v), p)
		far = math.Max(far, length(sub(d, scale(t, dot(d, t)))))
		g.neighbours26(v, func(u int, _ float64) {
			if !f.body[u] || seen[u] {
				return
			}
			d := sub(g.center(u), p)
			if math.Abs(dot(d, t)) > 0.8*g.h || length(d) > limit {
				return
			}
			seen[u] = true
			stack = append(stack, u)
		})
	}
	return far/g.h + 0.5
}
