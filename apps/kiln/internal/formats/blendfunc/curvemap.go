package blendfunc

import "sort"

// Curve mappings (Blender's CurveMapping), behind the Float Curve, Vector Curves and RGB Curves nodes, implemented from Blender's documented behaviour and matched to its outputs: each curve is a Bezier spline through its points, sampled into a table of 257 evenly spaced values that evaluation interpolates linearly.

// CurveHandle is a curve point's handle type, numbered as Blender stores it in the point's flag.
type CurveHandle int

// The curve point handle types.
const (
	CurveHandleAuto        CurveHandle = 0
	CurveHandleVector      CurveHandle = 2
	CurveHandleAutoClamped CurveHandle = 4
)

// CurvePoint is one of a curve's control points.
type CurvePoint struct {
	X, Y   float32
	Handle CurveHandle
}

const curveTableSize = 256 // CM_TABLE: the table holds curveTableSize+1 samples
const curveResolution = 32 // CM_RESOL: Bezier samples per segment

// CurveMap is one curve of a mapping, with its sampled table once built.
type CurveMap struct {
	Points []CurvePoint

	table              [curveTableSize + 1][2]float32
	minTable, maxTable float32
	rangeInv           float32 // curveTableSize / (maxTable - minTable)
	extIn, extOut      [2]float32
	built              bool
}

// The bits of a stored CurveMapping's flag, as files saved from Blender show them: clip to the clip rectangle, and extend the end slopes (Extend set to Extrapolated) rather than hold the end values.
const (
	CurveMappingClip        = 1
	CurveMappingExtrapolate = 16
)

// CurveMapping is a set of curves with their shared settings: one curve for Float Curve, X, Y and Z for Vector Curves, and R, G, B and the combined C for RGB Curves.
type CurveMapping struct {
	Curves      []CurveMap
	Extrapolate bool       // extend the end slopes instead of holding the end values
	Clip        bool       // clamp results to the clip rectangle's Y range
	ClipMin     [2]float32 // clip rectangle, also the least range the tables cover
	ClipMax     [2]float32

	premultiplied bool
}

type bezTriple struct {
	vec    [3][2]float32 // left handle, point, right handle
	handle CurveHandle
}

func len2(x, y float32) float32 { return sqrtf(float32(x*x) + float32(y*y)) }

// calcHandle sets an auto or vector point's handles from its neighbours.
func calcHandle(b *bezTriple, prev, next *bezTriple) {
	p2 := b.vec[1]
	var p1, p3 [2]float32
	if prev == nil {
		p3 = next.vec[1]
		p1 = [2]float32{2*p2[0] - p3[0], 2*p2[1] - p3[1]}
	} else {
		p1 = prev.vec[1]
	}
	if next == nil {
		p3 = [2]float32{2*p2[0] - p1[0], 2*p2[1] - p1[1]}
	} else {
		p3 = next.vec[1]
	}
	dva := [2]float32{p2[0] - p1[0], p2[1] - p1[1]}
	dvb := [2]float32{p3[0] - p2[0], p3[1] - p2[1]}
	lenA, lenB := len2(dva[0], dva[1]), len2(dvb[0], dvb[1])
	if lenA == 0 {
		lenA = 1
	}
	if lenB == 0 {
		lenB = 1
	}
	if b.handle == CurveHandleAuto || b.handle == CurveHandleAutoClamped {
		tvec := [2]float32{dvb[0]/lenB + dva[0]/lenA, dvb[1]/lenB + dva[1]/lenA}
		l := len2(tvec[0], tvec[1]) * 2.5614
		if l != 0 {
			la, lb := lenA/l, lenB/l
			b.vec[0] = [2]float32{p2[0] - float32(tvec[0]*la), p2[1] - float32(tvec[1]*la)}
			b.vec[2] = [2]float32{p2[0] + float32(tvec[0]*lb), p2[1] + float32(tvec[1]*lb)}
			if b.handle == CurveHandleAutoClamped && prev != nil && next != nil {
				y := b.vec[1][1]
				yd1, yd2 := prev.vec[1][1]-y, next.vec[1][1]-y
				if (yd1 <= 0 && yd2 <= 0) || (yd1 >= 0 && yd2 >= 0) {
					b.vec[0][1], b.vec[2][1] = y, y
				} else {
					if yd1 <= 0 {
						if prev.vec[1][1] > b.vec[0][1] {
							b.vec[0][1] = prev.vec[1][1]
						}
					} else if prev.vec[1][1] < b.vec[0][1] {
						b.vec[0][1] = prev.vec[1][1]
					}
					if yd2 <= 0 {
						if next.vec[1][1] > b.vec[2][1] {
							b.vec[2][1] = next.vec[1][1]
						}
					} else if next.vec[1][1] < b.vec[2][1] {
						b.vec[2][1] = next.vec[1][1]
					}
				}
			}
		}
	}
	if b.handle == CurveHandleVector {
		const third = float32(1.0 / 3.0)
		b.vec[0] = [2]float32{p2[0] + float32(dva[0]*-third), p2[1] + float32(dva[1]*-third)}
		b.vec[2] = [2]float32{p2[0] + float32(dvb[0]*third), p2[1] + float32(dvb[1]*third)}
	}
}

// correctBezPart shortens a segment's two inner handles in proportion when together they reach past the segment's X span, so the curve never runs backward in X.
func correctBezPart(v1 [2]float32, v2, v3 *[2]float32, v4 [2]float32) {
	h1 := [2]float32{v1[0] - v2[0], v1[1] - v2[1]}
	h2 := [2]float32{v4[0] - v3[0], v4[1] - v3[1]}
	span := v4[0] - v1[0]
	len1, len2 := fabsf(h1[0]), fabsf(h2[0])
	if len1+len2 == 0 {
		return
	}
	if len1+len2 > span {
		fac := span / (len1 + len2)
		*v2 = [2]float32{v1[0] - float32(fac*h1[0]), v1[1] - float32(fac*h1[1])}
		*v3 = [2]float32{v4[0] - float32(fac*h2[0]), v4[1] - float32(fac*h2[1])}
	}
}

// forwardDiffBezier samples a cubic Bezier coordinate at it+1 even parameter steps by forward differencing.
func forwardDiffBezier(q0, q1, q2, q3 float32, out []float32, it int) {
	f := float32(it)
	rt0 := q0
	rt1 := 3 * (q1 - q0) / f
	f *= f
	rt2 := 3 * (q0 - float32(2*q1) + q2) / f
	f *= float32(it)
	rt3 := (q3 - q0 + float32(3*(q1-q2))) / f
	q0 = rt0
	q1 = rt1 + rt2 + rt3
	q2 = float32(2*rt2) + float32(6*rt3)
	q3 = float32(6 * rt3)
	for a := 0; a <= it; a++ {
		out[2*a] = q0
		q0 += q1
		q1 += q2
		q2 += q3
	}
}

func (c *CurveMap) extend(extrapolate bool, x float32, first, last [2]float32) float32 {
	if x <= first[0] {
		if !extrapolate {
			return first[1]
		}
		if c.extIn[0] == 0 {
			return first[1] + float32(c.extIn[1]*10000)
		}
		return first[1] + float32(c.extIn[1]*(x-first[0]))/c.extIn[0]
	}
	if x >= last[0] {
		if !extrapolate {
			return last[1]
		}
		if c.extOut[0] == 0 {
			return last[1] - float32(c.extOut[1]*10000)
		}
		return last[1] + float32(c.extOut[1]*(x-last[0]))/c.extOut[0]
	}
	return 0
}

func (c *CurveMap) build(m *CurveMapping) {
	pts := append([]CurvePoint(nil), c.Points...)
	sort.SliceStable(pts, func(i, j int) bool { return pts[i].X < pts[j].X })
	n := len(pts)
	c.minTable, c.maxTable = m.ClipMin[0], m.ClipMax[0]
	bez := make([]bezTriple, n)
	for i, p := range pts {
		c.minTable = minf(c.minTable, p.X)
		c.maxTable = maxf(c.maxTable, p.X)
		bez[i].vec[1] = [2]float32{p.X, p.Y}
		bez[i].handle = p.Handle
	}
	for i := range bez {
		var prev, next *bezTriple
		if i > 0 {
			prev = &bez[i-1]
		}
		if i < n-1 {
			next = &bez[i+1]
		}
		calcHandle(&bez[i], prev, next)
	}
	// The end points' auto handles point at the neighbour's nearer handle rather than its centre.
	if n > 2 {
		if bez[0].handle == CurveHandleAuto {
			b := &bez[0]
			hlen := len2(b.vec[1][0]-b.vec[2][0], b.vec[1][1]-b.vec[2][1])
			v := bez[1].vec[0]
			if v[0] < b.vec[1][0] {
				v[0] = b.vec[1][0]
			}
			v = [2]float32{v[0] - b.vec[1][0], v[1] - b.vec[1][1]}
			if nlen := len2(v[0], v[1]); nlen > fltEpsilon {
				s := hlen / nlen
				v = [2]float32{v[0] * s, v[1] * s}
				b.vec[2] = [2]float32{v[0] + b.vec[1][0], v[1] + b.vec[1][1]}
				b.vec[0] = [2]float32{b.vec[1][0] - v[0], b.vec[1][1] - v[1]}
			}
		}
		if bez[n-1].handle == CurveHandleAuto {
			b := &bez[n-1]
			hlen := len2(b.vec[1][0]-b.vec[0][0], b.vec[1][1]-b.vec[0][1])
			v := bez[n-2].vec[2]
			if v[0] > b.vec[1][0] {
				v[0] = b.vec[1][0]
			}
			v = [2]float32{v[0] - b.vec[1][0], v[1] - b.vec[1][1]}
			if nlen := len2(v[0], v[1]); nlen > fltEpsilon {
				s := hlen / nlen
				v = [2]float32{v[0] * s, v[1] * s}
				b.vec[0] = [2]float32{v[0] + b.vec[1][0], v[1] + b.vec[1][1]}
				b.vec[2] = [2]float32{b.vec[1][0] - v[0], b.vec[1][1] - v[1]}
			}
		}
	}
	total := (n - 1) * curveResolution
	all := make([]float32, 2*total)
	for a := 0; a < n-1; a++ {
		correctBezPart(bez[a].vec[1], &bez[a].vec[2], &bez[a+1].vec[0], bez[a+1].vec[1])
		seg := all[2*a*curveResolution:]
		forwardDiffBezier(bez[a].vec[1][0], bez[a].vec[2][0], bez[a+1].vec[0][0], bez[a+1].vec[1][0], seg, curveResolution-1)
		forwardDiffBezier(bez[a].vec[1][1], bez[a].vec[2][1], bez[a+1].vec[0][1], bez[a+1].vec[1][1], seg[1:], curveResolution-1)
	}
	c.extIn = [2]float32{bez[0].vec[0][0] - bez[0].vec[1][0], bez[0].vec[0][1] - bez[0].vec[1][1]}
	l := len2(c.extIn[0], c.extIn[1])
	c.extIn = [2]float32{c.extIn[0] / l, c.extIn[1] / l}
	c.extOut = [2]float32{bez[n-1].vec[1][0] - bez[n-1].vec[2][0], bez[n-1].vec[1][1] - bez[n-1].vec[2][1]}
	l = len2(c.extOut[0], c.extOut[1])
	c.extOut = [2]float32{c.extOut[0] / l, c.extOut[1] / l}

	rng := curveTableSize / (c.maxTable - c.minTable)
	c.rangeInv = rng
	first := [2]float32{all[0], all[1]}
	lastIdx := 2 * (total - 1)
	last := [2]float32{all[lastIdx], all[lastIdx+1]}
	p := 0
	for a := 0; a <= curveTableSize; a++ {
		x := c.minTable + float32(a)/rng
		c.table[a][0] = x
		for x >= all[p] && p != lastIdx {
			p += 2
		}
		if p == 0 || (p == lastIdx && x >= all[p]) {
			if fabsf(x-all[p]) <= 1e-6 {
				c.table[a][1] = all[p+1]
			} else {
				c.table[a][1] = c.extend(m.Extrapolate, x, first, last)
			}
		} else {
			fac1 := all[p] - all[p-2]
			fac2 := all[p] - x
			if fac1 > fltEpsilon {
				fac1 = fac2 / fac1
			} else {
				fac1 = 0
			}
			c.table[a][1] = float32(fac1*all[p-1]) + float32((1-fac1)*all[p+1])
		}
	}
	c.built = true
}

// Init builds every curve's table; Evaluate builds them on first use, so call Init before sharing a mapping between goroutines.
func (m *CurveMapping) Init() {
	for i := range m.Curves {
		m.Curves[i].build(m)
	}
}

func (m *CurveMapping) curve(i int) *CurveMap {
	c := &m.Curves[i]
	if !c.built {
		c.build(m)
	}
	return c
}

// evalCurve looks a value up in a built curve's table, extending past its ends.
func (c *CurveMap) eval(extrapolate bool, value float32) float32 {
	fi := float32((value - c.minTable) * c.rangeInv)
	if fi < 0 || fi > curveTableSize {
		return c.extend(extrapolate, value, c.table[0], c.table[curveTableSize])
	}
	i := int(fi)
	if i < 0 {
		return c.table[0][1]
	}
	if i >= curveTableSize {
		return c.table[curveTableSize][1]
	}
	fi -= float32(i)
	return float32((1-fi)*c.table[i][1]) + float32(fi*c.table[i+1][1])
}

// Evaluate maps value through curve i, clamped to the clip rectangle's Y range when Clip is set.
func (m *CurveMapping) Evaluate(i int, value float32) float32 {
	v := m.curve(i).eval(m.Extrapolate, value)
	if m.Clip {
		if v < m.ClipMin[1] {
			v = m.ClipMin[1]
		} else if v > m.ClipMax[1] {
			v = m.ClipMax[1]
		}
	}
	return v
}

// FloatCurve is the Float Curve node: the mapping's first curve, mixed with the input by factor.
func FloatCurve(m *CurveMapping, factor, value float32) float32 {
	return MixFloat(factor, value, m.Evaluate(0, value), false)
}

// VectorCurves is the Vector Curves node: each axis through its own curve, mixed with the input by factor.
func VectorCurves(m *CurveMapping, factor float32, v Vec3) Vec3 {
	return MixVector(factor, v, Vec3{m.Evaluate(0, v.X), m.Evaluate(1, v.Y), m.Evaluate(2, v.Z)}, false)
}

// RGBCurves is the RGB Curves node: each channel through the combined C curve and then its own curve, mixed with the input by factor, with alpha 1. Like Blender's geometry nodes, it ignores the mapping's black and white levels.
func RGBCurves(m *CurveMapping, factor float32, c Color) Color {
	in := c.RGB()
	out := Vec3{m.Evaluate(0, m.Evaluate(3, in.X)), m.Evaluate(1, m.Evaluate(3, in.Y)), m.Evaluate(2, m.Evaluate(3, in.Z))}
	out = MixVector(factor, in, out, false)
	return Color{out.X, out.Y, out.Z, 1}
}
