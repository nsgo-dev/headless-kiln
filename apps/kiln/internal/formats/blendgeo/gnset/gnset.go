// Package gnset evaluates the geometry nodes that read and change what a geometry set holds besides its elements: Get Geometry Component, Get Attribute Names and Get and Set Geometry Bundle.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_geomset_fixtures.py, without reference to Blender's source code.
package gnset

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeGetGeometryComponent": {Exec: getComponent},
		"GeometryNodeGetAttributeNames":    {Exec: attributeNames},
		"GeometryNodeGetGeometryBundle":    {Exec: getBundle},
		"GeometryNodeSetGeometryBundle":    {Exec: setBundle},
	}
}

// The component types as Get Geometry Component's Type menu holds them.
const (
	compMesh         = 0
	compPointCloud   = 1
	compInstances    = 2
	compVolume       = 3
	compCurve        = 4
	compGreasePencil = 6
)

// getComponent splits off the component of the type: Component holds it alone, with the geometry's bundle, and Geometry the whole set, or with Remove the set without it. Kiln has no Grease Pencil component, so that type never exists.
func getComponent(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	kind, err := x.Single("Type", gn.TMenu)
	if err != nil {
		return err
	}
	rm, err := x.Single("Remove", gn.TBool)
	if err != nil {
		return err
	}
	comp := &gn.Geometry{Name: g.Name, Bundle: g.Bundle}
	rest := g.Copy()
	switch kind.Int(0) {
	case compMesh:
		comp.Mesh, rest.Mesh = g.Mesh, nil
	case compPointCloud:
		comp.Points, rest.Points = g.Points, nil
	case compInstances:
		comp.Instances, rest.Instances = g.Instances, nil
	case compVolume:
		comp.Volume, rest.Volume = g.Volume, nil
	case compCurve:
		comp.Curves, rest.Curves = g.Curves, nil
	}
	exists := len(comp.Components()) > 0
	if !rm.Bool(0) {
		rest = g
	}
	x.Set("Geometry", gn.GeometryValue(rest))
	x.Set("Component", gn.GeometryValue(comp))
	x.SetField("Exists", gn.Single(gn.BoolValue(exists)))
	return nil
}

// menuDataTypes are the attribute data types by the value Get Attribute Names' Data Type menu holds.
var menuDataTypes = []gn.DataType{gn.DBool, gn.DInt8, gn.DInt16x2, gn.DInt, gn.DInt2, gn.DFloat, gn.DFloat2, gn.DFloat3, gn.DFloat4x4, gn.DByteColor, gn.DFloatCol, gn.DQuat, gn.DString, gn.DFloat4}

// attributeNames lists the names of the attributes of every component of the geometry, each once and sorted, leaving out the internal ones whose names start with a dot, those of the data type or on the domain only when filtered by them.
func attributeNames(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	var flags [2]*gn.Array
	for i, k := range []string{"Filter Data Type", "Filter Domain"} {
		if flags[i], err = x.Single(k, gn.TBool); err != nil {
			return err
		}
	}
	dt, err := x.Single("Data Type", gn.TMenu)
	if err != nil {
		return err
	}
	dom, err := x.Single("Domain", gn.TMenu)
	if err != nil {
		return err
	}
	var names []string
	for _, c := range g.Components() {
		for _, a := range c.Attrs().List {
			switch {
			case strings.HasPrefix(a.Name, "."):
			case flags[0].Bool(0) && (int(dt.Int(0)) >= len(menuDataTypes) || a.DataType != menuDataTypes[dt.Int(0)]):
			case flags[1].Bool(0) && a.Domain != gn.Domain(dom.Int(0)):
			case !slices.Contains(names, a.Name):
				names = append(names, a.Name)
			}
		}
	}
	slices.Sort(names)
	out := gn.NewArray(gn.TString, len(names))
	copy(out.S, names)
	x.Set("Names", gn.ListValue(out))
	return nil
}

// getBundle gives the geometry's bundle, and the geometry without it with Remove.
func getBundle(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	rm, err := x.Single("Remove", gn.TBool)
	if err != nil {
		return err
	}
	b := g.Bundle
	if b == nil {
		b = &gn.Bundle{}
	}
	if rm.Bool(0) {
		g = g.Copy()
		g.Bundle = nil
	}
	x.Set("Geometry", gn.GeometryValue(g))
	x.Set("Bundle", gn.Value{Type: gn.TBundle, Bundle: b})
	return nil
}

func setBundle(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	v, err := x.In("Bundle")
	if err != nil {
		return err
	}
	g = g.Copy()
	g.Bundle = v.Bundle
	x.Set("Geometry", gn.GeometryValue(g))
	return nil
}
