package geonodes

import (
	"cmp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
)

// The names of a colour ramp's settings, each at the number a file stores.
var (
	rampModes  = []string{"LINEAR", "EASE", "B_SPLINE", "CARDINAL", "CONSTANT"}
	rampColors = []string{"RGB", "HSV", "HSL"}
	rampHues   = []string{"NEAR", "FAR", "CW", "CCW"}
	rampKeys   = []string{"interpolation", "color_mode", "hue_interpolation", "stops"}
)

// maxStops is how many stops a colour ramp holds.
const maxStops = 32

// ramp reads the ramp of a Color Ramp node: its stops, each [position, color], from black to white when y is nil.
func (n *node) ramp(y *yaml.Node) error {
	what := "node " + n.name + " ramp"
	stops := []blendfunc.RampStop{{Pos: 0, Color: blendfunc.Color{A: 1}}, {Pos: 1, Color: blendfunc.Color{R: 1, G: 1, B: 1, A: 1}}}
	kind := [3]float64{}
	if y = deref(y); y != nil {
		list := y
		if y.Kind == yaml.MappingNode {
			ks, err := pairs(y, what, rampKeys...)
			if err != nil {
				return err
			}
			list = find(ks, "stops")
			for i, names := range [][]string{rampModes, rampColors, rampHues} {
				v := find(ks, rampKeys[i])
				if v == nil {
					continue
				}
				k := slices.Index(names, v.Value)
				if k < 0 {
					return n.fails(v, "ramp %s is one of %s", rampKeys[i], strings.Join(names, ", "))
				}
				kind[i] = float64(k)
			}
		}
		if list == nil || list.Kind != yaml.SequenceNode || len(list.Content) == 0 || len(list.Content) > maxStops {
			return n.fails(y, "ramp is a list of 1 to %d stops, each [position, color], such as [[0, '#000000'], [1, '#ffffff']]", maxStops)
		}
		stops = nil
		for _, s := range list.Content {
			if s = deref(s); s.Kind != yaml.SequenceNode || len(s.Content) != 2 {
				return n.fails(s, "a ramp's stop is [position, color]")
			}
			pos, ok := number(s.Content[0])
			if !ok || pos < 0 || pos > 1 {
				return n.fails(s, "a ramp's position is from 0 to 1")
			}
			c, err := colorOf(s.Content[1], what)
			if err != nil {
				return err
			}
			stops = append(stops, blendfunc.RampStop{Pos: float32(pos), Color: blendfunc.Color{R: float32(c[0]), G: float32(c[1]), B: float32(c[2]), A: float32(c[3])}})
		}
	}
	recs := make([]*record, maxStops)
	for i := range recs {
		var s blendfunc.RampStop
		if i < len(stops) {
			s = stops[i]
		}
		recs[i] = (&record{typ: "CBData"}).num("r", "float", float64(s.Color.R)).num("g", "float", float64(s.Color.G)).num("b", "float", float64(s.Color.B)).num("a", "float", float64(s.Color.A)).num("pos", "float", float64(s.Pos))
	}
	if err := n.storage.at("tot", cell{ctype: "short", val: float64(len(stops))}); err != nil {
		return err
	}
	n.storage.set("data", "CBData", insides{recs}).num("ipotype", "char", kind[0]).num("color_mode", "char", kind[1]).num("ipotype_hue", "char", kind[2])
	return nil
}

// curveNames are the curves of each curve node in the order a file stores them.
var curveNames = map[string][]string{"ShaderNodeFloatCurve": {"value"}, "ShaderNodeVectorCurve": {"x", "y", "z"}, "ShaderNodeRGBCurve": {"r", "g", "b", "all"}}

var handleNames = map[string]blendfunc.CurveHandle{"auto": blendfunc.CurveHandleAuto, "vector": blendfunc.CurveHandleVector, "auto_clamped": blendfunc.CurveHandleAutoClamped}

// curves reads the curves of a curve node: a list of points for one with a single curve, else a mapping of them by name, those left out straight.
func (n *node) curves(y *yaml.Node) error {
	names := curveNames[n.typ.ID]
	pts := make([]*yaml.Node, len(names))
	on := [2]bool{true, true}
	if y = deref(y); y != nil {
		if y.Kind == yaml.SequenceNode && len(names) == 1 {
			pts[0] = y
		} else {
			ks, err := pairs(y, "node "+n.name+" curves", append(slices.Clone(names), "extend", "clip")...)
			if err != nil {
				return err
			}
			for i, name := range names {
				pts[i] = find(ks, name)
			}
			for i, key := range []string{"extend", "clip"} {
				if v := find(ks, key); v != nil {
					if on[i], err = boolOf(v, "node "+n.name+" curves "+key); err != nil {
						return err
					}
				}
			}
		}
	}
	low := 0.0
	if n.typ.ID == "ShaderNodeVectorCurve" {
		low = -1
	}
	cms := make([]*record, 4)
	for i := range cms {
		cms[i] = &record{typ: "CurveMap"}
		if i >= len(names) {
			continue
		}
		list := [][3]float64{{low, low}, {1, 1}}
		if p := deref(pts[i]); p != nil {
			if p.Kind != yaml.SequenceNode || len(p.Content) < 2 {
				return n.fails(p, "the curve %s is a list of two or more points [x, y]", names[i])
			}
			list = nil
			for _, q := range p.Content {
				q = deref(q)
				h := blendfunc.CurveHandleAuto
				if q.Kind == yaml.SequenceNode && len(q.Content) == 3 {
					k, ok := handleNames[q.Content[2].Value]
					if !ok {
						return n.fails(q, "a curve's point ends in auto, vector or auto_clamped, not %q", q.Content[2].Value)
					}
					h = k
					q = &yaml.Node{Kind: yaml.SequenceNode, Line: q.Line, Content: q.Content[:2]}
				}
				if q.Kind != yaml.SequenceNode {
					return n.fails(q, "a curve's point is [x, y]")
				}
				v, err := numbersOf(q, 2, 2, "node "+n.name+" curve "+names[i])
				if err != nil {
					return err
				}
				list = append(list, [3]float64{v[0], v[1], float64(h)})
			}
			slices.SortStableFunc(list, func(a, b [3]float64) int { return cmp.Compare(a[0], b[0]) })
		}
		var recs []*record
		for _, p := range list {
			recs = append(recs, (&record{typ: "CurveMapPoint"}).num("x", "float", p[0]).num("y", "float", p[1]).num("flag", "short", p[2]))
		}
		cms[i].num("totpoint", "short", float64(len(recs))).set("curve", "CurveMapPoint", rowOf{recs})
	}
	flag := 0.0
	if on[0] {
		flag += blendfunc.CurveMappingExtrapolate
	}
	if on[1] {
		flag += blendfunc.CurveMappingClip
	}
	n.storage.set("cm", "CurveMap", insides{cms})
	return n.storage.at("flag", cell{ctype: "int", val: flag})
}

// rampOf writes the ramp stored in st.
func rampOf(st blend.Value) *yaml.Node {
	r := blendshader.ReadRamp(st)
	stops := list()
	for _, s := range r.Stops {
		stops.Content = append(stops.Content, list(floatNode(s.Pos), floats([]float32{s.Color.R, s.Color.G, s.Color.B, s.Color.A})))
	}
	if r.Interpolation == 0 && r.ColorMode == 0 && r.HueInterpolation == 0 {
		return stops
	}
	m := mapping()
	for i, names := range [][]string{rampModes, rampColors, rampHues} {
		if v := []int{int(r.Interpolation), int(r.ColorMode), int(r.HueInterpolation)}[i]; v > 0 && v < len(names) {
			put(m, rampKeys[i], word(names[v]))
		}
	}
	put(m, "stops", stops)
	return m
}

// curvesOf writes the curves of a node of type id stored in st.
func curvesOf(st blend.Value, id string) *yaml.Node {
	names := curveNames[id]
	cm := blendshader.ReadCurveMapping(st, len(names))
	m := mapping()
	var one *yaml.Node
	for i, name := range names {
		pts := list()
		cv := st.Index(i, "cm")
		points := cv.Elems("curve")
		points = points[:min(len(points), max(0, int(cv.Int("totpoint"))))]
		for _, p := range points {
			q := list(floatNode(float32(p.Float("x"))), floatNode(float32(p.Float("y"))))
			for _, h := range []string{"vector", "auto_clamped"} {
				if blendfunc.CurveHandle(p.Int("flag")&6) == handleNames[h] {
					q.Content = append(q.Content, word(h))
				}
			}
			pts.Content = append(pts.Content, q)
		}
		if len(pts.Content) > 1 {
			put(m, name, pts)
			one = pts
		}
	}
	if !cm.Extrapolate {
		put(m, "extend", boolNode(false))
	}
	if !cm.Clip {
		put(m, "clip", boolNode(false))
	}
	if len(names) == 1 && len(m.Content) == 2 && one != nil {
		return one
	}
	return m
}
