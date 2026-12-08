package scene

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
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
	kind       uint8
	amp        float64
	scale      float64
	inv        float64
	octaves    int
	lacunarity float64
	gain       float64
	seeds      [sculptDetailMaxOctaves]uint64
	dir        [3]float64
	ridge      bool
	invert     bool
	region     *compiledPrim
	falloff    float64
	// normal marks a layer: normal, which only the baked normal map carries (BakeSculptNormals).
	normal bool
	// flow is the direction field the pattern follows (flowNone for the frame's axes): fdir is a flowAxis's unit direction or a flowToward's point, fr a flowToward's reference radius, squash the inverse of the stretch along the flow, and tube a flowTube's centre line with arc, the length along it at each sub-segment's start, in sculpt units.
	flow   uint8
	fdir   [3]float64
	fr     float64
	squash float64
	tube   *compiledTube
	arc    []float64
}

// compiledDetail is the detail layers of one primitive or group and the frame they are evaluated in: a sculpt-space point p is at R^T (p - origin) / s in the frame, so a primitive's detail moves, turns and scales with it (and with its repeat copy); a mirrored primitive is displaced once after the hard union with its reflection, at the point folded onto its own side of the plane (primDistanceSegs), so the reflection carries exactly the reflected detail. A group's frame is sculpt space itself, with the noise point folded to |p| on fold, the document's mirror axis (-1 for none), so a mirrored sculpt keeps a symmetric surface. amp is the most the mesh layers can move the surface in sculpt units, s times the sum of their amplitudes, and allAmp the same over every layer, the normal layers included.
type compiledDetail struct {
	layers  []detailLayer
	origin  [3]float64
	rotated bool
	rot     [3][3]float64
	s       float64
	fold    int
	amp     float64
	allAmp  float64
}

// local maps the sculpt-space point (x, y, z) into the detail's frame. With fold, the point is first folded in sculpt space onto the side of the mirror plane the frame's origin lies on (the positive side for an origin on the plane), so both halves of a mirrored sculpt read the same pattern.
func (c *compiledDetail) local(x, y, z float64) [3]float64 {
	p := [3]float64{x, y, z}
	if c.fold >= 0 {
		p[c.fold] = math.Abs(p[c.fold])
		if c.origin[c.fold] < 0 {
			p[c.fold] = -p[c.fold]
		}
	}
	d := [3]float64{p[0] - c.origin[0], p[1] - c.origin[1], p[2] - c.origin[2]}
	if c.rotated {
		r := &c.rot
		d = [3]float64{r[0][0]*d[0] + r[1][0]*d[1] + r[2][0]*d[2], r[0][1]*d[0] + r[1][1]*d[1] + r[2][1]*d[2], r[0][2]*d[0] + r[1][2]*d[1] + r[2][2]*d[2]}
	}
	if c.s != 1 {
		d = scale3(d, 1/c.s)
	}
	return d
}

// displace is the distance d at (x, y, z) moved by the mesh layers, and the normal layers too when normals is set: d - s * sum of amp * mask * n, so a positive n raises the surface. Without normals, a detail of normal layers only returns d itself.
func (c *compiledDetail) displace(d, x, y, z float64, normals bool) float64 {
	if !normals && c.amp == 0 {
		return d
	}
	lp := c.local(x, y, z)
	var sum float64
	for i := range c.layers {
		l := &c.layers[i]
		if l.normal && !normals {
			continue
		}
		m := 1.0
		if l.region != nil {
			dr := evalPrim(l.region, lp[0], lp[1], lp[2])
			if dr >= l.falloff {
				continue
			}
			if dr > 0 {
				t := dr / l.falloff
				m = 1 - t*t*(3-2*t)
			}
		}
		sum += l.amp * m * l.at(lp, x, y, z, c.s)
	}
	return d - c.s*sum
}

// reach is how far the layers can move the surface anywhere in the ball of radius r about (x, y, z): the sum of the amplitudes of the layers whose region the ball can reach, in sculpt units. It is a hard bound, since every layer's n is clamped to [-1, 1] and its mask to [0, 1], so an interval bound widened by it holds without any assumption on how fast the noise changes.
func (c *compiledDetail) reach(x, y, z, r float64, normals bool) float64 {
	if !normals && c.amp == 0 {
		return 0
	}
	lp := c.local(x, y, z)
	lr := r / c.s
	var a float64
	for i := range c.layers {
		l := &c.layers[i]
		if l.normal && !normals {
			continue
		}
		if l.region != nil {
			if lo, _ := primInterval(l.region, lp[0], lp[1], lp[2], lr); lo >= l.falloff+sculptMargin(l.falloff) {
				continue
			}
		}
		a += l.amp
	}
	return a * c.s
}

// value is the layer's pattern at the frame point p without a flow, clamped to [-1, 1].
func (l *detailLayer) value(p [3]float64) float64 { return l.pattern(p, dot3(p, l.dir)) }

// at is the layer's pattern at the frame point lp, which is (x, y, z) in sculpt space and s the frame's scale, through its flow when it has one.
func (l *detailLayer) at(lp [3]float64, x, y, z, s float64) float64 {
	if l.flow == flowNone {
		return l.value(lp)
	}
	q, along := l.flowMap(lp, x, y, z, s)
	return l.pattern(q, along)
}

// pattern is the layer's pattern at the noise point p, or for stripes at the position along their direction, clamped to [-1, 1].
func (l *detailLayer) pattern(p [3]float64, along float64) float64 {
	var n float64
	switch l.kind {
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
		u := dot3(lp, l.fdir)
		return vec3Add(lp, scale3(l.fdir, (l.squash-1)*u)), u
	case flowToward:
		v := sub3(lp, l.fdir)
		r := norm3(v)
		if r < 1e-12 {
			return l.fdir, 0
		}
		rho := min(l.fr+(r-l.fr)*l.squash, 4*r)
		return vec3Add(l.fdir, scale3(v, rho/r)), r
	}
	t := l.tube
	j := t.nearestSeg(x, y, z)
	sg := &t.segs[j]
	pa := [3]float64{x - sg.a[0], y - sg.a[1], z - sg.a[2]}
	length := math.Sqrt(sg.b2)
	var h float64
	tan := [3]float64{1, 0, 0}
	if length > 1e-12 {
		tan = scale3(sg.ba, 1/length)
		h = clampF64(dot3(pa, tan)/length, 0, 1)
	}
	o := sub3(pa, scale3(sg.ba, h))
	side := vec3Add(sg.sa, scale3(sg.ds, h))
	side = sub3(side, scale3(tan, dot3(side, tan)))
	if n := norm3(side); n > 1e-12 {
		side = scale3(side, 1/n)
	} else {
		side = defaultTubeUp(tan)
	}
	bin := cross3(tan, side)
	u := (l.arc[j] + h*length) / s
	return [3]float64{dot3(o, side) / s, dot3(o, bin) / s, u * l.squash}, u
}

// fbm is the sum over the octaves i of gain^i * perlin(lacunarity^i * p / scale), each octave on its own lattice seed, divided by the sum of gain^i.
func (l *detailLayer) fbm(p [3]float64) float64 {
	x, y, z := p[0]*l.inv, p[1]*l.inv, p[2]*l.inv
	lac, gain := l.lacunarity, l.gain
	if lac == 0 {
		lac = 2
	}
	if gain == 0 {
		gain = 0.5
	}
	var sum, norm float64
	w, f := 1.0, 1.0
	for i := range l.octaves {
		sum += w * perlin3(x*f, y*f, z*f, l.seeds[i])
		norm += w
		w *= gain
		f *= lac
	}
	return sum / norm
}

// voronoiSum is the multi-octave cellular Worley sum at p: when cracks is false, each octave is 1 - 2*min(1, F1) (raised cells/scales, +1 at cell centres); when cracks is true, each octave is 2*min(1, 2*(F2-F1)) - 1 (recessed cracks, -1 along cell boundaries and +1 on plates).
func (l *detailLayer) voronoiSum(p [3]float64, cracks bool) float64 {
	x, y, z := p[0]*l.inv, p[1]*l.inv, p[2]*l.inv
	lac, gain := l.lacunarity, l.gain
	if lac == 0 {
		lac = 2
	}
	if gain == 0 {
		gain = 0.5
	}
	var sum, norm float64
	w, f := 1.0, 1.0
	for i := range l.octaves {
		f1, f2 := voronoi3(x*f, y*f, z*f, l.seeds[i])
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

// voronoi3 is deterministic 3D Worley cellular noise at (x, y, z) under seed, returning the Euclidean distances (F1, F2) to the two closest feature points in the 3x3x3 cell neighbourhood. Each integer cell holds one feature point derived from latticeHash in float64 with no tables or shared state.
func voronoi3(x, y, z float64, seed uint64) (f1, f2 float64) {
	ix, iy, iz := int64(math.Floor(x)), int64(math.Floor(y)), int64(math.Floor(z))
	const inv53 = 1.0 / (1 << 53)
	d1, d2 := math.Inf(1), math.Inf(1)
	for dz := int64(-1); dz <= 1; dz++ {
		cz := iz + dz
		for dy := int64(-1); dy <= 1; dy++ {
			cy := iy + dy
			for dx := int64(-1); dx <= 1; dx++ {
				cx := ix + dx
				h0 := latticeHash(cx, cy, cz, seed)
				h1 := splitmix64(h0 ^ 0x9e3779b97f4a7c15)
				h2 := splitmix64(h1 ^ 0x9e3779b97f4a7c15)
				px := float64(cx) + float64(h0>>11)*inv53 - x
				py := float64(cy) + float64(h1>>11)*inv53 - y
				pz := float64(cz) + float64(h2>>11)*inv53 - z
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

// splitmix64 is the SplitMix64 finaliser: a bijective mix of the 64 bits of x.
func splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// detailSeed is the lattice seed of octave oct of a layer seeded seed.
func detailSeed(seed int64, oct int) uint64 {
	return splitmix64(splitmix64(uint64(seed)) ^ uint64(oct+1)*0xd1b54a32d192ed03)
}

// latticeHash picks the gradient of lattice corner (ix, iy, iz) under seed.
func latticeHash(ix, iy, iz int64, seed uint64) uint64 {
	h := splitmix64(seed ^ uint64(ix))
	h = splitmix64(h ^ uint64(iy))
	return splitmix64(h ^ uint64(iz))
}

// gradDot is the dot product of (x, y, z) with the corner gradient h picks among the 12 edge vectors of improved Perlin noise.
func gradDot(h uint64, x, y, z float64) float64 {
	switch h % 12 {
	case 0:
		return x + y
	case 1:
		return -x + y
	case 2:
		return x - y
	case 3:
		return -x - y
	case 4:
		return x + z
	case 5:
		return -x + z
	case 6:
		return x - z
	case 7:
		return -x - z
	case 8:
		return y + z
	case 9:
		return -y + z
	case 10:
		return y - z
	default:
		return -y - z
	}
}

// fade is improved Perlin noise's quintic 6t^5 - 15t^4 + 10t^3.
func fade(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

func lerp(a, b, t float64) float64 { return a + t*(b-a) }

// perlin3 is improved Perlin gradient noise at (x, y, z) on the lattice seed picks, in float64: integer corners at floor(p), one of the 12 edge gradients per corner from a SplitMix64 hash of its coordinates and the seed, and a quintic fade. It is a pure function of its arguments, with no tables, randomness or shared state.
func perlin3(x, y, z float64, seed uint64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	x, y, z = x-fx, y-fy, z-fz
	u, v, w := fade(x), fade(y), fade(z)
	n000 := gradDot(latticeHash(ix, iy, iz, seed), x, y, z)
	n100 := gradDot(latticeHash(ix+1, iy, iz, seed), x-1, y, z)
	n010 := gradDot(latticeHash(ix, iy+1, iz, seed), x, y-1, z)
	n110 := gradDot(latticeHash(ix+1, iy+1, iz, seed), x-1, y-1, z)
	n001 := gradDot(latticeHash(ix, iy, iz+1, seed), x, y, z-1)
	n101 := gradDot(latticeHash(ix+1, iy, iz+1, seed), x-1, y, z-1)
	n011 := gradDot(latticeHash(ix, iy+1, iz+1, seed), x, y-1, z-1)
	n111 := gradDot(latticeHash(ix+1, iy+1, iz+1, seed), x-1, y-1, z-1)
	return lerp(lerp(lerp(n000, n100, u), lerp(n010, n110, u), v), lerp(lerp(n001, n101, u), lerp(n011, n111, u), v), w)
}

// detailFrame is the frame a compiled detail is evaluated in.
type detailFrame struct {
	origin  [3]float64
	rotated bool
	rot     [3][3]float64
	s       float64
	fold    int
}

// compileDetail validates the detail layers ds written at base ("", "primitives[i]" or "groups[g]", a repeat copy's "primitives[i]#j") and compiles them into frame, offsetting every seed by seedOffset (a repeat copy's index, so the copies differ); tube is the primitive's centre line when it is a tube, which a flow: {tube: true} follows, and nil otherwise. It returns nil for no layers.
func compileDetail(base string, ds []SculptDetail, frame detailFrame, seedOffset int64, tube *compiledTube) (*compiledDetail, error) {
	if len(ds) == 0 {
		return nil, nil
	}
	if len(ds) > SculptMaxDetailLayers {
		return nil, sculptFieldErrFix(subPath(base, "detail"), fmt.Sprintf("keep at most %d layers, combining the ones that overlap", SculptMaxDetailLayers), "has %d detail layers, more than the %d a document, primitive or group may have", len(ds), SculptMaxDetailLayers)
	}
	c := &compiledDetail{origin: frame.origin, rotated: frame.rotated, rot: frame.rot, s: frame.s, fold: frame.fold}
	if c.s == 0 {
		c.s = 1
	}
	for k := range ds {
		d := &ds[k]
		field := func(key string) string { return subPath(base, "detail", k, key) }
		if err := checkFinite(field("amplitude"), d.Amplitude); err != nil {
			return nil, err
		}
		if err := checkFinite(field("scale"), d.Scale); err != nil {
			return nil, err
		}
		scale := d.Scale
		if d.Frequency != nil {
			if err := checkFinite(field("frequency"), *d.Frequency); err != nil {
				return nil, err
			}
			if d.Scale != 0 {
				return nil, sculptFieldErrFix(field("frequency"), "drop frequency or scale", "cannot set both scale and frequency")
			}
			if *d.Frequency <= 0 {
				return nil, sculptFieldErr(field("frequency"), "must be positive, got %v", *d.Frequency)
			}
			scale = 1 / *d.Frequency
		}
		l := detailLayer{amp: d.Amplitude, scale: scale, lacunarity: 2, gain: 0.5, ridge: d.Ridge, invert: d.Invert}
		switch strings.ToLower(strings.TrimSpace(d.Type)) {
		case "fbm":
			l.kind = detailFBM
		case "ridged":
			l.kind = detailRidged
		case "stripes":
			l.kind = detailStripes
		case "voronoi":
			l.kind = detailVoronoi
		case "cracks":
			l.kind = detailCracks
		case "":
			return nil, sculptFieldErr(subPath(base, "detail", k), "every detail layer needs a type: fbm, ridged, stripes, voronoi or cracks")
		default:
			return nil, sculptFieldErr(field("type"), "unknown detail type %q (want fbm, ridged, stripes, voronoi or cracks)", d.Type)
		}
		switch strings.ToLower(strings.TrimSpace(d.Layer)) {
		case "", "mesh", "both":
		case "normal":
			l.normal = true
		default:
			return nil, sculptFieldErr(field("layer"), "unknown detail layer %q (want mesh, normal or both)", d.Layer)
		}
		if scale <= 0 {
			return nil, sculptFieldErr(field("scale"), "must be positive, got %v", d.Scale)
		}
		if d.Amplitude <= 0 {
			return nil, sculptFieldErr(field("amplitude"), "must be positive, got %v", d.Amplitude)
		}
		if d.Amplitude > scale/2 {
			return nil, sculptFieldErrFix(field("amplitude"), fmt.Sprintf("set amplitude to at most %.4g, or raise scale to at least %.4g", scale/2, 2*d.Amplitude), "amplitude %v is more than half the scale %v, so the moved surface would fold over itself", d.Amplitude, scale)
		}
		l.inv = 1 / scale
		l.octaves = 1
		if l.kind == detailStripes {
			if d.Octaves != nil {
				return nil, sculptFieldErrFix(field("octaves"), "drop octaves", "stripes have one wavelength, so they take no octaves")
			}
			if d.Lacunarity != nil {
				return nil, sculptFieldErrFix(field("lacunarity"), "drop lacunarity", "stripes have one wavelength, so they take no lacunarity")
			}
			if d.Gain != nil {
				return nil, sculptFieldErrFix(field("gain"), "drop gain", "stripes have one wavelength, so they take no gain")
			}
			if d.Dir == nil && d.Flow == nil {
				return nil, sculptFieldErrFix(subPath(base, "detail", k), "set dir: [x, y, z], the direction the stripes vary along, or a flow they change along", "a stripes layer needs dir or flow")
			}
			if d.Dir != nil && d.Flow != nil {
				return nil, sculptFieldErrFix(field("dir"), "drop dir: with a flow, the stripes change along the flow", "a stripes layer takes dir or flow, not both")
			}
		} else {
			if d.Dir != nil {
				return nil, sculptFieldErrFix(field("dir"), "drop dir, or use flow to stretch the pattern along a direction", "only stripes have a direction, not %s", strings.ToLower(strings.TrimSpace(d.Type)))
			}
			if l.kind == detailFBM || l.kind == detailRidged {
				l.octaves = 3
			}
			if d.Octaves != nil {
				if *d.Octaves < 1 || *d.Octaves > sculptDetailMaxOctaves {
					return nil, sculptFieldErr(field("octaves"), "must be between 1 and %d, got %d", sculptDetailMaxOctaves, *d.Octaves)
				}
				l.octaves = *d.Octaves
			}
			if d.Lacunarity != nil {
				if err := checkFinite(field("lacunarity"), *d.Lacunarity); err != nil {
					return nil, err
				}
				if *d.Lacunarity <= 1 {
					return nil, sculptFieldErr(field("lacunarity"), "must be greater than 1, got %v", *d.Lacunarity)
				}
				l.lacunarity = *d.Lacunarity
			}
			if d.Gain != nil {
				if err := checkFinite(field("gain"), *d.Gain); err != nil {
					return nil, err
				}
				if *d.Gain <= 0 || *d.Gain > 1 {
					return nil, sculptFieldErr(field("gain"), "must be in (0, 1], got %v", *d.Gain)
				}
				l.gain = *d.Gain
			}
		}
		if d.Dir != nil {
			if err := checkFinite(field("dir"), d.Dir[:]...); err != nil {
				return nil, err
			}
			n := norm3(*d.Dir)
			if n < 1e-12 {
				return nil, sculptFieldErr(field("dir"), "must not be zero length")
			}
			l.dir = scale3(*d.Dir, 1/n)
		}
		for i := range l.octaves {
			l.seeds[i] = detailSeed(d.Seed+seedOffset, i)
		}
		if err := compileFlow(&l, d, field, tube); err != nil {
			return nil, err
		}
		if d.Falloff != nil {
			if err := checkFinite(field("falloff"), *d.Falloff); err != nil {
				return nil, err
			}
			if d.Region == nil {
				return nil, sculptFieldErrFix(field("falloff"), "drop falloff, or add a region it softens the edge of", "falloff is the width of a region's edge, and the layer has no region")
			}
			if *d.Falloff <= 0 {
				return nil, sculptFieldErr(field("falloff"), "must be positive, got %v", *d.Falloff)
			}
		}
		if d.Region != nil {
			reg, err := compileRegion(subPath(base, "detail", k, "region"), d.Region)
			if err != nil {
				return nil, err
			}
			l.region = reg
			l.falloff = scale
			if d.Falloff != nil {
				l.falloff = *d.Falloff
			}
		}
		c.layers = append(c.layers, l)
		c.allAmp += l.amp
		if !l.normal {
			c.amp += l.amp
		}
	}
	c.amp *= c.s
	c.allAmp *= c.s
	return c, nil
}

// compileFlow validates layer d's flow and stretch, written under field, and sets them on l; tube is the primitive's centre line when it is a tube.
func compileFlow(l *detailLayer, d *SculptDetail, field func(string) string, tube *compiledTube) error {
	if d.Stretch != nil {
		if err := checkFinite(field("stretch"), *d.Stretch); err != nil {
			return err
		}
		switch {
		case d.Flow == nil:
			return sculptFieldErrFix(field("stretch"), "drop stretch, or add the flow it stretches the pattern along", "stretch needs a flow to stretch along")
		case l.kind == detailStripes:
			return sculptFieldErrFix(field("stretch"), "drop stretch", "stripes along a flow change along it and have nothing to stretch")
		case *d.Stretch < 1 || *d.Stretch > sculptFlowMaxStretch:
			return sculptFieldErr(field("stretch"), "must be between 1 and %d, got %v", sculptFlowMaxStretch, *d.Stretch)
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
		return sculptFieldErrFix(field("flow"), "set one of tube: true, axis: [x, y, z] or toward: [x, y, z]", "a flow is exactly one of tube, axis and toward, got %d", set)
	}
	l.squash = 1.0 / sculptFlowDefaultStretch
	if d.Stretch != nil {
		l.squash = 1 / *d.Stretch
	}
	switch {
	case fl.Tube:
		if tube == nil {
			return sculptFieldErrFix(field("flow")+".tube", "use axis or toward, or move the layer onto a tube primitive", "only a tube primitive's own detail can follow a tube's centre line")
		}
		l.flow, l.tube = flowTube, tube
		l.arc = make([]float64, len(tube.segs))
		acc := 0.0
		for j := range tube.segs {
			l.arc[j] = acc
			acc += math.Sqrt(tube.segs[j].b2)
		}
	case fl.Axis != nil:
		if err := checkFinite(field("flow")+".axis", fl.Axis[:]...); err != nil {
			return err
		}
		n := norm3(*fl.Axis)
		if n < 1e-12 {
			return sculptFieldErr(field("flow")+".axis", "must not be zero length")
		}
		l.flow, l.fdir = flowAxis, scale3(*fl.Axis, 1/n)
	default:
		if err := checkFinite(field("flow")+".toward", fl.Toward[:]...); err != nil {
			return err
		}
		// The point is written like the frame's positions: about the origin of the frame the layer is evaluated in for a group, and relative to the primitive's centre for a primitive, as a region is.
		l.flow, l.fdir = flowToward, *fl.Toward
		l.fr = max(norm3(*fl.Toward), l.scale)
	}
	return nil
}

// nearestSeg is the index of the sub-segment whose centre line is nearest (x, y, z), the first on a tie; a chunk whose sphere lies farther than the nearest found so far is skipped, which cannot change the result.
func (t *compiledTube) nearestSeg(x, y, z float64) int {
	best, bd := 0, math.Inf(1)
	for ci := range t.chunks {
		c := &t.chunks[ci]
		if math.Sqrt(sq(x-c.c[0])+sq(y-c.c[1])+sq(z-c.c[2]))-c.rad > bd {
			continue
		}
		for j := c.from; j < c.to; j++ {
			if v := t.segs[j].segDist(x, y, z); v < bd {
				best, bd = int(j), v
			}
		}
	}
	return best
}

// compileRegion validates a detail layer's region at field and compiles it as a primitive in the layer's frame.
func compileRegion(field string, r *SculptRegion) (*compiledPrim, error) {
	sub := func(key string) string { return field + "." + key }
	for _, fv := range []struct {
		key string
		vs  []float64
	}{
		{"pos", r.Pos[:]}, {"radius", []float64{r.Radius}}, {"radiusB", []float64{r.RadiusB}}, {"radii", r.Radii[:]}, {"size", r.Size[:]}, {"round", []float64{r.Round}}, {"a", r.A[:]}, {"b", r.B[:]}, {"rot", r.Rot[:]},
	} {
		if err := checkFinite(sub(fv.key), fv.vs...); err != nil {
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
		return nil, sculptFieldErr(sub("shape"), "a detail region is a sphere, ellipsoid, capsule or box, got %q", r.Shape)
	}
	for _, kv := range []struct {
		key string
		set bool
	}{
		{"pos", r.Pos != [3]float64{}}, {"radius", r.Radius != 0}, {"radiusB", r.RadiusB != 0}, {"radii", r.Radii != [3]float64{}}, {"size", r.Size != [3]float64{}}, {"round", r.Round != 0}, {"a", r.A != [3]float64{}}, {"b", r.B != [3]float64{}},
	} {
		if kv.set && !slices.Contains(keys, kv.key) {
			return nil, sculptFieldErr(sub(kv.key), "a %s region has no %s", sh, kv.key)
		}
	}
	cp := &compiledPrim{shape: sh, pos: r.Pos, bone: -1, mirrorBone: -1, group: -1}
	switch sh {
	case "sphere":
		if r.Radius <= 0 {
			return nil, sculptFieldErr(sub("radius"), "region radius must be positive")
		}
		cp.r1 = r.Radius
	case "ellipsoid":
		if r.Radii[0] <= 0 || r.Radii[1] <= 0 || r.Radii[2] <= 0 {
			return nil, sculptFieldErr(sub("radii"), "region radii must be positive")
		}
		cp.radii = r.Radii
	case "capsule":
		if r.Radius <= 0 {
			return nil, sculptFieldErr(sub("radius"), "region radius must be positive")
		}
		if r.RadiusB < 0 {
			return nil, sculptFieldErr(sub("radiusB"), "must not be negative, got %v", r.RadiusB)
		}
		r2 := r.RadiusB
		if r2 == 0 {
			r2 = r.Radius
		}
		cp.a, cp.b, cp.r1, cp.r2 = r.A, r.B, r.Radius, r2
		if r.Rot != [3]float64{} {
			rot := sculptRotation(r.Rot)
			mid := scale3([3]float64{r.A[0] + r.B[0], r.A[1] + r.B[1], r.A[2] + r.B[2]}, 0.5)
			cp.a, cp.b = rotateAbout(rot, mid, r.A), rotateAbout(rot, mid, r.B)
		}
	case "box":
		if r.Size[0] <= 0 || r.Size[1] <= 0 || r.Size[2] <= 0 {
			return nil, sculptFieldErr(sub("size"), "region size must be positive")
		}
		if r.Round < 0 {
			return nil, sculptFieldErr(sub("round"), "must not be negative, got %v", r.Round)
		}
		cp.halfSize = scale3(r.Size, 0.5)
		cp.round = r.Round
	}
	if r.Rot != [3]float64{} && (sh == "ellipsoid" || sh == "box") {
		cp.rotated, cp.rot = true, sculptRotation(r.Rot)
	}
	return cp, nil
}

// primDetailFrame is the frame a primitive's detail is evaluated in: its own rot after its repeat copy's turn and scale, about pos (a capsule's midpoint, a tube's written centroid moved with the copy), after any snap has moved a rigid shape.
func primDetailFrame(p *SculptPrimitive, cp *compiledPrim, xf *repeatXform) detailFrame {
	fr := detailFrame{s: 1, fold: -1}
	if p.Rot != [3]float64{} {
		fr.rotated, fr.rot = true, sculptRotation(p.Rot)
	}
	if xf != nil && xf.geom {
		fr.s = xf.s
		if xf.rotated {
			if fr.rotated {
				fr.rot = mulMat3(xf.r, fr.rot)
			} else {
				fr.rotated, fr.rot = true, xf.r
			}
		}
	}
	switch cp.shape {
	case "capsule":
		fr.origin = scale3([3]float64{cp.a[0] + cp.b[0], cp.a[1] + cp.b[1], cp.a[2] + cp.b[2]}, 0.5)
	case "tube":
		fr.origin = repeatPivot(p)
		if xf != nil {
			fr.origin = xf.point(fr.origin)
		}
		if p.pointFrames != nil {
			// Points written in different frames have their centroid where the frames place them.
			pts := make([][3]float64, len(p.Points))
			for j, q := range p.Points {
				pts[j] = q.Pos
				if xf != nil {
					pts[j] = xf.point(pts[j])
				}
			}
			p.placeOwnFramePoints(pts)
			fr.origin = [3]float64{}
			for _, q := range pts {
				for k := range 3 {
					fr.origin[k] += q[k] / float64(len(pts))
				}
			}
		}
	default:
		fr.origin = cp.pos
	}
	return fr
}

// primDetail is primitive cp's detail displacement of its own distance d at (x, y, z), or d when the field evaluates no detail.
func (f *SculptField) primDetail(cp *compiledPrim, d, x, y, z float64) float64 {
	if cp.detail == nil || f.noDetail {
		return d
	}
	return cp.detail.displace(d, x, y, z, f.normalLayers)
}

// detailReach is how far primitive cp's detail can move its surface in the ball of radius r about (x, y, z) or, when it mirrors, about the reflected centre (mx, my, mz): the wider of the two, which widens the hard union of both halves' intervals.
func (f *SculptField) detailReach(cp *compiledPrim, x, y, z, mx, my, mz, r float64) float64 {
	if cp.detail == nil || f.noDetail {
		return 0
	}
	a := cp.detail.reach(x, y, z, r, f.normalLayers)
	if cp.mirrorAxis != "" {
		a = max(a, cp.detail.reach(mx, my, mz, r, f.normalLayers))
	}
	return a
}

// groupDetail is group g's detail displacement of its folded field gd at (x, y, z), or gd when the field evaluates no detail.
func (f *SculptField) groupDetail(g *compiledGroup, gd, x, y, z float64) float64 {
	if g.detail == nil || f.noDetail {
		return gd
	}
	return g.detail.displace(gd, x, y, z, f.normalLayers)
}

// groupDetailReach is how far group g's detail can move its surface in the ball of radius r about (x, y, z).
func (f *SculptField) groupDetailReach(g *compiledGroup, x, y, z, r float64) float64 {
	if g.detail == nil || f.noDetail {
		return 0
	}
	return g.detail.reach(x, y, z, r, f.normalLayers)
}

// docDetail is the document's detail displacement of the folded field d at (x, y, z), or d when the field evaluates no detail.
func (f *SculptField) docDetail(d, x, y, z float64) float64 {
	if f.detail == nil || f.noDetail {
		return d
	}
	return f.detail.displace(d, x, y, z, f.normalLayers)
}

// docDetailReach is how far the document's detail can move the surface in the ball of radius r about (x, y, z).
func (f *SculptField) docDetailReach(x, y, z, r float64) float64 {
	if f.detail == nil || f.noDetail {
		return 0
	}
	return f.detail.reach(x, y, z, r, f.normalLayers)
}

// sculptDetailMinVoxels and sculptDetailMinOctaveVoxels are how many voxels a mesh layer's wavelength and its finest octave's must span for the grid to draw them rather than alias them into blotches.
const (
	sculptDetailMinVoxels       = 4
	sculptDetailMinOctaveVoxels = 2
)

// detailNeeds is the smallest voxel that samples layer l of a detail scaled by s: 1/4 of its wavelength and 1/2 of its finest octave's.
func detailNeeds(l *detailLayer, s float64) float64 {
	scale := l.scale * s
	lac := l.lacunarity
	if lac == 0 {
		lac = 2
	}
	finest := scale / math.Pow(lac, float64(l.octaves-1))
	return min(scale/sculptDetailMinVoxels, finest/sculptDetailMinOctaveVoxels)
}

// SculptDetailDiagnostics warns, with sculpt-detail-undersampled on the layer's line, about every mesh detail layer whose wavelength is under 4 voxels or whose finest octave is under 2, which the grid aliases into blotches or loses. A repeated primitive's layer is reported once, for the first copy that undersamples it. The fix names the resolution that samples it.
func SculptDetailDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	var out []diag.Diagnostic
	seen := map[[2]int]bool{}
	// sf is the grid that samples the detail, the main solid's or a separate shell's, and setRes the key that sets its resolution.
	check := func(owner string, key [2]int, c *compiledDetail, sf *SculptField, setRes string) {
		for k := range c.layers {
			l := &c.layers[k]
			if l.normal {
				// A normal layer is never meshed; the normal map's texels sample it.
				continue
			}
			need := detailNeeds(l, c.s)
			if need >= sf.voxel || seen[[2]int{key[0], key[1]*SculptMaxDetailLayers + k}] {
				continue
			}
			seen[[2]int{key[0], key[1]*SculptMaxDetailLayers + k}] = true
			field := subPath(owner, "detail", k)
			line, col := sculptFindField(data, field)
			fix := fmt.Sprintf("raise the layer's scale: even resolution %d cannot sample it", SculptMaxResolution)
			if res := sf.resolutionFor(need); res > 0 {
				fix = fmt.Sprintf("set %s to %d or more, or raise the layer's scale", setRes, res)
			}
			kind := [...]string{"fbm", "ridged", "stripes", "voronoi", "cracks"}[l.kind]
			out = append(out, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeSculptDetailUndersampled,
				Stage:    diag.StageBuild,
				File:     file,
				Line:     line,
				Column:   col,
				Field:    field,
				Message:  fmt.Sprintf("%s (%s, scale %.3g m, %d octaves) needs voxels of %.3g m or less, 4 across its wavelength and 2 across its finest octave, but resolution %d samples %.3g m, so the mesh aliases it into blotches or loses it", f.tag(field), kind, l.scale*c.s, l.octaves, need, sf.res, sf.voxel),
				Fix:      fix,
			})
		}
	}
	if f.detail != nil {
		sf, setRes := f, "resolution"
		if f.noMain && len(f.shells) > 0 {
			sf = f.shells[0].field
			setRes = "resolution"
			if sf.resKey != "" {
				setRes = fmt.Sprintf("group %q's resolution", f.groups[f.shells[0].group].name)
			}
		}
		for k := range f.shells {
			if mf := f.shells[k].field; mf.voxel > sf.voxel {
				sf = mf
				setRes = "resolution"
				if mf.resKey != "" {
					setRes = fmt.Sprintf("group %q's resolution", f.groups[f.shells[k].group].name)
				}
			}
		}
		check("", [2]int{2, 0}, f.detail, sf, setRes)
	}
	for i := range f.prims {
		if c := f.prims[i].detail; c != nil {
			sf, setRes := f.gridOf(i)
			check(f.paths[i], [2]int{0, f.srcs[i]}, c, sf, setRes)
		}
	}
	for g := range f.groups {
		c := f.groups[g].detail
		if c == nil || len(f.groups[g].members) == 0 {
			continue
		}
		// A separate group's members may be sampled on shells of their own (shells: member); the coarsest of them decides.
		sf, setRes := f.gridOf(int(f.groups[g].members[0]))
		for _, m := range f.groups[g].members[1:] {
			if mf, mr := f.gridOf(int(m)); mf.voxel > sf.voxel {
				sf, setRes = mf, mr
			}
		}
		check(fmt.Sprintf("groups[%d]", g), [2]int{1, g}, c, sf, setRes)
	}
	return out
}

// eachDetail calls fn for every compiled detail of the field's document, primitives and groups.
func (f *SculptField) eachDetail(fn func(c *compiledDetail)) {
	if f.detail != nil {
		fn(f.detail)
	}
	for i := range f.prims {
		if c := f.prims[i].detail; c != nil {
			fn(c)
		}
	}
	for g := range f.groups {
		if c := f.groups[g].detail; c != nil {
			fn(c)
		}
	}
}

// HasNormalLayers reports whether the document or any primitive or group has a `layer: normal` detail layer, which only a baked normal map carries.
func (f *SculptField) HasNormalLayers() bool {
	has := false
	f.eachDetail(func(c *compiledDetail) {
		for i := range c.layers {
			has = has || c.layers[i].normal
		}
	})
	return has
}

// finestDetail is the smallest wavelength of any detail layer in sculpt units, its finest octave's, or +Inf without detail.
func (f *SculptField) finestDetail() float64 {
	m := math.Inf(1)
	f.eachDetail(func(c *compiledDetail) {
		for i := range c.layers {
			l := &c.layers[i]
			lac := l.lacunarity
			if lac == 0 {
				lac = 2
			}
			m = min(m, l.scale*c.s/math.Pow(lac, float64(l.octaves-1)))
		}
	})
	return m
}

// perlinSlope bounds improved Perlin noise's slope per lattice unit: along each axis at most 1 + 7.5 (the gradients' share is at most 1, and the fade's slope, at most 15/8, times a corner difference of at most 4), so at most 8.5·√3 in all, though 3.2 is the most seen. A Worley distance F1 or F2 changes by at most 1 per lattice unit, so F2 - F1 by at most 2.
const perlinSlope = 8.5 * 1.7320508075688772

// slope bounds how fast the layer's displacement amp·mask·n changes per unit of its frame: the pattern's slope through its flow's map (at most 4 toward a point, 1 + the side vectors' turn per unit length times the tube's reach along a tube), plus amp times the mask's slope, 1.5 / falloff times the region's own.
func (l *detailLayer) slope() float64 {
	// octaves is the multi-octave sum's slope over its first octave's: octave i weighs gain^i at lacunarity^i times the frequency, and the sum is divided by the weights' sum.
	lac, gain := l.lacunarity, l.gain
	if lac == 0 {
		lac = 2
	}
	if gain == 0 {
		gain = 0.5
	}
	var num, den float64
	w, f := 1.0, 1.0
	for range l.octaves {
		num += w * f
		den += w
		w *= gain
		f *= lac
	}
	octaves := num / den
	var g float64
	switch l.kind {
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
		g = perlinSlope * l.inv * octaves
	}
	// A ridge folds the pattern with 1 - 2·abs(n), doubling its slope.
	if l.kind == detailRidged || (l.ridge && l.kind != detailVoronoi) {
		g *= 2
	}
	switch l.flow {
	case flowToward:
		if l.kind != detailStripes {
			g *= 4
		}
	case flowTube:
		turn := 0.0
		for j := range l.tube.segs {
			sg := &l.tube.segs[j]
			if sg.b2 > 1e-24 {
				turn = max(turn, norm3(sg.ds)/math.Sqrt(sg.b2))
			}
		}
		// The offsets reach the tube's largest radius plus half-width, plus the layer's own amplitude; the side vector's turn moves them by that much per unit turn, and normalising it can double that.
		g *= 1 + 2*turn*(l.tube.all.pad+l.amp)
	}
	s := l.amp * g
	if l.region != nil {
		lr := l.region.lipschitz()
		if l.region.shape == "ellipsoid" {
			r := l.region.radii
			lr = max(r[0], r[1], r[2]) / min(r[0], r[1], r[2])
		}
		s += l.amp * 1.5 / l.falloff * lr
	}
	return s
}

// slope bounds how fast the detail's mesh layers, and its normal layers too with normals, change the distance per metre: their slopes added, unchanged by the frame's scale, which scales the amplitudes and the wavelengths alike.
func (c *compiledDetail) slope(normals bool) float64 {
	var s float64
	for i := range c.layers {
		if !c.layers[i].normal || normals {
			s += c.layers[i].slope()
		}
	}
	return s
}

// Lipschitz bounds how fast the field's distance changes per metre, taking every primitive's own distance to change by at most 1 as the samplers do: 1 plus the steepest primitive's detail, the steepest group's detail and the document's detail, which a smooth or hard union, subtraction or intersection of operands never exceeds; a sharpWith seam, whose blend radius follows its neighbours' distances, can add up to 3/4 of that. It is 1 for a field without detail or seams.
func (f *SculptField) Lipschitz() float64 {
	if f.noDetail {
		return 1
	}
	var ps, gs float64
	pairs := false
	for i := range f.prims {
		if c := f.prims[i].detail; c != nil {
			ps = max(ps, c.slope(f.normalLayers))
		}
		pairs = pairs || len(f.prims[i].pairs) > 0
	}
	for g := range f.groups {
		if c := f.groups[g].detail; c != nil {
			gs = max(gs, c.slope(f.normalLayers))
		}
	}
	l := 1 + ps + gs
	if f.detail != nil {
		l += f.detail.slope(f.normalLayers)
	}
	if pairs {
		l *= 1.75
	}
	return l
}
