// Package vectorfield builds the 3D velocity fields GPU particle systems sample, `kiln vectorfield`: divergence-free curl noise, vortices, attractors and repulsors summed over a uniform wind and deflected along an obstacle's surface, sampled at cell centres of a box and written as Unreal's FGA, Unity VFX Graph's VF, raw RGB volumes or a slice atlas.
package vectorfield

import (
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"math"
)

// Vec is a position in metres or a velocity in metres per second, in glTF's right-handed Y-up frame.
type Vec = [3]float64

// Curl is seeded 3D curl noise; Strength 0 leaves it out.
type Curl struct {
	// Strength scales media.CurlNoise3D, whose speeds mostly stay within 1, in m/s.
	Strength float64
	// Scale is the size of the coarsest noise cell in metres.
	Scale   float64
	Octaves int
	Seed    int64
}

// Vortex swirls about an axis through Center, counterclockwise seen from the tip of Axis for a positive Strength. The speed is Strength at Radius from the axis, rises linearly inside it and fades as a Gaussian beyond, so the field is smooth on the axis and divergence-free everywhere.
type Vortex struct {
	Center, Axis     Vec
	Strength, Radius float64
}

// Attractor pulls toward Center, or pushes away for a negative Strength, with the vortex's radial profile: Strength at Radius, zero at the centre and fading beyond.
type Attractor struct {
	Center           Vec
	Strength, Radius float64
}

// Obstacle deflects the field along a surface: within Falloff of it the component along the surface normal is removed, fully at the surface and less with a smoothstep of distance, and inside it the field is zero.
type Obstacle struct {
	Falloff float64
	// Nearest returns the signed distance to the surface, negative inside, and the unit outward gradient of that distance; surfaces beyond limit may report ±limit and a zero gradient.
	Nearest func(p Vec, limit float64) (float64, Vec)
}

// Field is the sum of its sources, deflected by Obstacle when there is one.
type Field struct {
	Wind       Vec
	Curl       Curl
	Vortices   []Vortex
	Attractors []Attractor
	Obstacle   *Obstacle
	// Scale multiplies the whole field.
	Scale float64
}

// Validate reports the first source that cannot be sampled.
func (f *Field) Validate() error {
	if !finite(f.Wind[:]...) || !finite(f.Scale, f.Curl.Strength, f.Curl.Scale) {
		return errors.New("wind, scale and curl values must be finite")
	}
	if f.Curl.Strength != 0 && (f.Curl.Scale <= 0 || f.Curl.Octaves < 1 || f.Curl.Octaves > 8) {
		return fmt.Errorf("curl noise needs a positive scale and 1-8 octaves, got scale %v and %d octaves", f.Curl.Scale, f.Curl.Octaves)
	}
	for i, v := range f.Vortices {
		if !finite(append(append(v.Center[:], v.Axis[:]...), v.Strength, v.Radius)...) || v.Radius <= 0 || length(v.Axis) == 0 {
			return fmt.Errorf("vortex %d needs finite values, a non-zero axis and a positive radius", i+1)
		}
	}
	for i, a := range f.Attractors {
		if !finite(append(a.Center[:], a.Strength, a.Radius)...) || a.Radius <= 0 {
			return fmt.Errorf("attractor %d needs finite values and a positive radius", i+1)
		}
	}
	if f.Obstacle != nil && (!(f.Obstacle.Falloff > 0) || math.IsInf(f.Obstacle.Falloff, 0) || f.Obstacle.Nearest == nil) {
		return fmt.Errorf("the obstacle needs a positive falloff, got %v", f.Obstacle.Falloff)
	}
	return nil
}

// At is the velocity at p.
func (f *Field) At(p Vec) Vec {
	v := f.Wind
	if c := f.Curl; c.Strength != 0 {
		x, y, z := mediatrimsheet.CurlNoise3D(p[0]/c.Scale, p[1]/c.Scale, p[2]/c.Scale, c.Octaves, c.Seed)
		v = add(v, Vec{x * c.Strength, y * c.Strength, z * c.Strength})
	}
	for _, vx := range f.Vortices {
		axis := scale(vx.Axis, 1/length(vx.Axis))
		r := sub(p, vx.Center)
		r = sub(r, scale(axis, dot(r, axis)))
		// cross(axis, r) has length |r|, so the profile is divided by it: speed = Strength·(d/R)·e^((1-(d/R)²)/2).
		d := length(r) / vx.Radius
		v = add(v, scale(cross(axis, r), vx.Strength/vx.Radius*math.Exp(0.5*(1-d*d))))
	}
	for _, a := range f.Attractors {
		r := sub(a.Center, p)
		d := length(r) / a.Radius
		v = add(v, scale(r, a.Strength/a.Radius*math.Exp(0.5*(1-d*d))))
	}
	if o := f.Obstacle; o != nil {
		dist, n := o.Nearest(p, o.Falloff)
		switch {
		case dist <= 0:
			v = Vec{}
		case dist < o.Falloff:
			t := dist / o.Falloff
			keep := t * t * (3 - 2*t)
			v = sub(v, scale(n, (1-keep)*dot(v, n)))
		}
	}
	return scale(v, f.Scale)
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func add(a, b Vec) Vec           { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec) Vec           { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a Vec, s float64) Vec { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec) float64       { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func length(a Vec) float64       { return math.Sqrt(dot(a, a)) }
func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
