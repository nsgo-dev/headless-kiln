package scenescatter

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// CurveFormat describes the *.curve.yaml file, reflected from the Go types ParseCurveSpec decodes, for kiln spec curve.
func CurveFormat() (*formspec.Format, error) {
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	// A control point decodes itself from a bare [x, y, z] or a mapping, so its mapping is reflected on its own.
	point, _, err := formspec.FromStruct(reflect.TypeFor[CurveControlPoint](), formspec.StructOptions{
		Name: func(string) string { return "Point" },
		Notes: map[string]formspec.Note{
			"CurveControlPoint.pos":       {Required: true, Unit: "m"},
			"CurveControlPoint.radius":    {Default: "1", Doc: "profile scale here, >= 0"},
			"CurveControlPoint.weight":    {Default: "1", Doc: "nurbs pull, > 0"},
			"CurveControlPoint.tilt":      {Unit: "deg", Doc: "roll about the curve here"},
			"CurveControlPoint.handleIn":  {Unit: "m", Doc: "bezier handle position; default smooth"},
			"CurveControlPoint.handleOut": {Unit: "m", Doc: "bezier handle position; default smooth"},
		},
	})
	if err != nil {
		return nil, err
	}
	root, _, err := formspec.FromStruct(reflect.TypeFor[CurveMeshSpec](), formspec.StructOptions{
		Name: func(string) string { return "File" },
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[CurveControlPoint](): formspec.AnyOf(formspec.Vec(formspec.Num(), 3), formspec.Ref(point)),
		},
		Notes: map[string]formspec.Note{
			"CurveMeshSpec.name":            {Doc: "mesh name; default the file's stem"},
			"CurveMeshSpec.spline":          {Default: CurveSplineCatmullRom, Enum: []string{CurveSplineCatmullRom, CurveSplineBezier, CurveSplinePolyline, CurveSplineNURBS}},
			"CurveMeshSpec.profile":         {Default: CurveProfileCircle, Enum: []string{CurveProfileCircle, CurveProfileRect, CurveProfileRibbon, CurveProfileCustom}, Doc: "cross-section swept along the curve"},
			"CurveMeshSpec.radius":          {Default: num(DefaultCurveRadius), Unit: "m", Doc: "circle"},
			"CurveMeshSpec.width":           {Default: num(DefaultCurveWidth), Unit: "m", Doc: "rect and ribbon"},
			"CurveMeshSpec.height":          {Default: num(DefaultCurveHeight), Unit: "m", Doc: "rect"},
			"CurveMeshSpec.segments":        {Default: strconv.Itoa(DefaultCurveSegments), Doc: "samples per span; 1 for a polyline without sag"},
			"CurveMeshSpec.profileSegments": {Default: strconv.Itoa(DefaultCurveProfileSegments), Doc: "circle sides, >= 3"},
			"CurveMeshSpec.order":           {Default: strconv.Itoa(DefaultCurveNURBSOrder), Doc: "nurbs order 2.." + strconv.Itoa(MaxCurveNURBSOrder) + ", one more than the degree"},
			"CurveMeshSpec.endpoint":        {Doc: "open nurbs reaches its first and last points"},
			"CurveMeshSpec.taper":           {Default: "1", Doc: "profile scale at the end, from 1 at the start"},
			"CurveMeshSpec.taperCurve":      {Doc: "[t, scale] keys over arc length 0..1, t increasing, times taper and point radius"},
			"CurveMeshSpec.twist":           {Unit: "deg", Doc: "roll added from start to end"},
			"CurveMeshSpec.sag":             {Unit: "m", Doc: "catenary droop along -Y between points; not with nurbs"},
			"CurveMeshSpec.closed":          {Doc: "loop, needs 3 points"},
			"CurveMeshSpec.caps":            {Doc: "cap open ends; default all but ribbon"},
			"CurveMeshSpec.doubleSided":     {Doc: "default ribbon only"},
			"CurveMeshSpec.uvScale":         {Default: "1", Doc: "V repeats per metre of arc length"},
			"CurveMeshSpec.vertexColorT":    {Doc: "write arc length 0..1 to vertex colour R, profile u to G"},
			"CurveMeshSpec.color":           {Default: "'" + DefaultCurveColor + "'"},
			"CurveMeshSpec.roughness":       {Default: num(DefaultCurveRoughness), Doc: "0..1"},
			"CurveMeshSpec.metallic":        {Doc: "0..1"},
			"CurveMeshSpec.material":        {Doc: "material name written to the mesh; default unnamed"},
			"CurveMeshSpec.profileClosed":   {Doc: "custom; default with 3 or more points"},
			"CurveMeshSpec.profilePoints":   {Unit: "m", Doc: "custom cross-section [x, y], at least 2"},
			"CurveMeshSpec.points":          {Required: true, Doc: "at least 2: [x, y, z] or a mapping"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "curve",
		Title: "kiln curve: *.curve.yaml, splines a bevel profile is swept along into a mesh; build with kiln curve <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required, =default. Metres, +Y up.",
			"Command-line flags of kiln curve override the file's keys. kiln pathexport, kiln splineik -curve and kiln gen mesh haircard -guides read the same curves.",
		},
		Root:    root,
		Example: curveExample,
	}, nil
}

const curveExample = `name: cable
spline: catmull-rom
radius: 0.03
sag: 0.2
points:
  - [0, 2, 0]
  - {pos: [2, 2, 0], radius: 1.5, tilt: 20}
  - [4, 1.5, 1]
`
