package gn

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Grease Pencil component, as Blender 5.2's geometry nodes pass it, read from the Blender manual and Blender's observed output without reference to Blender's source.

// GreasePencil is a Grease Pencil component: layers in drawing order, bottom first, each showing one drawing as curves, and attributes on its layers.
type GreasePencil struct {
	Layers []*GPLayer
	Attributes
	// Depth3D says strokes are drawn in the order of their depth in 3D, as Set Grease Pencil Depth sets, rather than in layer and stroke order.
	Depth3D bool
	// Materials are the material slots the drawings' material_index indexes.
	Materials []*blend.Material
}

// GPLayer is one layer of a Grease Pencil component: its name, which layers need not keep unique, the transform from its drawing's space to the component's, its opacity and the drawing it shows.
type GPLayer struct {
	Name      string
	Transform Mat4
	Opacity   float32
	Drawing   *Curves
}

// LayerOf names the layer of a Grease Pencil component a drawing is while a node evaluates fields on it.
type LayerOf struct {
	GP    *GreasePencil
	Index int
}

func (gp *GreasePencil) Attrs() *Attributes { return &gp.Attributes }

func (gp *GreasePencil) Size(d Domain) int {
	if d != Layer {
		return 0
	}
	return len(gp.Layers)
}

func (gp *GreasePencil) Adapt(a *Array, from, to Domain) (*Array, error) {
	if from == to {
		return a, nil
	}
	return nil, fmt.Errorf("a Grease Pencil has no %s domain", to)
}

// Copy returns a copy of gp whose layer and attribute lists can be changed; the layers themselves are shared, and replaced rather than changed.
func (gp *GreasePencil) Copy() *GreasePencil {
	out := *gp
	out.Layers = append([]*GPLayer(nil), gp.Layers...)
	out.Attributes = gp.Attributes.Clone()
	return &out
}

// EachDrawing returns a copy of gp with each layer's drawing replaced by what fn makes of it; fn sees the drawing with Layer set to the layer, and a drawing fn turns into anything but curves is kept as it was.
func (gp *GreasePencil) EachDrawing(fn func(c *Curves) (Component, error)) (*GreasePencil, error) {
	out := gp.Copy()
	for i, l := range gp.Layers {
		d := l.Drawing.Copy()
		d.Layer = &LayerOf{GP: gp, Index: i}
		r, err := fn(d)
		if err != nil {
			return nil, err
		}
		c, ok := r.(*Curves)
		if !ok {
			continue
		}
		c = c.Copy()
		c.Layer = nil
		nl := *l
		nl.Drawing = c
		out.Layers[i] = &nl
	}
	return out, nil
}

// EmptyDrawing returns a drawing without strokes, which still has its position attribute as Blender's do.
func EmptyDrawing() *Curves {
	c := &Curves{CurveOffsets: []int32{0}}
	c.Set(&Attribute{Name: "position", Domain: Point, DataType: DFloat3, Data: NewArray(TVector, 0)})
	return c
}

// Inverse returns the inverse of affine matrix m, false when it is singular.
func (m Mat4) Inverse() (Mat4, bool) {
	var d [16]float64
	for i, v := range m {
		d[i] = float64(v)
	}
	inv, ok := invertAffine(d)
	var out Mat4
	for i, v := range inv {
		out[i] = float32(v)
	}
	return out, ok
}

// FromBlendGreasePencil returns the Grease Pencil component of .blend Grease Pencil data gp at scene frame frame, as an object's geometry gives it: its visible layers, each with the drawing it shows then, empty before its first key.
func FromBlendGreasePencil(gp *blend.GreasePencil, frame float64) *GreasePencil {
	out := &GreasePencil{Depth3D: gp.Depth3D, Materials: gp.Materials}
	for i := range gp.Layers {
		l := &gp.Layers[i]
		if l.Hidden {
			continue
		}
		d := EmptyDrawing()
		if k := l.At(frame); k >= 0 && k < len(gp.Drawings) && gp.Drawings[k] != nil && len(gp.Drawings[k].CurveOffsets) > 0 {
			d = drawingCurves(gp.Drawings[k])
		}
		out.Layers = append(out.Layers, &GPLayer{Name: l.Name, Transform: toGNMat(l.Matrix), Opacity: l.Opacity, Drawing: d})
	}
	return out
}

// drawingCurves returns .blend drawing d as curves.
func drawingCurves(d *blend.Drawing) *Curves {
	c := &Curves{CurveOffsets: append([]int32(nil), d.CurveOffsets...)}
	for _, a := range d.Attributes {
		dom, ok1 := DomainByName(a.Domain)
		dt, ok2 := DataTypeByName(a.Type)
		if !ok1 || !ok2 || dt == DString {
			continue
		}
		c.Set(&Attribute{Name: a.Name, Domain: dom, DataType: dt, Data: fromValues(dt, a.Values)})
	}
	return c
}
