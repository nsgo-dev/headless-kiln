package sceneimport

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendhair"
)

// curves makes the drawable of Curves object o, and false when none of its curves are drawn. Its Geometry Nodes modifiers are evaluated first, as on a mesh, and what they make beside curves is drawn as on a mesh object (blendImport.geometryNodesDraws). Blender's glTF exporter writes a Curves object as an empty node; kiln writes its curves at the points Blender evaluates them to (blendhair.Evaluate) as a LINES primitive, joining each curve's points in order and a cyclic curve's last point to its first. As for a point cloud, the radius is written as _RADIUS, every other attribute as a custom attribute named in upper case with an underscore before it, curve attributes given to each point of their curve, and the colour attribute the object's material reads, else the first, as COLOR_0.
func (bi *blendImport) curves(o *blend.Object) (ixDraw, bool) {
	for _, a := range o.Curves.Attributes {
		if a.Type == "string" {
			bi.bd.drop("attribute", o.Name, fmt.Sprintf("the string attribute %s is left out: glTF has no type for it", a.Name))
		}
	}
	m := bi.modifiedMeshes[o]
	if m == nil {
		m = bi.modified(o)
		bi.modifiedMeshes[o] = m
	}
	c := m.Curves
	if c == nil || len(c.Positions) == 0 {
		return ixDraw{}, false
	}
	e := blendhair.Evaluate(c)
	if n := e.Skipped[blend.CurveBezier] + e.Skipped[blend.CurveNURBS]; n > 0 {
		bi.bd.drop("curves", o.Name, fmt.Sprintf("%d Bézier and %d NURBS curves are left out: kiln evaluates Catmull-Rom and poly curves", e.Skipped[blend.CurveBezier], e.Skipped[blend.CurveNURBS]))
	}
	if len(e.Positions) == 0 {
		return ixDraw{}, false
	}
	if slices.ContainsFunc(o.Materials, func(mt *blend.Material) bool { return mt != nil }) {
		// NSGo Game draws glTF lines with their material, but its ExportGLB writes no lines to hang one from (https://github.com/nsgo-dev/nsgo-game/issues/4867).
		bi.bd.drop("material", o.Name, "the curves' material is left out of their glTF lines")
	}
	ip := bi.glPoints(o, pointMesh(&blend.PointCloud{Name: c.Name, Positions: e.Positions, Radius: e.Radius, Attributes: e.Attributes, Materials: c.Materials}))
	ip.lines, ip.curves = []uint32{}, len(e.Source)
	for k := range e.Source {
		lo, hi := uint32(e.Offsets[k]), uint32(e.Offsets[k+1])
		for i := lo; i+1 < hi; i++ {
			ip.lines = append(ip.lines, i, i+1)
		}
		if e.Cyclic[k] && hi-lo > 2 {
			ip.lines = append(ip.lines, hi-1, lo)
		}
	}
	return ixDraw{points: ip}, true
}
