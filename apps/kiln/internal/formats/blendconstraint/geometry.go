package blendconstraint

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Geometry Attribute constraint fields, as the Python API sets them in the saved file.
const (
	geoVector = 0
	geoQuat   = 1
	geoMatrix = 2

	geoMixLoc = 2
	geoMixRot = 4
	geoMixScl = 8
)

// geoDomains names the attribute domains by bGeometryAttributeConstraint.domain.
var geoDomains = map[int64]string{0: "point", 1: "edge", 2: "face", 3: "corner", 4: "curve", 5: "instance"}

// geometryAttribute takes its owner's transform from an attribute of the target mesh at one element: a vector as a location, a quaternion as a rotation or a 4x4 matrix whole, in the target's space or, with Apply Target Transform, the world's, then mixed with the owner's by the channels in use.
func geometryAttribute(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	t := x.c.Targets[0].Object
	if t == nil || t.Mesh == nil {
		return x.own, false
	}
	typ := d.Int("data_type")
	vals, ok := attributeAt(t.Mesh, d.CString("attribute_name"), geoDomains[d.Int("domain")], int(d.Int("sample_index")), typ)
	if !ok {
		return x.own, false
	}
	var a blend.Mat4
	switch typ {
	case geoQuat:
		a = fromMat3(quatMat(quat{vals[0], vals[1], vals[2], vals[3]}.normalized()), vec3{})
	case geoMatrix:
		copy(a[:], vals)
	default:
		a = fromMat3(ident3(), vec3{vals[0], vals[1], vals[2]})
	}
	if d.Int("apply_target_transform") != 0 {
		a = x.tarWorld[0].Mul(a)
	}
	// A vector holds only a location and a quaternion only a rotation, so they leave the owner's other channels alone.
	flags := d.Int("flags")
	switch typ {
	case geoVector:
		flags &= geoMixLoc
	case geoQuat:
		flags &= geoMixRot
	}
	l, r, s := translation(a), normalized3(a), axisLengths(a)
	if flags&geoMixLoc == 0 {
		l = vec3{}
	}
	if flags&geoMixRot == 0 {
		r = ident3()
	}
	if flags&geoMixScl == 0 {
		s = vec3{1, 1, 1}
	}
	a = compose(l, r, s)
	switch d.Int("mix_mode") {
	case 1:
		return mulSplit(a, x.own), true
	case 2:
		return mulSplit(x.own, a), true
	case 3:
		return a.Mul(x.own), true
	case 4:
		return x.own.Mul(a), true
	}
	ol, or, os := translation(x.own), normalized3(x.own), axisLengths(x.own)
	if flags&geoMixLoc != 0 {
		ol = l
	}
	if flags&geoMixRot != 0 {
		or = r
	}
	if flags&geoMixScl != 0 {
		os = s
	}
	return compose(ol, or, os), true
}

// attributeAt reads the attribute named name on domain at element i of m, its positions for "position" on points.
func attributeAt(m *blend.Mesh, name, domain string, i int, typ int64) ([]float64, bool) {
	n := map[int64]int{geoVector: 3, geoQuat: 4, geoMatrix: 16}[typ]
	if name == "position" && domain == "point" && typ == geoVector {
		if i < 0 || i >= len(m.Positions) {
			return nil, false
		}
		p := m.Positions[i]
		return []float64{float64(p[0]), float64(p[1]), float64(p[2])}, true
	}
	for _, a := range m.Attributes {
		if a.Name != name || a.Domain != domain || a.Components != n {
			continue
		}
		if i < 0 || (i+1)*n > len(a.Values) {
			return nil, false
		}
		out := make([]float64, n)
		for k := range out {
			out[k] = float64(a.Values[i*n+k])
		}
		return out, true
	}
	return nil, false
}
