// Package gncurve evaluates the curve nodes of Blender's geometry nodes on the curves component: the curve primitives (Curve Line, Circle, Arc, Bezier Segment, Quadrilateral, Quadratic Bezier, Spiral and Star), Curve to Mesh, Curve to Points, Sample Curve, Reverse, Resample, Subdivide, Trim and Fillet Curve, Points to Curves, Mesh to Curve, Edge Paths to Curves, the curve topology inputs, the normals of curves, Set Spline Type, the handle nodes, the curve inputs, the spline setters, Fill Curve, Interpolate Curves, Deform Curves on Surface as a mesh object's modifier leaves curves, and String to Curves, whose text package blendtext lays out, its curves evaluated as Blender's curve geometry evaluates them through package blendcurve.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_curve_fixtures.py, make_spline_fixtures.py, make_frame_fixtures.py, make_edit_fixtures.py, make_fillet_fixtures.py make_topology_fixtures.py, make_text_curve_fixtures.py, make_interp_fixtures.py, make_fill_fixtures.py and make_passthrough_fixtures.py, without reference to Blender's source code.
package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	index := func(key string) map[string]gn.Implicit { return map[string]gn.Implicit{key: gn.ImplicitIndex} }
	return gn.Registry{
		"GeometryNodeCurvePrimitiveLine":          {Exec: curveLine},
		"GeometryNodeStringToCurves":              {Exec: stringToCurves},
		"GeometryNodeCurvePrimitiveCircle":        {Exec: curveCircle},
		"GeometryNodeCurveArc":                    {Exec: curveArc},
		"GeometryNodeCurvePrimitiveBezierSegment": {Exec: bezierSegment},
		"GeometryNodeCurvePrimitiveQuadrilateral": {Exec: quadrilateral},
		"GeometryNodeCurveQuadraticBezier":        {Exec: quadraticBezier},
		"GeometryNodeCurveSpiral":                 {Exec: spiral},
		"GeometryNodeCurveStar":                   {Exec: star},
		"GeometryNodeCurveToMesh":                 {Exec: curveToMesh},
		"GeometryNodeInputSplineResolution":       {Exec: splineResolution},
		"GeometryNodeInputSplineCyclic":           {Exec: namedInput("Cyclic", "cyclic", gn.TBool)},
		"GeometryNodeInputCurveTilt":              {Exec: namedInput("Tilt", "tilt", gn.TFloat)},
		"GeometryNodeInputCurveHandlePositions":   {Exec: handlePositions},
		"GeometryNodeCurveEndpointSelection":      {Exec: endpointSelection},
		"GeometryNodeCurveHandleTypeSelection":    {Exec: handleTypeSelection},
		"GeometryNodeSplineLength":                {Exec: splineLength},
		"GeometryNodeSplineParameter":             {Exec: splineParameter},
		"GeometryNodeInputTangent":                {Exec: tangent},
		"GeometryNodeCurveLength":                 {Exec: curveLength},
		"GeometryNodeSetCurveRadius":              {Exec: setCurveRadius},
		"GeometryNodeSetCurveTilt":                {Exec: setCurveTilt},
		"GeometryNodeSetSplineCyclic":             {Exec: setSplineCyclic},
		"GeometryNodeSetSplineResolution":         {Exec: setSplineResolution},
		"GeometryNodeSetNURBSOrder":               {Exec: setNURBSOrder},
		"GeometryNodeSetNURBSWeight":              {Exec: setNURBSWeight},
		"GeometryNodeCurveSetHandles":             {Exec: setHandleType},
		"GeometryNodeSetCurveHandlePositions":     {Exec: setHandlePositions},
		"GeometryNodeCurveSplineType":             {Exec: setSplineType},
		"GeometryNodeSetCurveNormal":              {Exec: setCurveNormal},
		"GeometryNodeCurveToPoints":               {Exec: curveToPoints},
		"GeometryNodeSampleCurve":                 {Exec: sampleCurve},
		"GeometryNodeReverseCurve":                {Exec: reverseCurve},
		"GeometryNodeResampleCurve":               {Exec: resampleCurve},
		"GeometryNodeInterpolateCurves":           {Exec: interpolateCurves},
		"GeometryNodeFillCurve":                   {Exec: fillCurve},
		"GeometryNodeDeformCurvesOnSurface":       {Exec: deformCurvesOnSurface},
		"GeometryNodeSubdivideCurve":              {Exec: subdivideCurve},
		"GeometryNodeTrimCurve":                   {Exec: trimCurve},
		"GeometryNodeFilletCurve":                 {Exec: filletCurve},
		"GeometryNodeCurveOfPoint":                {Exec: curveOfPoint, Implicit: index("Point Index")},
		"GeometryNodePointsOfCurve":               {Exec: pointsOfCurve, Implicit: index("Curve Index")},
		"GeometryNodeOffsetPointInCurve":          {Exec: offsetPointInCurve, Implicit: index("Point Index")},
		"GeometryNodePointsToCurves":              {Exec: pointsToCurves},
		"GeometryNodeMeshToCurve":                 {Exec: meshToCurve},
		"GeometryNodeEdgePathsToCurves":           {Exec: edgePathsToCurves},
	}
}

// v3 is a vector in float64, in which the nodes compute.
type v3 [3]float64

func (a v3) add(b v3) v3        { return v3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a v3) sub(b v3) v3        { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a v3) scale(s float64) v3 { return v3{a[0] * s, a[1] * s, a[2] * s} }
func (a v3) dot(b v3) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a v3) cross(b v3) v3 {
	return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a v3) length() float64 { return math.Sqrt(a.dot(a)) }
func (a v3) normalized() v3 {
	if l := a.length(); l > 0 {
		return a.scale(1 / l)
	}
	return v3{}
}
func (a v3) vec() gn.Vec3 { return gn.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])} }

func of(v gn.Vec3) v3 { return v3{float64(v.X), float64(v.Y), float64(v.Z)} }

// rotate turns v about the unit axis by angle radians.
func rotate(v, axis v3, angle float64) v3 {
	c, s := math.Cos(angle), math.Sin(angle)
	return v.scale(c).add(axis.cross(v).scale(s)).add(axis.scale(axis.dot(v) * (1 - c)))
}

func single(x *gn.Exec, key string, t gn.Type) (*gn.Array, error) { return x.Single(key, t) }

func vecIn(x *gn.Exec, key string) (v3, error) {
	a, err := x.Single(key, gn.TVector)
	if err != nil {
		return v3{}, err
	}
	return of(a.Vec(0)), nil
}

func floatIn(x *gn.Exec, key string) (float64, error) {
	a, err := x.Single(key, gn.TFloat)
	if err != nil {
		return 0, err
	}
	return float64(a.F[0]), nil
}

func intIn(x *gn.Exec, key string) (int, error) {
	a, err := x.Single(key, gn.TInt)
	if err != nil {
		return 0, err
	}
	return int(a.I[0]), nil
}

// resolutionIn is intIn for an input that gives the number of points the node makes.
func resolutionIn(x *gn.Exec, key string) (int, error) {
	n, err := intIn(x, key)
	if err == nil {
		err = blend.CheckSize("points", n)
	}
	return n, err
}

func boolIn(x *gn.Exec, key string) (bool, error) {
	a, err := x.Single(key, gn.TBool)
	if err != nil {
		return false, err
	}
	return a.B[0], nil
}
