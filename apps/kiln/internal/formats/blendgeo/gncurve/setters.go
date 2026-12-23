package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

// builtinSetter returns the node that writes field input key to the curves' built-in attribute name, on domain d as data type dt, through geometry input geo, clamped to at least lo.
func builtinSetter(geo, key, name string, d gn.Domain, dt gn.DataType, lo float64) gn.NodeFunc {
	return func(x *gn.Exec) error {
		sel, err := x.Field("Selection", gn.TBool)
		if err != nil {
			return err
		}
		value, err := x.Field(key, dt.Type())
		if err != nil {
			return err
		}
		if lo > math.Inf(-1) {
			value = clampField(value, lo)
		}
		return gngeom.GeometryNode(x, geo, func(comp gn.Component) (gn.Component, error) {
			c, ok := comp.(*gn.Curves)
			if !ok {
				return comp, nil
			}
			return gngeom.Write(c, name, d, dt, sel, value)
		})
	}
}

// clampField returns field f, a number, raised to at least lo.
func clampField(f *gn.Field, lo float64) *gn.Field {
	return gn.Map("clamp", []*gn.Field{f}, f.Type, func(c *gn.Call, i int) {
		if f.Type == gn.TInt {
			c.Out(0).SetInt(i, max(c.Int(0, i), int32(lo)))
			return
		}
		c.Out(0).SetFloat(i, max(c.Float(0, i), float32(lo)))
	})
}

var (
	setCurveRadius      = builtinSetter("Curve", "Radius", "radius", gn.Point, gn.DFloat, math.Inf(-1))
	setCurveTilt        = builtinSetter("Curve", "Tilt", "tilt", gn.Point, gn.DFloat, math.Inf(-1))
	setSplineCyclic     = builtinSetter("Curve", "Cyclic", "cyclic", gn.Curve, gn.DBool, math.Inf(-1))
	setSplineResolution = builtinSetter("Curve", "Resolution", "resolution", gn.Curve, gn.DInt, 1)
	setNURBSOrder       = builtinSetter("Curves", "Order", "nurbs_order", gn.Curve, gn.DInt8, 1)
	setNURBSWeight      = builtinSetter("Curves", "Weight", "nurbs_weight", gn.Point, gn.DFloat, 0)
)

// curvesNode reads geometry input key and sets output key to it with fn applied to its curves.
func curvesNode(x *gn.Exec, key string, fn func(c *gn.Curves) (gn.Component, error)) error {
	return gngeom.GeometryNode(x, key, func(comp gn.Component) (gn.Component, error) {
		c, ok := comp.(*gn.Curves)
		if !ok {
			return comp, nil
		}
		return fn(c)
	})
}

func writeCurves(c *gn.Curves, name string, d gn.Domain, dt gn.DataType, sel, value *gn.Field) (gn.Component, error) {
	return gngeom.Write(c, name, d, dt, sel, value)
}
