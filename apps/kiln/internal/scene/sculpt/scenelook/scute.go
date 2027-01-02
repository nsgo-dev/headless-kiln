package scenelook

import "math"

// A scute is one horny plate of a shell. It grows at its rim, a ring a year, so its rings follow its own outline round the smooth patch in the middle it hatched with.

// Inset is where a point lies within the outline of its plate: At the share of the way in from the rim, from 0 to 1 in the middle, Toward how that grows per metre along P's axes, and Wide the metres from the rim to the middle, or 0 where the point lies on no plate.
type Inset struct {
	At, Wide float64
	Toward   [3]float64
}

// moved is the inset a step by along the unit vector t from where it was taken.
func (n Inset) moved(t [3]float64, by float64) Inset {
	n.At += by * (n.Toward[0]*t[0] + n.Toward[1]*t[1] + n.Toward[2]*t[2])
	return n
}

// scuteRings is how many rings at most lie round the patch, which starts at the share scutePatch of the way in, and scuteTexels how many texels one is wide at least: a small plate shows fewer, not finer ones.
const (
	scuteRings  = 7
	scutePatch  = 0.68
	scuteTexels = 2.6
)

func drawScute(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 0.3, 3, 501)
	grit := l.fbm(in, q, 3.2, 3, 502)
	h := (0.04*big + 0.010*grit) * l.Scale
	groove, tone, patch := 0.0, 0.0, 0.0
	if in.Inset.Wide > 0 {
		rings := float64(scuteRings)
		if in.Texel > 0 {
			rings = min(rings, max(2, math.Floor(in.Inset.Wide*scutePatch/(scuteTexels*in.Texel))))
		}
		wide := in.Inset.Wide * scutePatch / rings
		// Rings are crooked, some years are leaner than others, and old rims wear smooth here and there.
		x := (in.Inset.At/scutePatch)*rings + 0.35*noise(scaled(q, 0.3), l.Seed+503) + 0.03*noise(scaled(q, 1.3), l.Seed+504)
		patch = step(rings-0.3, rings+0.3, x)
		year := math.Floor(x)
		f := x - year
		seen := l.see(in, 0.8*wide/l.Scale)
		worn := lerp(0.45, 1, step(-0.45, 0.15, noise(scaled(q, 0.5), l.Seed+505)))
		// A groove narrower than a texel or two would break into beads, so it widens to an even wave there.
		sharp := 1.0
		if in.Texel > 0 {
			sharp = clamp01((wide/in.Texel - 3) / 5)
		}
		if x < rings+0.3 {
			groove = seen * worn * (1 - step(0.03*sharp, lerp(0.5, 0.24, sharp), min(f, 1-f)))
			tone = cellTone(hash3(int64(year), 0, 0, l.Seed+506))
		}
		// Each ring lies a step above the one outside it, with a rounded back.
		h += wide * (0.10*(min(x, rings+0.3)-sharp*f*(1-step(0, 0.5, f))) + 0.16*worn*seen*(4*f*(1-f))*(1-patch) - 0.12*groove)
	}
	s.Height += h
	s.Shade = 0.6 * groove
	if s.heightOnly {
		return
	}
	col := s.Color.times(max(0.35, 1+0.35*big+0.22*grit+0.16*tone))
	col = col.toward(col.mul(RGB{1.12, 1.02, 0.86}), 0.5*step(0, 0.5, noise(scaled(q, 0.22), l.Seed+507)))
	if in.Inset.Wide > 0 {
		// Pigment darkens the middle and frays out towards the rim, farther on one plate than on the next.
		dark := step(0.08, 0.40, in.Inset.At+0.20*noise(scaled(q, 0.42), l.Seed+508)+0.06*noise(scaled(q, 1.6), l.Seed+509))
		col = col.toward(col.mul(RGB{0.17, 0.18, 0.22}), 0.9*dark)
	}
	col = col.toward(col.times(1.35), 0.4*clamp01(in.Curv))
	s.Color = col.toward(s.Color.dark(0.22), 0.75*groove)
	s.Rough += 0.16*groove + 0.08*patch + 0.10*grit
}
