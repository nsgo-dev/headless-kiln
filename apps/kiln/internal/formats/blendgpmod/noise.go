package blendgpmod

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Noise modifier was written from what Blender 5.2 evaluates for strokes of every shape, observed through bpy across seeds, names, factors, scales, offsets, frames and steps (testdata/gen/make_gpnoise_fixtures.py records the fixture the tests hold it to), without reference to Blender's source:
//
//   - Each stroke draws its noise from a table of numbers in [0, 1], number j of the table of seed s being lookup3(lookup3(s, j), 0) / (2³² - 1), with lookup3 Bob Jenkins' public-domain hash of two words as Cycles' hash_uint2 (Apache-2.0, intern/cycles/util/hash.h) computes it. A search over compositions of lookup3, Wang's hash and drand48 against thousands of observed values found this one, which then matched every value observed to float precision.
//   - The seed is the modifier's seed plus a hash of the object's name and one of the modifier's name (h = 37h + b over the names' UTF-8 bytes, wrapping at 2³²: renaming an object A to B moves its noise as raising the seed by one does, and AA to BA as raising it by 37), plus the stroke's index in the drawing; with Random on, plus the scene frame over the step, rounded towards zero, or in Keyframe mode the frame of the key shown. Thickness, position, strength and UV rotation read the tables of that seed plus 0, 2, 3 and 4.
//   - Point i reads the table at t = i·scale + offset, linearly between numbers ⌊t⌋ + 1 and ⌊t⌋ + 2, whatever the stroke's length or spacing.
//   - A point moves by (2n - 1)·0.1·factor, n the number read, along the cross product of its tangent and the stroke's normal: the tangent is the mean of the directions of the segments either side (the next one's alone where they cancel, the one segment's at an open stroke's ends), and the normal is Newell's normal of the stroke's points or, for a straight stroke, the cross product of +Z and the first tangent. A vertical straight stroke stays put, and a one-point stroke moves along +Y.
//   - The radius is scaled by 1 + (2n - 1)·factor, not below 0; the opacity by 1 - n·factor, clamped to [0, 1]; and (2n - 1)·factor·π/2 is added to the rotation, clamped to ±π/2. The vertex group weight scales every factor.

// Noise settings (GreasePencilNoiseModifierData.flag and noise_mode).
const (
	noiseRandom   = 1 << 0
	noiseKeyframe = 1
)

// noise is the Noise modifier, which jitters the positions, radii, opacities and rotations of the strokes' points by a noise along each stroke. With Random on in Step mode its noise changes every step frames, which kiln draws as it is at the frame the key is evaluated at, the frame shown or for another key its first frame, with a note.
func noise(e *Eval, md blend.Modifier) error {
	v := md.Value
	fpos, fthick, fstrength, fuv := v.Float("factor"), v.Float("factor_thickness"), v.Float("factor_strength"), v.Float("factor_uvs")
	scale, offset := v.Float("noise_scale"), v.Float("noise_offset")
	seed := uint32(v.Int("seed")) + nameHash(e.Object.Name) + nameHash(md.Name)
	if v.Int("flag")&noiseRandom != 0 {
		if v.Int("noise_mode") == noiseKeyframe {
			seed += uint32(e.Key.Start)
		} else {
			step := max(1, int(v.Int("step")))
			frame := e.Key.Start
			if e.Key.Shown {
				frame = int(math.Floor(e.Key.Frame))
			}
			// Go's integer division rounds towards zero, as Blender's step does at negative frames.
			seed += uint32(frame / step)
			e.Note("the Noise modifier %s changes its noise every %d frames, which kiln draws as it is at frame %d", md.Name, step, frame)
		}
	}
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		n := len(s.Positions)
		if n == 0 {
			continue
		}
		w := e.weights(md, s)
		weight := func(p int) float64 {
			if w == nil {
				return 1
			}
			return w[p]
		}
		base := seed + uint32(i)
		var dirs [][3]float64
		if fpos != 0 {
			dirs = noiseDirections(s)
		}
		if fuv != 0 && s.Rotation == nil {
			s.Rotation = make([]float32, n)
		}
		for p := range n {
			t := float64(p)*scale + offset
			k := weight(p)
			if fpos != 0 {
				d := (2*noiseAt(base+2, t) - 1) * 0.1 * fpos * k
				for c := range 3 {
					s.Positions[p][c] = float32(float64(s.Positions[p][c]) + dirs[p][c]*d)
				}
			}
			if fthick != 0 {
				s.Radius[p] = float32(max(0, float64(s.Radius[p])*(1+(2*noiseAt(base, t)-1)*fthick*k)))
			}
			if fstrength != 0 {
				s.Opacity[p] = clamp01(float32(float64(s.Opacity[p]) * (1 - noiseAt(base+3, t)*fstrength*k)))
			}
			if fuv != 0 {
				r := float64(s.Rotation[p]) + (2*noiseAt(base+4, t)-1)*fuv*k*math.Pi/2
				s.Rotation[p] = float32(max(-math.Pi/2, min(math.Pi/2, r)))
			}
		}
	}
	return nil
}

// nameHash is the hash of a name that seeds the Noise modifier: h = 37h + b over its UTF-8 bytes, wrapping at 2³².
func nameHash(name string) uint32 {
	var h uint32
	for i := range len(name) {
		h = h*37 + uint32(name[i])
	}
	return h
}

// noiseAt reads the noise table of seed at t, linearly between its numbers ⌊t⌋ + 1 and ⌊t⌋ + 2.
func noiseAt(seed uint32, t float64) float64 {
	j := math.Floor(t)
	a, b := noiseNumber(seed, uint32(int64(j)+1)), noiseNumber(seed, uint32(int64(j)+2))
	return a + (b-a)*(t-j)
}

// noiseNumber is number j of the noise table of seed, in [0, 1].
func noiseNumber(seed, j uint32) float64 {
	return float64(hashUint2(hashUint2(seed, j), 0)) / math.MaxUint32
}

// hashUint2 is Bob Jenkins' lookup3 hash of two words (public domain), as Cycles' hash_uint2 computes it (Apache-2.0, intern/cycles/util/hash.h).
func hashUint2(kx, ky uint32) uint32 {
	rot := func(x uint32, k uint) uint32 { return x<<k | x>>(32-k) }
	a := uint32(0xdeadbeef + 2<<2 + 13)
	b, c := a, a
	b += ky
	a += kx
	c ^= b
	c -= rot(b, 14)
	a ^= c
	a -= rot(c, 11)
	b ^= a
	b -= rot(a, 25)
	c ^= b
	c -= rot(b, 16)
	a ^= c
	a -= rot(c, 4)
	b ^= a
	b -= rot(a, 14)
	c ^= b
	c -= rot(b, 24)
	return c
}

// noiseDirections returns the direction each point of s moves along by its position noise: the cross product of its tangent and the stroke's normal, normalized.
func noiseDirections(s *blend.Stroke) [][3]float64 {
	n := len(s.Positions)
	out := make([][3]float64, n)
	if n == 1 {
		out[0] = [3]float64{0, 1, 0}
		return out
	}
	ps := make([][3]float64, n)
	for i, p := range s.Positions {
		ps[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	segment := func(i, j int) [3]float64 { return vnorm(vsub(ps[j], ps[i])) }
	tangents := make([][3]float64, n)
	for i := range n {
		switch {
		case !s.Cyclic && i == 0:
			tangents[i] = segment(0, 1)
		case !s.Cyclic && i == n-1:
			tangents[i] = segment(n-2, n-1)
		default:
			next := segment(i, (i+1)%n)
			// Segments that turn straight back cancel, which rounding leaves a little short of zero.
			if mean := vadd(segment((i+n-1)%n, i), next); vlen(mean) > 1e-6 {
				tangents[i] = vnorm(mean)
			} else {
				tangents[i] = next
			}
		}
	}
	// Newell's normal of the stroke's points, taken as a closed polygon.
	var normal [3]float64
	for i := range n {
		a, b := ps[i], ps[(i+1)%n]
		normal[0] += (a[1] - b[1]) * (a[2] + b[2])
		normal[1] += (a[2] - b[2]) * (a[0] + b[0])
		normal[2] += (a[0] - b[0]) * (a[1] + b[1])
	}
	// The points of a straight stroke, which have no normal, leave rounding error of their own size squared at most.
	if vlen(normal) > 1e-12 {
		normal = vnorm(normal)
	} else {
		normal = vnorm(vcross([3]float64{0, 0, 1}, tangents[0]))
	}
	for i := range n {
		out[i] = vnorm(vcross(tangents[i], normal))
	}
	return out
}
