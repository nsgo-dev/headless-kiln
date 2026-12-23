package gngeom

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// meshMaterials are mesh m's material slots, nil for none.
func meshMaterials(m *gn.Mesh) []*blend.Material {
	if m.Src == nil {
		return nil
	}
	return m.Src.Materials
}

// withMaterials returns a copy of m with material slots mats.
func withMaterials(m *gn.Mesh, mats []*blend.Material) *gn.Mesh {
	out := m.Copy()
	src := &blend.Mesh{}
	if m.Src != nil {
		c := *m.Src
		src = &c
	}
	src.Materials = mats
	out.Src = src
	return out
}

// isMaterial reports whether slot material m is the data-block id, an empty slot matching no data-block.
func isMaterial(m *blend.Material, id blend.Value) bool {
	if m == nil || !id.Valid() {
		return m == nil && !id.Valid()
	}
	return m.Value.Block() == id.Block()
}

// material reads the material data-block of input key, nil for none.
func material(x *gn.Exec, key string) (blend.Value, *blend.Material, error) {
	v, err := x.In(key)
	if err != nil || !v.ID.Valid() {
		return blend.Value{}, nil, err
	}
	var m *blend.Material
	if x.Env.Scene != nil {
		m = x.Env.Scene.Material(v.ID)
	}
	if m == nil {
		m = &blend.Material{Name: v.ID.IDName(), Value: v.ID}
	}
	return v.ID, m, nil
}

// inputMaterial gives the material the node names.
func inputMaterial(x *gn.Exec) error {
	x.Set("Material", gn.Value{Type: gn.TMaterial, ID: x.Node.V.Get("id")})
	return nil
}

// setMaterial gives the selected faces of meshes the material, adding it to the material slots when it is not in them. A mesh without materials first gains an empty slot for the faces left out; when every face is selected the material is its only slot.
func setMaterial(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	_, mat, err := material(x, "Material")
	if err != nil {
		return err
	}
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		m, ok := c.(*gn.Mesh)
		if !ok || m.Faces() == 0 {
			return c, nil
		}
		s, err := gn.NewContext(m, gn.Face).Eval(sel)
		if err != nil {
			return nil, err
		}
		all := true
		for f := range m.Faces() {
			all = all && s.Bool(f)
		}
		mats := slices.Clone(meshMaterials(m))
		if len(mats) == 0 && all {
			out := withMaterials(m, []*blend.Material{mat})
			out.Set(&gn.Attribute{Name: "material_index", Domain: gn.Face, DataType: gn.DInt, Data: gn.NewArray(gn.TInt, m.Faces())})
			return out, nil
		}
		if len(mats) == 0 {
			mats = []*blend.Material{nil}
		}
		k := slices.Index(mats, mat)
		if k < 0 {
			k = len(mats)
			mats = append(mats, mat)
		}
		return write(withMaterials(m, mats), "material_index", gn.Face, gn.DInt, sel, gn.Single(gn.IntValue(int32(k))))
	})
}

// replaceMaterial puts New in every material slot of meshes that holds Old, empty slots too when Old is empty.
func replaceMaterial(x *gn.Exec) error {
	old, _, err := material(x, "Old")
	if err != nil {
		return err
	}
	_, mat, err := material(x, "New")
	if err != nil {
		return err
	}
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		m, ok := c.(*gn.Mesh)
		if !ok {
			return c, nil
		}
		mats := slices.Clone(meshMaterials(m))
		for i, mt := range mats {
			if isMaterial(mt, old) {
				mats[i] = mat
			}
		}
		return withMaterials(m, mats), nil
	})
}

// materialSelection is on for the faces of a mesh whose material slot holds the material, interpolated to the domain it is evaluated on; a material index past the slots selects nothing.
type materialSelection struct{ id blend.Value }

func (s materialSelection) Eval(c *gn.Context) (*gn.Array, error) {
	m, ok := c.Comp.(*gn.Mesh)
	if !ok || m.Faces() == 0 {
		return gn.BoolValue(false), nil
	}
	mats := meshMaterials(m)
	idx := gn.NewArray(gn.TInt, 1)
	if a := m.Get("material_index"); a != nil && a.Domain == gn.Face {
		idx = gn.ConvertArray(a.Data, gn.TInt)
	}
	out := gn.NewArray(gn.TBool, m.Faces())
	for f := range out.B {
		i := int(idx.Int(f))
		out.B[f] = i >= 0 && i < max(1, len(mats)) && isMaterial(slotAt(mats, i), s.id)
	}
	return m.Adapt(out, gn.Face, c.Domain)
}

// slotAt is material slot i of mats, nil for an empty slot or none.
func slotAt(mats []*blend.Material, i int) *blend.Material {
	if i < len(mats) {
		return mats[i]
	}
	return nil
}

func materialSelectionNode(x *gn.Exec) error {
	id, _, err := material(x, "Material")
	if err != nil {
		return err
	}
	x.SetField("Selection", gn.FromInput(gn.TBool, materialSelection{id}))
	return nil
}
