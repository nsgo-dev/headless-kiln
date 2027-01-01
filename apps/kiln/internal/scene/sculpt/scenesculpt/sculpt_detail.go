package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// SculptDetail is one surface-detail layer of a document, blend group or primitive: a noise, cellular or stripe pattern n in [-1, 1] that moves the surface along its normal by Amplitude * n, raising it where n is positive, optionally only inside Region with an edge Falloff wide.
type SculptDetail struct {
	Type       string        `yaml:"type"`       // fbm, ridged, stripes, voronoi or cracks
	Amplitude  float64       `yaml:"amplitude"`  // metres, > 0 and at most Scale/2
	Scale      float64       `yaml:"scale"`      // metres, the feature wavelength: one noise lattice cell or one stripe period (mutually exclusive with Frequency)
	Frequency  *float64      `yaml:"frequency"`  // cycles per metre, alternative to Scale (scale = 1 / frequency)
	Octaves    *int          `yaml:"octaves"`    // multi-octave types (fbm, ridged, voronoi, cracks), 1..6; default 3 for fbm/ridged, 1 for voronoi/cracks
	Lacunarity *float64      `yaml:"lacunarity"` // multi-octave types only, frequency multiplier per octave, > 1, default 2
	Gain       *float64      `yaml:"gain"`       // multi-octave types only, amplitude multiplier per octave, in (0, 1], default 0.5
	Seed       int64         `yaml:"seed"`       // default 0
	Dir        *[3]float64   `yaml:"dir"`        // stripes only, required there: the direction the stripes vary along
	Ridge      bool          `yaml:"ridge"`      // sharpen into ridges/creases (fbm, stripes, voronoi)
	Invert     bool          `yaml:"invert"`     // negate the pattern so bumps/ridges become recessed pores/cracks/grooves
	Layer      string        `yaml:"layer"`      // mesh (default, or both): the meshed surface moves; normal: only the baked normal map carries it
	Region     *SculptRegion `yaml:"region"`     // optional mask, 1 inside the shape
	Falloff    *float64      `yaml:"falloff"`    // metres, the region's edge width; defaults to Scale, and needs Region
	// Flow aligns the pattern with a direction field instead of the frame's axes: noise and cellular patterns stretch Stretch times along it, and stripes change along it.
	Flow    *SculptFlow `yaml:"flow"`
	Stretch *float64    `yaml:"stretch"` // fbm, ridged, voronoi and cracks with flow only: 1..16, default 4
}

// SculptFlow is the direction field a detail layer follows, exactly one of: Tube, the centre line of the tube primitive the layer belongs to; Axis, a fixed direction; Toward, the direction toward a point. Axis and Toward are in the frame the layer is evaluated in.
type SculptFlow struct {
	Tube   bool        `yaml:"tube"`
	Axis   *[3]float64 `yaml:"axis"`
	Toward *[3]float64 `yaml:"toward"`
}

// SculptRegion is the shape a detail layer is masked to: a sphere, ellipsoid, capsule or box with the keys a primitive of that shape takes, in the frame the layer is evaluated in.
type SculptRegion struct {
	Shape   string     `yaml:"shape"`
	Pos     [3]float64 `yaml:"pos"`
	Radius  float64    `yaml:"radius"`
	RadiusB float64    `yaml:"radiusB"`
	Radii   [3]float64 `yaml:"radii"`
	Size    [3]float64 `yaml:"size"`
	Round   float64    `yaml:"round"`
	A       [3]float64 `yaml:"a"`
	B       [3]float64 `yaml:"b"`
	Rot     [3]float64 `yaml:"rot"`
}

// SculptMaxDetailLayers is the most detail layers one primitive or group carries.
const SculptMaxDetailLayers = 4

// Detail layer kinds.
const (
	detailFBM = iota
	detailRidged
	detailStripes
	detailVoronoi
	detailCracks
)

// Flow kinds of a detail layer.
const (
	flowNone = iota
	flowAxis
	flowToward
	flowTube
)

// Limits and defaults of a flow's stretch.
const (
	sculptFlowMaxStretch     = 16
	sculptFlowDefaultStretch = 4
)

// sculptDetailMaxOctaves is the most octaves an fbm, ridged, voronoi or cracks layer sums.
const sculptDetailMaxOctaves = 6

// detailLayer is one compiled detail layer, in the units of its frame: amp and scale as written, inv = 1/scale, octaves/lacunarity/gain for multi-octave sums, seeds one lattice seed per octave, dir the unit stripe direction, ridge/invert modifiers, region the mask shape (nil for none) and falloff its edge width.
type detailLayer struct {
	Kind       uint8 `json:"-" yaml:"-" xml:"-"`
	amp        float64
	Scale      float64 `json:"-" yaml:"-" xml:"-"`
	inv        float64
	Octaves    int
	Lacunarity float64 `json:"-" yaml:"-" xml:"-"`
	gain       float64
	seeds      [sculptDetailMaxOctaves]uint64
	dir        [3]float64
	ridge      bool
	invert     bool
	Region     *CompiledPrim `json:"-" yaml:"-" xml:"-"`
	Falloff    float64       `json:"-" yaml:"-" xml:"-"`
	// normal marks a layer: normal, which only the baked normal map carries (BakeSculptNormals).
	Normal bool `json:"-" yaml:"-" xml:"-"`
	// flow is the direction field the pattern follows (flowNone for the frame's axes): fdir is a flowAxis's unit direction or a flowToward's point, fr a flowToward's reference radius, squash the inverse of the stretch along the flow, and tube a flowTube's centre line with arc, the length along it at each sub-segment's start, in sculpt units.
	flow   uint8
	Fdir   [3]float64 `json:"-" yaml:"-" xml:"-"`
	fr     float64
	squash float64
	tube   *compiledTube
	Arc    []float64 `json:"-" yaml:"-" xml:"-"`
}

// compiledDetail is the detail layers of one primitive or group and the frame they are evaluated in: a sculpt-space point p is at R^T (p - origin) / s in the frame, so a primitive's detail moves, turns and scales with it (and with its repeat copy); a mirrored primitive is displaced once after the hard union with its reflection, at the point folded onto its own side of the plane (primDistanceSegs), so the reflection carries exactly the reflected detail. A group's frame is sculpt space itself, with the noise point folded to |p| on fold, the document's mirror axis (-1 for none), so a mirrored sculpt keeps a symmetric surface. amp is the most the mesh layers can move the surface in sculpt units, s times the sum of their amplitudes, and allAmp the same over every layer, the normal layers included.
type CompiledDetail struct {
	Layers  []detailLayer `json:"-" yaml:"-" xml:"-"`
	Origin  [3]float64    `json:"-" yaml:"-" xml:"-"`
	rotated bool
	rot     [3][3]float64
	S       float64 `json:"-" yaml:"-" xml:"-"`
	fold    int
	Amp     float64
	allAmp  float64
}

// local maps the sculpt-space point (x, y, z) into the detail's frame. With fold, the point is first folded in sculpt space onto the side of the mirror plane the frame's origin lies on (the positive side for an origin on the plane), so both halves of a mirrored sculpt read the same pattern.
func (c *CompiledDetail) Local(x, y, z float64) [3]float64 {
	p := [3]float64{x, y, z}
	if c.fold >= 0 {
		p[c.fold] = math.Abs(p[c.fold])
		if c.Origin[c.fold] < 0 {
			p[c.fold] = -p[c.fold]
		}
	}
	d := [3]float64{p[0] - c.Origin[0], p[1] - c.Origin[1], p[2] - c.Origin[2]}
	if c.rotated {
		r := &c.rot
		d = [3]float64{r[0][0]*d[0] + r[1][0]*d[1] + r[2][0]*d[2], r[0][1]*d[0] + r[1][1]*d[1] + r[2][1]*d[2], r[0][2]*d[0] + r[1][2]*d[1] + r[2][2]*d[2]}
	}
	if c.S != 1 {
		d = Scale3(d, 1/c.S)
	}
	return d
}

// displace is the distance d at (x, y, z) moved by the mesh layers, and the normal layers too when normals is set: d - s * sum of amp * mask * n, so a positive n raises the surface. Without normals, a detail of normal layers only returns d itself.
func (c *CompiledDetail) Displace(d, x, y, z float64, normals bool) float64 {
	if !normals && c.Amp == 0 {
		return d
	}
	lp := c.Local(x, y, z)
	var sum float64
	for i := range c.Layers {
		l := &c.Layers[i]
		if l.Normal && !normals {
			continue
		}
		m := 1.0
		if l.Region != nil {
			dr := EvalPrim(l.Region, lp[0], lp[1], lp[2])
			if dr >= l.Falloff {
				continue
			}
			if dr > 0 {
				t := dr / l.Falloff
				m = 1 - t*t*(3-2*t)
			}
		}
		sum += l.amp * m * l.At(lp, x, y, z, c.S)
	}
	return d - c.S*sum
}

// reach is how far the layers can move the surface anywhere in the ball of radius r about (x, y, z): the sum of the amplitudes of the layers whose region the ball can reach, in sculpt units. It is a hard bound, since every layer's n is clamped to [-1, 1] and its mask to [0, 1], so an interval bound widened by it holds without any assumption on how fast the noise changes.
func (c *CompiledDetail) Reach(x, y, z, r float64, normals bool) float64 {
	if !normals && c.Amp == 0 {
		return 0
	}
	lp := c.Local(x, y, z)
	lr := r / c.S
	var a float64
	for i := range c.Layers {
		l := &c.Layers[i]
		if l.Normal && !normals {
			continue
		}
		if l.Region != nil {
			if lo, _ := PrimInterval(l.Region, lp[0], lp[1], lp[2], lr); lo >= l.Falloff+SculptMargin(l.Falloff) {
				continue
			}
		}
		a += l.amp
	}
	return a * c.S
}

// MaxReach is how far the layers can move the surface anywhere: the sum of the amplitudes, in sculpt units, of the mesh layers, and of the normal layers too when normals is set.
func (c *CompiledDetail) MaxReach(normals bool) float64 {
	if normals {
		return c.allAmp
	}
	return c.Amp
}

// Finest is the wavelength of the layer's finest octave in the units of its frame; ridged stripes peak twice per period, so theirs is half the scale.
func (l *detailLayer) Finest() float64 {
	if l.Kind == detailStripes && l.ridge {
		return l.Scale / 2
	}
	return l.Scale / math.Pow(2, float64(l.Octaves-1))
}

// MinTexels is how many texels a map needs across Finest to carry the layer.
func (l *detailLayer) MinTexels() float64 {
	if l.Kind == detailStripes {
		return SculptStripeMinTexels
	}
	return SculptNormalMinTexels
}

// Stripes reports whether the layer is a stripes layer, which ForTexels fades.
func (l *detailLayer) Stripes() bool { return l.Kind == detailStripes }

// ForTexels is the detail as a map with texels of the given size in sculpt units samples it: the detail itself, or a copy whose stripes are lowered smoothly from SculptStripeMinTexels texels apart down to nothing at SculptStripeGoneTexels.
func (c *CompiledDetail) ForTexels(texel float64) *CompiledDetail {
	cp := c
	for i := range c.Layers {
		l := &c.Layers[i]
		if !l.Stripes() || texel <= 0 {
			continue
		}
		t := (l.Finest()*c.S/texel - SculptStripeGoneTexels) / (SculptStripeMinTexels - SculptStripeGoneTexels)
		if t >= 1 {
			continue
		}
		if cp == c {
			dup := *c
			dup.Layers = slices.Clone(c.Layers)
			cp = &dup
		}
		t = max(0, t)
		cp.Layers[i].amp = l.amp * t * t * (3 - 2*t)
	}
	return cp
}

// value is the layer's pattern at the frame point p without a flow, clamped to [-1, 1].
func (l *detailLayer) Value(p [3]float64) float64 { return l.pattern(p, scenecore3.Dot3(p, l.dir)) }

// at is the layer's pattern at the frame point lp, which is (x, y, z) in sculpt space and s the frame's scale, through its flow when it has one.
func (l *detailLayer) At(lp [3]float64, x, y, z, s float64) float64 {
	if l.flow == flowNone {
		return l.Value(lp)
	}
	q, along := l.flowMap(lp, x, y, z, s)
	return l.pattern(q, along)
}

// pattern is the layer's pattern at the noise point p, or for stripes at the position along their direction, clamped to [-1, 1].
func (l *detailLayer) pattern(p [3]float64, along float64) float64 {
	var n float64
	switch l.Kind {
	case detailStripes:
		n = math.Sin(2 * math.Pi * along * l.inv)
		if l.ridge {
			n = 1 - 2*math.Abs(n)
		}
	case detailRidged:
		n = 1 - 2*math.Abs(l.fbm(p))
	case detailVoronoi:
		n = l.voronoiSum(p, l.ridge)
	case detailCracks:
		n = l.voronoiSum(p, true)
	default:
		n = l.fbm(p)
		if l.ridge {
			n = 1 - 2*math.Abs(n)
		}
	}
	n = max(-1, min(1, n))
	if l.invert {
		n = -n
	}
	return n
}

// flowMap maps the frame point lp, (x, y, z) in sculpt space, into the coordinates the layer's flow gives it: the noise point q, whose distance along the flow is squashed by the stretch so the pattern stretches along it, and along, the position along the flow that stripes change with, both in frame units. An axis keeps the frame's coordinates and squashes the one along it. Toward a point, along is the distance to the point and q the direction to it scaled to the reference radius fr, plus the distance's change from fr squashed, so the pattern runs out from the point; within fr/4 of the point q stops at 4 times the distance, which keeps the map's slope at most 4. Along a tube, along is the length along its centre line to the point's projection on the nearest sub-segment, and q the point's offset from the centre line on the side vector and the binormal there, with along squashed.
func (l *detailLayer) flowMap(lp [3]float64, x, y, z, s float64) ([3]float64, float64) {
	switch l.flow {
	case flowAxis:
		u := scenecore3.Dot3(lp, l.Fdir)
		return scenecore3.Vec3Add(lp, Scale3(l.Fdir, (l.squash-1)*u)), u
	case flowToward:
		v := scenecore3.Sub3(lp, l.Fdir)
		r := Norm3(v)
		if r < 1e-12 {
			return l.Fdir, 0
		}
		rho := min(l.fr+(r-l.fr)*l.squash, 4*r)
		return scenecore3.Vec3Add(l.Fdir, Scale3(v, rho/r)), r
	}
	t := l.tube
	j := t.nearestSeg(x, y, z)
	sg := &t.Segs[j]
	pa := [3]float64{x - sg.A[0], y - sg.A[1], z - sg.A[2]}
	length := math.Sqrt(sg.B2)
	var h float64
	tan := [3]float64{1, 0, 0}
	if length > 1e-12 {
		tan = Scale3(sg.Ba, 1/length)
		h = ClampF64(scenecore3.Dot3(pa, tan)/length, 0, 1)
	}
	o := scenecore3.Sub3(pa, Scale3(sg.Ba, h))
	side := scenecore3.Vec3Add(sg.Sa, Scale3(sg.ds, h))
	side = scenecore3.Sub3(side, Scale3(tan, scenecore3.Dot3(side, tan)))
	if n := Norm3(side); n > 1e-12 {
		side = Scale3(side, 1/n)
	} else {
		side = defaultTubeUp(tan)
	}
	bin := scenecore3.Cross3(tan, side)
	u := (l.Arc[j] + h*length) / s
	return [3]float64{scenecore3.Dot3(o, side) / s, scenecore3.Dot3(o, bin) / s, u * l.squash}, u
}

// fbm is the sum over the octaves i of gain^i * perlin(lacunarity^i * p / scale), each octave on its own lattice seed, divided by the sum of gain^i.
func (l *detailLayer) fbm(p [3]float64) float64 {
	x, y, z := p[0]*l.inv, p[1]*l.inv, p[2]*l.inv
	lac, gain := l.Lacunarity, l.gain
	if lac == 0 {
		lac = 2
	}
	if gain == 0 {
		gain = 0.5
	}
	var sum, norm float64
	w, f := 1.0, 1.0
	for i := range l.Octaves {
		sum += w * InternalPerlin3(x*f, y*f, z*f, l.seeds[i])
		norm += w
		w *= gain
		f *= lac
	}
	return sum / norm
}

// voronoiSum is the multi-octave cellular Worley sum at p: when cracks is false, each octave is 1 - 2*min(1, F1) (raised cells/scales, +1 at cell centres); when cracks is true, each octave is 2*min(1, 2*(F2-F1)) - 1 (recessed cracks, -1 along cell boundaries and +1 on plates).
func (l *detailLayer) voronoiSum(p [3]float64, cracks bool) float64 {
	x, y, z := p[0]*l.inv, p[1]*l.inv, p[2]*l.inv
	lac, gain := l.Lacunarity, l.gain
	if lac == 0 {
		lac = 2
	}
	if gain == 0 {
		gain = 0.5
	}
	var sum, norm float64
	w, f := 1.0, 1.0
	for i := range l.Octaves {
		f1, f2 := InternalVoronoi3(x*f, y*f, z*f, l.seeds[i])
		var v float64
		if cracks {
			v = 2*min(1, 2*(f2-f1)) - 1
		} else {
			v = 1 - 2*min(1, f1)
		}
		sum += w * v
		norm += w
		w *= gain
		f *= lac
	}
	return sum / norm
}

// voronoi3 is deterministic 3D Worley cellular noise at (x, y, z) under seed, returning the Euclidean distances (F1, F2) to the two closest feature points in the 3x3x3 cell neighbourhood. Each integer cell holds one feature point derived from a hash of its coordinates in float64 with no tables or shared state.
//
// It looks at the cell of the point first and then at its neighbours, the nearer ones first, and leaves out the ones that lie farther than the second closest point found so far, which can change neither distance.
func InternalVoronoi3(x, y, z float64, seed uint64) (f1, f2 float64) {
	ix, iy, iz := math.Floor(x), math.Floor(y), math.Floor(z)
	const inv53 = 1.0 / (1 << 53)
	cx, gx := voronoiCells(ix, x)
	cy, gy := voronoiCells(iy, y)
	cz, gz := voronoiCells(iz, z)
	d1, d2 := math.Inf(1), math.Inf(1)
	for i := range 3 {
		if gx[i] > d2 {
			break
		}
		hx := Splitmix64(seed ^ uint64(int64(cx[i])))
		for j := range 3 {
			gxy := gx[i] + gy[j]
			if gxy > d2 {
				break
			}
			hxy := Splitmix64(hx ^ uint64(int64(cy[j])))
			for k := range 3 {
				if gxy+gz[k] > d2 {
					break
				}
				h0 := Splitmix64(hxy ^ uint64(int64(cz[k])))
				h1 := Splitmix64(h0 ^ 0x9e3779b97f4a7c15)
				h2 := Splitmix64(h1 ^ 0x9e3779b97f4a7c15)
				px := cx[i] + float64(h0>>11)*inv53 - x
				py := cy[j] + float64(h1>>11)*inv53 - y
				pz := cz[k] + float64(h2>>11)*inv53 - z
				d := px*px + py*py + pz*pz
				if d < d1 {
					d2 = d1
					d1 = d
				} else if d < d2 {
					d2 = d
				}
			}
		}
	}
	return math.Sqrt(d1), math.Sqrt(d2)
}

// voronoiCells is the three cells along an axis around v, whose own cell is c, from the nearest to the farthest, and a lower bound of the squared distance along the axis from v to each, short of it by far more than rounding can add up to.
func voronoiCells(c, v float64) (cells, gaps [3]float64) {
	const short = 1 - 1e-9
	below, above := v-c, c+1-v
	below, above = below*below*short, above*above*short
	if below <= above {
		return [3]float64{c, c - 1, c + 1}, [3]float64{0, below, above}
	}
	return [3]float64{c, c + 1, c - 1}, [3]float64{0, above, below}
}

// splitmix64 is the SplitMix64 finaliser: a bijective mix of the 64 bits of x.
func Splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// detailSeed is the lattice seed of octave oct of a layer seeded seed.
func detailSeed(seed int64, oct int) uint64 {
	return Splitmix64(Splitmix64(uint64(seed)) ^ uint64(oct+1)*0xd1b54a32d192ed03)
}

// perlinGradients are the 12 edge vectors of improved Perlin noise.
var perlinGradients = [12][3]float64{
	{1, 1, 0}, {-1, 1, 0}, {1, -1, 0}, {-1, -1, 0},
	{1, 0, 1}, {-1, 0, 1}, {1, 0, -1}, {-1, 0, -1},
	{0, 1, 1}, {0, -1, 1}, {0, 1, -1}, {0, -1, -1},
}

// gradDot is the dot product of (x, y, z) with the corner gradient h picks among perlinGradients. One of the vector's terms is 0 and the others are the coordinates themselves, so it rounds once, as adding the two coordinates does.
func gradDot(h uint64, x, y, z float64) float64 {
	g := &perlinGradients[h%12]
	return g[0]*x + g[1]*y + g[2]*z
}

// fade is improved Perlin noise's quintic 6t^5 - 15t^4 + 10t^3.
func fade(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

func Lerp(a, b, t float64) float64 { return a + t*(b-a) }

// perlin3 is improved Perlin gradient noise at (x, y, z) on the lattice seed picks, in float64: integer corners at floor(p), one of the 12 edge gradients per corner from a SplitMix64 hash of its coordinates and the seed, and a quintic fade. It is a pure function of its arguments, with no tables, randomness or shared state.
func InternalPerlin3(x, y, z float64, seed uint64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	x, y, z = x-fx, y-fy, z-fz
	u, v, w := fade(x), fade(y), fade(z)
	// The corners' hashes mix in one coordinate after another, so corners that share the first ones share their mixing.
	hx0, hx1 := Splitmix64(seed^uint64(ix)), Splitmix64(seed^uint64(ix+1))
	h00, h10 := Splitmix64(hx0^uint64(iy)), Splitmix64(hx1^uint64(iy))
	h01, h11 := Splitmix64(hx0^uint64(iy+1)), Splitmix64(hx1^uint64(iy+1))
	z0, z1 := uint64(iz), uint64(iz+1)
	n000 := gradDot(Splitmix64(h00^z0), x, y, z)
	n100 := gradDot(Splitmix64(h10^z0), x-1, y, z)
	n010 := gradDot(Splitmix64(h01^z0), x, y-1, z)
	n110 := gradDot(Splitmix64(h11^z0), x-1, y-1, z)
	n001 := gradDot(Splitmix64(h00^z1), x, y, z-1)
	n101 := gradDot(Splitmix64(h10^z1), x-1, y, z-1)
	n011 := gradDot(Splitmix64(h01^z1), x, y-1, z-1)
	n111 := gradDot(Splitmix64(h11^z1), x-1, y-1, z-1)
	return Lerp(Lerp(Lerp(n000, n100, u), Lerp(n010, n110, u), v), Lerp(Lerp(n001, n101, u), Lerp(n011, n111, u), v), w)
}

// detailFrame is the frame a compiled detail is evaluated in.
type DetailFrame struct {
	Origin  [3]float64 `json:"-" yaml:"-" xml:"-"`
	Rotated bool
	Rot     [3][3]float64
	S       float64 `json:"-" yaml:"-" xml:"-"`
	Fold    int     `json:"-" yaml:"-" xml:"-"`
}

// compileDetail validates the detail layers ds written at base ("", "primitives[i]" or "groups[g]", a repeat copy's "primitives[i]#j") and compiles them into frame, offsetting every seed by seedOffset (a repeat copy's index, so the copies differ); tube is the primitive's centre line when it is a tube, which a flow: {tube: true} follows, and nil otherwise. It returns nil for no layers.
func CompileDetail(base string, ds []SculptDetail, frame DetailFrame, seedOffset int64, tube *compiledTube) (*CompiledDetail, error) {
	if len(ds) == 0 {
		return nil, nil
	}
	if len(ds) > SculptMaxDetailLayers {
		return nil, SculptFieldErrFix(SubPath(base, "detail"), fmt.Sprintf("keep at most %d layers, combining the ones that overlap", SculptMaxDetailLayers), "has %d detail layers, more than the %d a document, primitive or group may have", len(ds), SculptMaxDetailLayers)
	}
	c := &CompiledDetail{Origin: frame.Origin, rotated: frame.Rotated, rot: frame.Rot, S: frame.S, fold: frame.Fold}
	if c.S == 0 {
		c.S = 1
	}
	for k := range ds {
		d := &ds[k]
		field := func(key string) string { return SubPath(base, "detail", k, key) }
		if err := CheckFinite(field("amplitude"), d.Amplitude); err != nil {
			return nil, err
		}
		if err := CheckFinite(field("scale"), d.Scale); err != nil {
			return nil, err
		}
		scale := d.Scale
		if d.Frequency != nil {
			if err := CheckFinite(field("frequency"), *d.Frequency); err != nil {
				return nil, err
			}
			if d.Scale != 0 {
				return nil, SculptFieldErrFix(field("frequency"), "drop frequency or scale", "cannot set both scale and frequency")
			}
			if *d.Frequency <= 0 {
				return nil, SculptFieldErr(field("frequency"), "must be positive, got %v", *d.Frequency)
			}
			scale = 1 / *d.Frequency
		}
		l := detailLayer{amp: d.Amplitude, Scale: scale, Lacunarity: 2, gain: 0.5, ridge: d.Ridge, invert: d.Invert}
		switch strings.ToLower(strings.TrimSpace(d.Type)) {
		case "fbm":
			l.Kind = detailFBM
		case "ridged":
			l.Kind = detailRidged
		case "stripes":
			l.Kind = detailStripes
		case "voronoi":
			l.Kind = detailVoronoi
		case "cracks":
			l.Kind = detailCracks
		case "":
			return nil, SculptFieldErr(SubPath(base, "detail", k), "every detail layer needs a type: fbm, ridged, stripes, voronoi or cracks")
		default:
			return nil, SculptFieldErr(field("type"), "unknown detail type %q (want fbm, ridged, stripes, voronoi or cracks)", d.Type)
		}
		switch strings.ToLower(strings.TrimSpace(d.Layer)) {
		case "", "mesh", "both":
		case "normal":
			l.Normal = true
		default:
			return nil, SculptFieldErr(field("layer"), "unknown detail layer %q (want mesh, normal or both)", d.Layer)
		}
		if scale <= 0 {
			return nil, SculptFieldErr(field("scale"), "must be positive, got %v", d.Scale)
		}
		if d.Amplitude <= 0 {
			return nil, SculptFieldErr(field("amplitude"), "must be positive, got %v", d.Amplitude)
		}
		if d.Amplitude > scale/2 {
			return nil, SculptFieldErrFix(field("amplitude"), fmt.Sprintf("set amplitude to at most %.4g, or raise scale to at least %.4g", scale/2, 2*d.Amplitude), "amplitude %v is more than half the scale %v, so the moved surface would fold over itself", d.Amplitude, scale)
		}
		l.inv = 1 / scale
		l.Octaves = 1
		if l.Kind == detailStripes {
			if d.Octaves != nil {
				return nil, SculptFieldErrFix(field("octaves"), "drop octaves", "stripes have one wavelength, so they take no octaves")
			}
			if d.Lacunarity != nil {
				return nil, SculptFieldErrFix(field("lacunarity"), "drop lacunarity", "stripes have one wavelength, so they take no lacunarity")
			}
			if d.Gain != nil {
				return nil, SculptFieldErrFix(field("gain"), "drop gain", "stripes have one wavelength, so they take no gain")
			}
			if d.Dir == nil && d.Flow == nil {
				return nil, SculptFieldErrFix(SubPath(base, "detail", k), "set dir: [x, y, z], the direction the stripes vary along, or a flow they change along", "a stripes layer needs dir or flow")
			}
			if d.Dir != nil && d.Flow != nil {
				return nil, SculptFieldErrFix(field("dir"), "drop dir: with a flow, the stripes change along the flow", "a stripes layer takes dir or flow, not both")
			}
		} else {
			if d.Dir != nil {
				return nil, SculptFieldErrFix(field("dir"), "drop dir, or use flow to stretch the pattern along a direction", "only stripes have a direction, not %s", strings.ToLower(strings.TrimSpace(d.Type)))
			}
			if l.Kind == detailFBM || l.Kind == detailRidged {
				l.Octaves = 3
			}
			if d.Octaves != nil {
				if *d.Octaves < 1 || *d.Octaves > sculptDetailMaxOctaves {
					return nil, SculptFieldErr(field("octaves"), "must be between 1 and %d, got %d", sculptDetailMaxOctaves, *d.Octaves)
				}
				l.Octaves = *d.Octaves
			}
			if d.Lacunarity != nil {
				if err := CheckFinite(field("lacunarity"), *d.Lacunarity); err != nil {
					return nil, err
				}
				if *d.Lacunarity <= 1 {
					return nil, SculptFieldErr(field("lacunarity"), "must be greater than 1, got %v", *d.Lacunarity)
				}
				l.Lacunarity = *d.Lacunarity
			}
			if d.Gain != nil {
				if err := CheckFinite(field("gain"), *d.Gain); err != nil {
					return nil, err
				}
				if *d.Gain <= 0 || *d.Gain > 1 {
					return nil, SculptFieldErr(field("gain"), "must be in (0, 1], got %v", *d.Gain)
				}
				l.gain = *d.Gain
			}
		}
		if d.Dir != nil {
			if err := CheckFinite(field("dir"), d.Dir[:]...); err != nil {
				return nil, err
			}
			n := Norm3(*d.Dir)
			if n < 1e-12 {
				return nil, SculptFieldErr(field("dir"), "must not be zero length")
			}
			l.dir = Scale3(*d.Dir, 1/n)
		}
		for i := range l.Octaves {
			l.seeds[i] = detailSeed(d.Seed+seedOffset, i)
		}
		if err := compileFlow(&l, d, field, tube); err != nil {
			return nil, err
		}
		if d.Falloff != nil {
			if err := CheckFinite(field("falloff"), *d.Falloff); err != nil {
				return nil, err
			}
			if d.Region == nil {
				return nil, SculptFieldErrFix(field("falloff"), "drop falloff, or add a region it softens the edge of", "falloff is the width of a region's edge, and the layer has no region")
			}
			if *d.Falloff <= 0 {
				return nil, SculptFieldErr(field("falloff"), "must be positive, got %v", *d.Falloff)
			}
		}
		if d.Region != nil {
			reg, err := compileRegion(SubPath(base, "detail", k, "region"), d.Region)
			if err != nil {
				return nil, err
			}
			l.Region = reg
			l.Falloff = scale
			if d.Falloff != nil {
				l.Falloff = *d.Falloff
			}
		}
		c.Layers = append(c.Layers, l)
		c.allAmp += l.amp
		if !l.Normal {
			c.Amp += l.amp
		}
	}
	c.Amp *= c.S
	c.allAmp *= c.S
	return c, nil
}

// WithTubeFlows is doc with each layer of a group's detail that follows a tube's centre line moved to the tubes the group has, its strands and locks included, each of which then follows its own. A layer of a group without any stays, for the compile to refuse.
func WithTubeFlows(doc *SculptDoc) *SculptDoc {
	out := doc
	for i := range doc.Groups {
		g := &doc.Groups[i]
		follows := func(d SculptDetail) bool { return d.Flow != nil && d.Flow.Tube }
		if !slices.ContainsFunc(g.Detail, follows) {
			continue
		}
		var tubes []int
		for j := range doc.Primitives {
			p := &doc.Primitives[j]
			op := strings.ToLower(strings.TrimSpace(p.Op))
			if strings.TrimSpace(p.Group) == strings.TrimSpace(g.Name) && (op == "" || op == "union") && (strings.EqualFold(strings.TrimSpace(p.Shape), "tube") || p.Strands != nil || p.Locks != nil) {
				tubes = append(tubes, j)
			}
		}
		if len(tubes) == 0 {
			continue
		}
		if out == doc {
			d := *doc
			d.Groups, d.Primitives = slices.Clone(doc.Groups), slices.Clone(doc.Primitives)
			out = &d
		}
		out.Groups[i].Detail = slices.DeleteFunc(slices.Clone(g.Detail), follows)
		for _, j := range tubes {
			p := &out.Primitives[j]
			p.Detail = slices.Clone(p.Detail)
			for _, d := range g.Detail {
				if follows(d) {
					p.Detail = append(p.Detail, d)
				}
			}
		}
	}
	return out
}

// compileFlow validates layer d's flow and stretch, written under field, and sets them on l; tube is the primitive's centre line when it is a tube.
func compileFlow(l *detailLayer, d *SculptDetail, field func(string) string, tube *compiledTube) error {
	if d.Stretch != nil {
		if err := CheckFinite(field("stretch"), *d.Stretch); err != nil {
			return err
		}
		switch {
		case d.Flow == nil:
			return SculptFieldErrFix(field("stretch"), "drop stretch, or add the flow it stretches the pattern along", "stretch needs a flow to stretch along")
		case l.Kind == detailStripes:
			return SculptFieldErrFix(field("stretch"), "drop stretch", "stripes along a flow change along it and have nothing to stretch")
		case *d.Stretch < 1 || *d.Stretch > sculptFlowMaxStretch:
			return SculptFieldErr(field("stretch"), "must be between 1 and %d, got %v", sculptFlowMaxStretch, *d.Stretch)
		}
	}
	if d.Flow == nil {
		return nil
	}
	fl := d.Flow
	set := 0
	for _, b := range []bool{fl.Tube, fl.Axis != nil, fl.Toward != nil} {
		if b {
			set++
		}
	}
	if set != 1 {
		return SculptFieldErrFix(field("flow"), "set one of tube: true, axis: [x, y, z] or toward: [x, y, z]", "a flow is exactly one of tube, axis and toward, got %d", set)
	}
	l.squash = 1.0 / sculptFlowDefaultStretch
	if d.Stretch != nil {
		l.squash = 1 / *d.Stretch
	}
	switch {
	case fl.Tube:
		if tube == nil {
			return SculptFieldErrFix(field("flow")+".tube", "use axis or toward, or move the layer onto a tube primitive", "only a tube primitive, or a group with tubes in it, can have detail that follows a tube's centre line")
		}
		l.flow, l.tube = flowTube, tube
		l.Arc = make([]float64, len(tube.Segs))
		acc := 0.0
		for j := range tube.Segs {
			l.Arc[j] = acc
			acc += math.Sqrt(tube.Segs[j].B2)
		}
	case fl.Axis != nil:
		if err := CheckFinite(field("flow")+".axis", fl.Axis[:]...); err != nil {
			return err
		}
		n := Norm3(*fl.Axis)
		if n < 1e-12 {
			return SculptFieldErr(field("flow")+".axis", "must not be zero length")
		}
		l.flow, l.Fdir = flowAxis, Scale3(*fl.Axis, 1/n)
	default:
		if err := CheckFinite(field("flow")+".toward", fl.Toward[:]...); err != nil {
			return err
		}
		// The point is written like the frame's positions: about the origin of the frame the layer is evaluated in for a group, and relative to the primitive's centre for a primitive, as a region is.
		l.flow, l.Fdir = flowToward, *fl.Toward
		l.fr = max(Norm3(*fl.Toward), l.Scale)
	}
	return nil
}

// nearestSeg is the index of the sub-segment whose centre line is nearest (x, y, z), the first on a tie; a chunk whose sphere lies farther than the nearest found so far is skipped, which cannot change the result.
func (t *compiledTube) nearestSeg(x, y, z float64) int {
	best, bd := 0, math.Inf(1)
	for ci := range t.chunks {
		c := &t.chunks[ci]
		if math.Sqrt(Sq(x-c.c[0])+Sq(y-c.c[1])+Sq(z-c.c[2]))-c.rad > bd {
			continue
		}
		for j := c.from; j < c.to; j++ {
			if v := t.Segs[j].segDist(x, y, z); v < bd {
				best, bd = int(j), v
			}
		}
	}
	return best
}

// compileRegion validates a detail layer's region at field and compiles it as a primitive in the layer's frame.
func compileRegion(field string, r *SculptRegion) (*CompiledPrim, error) {
	sub := func(key string) string { return field + "." + key }
	for _, fv := range []struct {
		Key string    `json:"-" yaml:"-" xml:"-"`
		Vs  []float64 `json:"-" yaml:"-" xml:"-"`
	}{
		{"pos", r.Pos[:]}, {"radius", []float64{r.Radius}}, {"radiusB", []float64{r.RadiusB}}, {"radii", r.Radii[:]}, {"size", r.Size[:]}, {"round", []float64{r.Round}}, {"a", r.A[:]}, {"b", r.B[:]}, {"rot", r.Rot[:]},
	} {
		if err := CheckFinite(sub(fv.Key), fv.Vs...); err != nil {
			return nil, err
		}
	}
	sh := strings.ToLower(strings.TrimSpace(r.Shape))
	// uses lists the keys each shape reads; a region setting any other refuses it, as a primitive does.
	uses := map[string][]string{
		"sphere":    {"pos", "radius", "rot"},
		"ellipsoid": {"pos", "radii", "rot"},
		"capsule":   {"a", "b", "radius", "radiusB", "rot"},
		"box":       {"pos", "size", "round", "rot"},
	}
	keys, ok := uses[sh]
	if !ok {
		return nil, SculptFieldErr(sub("shape"), "a detail region is a sphere, ellipsoid, capsule or box, got %q", r.Shape)
	}
	for _, kv := range []struct {
		key string
		set bool
	}{
		{"pos", r.Pos != [3]float64{}}, {"radius", r.Radius != 0}, {"radiusB", r.RadiusB != 0}, {"radii", r.Radii != [3]float64{}}, {"size", r.Size != [3]float64{}}, {"round", r.Round != 0}, {"a", r.A != [3]float64{}}, {"b", r.B != [3]float64{}},
	} {
		if kv.set && !slices.Contains(keys, kv.key) {
			return nil, SculptFieldErr(sub(kv.key), "a %s region has no %s", sh, kv.key)
		}
	}
	cp := &CompiledPrim{Shape: sh, Pos: r.Pos, Bone: -1, MirrorBone: -1, Group: -1}
	switch sh {
	case "sphere":
		if r.Radius <= 0 {
			return nil, SculptFieldErr(sub("radius"), "region radius must be positive")
		}
		cp.R1 = r.Radius
	case "ellipsoid":
		if r.Radii[0] <= 0 || r.Radii[1] <= 0 || r.Radii[2] <= 0 {
			return nil, SculptFieldErr(sub("radii"), "region radii must be positive")
		}
		cp.Radii = r.Radii
	case "capsule":
		if r.Radius <= 0 {
			return nil, SculptFieldErr(sub("radius"), "region radius must be positive")
		}
		if r.RadiusB < 0 {
			return nil, SculptFieldErr(sub("radiusB"), "must not be negative, got %v", r.RadiusB)
		}
		r2 := r.RadiusB
		if r2 == 0 {
			r2 = r.Radius
		}
		cp.A, cp.B, cp.R1, cp.R2 = r.A, r.B, r.Radius, r2
		if r.Rot != [3]float64{} {
			rot := SculptRotation(r.Rot)
			mid := Scale3([3]float64{r.A[0] + r.B[0], r.A[1] + r.B[1], r.A[2] + r.B[2]}, 0.5)
			cp.A, cp.B = RotateAbout(rot, mid, r.A), RotateAbout(rot, mid, r.B)
		}
	case "box":
		if r.Size[0] <= 0 || r.Size[1] <= 0 || r.Size[2] <= 0 {
			return nil, SculptFieldErr(sub("size"), "region size must be positive")
		}
		if r.Round < 0 {
			return nil, SculptFieldErr(sub("round"), "must not be negative, got %v", r.Round)
		}
		cp.HalfSize = Scale3(r.Size, 0.5)
		cp.Round = r.Round
	}
	if r.Rot != [3]float64{} && (sh == "ellipsoid" || sh == "box") {
		cp.Rotated, cp.Rot = true, SculptRotation(r.Rot)
	}
	return cp, nil
}

// primDetailFrame is the frame a primitive's detail is evaluated in: its own rot after its repeat copy's turn and scale, about pos (a capsule's midpoint, a tube's written centroid moved with the copy), after any snap has moved a rigid shape.
func PrimDetailFrame(p *SculptPrimitive, cp *CompiledPrim, xf *RepeatXform) DetailFrame {
	fr := DetailFrame{S: 1, Fold: -1}
	if p.Rot != [3]float64{} {
		fr.Rotated, fr.Rot = true, SculptRotation(p.Rot)
	}
	if xf != nil && xf.Geom {
		fr.S = xf.S
		if xf.Rotated {
			if fr.Rotated {
				fr.Rot = MulMat3(xf.R, fr.Rot)
			} else {
				fr.Rotated, fr.Rot = true, xf.R
			}
		}
	}
	switch cp.Shape {
	case "capsule":
		fr.Origin = Scale3([3]float64{cp.A[0] + cp.B[0], cp.A[1] + cp.B[1], cp.A[2] + cp.B[2]}, 0.5)
	case "tube":
		fr.Origin = repeatPivot(p)
		if xf != nil {
			fr.Origin = xf.Point(fr.Origin)
		}
		if p.pointFrames != nil {
			// Points written in different frames have their centroid where the frames place them.
			pts := make([][3]float64, len(p.Points))
			for j, q := range p.Points {
				pts[j] = q.Pos
				if xf != nil {
					pts[j] = xf.Point(pts[j])
				}
			}
			p.placeOwnFramePoints(pts)
			fr.Origin = [3]float64{}
			for _, q := range pts {
				for k := range 3 {
					fr.Origin[k] += q[k] / float64(len(pts))
				}
			}
		}
	default:
		fr.Origin = cp.Pos
	}
	return fr
}

// sculptDetailMinVoxels and sculptDetailMinOctaveVoxels are how many voxels a mesh layer's wavelength and its finest octave's must span for the grid to draw them rather than alias them into blotches.
const (
	sculptDetailMinVoxels       = 4
	sculptDetailMinOctaveVoxels = 2
)

// detailNeeds is the smallest voxel that samples layer l of a detail scaled by s: 1/4 of its wavelength and 1/2 of its finest octave's.
func DetailNeeds(l *detailLayer, s float64) float64 {
	scale := l.Scale * s
	lac := l.Lacunarity
	if lac == 0 {
		lac = 2
	}
	finest := scale / math.Pow(lac, float64(l.Octaves-1))
	return min(scale/sculptDetailMinVoxels, finest/sculptDetailMinOctaveVoxels)
}

// perlinSlope bounds improved Perlin noise's slope per lattice unit: along each axis at most 1 + 7.5 (the gradients' share is at most 1, and the fade's slope, at most 15/8, times a corner difference of at most 4), so at most 8.5·√3 in all, though 3.2 is the most seen. A Worley distance F1 or F2 changes by at most 1 per lattice unit, so F2 - F1 by at most 2.
const perlinSlope = 8.5 * 1.7320508075688772

// patternSlope bounds how fast the layer's pattern changes per unit of its noise space, taking Perlin noise to change by at most perlin per lattice unit.
func (l *detailLayer) patternSlope(perlin float64) float64 {
	// octaves is the multi-octave sum's slope over its first octave's: octave i weighs gain^i at lacunarity^i times the frequency, and the sum is divided by the weights' sum.
	lac, gain := l.Lacunarity, l.gain
	if lac == 0 {
		lac = 2
	}
	if gain == 0 {
		gain = 0.5
	}
	var num, den float64
	w, f := 1.0, 1.0
	for range l.Octaves {
		num += w * f
		den += w
		w *= gain
		f *= lac
	}
	octaves := num / den
	var g float64
	switch l.Kind {
	case detailStripes:
		g = 2 * math.Pi * l.inv
	case detailVoronoi:
		// 1 - 2·min(1, F1), or the cracks pattern with ridge.
		g = 2 * l.inv * octaves
		if l.ridge {
			g = 8 * l.inv * octaves
		}
	case detailCracks:
		// 2·min(1, 2·(F2 - F1)) - 1.
		g = 8 * l.inv * octaves
	default:
		g = perlin * l.inv * octaves
	}
	// A ridge folds the pattern with 1 - 2·abs(n), doubling its slope.
	if l.Kind == detailRidged || (l.ridge && l.Kind != detailVoronoi) {
		g *= 2
	}
	return g
}

// slope bounds how fast the layer's displacement amp·mask·n changes per unit of its frame: the pattern's slope through its flow's map (at most 4 toward a point, 1 + the side vectors' turn per unit length times the tube's reach along a tube), plus amp times the mask's slope, 1.5 / falloff times the region's own.
func (l *detailLayer) Slope() float64 {
	g := l.patternSlope(perlinSlope)
	switch l.flow {
	case flowToward:
		if l.Kind != detailStripes {
			g *= 4
		}
	case flowTube:
		turn := 0.0
		for j := range l.tube.Segs {
			sg := &l.tube.Segs[j]
			if sg.B2 > 1e-24 {
				turn = max(turn, Norm3(sg.ds)/math.Sqrt(sg.B2))
			}
		}
		// The offsets reach the tube's largest radius plus half-width, plus the layer's own amplitude; the side vector's turn moves them by that much per unit turn, and normalising it can double that.
		g *= 1 + 2*turn*(l.tube.all.pad+l.amp)
	}
	s := l.amp * g
	if l.Region != nil {
		lr := l.Region.lipschitz()
		if l.Region.Shape == "ellipsoid" {
			r := l.Region.Radii
			lr = max(r[0], r[1], r[2]) / min(r[0], r[1], r[2])
		}
		s += l.amp * 1.5 / l.Falloff * lr
	}
	return s
}

// slope bounds how fast the detail's mesh layers, and its normal layers too with normals, change the distance per metre: their slopes added, unchanged by the frame's scale, which scales the amplitudes and the wavelengths alike.
func (c *CompiledDetail) Slope(normals bool) float64 {
	var s float64
	for i := range c.Layers {
		if !c.Layers[i].Normal || normals {
			s += c.Layers[i].Slope()
		}
	}
	return s
}
