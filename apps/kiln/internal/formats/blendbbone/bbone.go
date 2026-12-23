// Package blendbbone poses a Blender armature's B-Bones: the matrices of each B-Bone's segments, which a mesh the bone deforms follows. It was written from the Blender manual (Bones: Bendy Bones) and Blender 5.2's behaviour observed through bpy (PoseBone.bbone_segment_matrix and PoseBone.compute_bbone_handles over random rigs), without reference to Blender's source; the bendy bone fixtures in internal/formats/blend/testdata hold it to that behaviour.
package blendbbone

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Pose is an armature's pose as Segments reads it: each bone's pose matrix in its armature object's space and its pose basis, whose B-Bone values and scale the curve reads.
type Pose struct {
	Matrix func(b *blend.Bone) blend.Mat4
	Basis  func(b *blend.Bone) blend.Transform
}

// Segments returns the matrices of B-Bone b's segment ends, b.BBone.Segments+1 of them from its head to its tail, in b's own space, the one its pose matrix (or rest matrix) maps to the armature's: posed by p, at rest for a nil p. A vertex the bone deforms follows the segment ends either side of where it lies along the bone at rest, each moved by its posed matrix times the inverse of its rest one, both in armature space.
//
// The curve is a cubic Bezier from head to tail whose handles point along where the bone's handle bones put them (Handles), as long as a circle's arc through both ends would make them, times the ease, with the curve in and out offsets added. Each segment end lies at an even share of the curve's length, the shares growing from the Scale In Y to the Scale Out Y factor; it turns from the bone's Y axis to the curve's tangent (at either end of the curve, endTangent's) as boneFrame does, then rolls about it by the Roll In and Roll Out, its X and Z scaled from Scale In to Scale Out. The curve is made in the bone's posed axes scaled by its pose scale, so a bone scaled unevenly bends unevenly too.
func Segments(a *blend.Armature, b *blend.Bone, p *Pose) []blend.Mat4 {
	n := b.BBone.Segments
	if n < 2 {
		return nil
	}
	c := curve(a, b, p)
	ctl := [4][3]float64{{}, c.h1, add(c.tail, c.h2), c.tail}
	w := make([]float64, n)
	total := 0.0
	for i := range n {
		f := float64(i) / float64(n-1)
		w[i] = math.Pow(c.scaleIn[1], 1-f) * math.Pow(c.scaleOut[1], f)
		total += w[i]
	}
	targets := make([]float64, n+1)
	for i := range n {
		targets[i+1] = targets[i] + w[i]/total
	}
	ts := arcParams(ctl, targets)
	inv := [3]float64{1 / c.s[0], 1 / c.s[1], 1 / c.s[2]}
	out := make([]blend.Mat4, n+1)
	for i, t := range ts {
		f := float64(i) / float64(n)
		tan := bezierTangent(ctl, t)
		switch i {
		case 0:
			tan = endTangent(ctl[1], ctl[2], sub(ctl[2], ctl[1]))
		case n:
			tan = endTangent(sub(ctl[3], ctl[2]), sub(ctl[3], ctl[1]), sub(ctl[2], ctl[1]))
		}
		r := mul3(boneFrame(tan), rotY(c.roll1+(c.roll2-c.roll1)*f))
		sc := [3]float64{c.scaleIn[0] + (c.scaleOut[0]-c.scaleIn[0])*f, 1, c.scaleIn[2] + (c.scaleOut[2]-c.scaleIn[2])*f}
		pos := bezier(ctl, t)
		m := blend.Identity()
		// The curve's space is the bone's scaled by its pose scale: diag(1/s) · T · R · diag(sc) · diag(s).
		for j := range 3 {
			for k := range 3 {
				m[4*j+k] = inv[k] * r[k][j] * sc[j] * c.s[j]
			}
			m[12+j] = inv[j] * pos[j]
		}
		out[i] = m
	}
	return out
}

// Weights splits a weight w of B-Bone b on a vertex at p, in armature space, between the two segment ends either side of where p lies along the bone at rest: the fraction of the bone's length from head to tail its rest position projects to, clamped to the bone, times the segment count, as Blender's Straight vertex mapping places it. It returns the two ends' indexes and weights.
func Weights(b *blend.Bone, p [3]float64, w float64) (int, float64, int, float64) {
	n := b.BBone.Segments
	inv, ok := b.Rest.Inverse()
	u := 0.0
	if ok && b.Length > 0 {
		u = max(0, min(1, inv.Point(p)[1]/b.Length)) * float64(n)
	}
	i := min(int(math.Floor(u)), n-1)
	t := u - float64(i)
	return i, w * (1 - t), i + 1, w * t
}

// Handles is the start and end handle bones b's curve reads: its custom handles, or for Automatic handles its parent when connected to it and the last of its connected children, nil for none.
func Handles(a *blend.Armature, b *blend.Bone) (start, end *blend.Bone) {
	start, end = b.BBone.Start.Bone, b.BBone.End.Bone
	if b.BBone.Start.Type == blend.BBoneAuto {
		start = nil
		if b.Connected {
			start = b.Parent
		}
	}
	if b.BBone.End.Type == blend.BBoneAuto {
		end = nil
		for _, k := range a.Bones {
			if k.Parent == b && k.Connected {
				end = k
			}
		}
	}
	return start, end
}

// shape is a B-Bone's curve as Segments makes it, in the bone's axes scaled by its pose scale s: the handles h1 from the head and h2 from the tail, the rolls at either end, the Scale In and Scale Out factors.
type shape struct {
	s, tail, h1, h2   [3]float64
	roll1, roll2      float64
	scaleIn, scaleOut [3]float64
}

// curve works out B-Bone b's shape. A handle bone points the handle at its end by its type: Automatic and Absolute along the line from the handle bone's head to the bone's tail at the start, from the bone's head to the handle bone's tail at the end, as a Catmull-Rom spline does, or, for a handle bone that is not a B-Bone itself, along that bone (from its head to b's head, from b's tail to its tail); Tangent along the handle bone's Y axis; Relative along how far the pose moves the handle bone's head from its rest. A handle bone the handle cannot point along (no handle bone, or one at the bone's own end) leaves it straight. A Tangent or Relative handle, a handle bone that is not a B-Bone, and any end handle, also rolls the bone by the handle bone's twist about the handle, and may scale it and its ease by the handle bone's scale as the handle's settings ask.
func curve(a *blend.Armature, b *blend.Bone, p *Pose) shape {
	mat := func(x *blend.Bone) blend.Mat4 {
		if p == nil {
			return x.Rest
		}
		return p.Matrix(x)
	}
	var pose blend.BBoneShape
	if p != nil {
		pose = p.Basis(b).BBone
	} else {
		pose = blend.UnposedBBone()
	}
	scaleOf := func(x *blend.Bone) [3]float64 {
		if p == nil || x == nil {
			return [3]float64{1, 1, 1}
		}
		t := p.Basis(x)
		return [3]float64{t.Scale[0] * t.DScale[0], t.Scale[1] * t.DScale[1], t.Scale[2] * t.DScale[2]}
	}
	mb := mat(b)
	var c shape
	c.s = colLengths(mb)
	toB, ok := mb.Inverse()
	if !ok {
		toB = blend.Identity()
	}
	toB = scaleRows(toB, c.s)
	length := b.Length * c.s[1]
	c.tail = [3]float64{0, length, 0}
	hs, he := Handles(a, b)
	dir := func(start bool, h *blend.Bone, kind blend.BBoneHandleType) ([3]float64, *[3][3]float64) {
		if h == nil {
			return yAxis, nil
		}
		mh := mat(h)
		f := lin3(toB.Mul(mh))
		var d [3]float64
		switch kind {
		case blend.BBoneTangent:
			d = [3]float64{f[0][1], f[1][1], f[2][1]}
		case blend.BBoneRelative:
			d = toB.Vector(sub(pointOf(mh), pointOf(h.Rest)))
		default:
			far := h.BBone.Segments > 1
			if start {
				d = toB.Point(pointOf(mh))
				if far {
					d = sub(c.tail, d)
				} else {
					d = scale(d, -1)
				}
			} else {
				d = toB.Mul(mh).Point([3]float64{0, h.Length, 0})
				if !far {
					d = sub(d, c.tail)
				}
			}
		}
		if norm(d) < 1e-6 {
			return yAxis, &f
		}
		return unit(d), &f
	}
	n1, f1 := dir(true, hs, b.BBone.Start.Type)
	n2, f2 := dir(false, he, b.BBone.End.Type)
	cosHalf := min(1, norm(add(n1, n2))/2)
	k := 2 / (3 * (1 + cosHalf))
	rest := b.BBone.Rest
	ease1, ease2 := rest.Ease[0]+pose.Ease[0], rest.Ease[1]+pose.Ease[1]
	for i := range 3 {
		c.scaleIn[i] = rest.ScaleIn[i] * pose.ScaleIn[i]
		c.scaleOut[i] = rest.ScaleOut[i] * pose.ScaleOut[i]
	}
	ownIn, ownOut := c.scaleIn[1], c.scaleOut[1]
	// A start handle that is an Automatic or Absolute B-Bone gives only where the curve heads, not its roll or scale.
	oriented := hs != nil && (b.BBone.Start.Type == blend.BBoneTangent || b.BBone.Start.Type == blend.BBoneRelative || hs.BBone.Segments < 2)
	if oriented {
		hsc := scaleOf(hs)
		for i := range 3 {
			if b.BBone.Start.Scale[i] {
				c.scaleIn[i] *= hsc[i]
			}
		}
	}
	if he != nil {
		hsc := scaleOf(he)
		for i := range 3 {
			if b.BBone.End.Scale[i] {
				c.scaleOut[i] *= hsc[i]
			}
		}
	}
	c.h1 = add(scale(n1, k*length*ease1), mulv(c.s, [3]float64{rest.CurveIn[0] + pose.CurveIn[0], 0, rest.CurveIn[1] + pose.CurveIn[1]}))
	c.h2 = add(scale(n2, -k*length*ease2), mulv(c.s, [3]float64{rest.CurveOut[0] + pose.CurveOut[0], 0, rest.CurveOut[1] + pose.CurveOut[1]}))
	if b.BBone.ScaleEasing {
		c.h1, c.h2 = scale(c.h1, ownIn), scale(c.h2, ownOut)
	}
	if b.BBone.Start.Ease && oriented {
		c.h1 = scale(c.h1, scaleOf(hs)[1])
	}
	if b.BBone.End.Ease && he != nil {
		c.h2 = scale(c.h2, scaleOf(he)[1])
	}
	c.roll1, c.roll2 = rest.Roll[0]+pose.Roll[0], rest.Roll[1]+pose.Roll[1]
	if b.BBone.InheritEndRoll && hs != nil {
		c.roll1 += hs.BBone.Rest.Roll[1]
		if p != nil {
			c.roll1 += p.Basis(hs).BBone.Roll[1]
		}
	}
	if f1 != nil && oriented {
		c.roll1 += twist(*f1, n1)
	}
	if f2 != nil {
		c.roll2 += twist(*f2, n2)
	}
	return c
}

// Sheared reports whether handle bone h's pose matrix shears, when B-Bone b rolls by its twist: kiln measures the twist of the handle's axes as they stand, where Blender measures it otherwise, so the roll differs.
func Sheared(a *blend.Armature, b *blend.Bone, p *Pose) bool {
	if p == nil || b.BBone.Segments < 2 {
		return false
	}
	hs, he := Handles(a, b)
	check := func(h *blend.Bone) bool {
		if h == nil {
			return false
		}
		m := p.Matrix(h)
		for i := range 3 {
			for j := i + 1; j < 3; j++ {
				ci, cj := col(m, i), col(m, j)
				if math.Abs(dot(ci, cj)) > 1e-6*norm(ci)*norm(cj) {
					return true
				}
			}
		}
		return false
	}
	oriented := hs != nil && (b.BBone.Start.Type == blend.BBoneTangent || b.BBone.Start.Type == blend.BBoneRelative || hs.BBone.Segments < 2)
	return (oriented && check(hs)) || check(he)
}

// arcParams returns the Bezier parameters at which the curve through ctl has covered each fraction in targets of its length, measured along 32 even steps of the parameter and interpolated linearly within them.
func arcParams(ctl [4][3]float64, targets []float64) []float64 {
	const steps = 32
	var lens [steps + 1]float64
	prev := ctl[0]
	for i := 1; i <= steps; i++ {
		q := bezier(ctl, float64(i)/steps)
		lens[i] = lens[i-1] + norm(sub(q, prev))
		prev = q
	}
	out := make([]float64, len(targets))
	for k, f := range targets {
		w := f * lens[steps]
		i := 0
		for i < steps-1 && lens[i+1] < w {
			i++
		}
		t := 0.0
		if d := lens[i+1] - lens[i]; d > 0 {
			t = (w - lens[i]) / d
		}
		out[k] = (float64(i) + t) / steps
	}
	return out
}

func bezier(c [4][3]float64, t float64) [3]float64 {
	u := 1 - t
	var out [3]float64
	for i := range 3 {
		out[i] = c[0][i]*u*u*u + 3*c[1][i]*u*u*t + 3*c[2][i]*u*t*t + c[3][i]*t*t*t
	}
	return out
}

// endTangent is the direction Blender gives a segment end at either end of the curve, for the handle h there (from the head, or into the tail), the line far from the curve's end to the far handle's point, and the line q between the two handles' points: along the handle, but once the handle is shorter than a tenth of q, bent toward far by a share that grows as it shortens, to far itself for no handle. The share, a tenth less the handle's length over q's, is fitted to what Blender does (within 6 degrees over 600 random curves with short handles) rather than known.
func endTangent(h, far, q [3]float64) [3]float64 {
	e := 0.0
	if l := norm(q); l > 0 {
		e = max(0, 0.1-norm(h)/l)
	}
	return add(scale(h, 1-2*e), scale(far, e))
}

func bezierTangent(c [4][3]float64, t float64) [3]float64 {
	u := 1 - t
	var out [3]float64
	for i := range 3 {
		out[i] = 3*(c[1][i]-c[0][i])*u*u + 6*(c[2][i]-c[1][i])*u*t + 3*(c[3][i]-c[2][i])*t*t
	}
	return out
}

// twist is the angle about axis d that f's X axis stands turned by once f is swung by the shortest arc to put its Y axis along d, measured from where swinging the plain axes by the shortest arc from Y to d puts X.
func twist(f [3][3]float64, d [3]float64) float64 {
	fy := [3]float64{f[0][1], f[1][1], f[2][1]}
	sw := mul3(fromTo(fy, d), f)
	rel := mul3(transpose(boneFrame(d)), sw)
	return math.Atan2(rel[0][2], rel[0][0])
}

var yAxis = [3]float64{0, 1, 0}

// boneFrame is the rotation Blender gives a bone pointing along d with no roll: the shortest arc from Y to d, but a half turn about Z for any d within about 2.5e-4 of straight down Y, where the shortest arc's axis is ill defined.
func boneFrame(d [3]float64) [3][3]float64 {
	d = unit(d)
	if d[1] < 0 && math.Hypot(d[0], d[2]) < 2.5e-4 {
		return [3][3]float64{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	}
	return fromTo(yAxis, d)
}

// fromTo is the rotation turning direction a to direction b by the shortest arc; for opposite directions, a half turn about Z.
func fromTo(a, b [3]float64) [3][3]float64 {
	a, b = unit(a), unit(b)
	v := cross(a, b)
	c := dot(a, b)
	if norm(v) < 1e-12 {
		if c > 0 {
			return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		}
		return [3][3]float64{{-1, 0, 0}, {0, -1, 0}, {0, 0, 1}}
	}
	vx := [3][3]float64{{0, -v[2], v[1]}, {v[2], 0, -v[0]}, {-v[1], v[0], 0}}
	vv := mul3(vx, vx)
	var out [3][3]float64
	for i := range 3 {
		for j := range 3 {
			out[i][j] = vx[i][j] + vv[i][j]/(1+c)
			if i == j {
				out[i][j]++
			}
		}
	}
	return out
}

func rotY(a float64) [3][3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3][3]float64{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
}

// lin3 is m's linear part, row by row.
func lin3(m blend.Mat4) [3][3]float64 {
	var out [3][3]float64
	for i := range 3 {
		for j := range 3 {
			out[i][j] = m[4*j+i]
		}
	}
	return out
}

// scaleRows is diag(s) times m: its first three rows scaled by s.
func scaleRows(m blend.Mat4, s [3]float64) blend.Mat4 {
	for j := range 4 {
		for i := range 3 {
			m[4*j+i] *= s[i]
		}
	}
	return m
}

func colLengths(m blend.Mat4) [3]float64 {
	return [3]float64{norm(col(m, 0)), norm(col(m, 1)), norm(col(m, 2))}
}

func col(m blend.Mat4, i int) [3]float64       { return [3]float64{m[4*i], m[4*i+1], m[4*i+2]} }
func pointOf(m blend.Mat4) [3]float64          { return [3]float64{m[12], m[13], m[14]} }
func add(a, b [3]float64) [3]float64           { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64           { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mulv(a, b [3]float64) [3]float64          { return [3]float64{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }
func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b [3]float64) float64              { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func norm(a [3]float64) float64                { return math.Sqrt(dot(a, a)) }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a [3]float64) [3]float64 {
	if l := norm(a); l > 0 {
		return scale(a, 1/l)
	}
	return a
}

func mul3(a, b [3][3]float64) [3][3]float64 {
	var out [3][3]float64
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func transpose(a [3][3]float64) [3][3]float64 {
	var out [3][3]float64
	for i := range 3 {
		for j := range 3 {
			out[i][j] = a[j][i]
		}
	}
	return out
}
