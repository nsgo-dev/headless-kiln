package sewing

import "math"

// dist is a distance constraint between two particles.
type dist struct {
	a, b       int
	rest, k    float64
	stretchOne bool // an edge of the cloth, which the stretch measure reads
}

// sim is the cloth's particles and constraints. Particles start one per mesh vertex; welding a seam makes its vertices share the particle of the lowest index, and node maps every vertex to its particle.
type sim struct {
	x, v   []v3
	mass   []float64
	w      []float64 // inverse mass, zero for pinned and merged-away particles
	active []bool
	node   []int
	cons   []dist
	seams  [][2]int
	gap0   []float64
	pins   []int
	coll   *collider
	// thickness is the clearance kept from the body, in metres.
	thickness float64
	friction  []float64
	// the skip cache: where each particle last asked the body, and its distance then
	qPos  []v3
	qDist []float64
}

func newSim(n int, coll *collider, thickness float64) *sim {
	s := &sim{x: make([]v3, n), v: make([]v3, n), mass: make([]float64, n), w: make([]float64, n), active: make([]bool, n), node: make([]int, n), coll: coll, thickness: thickness, friction: make([]float64, n), qPos: make([]v3, n), qDist: make([]float64, n)}
	for i := range n {
		s.node[i], s.active[i], s.qDist[i] = i, true, math.Inf(-1)
	}
	return s
}

func (s *sim) project(c *dist, rest, k float64) {
	wa, wb := s.w[c.a], s.w[c.b]
	if wa+wb == 0 {
		return
	}
	d := sub3(s.x[c.b], s.x[c.a])
	l := len3(d)
	if l < 1e-12 {
		return
	}
	corr := scale3(d, k*(l-rest)/(l*(wa+wb)))
	s.x[c.a] = add3(s.x[c.a], scale3(corr, wa))
	s.x[c.b] = sub3(s.x[c.b], scale3(corr, wb))
}

// maxStrain is the most a cloth edge stretches past its pattern length once the seams weld: past it, strain limiting (Provot 1995) pulls the edge back in full, as woven cloth all but stops stretching there.
const maxStrain = 1.1

// strainRounds is how many times each substep alternates strain limiting and collision once the seams weld.
const strainRounds = 8

// limitStrain pulls every cloth edge longer than maxStrain times its rest length back to that length, in two sweeps.
func (s *sim) limitStrain() {
	for range 2 {
		for ci := range s.cons {
			c := &s.cons[ci]
			if !c.stretchOne {
				continue
			}
			if l := len3(sub3(s.x[c.b], s.x[c.a])); l > maxStrain*c.rest {
				s.project(c, maxStrain*c.rest, 1)
			}
		}
	}
}

// collide pushes every particle that came closer to the body than the thickness back out to it, with Coulomb friction against its motion since start: motion along the surface smaller than friction times the push is stopped, larger motion slowed by that much.
func (s *sim) collide(start []v3) {
	for i := range s.x {
		if !s.active[i] || s.w[i] == 0 {
			continue
		}
		p := s.x[i]
		if s.qDist[i] > s.thickness && len3(sub3(p, s.qPos[i])) < s.qDist[i]-s.thickness {
			continue
		}
		sd, q, n := s.coll.query(p)
		s.qPos[i], s.qDist[i] = p, sd
		if sd >= s.thickness {
			continue
		}
		np := add3(q, scale3(n, s.thickness))
		push := len3(sub3(np, p))
		move := sub3(np, start[i])
		mt := sub3(move, scale3(n, dot3(move, n)))
		if l := len3(mt); l > 0 {
			if mu := s.friction[i] * push; l <= mu {
				np = sub3(np, mt)
			} else {
				np = sub3(np, scale3(mt, mu/l))
			}
		}
		s.x[i] = np
		s.qPos[i], s.qDist[i] = np, s.thickness
	}
}

// weld merges every seam's paired particles into one, at their mean, and returns the widest gap they closed. Constraints between merged particles are dropped.
func (s *sim) weld() float64 {
	parent := make([]int, len(s.x))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	gap := 0.0
	for _, p := range s.seams {
		gap = max(gap, len3(sub3(s.x[p[0]], s.x[p[1]])))
		a, b := find(p[0]), find(p[1])
		if a != b {
			parent[max(a, b)] = min(a, b)
		}
	}
	sum := make([]v3, len(s.x))
	vel := make([]v3, len(s.x))
	cnt := make([]int, len(s.x))
	mass := make([]float64, len(s.x))
	for i := range s.x {
		r := find(i)
		sum[r] = add3(sum[r], s.x[i])
		vel[r] = add3(vel[r], s.v[i])
		cnt[r]++
		mass[r] += s.mass[i]
	}
	for i := range s.x {
		r := find(i)
		s.node[i] = r
		if r != i {
			s.active[i], s.w[i] = false, 0
			continue
		}
		s.x[i] = scale3(sum[i], 1/float64(cnt[i]))
		s.v[i] = scale3(vel[i], 1/float64(cnt[i]))
		s.mass[i] = mass[i]
		s.w[i] = 1 / mass[i]
		s.qDist[i] = math.Inf(-1)
	}
	for i := range s.x {
		if r := s.node[i]; r != i {
			s.x[i] = s.x[r]
		}
	}
	kept := s.cons[:0]
	for _, c := range s.cons {
		c.a, c.b = s.node[c.a], s.node[c.b]
		if c.a != c.b {
			kept = append(kept, c)
		}
	}
	s.cons = kept
	for _, p := range s.pins {
		s.w[s.node[p]] = 0
	}
	return gap
}

// stepOptions are one drape's solver settings.
type stepOptions struct {
	dt                   float64
	substeps, iterations int
	sewSteps, maxSteps   int
	gravity              float64
}

// run drapes the cloth: the seams close over the first sewSteps steps without gravity, then weld, and the garment falls onto the body under gravity until no particle moves more than stillTol in a step for stillSteps steps running, or maxSteps. It returns the steps run, whether the cloth came to rest, and the widest seam gap welding closed.
func (s *sim) run(o stepOptions) (int, bool, float64) {
	const (
		stillTol   = 2e-5
		stillSteps = 10
		minSettle  = 30
	)
	h := o.dt / float64(o.substeps)
	start := make([]v3, len(s.x))
	stepStart := make([]v3, len(s.x))
	welded := o.sewSteps <= 0 || len(s.seams) == 0
	sewGap := 0.0
	if welded {
		sewGap = s.weld()
	}
	still, step := 0, 0
	for step = 0; step < o.maxSteps; step++ {
		if !welded && step >= o.sewSteps {
			sewGap = s.weld()
			welded = true
		}
		g, damp := 0.0, 0.2
		if welded {
			g, damp = o.gravity, 0.02
		}
		keep := math.Pow(1-damp, 1/float64(o.substeps))
		copy(stepStart, s.x)
		// the seams' rest length shrinks from the gap they start at to nothing by 70% of the sewing steps
		closing := max(0, 1-float64(step+1)/(0.7*float64(max(o.sewSteps, 1))))
		for range o.substeps {
			for i := range s.x {
				start[i] = s.x[i]
				if s.w[i] == 0 {
					continue
				}
				s.v[i][1] -= g * h
				s.x[i] = add3(s.x[i], scale3(s.v[i], h))
			}
			for range o.iterations {
				for ci := range s.cons {
					c := &s.cons[ci]
					s.project(c, c.rest, c.k)
				}
				if !welded {
					for si, p := range s.seams {
						c := dist{a: p[0], b: p[1]}
						s.project(&c, s.gap0[si]*closing, 0.5)
					}
				}
			}
			if welded {
				// Strain limiting and collision alternate until they agree, so the body cannot leave the cloth overstretched where it hangs from it.
				for range strainRounds {
					s.limitStrain()
					s.collide(start)
				}
			} else {
				s.collide(start)
			}
			for i := range s.x {
				if s.w[i] == 0 {
					s.v[i] = v3{}
					continue
				}
				s.v[i] = scale3(sub3(s.x[i], start[i]), keep/h)
			}
		}
		if !welded {
			continue
		}
		moved := 0.0
		for i := range s.x {
			if s.active[i] {
				moved = max(moved, len3(sub3(s.x[i], stepStart[i])))
			}
		}
		if moved < stillTol {
			still++
		} else {
			still = 0
		}
		if still >= stillSteps && step >= o.sewSteps+minSettle {
			return step + 1, true, sewGap
		}
	}
	if !welded {
		sewGap = s.weld()
	}
	return step, false, sewGap
}
