package scenelay

import "math"

// RGB is a linear colour.
type RGB = [3]float64

// EyeArt is the drawing of an eye: every length in half-heights of the eye, x running away from the nose and y up. The styles an author picks from are in scenesculpt.
type EyeArt struct {
	// Aspect is the width over the height. Almond draws the corners out to points, Square fills them, and Up is how high the upper half reaches.
	Aspect, Almond, Square, Up float64
	// Top and Bottom are how wide the lid line is over and under the eye.
	Top, Bottom float64
	// Iris is the radius of the iris and Tall how much higher it is than wide, at IrisX, IrisY. Pupil is its pupil's share of it, and Slit draws that as an upright slit.
	Iris, Tall, IrisX, IrisY, Pupil float64
	Slit                            bool
	// Shine scales the highlights, and Lights is how many there are, two at most.
	Shine  float64
	Lights int
	// Fill is how much of the eye the iris takes: FillIris, FillAll without a white, or FillBead for a plain dark bead.
	Fill int
	// Fibres draws rays in the iris, Lash scales the lashes of a drawn eye, which reach past its outline, 0 for none, and Shade is how dark the lid's shadow is.
	Fibres      bool
	Lash, Shade float64
	// LookX and LookY move the iris, LookX to the viewer's right in both eyes, and Tilt turns the eye until its outer corner is that many radians up.
	LookX, LookY, Tilt float64
	// White, Color, Line and Dark are the colours of the white, the iris, the lid line and the pupil.
	White, Color, Line, Dark RGB

	glow  RGB
	lash  [][3]float64
	lower [][3]float64
}

// What an eye's iris fills.
const (
	FillIris = iota
	FillAll
	FillBead
)

// eyeEdge is how wide the drawing's own edges fade.
const eyeEdge = .028

// Ready works out what the drawing needs of its settings once they are all made.
func (a *EyeArt) Ready() {
	// The glow in the lower iris: the iris's own hue, lit.
	m := max(a.Color[0], a.Color[1], a.Color[2]) + 1e-6
	k := min(3, (.5+.5*m)/m)
	for c, v := range a.Color {
		a.glow[c] = min(1, math.Pow(v/m, .85)*m*k+.03+.35*m*m)
	}
	a.lash, a.lower = nil, nil
	if a.Lash <= 0 {
		return
	}
	rim := func(deg float64) (x, y float64) {
		s, c := math.Sincos(deg * math.Pi / 180)
		r := 1 / a.gauge(c*a.Aspect, s)
		return c * a.Aspect * r, s * r
	}
	wide := a.Lash
	const n = 14
	for i := range n + 1 {
		u := float64(i) / n
		x, y := rim(172 - 134*u)
		a.lash = append(a.lash, [3]float64{x, y, (.014 + .15*smooth(u/.65)*(1-.3*smooth((u-.6)/.4))) * wide})
	}
	// The wing at the outer corner, a curve that flicks out.
	p := a.lash[n]
	q, t := [2]float64{p[0] + .13*a.Aspect, p[1] - .17}, [2]float64{a.Aspect * 1.24, p[1] - .22}
	for i := 1; i < 8; i++ {
		v := float64(i) / 7
		at := func(k int) float64 { return (1-v)*(1-v)*p[k] + 2*v*(1-v)*q[k] + v*v*t[k] }
		a.lash = append(a.lash, [3]float64{at(0), at(1), (.113*math.Pow(1-v, .8) + .006) * wide})
	}
	for i := range 9 {
		u := float64(i) / 8
		x, y := rim(-28 - 95*u)
		a.lower = append(a.lower, [3]float64{x, y, (.03*smooth(u/.4)*(1-u) + .004) * wide})
	}
}

// gauge is 0 at the middle of the eye, 1 on its outline and grows evenly beyond.
func (a *EyeArt) gauge(x, y float64) float64 {
	if y > 0 {
		y /= a.Up
	}
	x /= a.Aspect
	e := math.Hypot(x, y)
	if a.Almond > 0 {
		ay := math.Sqrt(y*y + .0025)
		k := ((ay+math.Sqrt(ay*ay+4*x*x))/2 - .05) / .95
		return e + (k-e)*a.Almond
	}
	if a.Square > 0 {
		const n = 3.2
		return e + (math.Pow(math.Pow(math.Abs(x), n)+math.Pow(math.Abs(y), n), 1/n)-e)*a.Square
	}
	return e
}

// turn takes a point into the eye's own axes, which its tilt turns.
func (a *EyeArt) turn(x, y float64) (float64, float64) {
	if a.Tilt == 0 {
		return x, y
	}
	s, c := math.Sincos(a.Tilt)
	return x*c + y*s, y*c - x*s
}

// stroke is the distance from (x, y) to a line of varying half-width.
func stroke(x, y float64, pts [][3]float64) float64 {
	d := math.Inf(1)
	for i := 1; i < len(pts); i++ {
		p, q := pts[i-1], pts[i]
		dx, dy := q[0]-p[0], q[1]-p[1]
		t := clamp01(((x-p[0])*dx + (y-p[1])*dy) / (dx*dx + dy*dy))
		d = min(d, math.Hypot(x-p[0]-t*dx, y-p[1]-t*dy)-p[2]-t*(q[2]-p[2]))
	}
	return d
}

// lid is how wide the lid line is towards (x, y).
func (a *EyeArt) lid(x, y float64) float64 {
	s := y / (math.Hypot(x/a.Aspect, y) + 1e-9)
	return a.Bottom + (a.Top-a.Bottom)*smooth((s+.35)/1.2)
}

// Edge is the distance from (x, y) to what the eye draws, negative inside.
func (a *EyeArt) Edge(x, y float64) float64 {
	x, y = a.turn(x, y)
	d := (a.gauge(x, y) - 1) * min(a.Aspect, 1)
	if a.Lash > 0 {
		d = min(d, stroke(x, y, a.lash), stroke(x, y, a.lower))
	}
	return d
}

// Reach is how far the drawing goes from its middle, across and up.
func (a *EyeArt) Reach() (x, y float64) {
	x, y = a.Aspect, 1
	if a.Lash > 0 {
		x, y = 1.3*a.Aspect, 1.15
	}
	s, c := math.Sincos(math.Abs(a.Tilt))
	return x*c + y*s, x*s + y*c
}

func mixRGB(a, b RGB, t float64) RGB {
	for c := range a {
		a[c] += (b[c] - a[c]) * t
	}
	return a
}

func dim(a RGB, s float64) RGB { return RGB{a[0] * s, a[1] * s, a[2] * s} }

// layOver paints col over c where the distance d is negative.
func layOver(c RGB, d float64, col RGB, share float64) RGB {
	return mixRGB(c, col, share*smooth(.5-d/eyeEdge))
}

// At is the colour at (x, y). side is 1 where the viewer's right is away from the nose and -1 where it is towards it: the light stands on the viewer's left, so the highlights of both eyes are on that side.
func (a *EyeArt) At(x, y, side float64) RGB {
	x, y = a.turn(x, y)
	r := a.gauge(x, y)
	t := a.lid(x, y)
	inner := 1 - t
	up := y / (math.Hypot(x/a.Aspect, y) + 1e-9)
	ix, iy := a.IrisX+side*a.LookX, a.IrisY+a.LookY
	ri := a.Iris
	px, py := x-ix, (y-iy)/a.Tall
	q := math.Hypot(px, py)
	var c RGB
	if a.Fill == FillBead {
		// A bead is dark with a soft light from below.
		lit := smooth((.15-y)/1.1) * (1 - smooth((r-.8)/.2))
		for k, v := range a.Color {
			c[k] = v*.55 + (min(1, v*2.6+.02)-v*.55)*lit*.9
		}
		c = mixRGB(c, dim(a.Color, .4), smooth((r-.86)/.14))
	} else {
		c = dim(a.White, 1-.16*smooth((r-.5)/.5))
		c = layOver(c, q-ri, a.iris(px, py, q, (y-iy)/(min(ri, 1)*a.Tall), r/inner), 1)
		if a.Slit {
			const high = .80
			yy := min(1, math.Abs(y)/high)
			d := math.Abs(x-ix) - a.Pupil*math.Pow(1-yy*yy, .8)
			if math.Abs(y) > high {
				d = math.Hypot(x-ix, math.Abs(y)-high)
			}
			c = mixRGB(c, dim(a.Color, .3), .6*smooth(1-d/.1))
			c = layOver(c, d, a.Dark, 1)
		} else {
			pr := a.Pupil * ri
			c = mixRGB(c, dim(a.Color, .25), .5*smooth((pr*1.35-q)/(pr*.35)))
			c = layOver(c, q-pr, a.Dark, 1)
		}
		// The lid throws its shadow on the white and the iris.
		c = mixRGB(c, RGB{c[0] * .45, c[1] * .42, c[2] * .5}, a.Shade*smooth((r-inner+.42)/.40)*smooth((up+.05)/.6))
	}
	c = a.lights(c, x, y, -side)
	if a.Fill != FillBead && a.Lash <= 0 {
		c = layOver(c, (inner-r)*.9, a.Line, 1)
	}
	if a.Lash > 0 {
		c = layOver(c, stroke(x, y, a.lower), mixRGB(a.Line, a.Color, .1), .9)
		c = layOver(c, stroke(x, y, a.lash), a.Line, 1)
	}
	return c
}

// iris is the iris at (px, py) from its middle, q away, h of its radius up and rim of the way to the lid line: dark at the top, lit below, with a dark ring round it.
func (a *EyeArt) iris(px, py, q, h, rim float64) RGB {
	ri := a.Iris
	k := mixRGB(a.Color, a.glow, smooth((.15-h)/.85))
	k = mixRGB(k, dim(a.Color, .3), smooth((h+.15)/.8))
	if a.Fibres {
		an := math.Atan2(py, px)
		f := 0.0
		for _, w := range [3][3]float64{{23, .3, .5}, {41, 1.7, .32}, {67, 4.1, .18}} {
			f += w[2] * math.Sin(w[0]*an+w[1]+2*q/ri*math.Sin(w[0]))
		}
		k = dim(k, 1+.3*f*smooth((q/ri-.15)/.35))
		warm := mixRGB(a.Color, RGB{.8, .5, .15}, .35)
		for c := range warm {
			warm[c] = min(1, warm[c]*1.5+.04)
		}
		k = mixRGB(k, warm, .55*smooth((.62-q/ri)/.32))
	}
	if a.Fill == FillAll {
		return mixRGB(k, dim(a.Color, .22), .85*smooth((rim-.55)/.45))
	}
	return mixRGB(k, dim(a.Color, .16), .92*smooth((q/ri-.8)/.17))
}

// lights draws the highlights over c: a window above the pupil on the side gs is the sign of, and a small one across from it.
func (a *EyeArt) lights(c RGB, x, y, gs float64) RGB {
	if a.Lights < 1 || a.Shine <= 0 {
		return c
	}
	b := .62
	if a.Fill == FillIris {
		b = min(a.Iris, .72)
	}
	// The highlights are reflections: they follow half of where the eye looks.
	mx := (a.IrisX - gs*a.LookX) * .5
	my := a.IrisY + a.LookY*.5
	e := math.Sqrt(a.Tall)
	gx, gy := x-gs*b*.40-mx, y-my-b*.50*e
	sa := .43 * -gs
	ux, uy := gx*.9+gy*sa, gy*.9-gx*sa
	w := b * .25 * a.Shine
	c = layOver(c, (math.Hypot(ux/w, uy/(b*.33*a.Shine*e))-1)*w, RGB{1, 1, 1}, .98)
	if a.Lights > 1 {
		c = layOver(c, math.Hypot(x+gs*b*.42-mx, y-my+b*.52*e)-b*.125*a.Shine, RGB{1, 1, 1}, .92)
	}
	return c
}
