package blendmod

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Simple Deform methods.
const (
	sdTwist   = 1
	sdBend    = 2
	sdTaper   = 3
	sdStretch = 4
)

// bendPlane holds, for each deform axis, the axis a bend runs along and the axis it curls towards.
var bendPlane = [3][2]int{{2, 1}, {2, 0}, {0, 1}}

// SimpleDeform is the Simple Deform modifier, in the object's space or the origin object's. Its amount, an angle for twist and bend and a factor for taper and stretch, is spread over the span its limits cut from the mesh's bounds along the axis it works along (the deform axis, or for bend the axis it runs along), and each vertex deforms by its coordinate on that axis held within the span:
//
//   - twist turns the vertex about the deform axis by amount times the coordinate;
//   - bend wraps the run axis around a circle of radius 1/k (k = amount/span) curling towards the next axis, past the span going on straight along the tangent;
//   - taper scales the other two axes by 1 + k times the coordinate;
//   - stretch moves the vertex along the deform axis by k times the coordinate and scales the other two by 1 + k(c² - 1).
//
// Axes locked for twist, taper and stretch stay where they are; the vertex group mixes each vertex between where it was and where it deforms to.
func SimpleDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	method := v.Int("mode")
	if method < sdTwist || method > sdStretch {
		return nil, fmt.Errorf("deform method %d is not evaluated", method)
	}
	axis := int(v.Int("deform_axis"))
	if axis < 0 || axis > 2 {
		return nil, fmt.Errorf("deform axis %d is not evaluated", axis)
	}
	lockBits := v.Int("axis")
	var locked [3]bool
	if method != sdBend {
		for i := range 3 {
			locked[i] = i != axis && lockBits&(1<<i) != 0
		}
	}
	weights := groupWeights(o, m, v.String("vgroup_name"), v.Int("flag")&1 != 0)
	to, from := blend.Identity(), blend.Identity()
	if origin := md.Objects["origin"]; origin != nil {
		to, from = localTo(o, origin)
	}
	along := axis
	if method == sdBend {
		along = bendPlane[axis][0]
	}
	return movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range ps {
			c := to.Point(f64(p))[along]
			lo, hi = min(lo, c), max(hi, c)
		}
		limit := v.Floats("limit")
		if len(limit) == 2 {
			span := hi - lo
			lo, hi = lo+limit[0]*span, lo+limit[1]*span
		}
		span := hi - lo
		if span <= 0 {
			return func(_ int, p [3]float64) [3]float64 { return p }
		}
		k := v.Float("factor") / span
		deform := func(q [3]float64) [3]float64 {
			var keep [3]float64
			for i := range 3 {
				if locked[i] {
					keep[i], q[i] = q[i], 0
				}
			}
			c := min(max(q[along], lo), hi)
			switch method {
			case sdTwist:
				i, j := (axis+1)%3, (axis+2)%3
				s, co := math.Sincos(k * c)
				q[i], q[j] = q[i]*co-q[j]*s, q[i]*s+q[j]*co
			case sdBend:
				if k != 0 {
					u, w := bendPlane[axis][0], bendPlane[axis][1]
					r := 1 / k
					s, co := math.Sincos(k * c)
					past := q[u] - c
					q[u], q[w] = (r-q[w])*s+past*co, r-(r-q[w])*co+past*s
				}
			case sdTaper:
				sc := 1 + k*c
				for i := range 3 {
					if i != axis {
						q[i] *= sc
					}
				}
			case sdStretch:
				sc := 1 + k*(c*c-1)
				for i := range 3 {
					if i != axis {
						q[i] *= sc
					}
				}
				q[axis] += k * c
			}
			for i := range 3 {
				q[i] += keep[i]
			}
			return q
		}
		return func(vi int, p [3]float64) [3]float64 {
			w := weightAt(weights, vi)
			if w == 0 {
				return p
			}
			return lerp3(p, from.Point(deform(to.Point(p))), w)
		}
	}), nil
}

// The Cast shapes and flags.
const (
	castSphere   = 0
	castCylinder = 1
	castCuboid   = 2

	castInvert       = 1
	castX            = 2
	castY            = 4
	castZ            = 8
	castTransform    = 16
	castRadiusAsSize = 32
)

// Cast is the Cast modifier: each vertex moves by factor (times its vertex group weight) towards a sphere, a cylinder about the Z axis or a cube, centred on the object's origin or the control object's, in the control object's space when it uses its transform. The shape's size is the radius when the radius sets it, else the size; when that is 0, the mean distance of the vertices from the centre for a sphere or a cylinder, and for a cube the furthest any vertex reaches along each axis. A radius above 0 also leaves alone the vertices further than it from the centre (from the axis for the cylinder, along any axis for the cube). Only the enabled axes move, the cylinder never along Z.
func Cast(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	shape := v.Int("type")
	if shape < castSphere || shape > castCuboid {
		return nil, fmt.Errorf("cast type %d is not evaluated", shape)
	}
	flag := v.Int("flag")
	axes := [3]bool{flag&castX != 0, flag&castY != 0, flag&castZ != 0}
	if shape == castCylinder {
		axes[2] = false
	}
	factor, radius := v.Float("fac"), v.Float("radius")
	size := v.Float("size")
	if flag&castRadiusAsSize != 0 {
		size = radius
	}
	weights := groupWeights(o, m, v.String("defgrp_name"), flag&castInvert != 0)
	// to takes a vertex to the space the shape is cast in, from back; centre is the shape's centre in the object's space.
	to, from := blend.Identity(), blend.Identity()
	var centre [3]float64
	if ctl := md.Objects["object"]; ctl != nil {
		if flag&castTransform != 0 {
			to, from = localTo(o, ctl)
		} else {
			inv, _ := o.World.Inverse()
			centre = inv.Point([3]float64{ctl.World[12], ctl.World[13], ctl.World[14]})
			to = blend.Mat4{0: 1, 5: 1, 10: 1, 12: -centre[0], 13: -centre[1], 14: -centre[2], 15: 1}
			from = blend.Mat4{0: 1, 5: 1, 10: 1, 12: centre[0], 13: centre[1], 14: centre[2], 15: 1}
		}
		centre = from.Point([3]float64{})
	}
	// The automatic size is measured in the object's space about the centre, for the mesh and for each shape key.
	measure := func(ps [][3]float32) [3]float64 {
		if size > 0 {
			return [3]float64{size, size, size}
		}
		var mean float64
		var reach [3]float64
		for _, p := range ps {
			d := sub(f64(p), centre)
			mean += sqrt3(d)
			for i := range 3 {
				reach[i] = max(reach[i], math.Abs(d[i]))
			}
		}
		if shape == castCuboid {
			return reach
		}
		if len(ps) > 0 {
			mean /= float64(len(ps))
		}
		return [3]float64{mean, mean, mean}
	}
	cast := func(q [3]float64, f float64, sizes [3]float64) [3]float64 {
		var scale float64
		switch shape {
		case castSphere, castCylinder:
			l := math.Sqrt(q[0]*q[0] + q[1]*q[1])
			if shape == castSphere {
				l = math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2])
			}
			if l == 0 || radius > 0 && l > radius {
				return q
			}
			scale = sizes[0] / l
		case castCuboid:
			var most, far float64
			for i := range 3 {
				far = max(far, math.Abs(q[i]))
				if sizes[i] > 0 {
					most = max(most, math.Abs(q[i])/sizes[i])
				}
			}
			if most == 0 || radius > 0 && far > radius {
				return q
			}
			scale = 1 / most
		}
		for i := range 3 {
			if axes[i] {
				q[i] += f * (q[i]*scale - q[i])
			}
		}
		return q
	}
	return movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		sizes := measure(ps)
		return func(vi int, p [3]float64) [3]float64 {
			f := factor * weightAt(weights, vi)
			if f == 0 {
				return p
			}
			return from.Point(cast(to.Point(p), f, sizes))
		}
	}), nil
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
