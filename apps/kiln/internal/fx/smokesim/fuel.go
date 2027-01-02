package smokesim

import "math"

// What an emitter gives off with SolverSharp is uneven where there is turbulence. Its fuel and heat come in patches, patchCells across it and finer, that move by patchRate patches a second and take away up to patchDepth of them, and they thin out towards its rim, over rimWidth of its half width and as roughly as rimRough, so that the flames are tallest in the middle and end in tongues of their own instead of showing the emitter's shape. Smoke comes in deeper patches and over a wider rim, and its density is as uneven by smokeDepth of that. Gas richer than what the bed now gives off falls to it bedFollow times a second.
const (
	patchSeed = 31
	bedFollow = 8
)

// Gas leaves the bed with bedDim of its glow still to come and takes fire over kindleRise of the emitter's width.
const (
	bedDim     = 0.6
	kindleRise = 0.15
)

// Fuel burns leanBurn times faster on top where air has thinned it, so that flames end in points and edges rather than fade, and mixing of the difference to the cells beside it goes over in a second, so that no flame stays a hair of one cell. The gas of a fire radiates radiates of its heat away in a second, which keeps the plume above it from billowing.
const (
	leanBurn = 3
	mixing   = 3
	radiates = 1
)

// bed is the share of e's fuel and heat that the point (x, y, z), in metres in the domain's frame, gives off now, as unevenly as cells of cell metres can hold.
func (s *Sim) bed(e *Emitter, x, y, z, cell float64) float64 {
	if s.o.Turbulence <= 0 {
		return 1
	}
	rough, t := patchCells/max(e.Size[0], e.Size[1], e.Size[2]), s.Time*patchRate
	n, depth, width, weights := 0.0, patchDepth, rimWidth, [...]float64{0.55, 0.3, 0.35, 0.2}
	if s.o.Flow == FlowSmoke {
		depth, width, weights = smokePatch, smokeRim, [...]float64{0.55, 0.3, 0.15, 0}
	}
	if e.Shape == ShapeMesh {
		depth = max(depth, meshPatch)
	}
	for o, w := range weights {
		f := rough * float64(int(1)<<o)
		if w *= fade(min(max(1/(f*cell)-2, 0), 1)); w == 0 {
			break
		}
		n += w * valueNoise4(x*f, y*f, z*f, t*float64(1+o)*0.5, s.o.Seed+patchSeed+int64(o))
	}
	share := 1 - depth*(1-fade(min(max(n*1.2+0.5, 0), 1)))
	if e.Shape == ShapeMesh {
		return share
	}
	dx, dy, dz := math.Abs(x-e.Center[0]), math.Abs(y-e.Center[1]), math.Abs(z-e.Center[2])
	hx, hy, hz := e.Size[0]/2, e.Size[1]/2, e.Size[2]/2
	// left is how far the point is still from the rim, in half widths.
	rim := func(left float64) float64 {
		left /= width
		return fade(min(max(left+rimRough*n*min(2*left, 1), 0), 1))
	}
	if e.Shape == ShapeSphere {
		return share * rim(1-math.Sqrt(dx*dx+dy*dy+dz*dz)/hx-ragged*max(0.5+n, 0))
	}
	if e.Shape == ShapeDisc {
		return share * rim(1-math.Hypot(dx/hx, dz/hz)-ragged*max(0.5+n, 0)) * rim((hy-dy)/min(hx, hy, hz))
	}
	// A box or plane burns with round ends, a square one as a disc.
	half := min(hx, hz)
	share *= rim(1 - math.Hypot(max(dx-hx+half, 0), max(dz-hz+half, 0))/half)
	if e.Shape == ShapeBox {
		share *= rim((hy - dy) / min(half, hy))
	}
	return share
}

// The fuel and heat of SolverNSGo's turbulent fire come in patches alone, as games are tuned to: nsgoCells across the emitter, moving by nsgoRate a second and taking away up to nsgoDepth.
const (
	nsgoCells = 4
	nsgoRate  = 6
	nsgoDepth = 0.9
)

// patches is the share of e's fuel and heat that cell (i, j, k) gives off now with SolverNSGo.
func (s *Sim) patches(e *Emitter, i, j, k int) float64 {
	if s.o.Turbulence <= 0 {
		return 1
	}
	rough, drift := nsgoCells*s.DX/max(e.Size[0], e.Size[1], e.Size[2]), s.Time*nsgoRate
	x, y, z := float64(i)*rough, float64(j)*rough, float64(k)*rough
	n := 0.65*valueNoise4(x, y, z, drift, s.o.Seed+patchSeed) + 0.35*valueNoise4(2*x, 2*y, 2*z, 2*drift, s.o.Seed+patchSeed+1)
	return 1 - nsgoDepth*(1-fade(min(max(n+0.5, 0), 1)))
}

// emitDetail sets the fine grid's smoke and fuel in emitter ei as emit sets the gas's own.
func (s *Sim) emitDetail(ei int, dt float64) {
	follow := s.follow(dt)
	d, e := s.detail, &s.o.Emitters[ei]
	smoke, size, dx := s.o.Flow != FlowFire, s.Size(), s.DX/fineRatio
	s.pool.slices(d.nz, func(k int) {
		for j := range d.ny {
			for i := range d.nx {
				c := i + d.nx*(j+d.ny*k)
				a := float64(d.cover[ei][c])
				if a <= 0 {
					continue
				}
				share := s.bed(e, (float64(i)+0.5)*dx-size[0]/2, (float64(j)+0.5)*dx, (float64(k)+0.5)*dx-size[2]/2, dx)
				if smoke {
					d.dens[c] = settle(d.dens[c], a*e.Density*(1-smokeDepth*(1-share)), follow)
				}
				if d.fuel != nil && e.FuelAmount > 0 {
					a *= share
					d.fuel[c] = settle(d.fuel[c], a*e.FuelAmount, follow)
					d.react[c] = settle(d.react[c], a*a, follow)
				}
			}
		}
	})
	d.mark()
}

// follow is the share of what a turbulent emitter's gas has above its bed that it loses in dt with SolverSharp, and 0 for an even bed and for SolverNSGo, which hold the gas at least at its own.
func (s *Sim) follow(dt float64) float64 {
	if s.o.Turbulence <= 0 || s.gas == nil {
		return 0
	}
	return 1 - math.Exp(-bedFollow*dt)
}

// kindle fills lit, over a grid of nx by ny by nz cells, with how much of its glow a turbulent fire's flame shows there: gas leaves the bed unlit and takes fire over kindleRise of the emitter's width, higher in some places than in others, so that the flames' feet are faint and uneven.
func (s *Sim) kindle(lit []float32, nx, ny, nz int) {
	size := s.Size()
	dx := size[0] / float64(nx)
	s.pool.slices(nz, func(k int) {
		z := (float64(k)+0.5)*dx - size[2]/2
		for i := range nx {
			x := (float64(i)+0.5)*dx - size[0]/2
			// The nearest emitter's bed.
			near, foot, rise := math.Inf(1), 0.0, 0.0
			for _, e := range s.o.Emitters {
				if e.Shape == ShapeMesh || e.FuelAmount <= 0 {
					continue
				}
				if d := math.Hypot(x-e.Center[0], z-e.Center[2]); d < near {
					wide, high := e.Size[0], e.Size[1]
					switch e.Shape {
					case ShapeSphere:
						high = e.Size[0]
					case ShapePlane:
						high = s.DX
					}
					if e.Shape != ShapeSphere {
						wide = min(wide, e.Size[2])
					}
					rough := 5 / wide
					near, rise = d, kindleRise*wide
					foot = e.Center[1] - high/2 + 0.5*rise*(1+valueNoise4(x*rough, 0, z*rough, 0, s.o.Seed+patchSeed+7))
				}
			}
			for j := range ny {
				v := 1.0
				if rise > 0 && s.o.Turbulence > 0 {
					v = 1 - bedDim*(1-fade(min(max(((float64(j)+0.5)*dx-foot)/rise+0.5, 0), 1)))
				}
				lit[i+nx*(j+ny*k)] = float32(v)
			}
		}
	})
}

func settle(v float32, target, follow float64) float32 {
	if t := float32(target); v > t {
		return v + (t-v)*float32(follow)
	}
	return float32(target)
}

// burnDetail burns the fine grid's fuel as burn does the gas's own, faster where it is thin, and mixes it across the rising gas.
func (s *Sim) burnDetail(dt float64) {
	d, rate := s.detail, s.o.Burn*dt
	clear(d.flame)
	if rate <= 0 {
		return
	}
	mix, slice := float32(min(mixing*dt, 0.2)), d.nx*d.ny
	for n, f := range [][]float32{d.fuel, d.react} {
		to := d.next[n]
		d.rows(d.full, func(c, i0, i1, _, k int) {
			for i := i0; i < i1; i++ {
				v := f[c]
				if v > 0 && i > 0 && i < d.nx-1 && k > 0 && k < d.nz-1 {
					v += mix * (f[c-1] + f[c+1] + f[c-slice] + f[c+slice] - 4*v)
				}
				to[c] = v
				c++
			}
		})
		d.rows(d.full, func(c, i0, i1, _, _ int) { copy(f[c:c+i1-i0], to[c:c+i1-i0]) })
	}
	d.rows(d.full, func(c, i0, i1, _, _ int) {
		for range i1 - i0 {
			if orig := float64(d.fuel[c]); orig > 1e-9 {
				fuel := max(orig-rate*(1+leanBurn*(1-min(float64(d.react[c]), 1))), 0)
				d.fuel[c] = float32(fuel)
				d.react[c] *= float32(fuel / orig)
				d.flame[c] = float32(math.Sqrt(max(float64(d.react[c]), 0))) * d.lit[c]
				d.dens[c] = float32(min(float64(d.dens[c])+burntSmoke(orig, fuel)*s.o.FlameSmoke, 1))
			} else {
				d.fuel[c], d.react[c] = 0, 0
			}
			c++
		}
	})
}

// burntSmoke is the smoke that fuel burning down from orig gives off at a FlameSmoke of 1.
func burntSmoke(orig, fuel float64) float64 {
	return (max((1-orig)*0.5, 0) + 0.5) * (orig - fuel) * 0.1
}
