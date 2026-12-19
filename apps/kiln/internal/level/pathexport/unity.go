package pathexport

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"math"
	"strings"
)

// UnityAxes is Unity's frame: glTFast and UnityGLTF import glTF with X mirrored.
const UnityAxes = "Unity: left-handed, Y up, metres; glTF X mirrored (glTFast, UnityGLTF)"

// unityKnot is a BezierKnot of the Splines package: its tangents are in the knot's own space, which Rotation turns into the spline's (BezierKnot.Transform and Spline.InsertOnCurve in com.unity.splines 2.8.4, Runtime/BezierKnot.cs and Runtime/Spline.cs).
type unityKnot struct {
	Position   [3]float64 `json:"position"`
	TangentIn  [3]float64 `json:"tangentIn"`
	TangentOut [3]float64 `json:"tangentOut"`
	// Rotation is a quaternion x, y, z, w: the knot's +Z along the path, +Y its up.
	Rotation [4]float64 `json:"rotation"`
	// Mode is a TangentMode name: Continuous for smooth points, Broken and Linear.
	Mode string `json:"mode"`
}

type unityValues struct {
	Key    string    `json:"key"`
	Values []float64 `json:"values"`
}

type unityAttr struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type unitySpline struct {
	Name       string        `json:"name"`
	Closed     bool          `json:"closed"`
	Knots      []unityKnot   `json:"knots"`
	Data       []unityValues `json:"data"`
	Targets    []float64     `json:"targets,omitempty"`
	Attributes []unityAttr   `json:"attributes"`
}

type unityDoc struct {
	Name    string        `json:"name"`
	Source  string        `json:"source"`
	Axes    string        `json:"axes"`
	Splines []unitySpline `json:"splines"`
}

func unityVec(v [3]float64) [3]float64 { return [3]float64{-v[0], v[1], v[2]} }

func round3v(v [3]float64) [3]float64 { return [3]float64{round6(v[0]), round6(v[1]), round6(v[2])} }

// unityFiles write each path as a spline of the Splines package in Unity's frame, with its width, scale and data as float SplineData keyed by knot index and the script that builds them.
func unityFiles(set *Set, stem string) ([]File, error) {
	doc := unityDoc{Name: set.Name, Source: set.Source, Axes: UnityAxes}
	for i := range set.Paths {
		p := &set.Paths[i]
		sp := unitySpline{Name: p.Name, Closed: p.Closed, Data: []unityValues{}, Attributes: []unityAttr{}}
		for k := range p.Points {
			sp.Knots = append(sp.Knots, unityKnotOf(p, k))
		}
		values := func(key string, get func(Point) float64) {
			v := unityValues{Key: key}
			for _, pt := range p.Points {
				v.Values = append(v.Values, round6(get(pt)))
			}
			sp.Data = append(sp.Data, v)
		}
		if p.HasWidth() {
			values("width", func(pt Point) float64 { return pt.Width })
		}
		values("scale", scaleOf)
		for _, key := range p.DataKeys() {
			values(key, func(pt Point) float64 { return pt.Data[key] })
		}
		if p.HasTarget() {
			for _, pt := range p.Points {
				t := round3v(unityVec(targetOf(pt)))
				sp.Targets = append(sp.Targets, t[:]...)
			}
		}
		for _, k := range p.AttrKeys() {
			sp.Attributes = append(sp.Attributes, unityAttr{Key: k, Value: p.Attrs[k]})
		}
		doc.Splines = append(doc.Splines, sp)
	}
	data, err := encodeJSON(doc)
	if err != nil {
		return nil, err
	}
	jsonName := stem + ".unity.json"
	script := strings.NewReplacer("__NAME__", set.Name, "__JSON__", jsonName, "__CLASS__", "KilnPaths_"+identifier(set.Name)).Replace(unityScript)
	return []File{{Name: jsonName, Data: data}, {Name: stem + ".unity.cs", Data: []byte(script)}}, nil
}

// unityKnotOf is point k in Unity's frame: Rotation is Quaternion.LookRotation of the path's direction and up, and the handles are turned into the knot's space by its inverse.
func unityKnotOf(p *Path, k int) unityKnot {
	t := p.Tangent(k)
	up := p.UpAt(k, t)
	q := lookRotation(unityVec(t), unityVec(up))
	inv := [4]float64{-q[0], -q[1], -q[2], q[3]}
	pt := p.Points[k]
	mode := map[Mode]string{ModeSmooth: "Continuous", ModeBroken: "Broken", ModeLinear: "Linear"}[p.Mode(k)]
	return unityKnot{
		Position:   round3v(unityVec(pt.Pos)),
		TangentIn:  round3v(quatRotate(inv, unityVec(pt.In))),
		TangentOut: round3v(quatRotate(inv, unityVec(pt.Out))),
		Rotation:   [4]float64{round6(q[0]), round6(q[1]), round6(q[2]), round6(q[3])},
		Mode:       mode,
	}
}

// lookRotation is Unity.Mathematics' quaternion.LookRotation(forward, up): the rotation whose matrix has columns cross(up, forward) normalized, the cross of forward with that, and forward.
func lookRotation(forward, up [3]float64) [4]float64 {
	z := norm(forward)
	x := norm(cross(up, z))
	y := cross(z, x)
	return quatFromBasis(x, y, z)
}

// quatFromBasis is the unit quaternion x, y, z, w of the rotation matrix with columns x, y and z (Shepperd's method).
func quatFromBasis(x, y, z [3]float64) [4]float64 {
	m00, m11, m22 := x[0], y[1], z[2]
	var q [4]float64
	switch tr := m00 + m11 + m22; {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = [4]float64{(y[2] - z[1]) / s, (z[0] - x[2]) / s, (x[1] - y[0]) / s, s / 4}
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1+m00-m11-m22) * 2
		q = [4]float64{s / 4, (y[0] + x[1]) / s, (z[0] + x[2]) / s, (y[2] - z[1]) / s}
	case m11 > m22:
		s := math.Sqrt(1+m11-m00-m22) * 2
		q = [4]float64{(y[0] + x[1]) / s, s / 4, (z[1] + y[2]) / s, (z[0] - x[2]) / s}
	default:
		s := math.Sqrt(1+m22-m00-m11) * 2
		q = [4]float64{(z[0] + x[2]) / s, (z[1] + y[2]) / s, s / 4, (x[1] - y[0]) / s}
	}
	if q[3] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	return q
}

// quatRotate turns v by the unit quaternion q (x, y, z, w).
func quatRotate(q [4]float64, v [3]float64) [3]float64 {
	u := [3]float64{q[0], q[1], q[2]}
	t := scale(cross(u, v), 2)
	return add(add(v, scale(t, q[3])), cross(u, t))
}

func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// unityScript is the editor script written beside the Unity JSON. It finds its own folder through CallerFilePath, as kiln spawns' script does, and builds one GameObject with a SplineContainer per path under <name>_paths, adding each knot with Spline.Add(BezierKnot, TangentMode), so a Continuous knot keeps its handles' lengths, and each data key as SplineData<float> with PathIndexUnit.Knot through Spline.GetOrCreateFloatData (com.unity.splines 2.3 and later). #if UNITY_EDITOR lets the file sit outside an Editor folder.
//
//go:embed unity.cs
var unityScript string
