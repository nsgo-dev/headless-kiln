// Package gnutil evaluates the utility nodes of Blender's geometry nodes that carry values rather than compute them: bundles (Combine, Separate and Join Bundle, Get and Store Bundle Item, Get Nested Bundle Paths), Enable Output, and the List Length and Get List Item nodes that read the lists Get Nested Bundle Paths makes. Closures need the evaluator's frames and are evaluated by package gn.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_bundle_fixtures.py, without reference to Blender's source code.
package gnutil

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"NodeCombineBundle":        {Exec: combineBundle},
		"NodeSeparateBundle":       {Exec: separateBundle},
		"NodeJoinBundle":           {Exec: joinBundle},
		"NodeGetBundleItem":        {Exec: getBundleItem},
		"NodeStoreBundleItem":      {Exec: storeBundleItem},
		"NodeGetNestedBundlePaths": {Exec: nestedBundlePaths},
		"NodeEnableOutput":         {Exec: enableOutput},
		"GeometryNodeListLength":   {Exec: listLength},
		"GeometryNodeListGetItem":  {Exec: listGetItem},
	}
}

// enableOutput passes its Value on when Enable is on, and otherwise the zero value of its type, as a socket nothing is linked to holds.
func enableOutput(x *gn.Exec) error {
	on, err := x.Single("Enable", gn.TBool)
	if err != nil {
		return err
	}
	if !on.B[0] {
		return nil
	}
	v, err := x.In("Value")
	if err != nil {
		return err
	}
	x.Set("Value", v)
	return nil
}
