package smokesim

import (
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/motionvec"
)

// Orthographic views: front looks along -z, side along -x (from the right) and top down -y with -z up the image.
const (
	ViewFront = "front"
	ViewSide  = "side"
	ViewTop   = "top"
)

const (
	sunLight     = 1.0
	ambientLight = 0.3
	// sootBurns is how fast smoke gives way to the flame in it: soot that burns glows and neither shows the light that falls on it nor hides the flame behind, as it is all glowing where the flame is a quarter of its full heat.
	sootBurns = 4
	// PlainFlame is the share of FlameIntensity that looks about as bright in a renderer without Render's curve (shoulder).
	PlainFlame = 0.2
)

// Flames are thin sheets of burning soot, brightest where fuel and air meet: sheetShare of their glow comes from gas that is half burnt, so that their folds show, and the hottest gas in their hearts glows coreGlow times more on top. A full flame hides flameCover of what is behind it per metre, which lets its near folds stand out.
const (
	sheetShare = 0.6
	coreGlow   = 4
	flameCover = 4
)

// RenderOptions configures Render.
type RenderOptions struct {
	View string
	// Width and Height are the frame's size in pixels; FrameSize gives the ones that keep the domain's aspect.
	Width, Height int
	// Absorption is the extinction per metre of one unit of density.
	Absorption float64
	// Light is the direction toward the directional light, in the domain's frame.
	Light      [3]float64
	SelfShadow bool
	// SmokeColor is the smoke's linear albedo.
	SmokeColor [3]float64
	// FlameIntensity is the radiance per metre of a full flame, before the curve that keeps its colour where it is bright (shoulder).
	FlameIntensity float64
	// Normals and Motion add the frame's normal and motion vector images. MotionRange is the per-frame offset, as a fraction of the frame, that the motion encoding's full range spans, at FPS frames a second.
	Normals, Motion bool
	MotionRange     float64
	FPS             float64
	// SixWay adds the frame's six-way lightmaps (sixway.go), always self-shadowed.
	SixWay bool
	// share is how much of the gas shows, for the frames in which a loop's end gives way to its start; 0 is all of it.
	share float64
}

// Frame is one rendered frame: premultiplied colour, and when asked for, view-space normals from the density gradient (RGB = n*0.5+0.5, x right, y up, z toward the viewer), screen-space motion encoded by motionvec.Encode with range MotionRange and the six-way lightmaps' positive and negative axes maps.
type Frame struct {
	Color, Normal, Motion *image.RGBA
	// SixWayPositive and SixWayNegative are not premultiplied: the negative map's A is emission, not coverage.
	SixWayPositive, SixWayNegative *image.NRGBA
}

// view is a view's mapping from frame coordinates to cells.
type view struct {
	right, up, toward [3]float64
	depth             int
	extentU, extentV  float64 // metres across and down the frame
	at                func(u, v, d float64) (x, y, z float64)
}

func (s *Sim) view(name string) (view, error) {
	nx, ny, nz := float64(s.NX), float64(s.NY), float64(s.NZ)
	switch name {
	case ViewFront:
		return view{[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, s.NZ, nx * s.DX, ny * s.DX,
			func(u, v, d float64) (float64, float64, float64) { return u * nx, (1 - v) * ny, nz - d }}, nil
	case ViewSide:
		return view{[3]float64{0, 0, -1}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, s.NX, nz * s.DX, ny * s.DX,
			func(u, v, d float64) (float64, float64, float64) { return nx - d, (1 - v) * ny, (1 - u) * nz }}, nil
	case ViewTop:
		return view{[3]float64{1, 0, 0}, [3]float64{0, 0, -1}, [3]float64{0, 1, 0}, s.NY, nx * s.DX, nz * s.DX,
			func(u, v, d float64) (float64, float64, float64) { return u * nx, ny - d, v * nz }}, nil
	}
	return view{}, fmt.Errorf("view must be %s, %s or %s, got %q", ViewFront, ViewSide, ViewTop, name)
}

// FrameSize is the frame size whose longer side is longest pixels and whose aspect is o's domain, in whole cells, seen from view.
func FrameSize(o Options, name string, longest int) (int, int, error) {
	nx, ny, nz, dx := gridSize(o)
	v, err := (&Sim{NX: nx, NY: ny, NZ: nz, DX: dx}).view(name)
	if err != nil {
		return 0, 0, err
	}
	if v.extentU >= v.extentV {
		return longest, max(1, int(math.Round(float64(longest)*v.extentV/v.extentU))), nil
	}
	return max(1, int(math.Round(float64(longest)*v.extentU/v.extentV))), longest, nil
}

// shadowMap returns each cell's transmittance toward the light through the density, fluid3d's upwind sweep.
func (s *Sim) shadowMap(o RenderOptions) []float32 {
	l := o.Light
	return s.D.ComputeLightTransmittance(nil, [3]float32{float32(l[0]), float32(l[1]), float32(l[2])}, float32(o.Absorption))
}

// Render raymarches the domain from o.View: front to back through cell centres, absorbing and scattering a directional light (shadowed by the density when o.SelfShadow) and adding the flame's glow, which takes the place of the smoke it burns in.
func (s *Sim) Render(o RenderOptions) (Frame, error) {
	v, err := s.view(o.View)
	if err != nil {
		return Frame{}, err
	}
	if o.Width < 1 || o.Height < 1 {
		return Frame{}, fmt.Errorf("frame size must be positive, got %dx%d", o.Width, o.Height)
	}
	var sh []float32
	if o.SelfShadow {
		sh = s.shadowMap(o)
	}
	rect := image.Rect(0, 0, o.Width, o.Height)
	fr := Frame{Color: image.NewRGBA(rect)}
	if o.Normals {
		fr.Normal = image.NewRGBA(rect)
	}
	if o.Motion {
		fr.Motion = image.NewRGBA(rect)
	}
	var six [6][]float32
	if o.SixWay {
		six = s.sixWayMaps(o, v)
		fr.SixWayPositive, fr.SixWayNegative = image.NewNRGBA(rect), image.NewNRGBA(rect)
	}
	cl, fl := s.cellLattice(), s.cellLattice()
	dens, flames, fine := s.D.Density(), []float32(nil), 1
	if s.o.Flow != FlowSmoke {
		flames = narrow(s.Flame)
	}
	if s.detail != nil {
		fl, dens, flames, fine = s.detail.l, s.detail.dens, s.detail.soften(), fineRatio
	}
	share := o.share
	if share == 0 {
		share = 1
	}
	// A flame that gives way or takes over draws back to its hottest gas, as one does that runs out of fuel or has just been lit: all of it at a small share of its heat would hang there as a dark red ghost.
	low := (1 - share) * (1 - share)
	ds, scale := s.DX/float64(fine), float64(fine)
	licks := s.licks()
	rows := newPool(o.Height)
	rows.slices(o.Height, func(py int) {
		for px := range o.Width {
			u, vv := (float64(px)+0.5)/float64(o.Width), (float64(py)+0.5)/float64(o.Height)
			T := 1.0
			var col, glow, grad, vel [3]float64
			var lit [6]float64
			wsum, emission := 0.0, 0.0
			for d := range v.depth * fine {
				x, y, z := v.at(u, vv, (float64(d)+0.5)/scale)
				fx, fy, fz := x*scale, y*scale, z*scale
				d := share * sample(fl, dens, fx, fy, fz)
				flame := 0.0
				if flames != nil {
					flame = max(sample(fl, flames, fx, fy, fz)-low, 0) / (1 - low)
					if flame > 0 && licks != nil {
						flame = min(flame*licks(x, y, z), 1)
					}
				}
				if d <= 1e-6 && flame <= 1e-6 {
					continue
				}
				if flame > 0 {
					d *= 1 - min(sootBurns*flame, 1)
				}
				a := 1 - math.Exp(-o.Absorption*d*ds)
				light := ambientLight + sunLight
				if sh != nil {
					light = ambientLight + sunLight*sample(cl, sh, x, y, z)
				}
				for c := range 3 {
					col[c] += T * a * o.SmokeColor[c] * light
				}
				if o.SixWay {
					for k, m := range six {
						lit[k] += T * a * sample(cl, m, x, y, z)
					}
				}
				if flame > 0 {
					bb := blackbody(flame)
					g := flame * (1 - sheetShare + sheetShare*4*flame*(1-flame)) * (1 + coreGlow*flame*flame*flame*flame)
					for c := range 3 {
						glow[c] += T * bb[c] * g * o.FlameIntensity * ds
					}
					emission += T * g * o.FlameIntensity * ds
				}
				w := T * (a + min(flame*o.FlameIntensity*ds, 1))
				if o.Normals {
					grad[0] += w * (sample(fl, dens, fx+1, fy, fz) - sample(fl, dens, fx-1, fy, fz))
					grad[1] += w * (sample(fl, dens, fx, fy+1, fz) - sample(fl, dens, fx, fy-1, fz))
					grad[2] += w * (sample(fl, dens, fx, fy, fz+1) - sample(fl, dens, fx, fy, fz-1))
				}
				if o.Motion {
					vx, vy, vz := s.Velocity(x, y, z)
					vel[0], vel[1], vel[2] = vel[0]+w*vx, vel[1]+w*vy, vel[2]+w*vz
				}
				wsum += w
				T *= (1 - a) * math.Exp(-flameCover*flame*ds)
				if T < 1e-4 {
					T = 0
					break
				}
			}
			alpha := 1 - T
			alpha = min(max(alpha, col[0], col[1], col[2]), 1)
			off := fr.Color.PixOffset(px, py)
			var seen [3]float64
			if alpha > 0 {
				for c := range 3 {
					seen[c] = linearToSRGB(min(col[c]/alpha, 1)) * alpha
				}
			}
			if glow != [3]float64{} {
				emission = shoulder(emission)
				// The glow covers as much as it shows in sRGB, in which a sheet is laid over its background: by its linear radiance a faint flame would come out dark and brown.
				top := 0.0
				for c := range 3 {
					g := linearToSRGB(shoulder(glow[c]))
					seen[c] += (1 - seen[c]) * g
					top = max(top, g)
				}
				alpha += (1 - alpha) * top
			}
			if alpha > 0 {
				for c := range 3 {
					fr.Color.Pix[off+c] = toByte(seen[c])
				}
				fr.Color.Pix[off+3] = toByte(alpha)
			}
			if o.SixWay {
				putSixWay(fr.SixWayPositive, fr.SixWayNegative, off, lit, alpha, fr.Color.Pix[off+3], emission)
			}
			if o.Normals && fr.Color.Pix[off+3] > 0 {
				n := [3]float64{-dot3(grad, v.right), -dot3(grad, v.up), -dot3(grad, v.toward)}
				l := math.Sqrt(dot3(n, n))
				if l < 1e-9 {
					n, l = [3]float64{0, 0, 1}, 1
				}
				for c := range 3 {
					fr.Normal.Pix[off+c] = toByte(n[c]/l*0.5 + 0.5)
				}
				fr.Normal.Pix[off+3] = 255
			}
			if o.Motion {
				du, dv := 0.0, 0.0
				if wsum > 0 {
					du = dot3(vel, v.right) / wsum / o.FPS / v.extentU
					dv = -dot3(vel, v.up) / wsum / o.FPS / v.extentV
				}
				fr.Motion.Pix[off], fr.Motion.Pix[off+1] = motionvec.Encode(du, dv, o.MotionRange)
				fr.Motion.Pix[off+3] = 255
			}
		}
	})
	return fr, nil
}

// shoulder is how bright a glow of radiance v comes out, as on film: about v where it is faint, and never quite 1, so that a bright flame turns from orange to yellow rather than to a flat patch.
func shoulder(v float64) float64 { return 1 - math.Exp(-v) }

func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func toByte(v float64) uint8 { return uint8(math.Round(min(max(v, 0), 1) * 255)) }

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// Blackbody is the flame colour kiln smokesim glows with, linear RGB for flame in [0, 1].
func Blackbody(t float64) [3]float64 { return blackbody(t) }

// blackbody is a linear colour ramp from a dying ember through red, orange and yellow to a nearly white core, for flame in [0, 1].
func blackbody(t float64) [3]float64 {
	stops := [...]struct {
		t   float64
		rgb [3]float64
	}{
		{0, [3]float64{0.07, 0.004, 0}},
		{0.15, [3]float64{0.6, 0.05, 0.001}},
		{0.4, [3]float64{1, 0.2, 0.009}},
		{0.7, [3]float64{1, 0.38, 0.043}},
		{1, [3]float64{1, 0.53, 0.16}},
	}
	t = min(max(t, 0), 1)
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			a, b := stops[i-1], stops[i]
			f := (t - a.t) / (b.t - a.t)
			return [3]float64{a.rgb[0] + (b.rgb[0]-a.rgb[0])*f, a.rgb[1] + (b.rgb[1]-a.rgb[1])*f, a.rgb[2] + (b.rgb[2]-a.rgb[2])*f}
		}
	}
	return stops[len(stops)-1].rgb
}

// join adds the gas shown in a to the gas shown in dst, both premultiplied, as light and cover add up through one another. Two frames of a loop that each show their share of the gas join to one in which the old flames burn out while the new ones rise; blending the finished pictures would leave a grey veil of them.
func join(dst, a []uint8, channel func(i int) bool) {
	for i := range dst {
		if channel(i) {
			p, q := float64(dst[i])/255, float64(a[i])/255
			dst[i] = toByte(p + q - p*q)
		}
	}
}

func crossfadePix(dst, a, b []uint8, t float64) {
	for i := range dst {
		dst[i] = uint8(math.Round(float64(a[i]) + (float64(b[i])-float64(a[i]))*t))
	}
}
