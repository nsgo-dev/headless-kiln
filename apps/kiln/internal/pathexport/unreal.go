package pathexport

import (
	_ "embed"
	"strings"
)

// UnrealAxes is Unreal's frame: its glTF importer swaps glTF's Y and Z into its left-handed Z-up space and imports metres as centimetres.
const UnrealAxes = "Unreal: left-handed, Z up, centimetres; glTF Y and Z swapped (Unreal's glTF importer)"

func unrealVec(v [3]float64) [3]float64 { return [3]float64{v[0] * 100, v[2] * 100, v[1] * 100} }

func unrealDir(v [3]float64) [3]float64 { return [3]float64{v[0], v[2], v[1]} }

// unrealPoint is a USplineComponent point. Unreal evaluates a segment as the cubic Hermite FMath::CubicInterp(P0, LeaveTangent, P1, ArriveTangent) over the spline's unit input-key step (Core/Public/Math/InterpCurve.h:369 and UnrealMathUtility.h:1225-1231 in Unreal Engine 5.4), so its tangents are three times the Bezier handles: arrive -3 In, leave 3 Out.
type unrealPoint struct {
	Position      [3]float64 `json:"position"`
	ArriveTangent [3]float64 `json:"arriveTangent"`
	LeaveTangent  [3]float64 `json:"leaveTangent"`
	// Up is the point's up vector, which SetUpVectorAtSplinePoint turns into its rotation.
	Up [3]float64 `json:"up"`
	// Scale is the point's scale along, across and up the spline.
	Scale [3]float64 `json:"scale"`
	// Type is linear or curve (CurveCustomTangent).
	Type   string      `json:"type"`
	Width  float64     `json:"width,omitempty"`
	Target *[3]float64 `json:"target,omitempty"`
}

type unrealSpline struct {
	Name       string               `json:"name"`
	Closed     bool                 `json:"closed"`
	Attributes map[string]string    `json:"attributes"`
	Points     []unrealPoint        `json:"points"`
	Data       map[string][]float64 `json:"data"`
}

type unrealDoc struct {
	Name    string         `json:"name"`
	Source  string         `json:"source"`
	Axes    string         `json:"axes"`
	Folder  string         `json:"folder"`
	Splines []unrealSpline `json:"splines"`
}

// unrealFiles write each path as USplineComponent points in Unreal's frame, with the script that places one actor per path.
func unrealFiles(set *Set, stem string) ([]File, error) {
	doc := unrealDoc{Name: set.Name, Source: set.Source, Axes: UnrealAxes, Folder: "Kiln/" + identifier(set.Name) + "_paths"}
	for i := range set.Paths {
		p := &set.Paths[i]
		sp := unrealSpline{Name: p.Name, Closed: p.Closed, Attributes: map[string]string{}, Data: map[string][]float64{}}
		for k, v := range p.Attrs {
			sp.Attributes[k] = v
		}
		for k, pt := range p.Points {
			s := round6(scaleOf(pt))
			typ := "curve"
			if p.Mode(k) == ModeLinear {
				typ = "linear"
			}
			u := unrealPoint{
				Position:      round3v(unrealVec(pt.Pos)),
				ArriveTangent: round3v(unrealVec(scale(pt.In, -3))),
				LeaveTangent:  round3v(unrealVec(scale(pt.Out, 3))),
				Up:            round3v(unrealDir(p.UpAt(k, p.Tangent(k)))),
				Scale:         [3]float64{1, s, s},
				Type:          typ,
				Width:         round6(pt.Width * 100),
			}
			if pt.Target != nil {
				t := round3v(unrealVec(*pt.Target))
				u.Target = &t
			}
			sp.Points = append(sp.Points, u)
		}
		for _, key := range p.DataKeys() {
			vals := make([]float64, len(p.Points))
			for k, pt := range p.Points {
				vals[k] = round6(pt.Data[key])
			}
			sp.Data[key] = vals
		}
		doc.Splines = append(doc.Splines, sp)
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	script := strings.NewReplacer("__NAME__", set.Name, "__JSON__", stem+".unreal.json").Replace(unrealScript)
	return []File{{Name: stem + ".unreal.json", Data: data}, {Name: stem + ".unreal.py", Data: []byte(script)}}, nil
}

// unrealScript is the editor script written beside the Unreal JSON, following kiln export -sequence's: it reads the .json with its own stem unless given one, and places an actor per path whose root is a SplineComponent added through SubobjectDataSubsystem, as kiln export -level adds instanced meshes.
//
//go:embed unreal.py
var unrealScript string
