package gngeom

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Write returns a copy of component comp with attribute name set, on domain d as data type dt, to value where sel is true, as Store Named Attribute and the setter nodes write it; the other node packages write through it.
func Write(comp gn.Component, name string, d gn.Domain, dt gn.DataType, sel, value *gn.Field) (gn.Component, error) {
	return write(comp, name, d, dt, sel, value)
}

// GeometryNode reads geometry input key and sets output key to what fn makes of each of its components.
func GeometryNode(x *gn.Exec, key string, fn func(c gn.Component) (gn.Component, error)) error {
	return geometryNode(x, key, fn)
}

// ReferenceGeometry is the geometry instance reference r places, in its own space.
func ReferenceGeometry(env *gn.Env, r *gn.Reference) *gn.Geometry { return referenceGeometry(env, r) }

// DeleteCurves returns curves c without the points, or with d the curve domain the curves, del marks.
func DeleteCurves(c *gn.Curves, d gn.Domain, del []bool) *gn.Curves { return deleteCurves(c, d, del) }

// NewInstances returns instances of refs, each instance placing refs[idx[i]] by transform xf[i].
func NewInstances(refs []*gn.Reference, idx []int32, xf []gn.Mat4) *gn.Instances {
	return newInstances(refs, idx, xf)
}

// AddMaterials adds the materials of mats that list lacks to it, and returns where each of mats is in it.
func AddMaterials(list *[]*blend.Material, mats []*blend.Material) []int32 {
	return addMaterials(list, mats)
}

// RemapMaterials returns a copy of curves c with its material_index, zero where it has none, mapped through remap.
func RemapMaterials(c *gn.Curves, remap []int32) *gn.Curves { return remapMaterials(c, remap) }
