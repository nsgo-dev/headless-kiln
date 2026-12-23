// Package gngeom evaluates the geometry basics of Blender's geometry nodes: the Switch, Index Switch and Menu Switch nodes, the scene and mesh inputs, the attribute nodes (Store, Capture, Remove, Rename and Transfer Attributes, Domain Size), the setters of positions, IDs, radii, material indices, smoothness and names, Join Geometry, Separate Components, Transform Geometry and Points; and the mesh primitives (Mesh Line, Grid, Circle, Cube, Cylinder, Cone, UV Sphere and Ico Sphere) and Bounding Box; Delete and Separate Geometry and the material nodes; and instancing and the object and collection nodes; and Mesh to Points, Points to Vertices, Duplicate Elements, Split to Instances and Sort Elements; and Set Mesh Normal.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_geom_fixtures.py, make_sel_fixtures.py, make_inst_fixtures.py, make_instset_fixtures.py, make_rep_fixtures.py and make_transfer_fixtures.py and testdata/gen/mesh/make_prim_fixtures.py, make_meshop_fixtures.py, make_sort_fixtures.py and make_normal_fixtures.py, without reference to Blender's source code.
package gngeom

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeSwitch":                 {Exec: switchNode},
		"GeometryNodeIndexSwitch":            {Exec: indexSwitch},
		"GeometryNodeMenuSwitch":             {Exec: menuSwitch},
		"GeometryNodeInputSceneTime":         {Exec: sceneTime},
		"GeometryNodeIsViewport":             {Exec: isViewport},
		"GeometryNodeWarning":                {Exec: warning},
		"GeometryNodeViewer":                 {Exec: func(*gn.Exec) error { return nil }},
		"GeometryNodeInputEdgeSmooth":        {Exec: edgeSmooth},
		"GeometryNodeInputShadeSmooth":       {Exec: shadeSmooth},
		"GeometryNodeInputMaterialIndex":     {Exec: namedInput("Material Index", "material_index", gn.TInt)},
		"GeometryNodeInputRadius":            {Exec: namedInput("Radius", "radius", gn.TFloat)},
		"GeometryNodeAttributeDomainSize":    {Exec: domainSize},
		"GeometryNodeStoreNamedAttribute":    {Exec: storeNamedAttribute},
		"GeometryNodeCaptureAttribute":       {Exec: captureAttribute},
		"GeometryNodeRemoveAttribute":        {Exec: removeAttribute},
		"GeometryNodeRenameAttribute":        {Exec: renameAttribute},
		"GeometryNodeTransferAttributes":     {Exec: transferAttributes, Implicit: transferImplicit()},
		"GeometryNodeSetID":                  {Exec: setID, Implicit: map[string]gn.Implicit{"ID": gn.ImplicitIndex}},
		"GeometryNodeSetMaterialIndex":       {Exec: setMaterialIndex},
		"GeometryNodeSetPointRadius":         {Exec: setPointRadius},
		"GeometryNodeSetShadeSmooth":         {Exec: setShadeSmooth},
		"GeometryNodeSetMeshNormal":          {Exec: setMeshNormal, Implicit: map[string]gn.Implicit{"Custom Normal": gn.ImplicitNormal}},
		"GeometryNodeSetGeometryName":        {Exec: setGeometryName},
		"GeometryNodeSetPosition":            {Exec: setPosition, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodeJoinGeometry":           {Exec: joinGeometry},
		"GeometryNodeSeparateComponents":     {Exec: separateComponents},
		"GeometryNodeTransform":              {Exec: transformGeometry},
		"GeometryNodePoints":                 {Exec: points},
		"GeometryNodeMeshLine":               {Exec: meshLine},
		"GeometryNodeMeshGrid":               {Exec: meshGrid},
		"GeometryNodeMeshCircle":             {Exec: meshCircle},
		"GeometryNodeMeshCube":               {Exec: meshCube},
		"GeometryNodeMeshCylinder":           {Exec: meshCylinder},
		"GeometryNodeMeshCone":               {Exec: meshCone},
		"GeometryNodeMeshUVSphere":           {Exec: meshUVSphere},
		"GeometryNodeMeshIcoSphere":          {Exec: meshIcoSphere},
		"GeometryNodeBoundBox":               {Exec: boundBox},
		"GeometryNodeDeleteGeometry":         {Exec: deleteGeometry},
		"GeometryNodeSeparateGeometry":       {Exec: separateGeometry},
		"GeometryNodeInputMaterial":          {Exec: inputMaterial},
		"GeometryNodeSetMaterial":            {Exec: setMaterial},
		"GeometryNodeReplaceMaterial":        {Exec: replaceMaterial},
		"GeometryNodeMaterialSelection":      {Exec: materialSelectionNode},
		"GeometryNodeInstanceOnPoints":       {Exec: instanceOnPoints, Implicit: map[string]gn.Implicit{"Instance Index": gn.ImplicitIDOrIndex}},
		"GeometryNodeRealizeInstances":       {Exec: realizeInstances},
		"GeometryNodeTranslateInstances":     {Exec: translateInstances},
		"GeometryNodeRotateInstances":        {Exec: rotateInstances},
		"GeometryNodeScaleInstances":         {Exec: scaleInstances},
		"GeometryNodeSetInstanceTransform":   {Exec: setInstanceTransform, Implicit: map[string]gn.Implicit{"Transform": gn.ImplicitInstanceTransform}},
		"GeometryNodeInstanceTransform":      {Exec: instanceInputNode("Transform", instanceTransform, gn.TMatrix)},
		"GeometryNodeInputInstanceRotation":  {Exec: instanceInputNode("Rotation", instanceRotation, gn.TRotation)},
		"GeometryNodeInputInstanceScale":     {Exec: instanceInputNode("Scale", instanceScale, gn.TVector)},
		"GeometryNodeInputInstanceReference": {Exec: instanceInputNode("Reference Index", instanceReference, gn.TInt)},
		"GeometryNodeInputInstanceBounds":    {Exec: instanceBounds},
		"GeometryNodeInstancesToPoints":      {Exec: instancesToPoints, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodeGeometryToInstance":     {Exec: geometryToInstance},
		"GeometryNodeObjectInfo":             {Exec: objectInfo},
		"GeometryNodeSelfObject":             {Exec: selfObject},
		"GeometryNodeInputObject":            {Exec: idInput("Object", gn.TObject)},
		"GeometryNodeInputFont":              {Exec: idInput("Font", gn.TFont)},
		"GeometryNodeInputCollection":        {Exec: idInput("Collection", gn.TCollection)},
		"GeometryNodeCollectionInfo":         {Exec: collectionInfo},
		"GeometryNodeMeshToPoints":           {Exec: meshToPoints, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodePointsToVertices":       {Exec: pointsToVertices},
		"GeometryNodeDuplicateElements":      {Exec: duplicateElements},
		"GeometryNodeSortElements":           {Exec: sortElements},
		"GeometryNodeSplitToInstances":       {Exec: splitToInstances},
	}
}

// write returns a copy of component comp with attribute name set, on domain d as data type dt, to value where sel is true. Elsewhere an attribute of that domain and type keeps its values and a new one is the type's default: zero, or the identity rotation. A built-in attribute of another domain or type is left as it is, as Blender refuses to write it.
func write(comp gn.Component, name string, d gn.Domain, dt gn.DataType, sel, value *gn.Field) (gn.Component, error) {
	if b, ok := gn.Builtin(comp, name); ok && (b.Domain != d || b.DataType != dt) {
		return comp, nil
	}
	if !slices.Contains(gn.Domains(comp), d) {
		return comp, nil
	}
	ctx := gn.NewContext(comp, d)
	s, err := ctx.Eval(sel)
	if err != nil {
		return nil, err
	}
	v, err := ctx.Eval(value)
	if err != nil {
		return nil, err
	}
	t := dt.Type()
	v = Quantize(dt, gn.ConvertArray(v, t))
	n := ctx.N
	var data *gn.Array
	if old := comp.Attrs().Get(name); old != nil && old.Domain == d && old.DataType == dt && old.Data.Len() == n {
		data = old.Data.Expand(n)
		if data == old.Data {
			data = clone(data)
		}
	} else {
		data = DefaultFor(comp, name, t, n)
	}
	for i := range n {
		if s.Bool(i) {
			data.Copy(i, v, i)
		}
	}
	out := gn.CopyComponent(comp)
	out.Attrs().Set(&gn.Attribute{Name: name, Domain: d, DataType: dt, Data: data})
	return out, nil
}

// Default returns n values of type t as a new attribute holds them: zero, the identity rotation for a rotation and the zero matrix for a matrix.
func Default(t gn.Type, n int) *gn.Array {
	out := gn.NewArray(t, n)
	if t == gn.TRotation {
		for i := range n {
			out.SetQuat(i, gn.QuatIdentity)
		}
	}
	return out
}

// DefaultFor returns n values of type t as attribute name of component comp holds them where comp lacks it: a built-in attribute's own default, such as the resolution of curves, and otherwise Default.
func DefaultFor(comp gn.Component, name string, t gn.Type, n int) *gn.Array {
	out := Default(t, n)
	if v, ok := gn.BuiltinDefault(comp, name); ok {
		for i := range n {
			switch {
			case out.I != nil:
				out.I[i] = int32(v)
			case out.F != nil:
				out.F[i] = float32(v)
			}
		}
	}
	return out
}

func clone(a *gn.Array) *gn.Array {
	return &gn.Array{Type: a.Type, F: slices.Clone(a.F), I: slices.Clone(a.I), B: slices.Clone(a.B), S: slices.Clone(a.S)}
}

// Quantize returns values a, of the field type data type dt evaluates as, rounded to what dt holds: 8-bit integers clamped, 2D vectors without Z, and byte colours as 8-bit sRGB with 8-bit alpha.
func Quantize(dt gn.DataType, a *gn.Array) *gn.Array {
	switch dt {
	case gn.DInt8:
		out := clone(a)
		for i, v := range out.I {
			out.I[i] = min(127, max(-128, v))
		}
		return out
	case gn.DFloat2:
		out := clone(a)
		for i := 2; i < len(out.F); i += 3 {
			out.F[i] = 0
		}
		return out
	case gn.DByteColor:
		out := clone(a)
		for i := range out.F {
			c := float64(min(1, max(0, out.F[i])))
			if i%4 == 3 {
				out.F[i] = float32(math.Round(c*255) / 255)
				continue
			}
			out.F[i] = srgbToLinear(math.Round(linearToSRGB(c) * 255))
		}
		return out
	}
	return a
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func srgbToLinear(b float64) float32 {
	c := b / 255
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

// pointDomain is the domain component c keeps its points on: the instance domain of instances, the point domain of the others.
func pointDomain(c gn.Component) gn.Domain {
	if _, ok := c.(*gn.Instances); ok {
		return gn.Instance
	}
	return gn.Point
}

// geometryNode reads geometry input key, sets output key to what fn makes of each of its components, and so evaluates the setter nodes.
func geometryNode(x *gn.Exec, key string, fn func(c gn.Component) (gn.Component, error)) error {
	g, err := x.Geometry(key)
	if err != nil {
		return err
	}
	out, err := eachComponent(g, fn)
	if err != nil {
		return err
	}
	x.Set(key, gn.GeometryValue(out))
	return nil
}

// eachComponent returns g with every component replaced by what fn makes of it, reaching into the geometry its instances place, however deeply nested, when fn leaves the instances themselves as they are: the setter nodes change the instances' own attributes when they have the domain, as Set ID, Set Position and Store Named Attribute on the instance domain do, and otherwise the geometry the instances place. References to objects and collections are left as they are.
func eachComponent(g *gn.Geometry, fn func(c gn.Component) (gn.Component, error)) (*gn.Geometry, error) {
	out := g.Copy()
	for _, c := range g.Components() {
		nc, err := fn(c)
		if err != nil {
			return nil, err
		}
		if in, ok := c.(*gn.Instances); ok && nc == c && len(in.References) > 0 {
			refs := make([]*gn.Reference, len(in.References))
			changed := false
			for i, r := range in.References {
				refs[i] = r
				if r.Geometry == nil {
					continue
				}
				ng, err := eachComponent(r.Geometry, fn)
				if err != nil {
					return nil, err
				}
				rr := *r
				rr.Geometry = ng
				refs[i], changed = &rr, true
			}
			if changed {
				ni := in.Copy()
				ni.References = refs
				nc = ni
			}
		}
		out = out.Replace(nc)
	}
	return out, nil
}
