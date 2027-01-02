package scenesculpt

import (
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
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

// billow is a fan of skin held by ribs that leave one point, as a bat's or a dragon's wing is by its fingers, an umbrella by its stretchers or a junk's sail by its battens. The skin hangs between each rib and the next: not at all on a rib, most halfway between two, and the more the farther from the point they leave, as far as their tips.
type billow struct {
	hub     [3]float64
	x, y, z [3]float64 // the frame's axes
	ribs    []billowRib
	steep   float64 // the steepest the skin runs for an amplitude of 1 m, at the most
	// fold is the axis of the document's mirror plane, -1 for none: the fan is drawn on one side of it, and hangs on the other as its reflection.
	fold int
	side float64
}

// billowRib is a rib as the way it points at each distance from the hub, in the fan's plane.
type billowRib struct {
	r, way []float64
}

func (b billowRib) at(r float64) float64 {
	for i := 1; i < len(b.r); i++ {
		if r < b.r[i] {
			t := max(0, (r-b.r[i-1])/(b.r[i]-b.r[i-1]))
			return b.way[i-1] + t*(b.way[i]-b.way[i-1])
		}
	}
	return b.way[len(b.way)-1]
}

func (b billowRib) tip() float64 { return b.r[len(b.r)-1] }

// billowRibs turns the ribs drawn from the hub into ways that turn on from one to the next, never jumping by a whole turn.
func billowRibs(hub [3]float64, ribs [][][2]float64) []billowRib {
	out := make([]billowRib, 0, len(ribs))
	last := 0.0
	for i, rib := range ribs {
		var b billowRib
		for j, p := range rib {
			x, y := p[0]-hub[0], p[1]-hub[1]
			way := math.Atan2(y, x)
			if i > 0 || j > 0 {
				way = last + math.Remainder(way-last, 2*math.Pi)
			}
			last = way
			b.r, b.way = append(b.r, math.Hypot(x, y)), append(b.way, way)
		}
		out = append(out, b)
		last = b.way[0]
	}
	return out
}

func newBillow(d *SculptDeform, frame *RepeatXform, mirror int) *billow {
	b := &billow{x: [3]float64{1, 0, 0}, y: [3]float64{0, 1, 0}, z: [3]float64{0, 0, 1}, fold: -1}
	size := 1.0
	if d.Pos != nil {
		b.hub = *d.Pos
	}
	b.ribs = billowRibs(b.hub, d.Ribs)
	if frame != nil {
		b.hub, size = frame.Point(b.hub), frame.S
		b.x, b.y, b.z = frame.Dir(b.x), frame.Dir(b.y), frame.Dir(b.z)
	}
	for i := range b.ribs {
		for k := range b.ribs[i].r {
			b.ribs[i].r[k] *= size
		}
	}
	if mirror >= 0 && math.Abs(b.hub[mirror]) > 1e-6 {
		b.fold, b.side = mirror, math.Copysign(1, b.hub[mirror])
	}
	for i := 1; i < len(b.ribs); i++ {
		p, q := b.ribs[i-1], b.ribs[i]
		// At a distance r the sag grows by 1/tip outwards and by 4/gap a radian round the hub, a little more where the tips stand at unlike distances, and a rib that bends carries its own turn outwards with it.
		gap, bend := math.Inf(1), 0.0
		for _, c := range []billowRib{p, q} {
			for k, r := range c.r {
				gap = min(gap, math.Abs(q.at(r)-p.at(r)))
				if k > 0 {
					bend = max(bend, r*math.Abs(c.way[k]-c.way[k-1])/(r-c.r[k-1]))
				}
			}
		}
		tip := min(p.tip(), q.tip())
		round := (4 + math.Abs(p.tip()-q.tip())/tip) / gap
		b.steep = max(b.steep, math.Hypot(1+round*bend, round)/tip)
	}
	return b
}

// shift moves p along the fan's z by what the skin hangs there, amp at the most. It reads only where p stands in the fan's plane, so the shift by -amp undoes it exactly.
func (b *billow) shift(p [3]float64, amp float64) [3]float64 {
	q := p
	if b.fold >= 0 {
		q[b.fold] = b.side * math.Abs(p[b.fold])
	}
	h := amp * b.sag(q)
	if h == 0 {
		return p
	}
	for c := range p {
		if c == b.fold && p[c]*b.side < 0 {
			p[c] -= h * b.z[c]
		} else {
			p[c] += h * b.z[c]
		}
	}
	return p
}

// sag is how far the skin hangs at p, 1 at the most.
func (b *billow) sag(p [3]float64) float64 {
	d := [3]float64{p[0] - b.hub[0], p[1] - b.hub[1], p[2] - b.hub[2]}
	u := d[0]*b.x[0] + d[1]*b.x[1] + d[2]*b.x[2]
	v := d[0]*b.y[0] + d[1]*b.y[1] + d[2]*b.y[2]
	r := math.Hypot(u, v)
	if r == 0 {
		return 0
	}
	way := math.Atan2(v, u)
	from := b.ribs[0].at(r)
	for i := 1; i < len(b.ribs); i++ {
		to := b.ribs[i].at(r)
		// The place's way counted from the middle of the gap is the one within half a turn of it.
		mid := (from + to) / 2
		t := (mid + math.Remainder(way-mid, 2*math.Pi) - from) / (to - from)
		if t > 0 && t < 1 {
			tip := b.ribs[i-1].tip() + t*(b.ribs[i].tip()-b.ribs[i-1].tip())
			return min(r/tip, 1) * 4 * t * (1 - t)
		}
		from = to
	}
	return 0
}

// ValidateBillow checks a billow's fan: each rib leads away from the hub, and each turns one way from the one before, by less than half a turn, all along.
func ValidateBillow(d *SculptDeform, field func(string) string) error {
	hub := [3]float64{}
	if d.Pos != nil {
		hub = *d.Pos
	}
	for i, v := range hub {
		if err := CheckFinite(loaderr.Join(field("pos"), i), v); err != nil {
			return err
		}
	}
	if len(d.Ribs) < 2 {
		return SculptFieldErr(field("ribs"), "billow needs at least 2 ribs, got %d", len(d.Ribs))
	}
	for i, rib := range d.Ribs {
		at := loaderr.Join(field("ribs"), i)
		if len(rib) == 0 {
			return SculptFieldErr(at, "a rib needs at least its tip [x, y]")
		}
		r := 0.0
		for j, p := range rib {
			for c := range p {
				if err := CheckFinite(loaderr.Join(at, j), p[c]); err != nil {
					return err
				}
			}
			far := math.Hypot(p[0]-hub[0], p[1]-hub[1])
			if far < r+1e-6 {
				return SculptFieldErr(loaderr.Join(at, j), "each point of a rib must be farther from pos than the one before")
			}
			r = far
		}
	}
	ribs := billowRibs(hub, d.Ribs)
	way := 0.0
	for i := 1; i < len(ribs); i++ {
		for _, c := range []billowRib{ribs[i-1], ribs[i]} {
			for _, r := range c.r {
				turn := ribs[i].at(r) - ribs[i-1].at(r)
				if math.Abs(turn) < 1e-3 || math.Abs(turn) > math.Pi || turn*way < 0 {
					return SculptFieldErr(loaderr.Join(field("ribs"), i), "ribs must go round pos one way without crossing, each less than half a turn from the one before")
				}
				way = turn
			}
		}
	}
	return nil
}
