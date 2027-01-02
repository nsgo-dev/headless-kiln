package coverlay

import "math"

// skirtReach is how many of a plate's thicknesses below it the body may lie for a skirt to reach it: a plate raised higher is meant to stand open. skirtSink is how deep into the body the skirt goes, in the same unit.
const (
	skirtReach = 3
	skirtSink  = .25
)

// Foot is a point of a plate's underside: Gap is how far under it the body begins, and Deep how far on the body ends again, infinite where it goes on. Free marks the middle of the plate's free edge.
type Foot struct {
	Gap, Deep float64
	Free      bool
}

// Skirt is how much thicker downwards a plate h thick has to be to close the space between it and the body it is one surface with, 0 to leave it as it is. Nobody sees that space, but left open each plate roofs over a tunnel, which takes triangles that no simplification can give back, and holds dirt and patina meant for the seams. feet are the points of its underside that have the body under them; the skirt goes into it nowhere further than half way through.
func Skirt(h float64, feet []Foot) float64 {
	need, room := 0.0, math.Inf(1)
	for _, f := range feet {
		if f.Gap > skirtReach*h {
			if f.Free {
				return 0
			}
			continue
		}
		need = math.Max(need, f.Gap)
		room = math.Min(room, f.Gap+f.Deep/2)
	}
	if need == 0 {
		return 0
	}
	return math.Min(need+skirtSink*h, room)
}
