// Package gntool evaluates the geometry nodes that have values only in a node tool or the viewport, as a modifier evaluates them: the tool inputs (3D Cursor, Active Element, Face Set, Mouse Position, Selection) and Viewport Transform give their zero values, Set Selection and Set Face Set empty geometry, and the gizmo nodes, which only draw handles in the viewport, empty geometry. It also reports the nodes kiln cannot evaluate for another reason than a missing implementation: Sample Sound Frequencies and an XPBD Solver outside a baked simulation.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_tool_fixtures.py, without reference to Blender's source code.
package gntool

import (
	"errors"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeTool3DCursor":           {Exec: zeros},
		"GeometryNodeToolActiveElement":      {Exec: zeros},
		"GeometryNodeToolFaceSet":            {Exec: zeros},
		"GeometryNodeToolMousePosition":      {Exec: zeros},
		"GeometryNodeToolSelection":          {Exec: zeros},
		"GeometryNodeToolSetSelection":       {Exec: zeros},
		"GeometryNodeToolSetFaceSet":         {Exec: zeros},
		"GeometryNodeViewportTransform":      {Exec: zeros},
		"GeometryNodeGizmoDial":              {Exec: zeros},
		"GeometryNodeGizmoLinear":            {Exec: zeros},
		"GeometryNodeGizmoTransform":         {Exec: zeros},
		"GeometryNodeSampleSoundFrequencies": {Exec: sampleSound},
		"GeometryNodeXPBDSolver":             {Exec: xpbdSolver},
	}
}

// zeros sets every output to the value a socket of its type holds when nothing sets it: zero, the identity rotation or matrix, or empty geometry.
func zeros(x *gn.Exec) error {
	for _, s := range x.Node.Outputs {
		x.Set(s.Identifier, gn.ZeroValue(s.Type))
	}
	return nil
}

var (
	errSound = errors.New("kiln does not decode sounds, so it cannot sample their frequencies")
	errXPBD  = errors.New("kiln evaluates the XPBD Solver only through a simulation's bake; bake the simulation in Blender")
)

func sampleSound(*gn.Exec) error { return errSound }

// xpbdSolver runs only where a simulation zone is stepped rather than read from its bake, which kiln does not solve.
func xpbdSolver(*gn.Exec) error { return errXPBD }
