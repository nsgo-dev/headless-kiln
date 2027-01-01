package review

import "github.com/nsgo-dev/nsgo-game/pkg/math3d"

// Place is a part of the model the caller wants a close-up of.
type Place struct {
	// Box is what to show.
	Box math3d.AABB
	// From is the direction to look from, or zero for the side that shows most of Box.
	From math3d.Vec3
	// Radius is how far around the middle of Box the close-up reaches, or 0 for as far as Box does.
	Radius float32
}

// placeSpot is the close-up of p. Without a direction of its own it is seen from the side on which most of it is not hidden, and of like ones from the front and from above.
func (s *surface) placeSpot(sides []side, p Place) Spot {
	spot := Spot{At: p.Box.Center(), From: p.From, Radius: p.Radius}
	if spot.Radius <= 0 {
		spot.Radius = max(p.Box.Size().Len()/2, float32(s.diag*0.02))
	}
	if spot.From.Len() > 0 {
		spot.From = spot.From.Norm()
		return spot
	}
	grow := float32(s.diag * 0.005)
	box := math3d.AABB{Min: p.Box.Min.Sub(math3d.Vec3{X: grow, Y: grow, Z: grow}), Max: p.Box.Max.Add(math3d.Vec3{X: grow, Y: grow, Z: grow})}
	// What no side shows is looked at as the large picture looks at the model.
	spot.From = math3d.Vec3{X: 0.5, Y: 0.35, Z: 0.8}.Norm()
	best := 0.0
	for vi := range sides {
		v := &sides[vi]
		n := 0
		for i, f := range v.face {
			if f >= 0 && box.Contains(v.at(i%v.size, i/v.size)) {
				n++
			}
		}
		score := float64(n) * (1 + 0.15*float64(v.dir.Z))
		if v.dir.Y > 0.95 || v.dir.Y < 0 {
			score *= 0.6
		}
		if score > best {
			best, spot.From = score, v.dir
		}
	}
	return spot
}
