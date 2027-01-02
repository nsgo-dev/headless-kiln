package scenesculpt

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// billow is a fan of skin held by ribs that leave one point, as a bat's or a dragon's wing is by its fingers, an umbrella by its stretchers or a junk's sail by its battens. The skin hangs between each rib and the next: not at all on a rib, most halfway between two, and the more the farther from the point they leave, as far as their tips.
type billow struct {
	hub     [3]float64
	x, y, z [3]float64 // the frame's axes
	ribs    []billowRib
	steep   float64 // the steepest the skin runs for an amplitude of 1 m, at the most
	// fold is the axis of the document's mirror plane, -1 for none: the fan is drawn on one side of it, and hangs on the other as its reflection.
	fold int
	side float64
}

// billowRib is a rib as the way it points at each distance from the hub, in the fan's plane.
type billowRib struct {
	r, way []float64
}

func (b billowRib) at(r float64) float64 {
	for i := 1; i < len(b.r); i++ {
		if r < b.r[i] {
			t := max(0, (r-b.r[i-1])/(b.r[i]-b.r[i-1]))
			return b.way[i-1] + t*(b.way[i]-b.way[i-1])
		}
	}
	return b.way[len(b.way)-1]
}

func (b billowRib) tip() float64 { return b.r[len(b.r)-1] }

// billowRibs turns the ribs drawn from the hub into ways that turn on from one to the next, never jumping by a whole turn.
func billowRibs(hub [3]float64, ribs [][][2]float64) []billowRib {
	out := make([]billowRib, 0, len(ribs))
	last := 0.0
	for i, rib := range ribs {
		var b billowRib
		for j, p := range rib {
			x, y := p[0]-hub[0], p[1]-hub[1]
			way := math.Atan2(y, x)
			if i > 0 || j > 0 {
				way = last + math.Remainder(way-last, 2*math.Pi)
			}
			last = way
			b.r, b.way = append(b.r, math.Hypot(x, y)), append(b.way, way)
		}
		out = append(out, b)
		last = b.way[0]
	}
	return out
}

func newBillow(d *SculptDeform, frame *RepeatXform, mirror int) *billow {
	b := &billow{x: [3]float64{1, 0, 0}, y: [3]float64{0, 1, 0}, z: [3]float64{0, 0, 1}, fold: -1}
	size := 1.0
	if d.Pos != nil {
		b.hub = *d.Pos
	}
	b.ribs = billowRibs(b.hub, d.Ribs)
	if frame != nil {
		b.hub, size = frame.Point(b.hub), frame.S
		b.x, b.y, b.z = frame.Dir(b.x), frame.Dir(b.y), frame.Dir(b.z)
	}
	for i := range b.ribs {
		for k := range b.ribs[i].r {
			b.ribs[i].r[k] *= size
		}
	}
	if mirror >= 0 && math.Abs(b.hub[mirror]) > 1e-6 {
		b.fold, b.side = mirror, math.Copysign(1, b.hub[mirror])
	}
	for i := 1; i < len(b.ribs); i++ {
		p, q := b.ribs[i-1], b.ribs[i]
		// At a distance r the sag grows by 1/tip outwards and by 4/gap a radian round the hub, a little more where the tips stand at unlike distances, and a rib that bends carries its own turn outwards with it.
		gap, bend := math.Inf(1), 0.0
		for _, c := range []billowRib{p, q} {
			for k, r := range c.r {
				gap = min(gap, math.Abs(q.at(r)-p.at(r)))
				if k > 0 {
					bend = max(bend, r*math.Abs(c.way[k]-c.way[k-1])/(r-c.r[k-1]))
				}
			}
		}
		tip := min(p.tip(), q.tip())
		round := (4 + math.Abs(p.tip()-q.tip())/tip) / gap
		b.steep = max(b.steep, math.Hypot(1+round*bend, round)/tip)
	}
	return b
}

// shift moves p along the fan's z by what the skin hangs there, amp at the most. It reads only where p stands in the fan's plane, so the shift by -amp undoes it exactly.
func (b *billow) shift(p [3]float64, amp float64) [3]float64 {
	q := p
	if b.fold >= 0 {
		q[b.fold] = b.side * math.Abs(p[b.fold])
	}
	h := amp * b.sag(q)
	if h == 0 {
		return p
	}
	for c := range p {
		if c == b.fold && p[c]*b.side < 0 {
			p[c] -= h * b.z[c]
		} else {
			p[c] += h * b.z[c]
		}
	}
	return p
}

// sag is how far the skin hangs at p, 1 at the most.
func (b *billow) sag(p [3]float64) float64 {
	d := [3]float64{p[0] - b.hub[0], p[1] - b.hub[1], p[2] - b.hub[2]}
	u := d[0]*b.x[0] + d[1]*b.x[1] + d[2]*b.x[2]
	v := d[0]*b.y[0] + d[1]*b.y[1] + d[2]*b.y[2]
	r := math.Hypot(u, v)
	if r == 0 {
		return 0
	}
	way := math.Atan2(v, u)
	from := b.ribs[0].at(r)
	for i := 1; i < len(b.ribs); i++ {
		to := b.ribs[i].at(r)
		// The place's way counted from the middle of the gap is the one within half a turn of it.
		mid := (from + to) / 2
		t := (mid + math.Remainder(way-mid, 2*math.Pi) - from) / (to - from)
		if t > 0 && t < 1 {
			tip := b.ribs[i-1].tip() + t*(b.ribs[i].tip()-b.ribs[i-1].tip())
			return min(r/tip, 1) * 4 * t * (1 - t)
		}
		from = to
	}
	return 0
}

// ValidateBillow checks a billow's fan: each rib leads away from the hub, and each turns one way from the one before, by less than half a turn, all along.
func ValidateBillow(d *SculptDeform, field func(string) string) error {
	hub := [3]float64{}
	if d.Pos != nil {
		hub = *d.Pos
	}
	for i, v := range hub {
		if err := CheckFinite(loaderr.Join(field("pos"), i), v); err != nil {
			return err
		}
	}
	if len(d.Ribs) < 2 {
		return SculptFieldErr(field("ribs"), "billow needs at least 2 ribs, got %d", len(d.Ribs))
	}
	for i, rib := range d.Ribs {
		at := loaderr.Join(field("ribs"), i)
		if len(rib) == 0 {
			return SculptFieldErr(at, "a rib needs at least its tip [x, y]")
		}
		r := 0.0
		for j, p := range rib {
			for c := range p {
				if err := CheckFinite(loaderr.Join(at, j), p[c]); err != nil {
					return err
				}
			}
			far := math.Hypot(p[0]-hub[0], p[1]-hub[1])
			if far < r+1e-6 {
				return SculptFieldErr(loaderr.Join(at, j), "each point of a rib must be farther from pos than the one before")
			}
			r = far
		}
	}
	ribs := billowRibs(hub, d.Ribs)
	way := 0.0
	for i := 1; i < len(ribs); i++ {
		for _, c := range []billowRib{ribs[i-1], ribs[i]} {
			for _, r := range c.r {
				turn := ribs[i].at(r) - ribs[i-1].at(r)
				if math.Abs(turn) < 1e-3 || math.Abs(turn) > math.Pi || turn*way < 0 {
					return SculptFieldErr(loaderr.Join(field("ribs"), i), "ribs must go round pos one way without crossing, each less than half a turn from the one before")
				}
				way = turn
			}
		}
	}
	return nil
}
