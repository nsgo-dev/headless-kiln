package blendgpmod

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Vertex Weight Proximity and Angle flags (GreasePencilWeightProximityModifierData.flag and GreasePencilWeightAngleModifierData.flag).
const (
	proximityInvert = 1 << 0
	proximityMul    = 1 << 1
	angleMul        = 1 << 5
	angleInvert     = 1 << 6
	angleWorld      = 1
)

// weightProximity is the Vertex Weight Proximity modifier: it sets each selected point's weight in the target vertex group from its distance to the object in world space, the layer's transform left out as Blender does, 0 at the start distance and 1 at the end one, clamped.
func weightProximity(e *Eval, md blend.Modifier) error {
	v := md.Value
	ob := md.Objects["object"]
	if ob == nil {
		return nil
	}
	// Blender measures from the points as if the layer's transform were none.
	world := e.Object.World
	at := ob.World.Point([3]float64{})
	lo, hi := v.Float("dist_start"), v.Float("dist_end")
	flag := v.Int("flag")
	setWeights(e, md, v.String("target_vgname"), flag&proximityInvert != 0, flag&proximityMul != 0, v.Float("min_weight"), func(s *blend.Stroke, i int) float64 {
		p := s.Positions[i]
		d := vlen(vsub(world.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])}), at))
		if hi == lo {
			if d >= hi {
				return 1
			}
			return 0
		}
		return max(0, min(1, (d-lo)/(hi-lo)))
	})
	return nil
}

// weightAngle is the Vertex Weight Angle modifier: it sets each selected point's weight in the target vertex group from the direction of the stroke there, from the point before it (the first point taking the first segment's), in the object's space or the world's, the layer's transform left out. The direction is projected on the plane across the axis and the weight is one less the absolute cosine between it and the line in that plane at the angle from the next axis round (Y for X, Z for Y); a direction along the axis weighs 1 - √3/2 as Blender's does. Blender's Z axis weighs directions in a way kiln does not match, which is noted.
func weightAngle(e *Eval, md blend.Modifier) error {
	v := md.Value
	axis := int(v.Int("axis"))
	if axis < 0 || axis > 1 {
		return unsupported("the Z axis")
	}
	a := v.Float("angle")
	var u, along [3]float64
	along[axis] = 1
	u[(axis+1)%3], u[(axis+2)%3] = math.Cos(a), math.Sin(a)
	// As for proximity, the layer's transform is left out, as Blender does.
	space := blend.Identity()
	if v.Int("space") == angleWorld {
		space = e.Object.World
	}
	flag := v.Int("flag")
	setWeights(e, md, v.String("target_vgname"), flag&angleInvert != 0, flag&angleMul != 0, v.Float("min_weight"), func(s *blend.Stroke, i int) float64 {
		if len(s.Positions) < 2 {
			return 0
		}
		p, q := s.Positions[max(i-1, 0)], s.Positions[max(i, 1)]
		d := space.Vector([3]float64{float64(q[0] - p[0]), float64(q[1] - p[1]), float64(q[2] - p[2])})
		d = vsub(d, vscale(along, vdot(d, along)))
		if vlen(d) == 0 {
			return 1 - math.Sqrt(3)/2
		}
		return 1 - math.Abs(vdot(vnorm(d), u))
	})
	return nil
}

// setWeights sets the weight of each point of the strokes md selects in vertex group target to weight's, inverted, multiplied by the point's weight there before and raised to the minimum as asked; the points its influence's vertex group weighs 0 keep theirs.
func setWeights(e *Eval, md blend.Modifier, target string, invert, mul bool, least float64, weight func(s *blend.Stroke, i int) float64) {
	if target == "" {
		return
	}
	g := slices.Index(e.Drawing.VertexGroups, target)
	if g < 0 {
		e.Drawing.VertexGroups = append(e.Drawing.VertexGroups, target)
		g = len(e.Drawing.VertexGroups) - 1
	}
	for _, si := range e.Strokes(md) {
		s := &e.Drawing.Strokes[si]
		mask := e.weights(md, s)
		ws := make([]float64, len(s.Positions))
		for i := range ws {
			ws[i] = weight(s, i)
		}
		if s.Weights == nil {
			s.Weights = make([][]blend.Weight, len(s.Positions))
		}
		for i, w := range ws {
			if mask != nil && mask[i] <= 0 {
				continue
			}
			if invert {
				w = 1 - w
			}
			old := slices.IndexFunc(s.Weights[i], func(x blend.Weight) bool { return x.Group == g })
			if mul {
				if old >= 0 {
					w *= float64(s.Weights[i][old].Weight)
				} else {
					w = 0
				}
			}
			w = max(w, least)
			ps := slices.Clone(s.Weights[i])
			if old >= 0 {
				ps[old].Weight = float32(w)
			} else {
				ps = append(ps, blend.Weight{Group: g, Weight: float32(w)})
			}
			s.Weights[i] = ps
		}
	}
}
