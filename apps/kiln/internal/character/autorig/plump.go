package autorig

import (
	"math"
	"strings"
)

const (
	// bellyFall is how far the body must narrow over its widest layer, as a share of its width there, for that layer to be the middle of a belly.
	bellyFall = 0.1
	// bellyRise is how far over where the feet join, as a share of the height, a belly's widest layer lies at least: a robe or a bell is widest at its hem.
	bellyRise = 0.1
	// bellyLegs is how high the crotch of a body without legs lies, as a share of the height of its belly's middle.
	bellyLegs = 1.0 / 3
	// feetJoin is how high, as a share of the height, the feet of a body without legs join at most.
	feetJoin = 0.12
	// stubLow and stubHigh are between which heights, as shares of that of the belly's middle, a foot hands the skin over it to the trunk, and stubSeam how far from the middle, as a share of half the belly's width, one foot hands it to the other.
	stubLow, stubHigh = 0.25, 0.75
	stubSeam          = 0.2
	// rumpFrom and rumpTo are between which distances behind the belly's middle, as shares of how far its back is, the feet let go of the rump, whose lifting would shear the root of a tail, which stays with the trunk.
	rumpFrom, rumpTo = 0.55, 1.3
)

// stubs is the lower part of a body without legs, in metres: the ground, how high over it the feet join and the belly is widest, half its width there, the middle between the feet, where its centre lies front to back and how far behind that its back does.
type stubs struct{ ground, join, belly, half, middle, depth, back float64 }

// bind shares the lower part of a body without legs between its feet and its trunk by place alone. Its thighs and shins are shorter than they are thick, so skin bound to them by nearness folds over and tears with every step; carried whole by the feet, and let go of gradually up to the belly, it squashes and stretches as a stuffed toy does. What it wears there moves with it, since it goes by the same places. Arms, and what pinned says a hand holds, keep their weights.
func (s *stubs) bind(m Mesh, bones []Bone, pinned []int, infl []Influence) {
	foot := [2]uint16{}
	hips := uint16(0)
	leg, arm := make([]bool, len(bones)), make([]bool, len(bones))
	for i, b := range bones {
		switch b.Name {
		case "LeftFoot":
			foot[0] = uint16(i)
		case "RightFoot":
			foot[1] = uint16(i)
		case "Hips":
			hips = uint16(i)
		}
		leg[i] = strings.Contains(b.Name, "Leg") || strings.Contains(b.Name, "Foot") || strings.Contains(b.Name, "Toe")
		arm[i] = !leg[i] && LimbBone(b.Name)
	}
	for v, in := range infl {
		if pinned != nil && pinned[v] >= 0 {
			continue
		}
		p := m.Positions[v]
		y := (p[1] - s.ground) / s.belly
		free, other := 0.0, 0.0
		rest := weights{}
		for k, x := range in.Weights {
			switch b := in.Joints[k]; {
			case x <= 0 || int(b) < len(leg) && leg[b]:
			default:
				rest[b] += float64(x)
				other += float64(x)
				if arm[b] {
					free += float64(x)
				}
			}
		}
		down := (1 - smoothstep(stubLow, stubHigh, y)) * (1 - math.Min(free, 1))
		down *= 1 - smoothstep(rumpFrom, rumpTo, (s.depth-p[2])/s.back)
		if down == 0 && other > 1-1e-6 {
			continue
		}
		if other == 0 {
			rest[hips], other = 1, 1
		}
		w := weights{}
		for b, x := range rest {
			w[b] += x / other * (1 - down)
		}
		// Feet that stand apart have no seam between them.
		seam := stubSeam * s.half
		if s.join > 0 {
			seam *= max(smoothstep(0, s.join, p[1]-s.ground), 1e-3)
		}
		left := smoothstep(-seam, seam, p[0]-s.middle)
		w[foot[0]] += down * left
		w[foot[1]] += down * (1 - left)
		infl[v] = w.influence()
	}
}

// plump finds the crotch of a body that stands on its feet without legs, as a stuffed animal or a round mascot does: from the bottom up it widens into a belly at least as wide as its middle is high, where trousers and the hips over them are far higher than wide and a robe is widest at its hem. Such a body's legs are short stubs between its feet and the belly, and legs as long as another figure's would swing half the trunk.
func (f *fitter) plump() (crotch int, ok bool) {
	set := f.layerComps[f.j0]
	top := f.j0 + f.frac(0.55)
	join, widest, width, belly := -1, 0, 0, 0
	for j := f.j0; j <= top && j < len(f.layerComps); j++ {
		if j > f.j0 {
			set = f.overlapping(j, j-1, set)
		}
		if len(set) == 0 {
			return 0, false
		}
		// The trunk is one solid across the middle; what hangs or stands beside it does not count.
		w, at := 0, 0
		for _, c := range set {
			if s := f.comps[c]; float64(s.minI) < f.xb && float64(s.maxI) > f.xb && s.maxI-s.minI+1 > w {
				w, at = s.maxI-s.minI+1, c
			}
		}
		if w == 0 {
			join, widest, width = -1, 0, 0
			continue
		}
		if join < 0 {
			join = j
		}
		if w > width {
			widest, width, belly = j, w, at
		}
		if float64(w) < (1-bellyFall)*float64(width) {
			if widest-join < f.frac(bellyRise) && j-join < f.frac(bellyRise) {
				// Broad feet are wider than the underside of the belly on them, which starts over them.
				widest, width, belly = j, w, at
				continue
			}
			high := widest - f.j0 + 1
			if join-f.j0 >= f.frac(feetJoin) || widest-join < f.frac(bellyRise) || width < high {
				return 0, false
			}
			f.stubs = &stubs{ground: f.y(float64(f.j0) - 0.5), join: float64(join-f.j0) * f.g.h, belly: float64(high) * f.g.h, half: float64(width) * f.g.h / 2, middle: f.x(f.xb), back: f.z(float64(f.comps[belly].sumK)/float64(f.comps[belly].area)) - f.z(float64(f.comps[belly].minK)-0.5), depth: f.z(float64(f.comps[belly].sumK) / float64(f.comps[belly].area))}
			return max(join+1, f.j0+int(bellyLegs*float64(high))), true
		}
	}
	return 0, false
}
