package lightcookie

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// Analysis is what a renderer needs beside the normalised textures: the scale that turns them back into candela, and the beam's shape.
type Analysis struct {
	// PeakCandela is the largest intensity; every profile texture holds candela divided by it.
	PeakCandela float64 `json:"peakCandela"`
	// PeakVertical and PeakHorizontal are the angles of the peak, in degrees.
	PeakVertical   float64 `json:"peakVertical"`
	PeakHorizontal float64 `json:"peakHorizontal"`
	// Lumens is the luminous flux integrated from the distribution.
	Lumens float64 `json:"lumens"`
	// RatedLumens is the lamps' rated output (lamps x lumens per lamp), 0 for absolute photometry.
	RatedLumens float64 `json:"ratedLumens"`
	// Efficiency is Lumens / RatedLumens, the light output ratio, when the lamps are rated.
	Efficiency float64 `json:"efficiency,omitempty"`
	// BeamAngle and FieldAngle are the full angles at which the azimuth-averaged intensity falls to 50% and 10% of its nadir value, in degrees; 0 when the nadir is not the brightest direction.
	BeamAngle  float64 `json:"beamAngle"`
	FieldAngle float64 `json:"fieldAngle"`
	// CutoffAngle is the half angle from nadir beyond which no direction reaches 1% of the peak, in degrees.
	CutoffAngle float64 `json:"cutoffAngle"`
}

// Analyze integrates and measures a type C distribution.
func (p *Photometry) Analyze() (Analysis, error) {
	if p.PhotometricType != PhotometricC {
		return Analysis{}, fmt.Errorf("ies: photometric type %s is not supported; kiln reads type C, the type of nearly every architectural and game-lighting file", photometricName(p.PhotometricType))
	}
	var a Analysis
	for h, row := range p.Candela {
		for v, c := range row {
			if c > a.PeakCandela {
				a.PeakCandela, a.PeakVertical, a.PeakHorizontal = c, p.Vertical[v], p.Horizontal[h]
			}
		}
	}
	if a.PeakCandela <= 0 {
		return Analysis{}, fmt.Errorf("ies: every candela value is zero")
	}
	// Midpoint rule over 0.5 degree cells: flux is the integral of I sin(theta) over the sphere.
	const nTheta, nPhi = 360, 720
	dT, dP := math.Pi/nTheta, 2*math.Pi/nPhi
	mean := make([]float64, nTheta)
	for i := range nTheta {
		theta := (float64(i) + 0.5) * dT
		sum := 0.0
		for j := range nPhi {
			sum += p.Intensity(theta*180/math.Pi, (float64(j)+0.5)*360/nPhi)
		}
		mean[i] = sum / nPhi
		a.Lumens += sum * dP * math.Sin(theta) * dT
	}
	if p.LumensPerLamp > 0 {
		a.RatedLumens = float64(p.Lamps) * p.LumensPerLamp
		if a.RatedLumens > 0 {
			a.Efficiency = a.Lumens / a.RatedLumens
		}
	}
	nadir := p.meanAt(0)
	if nadir > 0 && nadir >= maxOf(mean)*0.999 {
		a.BeamAngle = 2 * fallTo(p, nadir*0.5)
		a.FieldAngle = 2 * fallTo(p, nadir*0.1)
	}
	for i := nTheta - 1; i >= 0; i-- {
		theta := (float64(i) + 0.5) * 180 / nTheta
		lit := false
		for j := 0; j < 360 && !lit; j++ {
			lit = p.Intensity(theta, float64(j)) >= 0.01*a.PeakCandela
		}
		if lit {
			a.CutoffAngle = math.Min(180, theta+0.25)
			break
		}
	}
	return a, nil
}

func photometricName(t int) string {
	switch t {
	case PhotometricB:
		return "B"
	case PhotometricA:
		return "A"
	}
	return fmt.Sprint(t)
}

func maxOf(a []float64) float64 {
	m := 0.0
	for _, v := range a {
		m = math.Max(m, v)
	}
	return m
}

// meanAt is the intensity at vertical angle v averaged over the horizontal angles, in one degree steps.
func (p *Photometry) meanAt(v float64) float64 {
	sum := 0.0
	for j := range 360 {
		sum += p.Intensity(v, float64(j)+0.5)
	}
	return sum / 360
}

// fallTo returns the first vertical angle, in 0.1 degree steps, at which the averaged intensity drops below level.
func fallTo(p *Photometry, level float64) float64 {
	for i := 1; i <= 1800; i++ {
		v := float64(i) / 10
		if p.meanAt(v) < level {
			return v
		}
	}
	return 180
}

// Profile1D returns the azimuth-averaged intensity over vertical angle divided by peak: texel x holds vertical angle 180*(x+0.5)/width.
func (p *Photometry) Profile1D(width int, peak float64) []float64 {
	out := make([]float64, width)
	for x := range out {
		out[x] = p.meanAt(180*(float64(x)+0.5)/float64(width)) / peak
	}
	return out
}

// LatLong returns intensity divided by peak over the sphere, row-major: texel (x, y) holds horizontal angle 360*(x+0.5)/width and vertical angle 180*(y+0.5)/height, nadir on the top row.
func (p *Photometry) LatLong(width, height int, peak float64) []float64 {
	out := make([]float64, width*height)
	for y := range height {
		v := 180 * (float64(y) + 0.5) / float64(height)
		for x := range width {
			out[y*width+x] = p.Intensity(v, 360*(float64(x)+0.5)/float64(width)) / peak
		}
	}
	return out
}

// Gray16 stores linear values in [0, 1] as a 16-bit grayscale image.
func Gray16(w, h int, vals []float64) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for i, v := range vals {
		img.SetGray16(i%w, i/w, color.Gray16{Y: uint16(math.Round(clamp01(v) * 65535))})
	}
	return img
}

// SpotCookie projects the distribution across a spot light's cone of the given half angle in degrees: the cookie's centre is nadir, horizontal angle roll (in degrees) points right and roll+90 up.
func (p *Photometry) SpotCookie(size, border int, halfAngle, roll, peak float64, linear bool) *image.NRGBA {
	tanA := math.Tan(halfAngle * math.Pi / 180)
	var st stats
	return spotImage(size, border, linear, &st, func(x, y float64) rgb {
		theta := math.Atan(math.Hypot(x, y)*tanA) * 180 / math.Pi
		phi := math.Atan2(y, x)*180/math.Pi + roll
		return gray(p.Intensity(theta, phi) / peak)
	})
}

// IESDirection returns the vertical and horizontal angles, in degrees, a unit direction around a point light has: nadir is -Y, horizontal angle 0 is +X and 90 is -Z.
func IESDirection(dx, dy, dz float64) (v, h float64) {
	v = math.Acos(math.Max(-1, math.Min(1, -dy))) * 180 / math.Pi
	h = math.Atan2(-dz, dx) * 180 / math.Pi
	return v, h
}

// CubeCookie writes the distribution around a point light into six cubemap faces keyed by media.CubeFaceNames, oriented as IESDirection says.
func (p *Photometry) CubeCookie(size int, peak float64, linear bool) map[string]*image.NRGBA {
	return cubeFaces(size, linear, nil, func(dx, dy, dz float64) rgb {
		v, h := IESDirection(dx, dy, dz)
		return gray(p.Intensity(v, h) / peak)
	})
}

// Preview draws the light hung one unit above a floor (left half, seen from above, horizontal angle 0 to the right and 90 up) and 0.35 units in front of a wall on its horizontal angle 90 side (right half, three units wide, the light at the top centre), each panel exposed to its own brightest point.
func (p *Photometry) Preview(width, height int, cutoff float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	half := width / 2
	// The floor reaches a little past the cutoff angle, within 0.75 to 3 units.
	reach := math.Max(0.75, math.Min(3, 1.25*math.Tan(math.Min(cutoff, 70)*math.Pi/180)))
	floor := make([]float64, half*height)
	ww := width - half
	wall := make([]float64, ww*height)
	const h, d, wallHalf = 1.0, 0.35, 1.5
	aspect := float64(height) / float64(half)
	for y := range height {
		for x := range half {
			px := ((float64(x)+0.5)/float64(half)*2 - 1) * reach
			pz := -((1 - (float64(y)+0.5)/float64(height)*2) * reach * aspect)
			dist := math.Sqrt(px*px + h*h + pz*pz)
			v, hh := IESDirection(px/dist, -h/dist, pz/dist)
			floor[y*half+x] = p.Intensity(v, hh) * (h / dist) / (dist * dist)
		}
	}
	for y := range height {
		for x := range ww {
			px := ((float64(x)+0.5)/float64(ww)*2 - 1) * wallHalf
			py := -(float64(y) + 0.5) / float64(ww) * 2 * wallHalf
			dist := math.Sqrt(px*px + py*py + d*d)
			v, hh := IESDirection(px/dist, py/dist, -d/dist)
			wall[y*ww+x] = p.Intensity(v, hh) * (d / dist) / (dist * dist)
		}
	}
	paint := func(vals []float64, w, x0 int) {
		m := maxOf(vals)
		if m <= 0 {
			m = 1
		}
		for i, e := range vals {
			// A soft shoulder keeps the falloff visible next to the hot spot.
			t := (1 - math.Exp(-4*e/m)) / (1 - math.Exp(-4))
			c := rgb{t, t * 0.93, t * 0.82}
			putPixel(img, x0+i%w, i/w, c, false)
			img.Pix[img.PixOffset(x0+i%w, i/w)+3] = 255
		}
	}
	paint(floor, half, 0)
	paint(wall, ww, half)
	for y := range height {
		o := img.PixOffset(half, y)
		img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 40, 40, 40
	}
	return img
}
