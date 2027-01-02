package scenesculpt

import (
	"math"
	"strings"
)

// SculptMaxDeforms is the most domain-warp deformers a sculpt document or group may declare.
const SculptMaxDeforms = 8

// SculptDeform is one domain-warp deformer applied to a sculpt document or blend group via exact inverse mapping during SDF evaluation.
type SculptDeform struct {
	Type      string   `yaml:"type"`      // twist, bend, taper, wave or billow
	Axis      string   `yaml:"axis"`      // x, y (default) or z
	Dir       string   `yaml:"dir"`       // perpendicular axis for bend/wave (default x for y/z, y for x)
	Angle     *float64 `yaml:"angle"`     // twist/bend total angle in radians
	AngleDeg  *float64 `yaml:"angleDeg"`  // twist/bend total angle in degrees (mutually exclusive with Angle)
	Factor    *float64 `yaml:"factor"`    // taper cross-section scale at max bound (> 0)
	Amplitude *float64 `yaml:"amplitude"` // wave displacement in metres
	Frequency *float64 `yaml:"frequency"` // wave cycles per metre (> 0)
	Phase     float64  `yaml:"phase"`     // optional wave phase offset in radians
	// Pos and Ribs are a billow's fan: the point its ribs leave, and each rib in order as the places it passes from there to its tip, in x and y of the group's frame (the sculpt's own axes without one).
	Pos  *[3]float64    `yaml:"pos"`
	Ribs [][][2]float64 `yaml:"ribs"`
}

// Deform layer kinds.
const (
	deformTwist = iota
	deformBend
	deformTaper
	deformWave
	deformBillow
)

type deformStep struct {
	kind  uint8
	ax    int
	dirAx int
	u, v  int

	lo, hi, span, mid float64
	cu, cv, cDir      float64

	angle float64 // twist, bend (radians)
	R     float64 // bend radius of curvature (span / angle)

	factor float64 // taper (> 0)
	sMin   float64 // min(1, factor)

	amp   float64 // wave amplitude (m)
	omega float64 // wave angular frequency (2*pi*frequency)
	phase float64 // wave phase (rad)

	fan *billow // billow

	lip float64 // global Lipschitz upper bound on inverse Jacobian over the deformed solid
}

// compiledDeform is a chain of domain-warp deformers with exact inverse mapping,
// Lipschitz-safe distance scaling (scale = 1 / lip <= 1), and conservative ball enclosure for brick pruning.
type CompiledDeform struct {
	steps []deformStep
	lip   float64
	Scale float64 `json:"-" yaml:"-" xml:"-"`
}

func sculptPerpAxes(ax int) (int, int) {
	switch ax {
	case 0:
		return 1, 2
	case 1:
		return 2, 0
	default:
		return 0, 1
	}
}

func SculptDefaultPerpAxis(ax int) int {
	if ax == 0 {
		return 1
	}
	return 0
}

// compileSculptDeforms compiles validated deformers against the undeformed bounding box [lo, hi]. frame is the group's, nil for none, and mirror the axis of the document's mirror plane, -1 for none.
func CompileSculptDeforms(raw []SculptDeform, lo, hi [3]float64, frame *RepeatXform, mirror int) *CompiledDeform {
	if len(raw) == 0 || lo[0] > hi[0] {
		return nil
	}
	steps := make([]deformStep, 0, len(raw))
	curLo, curHi := lo, hi
	totalLip := 1.0

	for _, d := range raw {
		typ := strings.ToLower(strings.TrimSpace(d.Type))
		ax := 1
		if s := strings.ToLower(strings.TrimSpace(d.Axis)); s != "" {
			ax = AxisIdx(s)
		}
		dirAx := SculptDefaultPerpAxis(ax)
		if s := strings.ToLower(strings.TrimSpace(d.Dir)); s != "" {
			dirAx = AxisIdx(s)
		}
		u, v := sculptPerpAxes(ax)
		span := curHi[ax] - curLo[ax]
		mid := (curLo[ax] + curHi[ax]) * 0.5
		cu := (curLo[u] + curHi[u]) * 0.5
		cv := (curLo[v] + curHi[v]) * 0.5
		cDir := (curLo[dirAx] + curHi[dirAx]) * 0.5

		st := deformStep{
			ax:    ax,
			dirAx: dirAx,
			u:     u,
			v:     v,
			lo:    curLo[ax],
			hi:    curHi[ax],
			span:  span,
			mid:   mid,
			cu:    cu,
			cv:    cv,
			cDir:  cDir,
			lip:   1.0,
		}

		switch typ {
		case "twist":
			st.kind = deformTwist
			if d.Angle != nil {
				st.angle = *d.Angle
			} else if d.AngleDeg != nil {
				st.angle = *d.AngleDeg * math.Pi / 180
			}
			if span > 1e-12 && math.Abs(st.angle) > 1e-9 {
				maxU := math.Max(math.Abs(curLo[u]-cu), math.Abs(curHi[u]-cu))
				maxV := math.Max(math.Abs(curLo[v]-cv), math.Abs(curHi[v]-cv))
				maxR := math.Hypot(maxU, maxV)
				k := math.Abs(st.angle) * maxR / span
				st.lip = 0.5 * (k + math.Sqrt(k*k+4))
			}
		case "bend":
			st.kind = deformBend
			if d.Angle != nil {
				st.angle = *d.Angle
			} else if d.AngleDeg != nil {
				st.angle = *d.AngleDeg * math.Pi / 180
			}
			if span > 1e-12 && math.Abs(st.angle) > 1e-9 {
				st.R = span / st.angle
				halfThick := (curHi[dirAx] - curLo[dirAx]) * 0.5
				rMin := math.Max(math.Abs(st.R)-halfThick, 0.25*math.Abs(st.R))
				st.lip = math.Max(1.0, math.Abs(st.R)/rMin)
			}
		case "taper":
			st.kind = deformTaper
			st.factor = *d.Factor
			st.sMin = math.Min(1.0, st.factor)
			if span > 1e-12 && math.Abs(st.factor-1.0) > 1e-9 {
				maxU := math.Max(math.Abs(curLo[u]-cu), math.Abs(curHi[u]-cu))
				maxV := math.Max(math.Abs(curLo[v]-cv), math.Abs(curHi[v]-cv))
				maxR := math.Hypot(maxU, maxV)
				st.lip = 1.0/st.sMin + maxR*math.Abs(st.factor-1.0)/(span*st.sMin)
			}
		case "wave":
			st.kind = deformWave
			st.amp = *d.Amplitude
			st.omega = 2 * math.Pi * (*d.Frequency)
			st.phase = d.Phase
			if math.Abs(st.amp) > 1e-9 {
				k := math.Abs(st.amp) * st.omega
				st.lip = 0.5 * (k + math.Sqrt(k*k+4))
			}
		case "billow":
			st.kind = deformBillow
			st.amp = *d.Amplitude
			st.fan = newBillow(&d, frame, mirror)
			k := math.Abs(st.amp) * st.fan.steep
			st.lip = 0.5 * (k + math.Sqrt(k*k+4))
		}

		steps = append(steps, st)
		totalLip *= st.lip
		curLo, curHi = st.Bounds(curLo, curHi)
	}
	if len(steps) == 0 {
		return nil
	}
	return &CompiledDeform{
		steps: steps,
		lip:   totalLip,
		Scale: 1.0 / totalLip,
	}
}

func (s *deformStep) fwd(p [3]float64) [3]float64 {
	switch s.kind {
	case deformTwist:
		if s.span < 1e-12 || math.Abs(s.angle) < 1e-9 {
			return p
		}
		t := ClampF64((p[s.ax]-s.lo)/s.span, 0, 1)
		phi := (t - 0.5) * s.angle
		c, sn := math.Cos(phi), math.Sin(phi)
		du, dv := p[s.u]-s.cu, p[s.v]-s.cv
		p[s.u] = s.cu + du*c - dv*sn
		p[s.v] = s.cv + du*sn + dv*c
		return p
	case deformBend:
		if s.span < 1e-12 || math.Abs(s.angle) < 1e-9 {
			return p
		}
		a := p[s.ax] - s.mid
		d := p[s.dirAx] - s.cDir
		phi := a / s.R
		r := s.R - d
		p[s.ax] = s.mid + r*math.Sin(phi)
		p[s.dirAx] = s.cDir + s.R - r*math.Cos(phi)
		return p
	case deformTaper:
		if s.span < 1e-12 || math.Abs(s.factor-1.0) < 1e-9 {
			return p
		}
		t := ClampF64((p[s.ax]-s.lo)/s.span, 0, 1)
		sc := 1.0 + (s.factor-1.0)*t
		p[s.u] = s.cu + (p[s.u]-s.cu)*sc
		p[s.v] = s.cv + (p[s.v]-s.cv)*sc
		return p
	case deformWave:
		if math.Abs(s.amp) < 1e-9 {
			return p
		}
		p[s.dirAx] += s.amp * math.Sin(s.omega*(p[s.ax]-s.mid)+s.phase)
		return p
	case deformBillow:
		return s.fan.shift(p, s.amp)
	}
	return p
}

func (s *deformStep) Inv(p [3]float64) [3]float64 {
	switch s.kind {
	case deformTwist:
		if s.span < 1e-12 || math.Abs(s.angle) < 1e-9 {
			return p
		}
		t := ClampF64((p[s.ax]-s.lo)/s.span, 0, 1)
		phi := -(t - 0.5) * s.angle
		c, sn := math.Cos(phi), math.Sin(phi)
		du, dv := p[s.u]-s.cu, p[s.v]-s.cv
		p[s.u] = s.cu + du*c - dv*sn
		p[s.v] = s.cv + du*sn + dv*c
		return p
	case deformBend:
		if s.span < 1e-12 || math.Abs(s.angle) < 1e-9 {
			return p
		}
		ap := p[s.ax] - s.mid
		dp := p[s.dirAx] - s.cDir
		var a, d float64
		if s.R > 0 {
			xc, yc := ap, s.R-dp
			phi := math.Atan2(xc, yc)
			rad := math.Hypot(xc, yc)
			a = s.R * phi
			d = s.R - rad
		} else {
			rp := -s.R
			xc, yc := ap, rp+dp
			psi := math.Atan2(xc, yc)
			rad := math.Hypot(xc, yc)
			a = rp * psi
			d = rad - rp
		}
		p[s.ax] = s.mid + a
		p[s.dirAx] = s.cDir + d
		return p
	case deformTaper:
		if s.span < 1e-12 || math.Abs(s.factor-1.0) < 1e-9 {
			return p
		}
		t := ClampF64((p[s.ax]-s.lo)/s.span, 0, 1)
		invSc := 1.0 / (1.0 + (s.factor-1.0)*t)
		p[s.u] = s.cu + (p[s.u]-s.cu)*invSc
		p[s.v] = s.cv + (p[s.v]-s.cv)*invSc
		return p
	case deformWave:
		if math.Abs(s.amp) < 1e-9 {
			return p
		}
		p[s.dirAx] -= s.amp * math.Sin(s.omega*(p[s.ax]-s.mid)+s.phase)
		return p
	case deformBillow:
		return s.fan.shift(p, -s.amp)
	}
	return p
}

// invBound maps the ball B(p, r) conservatively through s.inv.
// If ok is false, the ball crosses a branch cut or singularity and the caller must not prune it.
func (s *deformStep) InvBound(p [3]float64, r float64) ([3]float64, float64, bool) {
	q := s.Inv(p)
	switch s.kind {
	case deformTwist:
		if s.span < 1e-12 || math.Abs(s.angle) < 1e-9 {
			return q, r, true
		}
		rLocal := math.Hypot(p[s.u]-s.cu, p[s.v]-s.cv) + r
		k := math.Abs(s.angle) * rLocal / s.span
		lip := 0.5 * (k + math.Sqrt(k*k+4))
		return q, r * lip, true
	case deformBend:
		if s.span < 1e-12 || math.Abs(s.angle) < 1e-9 {
			return q, r, true
		}
		ap := p[s.ax] - s.mid
		dp := p[s.dirAx] - s.cDir
		var yc float64
		if s.R > 0 {
			yc = s.R - dp
		} else {
			yc = -s.R + dp
		}
		rad := math.Hypot(ap, yc)
		if rad <= r+1e-6 || (yc <= r && math.Abs(ap) <= r) {
			return q, 0, false
		}
		lip := math.Max(1.0, math.Abs(s.R)/(rad-r))
		return q, r * lip, true
	case deformTaper:
		if s.span < 1e-12 || math.Abs(s.factor-1.0) < 1e-9 {
			return q, r, true
		}
		rLocal := math.Hypot(p[s.u]-s.cu, p[s.v]-s.cv) + r
		lip := 1.0/s.sMin + rLocal*math.Abs(s.factor-1.0)/(s.span*s.sMin*s.sMin)
		return q, r * lip, true
	case deformWave, deformBillow:
		return q, r * s.lip, true
	}
	return q, r, true
}

// bounds estimates the AABB of [lo, hi] after applying s.fwd by sampling an 9x9x9 grid over [lo, hi].
func (s *deformStep) Bounds(lo, hi [3]float64) ([3]float64, [3]float64) {
	const n = 8
	outLo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	outHi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for ix := 0; ix <= n; ix++ {
		fx := lo[0] + (hi[0]-lo[0])*float64(ix)/n
		for iy := 0; iy <= n; iy++ {
			fy := lo[1] + (hi[1]-lo[1])*float64(iy)/n
			for iz := 0; iz <= n; iz++ {
				fz := lo[2] + (hi[2]-lo[2])*float64(iz)/n
				p := s.fwd([3]float64{fx, fy, fz})
				for c := range 3 {
					if p[c] < outLo[c] {
						outLo[c] = p[c]
					}
					if p[c] > outHi[c] {
						outHi[c] = p[c]
					}
				}
			}
		}
	}
	// For wave, ensure full amplitude envelope is covered even if a wave peak falls between samples.
	if s.kind == deformWave {
		a := math.Abs(s.amp)
		outLo[s.dirAx] = math.Min(outLo[s.dirAx], lo[s.dirAx]-a)
		outHi[s.dirAx] = math.Max(outHi[s.dirAx], hi[s.dirAx]+a)
	}
	// A billow moves nothing farther than its amplitude along the frame's z, either end of the box.
	if s.kind == deformBillow {
		for c := range 3 {
			d := s.amp * s.fan.z[c]
			outLo[c], outHi[c] = lo[c]+math.Min(0, d), hi[c]+math.Max(0, d)
			if c == s.fan.fold {
				outLo[c], outHi[c] = lo[c]-math.Abs(d), hi[c]+math.Abs(d)
			}
		}
	}
	return outLo, outHi
}

// inv maps a deformed-space point (x, y, z) back to undeformed space by applying each step's inverse in reverse order.
func (c *CompiledDeform) Inv(x, y, z float64) (float64, float64, float64) {
	p := [3]float64{x, y, z}
	for i := len(c.steps) - 1; i >= 0; i-- {
		p = c.steps[i].Inv(p)
	}
	return p[0], p[1], p[2]
}

// Fwd maps the undeformed point p to where the deforms take it.
func (c *CompiledDeform) Fwd(p [3]float64) [3]float64 {
	for i := range c.steps {
		p = c.steps[i].fwd(p)
	}
	return p
}

// invBound conservatively maps the ball B((x,y,z), r) back through the inverse deform chain.
func (c *CompiledDeform) InvBound(x, y, z, r float64) (qx, qy, qz, qr float64, ok bool) {
	p := [3]float64{x, y, z}
	rad := r
	for i := len(c.steps) - 1; i >= 0; i-- {
		var stepOK bool
		p, rad, stepOK = c.steps[i].InvBound(p, rad)
		if !stepOK {
			return p[0], p[1], p[2], 0, false
		}
	}
	return p[0], p[1], p[2], rad, true
}

// bounds returns the deformed AABB of [lo, hi] after applying all steps in forward order.
func (c *CompiledDeform) Bounds(lo, hi [3]float64) ([3]float64, [3]float64) {
	for i := range c.steps {
		lo, hi = c.steps[i].Bounds(lo, hi)
	}
	return lo, hi
}
