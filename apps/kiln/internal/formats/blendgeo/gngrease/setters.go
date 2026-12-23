package gngrease

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

// Set Grease Pencil Color modes (custom1), and the flag Set Grease Pencil Depth's custom1 holds for 3D.
const (
	colorStroke = iota
	colorFill
	depth3D = 1 << 2
)

// drawingsNode reads Grease Pencil input "Grease Pencil" and sets the output to it with fn applied to each layer's drawing.
func drawingsNode(x *gn.Exec, fn func(d *gn.Curves) (gn.Component, error)) error {
	return gngeom.GeometryNode(x, "Grease Pencil", func(comp gn.Component) (gn.Component, error) {
		gp, ok := comp.(*gn.GreasePencil)
		if !ok {
			return comp, nil
		}
		return gp.EachDrawing(fn)
	})
}

// setColor sets the selected points' vertex_color and opacity, or in Fill mode the selected strokes' fill_color and fill_opacity.
func setColor(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	color, err := x.Field("Color", gn.TColor)
	if err != nil {
		return err
	}
	opacity, err := x.Field("Opacity", gn.TFloat)
	if err != nil {
		return err
	}
	d, colorName, opacityName := gn.Point, "vertex_color", "opacity"
	if x.Prop("custom1") == colorFill {
		d, colorName, opacityName = gn.Curve, "fill_color", "fill_opacity"
	}
	return drawingsNode(x, func(c *gn.Curves) (gn.Component, error) {
		out, err := gngeom.Write(c, colorName, d, gn.DFloatCol, sel, color)
		if err != nil {
			return nil, err
		}
		return gngeom.Write(out, opacityName, d, gn.DFloat, sel, opacity)
	})
}

// setSoftness sets the selected strokes' softness.
func setSoftness(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	v, err := x.Field("Softness", gn.TFloat)
	if err != nil {
		return err
	}
	return drawingsNode(x, func(c *gn.Curves) (gn.Component, error) {
		return gngeom.Write(c, "softness", gn.Curve, gn.DFloat, sel, v)
	})
}

// setDepth sets the order the Grease Pencil's strokes are drawn in, 2D or 3D.
func setDepth(x *gn.Exec) error {
	on := x.Prop("custom1")&depth3D != 0
	return gngeom.GeometryNode(x, "Grease Pencil", func(comp gn.Component) (gn.Component, error) {
		gp, ok := comp.(*gn.GreasePencil)
		if !ok {
			return comp, nil
		}
		out := gp.Copy()
		out.Depth3D = on
		return out, nil
	})
}
