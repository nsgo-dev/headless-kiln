package animbvh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// A plant stores the correction to the nominal stride and the clearance profile to the next plant of the same foot.
type stairPlant struct {
	offset, height           float64
	peak, riseEnd, fallStart float64
}

// The first entry is the right foot already supporting the body when the left strikes. A run ends with that foot swinging toward one more landing.
func (g *gaitPose) planStairs(cycles int) error {
	p := g.p
	n := 2*cycles + 2
	if p.Duty < .5 {
		n++
	}
	g.stairs = make([]stairPlant, n)
	for j := range g.stairs {
		l := g.legs[1-j%2]
		z := float64(l.Ankle.Z) + float64(j-1)*p.Stride/2 + g.lead()
		a := &g.stairs[j]
		found := false
		// Search symmetrically within half a step. Disjoint windows keep consecutive landings in order.
		for k := 0; k <= 96; k++ {
			d := float64((k+1)/2) * p.Stride / 200
			if k%2 != 0 {
				d = -d
			}
			if y, ok := g.tread(l, z+d); ok {
				a.offset, a.height = d, y
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("clip: no level tread fits footfall %d near z=%.4g; adjust stride or route", j, z)
		}
		if j >= 2 {
			from := &g.stairs[j-2]
			if err := g.clearRisers(l, z-p.Stride, from, *a); err != nil {
				return err
			}
		}
	}
	return nil
}

func (g *gaitPose) tread(l animcore.GaitLeg, z float64) (float64, bool) {
	x := float64(l.Ankle.X)
	y, ok := g.ground(x, z)
	if !ok || math.IsNaN(y) || math.IsInf(y, 0) {
		return 0, false
	}
	// Reserve a small margin at the nosing for the heel and toe roll.
	back, front := l.HeelZ()+.015*g.S, l.ToeZ()+.015*g.S
	for _, dx := range []float64{0, -float64(l.RightWidth), float64(l.LeftWidth)} {
		for i := 0; i <= 4; i++ {
			h, ok := g.ground(x+dx, z-back+(back+front)*float64(i)/4)
			if !ok || !(math.Abs(h-y) <= .001*g.S) {
				return 0, false
			}
		}
	}
	// When the heel strikes or the toe peels away, the upper shoe extends past the flat sole. An adjacent higher tread can clip it even if the sole fits. Only require extra clearance on the uphill side.
	if r := g.p.Foot; r != nil {
		for _, edge := range []struct{ dz, angle float64 }{{-back, r.Heel}, {front, r.Toe}} {
			for i := 1; i <= 8; i++ {
				d := .25 * g.S * float64(i) / 8
				h, ok := g.ground(x, z+edge.dz+math.Copysign(d*math.Sin(edge.angle), edge.dz))
				if ok && h-y > (d-.25*g.S/8)*math.Cos(edge.angle)+.001*g.S {
					return 0, false
				}
			}
		}
	}
	return y, true
}

// Sweep the shoe through the swing. Lift before the toe reaches a higher tread and delay the descent until the heel clears the last higher one.
func (g *gaitPose) clearRisers(l animcore.GaitLeg, z float64, from *stairPlant, to stairPlant) error {
	from.peak = max(from.height, to.height)
	from.riseEnd, from.fallStart = .5, .5
	const samples = 64
	for i := 0; i <= samples; i++ {
		s := float64(i) / samples
		center := z + from.offset + animcore.SmoothCycle(s)*(g.p.Stride+to.offset-from.offset)
		for _, dz := range []float64{-l.HeelZ(), 0, l.ToeZ()} {
			for _, dx := range []float64{0, -float64(l.RightWidth), float64(l.LeftWidth)} {
				y, ok := g.ground(float64(l.Ankle.X)+dx, center+dz)
				if !ok || math.IsNaN(y) || math.IsInf(y, 0) {
					return fmt.Errorf("clip: missing stair surface near z=%.4g", center+dz)
				}
				from.peak = max(from.peak, y)
				if y > from.height+.001*g.S {
					from.riseEnd = min(from.riseEnd, s-1.0/samples)
				}
				if y > to.height+.001*g.S {
					from.fallStart = max(from.fallStart, s+1.0/samples)
				}
			}
		}
	}
	if from.riseEnd <= 0 || from.fallStart >= 1 {
		return fmt.Errorf("clip: insufficient clearance near z=%.4g", z)
	}
	return nil
}

func (g *gaitPose) climb(t float64, b *animcore.BodyPose, feet *[2]animcore.FootPose) {
	p := g.p
	cycle := t / p.Duration
	// Follow the line between successive mid-stance heights, keeping the existing pelvic bounce.
	u := 2*cycle + 1 - p.Duty
	j := int(math.Floor(u))
	a, c := g.stairs[j], g.stairs[j+1]
	b.HipsPos.Y += float32(a.height + animcore.Frac(u)*(c.height-a.height))
	for i, l := range g.legs {
		phase := cycle + l.PhaseOffset
		k := 2*int(math.Floor(phase)) + 1 - i
		start := g.stairs[k]
		dz, y := start.offset, start.height
		f := &feet[i]
		if !f.Down {
			end := g.stairs[k+2]
			s := (animcore.Frac(phase) - p.Duty) / (1 - p.Duty)
			dz += (end.offset - start.offset) * animcore.SmoothCycle(s)
			y = start.peak
			if s < start.riseEnd {
				y = start.height + (start.peak-start.height)*animcore.Ease(s/start.riseEnd)
			}
			if s > start.fallStart {
				y = start.peak + (end.height-start.peak)*animcore.Ease((s-start.fallStart)/(1-start.fallStart))
			}
		}
		// Skin weights shared with the shin can push vertices slightly below the rigid sole when the ankle bends. Reserve a sub-millimetre gap for that deformation.
		lift := float32(y+min(.0002*g.S, .0005)) - l.SoleY
		f.Ankle.Y += lift
		f.Ankle.Z += float32(dz)
		if f.Down {
			f.Contact.Y += lift
			f.Contact.Z += float32(dz)
		}
	}
}
