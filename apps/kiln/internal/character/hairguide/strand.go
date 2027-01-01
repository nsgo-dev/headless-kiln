package hairguide

import (
	"math"
	"slices"
)

// Frame is where something is and how it is turned.
type Frame struct {
	Pos Vec
	Rot Quat
}

func (f Frame) point(p Vec) Vec { return f.Pos.add(f.Rot.rotate(p)) }

func (f Frame) local(p Vec) Vec { return f.Rot.inv().rotate(p.sub(f.Pos)) }

// Strand is a chain of joints that hangs off the head, as Simulate moves it.
type Strand struct {
	// Rest are the places of its joints at rest, the root first.
	Rest []Vec
	// Thick is how far the hair it carries reaches from each joint toward the body.
	Thick []float64
	// Beside are the strands it holds together with.
	Beside []int
	// Face is how near the face it hangs, 0 to 1: a lock beside the cheek is held stiffer.
	Face float64
}

// Collider is a part of the body strands stay out of: a capsule, or a ball where A is B, as it lies at rest.
type Collider struct {
	A, B   Vec
	Radius float64
	// Head marks the skull and the neck, which the root of a strand lies in.
	Head bool
	// Limb marks an arm, which lifts hair it reaches under by its own thickness only.
	Limb bool
}

// Motion is what the body does, at each of Times.
type Motion struct {
	Times []float64
	Head  []Frame
	// Ends are the two ends of every collider at each time.
	Ends [][][2]Vec
	// Loop says the clip is a cycle, each round starting Travel on from the last.
	Loop   bool
	Travel Vec
	// Air is how the air moves, which is how the ground does where the figure stays on the spot and the clip's ground runs under it.
	Air Vec
	// Ground is the height hair comes to lie at.
	Ground float64
}

// Result is the strands' motion.
type Result struct {
	// Turns are, by time, strand and joint but the last, how far each joint turns from its orientation at rest, in the model's space.
	Turns [][][]Quat
	// Points are where the joints are.
	Points [][][]Vec
	Report
}

// Report is how well the strands move, in metres and seconds.
type Report struct {
	// Seam is how far a joint was from where it started at the end of a cycle, before that was spread over the cycle and the last key made the first.
	Seam float64 `json:"seam"`
	// Step is the farthest a joint moves about the head from one key to the next, which a seam must not pass.
	Step float64 `json:"step"`
	// Inside is how deep a strand lies in a collider at worst, 0 when none does.
	Inside float64 `json:"inside"`
	// Stretch is the largest change of a segment's length, as a share of it.
	Stretch float64 `json:"stretch"`
	// Warmup is the seconds simulated before the time that was kept.
	Warmup float64 `json:"warmup"`
}

// How hair moves, tuned on a figure of 1.6 m running, jumping and striking. Rates are in 1/s: held and heldTip are how fast a strand's root and tip would swing about the shape they have at rest, which the head carries, if nothing but that held them; bend how fast a segment swings about the one above; beside how fast neighbours swing about each other; calm and calmTip how fast the swing dies down; drag and dragTip how fast still air takes up the hair's speed, which is what streams it out behind a runner.
const (
	held, heldTip = 15.0, 2.2
	bend          = 9.0
	beside        = 5.0
	calm, calmTip = 9.0, 2.5
	drag, dragTip = 1.3, 1.9
	faceHeld      = 1.5
	// lean and leanTip are the most degrees the first and last segment turn from where the head carries them, and fastest the most a tip moves about the head, in m/s on a 1.6 m figure: an arm thrown up under the hair lifts it no farther.
	lean, leanTip = 35.0, 95.0
	fastest       = 2.6

	gravity = 9.81
	rate    = 240
	rounds  = 16
	settled = 1e-3
	before  = 1.5
)

// sim is a simulation under way.
type sim struct {
	strands []Strand
	cols    []Collider
	motion  Motion
	rest    Frame
	// per strand and joint, or segment for dir, size and limit
	local, dir, hold  [][]Vec
	size, limit       [][]float64
	shape, damp, wind [][]float64
	top               [][]float64
	// clear is how far each segment keeps from each collider's line.
	clear  [][][]float64
	pairs  [][2]int
	x, v   [][]Vec
	target [][]Vec
}

// pose is the body at one moment.
type pose struct {
	head Frame
	ends [][2]Vec
}

// Simulate moves strands, which hang off a head that is at rest at rest, over motion, on a figure scale times 1.6 m tall. Each strand keeps its length, holds the shape it has at rest when nothing moves, is pulled by gravity and the air, and stays out of cols; a cycle is played over until the strands come round the same way and then closed.
func Simulate(strands []Strand, rest Frame, cols []Collider, motion Motion, scale float64) *Result {
	s := newSim(strands, rest, cols, motion, scale)
	n := len(motion.Times)
	total := motion.Times[n-1] - motion.Times[0]
	was := s.at(0, 0, Vec{})
	for i := range s.x {
		for k := range s.x[i] {
			s.x[i][k] = was.head.point(s.local[i][k])
			if motion.Loop && total > 0 {
				s.v[i][k] = motion.Travel.scale(1 / total)
			}
		}
	}
	res := &Result{}
	if !motion.Loop || total <= 0 {
		for range int(before * rate) {
			s.step(was, was, 1.0/rate)
		}
		res.Warmup = before
	}
	var kept [][][]Vec
	for round := range rounds {
		off := motion.Travel.scale(float64(round))
		points := [][][]Vec{s.keep(off)}
		for k := 0; k+1 < n; k++ {
			dt := motion.Times[k+1] - motion.Times[k]
			subs := max(1, int(math.Round(dt*rate)))
			for q := 1; q <= subs; q++ {
				now := s.at(k, float64(q)/float64(subs), off)
				s.step(now, was, dt/float64(subs))
				was = now
			}
			points = append(points, s.keep(off))
		}
		done := kept != nil && farthest(kept, points) < settled*scale
		kept = points
		if !motion.Loop || total <= 0 || done {
			break
		}
		res.Warmup = float64(round+1) * total
	}
	s.finish(kept, res)
	return res
}

func newSim(strands []Strand, rest Frame, cols []Collider, motion Motion, scale float64) *sim {
	s := &sim{strands: strands, cols: cols, motion: motion, rest: rest}
	for i, st := range strands {
		n := len(st.Rest)
		segs := n - 1
		local, dir, hold := make([]Vec, n), make([]Vec, segs), make([]Vec, n)
		size, limit := make([]float64, segs), make([]float64, segs)
		shape, damp, wind, top := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
		for k, p := range st.Rest {
			local[k] = rest.local(p)
			u := float64(k) / float64(segs)
			down := max(0, float64(k-1)) / float64(max(segs-1, 1))
			shape[k] = held * math.Pow(heldTip/held, down) * (1 + st.Face*(faceHeld-1))
			damp[k], wind[k], top[k] = calm+(calmTip-calm)*u, drag+(dragTip-drag)*u, fastest*scale*(0.3+0.7*u)
			if k < segs {
				d := st.Rest[k+1].sub(p)
				dir[k], size[k] = d.dir(), d.len()
				limit[k] = (lean + (leanTip-lean)*float64(k)/float64(max(segs-1, 1))) * math.Pi / 180
			}
		}
		// What holds each joint where it is at rest against its own weight and that of the hair below, the strand's own pull taken off.
		var pull Vec
		for k := segs; k > 0; k-- {
			f := Vec{0, -gravity, 0}.add(pull)
			pull = dir[k-1].scale(max(0, f.dot(dir[k-1])))
			hold[k] = pull.sub(f)
		}
		clear := make([][]float64, segs)
		for k := range segs {
			for _, c := range cols {
				v, _ := apart(st.Rest[k], st.Rest[k+1], c.A, c.B)
				thick := 0.0
				if !c.Limb && len(st.Thick) == n {
					thick = (st.Thick[k] + st.Thick[k+1]) / 2
				}
				r := min(c.Radius+thick, v.len())
				switch {
				case k > 0:
					r = max(r, c.Radius)
				case c.Head:
					r = 0
				}
				clear[k] = append(clear[k], r)
			}
		}
		for _, j := range st.Beside {
			if j > i {
				s.pairs = append(s.pairs, [2]int{i, j})
			}
		}
		s.local, s.dir, s.hold = append(s.local, local), append(s.dir, dir), append(s.hold, hold)
		s.size, s.limit = append(s.size, size), append(s.limit, limit)
		s.shape, s.damp, s.wind, s.top = append(s.shape, shape), append(s.damp, damp), append(s.wind, wind), append(s.top, top)
		s.clear = append(s.clear, clear)
		s.x, s.v, s.target = append(s.x, make([]Vec, n)), append(s.v, make([]Vec, n)), append(s.target, make([]Vec, n))
	}
	return s
}

// at is the body f of the way from key k to the next, off from where the clip has it, on a curve through the keys so that its speed does not jump at them.
func (s *sim) at(k int, f float64, off Vec) pose {
	n := len(s.motion.Times)
	type key struct {
		i   int
		off Vec
	}
	var keys [4]key
	for q := range keys {
		i, o := k+q-1, off
		if s.motion.Loop && n > 1 {
			if i < 0 {
				i, o = i+n-1, o.sub(s.motion.Travel)
			} else if i > n-1 {
				i, o = i-(n-1), o.add(s.motion.Travel)
			}
		}
		keys[q] = key{min(max(i, 0), n-1), o}
	}
	f2 := float64(f * f)
	f3 := float64(f2 * f)
	w := [4]float64{float64(-0.5*f) + f2 - float64(0.5*f3), 1 - float64(2.5*f2) + float64(1.5*f3), float64(0.5*f) + float64(2*f2) - float64(1.5*f3), float64(0.5*f3) - float64(0.5*f2)}
	p := pose{ends: make([][2]Vec, len(s.cols))}
	near := s.motion.Head[keys[1].i].Rot
	var q Quat
	for c, ky := range keys {
		h := s.motion.Head[ky.i]
		p.head.Pos = p.head.Pos.plus(h.Pos.add(ky.off), w[c])
		sign := w[c]
		if float64(h.Rot[0]*near[0])+float64(h.Rot[1]*near[1])+float64(h.Rot[2]*near[2])+float64(h.Rot[3]*near[3]) < 0 {
			sign = -sign
		}
		for a := range q {
			q[a] += float64(sign * h.Rot[a])
		}
		for i, e := range s.motion.Ends[ky.i] {
			p.ends[i][0] = p.ends[i][0].plus(e[0].add(ky.off), w[c])
			p.ends[i][1] = p.ends[i][1].plus(e[1].add(ky.off), w[c])
		}
	}
	p.head.Rot = q.norm()
	return p
}

// keep copies where the joints are, less off.
func (s *sim) keep(off Vec) [][]Vec {
	out := make([][]Vec, len(s.x))
	for i, ps := range s.x {
		out[i] = make([]Vec, len(ps))
		for k, p := range ps {
			out[i][k] = p.sub(off)
		}
	}
	return out
}

func farthest(a, b [][][]Vec) float64 {
	d := 0.0
	for t := range a {
		for i := range a[t] {
			for k := range a[t][i] {
				d = max(d, a[t][i][k].sub(b[t][i][k]).len())
			}
		}
	}
	return d
}

// turns are how far the segments of strand i, its joints at x, are turned from rest: each the least it can beside the one above, the first beside the head, which is turned head.
func (s *sim) turns(i int, x []Vec, head Quat) []Quat {
	out := make([]Quat, len(s.dir[i]))
	q := head
	for k := range out {
		q = between(q.rotate(s.dir[i][k]), x[k+1].sub(x[k]).dir()).mul(q).norm()
		out[k] = q
	}
	return out
}

// step moves the strands on by h seconds, in which the body goes from was to now.
func (s *sim) step(now, was pose, h float64) {
	head := now.head.Rot.mul(s.rest.Rot.inv()).norm()
	forces := make([][]Vec, len(s.x))
	for i, xs := range s.x {
		f := make([]Vec, len(xs))
		q := head
		for k, x := range xs {
			t := now.head.point(s.local[i][k])
			s.target[i][k] = t
			go1 := t.sub(was.head.point(s.local[i][k])).scale(1 / h)
			a := f[k].add(Vec{0, -gravity, 0}).add(head.rotate(s.hold[i][k]))
			a = a.plus(t.sub(x), float64(s.shape[i][k]*s.shape[i][k]))
			a = a.plus(s.v[i][k].sub(go1), -s.damp[i][k]).plus(s.v[i][k].sub(s.motion.Air), -s.wind[i][k])
			f[k] = a
			if k+1 < len(xs) {
				bent := x.plus(q.rotate(s.dir[i][k]), s.size[i][k]).sub(xs[k+1]).scale(bend * bend)
				f[k+1] = f[k+1].add(bent)
				if k > 0 {
					f[k] = f[k].plus(bent, -0.5)
				}
				q = between(q.rotate(s.dir[i][k]), xs[k+1].sub(x).dir()).mul(q).norm()
			}
		}
		forces[i] = f
	}
	for _, p := range s.pairs {
		i, j := p[0], p[1]
		for k := range min(len(s.x[i]), len(s.x[j])) {
			d := s.x[j][k].sub(s.x[i][k]).sub(s.target[j][k].sub(s.target[i][k])).scale(beside * beside)
			forces[i][k], forces[j][k] = forces[i][k].add(d), forces[j][k].sub(d)
		}
	}
	for i, xs := range s.x {
		next := make([]Vec, len(xs))
		next[0] = s.target[i][0]
		for k := 1; k < len(xs); k++ {
			next[k] = xs[k].plus(s.slow(i, k, s.v[i][k].plus(forces[i][k], h), was, h), h)
		}
		for range 3 {
			s.taut(i, next)
			s.lean(i, next, head)
			s.push(i, next, now)
		}
		s.lay(i, next, now, 2)
		for k := range next {
			s.v[i][k] = s.slow(i, k, next[k].sub(xs[k]).scale(1/h), was, h)
		}
		s.x[i] = next
	}
}

// taut gives the segments of strand i at x their lengths back all at once, as the pulls along them do that hold each other in balance, so a strand that hangs still hangs where it is at rest.
func (s *sim) taut(i int, x []Vec) {
	n := len(x) - 1
	dir, off, up := make([]Vec, n), make([]float64, n), make([]float64, n)
	for k := range n {
		d := x[k+1].sub(x[k])
		dir[k], off[k] = d.dir(), d.len()-s.size[i][k]
	}
	// Each pull moves both its ends but the root, so the equations tie every pull to the ones beside it.
	for k := range n {
		own := 2.0
		if k == 0 {
			own = 1
		} else {
			c := -dir[k-1].dot(dir[k])
			own -= float64(c * up[k-1])
			off[k] -= float64(c * off[k-1])
		}
		own = max(own, 0.05)
		off[k] /= own
		if k+1 < n {
			up[k] = -dir[k].dot(dir[k+1]) / own
		}
	}
	for k := n - 2; k >= 0; k-- {
		off[k] -= float64(up[k] * off[k+1])
	}
	for k := range n {
		x[k+1] = x[k+1].plus(dir[k], -off[k])
		if k > 0 {
			x[k] = x[k].plus(dir[k], off[k])
		}
	}
}

// slow holds the speed v of joint k of strand i about the head to what it may reach.
func (s *sim) slow(i, k int, v Vec, was pose, h float64) Vec {
	carried := s.target[i][k].sub(was.head.point(s.local[i][k])).scale(1 / h)
	about := v.sub(carried)
	if l := about.len(); l > s.top[i][k] {
		return carried.plus(about, s.top[i][k]/l)
	}
	return v
}

// lean turns back every segment that leans farther from where the head carries it than it may, and what hangs from it along.
func (s *sim) lean(i int, x []Vec, head Quat) {
	for k := 0; k+1 < len(x); k++ {
		r, d := head.rotate(s.dir[i][k]), x[k+1].sub(x[k]).dir()
		c, most := r.dot(d), math.Cos(s.limit[i][k])
		if c >= most {
			continue
		}
		side := d.plus(r, -c).dir()
		move := r.scale(most).plus(side, math.Sin(s.limit[i][k])).sub(d).scale(s.size[i][k])
		for j := k + 1; j < len(x); j++ {
			x[j] = x[j].add(move)
		}
	}
}

// worst is the collider segment k of strand i, from a to b, lies deepest in: the way out, how deep it lies and how far along it that is.
func (s *sim) worst(i, k int, a, b Vec, p pose) (Vec, float64, float64) {
	var out Vec
	deep, where := 0.0, 0.0
	mid, half := a.add(b).scale(0.5), s.size[i][k]
	for c, e := range p.ends {
		r := s.clear[i][k][c]
		if r == 0 {
			continue
		}
		// Too far off to touch, by the balls round both.
		if far := e[0].add(e[1]).scale(0.5).sub(mid); far.len() > r+half+e[1].sub(e[0]).len()/2 {
			continue
		}
		v, t := apart(a, b, e[0], e[1])
		if l := v.len(); r-l > deep {
			out, deep, where = v.scale(1/max(l, 1e-9)), r-l, t
		}
	}
	return out, deep, where
}

// push moves the joints of strand i at x out of the body.
func (s *sim) push(i int, x []Vec, p pose) {
	for k := 0; k+1 < len(x); k++ {
		out, deep, t := s.worst(i, k, x[k], x[k+1], p)
		if deep <= 0 {
			continue
		}
		a, b := 1-t, t
		if k == 0 {
			a = 0
		}
		w := max(float64(a*a)+float64(b*b), 0.1)
		x[k], x[k+1] = x[k].plus(out, deep*a/w), x[k+1].plus(out, deep*b/w)
	}
}

// lay gives every segment of strand i at x its length, from the root down, turning each out of the body in up to tries tries.
func (s *sim) lay(i int, x []Vec, p pose, tries int) {
	for k := 0; k+1 < len(x); k++ {
		size := s.size[i][k]
		set := func(q Vec) { x[k+1] = x[k].plus(q.sub(x[k]).dir(), size) }
		set(x[k+1])
		for range tries {
			out, deep, t := s.worst(i, k, x[k], x[k+1], p)
			if deep <= 1e-6 {
				break
			}
			set(x[k+1].plus(out, deep/max(t, 0.3)))
		}
		thick := 0.0
		if len(s.strands[i].Thick) == len(x) {
			thick = s.strands[i].Thick[k+1]
		}
		if low := s.motion.Ground + thick; x[k+1][1] < low {
			// It lies down on the ground, or hangs over its edge where its root is too high for the ground to matter.
			if drop := low - x[k][1]; math.Abs(drop) < size {
				flat := Vec{x[k+1][0] - x[k][0], 0, x[k+1][2] - x[k][2]}
				if flat.len() > 1e-9 {
					x[k+1] = x[k].add(Vec{0, drop, 0}).plus(flat.dir(), math.Sqrt(float64(size*size)-float64(drop*drop)))
				}
			}
		}
	}
}

// finish closes the cycle of the points kept, lays every strand out of the body at every key once more and measures the result.
func (s *sim) finish(points [][][]Vec, res *Result) {
	n := len(points)
	about := make([][][]Vec, n)
	for t := range points {
		about[t] = make([][]Vec, len(points[t]))
		for i, ps := range points[t] {
			for _, p := range ps {
				about[t][i] = append(about[t][i], s.motion.Head[t].local(p))
			}
		}
	}
	if s.motion.Loop && n > 1 {
		for i := range about[0] {
			for k := range about[0][i] {
				d := about[0][i][k].sub(about[n-1][i][k])
				res.Seam = max(res.Seam, d.len())
				for t := range about {
					about[t][i][k] = about[t][i][k].plus(d, float64(t)/float64(n-1))
				}
			}
		}
	}
	for t := range about {
		p := s.at(t, 0, Vec{})
		head := p.head.Rot.mul(s.rest.Rot.inv()).norm()
		var xs [][]Vec
		var turns [][]Quat
		for i := range about[t] {
			x := make([]Vec, len(about[t][i]))
			for k, q := range about[t][i] {
				x[k] = p.head.point(q)
			}
			s.lay(i, x, p, 40)
			xs, turns = append(xs, x), append(turns, s.turns(i, x, head))
			for k := 0; k+1 < len(x); k++ {
				res.Stretch = max(res.Stretch, math.Abs(x[k+1].sub(x[k]).len()/s.size[i][k]-1))
				for c, e := range p.ends {
					if k == 0 && s.cols[c].Head {
						continue
					}
					v, _ := apart(x[k], x[k+1], e[0], e[1])
					res.Inside = max(res.Inside, s.cols[c].Radius-v.len())
				}
			}
		}
		if t == n-1 && s.motion.Loop && n > 1 {
			// The same pose but for where the figure is, and so the same hair.
			turns = nil
			for _, ts := range res.Turns[0] {
				turns = append(turns, slices.Clone(ts))
			}
		}
		res.Points, res.Turns = append(res.Points, xs), append(res.Turns, turns)
	}
	for t := 1; t < n; t++ {
		for i := range res.Points[t] {
			for k, p := range res.Points[t][i] {
				res.Step = max(res.Step, s.motion.Head[t].local(p).sub(s.motion.Head[t-1].local(res.Points[t-1][i][k])).len())
			}
		}
	}
}
