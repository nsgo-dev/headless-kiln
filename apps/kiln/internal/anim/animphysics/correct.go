package animphysics

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Correction limits.
const (
	// changeEps is the farthest, in metres, any joint may move at every frame of a clip that Correct leaves as it is.
	changeEps = 1e-5
	// maxHipShift is how far, in leg lengths, balance may shift the hips.
	maxHipShift = 0.25
	// balanceTol is how far, in leg lengths, the zero moment point may stray outside the support polygon before balance corrects it.
	balanceTol = 0.001
	// balanceMargin is how far inside the support polygon, in leg lengths, balance pulls the balance point, so a corrected clip measures inside it again.
	balanceMargin = 0.01
	// spineShare is the share of the hips' shift the spine turns the head back by, and maxSpineTurn the most it turns, in radians.
	spineShare   = 0.5
	maxSpineTurn = 12 * math.Pi / 180
	// ballisticTol is the distance in metres within which a flight's centre of mass counts as on its parabola, and momentumTol the drift in m^2/s per kilogram within which its angular momentum counts as held.
	ballisticTol = 1e-4
	momentumTol  = 1e-4
	// solveIterations bounds the passes each correction takes to converge.
	solveIterations = 6
)

type clipEvent struct {
	t    float64
	name string
}

func eventTime(evs []clipEvent, name string) float64 {
	for _, e := range evs {
		if e.name == name {
			return e.t
		}
	}
	return -1
}

// frameAt is the frame nearest time t.
func frameAt(times []float64, t float64) int {
	best := 0
	for k, tk := range times {
		if math.Abs(tk-t) < math.Abs(times[best]-t) {
			best = k
		}
	}
	return best
}

// Correct measures o.Clips of doc against physics and corrects them: a flight's centre of mass is moved onto the parabola under gravity between its takeoff and landing, which keep their poses, and its angular momentum held, by moving and turning the hips about the centre of mass; a stance's balance point is pulled over the support polygon by shifting the hips and counter-rotating the spine; and planted feet and hands are put back where the source had them, and every limb above the ground, with two-bone IK. Each correction eases in and out over o.Blend frames with continuous velocity. A clip whose joints all move less than 10 µm is left as it is; the others are resampled at o.FPS and returned.
func Correct(doc *gltf.Document, o Options) ([]scenecore4.GLBNodeAnimation, Report, error) {
	rep := Report{FPS: o.FPS, Gravity: o.Gravity, Blend: o.Blend, Strengths: o.Strengths, Segments: []Segment{}, Clips: []ClipReport{}}
	if err := o.Validate(); err != nil {
		return nil, rep, fmt.Errorf("clip physics: %w", err)
	}
	m, err := newModel(doc, o)
	if err != nil {
		return nil, rep, fmt.Errorf("clip physics: %w", err)
	}
	rep.Mass, rep.Source, rep.Segments, rep.Ground = r6(m.mass), m.source, m.segments, r6(m.restGround)
	if o.Ground != nil {
		rep.Ground = *o.Ground
	}
	clips, err := clipIndices(doc, o.Clips)
	if err != nil {
		return nil, rep, fmt.Errorf("clip physics: %w", err)
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("clip physics: %w", err)
	}
	var out []scenecore4.GLBNodeAnimation
	for _, ai := range clips {
		name := doc.Animations[ai].Name
		if len(doc.Animations[ai].Pointers) > 0 {
			return nil, rep, fmt.Errorf("clip physics: clip %q animates KHR_animation_pointer properties, which a corrected clip cannot carry over", name)
		}
		times, frames, events, err := sample(doc, player, ai, o.FPS)
		if err != nil {
			return nil, rep, fmt.Errorf("clip physics: clip %q: %w", name, err)
		}
		fixed, cr := m.correctClip(times, frames, events, o)
		cr.Name = name
		rep.Clips = append(rep.Clips, cr)
		if !cr.Changed {
			continue
		}
		an := m.rp.Animation(name, animcore.SampledClip{Times: times, Frames: fixed})
		animbvh.SampleMorphsForCurve(&an, doc, ai, times)
		clip, err := anim3d.ClipFromGLTF(doc, ai)
		if err != nil {
			return nil, rep, fmt.Errorf("clip physics: clip %q: %w", name, err)
		}
		for _, ev := range clip.Events {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: ev.Time, Name: ev.Name, Payload: ev.Payload, Data: ev.Data})
		}
		out = append(out, an)
	}
	return out, rep, nil
}

// clipIndices resolves names to animation indices.
func clipIndices(doc *gltf.Document, names []string) ([]int, error) {
	if len(names) == 0 || len(names) == 1 && names[0] == "all" {
		var out []int
		for i, a := range doc.Animations {
			if a.Name != "" && animcore.FindAnimationIndex(doc, a.Name) == i {
				out = append(out, i)
			}
		}
		if len(out) == 0 {
			return nil, errors.New("the model has no named clips")
		}
		return out, nil
	}
	var out []int
	for _, n := range names {
		ai := animcore.FindClipIndex(doc, n)
		if ai < 0 {
			return nil, diag.Usagef("the model has no clip %q (it has %v)", n, animcore.AvailableClipNames(doc))
		}
		if !slices.Contains(out, ai) {
			out = append(out, ai)
		}
	}
	return out, nil
}

// sample samples clip ai at fps, returning its frame times, every joint's local transform at each and its events.
func sample(doc *gltf.Document, player *anim3d.Player, ai, fps int) ([]float64, [][]math3d.Transform, []clipEvent, error) {
	if err := player.Play(ai); err != nil {
		return nil, nil, nil, err
	}
	player.SetLoop(false)
	dur := player.Duration().Seconds()
	if dur <= 0 {
		return nil, nil, nil, errors.New("it has no length")
	}
	times := animcore.FrameTimes(dur, fps)
	if len(times) < 3 {
		return nil, nil, nil, fmt.Errorf("it is %d frames long at %d fps, too short to measure", len(times), fps)
	}
	frames := make([][]math3d.Transform, len(times))
	for k, t := range times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		frames[k] = slices.Clone(player.LocalTransforms())
	}
	clip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return nil, nil, nil, err
	}
	var evs []clipEvent
	for _, e := range clip.Events {
		evs = append(evs, clipEvent{t: float64(e.Time), name: e.Name})
	}
	return times, frames, evs, nil
}

// clipState is a clip being corrected: its source frames and what was measured of them, and its frames as corrected so far.
type clipState struct {
	m      *model
	o      Options
	times  []float64
	src    [][]math3d.Transform
	srcG   [][]math3d.Transform
	cur    [][]math3d.Transform
	c      contacts
	blend  int
	ground float64
	srcPts [][][]vec
}

func (m *model) limbPoints(frames [][]math3d.Transform) [][][]vec {
	pts := make([][][]vec, len(m.limbs))
	for li := range m.limbs {
		pts[li] = make([][]vec, len(frames))
	}
	for k, f := range frames {
		g := m.rp.Globals(f)
		for li := range m.limbs {
			pts[li][k] = m.limbs[li].worldPoints(g)
		}
	}
	return pts
}

func (m *model) correctClip(times []float64, frames [][]math3d.Transform, events []clipEvent, o Options) ([][]math3d.Transform, ClipReport) {
	n := len(times)
	st := &clipState{m: m, o: o, times: times, src: frames, blend: o.Blend, ground: m.restGround}
	if o.Ground != nil {
		st.ground = *o.Ground
	}
	st.srcG = make([][]math3d.Transform, n)
	st.cur = make([][]math3d.Transform, n)
	for k := range frames {
		st.srcG[k] = m.rp.Globals(frames[k])
		st.cur[k] = slices.Clone(frames[k])
	}
	st.srcPts = m.limbPoints(frames)
	st.c = m.detectContacts(st.srcPts, times, events, st.ground)
	cr := ClipReport{Frames: n, Phases: m.phases(st.c, times)}
	cr.Before = st.metrics(frames, cr.Phases, func(p *Phase, f *Flight) { p.Before = f })
	s := o.Strengths
	// A flight already within tolerance is left alone, so a clip corrected once measures as physical and is not moved again.
	for _, fl := range st.c.flights {
		if s.Ballistic > 0 && st.fit(fl).ComError > ballisticTol {
			st.ballistic(fl[0]-1, fl[1]+1, s.Ballistic)
		}
	}
	for _, fl := range st.c.flights {
		if s.Momentum > 0 && st.fit(fl).MomentumDrift > momentumTol*m.mass {
			st.momentum(fl[0]-1, fl[1]+1, s.Momentum)
		}
	}
	// Moving the hips changes how the planted legs bend and so where the mass is, so a full correction is solved again from where the last left it.
	// A pass that leaves the balance no better than it found it is undone.
	for pass, worst := 0, st.excursion(); s.Balance > 0 && pass < 4 && worst > balanceTol*m.legLen; pass++ {
		prev := make([][]math3d.Transform, n)
		for k := range n {
			prev[k] = slices.Clone(st.cur[k])
		}
		if !st.balance(s.Balance, s.Smooth) {
			break
		}
		next := st.excursion()
		if next >= worst {
			st.cur = prev
			break
		}
		if worst = next; s.Balance < 1 {
			break
		}
	}
	if s.Contacts > 0 {
		for k := range n {
			st.cur[k] = st.contacts(st.cur[k], k, s.Contacts)
		}
	}
	cr.After = st.metrics(st.cur, cr.Phases, func(p *Phase, f *Flight) { p.After = f })
	cr.Correction = make([]float64, n)
	for k := range n {
		g := m.rp.Globals(st.cur[k])
		var d float64
		for j := range g {
			d = max(d, float64(g[j].Pos.Sub(st.srcG[k][j].Pos).Len()))
		}
		cr.Correction[k] = r6(d)
		cr.MaxRootOffset = max(cr.MaxRootOffset, r6(float64(g[m.hips].Pos.Sub(st.srcG[k][m.hips].Pos).Len())))
		turn := rotationVector(g[m.hips].Rot.Mul(st.srcG[k][m.hips].Rot.Inverse())).len() * 180 / math.Pi
		cr.MaxRootTurn = max(cr.MaxRootTurn, r6(turn))
	}
	cr.Changed = cr.MaxCorrection() > changeEps
	if !cr.Changed {
		return frames, cr
	}
	return st.cur, cr
}

// moveHips returns local with the hips moved by d and turned by the rotation vector r about the point about, both in model space.
func (st *clipState) moveHips(local []math3d.Transform, d, r, about vec) []math3d.Transform {
	out := slices.Clone(local)
	h := st.m.hips
	g := st.m.rp.Globals(out)
	hg := g[h]
	q := quatOf(r)
	hg.Pos = about.add(vecOf(q.RotateVec3(vecOf(hg.Pos).sub(about).m3()))).add(d).m3()
	hg.Rot = q.Mul(hg.Rot).Norm()
	pl := st.m.rp.ParentG(g, h).Inverse().Mul(hg)
	out[h].Pos, out[h].Rot = pl.Pos, pl.Rot
	return out
}

// taper extends a correction that is zero at frame anchor and changes by slope per second there, in direction dir (-1 before the anchor, 1 after), over up to st.blend frames on the anchor's other side: it is slope times the time from the anchor, eased to zero, so the correction and its velocity are continuous at the anchor and it ends with zero velocity. It returns the value at each frame it reaches, and stops at a flight or another anchor.
func (st *clipState) taper(anchor, dir int, slope vec) map[int]vec {
	out := map[int]vec{}
	n := len(st.times)
	// The stance is shared with a correction coming the other way, so this one takes at most half of it.
	room := 0
	for k := anchor + dir; k >= 0 && k < n && !st.c.flight[k] && !st.c.anchors[k]; k += dir {
		room++
	}
	if k := anchor + dir*(room+1); k >= 0 && k < n {
		room /= 2
	}
	b := min(st.blend, room)
	if b == 0 {
		return out
	}
	span := float64(b+1) / float64(st.o.FPS)
	for i := 1; i <= b; i++ {
		k := anchor + dir*i
		tau := math.Abs(st.times[k] - st.times[anchor])
		u := 1 - tau/span
		out[k] = slope.scale(float64(dir) * tau * u * u)
	}
	return out
}

// ballistic moves the hips through the flight between takeoff frame s and landing frame e so the centre of mass follows the parabola under gravity that joins where it is at both, which stay as they are, by strength of the way from where it was.
func (st *clipState) ballistic(s, e int, strength float64) {
	m := st.m
	g := vec{0, -st.o.Gravity, 0}
	cs, ce := m.measure(st.cur[s]).com, m.measure(st.cur[e]).com
	T := st.times[e] - st.times[s]
	v0 := ce.sub(cs).scale(1 / T).sub(g.scale(T / 2))
	target := map[int]vec{}
	for k := s + 1; k < e; k++ {
		tau := st.times[k] - st.times[s]
		p := cs.add(v0.scale(tau)).add(g.scale(tau * tau / 2))
		c := m.measure(st.cur[k]).com
		target[k] = c.add(p.sub(c).scale(strength))
	}
	before := m.measure(st.cur[s+1]).g[m.hips].Pos
	beforeE := m.measure(st.cur[e-1]).g[m.hips].Pos
	for range solveIterations {
		for k := s + 1; k < e; k++ {
			d := target[k].sub(m.measure(st.cur[k]).com)
			if d.len() < 1e-9 {
				continue
			}
			st.cur[k] = st.moveHips(st.cur[k], d, vec{}, vec{})
		}
	}
	dt0, dt1 := st.times[s+1]-st.times[s], st.times[e]-st.times[e-1]
	in := vecOf(m.rp.Globals(st.cur[s+1])[m.hips].Pos.Sub(before)).scale(1 / dt0)
	out := vecOf(m.rp.Globals(st.cur[e-1])[m.hips].Pos.Sub(beforeE)).scale(-1 / dt1)
	for k, d := range st.taper(s, -1, in) {
		st.cur[k] = st.moveHips(st.cur[k], d, vec{}, vec{})
	}
	for k, d := range st.taper(e, 1, out) {
		st.cur[k] = st.moveHips(st.cur[k], d, vec{}, vec{})
	}
}

// momentum turns the body about its centre of mass through the flight between takeoff frame s and landing frame e, so its angular momentum over each frame step holds at the one value that leaves the landing turned as it was, by strength of the way from what it was.
func (st *clipState) momentum(s, e int, strength float64) {
	m := st.m
	steps := e - s
	goal := make([]vec, steps)
	turned := make([]vec, steps+1)
	for it := range solveIterations {
		poses := make([]pose, len(st.cur))
		for k := s; k <= e; k++ {
			poses[k] = m.measure(st.cur[k])
		}
		ls, invs := make([]vec, steps), make([]mat3, steps)
		var w mat3
		var b vec
		for i := range steps {
			l, inertia := m.momentum(poses, st.times, s+i)
			dt := st.times[s+i+1] - st.times[s+i]
			ls[i], invs[i] = l, inertia.inverse().scale(dt)
			w = w.add(invs[i])
			b = b.add(invs[i].mulVec(l))
		}
		if it == 0 {
			// The mean weighted by each step's inverse inertia and length is the momentum whose turn, summed over the flight, comes back to none at the landing.
			mean := w.inverse().mulVec(b)
			for i := range steps {
				goal[i] = ls[i].add(mean.sub(ls[i]).scale(strength))
			}
		}
		// turn[i] is the turn over step i, its change in angular velocity times its length.
		turn := make([]vec, steps)
		var sum vec
		for i := range steps {
			turn[i] = invs[i].mulVec(goal[i].sub(ls[i]))
			sum = sum.add(turn[i])
		}
		// What is left of the sum is spread back so the turn closes at the landing.
		fix := w.inverse().mulVec(sum)
		var theta vec
		for i := range steps - 1 {
			theta = theta.add(turn[i].sub(invs[i].mulVec(fix)))
			k := s + i + 1
			if theta.len() > 1e-12 {
				st.cur[k] = st.moveHips(st.cur[k], vec{}, theta, poses[k].com)
				turned[i+1] = turned[i+1].add(theta)
			}
		}
	}
	dt0, dt1 := st.times[s+1]-st.times[s], st.times[e]-st.times[e-1]
	for k, r := range st.taper(s, -1, turned[1].scale(1/dt0)) {
		st.cur[k] = st.moveHips(st.cur[k], vec{}, r, m.measure(st.cur[k]).com)
	}
	for k, r := range st.taper(e, 1, turned[steps-1].scale(-1/dt1)) {
		st.cur[k] = st.moveHips(st.cur[k], vec{}, r, m.measure(st.cur[k]).com)
	}
}

// shiftBalance returns local with the hips shifted by d over the ground and the spine turned back against it, so the head moves back by spineShare of d, within maxSpineTurn.
func (st *clipState) shiftBalance(local []math3d.Transform, d vec) []math3d.Transform {
	m := st.m
	out := st.moveHips(local, d, vec{}, vec{})
	if m.spine < 0 || d.len() < 1e-9 {
		return out
	}
	axis := d.scale(1 / d.len()).cross(vec{0, 1, 0})
	turn := min(maxSpineTurn, math.Atan(spineShare*d.len()/m.upper))
	g := m.rp.Globals(out)
	sg := g[m.spine]
	sg.Rot = quatOf(axis.scale(turn)).Mul(sg.Rot).Norm()
	out[m.spine].Rot = m.rp.ParentG(g, m.spine).Rot.Inverse().Mul(sg.Rot).Norm()
	return out
}

// lower returns local, whose hips balance has shifted, with the hips let down as far as the planted legs need to reach where the source had their feet at frame k: legs that walk nearly straight have nothing left to follow a shift with, and would drag their feet along.
func (st *clipState) lower(local []math3d.Transform, k int) []math3d.Transform {
	g := st.m.rp.Globals(local)
	drop := 0.0
	for li := range st.m.limbs {
		l := &st.m.limbs[li]
		w := st.contactWeight(li, k) * st.o.Strengths.Contacts
		if l.hand || w == 0 {
			continue
		}
		foot, upper := vecOf(st.srcG[k][l.chain.Foot].Pos), vecOf(g[l.chain.Upper].Pos)
		d := upper.sub(foot)
		// The leg is as long as the pose has it, which a scaled bone may change.
		knee := vecOf(g[l.chain.Lower].Pos)
		reach := knee.sub(upper).len() + vecOf(g[l.chain.Foot].Pos).sub(knee).len()
		if up := reach*reach - d[0]*d[0] - d[2]*d[2]; up > 0 {
			drop = max(drop, w*(d[1]-math.Sqrt(up)))
		}
	}
	if drop <= 0 {
		return local
	}
	return st.moveHips(local, vec{0, -drop, 0}, vec{}, vec{})
}

// balance moves the centre of mass over the ground in the stances so the zero moment point stays balanceMargin inside the support polygon wherever it strays out of it, and applies the shift by strength. The shift is solved over the whole clip at once by least squares on the cart-table model, p = com - c * acc, since a shift that changes from frame to frame accelerates the body and so moves the point itself: frames outside are pulled to the nearest point inside, the shift is kept small and, by smooth, slow, and it is nothing at every flight, takeoff and landing. Each frame's shift is then made by moving the hips, with the spine counter-rotating and the planted limbs held, within maxHipShift, and the hips come down where the planted legs would not reach otherwise.
func (st *clipState) balance(strength, smooth float64) bool {
	m := st.m
	n := len(st.cur)
	poses := make([]pose, n)
	for k := range n {
		poses[k] = m.measure(st.cur[k])
	}
	zs := zmpPoints(poses, st.times, st.c.flight, st.o.Gravity, st.ground)
	polys := make([][][2]float64, n)
	free := make([]bool, n)
	any := false
	for k := range n {
		free[k] = !st.c.flight[k] && !st.c.anchors[k]
		if free[k] {
			polys[k] = m.support(st.c, k, column(st.srcPts, k))
			if d, _ := outside(polys[k], zs[k].p); d > balanceTol*m.legLen {
				any = true
			}
		}
	}
	if !any {
		return false
	}
	margin := balanceMargin * m.legLen
	// rows[k] is frame k's zero moment point as a sum of weights on the shifts of the frames of its stance: the shift itself less c times its smoothed acceleration.
	type row struct {
		idx []int
		w   []float64
	}
	rows := make([]row, n)
	bw := 0
	for _, run := range stanceRuns(st.c.flight) {
		cols := make([][]float64, run[1]-run[0]+1)
		e := make([]float64, n)
		for j := run[0]; j <= run[1]; j++ {
			e[j] = 1
			cols[j-run[0]] = runAccel(e, st.times, run[0], run[1])
			e[j] = 0
		}
		for k := run[0]; k <= run[1]; k++ {
			r := row{}
			for j := run[0]; j <= run[1]; j++ {
				w := -zs[k].c * cols[j-run[0]][k-run[0]]
				if j == k {
					w++
				}
				if w != 0 {
					r.idx, r.w = append(r.idx, j), append(r.w, w)
					bw = max(bw, abs(j-k))
				}
			}
			rows[k] = r
		}
	}
	bw = max(1, 2*bw)
	shift := make([][2]float64, n)
	model := func(k int, axis int) float64 {
		v := zs[k].p[axis]
		for i, j := range rows[k].idx {
			v += rows[k].w[i] * shift[j][axis]
		}
		return v
	}
	targets := map[int][2]float64{}
	// A frame outside is pulled a hundred times harder than its shift's change from the frame before is held back, so the point reaches its target nearly exactly while the shift still changes no faster than it must.
	const pull = 100
	slow := 0.05 + smooth
	for range solveIterations {
		grew := false
		for k := range n {
			if !free[k] {
				continue
			}
			p := [2]float64{model(k, 0), model(k, 1)}
			d, near := outside(polys[k], p)
			if d <= balanceTol*m.legLen {
				if _, ok := targets[k]; !ok {
					continue
				}
				// A frame pulled before stays pulled to where it is, so the active set only grows.
				d, near = 0, p
			}
			if d > 0 {
				cen := centroid(polys[k])
				in := [2]float64{cen[0] - near[0], cen[1] - near[1]}
				if l := math.Hypot(in[0], in[1]); l > 0 {
					s := min(margin, l) / l
					near = [2]float64{near[0] + in[0]*s, near[1] + in[1]*s}
				}
				if _, ok := targets[k]; !ok {
					grew = true
				}
				targets[k] = near
			}
		}
		for axis := range 2 {
			a := newBanded(n, bw)
			r := make([]float64, n)
			for k := range n {
				if !free[k] {
					a.add(k, k, 1e9)
					continue
				}
				a.add(k, k, 1e-4)
				if k+1 < n && free[k+1] {
					a.add(k, k, slow)
					a.add(k+1, k+1, slow)
					a.add(k, k+1, -slow)
					a.add(k+1, k, -slow)
				}
				t, ok := targets[k]
				if !ok {
					continue
				}
				// Frame k's point must gain what takes it to its target.
				want := t[axis] - zs[k].p[axis]
				for i, ii := range rows[k].idx {
					r[ii] += pull * rows[k].w[i] * want
					for j, jj := range rows[k].idx {
						a.add(ii, jj, pull*rows[k].w[i]*rows[k].w[j])
					}
				}
			}
			x := a.solve(r)
			for k := range n {
				shift[k][axis] = x[k]
			}
		}
		if !grew {
			break
		}
	}
	limit := maxHipShift * m.legLen
	for k := range n {
		want := vec{shift[k][0] * strength, 0, shift[k][1] * strength}
		if !free[k] || want.len() < 1e-9 {
			continue
		}
		goal := poses[k].com.add(want)
		var d vec
		for range solveIterations {
			c := m.measure(st.contacts(st.lower(st.shiftBalance(st.cur[k], d), k), k, st.o.Strengths.Contacts)).com
			e := goal.sub(c)
			e[1] = 0
			if e.len() < 1e-6 {
				break
			}
			d = d.add(e)
			if l := d.len(); l > limit {
				d = d.scale(limit / l)
			}
		}
		st.cur[k] = st.lower(st.shiftBalance(st.cur[k], d), k)
	}
	return true
}

// banded is a square matrix stored by its diagonals within bw of the main one.
type banded struct {
	n, bw int
	a     [][]float64
}

func newBanded(n, bw int) *banded {
	b := &banded{n: n, bw: bw, a: make([][]float64, n)}
	for i := range n {
		b.a[i] = make([]float64, 2*bw+1)
	}
	return b
}

func (b *banded) add(i, j int, v float64) {
	if j-i < -b.bw || j-i > b.bw || i < 0 || j < 0 || i >= b.n || j >= b.n {
		panic("banded: entry outside the band")
	}
	b.a[i][j-i+b.bw] += v
}

// solve solves b x = r by Gaussian elimination without pivoting, which a symmetric positive definite b allows.
func (b *banded) solve(r []float64) []float64 {
	n, bw := b.n, b.bw
	a := make([][]float64, n)
	for i := range n {
		a[i] = slices.Clone(b.a[i])
	}
	x := slices.Clone(r)
	for i := range n {
		piv := a[i][bw]
		for k := i + 1; k <= min(n-1, i+bw); k++ {
			f := a[k][i-k+bw] / piv
			if f == 0 {
				continue
			}
			for j := i; j <= min(n-1, i+bw); j++ {
				a[k][j-k+bw] -= f * a[i][j-i+bw]
			}
			x[k] -= f * x[i]
		}
	}
	for i := n - 1; i >= 0; i-- {
		s := x[i]
		for j := i + 1; j <= min(n-1, i+bw); j++ {
			s -= a[i][j-i+bw] * x[j]
		}
		x[i] = s / a[i][bw]
	}
	return x
}

// excursion is how far, at most, the zero moment point of the current frames goes outside the support polygon, over the stance frames balance may move.
func (st *clipState) excursion() float64 {
	m := st.m
	n := len(st.cur)
	poses := make([]pose, n)
	for k := range n {
		poses[k] = m.measure(st.cur[k])
	}
	zs := zmpPoints(poses, st.times, st.c.flight, st.o.Gravity, st.ground)
	pts := m.limbPoints(st.cur)
	var worst float64
	for k := range n {
		if !st.c.flight[k] && !st.c.anchors[k] {
			d, _ := outside(m.support(st.c, k, column(pts, k)), zs[k].p)
			worst = max(worst, d)
		}
	}
	return worst
}

// contactWeight is how firmly limb li is held where the source had it at frame k: 1 while it bears weight, easing to 0 over the blend either side within its stance.
func (st *clipState) contactWeight(li, k int) float64 {
	on := st.c.on[li]
	if on[k] {
		return 1
	}
	// In the air a limb goes where the body takes it.
	if st.c.flight[k] {
		return 0
	}
	n := len(on)
	for d := 1; d <= st.blend; d++ {
		for _, j := range []int{k - d, k + d} {
			if j < 0 || j >= n || !on[j] {
				continue
			}
			// The other side's contact, if nearer, takes the frame.
			return smoothstep(1 - float64(d)/float64(st.blend+1))
		}
	}
	return 0
}

// contacts returns local with each limb that bears weight at frame k turned back toward where the source had it, by strength, and every limb lifted clear of the ground, with two-bone IK. A limb already where it should be is not solved, so frames nothing moved stay as they are.
func (st *clipState) contacts(local []math3d.Transform, k int, strength float64) []math3d.Transform {
	m := st.m
	out := local
	cloned := false
	for li := range m.limbs {
		l := &m.limbs[li]
		g := m.rp.Globals(out)
		end := g[l.chain.Foot]
		want := end
		if w := st.contactWeight(li, k) * strength; w > 0 {
			src := st.srcG[k][l.chain.Foot]
			want.Pos = end.Pos.Lerp(src.Pos, float32(w))
			want.Rot = end.Rot.Nlerp(src.Rot, float32(w)).Norm()
		}
		// The limb's lowest point, placed as wanted, stays on or above the ground.
		moved := want.Mul(end.Inverse())
		lo := math.Inf(1)
		for _, p := range l.points {
			lo = min(lo, float64(moved.TransformPoint(g[p.joint].TransformPoint(p.local)).Y))
		}
		if deficit := st.ground - lo; deficit > 1e-6 && strength > 0 {
			want.Pos.Y += float32(deficit)
		}
		if want.Pos.Sub(end.Pos).Len() < 1e-6 && want.Rot.ApproxEqual(end.Rot, 1e-6) {
			continue
		}
		if !cloned {
			out, cloned = slices.Clone(out), true
		}
		animbvh.SolveTwoBoneChain(m.rp, out, l.chain, want.Pos, st.pole(g, l), want.Rot)
	}
	return out
}

// pole is where limb l bends toward in g: out from the line from its root to its end through its middle joint, or for a straight limb the way the hips face, forward for a knee and back for an elbow.
func (st *clipState) pole(g []math3d.Transform, l *limb) math3d.Vec3 {
	u, mid, e := vecOf(g[l.chain.Upper].Pos), vecOf(g[l.chain.Lower].Pos), vecOf(g[l.chain.Foot].Pos)
	axis := e.sub(u)
	bend := mid.sub(u)
	if al := axis.dot(axis); al > 0 {
		bend = bend.sub(axis.scale(bend.dot(axis) / al))
	}
	if bend.len() < 1e-4 {
		fwd := vecOf(g[st.m.hips].Rot.Mul(st.m.rp.RestG[st.m.hips].Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1}))
		if l.hand {
			fwd = fwd.scale(-1)
		}
		bend = fwd
	}
	return mid.add(bend.scale(float64(l.chain.Length) / bend.len())).m3()
}

// metrics measures frames against physics with the source's contacts, recording each flight's fit through set.
func (st *clipState) metrics(frames [][]math3d.Transform, phases []Phase, set func(*Phase, *Flight)) Metrics {
	m := st.m
	n := len(frames)
	poses := make([]pose, n)
	for k := range n {
		poses[k] = m.measure(frames[k])
	}
	zs := zmpPoints(poses, st.times, st.c.flight, st.o.Gravity, st.ground)
	pts := m.limbPoints(frames)
	var r Metrics
	fi := 0
	for pi := range phases {
		p := &phases[pi]
		if p.Kind != PhaseFlight {
			continue
		}
		fl := st.c.flights[fi]
		fi++
		f := st.flightFit(poses, fl[0]-1, fl[1]+1)
		set(p, &f)
		r.ComError, r.MomentumDrift = max(r.ComError, f.ComError), max(r.MomentumDrift, f.MomentumDrift)
	}
	for k := range n {
		if st.c.flight[k] {
			continue
		}
		poly := m.support(st.c, k, column(pts, k))
		if d, _ := outside(poly, zs[k].p); d > 0 {
			r.SupportExcursion = max(r.SupportExcursion, d)
		}
	}
	for li := range m.limbs {
		for k := range n {
			lo := pts[li][k][lowest(pts[li][k])]
			r.Penetration = max(r.Penetration, st.ground-lo[1])
			if k+1 < n && st.c.on[li][k] && st.c.on[li][k+1] {
				i := lowest(pts[li][k])
				d := pts[li][k+1][i].sub(pts[li][k][i])
				dt := st.times[k+1] - st.times[k]
				r.FootSlide += math.Hypot(d[0]-st.c.ground[li][0]*dt, d[2]-st.c.ground[li][1]*dt)
			}
		}
	}
	r.ComError, r.SupportExcursion, r.MomentumDrift = r6(r.ComError), r6(r.SupportExcursion), r6(r.MomentumDrift)
	r.FootSlide, r.Penetration = r6(r.FootSlide), r6(max(0, r.Penetration))
	return r
}

// fit fits the current frames of flight fl.
func (st *clipState) fit(fl [2]int) Flight {
	s, e := fl[0]-1, fl[1]+1
	poses := make([]pose, len(st.cur))
	for k := s; k <= e; k++ {
		poses[k] = st.m.measure(st.cur[k])
	}
	return st.flightFit(poses, s, e)
}

// flightFit fits the centre of mass from takeoff frame s to landing frame e.
func (st *clipState) flightFit(poses []pose, s, e int) Flight {
	g := vec{0, -st.o.Gravity, 0}
	cs, ce := poses[s].com, poses[e].com
	t0 := st.times[s]
	T := st.times[e] - t0
	v0 := ce.sub(cs).scale(1 / T).sub(g.scale(T / 2))
	var f Flight
	// Least squares of the height against a + b t + c t^2, t from takeoff.
	var sums [5]float64
	var ys [3]float64
	for k := s; k <= e; k++ {
		tau := st.times[k] - t0
		p := cs.add(v0.scale(tau)).add(g.scale(tau * tau / 2))
		f.ComError = max(f.ComError, poses[k].com.sub(p).len())
		pw := 1.0
		for i := range 5 {
			sums[i] += pw
			if i < 3 {
				ys[i] += pw * poses[k].com[1]
			}
			pw *= tau
		}
	}
	a := mat3{{sums[0], sums[1], sums[2]}, {sums[1], sums[2], sums[3]}, {sums[2], sums[3], sums[4]}}
	coef := a.inverse().mulVec(vec{ys[0], ys[1], ys[2]})
	f.Gravity = -2 * coef[2]
	if coef[2] != 0 {
		f.Apex = t0 - coef[1]/(2*coef[2])
	}
	var mean vec
	var ls []vec
	for k := s; k < e; k++ {
		l, _ := st.m.momentum(poses, st.times, k)
		ls = append(ls, l)
		mean = mean.add(l)
	}
	if len(ls) > 0 {
		mean = mean.scale(1 / float64(len(ls)))
		for _, l := range ls {
			f.MomentumDrift = max(f.MomentumDrift, l.sub(mean).len())
		}
	}
	f.Gravity, f.Apex, f.ComError, f.MomentumDrift = r6(f.Gravity), r6(f.Apex), r6(f.ComError), r6(f.MomentumDrift)
	return f
}
