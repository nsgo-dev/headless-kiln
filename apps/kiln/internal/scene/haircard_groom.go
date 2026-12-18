package scene

import "math"

// HairGroom is what a hair-card build traced, for a strand groom: each card's centreline from root to tip with the card's width at every point, and, when children grew from guide curves, those guides.
type HairGroom struct {
	Strands []HairStrand
	Guides  []HairStrand
}

// HairStrand is one strand's points from root to tip, its width at each, and its root's texture coordinate, a spherical projection about the head's centre (U around the vertical axis from +Z, V up from the bottom pole), since a hair-card head has no texture coordinates of its own to take.
type HairStrand struct {
	Points [][3]float64
	Widths []float64
	RootUV [2]float64
}

// HairGroom returns the strands BuildHairCards or BuildHairCardsFromGuides traced, or nil for any other scene.
func (s *Scene) HairGroom() *HairGroom { return s.hairGroom }

// newHairStrand is a strand along spine whose widths follow the card's taper, strandWidthProfile of width.
func newHairStrand(spine [][3]float64, width, tipTaper float64, center [3]float64) HairStrand {
	s := HairStrand{Points: spine, Widths: make([]float64, len(spine))}
	for k := range spine {
		t := 0.0
		if len(spine) > 1 {
			t = float64(k) / float64(len(spine)-1)
		}
		s.Widths[k] = width * strandWidthProfile(t, tipTaper)
	}
	if len(spine) > 0 {
		d := hcNormalize(sub3(spine[0], center))
		s.RootUV = [2]float64{0.5 + math.Atan2(d[0], d[2])/(2*math.Pi), 0.5 + math.Asin(max(-1, min(1, d[1])))/math.Pi}
	}
	return s
}
