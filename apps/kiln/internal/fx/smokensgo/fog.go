package smokensgo

import (
	"errors"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// FogShapes are the fogVolume shapes FitFog tries, in the order it reports them; a tie keeps the earlier one.
var FogShapes = []sceneformat.FogVolumeShape{sceneformat.FogVolumeBox, sceneformat.FogVolumeEllipsoid, sceneformat.FogVolumeCylinder}

// FogThreshold is the fraction of the peak density above which a cell counts toward the box the fit starts from.
const FogThreshold = 0.01

// Grid is a density grid over a kiln smokesim domain: cell (i, j, k) is at index i + Dims[0]·(j + Dims[1]·k) and its centre at ((i+0.5)·DX - sizeX/2, (j+0.5)·DX, (k+0.5)·DX - sizeZ/2), the domain's floor at y = 0.
type Grid struct {
	Dims    [3]int
	DX      float64
	Density []float64
}

// FogFit is the analytic fog that best matches a density grid: NSGo Game's fogVolume density of Shape inside the box at Center of Size, Density·exp(-HeightFalloff·h)·smoothstep(0, EdgeFade, d), h the height above the box's bottom and d the distance to the shape's surface as a fraction of its half-extent (render3d's fog_volume.go). Density is in the grid's units. Error is the root mean square residual over the root mean square density; ShapeErrors holds every shape's, in FogShapes order.
type FogFit struct {
	Shape         sceneformat.FogVolumeShape `json:"shape"`
	Center        [3]float64                 `json:"center"`
	Size          [3]float64                 `json:"size"`
	Density       float64                    `json:"density"`
	HeightFalloff float64                    `json:"heightFalloff"`
	EdgeFade      float64                    `json:"edgeFade"`
	Error         float64                    `json:"error"`
	ShapeErrors   []ShapeError               `json:"shapeErrors"`
}

// ShapeError is the relative error of the best fit of one shape.
type ShapeError struct {
	Shape sceneformat.FogVolumeShape `json:"shape"`
	Error float64                    `json:"error"`
}

// fogParams are the nonlinear parameters of a fit: grow scales the starting box about its centre, edge is the edge fade and kh the height falloff times the starting box's height.
type fogParams struct{ grow, edge, kh float64 }

var (
	fogLo = fogParams{0.8, 0, 0}
	fogHi = fogParams{1.6, 1, 12}
)

func (p fogParams) clamp() fogParams {
	return fogParams{min(max(p.grow, fogLo.grow), fogHi.grow), min(max(p.edge, fogLo.edge), fogHi.edge), min(max(p.kh, fogLo.kh), fogHi.kh)}
}

// fogFitter holds a grid and the box its cells above FogThreshold span.
type fogFitter struct {
	g        Grid
	size     [3]float64
	lo, hi   [3]float64
	sumSq    float64
	stride   int
	sumSqSub float64
}

// FitFog fits each of FogShapes to g by least squares and returns the one with the lowest error. The density of a fit is linear and solved exactly; the box's scale about the cells above FogThreshold, the edge fade and the height falloff are searched on a coarse grid over every other cell and refined by a compass search over all of them, so the fit is deterministic.
func FitFog(g Grid) (FogFit, error) {
	n := g.Dims[0] * g.Dims[1] * g.Dims[2]
	if g.Dims[0] < 1 || g.Dims[1] < 1 || g.Dims[2] < 1 || len(g.Density) != n || !(g.DX > 0) {
		return FogFit{}, errors.New("smokensgo: fog fit needs a non-empty grid with a positive cell size")
	}
	f := &fogFitter{g: g}
	for a := range 3 {
		f.size[a] = float64(g.Dims[a]) * g.DX
	}
	peak := 0.0
	for _, d := range g.Density {
		peak = max(peak, d)
	}
	if !(peak > 0) || math.IsInf(peak, 0) {
		return FogFit{}, errors.New("smokensgo: the density to fit the fog to holds no smoke")
	}
	f.lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	f.hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	if n > 32768 {
		f.stride = 2
	}
	for k := range g.Dims[2] {
		for j := range g.Dims[1] {
			for i := range g.Dims[0] {
				d := g.Density[i+g.Dims[0]*(j+g.Dims[1]*k)]
				f.sumSq += d * d
				if f.sampled(i, j, k) {
					f.sumSqSub += d * d
				}
				if d <= FogThreshold*peak {
					continue
				}
				for a, c := range [3]int{i, j, k} {
					f.lo[a] = min(f.lo[a], f.cellLo(a, c))
					f.hi[a] = max(f.hi[a], f.cellLo(a, c)+g.DX)
				}
			}
		}
	}
	var best FogFit
	for si, shape := range FogShapes {
		p := f.search(shape)
		d, e := f.eval(shape, p, false)
		center, size := f.box(p)
		fit := FogFit{Shape: shape, Center: center, Size: size, Density: d, HeightFalloff: p.kh / (f.hi[1] - f.lo[1]), EdgeFade: p.edge, Error: e}
		best.ShapeErrors = append(best.ShapeErrors, ShapeError{Shape: shape, Error: e})
		if si == 0 || e < best.Error {
			fit.ShapeErrors = best.ShapeErrors
			best = fit
		}
	}
	return best, nil
}

// sampled reports whether the coarse search reads cell (i, j, k).
func (f *fogFitter) sampled(i, j, k int) bool {
	return f.stride <= 1 || i%f.stride == 0 && j%f.stride == 0 && k%f.stride == 0
}

// cellLo is the low edge along axis a of cell c, in the domain's frame.
func (f *fogFitter) cellLo(a, c int) float64 {
	x := float64(c) * f.g.DX
	if a != 1 {
		x -= f.size[a] / 2
	}
	return x
}

// box is the centre and size of the fog box p grows the starting box to.
func (f *fogFitter) box(p fogParams) (center, size [3]float64) {
	for a := range 3 {
		center[a] = (f.lo[a] + f.hi[a]) / 2
		size[a] = (f.hi[a] - f.lo[a]) * p.grow
	}
	return center, size
}

// eval solves the density of shape at p and returns it with the relative error, over every other cell when coarse.
func (f *fogFitter) eval(shape sceneformat.FogVolumeShape, p fogParams, coarse bool) (float64, float64) {
	center, size := f.box(p)
	k := p.kh / (f.hi[1] - f.lo[1])
	g := f.g
	var lo, hi [3]int
	for a := range 3 {
		lo[a] = max(0, int(math.Floor((center[a]-size[a]/2-f.cellLo(a, 0))/g.DX)))
		hi[a] = min(g.Dims[a], int(math.Ceil((center[a]+size[a]/2-f.cellLo(a, 0))/g.DX)))
	}
	var sfd, sff float64
	for kk := lo[2]; kk < hi[2]; kk++ {
		qz := (f.cellLo(2, kk) + g.DX/2 - center[2]) / (size[2] / 2)
		for j := lo[1]; j < hi[1]; j++ {
			y := f.cellLo(1, j) + g.DX/2
			qy := (y - center[1]) / (size[1] / 2)
			height := math.Exp(-k * (y - (center[1] - size[1]/2)))
			for i := lo[0]; i < hi[0]; i++ {
				if coarse && !f.sampled(i, j, kk) {
					continue
				}
				qx := (f.cellLo(0, i) + g.DX/2 - center[0]) / (size[0] / 2)
				m := surfaceMetric(shape, qx, qy, qz)
				if m > 1 {
					continue
				}
				v := height * smoothstep(p.edge, 1-m)
				d := g.Density[i+g.Dims[0]*(j+g.Dims[1]*kk)]
				sfd += v * d
				sff += v * v
			}
		}
	}
	sumSq := f.sumSq
	if coarse {
		sumSq = f.sumSqSub
	}
	if !(sff > 0) || sfd <= 0 {
		return 0, 1
	}
	dens := sfd / sff
	sse := max(sumSq-dens*sfd, 0)
	return dens, math.Sqrt(sse / sumSq)
}

// search finds the parameters of shape with the lowest error: the best of a coarse grid, then a compass search that halves its steps whenever no neighbour improves.
func (f *fogFitter) search(shape sceneformat.FogVolumeShape) fogParams {
	var best fogParams
	bestErr := math.Inf(1)
	for _, grow := range []float64{0.9, 1, 1.1, 1.2, 1.4} {
		for _, edge := range []float64{0, 0.2, 0.4, 0.6, 0.8, 1} {
			for _, kh := range []float64{0, 0.5, 1, 2, 4, 8} {
				p := fogParams{grow, edge, kh}
				if _, e := f.eval(shape, p, true); e < bestErr {
					best, bestErr = p, e
				}
			}
		}
	}
	_, bestErr = f.eval(shape, best, false)
	step := fogParams{0.05, 0.1, 0.5}
	for range 400 {
		if step.grow < 0.002 && step.edge < 0.004 && step.kh < 0.01 {
			break
		}
		improved := false
		for _, d := range []fogParams{{step.grow, 0, 0}, {-step.grow, 0, 0}, {0, step.edge, 0}, {0, -step.edge, 0}, {0, 0, step.kh}, {0, 0, -step.kh}} {
			p := fogParams{best.grow + d.grow, best.edge + d.edge, best.kh + d.kh}.clamp()
			if p == best {
				continue
			}
			if _, e := f.eval(shape, p, false); e < bestErr-1e-12 {
				best, bestErr, improved = p, e, true
			}
		}
		if !improved {
			step = fogParams{step.grow / 2, step.edge / 2, step.kh / 2}
		}
	}
	return best
}

// surfaceMetric is render3d's fogVolumeSurfaceDist measure of q in the shape's [-1, 1] box: at most 1 inside, its distance to the surface 1 minus it.
func surfaceMetric(shape sceneformat.FogVolumeShape, qx, qy, qz float64) float64 {
	switch shape {
	case sceneformat.FogVolumeEllipsoid:
		return math.Sqrt(qx*qx + qy*qy + qz*qz)
	case sceneformat.FogVolumeCylinder:
		return max(math.Hypot(qx, qz), math.Abs(qy))
	}
	return max(math.Abs(qx), math.Abs(qy), math.Abs(qz))
}

// smoothstep is render3d's fogVolumeSmoothstep(0, edge, x): a step at 0 when edge is 0.
func smoothstep(edge, x float64) float64 {
	if edge <= 0 {
		if x >= 0 {
			return 1
		}
		return 0
	}
	t := min(max(x/edge, 0), 1)
	return t * t * (3 - 2*t)
}
