package authornormal

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ArrayOffsetMode selects how the per-step translation, rotation and scale of a linear array combine.
type ArrayOffsetMode string

const (
	// ArrayOffsetIndependent places copies on a straight line and applies the rotation and scale steps to each copy in place.
	ArrayOffsetIndependent ArrayOffsetMode = "independent"
	// ArrayOffsetObject composes each copy's whole transform with the step transform, like Blender's Object Offset, so a rotation step curls the copies along an arc or spiral.
	ArrayOffsetObject ArrayOffsetMode = "object"
)

// ParseArrayOffsetMode parses an -offset-mode flag value. Empty defaults to independent.
func ParseArrayOffsetMode(s string) (ArrayOffsetMode, error) {
	switch ArrayOffsetMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", ArrayOffsetIndependent:
		return ArrayOffsetIndependent, nil
	case ArrayOffsetObject:
		return ArrayOffsetObject, nil
	default:
		return "", fmt.Errorf("unknown array offset mode %q (want independent or object)", s)
	}
}

// normalizeObjectJitter validates OffsetMode and the per-copy random transform options.
func (o *MeshArrayOptions) normalizeObjectJitter() error {
	om, err := ParseArrayOffsetMode(string(o.OffsetMode))
	if err != nil {
		return fmt.Errorf("array: %w", err)
	}
	o.OffsetMode = om
	if om == ArrayOffsetObject {
		if o.Mode != ArrayModeLinear {
			return fmt.Errorf("array: offset mode object needs linear mode, got %s", o.Mode)
		}
		// A non-uniform scale step composed with a rotation step shears later copies, which a TRS copy transform cannot hold.
		s := o.ScaleStep
		uniform := (!o.HasScaleStep && s == [3]float64{}) || (s[0] == s[1] && s[1] == s[2])
		if o.RotStep != [3]float64{} && !uniform {
			return fmt.Errorf("array: offset mode object needs a uniform scale step with a rotation step, got %v", s)
		}
	}
	if !isFiniteVec3(o.RotJitter) || o.RotJitter[0] < 0 || o.RotJitter[1] < 0 || o.RotJitter[2] < 0 {
		return fmt.Errorf("array: rot-jitter must be finite and >= 0, got %v", o.RotJitter)
	}
	if !isFiniteFloat(o.ScaleJitter) || o.ScaleJitter < 0 || o.ScaleJitter >= 1 {
		return fmt.Errorf("array: scale-jitter must be finite and in [0, 1), got %v", o.ScaleJitter)
	}
	return nil
}

// computeArrayTransforms returns the per-copy transforms for opts, then applies the seeded per-copy jitter.
func computeArrayTransforms(opts MeshArrayOptions, bboxSize [3]float64) []math3d.Transform {
	var out []math3d.Transform
	if opts.OffsetMode == ArrayOffsetObject && opts.Mode == ArrayModeLinear {
		out = objectOffsetArrayTransforms(opts, bboxSize)
	} else {
		out = computeArrayLayoutTransforms(opts, bboxSize)
	}
	jitterArrayTransforms(out, opts)
	return out
}

// arrayQuat64 is a float64 quaternion so composing many steps does not accumulate float32 error.
type arrayQuat64 struct{ x, y, z, w float64 }

func (a arrayQuat64) Mul(b arrayQuat64) arrayQuat64 {
	return arrayQuat64{
		x: a.w*b.x + a.x*b.w + a.y*b.z - a.z*b.y,
		y: a.w*b.y - a.x*b.z + a.y*b.w + a.z*b.x,
		z: a.w*b.z + a.x*b.y - a.y*b.x + a.z*b.w,
		w: a.w*b.w - a.x*b.x - a.y*b.y - a.z*b.z,
	}
}

func (a arrayQuat64) rotate(v [3]float64) [3]float64 {
	// v' = v + 2w(q x v) + 2 q x (q x v)
	tx := 2 * (a.y*v[2] - a.z*v[1])
	ty := 2 * (a.z*v[0] - a.x*v[2])
	tz := 2 * (a.x*v[1] - a.y*v[0])
	return [3]float64{
		v[0] + a.w*tx + (a.y*tz - a.z*ty),
		v[1] + a.w*ty + (a.z*tx - a.x*tz),
		v[2] + a.w*tz + (a.x*ty - a.y*tx),
	}
}

func arrayQuat64Axis(axis int, deg float64) arrayQuat64 {
	h := deg * math.Pi / 360.0
	q := arrayQuat64{w: math.Cos(h)}
	switch axis {
	case 0:
		q.x = math.Sin(h)
	case 1:
		q.y = math.Sin(h)
	default:
		q.z = math.Sin(h)
	}
	return q
}

// arrayEulerQuat64 matches eulerDegXYZToQuat (X first, then Y, then Z) in float64.
func arrayEulerQuat64(deg [3]float64) arrayQuat64 {
	return arrayQuat64Axis(2, deg[2]).Mul(arrayQuat64Axis(1, deg[1])).Mul(arrayQuat64Axis(0, deg[0]))
}

// objectOffsetArrayTransforms returns copy k = step^k, where step translates by the linear offset, then rotates by RotStep and scales by ScaleStep in the previous copy's frame.
func objectOffsetArrayTransforms(opts MeshArrayOptions, bboxSize [3]float64) []math3d.Transform {
	t := [3]float64{
		opts.Offset[0] + opts.Relative[0]*bboxSize[0],
		opts.Offset[1] + opts.Relative[1]*bboxSize[1],
		opts.Offset[2] + opts.Relative[2]*bboxSize[2],
	}
	qStep := arrayEulerQuat64(opts.RotStep)
	pos := [3]float64{}
	rot := arrayQuat64{w: 1}
	scale := [3]float64{1, 1, 1}
	out := make([]math3d.Transform, opts.Count)
	for i := range opts.Count {
		out[i] = math3d.Transform{
			Pos:   math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])},
			Rot:   math3d.Quat{X: float32(rot.x), Y: float32(rot.y), Z: float32(rot.z), W: float32(rot.w)},
			Scale: math3d.Vec3{X: float32(scale[0]), Y: float32(scale[1]), Z: float32(scale[2])},
		}
		// prev * step: the step's translation is scaled and rotated by the previous copy before it is added.
		d := rot.rotate([3]float64{scale[0] * t[0], scale[1] * t[1], scale[2] * t[2]})
		pos = [3]float64{pos[0] + d[0], pos[1] + d[1], pos[2] + d[2]}
		rot = rot.Mul(qStep)
		if n := math.Sqrt(rot.x*rot.x + rot.y*rot.y + rot.z*rot.z + rot.w*rot.w); n > 0 {
			rot = arrayQuat64{rot.x / n, rot.y / n, rot.z / n, rot.w / n}
		}
		scale = [3]float64{scale[0] * opts.ScaleStep[0], scale[1] * opts.ScaleStep[1], scale[2] * opts.ScaleStep[2]}
	}
	return out
}

// jitterArrayTransforms adds seeded per-copy random rotation, uniform scale and (outside grid mode, whose -jitter keeps its own stream) translation.
func jitterArrayTransforms(out []math3d.Transform, opts MeshArrayOptions) {
	posJitter := opts.Mode != ArrayModeGrid && opts.Jitter > 0
	rotJitter := opts.RotJitter != [3]float64{}
	if !posJitter && !rotJitter && opts.ScaleJitter == 0 {
		return
	}
	// A stream separate from grid jitter's keeps grid output unchanged when rotation or scale jitter is added.
	s := uint64(opts.Seed)
	rng := rand.New(rand.NewPCG(s^0xd1b54a32d192ed03, s*0x94d049bb133111eb+0x2545f4914f6cdd1d))
	sym := func(a float64) float64 { return (rng.Float64()*2 - 1) * a }
	for i := range out {
		tr := &out[i]
		// Draw every value for every copy so each option's numbers do not depend on which others are set.
		dp := [3]float64{sym(1), sym(1), sym(1)}
		dr := [3]float64{sym(1), sym(1), sym(1)}
		ds := sym(1)
		if posJitter {
			tr.Pos = math3d.Vec3{
				X: tr.Pos.X + float32(dp[0]*opts.Jitter),
				Y: tr.Pos.Y + float32(dp[1]*opts.Jitter),
				Z: tr.Pos.Z + float32(dp[2]*opts.Jitter),
			}
		}
		if rotJitter {
			q := eulerDegXYZToQuat(dr[0]*opts.RotJitter[0], dr[1]*opts.RotJitter[1], dr[2]*opts.RotJitter[2])
			tr.Rot = tr.Rot.Mul(q).Norm()
		}
		if opts.ScaleJitter > 0 {
			f := float32(1 + ds*opts.ScaleJitter)
			tr.Scale = math3d.Vec3{X: tr.Scale.X * f, Y: tr.Scale.Y * f, Z: tr.Scale.Z * f}
		}
	}
}
