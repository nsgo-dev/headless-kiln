package sceneclothedit2

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// gradient is the field's central-difference gradient at p.
func (f *SculptField) gradient(p [3]float64, h float64) [3]float64 {
	var g [3]float64
	for c := range 3 {
		a, b := p, p
		a[c] += h
		b[c] -= h
		g[c] = (f.SDF(a[0], a[1], a[2]) - f.SDF(b[0], b[1], b[2])) / (2 * h)
	}
	return g
}

// project moves p onto the field's surface by Newton steps along the gradient, each the closest-point step of an exact distance and at most four times the distance long, so a shallow gradient inside a smooth blend cannot fling the point to a far surface. It returns the point, the gradient there and whether the point is within the matched distance of the surface.
func (f *SculptField) Project(p [3]float64, voxel float64) ([3]float64, [3]float64, bool) {
	h, tol := scenesculpt.ShapeGradStep*voxel, scenesculpt.ShapeTolerance*voxel
	var g [3]float64
	d := 0.0
	for range scenesculpt.ShapeSteps {
		d = f.SDF(p[0], p[1], p[2])
		g = f.gradient(p, h)
		if math.Abs(d) <= tol {
			return p, g, true
		}
		gg := scenecore3.Dot3(g, g)
		if gg < 1e-12 {
			break
		}
		step := d / gg
		if l := math.Abs(d) / math.Sqrt(gg); l > 4*math.Abs(d) {
			step *= 4 * math.Abs(d) / l
		}
		p = scenecore3.Sub3(p, scenesculpt.Scale3(g, step))
	}
	d = f.SDF(p[0], p[1], p[2])
	g = f.gradient(p, h)
	return p, g, math.Abs(d) <= scenesculpt.ShapeMatched*voxel
}
