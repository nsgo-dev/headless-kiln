// Package lottie writes Lottie animations (bodymovin JSON) as the Lottie Animation Community's format specification describes them (https://lottie.github.io/lottie-spec/1.0/, schema at https://github.com/lottie/lottie-spec/tree/main/schema), keeping to the part of it that lottie-web, lottie-android, lottie-ios and the Godot and Unity players all read: shape layers of groups, paths, ellipses, rectangles, fills, strokes, trim paths and transforms, and keyframes with bezier easing and hold keys. It imports only the standard library.
//
// The JSON is deterministic: keys are written in a fixed order and every number is rounded to four decimals.
package lottie

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
)

// Versions the animation declares: Version is bodymovin's "v", which players read to pick their parsing; SpecVersion is the specification's "ver", MMmmpp for 1.0.0.
const (
	Version     = "5.7.0"
	SpecVersion = 10000
)

// LayerShape is the layer type "ty" of a shape layer (spec: layers/shape-layer).
const LayerShape = 4

// Blend modes "bm" (spec: constants/blend-mode).
const (
	BlendNormal     = 0
	BlendMultiply   = 1
	BlendColorDodge = 6
	BlendHardLight  = 8
	BlendDifference = 10
	BlendAdd        = 16
)

// Line caps "lc" and joins "lj" (spec: constants/line-cap, constants/line-join).
const (
	CapButt   = 1
	CapRound  = 2
	JoinRound = 2
)

// FillNonZero is the fill rule "r" (spec: constants/fill-rule).
const FillNonZero = 1

// TrimParallel trims each path on its own, rather than all of a group's paths as one (spec: constants/trim-multiple-shapes).
const TrimParallel = 1

// Num is a number written rounded to four decimals, -0 as 0.
type Num float64

// MarshalJSON writes the rounded number, failing on NaN and infinities, which JSON cannot hold.
func (n Num) MarshalJSON() ([]byte, error) {
	v := float64(n)
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("lottie: %v is not a JSON number", v)
	}
	v = math.Round(v*1e4) / 1e4
	if v == 0 {
		v = 0
	}
	return strconv.AppendFloat(nil, v, 'f', -1, 64), nil
}

// Animation is the top-level object (spec: composition/animation). In and Out are frames, Out exclusive; Layers are listed top first.
type Animation struct {
	Name      string
	FrameRate float64
	In, Out   float64
	Width     int
	Height    int
	Layers    []Layer
}

type wireAnimation struct {
	V      string  `json:"v"`
	Ver    int     `json:"ver"`
	Name   string  `json:"nm,omitempty"`
	FR     Num     `json:"fr"`
	IP     Num     `json:"ip"`
	OP     Num     `json:"op"`
	W      int     `json:"w"`
	H      int     `json:"h"`
	DDD    int     `json:"ddd"`
	Assets []any   `json:"assets"`
	Layers []Layer `json:"layers"`
}

// Marshal writes the animation as compact JSON ending in a newline.
func (a *Animation) Marshal() ([]byte, error) {
	layers := a.Layers
	if layers == nil {
		layers = []Layer{}
	}
	return encode(wireAnimation{V: Version, Ver: SpecVersion, Name: a.Name, FR: Num(a.FrameRate), IP: Num(a.In), OP: Num(a.Out), W: a.Width, H: a.Height, Assets: []any{}, Layers: layers})
}

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// inner encodes a value nested in a MarshalJSON, without the newline.
func inner(v any) ([]byte, error) {
	b, err := encode(v)
	return bytes.TrimSuffix(b, []byte("\n")), err
}

// Layer is a shape layer (spec: layers/shape-layer) shown from frame In up to Out, its shapes listed top first. Index is the layer's "ind", unique in the animation.
type Layer struct {
	Index     int
	Name      string
	Transform Transform
	Blend     int
	Shapes    []Shape
	In, Out   float64
}

// MarshalJSON writes the layer with the keys lottie-ios requires of every layer (ddd, ind, sr, st, ao) besides the specification's.
func (l Layer) MarshalJSON() ([]byte, error) {
	shapes := l.Shapes
	if shapes == nil {
		shapes = []Shape{}
	}
	return inner(struct {
		DDD    int       `json:"ddd"`
		Ind    int       `json:"ind"`
		Ty     int       `json:"ty"`
		Name   string    `json:"nm"`
		SR     Num       `json:"sr"`
		KS     Transform `json:"ks"`
		AO     int       `json:"ao"`
		Shapes []Shape   `json:"shapes"`
		IP     Num       `json:"ip"`
		OP     Num       `json:"op"`
		ST     Num       `json:"st"`
		BM     int       `json:"bm"`
	}{Ind: l.Index, Ty: LayerShape, Name: l.Name, SR: 1, KS: l.Transform, Shapes: shapes, IP: Num(l.In), OP: Num(l.Out), BM: l.Blend})
}

// Transform is a layer's "ks" or, as a group's last item, its "tr" (spec: helpers/transform, shapes/transform): anchor and position in pixels, scale in percent, rotation in degrees clockwise and opacity from 0 to 100.
type Transform struct {
	Anchor, Position, Scale, Rotation, Opacity Prop
}

// Identity is the transform that leaves its contents in place, at opacity percent.
func Identity(opacity float64) Transform {
	return Transform{Anchor: Vector(0, 0), Position: Vector(0, 0), Scale: Vector(100, 100), Rotation: Value(0), Opacity: Value(opacity)}
}

type wireTransform struct {
	A Prop `json:"a"`
	P Prop `json:"p"`
	S Prop `json:"s"`
	R Prop `json:"r"`
	O Prop `json:"o"`
}

// MarshalJSON writes a layer's transform.
func (t Transform) MarshalJSON() ([]byte, error) {
	return inner(wireTransform{t.Anchor, t.Position, t.Scale, t.Rotation, t.Opacity})
}

// Shape is one item of a shape layer or group.
type Shape interface{ shapeType() string }

// typed writes a shape's fields after its "ty" and optional "nm".
func typed(ty, name string, fields any) ([]byte, error) {
	head, err := inner(struct {
		Ty   string `json:"ty"`
		Name string `json:"nm,omitempty"`
	}{ty, name})
	if err != nil {
		return nil, err
	}
	body, err := inner(fields)
	if err != nil {
		return nil, err
	}
	if len(body) <= 2 {
		return head, nil
	}
	return append(append(head[:len(head)-1], ','), body[1:]...), nil
}

// Group holds shapes, modifiers and styles that apply to the paths above them, listed top first, and its transform last (spec: shapes/group).
type Group struct {
	Name      string
	Items     []Shape
	Transform Transform
}

func (Group) shapeType() string { return "gr" }

// MarshalJSON writes the group with its transform as the last item.
func (g Group) MarshalJSON() ([]byte, error) {
	tr, err := typed("tr", "", wireTransform{g.Transform.Anchor, g.Transform.Position, g.Transform.Scale, g.Transform.Rotation, g.Transform.Opacity})
	if err != nil {
		return nil, err
	}
	items := make([]json.RawMessage, 0, len(g.Items)+1)
	for _, it := range g.Items {
		b, err := inner(it)
		if err != nil {
			return nil, err
		}
		items = append(items, b)
	}
	items = append(items, tr)
	return typed("gr", g.Name, struct {
		NP int               `json:"np"`
		It []json.RawMessage `json:"it"`
	}{len(items), items})
}

// Path is a bezier path whose Shape holds Bezier values (spec: shapes/path).
type Path struct {
	Name  string
	Shape Prop
}

func (Path) shapeType() string { return "sh" }

// MarshalJSON writes the path.
func (p Path) MarshalJSON() ([]byte, error) {
	return typed("sh", p.Name, struct {
		KS Prop `json:"ks"`
	}{p.Shape})
}

// Ellipse is an ellipse centred at Position, Size wide and high (spec: shapes/ellipse).
type Ellipse struct {
	Name           string
	Position, Size Prop
}

func (Ellipse) shapeType() string { return "el" }

// MarshalJSON writes the ellipse.
func (e Ellipse) MarshalJSON() ([]byte, error) {
	return typed("el", e.Name, struct {
		P Prop `json:"p"`
		S Prop `json:"s"`
	}{e.Position, e.Size})
}

// Rect is a rectangle centred at Position, Size wide and high, its corners rounded by Radius (spec: shapes/rectangle).
type Rect struct {
	Name                   string
	Position, Size, Radius Prop
}

func (Rect) shapeType() string { return "rc" }

// MarshalJSON writes the rectangle.
func (r Rect) MarshalJSON() ([]byte, error) {
	return typed("rc", r.Name, struct {
		P Prop `json:"p"`
		S Prop `json:"s"`
		R Prop `json:"r"`
	}{r.Position, r.Size, r.Radius})
}

// Fill paints the paths above it (spec: shapes/fill): Color holds RGBA from 0 to 1, Opacity is from 0 to 100.
type Fill struct {
	Name           string
	Color, Opacity Prop
}

func (Fill) shapeType() string { return "fl" }

// MarshalJSON writes the fill with the nonzero rule.
func (f Fill) MarshalJSON() ([]byte, error) {
	return typed("fl", f.Name, struct {
		O Prop `json:"o"`
		C Prop `json:"c"`
		R int  `json:"r"`
	}{f.Opacity, f.Color, FillNonZero})
}

// Stroke outlines the paths above it (spec: shapes/stroke) Width pixels wide, with round joins.
type Stroke struct {
	Name                  string
	Color, Opacity, Width Prop
	Cap                   int
}

func (Stroke) shapeType() string { return "st" }

// MarshalJSON writes the stroke.
func (s Stroke) MarshalJSON() ([]byte, error) {
	return typed("st", s.Name, struct {
		O  Prop `json:"o"`
		C  Prop `json:"c"`
		W  Prop `json:"w"`
		LC int  `json:"lc"`
		LJ int  `json:"lj"`
		ML Num  `json:"ml"`
	}{s.Opacity, s.Color, s.Width, s.Cap, JoinRound, 4})
}

// Trim keeps the part of each path above it from Start to End percent of its length, rotated by Offset degrees (spec: shapes/trim-path).
type Trim struct {
	Name               string
	Start, End, Offset Prop
}

func (Trim) shapeType() string { return "tm" }

// MarshalJSON writes the trim, trimming each path on its own.
func (t Trim) MarshalJSON() ([]byte, error) {
	return typed("tm", t.Name, struct {
		S Prop `json:"s"`
		E Prop `json:"e"`
		O Prop `json:"o"`
		M int  `json:"m"`
	}{t.Start, t.End, t.Offset, TrimParallel})
}

// Bezier is a path value (spec: values/bezier): vertices with their in and out tangents relative to them.
type Bezier struct {
	Closed   bool
	Vertices [][2]float64
	In, Out  [][2]float64
}

// Polyline is the path through pts with straight segments.
func Polyline(pts [][2]float64, closed bool) Bezier {
	zero := make([][2]float64, len(pts))
	return Bezier{Closed: closed, Vertices: pts, In: zero, Out: zero}
}

func nums2(v [][2]float64) [][2]Num {
	out := make([][2]Num, len(v))
	for i, p := range v {
		out[i] = [2]Num{Num(p[0]), Num(p[1])}
	}
	return out
}

// MarshalJSON writes the path value.
func (b Bezier) MarshalJSON() ([]byte, error) {
	if len(b.In) != len(b.Vertices) || len(b.Out) != len(b.Vertices) {
		return nil, fmt.Errorf("lottie: a bezier has %d vertices but %d in and %d out tangents", len(b.Vertices), len(b.In), len(b.Out))
	}
	return inner(struct {
		I [][2]Num `json:"i"`
		O [][2]Num `json:"o"`
		V [][2]Num `json:"v"`
		C bool     `json:"c"`
	}{nums2(b.In), nums2(b.Out), nums2(b.Vertices), b.Closed})
}

// Ease is the timing curve from a keyframe to the next, CSS's cubic-bezier(OutX, OutY, InX, InY): the keyframe's "o" handle and the "i" handle into the next (spec: properties/easing-handle).
type Ease struct{ OutX, OutY, InX, InY float64 }

// Linear is the straight timing curve.
var Linear = Ease{0, 0, 1, 1}

// Keyframe is a property's value at frame Time: Values for a number, vector or colour, Shape for a path. Ease leads to the next keyframe; Hold keeps the value until it instead.
type Keyframe struct {
	Time   float64
	Values []float64
	Shape  *Bezier
	Ease   Ease
	Hold   bool
}

// Prop is an animatable property (spec: properties/*-property): with no Keys, the Static value, a float64, []float64 or Bezier.
type Prop struct {
	Static any
	Keys   []Keyframe
}

// Value is a static number.
func Value(v float64) Prop { return Prop{Static: v} }

// Vector is a static vector or colour.
func Vector(v ...float64) Prop { return Prop{Static: v} }

// ShapeValue is a static path.
func ShapeValue(b Bezier) Prop { return Prop{Static: b} }

func nums(v []float64) []Num {
	out := make([]Num, len(v))
	for i, x := range v {
		out[i] = Num(x)
	}
	return out
}

type handle struct {
	X any `json:"x"`
	Y any `json:"y"`
}

// MarshalJSON writes "a" 0 with the static value or "a" 1 with the keyframes. The last keyframe carries no easing; a path's easing handles are numbers and every other property's one-element arrays, as bodymovin writes them.
func (p Prop) MarshalJSON() ([]byte, error) {
	if len(p.Keys) == 0 {
		var k any
		switch v := p.Static.(type) {
		case float64:
			k = Num(v)
		case []float64:
			k = nums(v)
		case Bezier:
			k = v
		default:
			return nil, fmt.Errorf("lottie: a static property holds %T", p.Static)
		}
		return inner(struct {
			A int `json:"a"`
			K any `json:"k"`
		}{0, k})
	}
	type wireKey struct {
		T Num     `json:"t"`
		S any     `json:"s"`
		O *handle `json:"o,omitempty"`
		I *handle `json:"i,omitempty"`
		H int     `json:"h,omitempty"`
	}
	keys := make([]wireKey, len(p.Keys))
	for i, k := range p.Keys {
		if i > 0 && !(k.Time > p.Keys[i-1].Time) {
			return nil, fmt.Errorf("lottie: keyframe times must increase, got %v after %v", k.Time, p.Keys[i-1].Time)
		}
		w := wireKey{T: Num(k.Time)}
		if k.Shape != nil {
			w.S = []Bezier{*k.Shape}
		} else {
			w.S = nums(k.Values)
		}
		switch {
		case i == len(p.Keys)-1:
		case k.Hold:
			w.H = 1
		case k.Shape != nil:
			w.O = &handle{Num(k.Ease.OutX), Num(k.Ease.OutY)}
			w.I = &handle{Num(k.Ease.InX), Num(k.Ease.InY)}
		default:
			w.O = &handle{[]Num{Num(k.Ease.OutX)}, []Num{Num(k.Ease.OutY)}}
			w.I = &handle{[]Num{Num(k.Ease.InX)}, []Num{Num(k.Ease.InY)}}
		}
		keys[i] = w
	}
	return inner(struct {
		A int       `json:"a"`
		K []wireKey `json:"k"`
	}{1, keys})
}
