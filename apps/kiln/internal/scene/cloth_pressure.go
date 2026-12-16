package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// Blender cloth's Pressure, Internal Springs and Shrinking for SimulateCloth. The pressure difference follows Blender's cloth_calc_force; how it moves the cloth is PBD's volume constraint (see project).

const (
	DefaultClothPressureScale              = 1.0
	DefaultClothInternalSpringMaxDiversion = 45.0
	MaxClothInternalSpringMaxDiversion     = 90.0
	MinClothShrink                         = -1.0
	MaxClothShrink                         = 1.0

	clothPressureCompliance = 0.01
	clothPressureMaxStep    = 0.02
	clothPressureClampExtra = 200.0
	clothPressureEpsilon    = 1e-6
	clothFluidDensityScale  = 1000.0 // kg/l to kg/m^3
)

const clothConstraintInternal = clothConstraintBending + 1

// ClothPressure is Blender cloth's Pressure panel. A non-nil ClothSimOptions.Pressure turns it on, which, as in Blender, also holds the mesh at its rest (or target) volume.
type ClothPressure struct {
	// Uniform is Blender's Pressure: a constant pressure difference between inside and outside; positive inflates.
	Uniform float64
	// Scale is Blender's Pressure Scale (pressure_factor), multiplying both the volume term and Uniform (default 1 when nil).
	Scale *float64
	// TargetVolume is Blender's Target Volume in cubic metres; 0 holds the rest volume.
	TargetVolume float64
	// FluidDensity is Blender's Fluid Density in kg/l: positive is fluid inside pulling the bottom out, negative is buoyancy from fluid outside.
	FluidDensity float64
	// VGroup weights the pressure per vertex: joint:<name> or color:r|g|b|a of the input mesh. A triangle with a zero-weight corner gets no pressure and leaves the volume, as in Blender.
	VGroup string
}

// ClothInternalSprings is Blender cloth's Internal Springs: each vertex is tied to the vertex across the inside of a closed mesh, found by a ray along its inward normal.
type ClothInternalSprings struct {
	// MaxLength caps a spring's length in metres; 0 is unlimited.
	MaxLength float64
	// MaxDiversion is the cone half-angle in degrees by which each ray is deterministically jittered off the inward normal (default 45 when nil).
	MaxDiversion *float64
}

// ClothPressureStats reports the pressure solve.
type ClothPressureStats struct {
	Uniform      float64 `json:"uniform"`
	Scale        float64 `json:"scale"`
	FluidDensity float64 `json:"fluidDensity,omitempty"`
	VGroup       string  `json:"vgroup,omitempty"`
	// Closed reports a watertight mesh; on an open one the volume is measured from the cloth's centroid and only approximate.
	Closed       bool    `json:"closed"`
	RestVolume   float64 `json:"restVolume"`
	TargetVolume float64 `json:"targetVolume"`
	FinalVolume  float64 `json:"finalVolume"`
}

type clothPressureNorm struct {
	uniform, scale, targetVolume, fluidDensity float64
	vgroup                                     string
	channel                                    *vwChannel
}

type clothInternalNorm struct {
	maxLength, maxDiversion float64
}

func normalizeClothPressure(p *ClothPressure, hasInput bool) (*clothPressureNorm, error) {
	if p == nil {
		return nil, nil
	}
	n := &clothPressureNorm{uniform: p.Uniform, scale: DefaultClothPressureScale, targetVolume: p.TargetVolume, fluidDensity: p.FluidDensity, vgroup: strings.TrimSpace(p.VGroup)}
	if p.Scale != nil {
		n.scale = *p.Scale
	}
	for _, v := range []struct {
		name string
		v    float64
	}{{"pressure", n.uniform}, {"pressure scale", n.scale}, {"target volume", n.targetVolume}, {"fluid density", n.fluidDensity}} {
		if math.IsNaN(v.v) || math.IsInf(v.v, 0) {
			return nil, fmt.Errorf("clothsim: %s must be finite", v.name)
		}
	}
	if n.scale < 0 {
		return nil, fmt.Errorf("clothsim: pressure scale must be >= 0, got %v", n.scale)
	}
	if n.targetVolume < 0 {
		return nil, fmt.Errorf("clothsim: target volume must be >= 0 (0 holds the rest volume), got %v", n.targetVolume)
	}
	if n.vgroup != "" {
		if !hasInput {
			return nil, errors.New("clothsim: a pressure vertex group needs an input mesh")
		}
		c, err := parseClothPressureVGroup(n.vgroup)
		if err != nil {
			return nil, err
		}
		n.channel = &c
	}
	return n, nil
}

// ValidateClothPressureVGroup checks a ClothPressure.VGroup channel: joint:<name> or color:r|g|b|a.
func ValidateClothPressureVGroup(s string) error {
	_, err := parseClothPressureVGroup(s)
	return err
}

func parseClothPressureVGroup(s string) (vwChannel, error) {
	c, err := parseVWeightChannel(s)
	if err != nil || c.kind == vwGroup {
		return vwChannel{}, fmt.Errorf("clothsim: pressure vgroup %q must be joint:<name> or color:r|g|b|a", s)
	}
	return c, nil
}

func normalizeClothInternal(s *ClothInternalSprings) (*clothInternalNorm, error) {
	if s == nil {
		return nil, nil
	}
	n := &clothInternalNorm{maxLength: s.MaxLength, maxDiversion: DefaultClothInternalSpringMaxDiversion}
	if s.MaxDiversion != nil {
		n.maxDiversion = *s.MaxDiversion
	}
	if n.maxLength < 0 || math.IsNaN(n.maxLength) || math.IsInf(n.maxLength, 0) {
		return nil, fmt.Errorf("clothsim: internal spring max length must be >= 0 (0 is unlimited), got %v", n.maxLength)
	}
	if !(n.maxDiversion >= 0 && n.maxDiversion < MaxClothInternalSpringMaxDiversion) {
		return nil, fmt.Errorf("clothsim: internal spring max diversion must be in [0, %g) degrees, got %v", MaxClothInternalSpringMaxDiversion, n.maxDiversion)
	}
	return n, nil
}

// clothParticleWeights averages the per-vertex vgroup weights onto the welded particles.
func clothParticleWeights(m *clothMeshData) []float64 {
	n := len(m.particles)
	sum := make([]float64, n)
	cnt := make([]int, n)
	for v, pi := range m.vertToParticle {
		sum[pi] += min(max(m.vertWeights[v], 0), 1)
		cnt[pi]++
	}
	for i := range sum {
		if cnt[i] > 0 {
			sum[i] /= float64(cnt[i])
		}
	}
	return sum
}

// clothMeshClosed reports whether every triangle edge is shared by exactly two triangles.
func clothMeshClosed(tris [][3]int) bool {
	type edge struct{ a, b int }
	count := make(map[edge]int, len(tris)*3/2)
	for _, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			count[edge{a, b}]++
		}
	}
	for _, c := range count {
		if c != 2 {
			return false
		}
	}
	return len(count) > 0
}

// clothPressure holds the per-run pressure state.
type clothPressure struct {
	norm    *clothPressureNorm
	tris    [][3]int
	weights []float64 // per particle, nil without a vgroup
	orient  float64   // +1 when triangles wind outward, -1 when inward
	closed  bool
	initVol float64
	restVol float64
	hydro   []float64
	grads   [][3]float64
	// refVol is the volume of a sphere with the cloth's rest area, the scale of each pressure step, so open sheets inflate too.
	refVol float64
}

// triWeights is Blender's cloth_get_pressure_weights: false skips a triangle with a zero-weight corner.
func (cp *clothPressure) triWeights(t [3]int) ([3]float64, bool) {
	if cp.weights == nil {
		return [3]float64{1, 1, 1}, true
	}
	w := [3]float64{cp.weights[t[0]], cp.weights[t[1]], cp.weights[t[2]]}
	if w[0] == 0 || w[1] == 0 || w[2] == 0 {
		return w, false
	}
	return w, true
}

// volume sums the signed tetrahedra from the particles' centroid to each weighted triangle, oriented outward. The centroid makes an open mesh's volume translation-invariant; on a closed mesh it equals the enclosed volume.
func (cp *clothPressure) volume(pos [][3]float64, weighted bool) float64 {
	var c [3]float64
	for _, p := range pos {
		c[0] += p[0]
		c[1] += p[1]
		c[2] += p[2]
	}
	inv := 1 / float64(len(pos))
	c = [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
	vol6 := 0.0
	for _, t := range cp.tris {
		if weighted {
			if _, ok := cp.triWeights(t); !ok {
				continue
			}
		}
		a, b, d := sub3(pos[t[0]], c), sub3(pos[t[1]], c), sub3(pos[t[2]], c)
		vol6 += dot3(a, cross3(b, d))
	}
	return vol6 / 6
}

func newClothPressure(norm *clothPressureNorm, m *clothMeshData) *clothPressure {
	cp := &clothPressure{norm: norm, tris: m.particleTris, orient: 1, closed: clothMeshClosed(m.particleTris)}
	if norm.channel != nil {
		cp.weights = clothParticleWeights(m)
	}
	if cp.volume(m.particles, false) < 0 {
		cp.orient = -1
	}
	cp.restVol = cp.orient * cp.volume(m.particles, true)
	cp.initVol = cp.restVol
	if norm.targetVolume > 0 {
		cp.initVol = norm.targetVolume
	}
	if norm.fluidDensity != 0 {
		cp.hydro = make([]float64, len(m.particles))
	}
	cp.grads = make([][3]float64, len(m.particles))
	area := 0.0
	for _, t := range m.particleTris {
		cr := cross3(sub3(m.particles[t[1]], m.particles[t[0]]), sub3(m.particles[t[2]], m.particles[t[0]]))
		area += 0.5 * math.Sqrt(dot3(cr, cr))
	}
	cp.refVol = math.Pow(area, 1.5) / (6 * math.Sqrt(math.Pi))
	return cp
}

// pressure is Blender's pressure difference (cloth_calc_force in SIM_mass_spring.cc): the volume term V_target / V - 1, clamped to |pressure| + 200, plus the uniform pressure, times the pressure scale, less the area-weighted mean of the hydrostatic field it fills into cp.hydro.
func (cp *clothPressure) pressure(pos [][3]float64, gravity float64) (float64, []float64) {
	n := cp.norm
	diff := 0.0
	volumeFactor := 1.0
	if cp.initVol > clothPressureEpsilon {
		if vol := cp.orient * cp.volume(pos, true); math.Abs(vol) > 1e-12 {
			volumeFactor = cp.initVol / vol
			diff = min(volumeFactor-1, math.Abs(n.uniform)+clothPressureClampExtra)
		}
	}
	diff = (diff + n.uniform) * n.scale
	if n.fluidDensity == 0 {
		return diff, nil
	}
	density := n.fluidDensity * clothFluidDensityScale
	g := [3]float64{0, gravity, 0}
	if density > 0 {
		// Fluid inside keeps its mass as the volume changes. Blender also subtracts the cloth's average acceleration from gravity here; against PBD's collision projections that feedback spikes on contact and tips the cloth over, so it is left out.
		density *= volumeFactor
	}
	grad := [3]float64{g[0] * density, g[1] * density, g[2] * density}
	hydro := cp.hydro
	for i, p := range pos {
		hydro[i] = dot3(p, grad)
	}
	total, area := 0.0, 0.0
	for _, t := range cp.tris {
		w, ok := cp.triWeights(t)
		if !ok {
			continue
		}
		cr := cross3(sub3(pos[t[1]], pos[t[0]]), sub3(pos[t[2]], pos[t[0]]))
		a := 0.5 * math.Sqrt(dot3(cr, cr))
		total += (hydro[t[0]]*w[0] + hydro[t[1]]*w[1] + hydro[t[2]]*w[2]) * a / 3
		area += a
	}
	if area > 0 {
		diff -= total / area
	}
	return diff, hydro
}

// project moves the particles once along the volume gradient by the pressure at each, as one Gauss-Seidel step of a PBD volume constraint. Blender integrates pressure * area * normal as a force against soft springs; PBD distance constraints are close to inextensible against forces, so the pressure instead asks for a volume change of clothPressureCompliance * pressure of the cloth's reference volume per iteration, capped at clothPressureMaxStep, and the distance constraints push back by the cloth's stiffness.
func (cp *clothPressure) project(pos [][3]float64, invMass []float64, gravity float64) {
	diff, hydro := cp.pressure(pos, gravity)
	if hydro == nil && math.Abs(diff) <= clothPressureEpsilon {
		return
	}
	grads := cp.grads
	clear(grads)
	for _, t := range cp.tris {
		w, ok := cp.triWeights(t)
		if !ok {
			continue
		}
		// The volume gradient at a corner is area * normal / 3, which is cr / 6.
		cr := cross3(sub3(pos[t[1]], pos[t[0]]), sub3(pos[t[2]], pos[t[0]]))
		for k, vi := range t {
			s := cp.orient * w[k] / 6
			grads[vi][0] += cr[0] * s
			grads[vi][1] += cr[1] * s
			grads[vi][2] += cr[2] * s
		}
	}
	denom := 0.0
	for i, g := range grads {
		denom += invMass[i] * dot3(g, g)
	}
	if denom <= 1e-18 {
		return
	}
	base := cp.refVol / denom
	common := clampF64(clothPressureCompliance*diff, -clothPressureMaxStep, clothPressureMaxStep)
	// Air pressure inside a closed mesh pushes on every wall and so cannot move it as a whole; a vertex group leaves the push one-sided, so on a closed mesh the common pressure's net displacement is taken back out. On an open sheet the net push is real, like wind on a sail, and the hydrostatic part keeps the fluid's weight.
	var drift [3]float64
	if cp.closed && cp.weights != nil {
		mass := 0.0
		for i, g := range grads {
			if invMass[i] == 0 {
				continue
			}
			drift[0] += g[0]
			drift[1] += g[1]
			drift[2] += g[2]
			mass += 1 / invMass[i]
		}
		if mass > 0 {
			s := common * base / mass
			drift = [3]float64{drift[0] * s, drift[1] * s, drift[2] * s}
		}
	}
	for i, g := range grads {
		if invMass[i] == 0 {
			continue
		}
		k := common
		if hydro != nil {
			k = clampF64(clothPressureCompliance*(diff+hydro[i]), -clothPressureMaxStep, clothPressureMaxStep)
		}
		s := k * base * invMass[i]
		pos[i][0] += g[0]*s - drift[0]
		pos[i][1] += g[1]*s - drift[1]
		pos[i][2] += g[2]*s - drift[2]
	}
}

// buildClothInternalSprings is Blender's cloth_build_internal_springs: a ray from each particle along its inward normal, jittered by a per-vertex hash within maxDiversion, ties it to the nearest corner of the first triangle it hits whose outward normal faces along the ray.
func buildClothInternalSprings(m *clothMeshData, existing []clothConstraint, cfg *clothInternalNorm) []clothConstraint {
	pts := m.particles
	tris := make([][3][3]float64, len(m.particleTris))
	normals := make([][3]float64, len(pts))
	vol6 := 0.0
	for i, t := range m.particleTris {
		tris[i] = [3][3]float64{pts[t[0]], pts[t[1]], pts[t[2]]}
		cr := cross3(sub3(pts[t[1]], pts[t[0]]), sub3(pts[t[2]], pts[t[0]]))
		for _, v := range t {
			normals[v] = [3]float64{normals[v][0] + cr[0], normals[v][1] + cr[1], normals[v][2] + cr[2]}
		}
		vol6 += dot3(pts[t[0]], cross3(pts[t[1]], pts[t[2]]))
	}
	orient := 1.0
	if vol6 < 0 {
		orient = -1
	}
	lo, hi := pts[0], pts[0]
	for _, p := range pts {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	d := sub3(hi, lo)
	tmin := 1e-6 * math.Max(math.Sqrt(dot3(d, d)), 1e-9)
	tmax := math.Inf(1)
	if cfg.maxLength > 0 {
		tmax = cfg.maxLength
	}
	bvh := newSurfaceBVH(tris)
	type edgeKey struct{ a, b int }
	seen := make(map[edgeKey]bool, len(existing))
	for _, c := range existing {
		seen[edgeKey{c.a, c.b}] = true
	}
	jitter := math.Sin(cfg.maxDiversion * math.Pi / 180)
	var out []clothConstraint
	for i, p := range pts {
		nl := math.Sqrt(dot3(normals[i], normals[i]))
		if nl <= 1e-12 {
			continue
		}
		dir := [3]float64{-orient * normals[i][0] / nl, -orient * normals[i][1] / nl, -orient * normals[i][2] / nl}
		if jitter > 0 {
			off := [3]float64{0.5 - clothHash01(uint64(i), 0), 0.5 - clothHash01(uint64(i), 1), 0.5 - clothHash01(uint64(i), 2)}
			if ol := math.Sqrt(dot3(off, off)); ol > 1e-12 {
				s := jitter / ol
				dir = [3]float64{dir[0] + off[0]*s, dir[1] + off[1]*s, dir[2] + off[2]*s}
				dl := math.Sqrt(dot3(dir, dir))
				dir = [3]float64{dir[0] / dl, dir[1] / dl, dir[2] / dl}
			}
		}
		ti, t, ok := bvh.closestHit(p, dir, tmin, tmax, -1)
		if !ok {
			continue
		}
		tri := m.particleTris[ti]
		cr := cross3(sub3(pts[tri[1]], pts[tri[0]]), sub3(pts[tri[2]], pts[tri[0]]))
		if orient*dot3(cr, dir) <= 0 {
			continue
		}
		hit := [3]float64{p[0] + dir[0]*t, p[1] + dir[1]*t, p[2] + dir[2]*t}
		target, best := -1, math.Inf(1)
		for _, v := range tri {
			dv := sub3(pts[v], hit)
			if l := dot3(dv, dv); l < best {
				best, target = l, v
			}
		}
		if target == i {
			continue
		}
		a, b := min(i, target), max(i, target)
		if seen[edgeKey{a, b}] {
			continue
		}
		dv := sub3(pts[b], pts[a])
		l := math.Sqrt(dot3(dv, dv))
		if l <= 1e-12 {
			continue
		}
		seen[edgeKey{a, b}] = true
		out = append(out, clothConstraint{a: a, b: b, restLength: l, kind: clothConstraintInternal})
	}
	return out
}

// clothHash01 is a deterministic hash of (i, k) into [0, 1), standing in for Blender's BLI_hash_int_01.
func clothHash01(i, k uint64) float64 {
	h := i*0x9e3779b97f4a7c15 ^ (k+1)*0xbf58476d1ce4e5b9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(1<<53)
}
