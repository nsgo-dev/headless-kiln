package clitexpack

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecamsolve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

// Overlay colours: the world axes x, y and z, the ground grid, and the measured segments.
var (
	overlayAxes    = [3]color.NRGBA{{230, 60, 50, 255}, {70, 200, 80, 255}, {60, 120, 240, 255}}
	overlayGrid    = color.NRGBA{255, 255, 255, 150}
	overlayMeasure = color.NRGBA{255, 214, 10, 255}
)

// solveOverlay draws, over img, what the solved camera sees of the world: a grid on the ground plane y = 0 around the origin, its spacing a round number near a tenth of the camera's distance, the x, y and z axes from the origin three cells long, and the measured segments and points, so a solve that is off shows as a grid that does not lie on the floor or axes that leave the edges they were drawn on.
func solveOverlay(img image.Image, cam scenecamsolve.Camera, s *scenecore5.ReferenceSolve) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	dist := math.Sqrt(cam.Position[0]*cam.Position[0] + cam.Position[1]*cam.Position[1] + cam.Position[2]*cam.Position[2])
	step := roundStep(dist / 10)
	const cells = 10
	for k := -cells; k <= cells; k++ {
		v := float64(k) * step
		overlaySegment(out, cam, [3]float64{v, 0, -cells * step}, [3]float64{v, 0, cells * step}, overlayGrid, 0.6)
		overlaySegment(out, cam, [3]float64{-cells * step, 0, v}, [3]float64{cells * step, 0, v}, overlayGrid, 0.6)
	}
	for a := range 3 {
		var e [3]float64
		e[a] = 3 * step
		overlaySegment(out, cam, [3]float64{}, e, overlayAxes[a], 1.5)
	}
	if s != nil {
		if l := s.Lines; l != nil {
			for _, segs := range [3][][]float64{l.X, l.Y, l.Z} {
				for _, sg := range segs {
					overlayLine(out, sg[0], sg[1], sg[2], sg[3], overlayMeasure, 0.9)
				}
			}
		}
		for _, p := range s.Points {
			overlayDisc(out, p.Pixel[0], p.Pixel[1], 3, overlayMeasure)
			q, z := cam.Project([3]float64{p.Point[0], p.Point[1], p.Point[2]})
			if z > 0 {
				overlayDisc(out, q[0], q[1], 1.5, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	return out
}

// roundStep is 1, 2 or 5 times a power of ten, the nearest at or below v.
func roundStep(v float64) float64 {
	if !(v > 0) {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{5, 2, 1} {
		if m*p <= v {
			return m * p
		}
	}
	return p
}

// overlaySegment draws the world segment from a to b, the part of it in front of the camera.
func overlaySegment(img *image.NRGBA, cam scenecamsolve.Camera, a, b [3]float64, c color.NRGBA, r float64) {
	near := 1e-3
	depth := func(p [3]float64) float64 {
		return (p[0]-cam.Position[0])*cam.Forward[0] + (p[1]-cam.Position[1])*cam.Forward[1] + (p[2]-cam.Position[2])*cam.Forward[2]
	}
	za, zb := depth(a), depth(b)
	if za < near && zb < near {
		return
	}
	lerp := func(p, q [3]float64, t float64) [3]float64 {
		return [3]float64{p[0] + (q[0]-p[0])*t, p[1] + (q[1]-p[1])*t, p[2] + (q[2]-p[2])*t}
	}
	if za < near {
		a = lerp(a, b, (near-za)/(zb-za))
	} else if zb < near {
		b = lerp(a, b, (za-near)/(za-zb))
	}
	pa, _ := cam.Project(a)
	pb, _ := cam.Project(b)
	overlayLine(img, pa[0], pa[1], pb[0], pb[1], c, r)
}

// overlayLine draws the image segment from (x0, y0) to (x1, y1), r pixels in half-width, clipped to a margin round the image.
func overlayLine(img *image.NRGBA, x0, y0, x1, y1 float64, c color.NRGBA, r float64) {
	w, h := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	// Liang-Barsky against the image grown by 2 px.
	t0, t1 := 0.0, 1.0
	dx, dy := x1-x0, y1-y0
	for _, e := range [4][2]float64{{-dx, x0 + 2}, {dx, w + 2 - x0}, {-dy, y0 + 2}, {dy, h + 2 - y0}} {
		p, q := e[0], e[1]
		if p == 0 {
			if q < 0 {
				return
			}
			continue
		}
		t := q / p
		if p < 0 {
			t0 = max(t0, t)
		} else {
			t1 = min(t1, t)
		}
	}
	if t0 > t1 {
		return
	}
	ax, ay, bx, by := x0+dx*t0, y0+dy*t0, x0+dx*t1, y0+dy*t1
	l := math.Hypot(bx-ax, by-ay)
	n := int(math.Ceil(l*2)) + 1
	for i := range n {
		t := float64(i) / float64(max(n-1, 1))
		overlayDisc(img, ax+(bx-ax)*t, ay+(by-ay)*t, r, c)
	}
}

// overlayDisc blends c over the pixels whose centres lie within r of (x, y), fading over the last pixel, keeping the stronger of overlapping strokes.
func overlayDisc(img *image.NRGBA, x, y, r float64, c color.NRGBA) {
	for py := int(math.Floor(y - r - 1)); py <= int(math.Ceil(y+r+1)); py++ {
		for px := int(math.Floor(x - r - 1)); px <= int(math.Ceil(x+r+1)); px++ {
			if px < 0 || py < 0 || px >= img.Rect.Dx() || py >= img.Rect.Dy() {
				continue
			}
			d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
			cov := min(max(r+0.5-d, 0), 1) * float64(c.A) / 255
			if cov <= 0 {
				continue
			}
			o := img.PixOffset(px, py)
			p := img.Pix[o : o+4 : o+4]
			for k, v := range [3]uint8{c.R, c.G, c.B} {
				p[k] = uint8(math.Round(float64(p[k])*(1-cov) + float64(v)*cov))
			}
			p[3] = uint8(math.Round(float64(p[3])*(1-cov) + 255*cov))
		}
	}
}
