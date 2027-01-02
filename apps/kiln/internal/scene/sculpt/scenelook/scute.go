package scenelook

import "math"

// A scute is one horny plate of a shell. It starts as a small rough patch and grows at its rim, a ring a year, so its rings are larger and larger copies of that patch in the plate's own outline, closer together on the side it grew less.

// Inset is where a point lies on a plate that grew like that: At the share of the way in from the rim to where it started, from 0 to 1, Toward how that grows per metre along P's axes, Wide how far that way is in metres, and Mid how far in from the rim the plate's middle lies, or 0 where the point lies on no plate.
type Inset struct {
	At, Wide, Mid float64
	Toward        [3]float64
}

// moved is the inset a step by along the unit vector t from where it was taken.
func (n Inset) moved(t [3]float64, by float64) Inset {
	n.At += by * (n.Toward[0]*t[0] + n.Toward[1]*t[1] + n.Toward[2]*t[2])
	return n
}

// scuteRings is how many rings at most lie round the patch, which starts at the share scutePatch of the way in, and scuteTexels how many texels one is wide at least: a small plate shows fewer, not finer ones.
const (
	scuteRings  = 14
	scutePatch  = 0.78
	scuteTexels = 4
)

func drawScute(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 0.3, 3, 501)
	grit := l.fbm(in, q, 3.2, 3, 502)
	h := (0.04*big + 0.012*grit) * l.Scale
	// Years of rubbing polish the crown.
	rubbed := step(0.6, 0.96, in.Up)
	groove, tone, patch := 0.0, 0.0, 0.0
	if in.Inset.Mid > 0 {
		rings := float64(scuteRings)
		if in.Texel > 0 {
			rings = min(rings, max(2, math.Floor(in.Inset.Mid*scutePatch/(scuteTexels*in.Texel))))
		}
		id := l.Seed
		if in.Own != nil {
			id = hash3(int64(in.Own.Shift[0]*4096), int64(in.Own.Shift[1]*4096), int64(in.Own.Shift[2]*4096), l.Seed)
		}
		wide := in.Inset.Wide * scutePatch / rings
		// Rings are crooked, and lean years lie between fat ones.
		x := in.Inset.At / scutePatch * rings
		x += 0.5*noise([3]float64{0.62 * x, 7.3, 64 * unit01(id)}, l.Seed+510) + 0.55*noise(scaled(q, 0.26), l.Seed+503) + 0.12*noise(scaled(q, 0.9), l.Seed+504)
		patch = step(rings-0.3, rings+0.3, x)
		year := math.Floor(x)
		f := x - year
		tone = cellTone(hash3(int64(year), 1, 0, id))
		// A line that parts two rings is as deep as the year before it was hard.
		hard := lerp(0.25, 1, unit01(hash3(int64(math.Floor(x+0.5)), 0, 0, id)))
		worn := lerp(0.15, 1, step(-0.35, 0.3, noise(scaled(q, 0.42), l.Seed+505))) * (1 - 0.7*rubbed)
		seen := worn * hard
		// Rings finer than three texels would run in steps, so they fade out, and grooves narrower than a texel or two widen to an even wave.
		sharp := 1.0
		if in.Texel > 0 {
			seen *= clamp01((wide/in.Texel - 3) / 1.5)
			sharp = clamp01((wide/in.Texel - 4) / 5)
		}
		if x < rings+0.3 {
			groove = seen * (1 - step(0.03*sharp, lerp(0.5, 0.24, sharp), min(f, 1-f)))
		}
		// Each ring has a rounded back.
		h += wide * (0.05*min(x, rings+0.3) + 0.2*seen*(4*f*(1-f))*(1-patch) - 0.14*groove + 0.1*patch*grit)
	}
	s.Height += h
	s.Shade = 0.55 * groove
	if s.heightOnly {
		return
	}
	col := s.Color.times(max(0.35, 1+0.35*big+0.22*grit+0.12*tone))
	col = col.toward(col.mul(RGB{1.1, 1.0, 0.86}), 0.6*step(0, 0.5, noise(scaled(q, 0.22), l.Seed+507)))
	if in.Inset.Mid > 0 {
		// Black pigment lies in blotches, more of it towards the middle, and stops short at a ring here and there.
		ink := 0.55*in.Inset.At + 0.75*noise(scaled(q, 0.24), l.Seed+508) + 0.3*noise(scaled(q, 0.7), l.Seed+509) + 0.10*tone
		dark := step(0.02, 0.24, ink) * (1 - 0.12*rubbed)
		col = col.toward(col.mul(RGB{0.05, 0.05, 0.06}), 0.98*dark)
	}
	col = col.toward(col.times(1.3), 0.35*clamp01(in.Curv))
	s.Color = col.toward(s.Color.dark(0.2), 0.7*groove)
	s.Rough += 0.14*groove + 0.10*patch + 0.10*grit - 0.06*rubbed
}
