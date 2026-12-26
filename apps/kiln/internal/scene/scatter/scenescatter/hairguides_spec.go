package scenescatter

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// HairGuidesFormat describes the kiln gen mesh haircard -guides file, reflected from the Go types ParseHairGuides decodes, for kiln spec hairguides.
func HairGuidesFormat() (*formspec.Format, error) {
	point, _, err := formspec.FromStruct(reflect.TypeFor[CurveControlPoint](), formspec.StructOptions{
		Name: func(string) string { return "Point" },
		Notes: map[string]formspec.Note{
			"CurveControlPoint.pos": {Required: true, Unit: "m"},
		},
	})
	if err != nil {
		return nil, err
	}
	names := map[string]string{"HairGuideFile": "File", "CurveMeshSpec": "Guide"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[HairGuideFile](), formspec.StructOptions{
		Name: func(n string) string { return names[n] },
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[CurveControlPoint](): formspec.AnyOf(formspec.Vec(formspec.Num(), 3), formspec.Ref(point)),
		},
		Notes: map[string]formspec.Note{
			"HairGuideFile.guides": {Required: true, Doc: "1.." + strconv.Itoa(MaxHairGuides)},
			"CurveMeshSpec.spline": {Default: CurveSplineCatmullRom, Enum: []string{CurveSplineCatmullRom, CurveSplineBezier, CurveSplinePolyline, CurveSplineNURBS}},
			"CurveMeshSpec.points": {Required: true, Doc: "root on the head first, tip last; at least 2"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "hairguides",
		Title: "kiln hairguides: *.guides.yaml, guide curves hair cards grow along, with child strands between them; build with kiln gen mesh haircard -guides <file> -o out.glb",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, vN N numbers, [t] list. ! required, =default. Metres, +Y up.",
			"A guide is a *.curve.yaml document (kiln spec curve) of which only the centre line drawn root to tip matters; its profile and material keys are accepted and unused.",
		},
		Root:    root,
		Example: hairGuidesExample,
	}, nil
}

const hairGuidesExample = `guides:
  - points: [[0, 0.112, 0.02], [0, 0.2, -0.04], [0, 0.18, -0.16]]
  - spline: bezier
    points:
      - [0.05, 0.1, 0]
      - {pos: [0.15, 0.06, -0.08], handleIn: [0.14, 0.12, -0.04]}
`
