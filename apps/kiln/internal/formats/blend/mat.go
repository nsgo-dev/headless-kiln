package blend

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Mat4 is a column-major 4x4 matrix, as Blender stores float[4][4]: m[12], m[13], m[14] is the translation.
type Mat4 = polymesh.Mat4

// Identity returns the identity matrix.
func Identity() Mat4 { return polymesh.Identity() }

// PoseMat returns the pose matrix of o's bone named name, Blender's pose_mat in o's space: PoseMats' when it is set, else the one the file saved, and whether o has the bone.
func (o *Object) PoseMat(name string) (Mat4, bool) {
	if o.PoseMats != nil {
		m, ok := o.PoseMats[name]
		return m, ok
	}
	for _, pc := range o.Value.Get("pose").List("chanbase") {
		if pc.String("name") == name {
			return mat4From(pc.Floats("pose_mat")), true
		}
	}
	return Identity(), false
}

func mat4From(v []float64) Mat4 {
	var m Mat4
	if len(v) == 16 {
		copy(m[:], v)
		return m
	}
	return Identity()
}

// rot3 is a 3x3 rotation in column-major order.
type rot3 [9]float64

func (a rot3) mul(b rot3) rot3 {
	var out rot3
	for c := range 3 {
		for r := range 3 {
			out[c*3+r] = a[r]*b[c*3] + a[3+r]*b[c*3+1] + a[6+r]*b[c*3+2]
		}
	}
	return out
}

func axisRot(axis int, angle float64) rot3 {
	s, c := math.Sincos(angle)
	switch axis {
	case 0:
		return rot3{1, 0, 0, 0, c, s, 0, -s, c}
	case 1:
		return rot3{c, 0, -s, 0, 1, 0, s, 0, c}
	}
	return rot3{c, s, 0, -s, c, 0, 0, 0, 1}
}

// eulerOrders are the axes of Blender's rotation modes 1 to 6 (XYZ, XZY, YXZ, YZX, ZXY, ZYX), in the order they apply.
var eulerOrders = [7][3]int{{}, {0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}

// eulerRot returns the rotation of euler angles e applied in Blender rotation mode order: the first axis first.
func eulerRot(e []float64, order int) rot3 {
	if order < 1 || order > 6 {
		order = 1
	}
	ax := eulerOrders[order]
	r := axisRot(ax[0], at(e, ax[0]))
	r = axisRot(ax[1], at(e, ax[1])).mul(r)
	return axisRot(ax[2], at(e, ax[2])).mul(r)
}

// quatRot returns the rotation of quaternion q (w, x, y, z, as Blender stores it), normalised; an all-zero one is the identity.
func quatRot(q []float64) rot3 {
	w, x, y, z := at(q, 0), at(q, 1), at(q, 2), at(q, 3)
	n := math.Sqrt(w*w + x*x + y*y + z*z)
	if n == 0 {
		return rot3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	w, x, y, z = w/n, x/n, y/n, z/n
	return rot3{
		1 - 2*(y*y+z*z), 2 * (x*y + w*z), 2 * (x*z - w*y),
		2 * (x*y - w*z), 1 - 2*(x*x+z*z), 2 * (y*z + w*x),
		2 * (x*z + w*y), 2 * (y*z - w*x), 1 - 2*(x*x+y*y),
	}
}

// axisAngleRot returns the rotation of angle radians about axis; a zero axis is the identity.
func axisAngleRot(axis []float64, angle float64) rot3 {
	x, y, z := at(axis, 0), at(axis, 1), at(axis, 2)
	n := math.Sqrt(x*x + y*y + z*z)
	if n == 0 {
		return rot3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	s, c := math.Sin(angle/2), math.Cos(angle/2)
	return quatRot([]float64{c, s * x / n, s * y / n, s * z / n})
}

func at(v []float64, i int) float64 {
	if i < len(v) {
		return v[i]
	}
	return 0
}

// compose returns the matrix that scales by s, rotates by r and translates by t.
func compose(t [3]float64, r rot3, s [3]float64) Mat4 {
	return Mat4{
		r[0] * s[0], r[1] * s[0], r[2] * s[0], 0,
		r[3] * s[1], r[4] * s[1], r[5] * s[1], 0,
		r[6] * s[2], r[7] * s[2], r[8] * s[2], 0,
		t[0], t[1], t[2], 1,
	}
}

// InheritScale is how a bone takes on its parent's scale (Blender's Inherit Scale), by its value in the file.
type InheritScale int

const (
	InheritScaleFull InheritScale = iota
	InheritScaleFixShear
	InheritScaleAverage
	InheritScaleNone
	InheritScaleNoneLegacy
	InheritScaleAligned
)

// String is the mode's name in Blender's interface.
func (s InheritScale) String() string {
	switch s {
	case InheritScaleFull:
		return "Full"
	case InheritScaleFixShear:
		return "Fix Shear"
	case InheritScaleAverage:
		return "Average"
	case InheritScaleNone:
		return "None"
	case InheritScaleNoneLegacy:
		return "None (Legacy)"
	case InheritScaleAligned:
		return "Aligned"
	}
	return fmt.Sprintf("mode %d", int(s))
}

// InheritsFully reports whether b takes on its parent's rotation and scale as they are, so that its pose relative to its parent's does not depend on how the parent is posed.
func (b *Bone) InheritsFully() bool {
	return b.Parent == nil || (!b.NoInheritRotation && b.InheritScale == InheritScaleFull)
}

// PoseMatrix is b's pose matrix in its armature object's space (Blender's pose_mat) for the pose transform matrix basis, under parent, its parent bone's pose matrix, which a root bone ignores. b inherits the parent's rotation and scale, and reads the basis's location, by its Inherit Rotation, Inherit Scale and Local Location settings; a connected bone's head stays on its parent's tail, so the basis's location is dropped. The rules were measured against the pose matrices Blender 5.2 gives through bpy, over random chains of bones with sheared and negatively scaled parents.
func (b *Bone) PoseMatrix(parent, basis Mat4) Mat4 {
	if b.Connected && b.Parent != nil {
		basis[12], basis[13], basis[14] = 0, 0, 0
	}
	f := b.parentFrame(parent)
	m := f.rotScale.Mul(f.aligned(linear(basis)))
	t := f.loc.Vector([3]float64{basis[12], basis[13], basis[14]})
	m[12], m[13], m[14] = f.head[0]+t[0], f.head[1]+t[1], f.head[2]+t[2]
	return m
}

// BasisMatrix is the inverse of PoseMatrix: the pose transform matrix that puts b at pose, its pose matrix, under parent, its parent's; false when parent collapses an axis. Constraints read a bone in its Local Space as this matrix.
func (b *Bone) BasisMatrix(parent, pose Mat4) (Mat4, bool) {
	f := b.parentFrame(parent)
	rsInv, ok := f.rotScale.Inverse()
	locInv, ok2 := f.loc.Inverse()
	if !ok || !ok2 {
		return Identity(), false
	}
	m := rsInv.Mul(linear(pose))
	if f.align != nil {
		m = scaleCols(m, [3]float64{1 / f.align[0], 1 / f.align[1], 1 / f.align[2]})
	}
	t := locInv.Vector([3]float64{pose[12] - f.head[0], pose[13] - f.head[1], pose[14] - f.head[2]})
	if b.Connected && b.Parent != nil {
		t = [3]float64{}
	}
	m[12], m[13], m[14] = t[0], t[1], t[2]
	return m, true
}

// boneFrame is what a bone's basis is posed in: rotScale turns and scales its rotation and scale, head is where its head goes, loc turns and scales its location, and align, when set, is the scale Aligned applies along the bone's axes once they are turned.
type boneFrame struct {
	rotScale, loc Mat4
	head          [3]float64
	align         *[3]float64
}

// aligned is basis's linear part m with the frame's aligned scale applied along its turned axes: m's rotation, then align, then m's scale.
func (f boneFrame) aligned(m Mat4) Mat4 {
	if f.align == nil {
		return m
	}
	s := colLengths(m)
	return scaleCols(scaleCols(normCols(m), *f.align), s)
}

// parentFrame is the frame b's basis is posed in under its parent's pose matrix parent.
func (b *Bone) parentFrame(parent Mat4) boneFrame {
	if b.Parent == nil {
		f := boneFrame{rotScale: linear(b.Rest), loc: Identity(), head: [3]float64{b.Rest[12], b.Rest[13], b.Rest[14]}}
		if !b.NoLocalLocation {
			f.loc = f.rotScale
		}
		return f
	}
	restInv, _ := b.Parent.Rest.Inverse()
	off := restInv.Mul(b.Rest)
	full := parent.Mul(off)
	f := boneFrame{rotScale: linear(full), loc: linear(full), head: [3]float64{full[12], full[13], full[14]}}
	if b.NoLocalLocation {
		f.loc = linear(parent)
	}
	p, off3, rest := linear(parent), linear(off), linear(b.Rest)
	s := colLengths(p)
	det := math.Abs(p.Det3())
	// vol scales s to keep the parent's volume, which its column lengths overstate when it shears.
	vol := 1.0
	if prod := s[0] * s[1] * s[2]; prod > 0 {
		vol = math.Cbrt(det / prod)
	}
	fixed := fixShear(p)
	unscaled := normCols(fixed)
	if !b.NoInheritRotation {
		switch b.InheritScale {
		case InheritScaleFixShear:
			f.rotScale = fixShear(f.rotScale)
		case InheritScaleAverage:
			f.rotScale = scaleCols(unscaled.Mul(off3), [3]float64{math.Cbrt(det), math.Cbrt(det), math.Cbrt(det)})
		case InheritScaleNone:
			f.rotScale = unscaled.Mul(off3)
		case InheritScaleNoneLegacy:
			f.rotScale = normCols(p).Mul(off3)
		case InheritScaleAligned:
			f.rotScale = unscaled.Mul(off3)
			a := colLengths(fixed)
			f.align = &a
		}
		return f
	}
	// Without its parent's rotation, the bone keeps its rest orientation, scaled by the parent's column lengths along the parent's rest axes.
	byRest := linear(b.Parent.Rest)
	switch b.InheritScale {
	case InheritScaleFull:
		f.rotScale = scaleCols(byRest, s).Mul(off3)
	case InheritScaleFixShear:
		f.rotScale = fixShear(scaleCols(byRest, [3]float64{s[0] * vol, s[1] * vol, s[2] * vol}).Mul(off3))
	case InheritScaleAverage:
		f.rotScale = scaleCols(rest, [3]float64{math.Cbrt(det), math.Cbrt(det), math.Cbrt(det)})
	case InheritScaleAligned:
		f.rotScale = rest
		a := [3]float64{s[0] * vol, s[1] * vol, s[2] * vol}
		f.align = &a
	default:
		f.rotScale = rest
	}
	return f
}

// fixShear removes the shear from m's linear part keeping its Y axis: the X and Z axes are projected off Y and turned apart symmetrically until they are square, and scaled together to keep m's volume, as Blender's Fix Shear does.
func fixShear(m Mat4) Mat4 {
	x, y, z := col(m, 0), col(m, 1), col(m, 2)
	ly := math.Sqrt(dot3(y, y))
	if ly == 0 {
		return m
	}
	yh := scale3(y, 1/ly)
	x1 := add3(x, scale3(yh, -dot3(x, yh)))
	z1 := add3(z, scale3(yh, -dot3(z, yh)))
	lx, lz := math.Sqrt(dot3(x1, x1)), math.Sqrt(dot3(z1, z1))
	if lx == 0 || lz == 0 {
		return m
	}
	u, v := scale3(x1, 1/lx), scale3(z1, 1/lz)
	mid, diff := norm3(add3(u, v)), norm3(add3(u, scale3(v, -1)))
	if dot3(mid, mid) == 0 || dot3(diff, diff) == 0 {
		return m
	}
	xu := scale3(add3(mid, diff), 1/math.Sqrt2)
	zu := scale3(add3(mid, scale3(diff, -1)), 1/math.Sqrt2)
	k := math.Sqrt(math.Abs(m.Det3()) / (ly * lx * lz))
	out := Identity()
	setCol(&out, 0, scale3(xu, lx*k))
	setCol(&out, 1, y)
	setCol(&out, 2, scale3(zu, lz*k))
	return out
}

// linear is m without its translation.
func linear(m Mat4) Mat4 {
	m[12], m[13], m[14] = 0, 0, 0
	return m
}

func col(m Mat4, i int) [3]float64 { return [3]float64{m[4*i], m[4*i+1], m[4*i+2]} }

func setCol(m *Mat4, i int, v [3]float64) { m[4*i], m[4*i+1], m[4*i+2] = v[0], v[1], v[2] }

// colLengths is the length of each of m's first three columns.
func colLengths(m Mat4) [3]float64 {
	var out [3]float64
	for i := range 3 {
		c := col(m, i)
		out[i] = math.Sqrt(dot3(c, c))
	}
	return out
}

// scaleCols is m times the diagonal matrix of s: its columns scaled by s.
func scaleCols(m Mat4, s [3]float64) Mat4 {
	for i := range 3 {
		setCol(&m, i, scale3(col(m, i), s[i]))
	}
	return m
}

// normCols is m with each of its first three columns of unit length, a zero column left as it is.
func normCols(m Mat4) Mat4 {
	s := colLengths(m)
	for i := range s {
		if s[i] != 0 {
			s[i] = 1 / s[i]
		}
	}
	return scaleCols(m, s)
}

// EnvelopeFalloff is how much bone b's envelope holds p in armature space, before the bone's envelope weight: 1 within the radius about the closest point of the bone (the head and tail radii interpolated along it), falling off as one less the square of how far past the radius p is over the envelope distance, and 0 beyond that. A bone that multiplies its vertex group weights by its envelope scales them by this alone, leaving its envelope weight out.
func (b *Bone) EnvelopeFalloff(p [3]float64) float64 {
	e := b.Envelope
	ax := [3]float64{b.Tail[0] - b.Head[0], b.Tail[1] - b.Head[1], b.Tail[2] - b.Head[2]}
	l2 := ax[0]*ax[0] + ax[1]*ax[1] + ax[2]*ax[2]
	t := 0.0
	if l2 > 0 {
		t = ((p[0]-b.Head[0])*ax[0] + (p[1]-b.Head[1])*ax[1] + (p[2]-b.Head[2])*ax[2]) / l2
		t = max(0, min(1, t))
	}
	var d2 float64
	for k := range 3 {
		x := p[k] - (b.Head[k] + t*ax[k])
		d2 += x * x
	}
	d := math.Sqrt(d2)
	rad := e.HeadRadius + t*(e.TailRadius-e.HeadRadius)
	switch {
	case d <= rad:
		return 1
	case e.Distance <= 0 || d >= rad+e.Distance:
		return 0
	}
	x := (d - rad) / e.Distance
	return 1 - x*x
}
