package scenevertex

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Blender cloth's Pressure, Internal Springs and Shrinking for SimulateCloth, as the Blender manual's Cloth > Physical Properties > Pressure section describes them. The pressure difference treats the enclosed air as an ideal gas at the Pressure Scale's ambient pressure (Boyle's law) plus the uniform and hydrostatic terms the manual lists; how it moves the cloth is a position-based volume constraint (Müller et al. 2007, Position Based Dynamics; see Project).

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
	clothPascalsPerKPa      = 1000.0
)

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

type ClothPressureNorm struct {
	Uniform, Scale, targetVolume, FluidDensity float64 `json:"-" yaml:"-" xml:"-"`
	Vgroup                                     string
	Channel                                    *VwChannel `json:"-" yaml:"-" xml:"-"`
}

type ClothInternalNorm struct {
	MaxLength, MaxDiversion float64 `json:"-" yaml:"-" xml:"-"`
}

func NormalizeClothPressure(p *ClothPressure, hasInput bool) (*ClothPressureNorm, error) {
	if p == nil {
		return nil, nil
	}
	n := &ClothPressureNorm{Uniform: p.Uniform, Scale: DefaultClothPressureScale, targetVolume: p.TargetVolume, FluidDensity: p.FluidDensity, Vgroup: strings.TrimSpace(p.VGroup)}
	if p.Scale != nil {
		n.Scale = *p.Scale
	}
	for _, v := range []struct {
		name string
		v    float64
	}{{"pressure", n.Uniform}, {"pressure scale", n.Scale}, {"target volume", n.targetVolume}, {"fluid density", n.FluidDensity}} {
		if math.IsNaN(v.v) || math.IsInf(v.v, 0) {
			return nil, fmt.Errorf("clothsim: %s must be finite", v.name)
		}
	}
	if n.Scale < 0 {
		return nil, fmt.Errorf("clothsim: pressure scale must be >= 0, got %v", n.Scale)
	}
	if n.targetVolume < 0 {
		return nil, fmt.Errorf("clothsim: target volume must be >= 0 (0 holds the rest volume), got %v", n.targetVolume)
	}
	if n.Vgroup != "" {
		if !hasInput {
			return nil, errors.New("clothsim: a pressure vertex group needs an input mesh")
		}
		c, err := parseClothPressureVGroup(n.Vgroup)
		if err != nil {
			return nil, err
		}
		n.Channel = &c
	}
	return n, nil
}

// ValidateClothPressureVGroup checks a ClothPressure.VGroup channel: joint:<name> or color:r|g|b|a.
func ValidateClothPressureVGroup(s string) error {
	_, err := parseClothPressureVGroup(s)
	return err
}

func parseClothPressureVGroup(s string) (VwChannel, error) {
	c, err := ParseVWeightChannel(s)
	if err != nil || c.Kind == VwGroup {
		return VwChannel{}, fmt.Errorf("clothsim: pressure vgroup %q must be joint:<name> or color:r|g|b|a", s)
	}
	return c, nil
}

func NormalizeClothInternal(s *ClothInternalSprings) (*ClothInternalNorm, error) {
	if s == nil {
		return nil, nil
	}
	n := &ClothInternalNorm{MaxLength: s.MaxLength, MaxDiversion: DefaultClothInternalSpringMaxDiversion}
	if s.MaxDiversion != nil {
		n.MaxDiversion = *s.MaxDiversion
	}
	if n.MaxLength < 0 || math.IsNaN(n.MaxLength) || math.IsInf(n.MaxLength, 0) {
		return nil, fmt.Errorf("clothsim: internal spring max length must be >= 0 (0 is unlimited), got %v", n.MaxLength)
	}
	if !(n.MaxDiversion >= 0 && n.MaxDiversion < MaxClothInternalSpringMaxDiversion) {
		return nil, fmt.Errorf("clothsim: internal spring max diversion must be in [0, %g) degrees, got %v", MaxClothInternalSpringMaxDiversion, n.MaxDiversion)
	}
	return n, nil
}

// clothParticleWeights averages the per-vertex vgroup weights onto the welded particles.
func ClothParticleWeights(m *scenecore1.ClothMeshData) []float64 {
	n := len(m.Particles)
	sum := make([]float64, n)
	cnt := make([]int, n)
	for v, pi := range m.VertToParticle {
		sum[pi] += min(max(m.VertWeights[v], 0), 1)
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
	type edge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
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
type InternalClothPressure struct {
	norm    *ClothPressureNorm
	tris    [][3]int
	weights []float64 // per particle, nil without a vgroup
	Orient  float64   `json:"-" yaml:"-" xml:"-"` // +1 when triangles wind outward, -1 when inward
	Closed  bool      `json:"-" yaml:"-" xml:"-"`
	InitVol float64   `json:"-" yaml:"-" xml:"-"`
	RestVol float64   `json:"-" yaml:"-" xml:"-"`
	hydro   []float64
	grads   [][3]float64
	// refVol is the volume of a sphere with the cloth's rest area, the scale of each pressure step, so open sheets inflate too.
	refVol float64
}

// NewClothPressure prepares the pressure solve for the cloth mesh m at rest. The triangles' winding sets Orient, so a mesh wound inward still inflates under positive pressure.
func NewClothPressure(norm *ClothPressureNorm, m *scenecore1.ClothMeshData) *InternalClothPressure {
	n := len(m.Particles)
	cp := &InternalClothPressure{norm: norm, tris: m.ParticleTris, Orient: 1, Closed: clothMeshClosed(m.ParticleTris), grads: make([][3]float64, n)}
	if norm.Channel != nil && m.VertWeights != nil {
		cp.weights = ClothParticleWeights(m)
	}
	if norm.FluidDensity != 0 {
		cp.hydro = make([]float64, n)
	}
	if cp.Volume(m.Particles, false) < 0 {
		cp.Orient = -1
	}
	cp.RestVol = cp.Orient * cp.Volume(m.Particles, true)
	cp.InitVol = cp.RestVol
	if norm.targetVolume > 0 {
		cp.InitVol = norm.targetVolume
	}
	area := 0.0
	for _, t := range m.ParticleTris {
		p := m.Particles
		c := scenecore3.Cross3(scenecore3.Sub3(p[t[1]], p[t[0]]), scenecore3.Sub3(p[t[2]], p[t[0]]))
		area += 0.5 * math.Sqrt(scenecore3.Dot3(c, c))
	}
	// A sphere of surface area A has radius sqrt(A/(4*pi)) and volume A^1.5/(6*sqrt(pi)).
	cp.refVol = math.Pow(area, 1.5) / (6 * math.Sqrt(math.Pi))
	return cp
}

// triWeights returns the pressure weights of triangle t's corners and whether the triangle takes part: without a vertex group every triangle does at full weight, and with one a triangle with a zero-weight corner is left out of both the pressure and the volume, as the manual's Pressure Vertex Group describes.
func (cp *InternalClothPressure) triWeights(t [3]int) ([3]float64, bool) {
	if cp.weights == nil {
		return [3]float64{1, 1, 1}, true
	}
	w := [3]float64{cp.weights[t[0]], cp.weights[t[1]], cp.weights[t[2]]}
	return w, w[0] > 0 && w[1] > 0 && w[2] > 0
}

// pressure returns the pressure difference between inside and outside in kPa, positive pushing out, and, with a fluid density, the extra hydrostatic pressure at each particle (nil without one).
//
// The air inside is an ideal gas at the ambient pressure Scale when the volume is at its target, so at volume V it is at Scale*target/V and pushes out by Scale*(target/V - 1); Uniform adds Uniform*Scale. The ratio is capped at clothPressureClampExtra so a collapsed or inverted mesh pushes back hard but finitely. A mesh without a rest volume, such as a flat sheet, has no volume term.
//
// Fluid of density rho (kg/l) inside weighs on the walls with rho*g*depth below its top surface, the highest particle against gravity; a negative density makes it the buoyancy of fluid outside. gravity is the signed acceleration along y in m/s^2.
func (cp *InternalClothPressure) pressure(pos [][3]float64, gravity float64) (float64, []float64) {
	n := cp.norm
	diff := n.Uniform
	if cp.InitVol > clothPressureEpsilon*cp.refVol {
		v := cp.Orient * cp.Volume(pos, true)
		ratio := clothPressureClampExtra
		if v > 0 {
			ratio = min(cp.InitVol/v, clothPressureClampExtra)
		}
		diff += ratio - 1
	}
	diff *= n.Scale
	if cp.hydro == nil || gravity == 0 {
		return diff, nil
	}
	// The fluid's top is the particle furthest against gravity, where gravity*y is smallest; the pressure grows along gravity from there.
	top := math.Inf(1)
	for _, p := range pos {
		top = min(top, gravity*p[1])
	}
	k := n.FluidDensity * clothFluidDensityScale / clothPascalsPerKPa
	for i, p := range pos {
		cp.hydro[i] = k * (gravity*p[1] - top)
	}
	return diff, cp.hydro
}

// ClothHash01 maps key and salt to a deterministic value in [0, 1) with the public-domain SplitMix64 finaliser (Steele, Lea and Flood 2014), for jitter that must not depend on a random source.
func ClothHash01(key, salt uint64) float64 {
	z := key*0x9e3779b97f4a7c15 + salt + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return float64(z>>11) / (1 << 53)
}

// volume sums the signed tetrahedra from the particles' centroid to each weighted triangle, oriented outward. The centroid makes an open mesh's volume translation-invariant; on a closed mesh it equals the enclosed volume.
func (cp *InternalClothPressure) Volume(pos [][3]float64, weighted bool) float64 {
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
		a, b, d := scenecore3.Sub3(pos[t[0]], c), scenecore3.Sub3(pos[t[1]], c), scenecore3.Sub3(pos[t[2]], c)
		vol6 += scenecore3.Dot3(a, scenecore3.Cross3(b, d))
	}
	return vol6 / 6
}

// project moves the particles once along the volume gradient by the pressure at each, as one Gauss-Seidel step of a PBD volume constraint. Blender integrates pressure * area * normal as a force against soft springs; PBD distance constraints are close to inextensible against forces, so the pressure instead asks for a volume change of clothPressureCompliance * pressure of the cloth's reference volume per iteration, capped at clothPressureMaxStep, and the distance constraints push back by the cloth's stiffness; scale, how much stiffer they are per sweep than at clothsim's six sweeps per substep, multiplies both so that a balloon settles at the same size.
func (cp *InternalClothPressure) Project(pos [][3]float64, invMass []float64, gravity, scale float64) {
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
		cr := scenecore3.Cross3(scenecore3.Sub3(pos[t[1]], pos[t[0]]), scenecore3.Sub3(pos[t[2]], pos[t[0]]))
		for k, vi := range t {
			s := cp.Orient * w[k] / 6
			grads[vi][0] += cr[0] * s
			grads[vi][1] += cr[1] * s
			grads[vi][2] += cr[2] * s
		}
	}
	denom := 0.0
	for i, g := range grads {
		denom += invMass[i] * scenecore3.Dot3(g, g)
	}
	if denom <= 1e-18 {
		return
	}
	base := cp.refVol / denom
	common := scenesculpt.ClampF64(clothPressureCompliance*diff, -clothPressureMaxStep, clothPressureMaxStep) * scale
	// Air pressure inside a closed mesh pushes on every wall and so cannot move it as a whole; a vertex group leaves the push one-sided, so on a closed mesh the common pressure's net displacement is taken back out. On an open sheet the net push is real, like wind on a sail, and the hydrostatic part keeps the fluid's weight.
	var drift [3]float64
	if cp.Closed && cp.weights != nil {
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
			k = scenesculpt.ClampF64(clothPressureCompliance*(diff+hydro[i]), -clothPressureMaxStep, clothPressureMaxStep) * scale
		}
		s := k * base * invMass[i]
		pos[i][0] += g[0]*s - drift[0]
		pos[i][1] += g[1]*s - drift[1]
		pos[i][2] += g[2]*s - drift[2]
	}
}
