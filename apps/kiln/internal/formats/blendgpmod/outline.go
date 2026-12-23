package blendgpmod

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// outlineKeepShape is GreasePencilOutlineModifierData.flag's Keep Shape.
const outlineKeepShape = 1 << 0

// outline is the Outline modifier: it replaces each selected stroke with the outline of its body as the scene camera's orientation sees it, the camera's position and lens playing no part, and does nothing without a scene camera. In the plane facing the camera, the points placed by the object's and the layer's transforms, each point is pushed out to either side by its radius times the mean scale of those transforms, less the new radius when Keep Shape is on, the points keeping their depth along the view. An open stroke's outline goes round a cap at its start, along its right side, round a cap at its end and back along its left; a cyclic stroke becomes two cyclic strokes, its right side forward from the first point and its left side backward from the last. A cap or the outer side of a bend is an arc of max(1, ⌊angle / π · (2^(subdivisions+1) + 1)⌋) points spread evenly from the incoming side, a single point a full circle; the inner side of a bend is the mitre point, or the point a radius along the bisector when the mitre is further from the corner than either segment is long, and a point next to a segment of no length in the view stays where it is. Each outline point keeps its stroke point's opacity, colour and weights; the outline starts at its point nearest the target object, measured in the object's space without the layer's transform, if there is one, is resampled every sample length, if that is above 0, and is drawn with the outline material, if set, and a radius of the thickness / 2000 times the length of the object's transform, without the layer's, of (1, 1, 1)/√3.
func outline(e *Eval, md blend.Modifier) error {
	cam := md.Scene.Camera
	if cam == nil {
		return nil
	}
	v := md.Value
	w := e.Object.World.Mul(e.Object.GreasePencil.Layers[e.Layer].Matrix)
	inv, ok := w.Inverse()
	if !ok {
		return errors.New("the object's transform cannot be inverted")
	}
	var axes [3][3]float64
	for k := range 3 {
		var u [3]float64
		u[k] = 1
		axes[k] = vnorm(cam.World.Vector(u))
	}
	scale := (vlen(w.Vector([3]float64{1, 0, 0})) + vlen(w.Vector([3]float64{0, 1, 0})) + vlen(w.Vector([3]float64{0, 0, 1}))) / 3
	thick := float64(v.Int("thickness")) / 2000
	radius := thick * vlen(e.Object.World.Vector([3]float64{1, 1, 1})) / math.Sqrt(3)
	keep := v.Int("flag")&outlineKeepShape != 0
	n := 1<<(max(0, int(v.Int("subdiv")))+1) + 1
	sampleLen := v.Float("sample_length")
	var target *[3]float64
	// Blender measures the distance to the target in the object's space, leaving out the layer's transform.
	if t := md.Objects["object"]; t != nil {
		if oinv, ok := e.Object.World.Inverse(); ok {
			p := oinv.Point(t.World.Point([3]float64{}))
			target = &p
		}
	}
	slot := -1
	if mat := v.Deref("outline_material"); mat != nil {
		for i, m := range e.Object.Materials {
			if m != nil && m.Value.Block() == mat {
				slot = i
				break
			}
		}
	}
	sel := map[int]bool{}
	for _, i := range e.Strokes(md) {
		sel[i] = true
	}
	var out []blend.Stroke
	for i, s := range e.Drawing.Strokes {
		if !sel[i] || len(s.Positions) == 0 {
			out = append(out, s)
			continue
		}
		ps := points(&s)
		// The points in the camera's frame, in world units, with the distance each side is pushed out.
		view := make([]point, len(ps))
		for k, p := range ps {
			q := w.Point(p.pos)
			p.pos = [3]float64{vdot(q, axes[0]), vdot(q, axes[1]), vdot(q, axes[2])}
			p.radius *= scale
			if keep {
				p.radius -= radius
			}
			view[k] = p
		}
		var loops [][]point
		switch {
		case len(view) == 1:
			loops = [][]point{outlineArc(view[0], [2]float64{view[0].radius, 0}, 2*math.Pi, 2*(n-1), false)}
		case s.Cyclic:
			rev := make([]point, len(view))
			for k := range view {
				rev[k] = view[len(view)-1-k]
			}
			loops = [][]point{outlineSide(view, true, n), outlineSide(rev, true, n)}
		default:
			rev := make([]point, len(view))
			for k := range view {
				rev[k] = view[len(view)-1-k]
			}
			loops = [][]point{append(outlineSide(view, false, n), outlineSide(rev, false, n)...)}
		}
		for _, loop := range loops {
			for k := range loop {
				q := loop[k].pos
				var p [3]float64
				for a := range 3 {
					p = vadd(p, vscale(axes[a], q[a]))
				}
				loop[k].pos = inv.Point(p)
				loop[k].radius = radius
			}
			if target != nil {
				best, at := math.Inf(1), 0
				for k, p := range loop {
					if d := vlen(vsub(p.pos, *target)); d < best {
						best, at = d, k
					}
				}
				loop = append(loop[at:], loop[:at]...)
			}
			if sampleLen > 0 {
				loop = sample(loop, true, sampleLen)
			}
			ns := cloneStroke(s)
			setPoints(&ns, loop)
			ns.Cyclic = true
			if slot >= 0 {
				ns.Material = slot
			}
			out = append(out, ns)
		}
	}
	e.Drawing.Strokes = out
	return nil
}

// outlineSide returns, for points ps in the camera's frame, the cap at the first point and the right side of the points between the first and the last for an open stroke, or the right side of every point from the first for a cyclic one, each point pushed out by its radius; the same of the points reversed goes on round the other end and back along the left.
func outlineSide(ps []point, cyclic bool, n int) []point {
	m := len(ps)
	dir := func(i int) ([2]float64, float64) {
		a, b := ps[i].pos, ps[(i+1)%m].pos
		d := [2]float64{b[0] - a[0], b[1] - a[1]}
		l := math.Hypot(d[0], d[1])
		if l == 0 {
			return d, 0
		}
		return [2]float64{d[0] / l, d[1] / l}, l
	}
	right := func(d [2]float64, r float64) [2]float64 { return [2]float64{d[1] * r, -d[0] * r} }
	var out []point
	if !cyclic {
		d, _ := dir(0)
		out = append(out, outlineArc(ps[0], right(d, -ps[0].radius), math.Pi, n, d == [2]float64{})...)
	}
	lo, hi := 1, m-1
	if cyclic {
		lo, hi = 0, m
	}
	for i := lo; i < hi; i++ {
		p := ps[i]
		din, lin := dir((i - 1 + m) % m)
		dout, lout := dir(i)
		if lin == 0 || lout == 0 {
			out = append(out, p)
			continue
		}
		cross := din[0]*dout[1] - din[1]*dout[0]
		turn := math.Acos(max(-1, min(1, din[0]*dout[0]+din[1]*dout[1])))
		if cross > 0 {
			// The right side is outside a bend to the left: an arc round from the incoming segment's side.
			out = append(out, outlineArc(p, right(din, p.radius), turn, max(1, int(turn/math.Pi*float64(n))), false)...)
			continue
		}
		ra, rb := right(din, 1), right(dout, 1)
		b := [2]float64{ra[0] + rb[0], ra[1] + rb[1]}
		l := math.Hypot(b[0], b[1])
		d := p.radius / math.Cos(turn/2)
		if d > min(lin, lout) || math.IsInf(d, 0) || math.IsNaN(d) {
			d = p.radius
		}
		p.pos[0] += b[0] / l * d
		p.pos[1] += b[1] / l * d
		out = append(out, p)
	}
	return out
}

// outlineArc returns k points round p from p plus offset, turning anticlockwise through angle in even steps, the last at the end of the turn unless the arc is a full circle; a degenerate arc, of a segment of no length in the view, is p itself.
func outlineArc(p point, offset [2]float64, angle float64, k int, degenerate bool) []point {
	if degenerate {
		return []point{p}
	}
	steps := float64(k - 1)
	if angle >= 2*math.Pi {
		steps = float64(k)
	}
	out := make([]point, k)
	for j := range k {
		a := 0.0
		if steps > 0 {
			a = angle * float64(j) / steps
		}
		c, s := math.Cos(a), math.Sin(a)
		q := p
		q.pos[0] += offset[0]*c - offset[1]*s
		q.pos[1] += offset[0]*s + offset[1]*c
		out[j] = q
	}
	return out
}
