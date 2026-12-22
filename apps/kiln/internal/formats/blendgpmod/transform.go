package blendgpmod

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Offset modes (GreasePencilOffsetModifierMode): what the per-element offsets step over.
const (
	offsetRandom   = 0
	offsetLayer    = 1
	offsetMaterial = 2
	offsetStroke   = 3
)

// offset is the Offset modifier, in the layer's space: every point moves by the translation, Euler rotation and scale (one plus the scale given) about the origin, and its radius scales by the mean of the scale. In the layer, material and stroke modes the per-element offsets move the points first, in the same way times a factor that steps down over the layers, the materials or the drawing's strokes: element i of n, grouped Step at a time and the groups shifted by Start Offset, has the factor ((n - 1 - Step·(⌊i/Step⌋ + Start Offset)) mod n) / n. Random mode's per-stroke offsets are left out.
func offset(e *Eval, md blend.Modifier) error {
	v := md.Value
	loc, rot, scale := vec3(v.Floats("loc")), vec3(v.Floats("rot")), vec3(v.Floats("scale"))
	sloc, srot, sscale := vec3(v.Floats("stroke_loc")), vec3(v.Floats("stroke_rot")), vec3(v.Floats("stroke_scale"))
	mode := v.Int("offset_mode")
	step, start := max(int(v.Int("stroke_step")), 1), int(v.Int("stroke_start_offset"))
	if mode == offsetRandom && (sloc != [3]float64{} || srot != [3]float64{} || sscale != [3]float64{}) {
		e.Note("the Offset modifier %s moves every stroke alike: its random offsets per stroke are left out", md.Name)
	}
	factor := func(i, n int) float64 {
		if n <= 0 {
			return 0
		}
		k := (n - 1 - step*(i/step+start)) % n
		if k < 0 {
			k += n
		}
		return float64(k) / float64(n)
	}
	radius := float32((3 + scale[0] + scale[1] + scale[2]) / 3)
	general := polymesh.Translate(loc).Mul(euler(rot)).Mul(polymesh.Scale([3]float64{1 + scale[0], 1 + scale[1], 1 + scale[2]}))
	for _, i := range e.Strokes(md) {
		s := &e.Drawing.Strokes[i]
		var f float64
		switch mode {
		case offsetLayer:
			f = factor(e.Layer, len(e.Object.GreasePencil.Layers))
		case offsetMaterial:
			f = factor(s.Material, len(e.Object.Materials))
		case offsetStroke:
			f = factor(i, len(e.Drawing.Strokes))
		}
		var l, r, sc [3]float64
		for k := range 3 {
			l[k] = sloc[k] * f
			r[k] = srot[k] * f
			sc[k] = 1 + sscale[k]*f
		}
		transform(s, general.Mul(polymesh.Translate(l)).Mul(euler(r)).Mul(polymesh.Scale(sc)))
		for p := range s.Radius {
			s.Radius[p] *= radius
		}
	}
	return nil
}

// mirror is the Mirror modifier: for each axis on, Z, then Y, then X, it adds a copy of every stroke so far reflected across that axis, after them, in the layer's space or the mirror object's as the object sees it (see relative). The strokes it leaves out keep their place and are not copied.
func mirror(e *Eval, md blend.Modifier) error {
	flag := md.Value.Int("flag")
	frame, back := polymesh.Identity(), polymesh.Identity()
	if ob := md.Objects["object"]; ob != nil {
		var err error
		if back, err = e.relative(ob.World); err != nil {
			return err
		}
		var ok bool
		if frame, ok = back.Inverse(); !ok {
			return errors.New("the mirror object's transform cannot be inverted")
		}
	}
	strokes := e.Strokes(md)
	copies := make([]blend.Stroke, len(strokes))
	for k, i := range strokes {
		copies[k] = e.Drawing.Strokes[i]
	}
	for axis := 2; axis >= 0; axis-- {
		if flag&(1<<axis) == 0 {
			continue
		}
		s := [3]float64{1, 1, 1}
		s[axis] = -1
		m := back.Mul(polymesh.Scale(s)).Mul(frame)
		for _, c := range copies[:len(copies):len(copies)] {
			c = cloneStroke(c)
			transform(&c, m)
			copies = append(copies, c)
		}
	}
	e.Drawing.Strokes = append(e.Drawing.Strokes, copies[len(strokes):]...)
	return nil
}

// Array flags (GreasePencilArrayModifierFlag).
const (
	arrayConstant = 1 << 7
	arrayRelative = 1 << 8
	arrayObject   = 1 << 9
)

// array is the Array modifier: after the strokes, Count less one copies of those it lets in, copy k moved k times by the constant offset and the relative offset times the size of the drawing's bounds (its points' extent widened by their radii), after k times the offset object's transform as the object sees it (see relative). A replacement material gives the copies that material. The random offsets are left out.
func array(e *Eval, md blend.Modifier) error {
	v := md.Value
	flag := v.Int("flag")
	if vec3(v.Floats("rnd_offset")) != [3]float64{} || vec3(v.Floats("rnd_rot")) != [3]float64{} || vec3(v.Floats("rnd_scale")) != [3]float64{} {
		e.Note("the Array modifier %s places its copies evenly: its random offsets are left out", md.Name)
	}
	var shift [3]float64
	if flag&arrayConstant != 0 {
		shift = vec3(v.Floats("offset"))
	}
	if flag&arrayRelative != 0 {
		size := bounds(e.Drawing.Strokes)
		rel := vec3(v.Floats("shift"))
		for k := range 3 {
			shift[k] += rel[k] * size[k]
		}
	}
	step := polymesh.Identity()
	if ob := md.Objects["object"]; ob != nil && flag&arrayObject != 0 {
		var err error
		if step, err = e.relative(ob.World); err != nil {
			return err
		}
	}
	strokes := e.Strokes(md)
	mat := int(v.Int("mat_rpl"))
	m := polymesh.Identity()
	var out []blend.Stroke
	for k := 1; k < int(v.Int("count")); k++ {
		m = m.Mul(step)
		t := polymesh.Translate([3]float64{shift[0] * float64(k), shift[1] * float64(k), shift[2] * float64(k)}).Mul(m)
		for _, i := range strokes {
			c := cloneStroke(e.Drawing.Strokes[i])
			transform(&c, t)
			if mat > 0 {
				c.Material = mat - 1
			}
			out = append(out, c)
		}
	}
	e.Drawing.Strokes = append(e.Drawing.Strokes, out...)
	return nil
}

// relative returns world transform w as e's object sees it, which Blender applies to the points in the layer's space as they are, without the layer's own transform.
func (e *Eval) relative(w blend.Mat4) (polymesh.Mat4, error) {
	inv, ok := e.Object.World.Inverse()
	if !ok {
		return polymesh.Mat4{}, errors.New("the object's transform cannot be inverted")
	}
	return inv.Mul(w), nil
}

// bounds returns the size of the box around the strokes' points, each widened by its radius.
func bounds(strokes []blend.Stroke) [3]float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range strokes {
		for p, x := range s.Positions {
			r := float64(s.Radius[p])
			for k := range 3 {
				lo[k] = min(lo[k], float64(x[k])-r)
				hi[k] = max(hi[k], float64(x[k])+r)
			}
		}
	}
	var size [3]float64
	for k := range 3 {
		if hi[k] > lo[k] {
			size[k] = hi[k] - lo[k]
		}
	}
	return size
}

// transform moves the points of s by m.
func transform(s *blend.Stroke, m polymesh.Mat4) {
	for p, x := range s.Positions {
		q := m.Point([3]float64{float64(x[0]), float64(x[1]), float64(x[2])})
		s.Positions[p] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
	}
}

// euler returns the rotation of XYZ Euler angles r, in radians.
func euler(r [3]float64) polymesh.Mat4 {
	deg := 180 / math.Pi
	return polymesh.Rotate([3]float64{0, 0, 1}, r[2]*deg).Mul(polymesh.Rotate([3]float64{0, 1, 0}, r[1]*deg)).Mul(polymesh.Rotate([3]float64{1, 0, 0}, r[0]*deg))
}

// vec3 returns the first three of vs, zero where vs is short.
func vec3(vs []float64) [3]float64 {
	var v [3]float64
	copy(v[:], vs)
	return v
}
