// Package strokes is Kiln's Grease Pencil: hand-drawn 2D stroke animation in *.strokes.yaml files (layers of held keyframes of pressure-sensitive strokes, a stack of Grease Pencil modifiers per layer, tweens between matching keyframes), rasterised deterministically in pure Go for game VFX flipbooks, and written as SVG.
package strokes

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Limits of a strokes file.
const (
	MaxSize   = 4096
	MaxFrames = 1024
)

// Blend modes a layer composites with, Grease Pencil's.
const (
	BlendRegular   = "regular"
	BlendAdd       = "add"
	BlendSubtract  = "subtract"
	BlendMultiply  = "multiply"
	BlendDivide    = "divide"
	BlendHardLight = "hardlight"
)

// Stroke materials and caps.
const (
	MaterialLine = "line"
	MaterialFill = "fill"
	MaterialBoth = "both"
	CapRound     = "round"
	CapFlat      = "flat"
)

// Modifier types.
const (
	ModBuild     = "build"
	ModThickness = "thickness"
	ModNoise     = "noise"
	ModOffset    = "offset"
	ModSmooth    = "smooth"
	ModSubdivide = "subdivide"
	ModSimplify  = "simplify"
	ModTime      = "time"
	ModTint      = "tint"
	ModOpacity   = "opacity"
	ModArmature  = "armature"
)

var (
	blendModes = []string{BlendRegular, BlendAdd, BlendSubtract, BlendMultiply, BlendDivide, BlendHardLight}
	materials  = []string{MaterialLine, MaterialFill, MaterialBoth}
	caps       = []string{CapRound, CapFlat}
	modTypes   = []string{ModBuild, ModThickness, ModNoise, ModOffset, ModSmooth, ModSubdivide, ModSimplify, ModTime, ModTint, ModOpacity, ModArmature}
	easings    = []string{"linear", "ease-in", "ease-out", "ease-in-out"}
)

// Doc is a *.strokes.yaml file.
type Doc struct {
	Version    int       `yaml:"version"`
	Width      int       `yaml:"width"`
	Height     int       `yaml:"height"`
	FPS        int       `yaml:"fps,omitempty"`
	Start      int       `yaml:"start,omitempty"`
	End        int       `yaml:"end,omitempty"`
	Loop       bool      `yaml:"loop,omitempty"`
	Background string    `yaml:"background,omitempty"`
	Armature   *Armature `yaml:"armature,omitempty"`
	Layers     []Layer   `yaml:"layers"`
}

// Layer is a Grease Pencil layer: keyframes drawn in order, its modifiers, and how it composites over the layers before it.
type Layer struct {
	Name        string     `yaml:"name,omitempty"`
	Blend       string     `yaml:"blend,omitempty"`
	Opacity     *float64   `yaml:"opacity,omitempty"`
	Hide        bool       `yaml:"hide,omitempty"`
	Interpolate bool       `yaml:"interpolate,omitempty"`
	Easing      string     `yaml:"easing,omitempty"`
	Modifiers   []Modifier `yaml:"modifiers,omitempty"`
	Frames      []Keyframe `yaml:"frames"`
}

// Keyframe is a drawing shown from its frame until the layer's next keyframe.
type Keyframe struct {
	Frame   int      `yaml:"frame"`
	Strokes []Stroke `yaml:"strokes,omitempty"`
}

// Stroke is one pen stroke.
type Stroke struct {
	Points    []Point `yaml:"points"`
	Thickness float64 `yaml:"thickness,omitempty"`
	Color     string  `yaml:"color,omitempty"`
	Fill      string  `yaml:"fill,omitempty"`
	Material  string  `yaml:"material,omitempty"`
	Cyclic    bool    `yaml:"cyclic,omitempty"`
	Cap       string  `yaml:"cap,omitempty"`
	// Bone binds every point of the stroke without weights of its own to this bone of the armature.
	Bone string `yaml:"bone,omitempty"`
}

// Point is one stroke point; in YAML a [x, y, pressure, strength] list (pressure and strength optional) or a mapping that can also carry a vertex colour and bone weights.
type Point struct {
	X, Y     float64
	Pressure float64
	Strength float64
	// Color is a vertex colour mixed over the stroke's by its alpha, "" for none.
	Color string
	// Weights are the point's weights on the armature's bones by name, normalised to sum to 1; nil weighs it by its stroke's bone or automatically.
	Weights map[string]float64
}

type pointMap struct {
	Co       []float64          `yaml:"co"`
	Pressure *float64           `yaml:"pressure,omitempty"`
	Strength *float64           `yaml:"strength,omitempty"`
	Color    string             `yaml:"color,omitempty"`
	Weights  map[string]float64 `yaml:"weights,omitempty"`
}

// UnmarshalYAML reads either point form.
func (p *Point) UnmarshalYAML(n *yaml.Node) error {
	p.Pressure, p.Strength = 1, 1
	switch n.Kind {
	case yaml.SequenceNode:
		var v []float64
		if err := n.Decode(&v); err != nil {
			return err
		}
		if len(v) < 2 || len(v) > 4 {
			return fmt.Errorf("line %d: a point is [x, y], [x, y, pressure] or [x, y, pressure, strength], got %d numbers", n.Line, len(v))
		}
		p.X, p.Y = v[0], v[1]
		if len(v) > 2 {
			p.Pressure = v[2]
		}
		if len(v) > 3 {
			p.Strength = v[3]
		}
		return nil
	case yaml.MappingNode:
		var m pointMap
		for i := 0; i+1 < len(n.Content); i += 2 {
			switch n.Content[i].Value {
			case "co", "pressure", "strength", "color", "weights":
			default:
				return fmt.Errorf("line %d: field %s not found in a point (co, pressure, strength, color, weights)", n.Content[i].Line, n.Content[i].Value)
			}
		}
		if err := n.Decode(&m); err != nil {
			return err
		}
		if len(m.Co) != 2 {
			return fmt.Errorf("line %d: a point's co is [x, y]", n.Line)
		}
		p.X, p.Y, p.Color, p.Weights = m.Co[0], m.Co[1], m.Color, m.Weights
		if m.Pressure != nil {
			p.Pressure = *m.Pressure
		}
		if m.Strength != nil {
			p.Strength = *m.Strength
		}
		return nil
	}
	return fmt.Errorf("line %d: a point is a list [x, y, pressure, strength] or a mapping with co", n.Line)
}

// MarshalYAML writes the compact list form when the point has no vertex colour or weights.
func (p Point) MarshalYAML() (any, error) {
	r := func(v float64) float64 { return math.Round(v*1000) / 1000 }
	if p.Color != "" || p.Weights != nil {
		m := pointMap{Co: []float64{r(p.X), r(p.Y)}, Color: p.Color}
		if p.Weights != nil {
			m.Weights = make(map[string]float64, len(p.Weights))
			for k, v := range p.Weights {
				m.Weights[k] = r(v)
			}
		}
		pr, st := r(p.Pressure), r(p.Strength)
		m.Pressure, m.Strength = &pr, &st
		return m, nil
	}
	v := []float64{r(p.X), r(p.Y)}
	switch {
	case p.Strength != 1:
		v = append(v, r(p.Pressure), r(p.Strength))
	case p.Pressure != 1:
		v = append(v, r(p.Pressure))
	}
	n := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, x := range v {
		n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: strconv.FormatFloat(x, 'f', -1, 64)})
	}
	return n, nil
}

// Modifier is one Grease Pencil modifier of a layer's stack; Type picks which keys it reads.
type Modifier struct {
	Type string `yaml:"type"`
	// build
	Mode       string   `yaml:"mode,omitempty"`
	Transition string   `yaml:"transition,omitempty"`
	Delay      float64  `yaml:"delay,omitempty"`
	StartFrame int      `yaml:"startFrame,omitempty"`
	Length     float64  `yaml:"length,omitempty"`
	Factor     *float64 `yaml:"factor,omitempty"`
	// thickness
	Thickness float64 `yaml:"thickness,omitempty"`
	// noise
	Amplitude float64  `yaml:"amplitude,omitempty"`
	Scale     *float64 `yaml:"scale,omitempty"`
	Seed      int64    `yaml:"seed,omitempty"`
	Step      *int     `yaml:"step,omitempty"`
	Pressure  float64  `yaml:"pressure,omitempty"`
	Strength  float64  `yaml:"strength,omitempty"`
	// offset
	Location []float64 `yaml:"location,omitempty"`
	Rotation float64   `yaml:"rotation,omitempty"`
	Size     []float64 `yaml:"size,omitempty"`
	Pivot    []float64 `yaml:"pivot,omitempty"`
	// smooth and subdivide
	Steps int `yaml:"steps,omitempty"`
	Level int `yaml:"level,omitempty"`
	// simplify
	Distance float64 `yaml:"distance,omitempty"`
	// time
	Offset    float64 `yaml:"offset,omitempty"`
	Speed     float64 `yaml:"speed,omitempty"`
	RangeFrom int     `yaml:"rangeFrom,omitempty"`
	RangeTo   int     `yaml:"rangeTo,omitempty"`
	// tint
	Color  string `yaml:"color,omitempty"`
	Target string `yaml:"target,omitempty"`
}

var yamlLineRE = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)

// Parse decodes a strokes file strictly and validates it, returning error diagnostics instead of a document when it has any.
func Parse(file string, data []byte) (*Doc, []diag.Diagnostic) {
	var doc Doc
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		var te *yaml.TypeError
		var ds []diag.Diagnostic
		msgs := []string{err.Error()}
		code, stage := diag.CodeParse, diag.StageParse
		if errors.As(err, &te) {
			msgs, code, stage = te.Errors, diag.CodeSchema, diag.StageSchema
		}
		for _, msg := range msgs {
			d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: stage, File: file, Message: msg}
			if m := yamlLineRE.FindStringSubmatch(msg); m != nil {
				d.Line, _ = strconv.Atoi(m[1])
				d.Message = m[2]
			}
			ds = append(ds, d)
		}
		diag.Sort(ds)
		return nil, ds
	}
	var ds []diag.Diagnostic
	for _, e := range doc.validate() {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Field: e.field, Message: e.msg})
	}
	if len(ds) > 0 {
		return nil, ds
	}
	doc.defaults()
	return &doc, nil
}

type fieldErr struct{ field, msg string }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func oneOf(v string, set []string) bool {
	for _, s := range set {
		if v == s {
			return true
		}
	}
	return false
}

func (d *Doc) validate() []fieldErr {
	var errs []fieldErr
	bad := func(field, format string, args ...any) {
		errs = append(errs, fieldErr{field, fmt.Sprintf(format, args...)})
	}
	if d.Version != 1 {
		bad("version", "version must be 1, got %d", d.Version)
	}
	if d.Width < 1 || d.Width > MaxSize || d.Height < 1 || d.Height > MaxSize {
		bad("width", "width and height must be between 1 and %d, got %dx%d", MaxSize, d.Width, d.Height)
	}
	if d.FPS < 0 || d.FPS > 240 {
		bad("fps", "fps must be between 1 and 240, got %d", d.FPS)
	}
	if d.Background != "" {
		if _, err := ParseColor(d.Background); err != nil {
			bad("background", "%v", err)
		}
	}
	bones := map[string]bool{}
	if d.Armature != nil {
		d.Armature.validate(bad)
		for _, b := range d.Armature.Bones {
			bones[b.Name] = true
		}
	}
	if len(d.Layers) == 0 {
		bad("layers", "a strokes file needs at least one layer")
	}
	last := 0
	for li, l := range d.Layers {
		lp := fmt.Sprintf("layers[%d]", li)
		if l.Blend != "" && !oneOf(l.Blend, blendModes) {
			bad(lp+".blend", "blend must be one of %s, got %q", strings.Join(blendModes, ", "), l.Blend)
		}
		if l.Opacity != nil && !(*l.Opacity >= 0 && *l.Opacity <= 1) {
			bad(lp+".opacity", "opacity must be in [0, 1], got %v", *l.Opacity)
		}
		if l.Easing != "" && !oneOf(l.Easing, easings) {
			bad(lp+".easing", "easing must be one of %s, got %q", strings.Join(easings, ", "), l.Easing)
		}
		if len(l.Frames) == 0 {
			bad(lp+".frames", "a layer needs at least one keyframe")
		}
		for ki, k := range l.Frames {
			kp := fmt.Sprintf("%s.frames[%d]", lp, ki)
			if ki > 0 && k.Frame <= l.Frames[ki-1].Frame {
				bad(kp+".frame", "keyframes must be in increasing frame order, got %d after %d", k.Frame, l.Frames[ki-1].Frame)
			}
			last = max(last, k.Frame)
			for si, s := range k.Strokes {
				sp := fmt.Sprintf("%s.strokes[%d]", kp, si)
				if len(s.Points) == 0 {
					bad(sp+".points", "a stroke needs at least one point")
				}
				if !(s.Thickness >= 0) || !finite(s.Thickness) {
					bad(sp+".thickness", "thickness must be >= 0, got %v", s.Thickness)
				}
				if s.Material != "" && !oneOf(s.Material, materials) {
					bad(sp+".material", "material must be one of %s, got %q", strings.Join(materials, ", "), s.Material)
				}
				if s.Cap != "" && !oneOf(s.Cap, caps) {
					bad(sp+".cap", "cap must be round or flat, got %q", s.Cap)
				}
				if s.Bone != "" && !bones[s.Bone] {
					bad(sp+".bone", "no bone of the armature is named %q", s.Bone)
				}
				for _, c := range []struct{ k, v string }{{"color", s.Color}, {"fill", s.Fill}} {
					if c.v != "" {
						if _, err := ParseColor(c.v); err != nil {
							bad(sp+"."+c.k, "%v", err)
						}
					}
				}
				for pi, p := range s.Points {
					pp := fmt.Sprintf("%s.points[%d]", sp, pi)
					if !finite(p.X) || !finite(p.Y) {
						bad(pp, "point coordinates must be finite")
					}
					if !(p.Pressure >= 0) || !finite(p.Pressure) || !(p.Strength >= 0 && p.Strength <= 1) {
						bad(pp, "pressure must be >= 0 and strength in [0, 1], got %v and %v", p.Pressure, p.Strength)
					}
					if p.Color != "" {
						if _, err := ParseColor(p.Color); err != nil {
							bad(pp+".color", "%v", err)
						}
					}
					if p.Weights != nil {
						validWeights(p.Weights, bones, pp+".weights", bad)
					}
				}
			}
		}
		for mi, m := range l.Modifiers {
			for _, e := range m.validate() {
				bad(fmt.Sprintf("%s.modifiers[%d].%s", lp, mi, e.field), "%s", e.msg)
			}
			if m.Type == ModArmature && d.Armature == nil {
				bad(fmt.Sprintf("%s.modifiers[%d].type", lp, mi), "the armature modifier needs the file's armature")
			}
		}
	}
	if d.Armature != nil {
		// defaults runs the range on to the last pose as well, so a far-off pose must meet the same frame limit.
		for _, p := range d.Armature.Poses {
			last = max(last, p.Frame)
		}
	}
	if d.Start < 0 || d.End < 0 {
		bad("start", "start and end must be >= 0")
	}
	start, end := d.Start, d.End
	if start == 0 {
		start = 1
	}
	if end == 0 {
		end = max(last, start)
	}
	if end < start || end-start+1 > MaxFrames {
		bad("end", "the frame range %d..%d must hold 1 to %d frames", start, end, MaxFrames)
	}
	return errs
}

// validWeights checks a point's bone weights.
func validWeights(w map[string]float64, bones map[string]bool, field string, bad func(field, format string, args ...any)) {
	if len(w) == 0 {
		bad(field, "weights must name at least one bone; weight a bone 0 to pin the point")
	}
	names := make([]string, 0, len(w))
	for name := range w {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if !bones[name] {
			bad(field, "no bone of the armature is named %q", name)
		}
		if v := w[name]; !(v >= 0) || !finite(v) {
			bad(field, "bone %q's weight must be >= 0, got %v", name, v)
		}
	}
}

func (m *Modifier) validate() []fieldErr {
	var errs []fieldErr
	bad := func(field, format string, args ...any) {
		errs = append(errs, fieldErr{field, fmt.Sprintf(format, args...)})
	}
	if !oneOf(m.Type, modTypes) {
		bad("type", "type must be one of %s, got %q", strings.Join(modTypes, ", "), m.Type)
		return errs
	}
	nums := map[string]float64{"delay": m.Delay, "length": m.Length, "thickness": m.Thickness, "amplitude": m.Amplitude, "pressure": m.Pressure, "strength": m.Strength, "rotation": m.Rotation, "distance": m.Distance, "offset": m.Offset, "speed": m.Speed}
	for k, v := range nums {
		if !finite(v) {
			bad(k, "%s must be finite", k)
		}
	}
	vec := func(name string, v []float64) {
		if v != nil && (len(v) != 2 || !finite(v[0]) || !finite(v[1])) {
			bad(name, "%s must be [x, y]", name)
		}
	}
	switch m.Type {
	case ModBuild:
		if m.Mode != "" && m.Mode != "sequential" && m.Mode != "concurrent" {
			bad("mode", "build mode must be sequential or concurrent, got %q", m.Mode)
		}
		if m.Transition != "" && m.Transition != "grow" && m.Transition != "shrink" && m.Transition != "fade" {
			bad("transition", "build transition must be grow, shrink or fade, got %q", m.Transition)
		}
		if m.Length < 0 || m.StartFrame < 0 {
			bad("length", "build length and startFrame must be >= 0")
		}
		if m.Factor != nil {
			bad("factor", "build takes delay and length, not factor")
		}
	case ModThickness:
		if m.Factor != nil && *m.Factor < 0 || m.Thickness < 0 {
			bad("factor", "thickness factor and thickness must be >= 0")
		}
	case ModNoise:
		if m.Scale != nil && !(*m.Scale > 0) {
			bad("scale", "noise scale must be > 0")
		}
		if m.Step != nil && *m.Step < 0 {
			bad("step", "noise step must be >= 0")
		}
	case ModOffset:
		vec("location", m.Location)
		vec("size", m.Size)
		vec("pivot", m.Pivot)
	case ModSmooth:
		if m.Factor != nil && !(*m.Factor >= 0 && *m.Factor <= 1) {
			bad("factor", "smooth factor must be in [0, 1]")
		}
		if m.Steps < 0 || m.Steps > 32 {
			bad("steps", "smooth steps must be between 1 and 32")
		}
	case ModSubdivide:
		if m.Level < 0 || m.Level > 5 {
			bad("level", "subdivide level must be between 1 and 5")
		}
		if m.Mode != "" && m.Mode != "simple" && m.Mode != "smooth" {
			bad("mode", "subdivide mode must be simple or smooth, got %q", m.Mode)
		}
	case ModSimplify:
		if !(m.Distance >= 0) {
			bad("distance", "simplify distance must be >= 0")
		}
	case ModTime:
		if m.Mode != "" && !oneOf(m.Mode, []string{"normal", "reverse", "fixed", "loop", "pingpong"}) {
			bad("mode", "time mode must be normal, reverse, fixed, loop or pingpong, got %q", m.Mode)
		}
		if m.RangeFrom < 0 || m.RangeTo < 0 || (m.RangeTo != 0 && m.RangeTo < m.RangeFrom) {
			bad("rangeTo", "time range must have rangeFrom <= rangeTo")
		}
	case ModTint:
		if m.Color == "" {
			bad("color", "tint needs a color")
		} else if _, err := ParseColor(m.Color); err != nil {
			bad("color", "%v", err)
		}
		if m.Factor != nil && !(*m.Factor >= 0 && *m.Factor <= 1) {
			bad("factor", "tint factor must be in [0, 1]")
		}
		if m.Target != "" && !oneOf(m.Target, []string{"stroke", "fill", "both"}) {
			bad("target", "tint target must be stroke, fill or both, got %q", m.Target)
		}
	case ModOpacity:
		if m.Factor != nil && *m.Factor < 0 {
			bad("factor", "opacity factor must be >= 0")
		}
		if m.Target != "" && !oneOf(m.Target, []string{"stroke", "fill", "both"}) {
			bad("target", "opacity target must be stroke, fill or both, got %q", m.Target)
		}
	}
	return errs
}

// defaults fills the keys a valid document left out.
func (d *Doc) defaults() {
	if d.FPS == 0 {
		d.FPS = 24
	}
	if d.Start == 0 {
		d.Start = 1
	}
	if d.End == 0 {
		for _, l := range d.Layers {
			for _, k := range l.Frames {
				d.End = max(d.End, k.Frame)
			}
		}
		if d.Armature != nil {
			for _, p := range d.Armature.Poses {
				d.End = max(d.End, p.Frame)
			}
		}
		d.End = max(d.End, d.Start)
	}
}

// Frames is the number of frames the document renders.
func (d *Doc) Frames() int { return d.End - d.Start + 1 }

// Marshal writes the document as YAML.
func (d *Doc) Marshal() ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// RGBA is a straight-alpha colour with channels in [0, 1].
type RGBA struct{ R, G, B, A float64 }

// ParseColor reads #rgb, #rrggbb or #rrggbbaa.
func ParseColor(s string) (RGBA, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) == 6 {
		raw += "ff"
	}
	if len(raw) != 8 {
		return RGBA{}, fmt.Errorf("colour must be #rgb, #rrggbb or #rrggbbaa, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return RGBA{}, fmt.Errorf("colour must be #rgb, #rrggbb or #rrggbbaa, got %q", s)
	}
	return RGBA{float64(v>>24&255) / 255, float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}, nil
}

func mustColor(s, def string) RGBA {
	if s == "" {
		s = def
	}
	c, _ := ParseColor(s)
	return c
}

// Format describes the *.strokes.yaml format, reflected from the Go types Parse decodes, for kiln strokes -spec.
func Format() (*formspec.Format, error) {
	pointObj := &formspec.Object{Name: "PointMap", Fields: []formspec.Field{
		formspec.Key("co", formspec.Vec(formspec.Num(), 2)).Req().In("px"),
		formspec.Key("pressure", formspec.Num()).Def("1").Note("scales thickness"),
		formspec.Key("strength", formspec.Num()).Def("1").Note("alpha, 0..1"),
		formspec.Key("color", formspec.Str()).Note("vertex colour mixed over the stroke's by its alpha"),
		formspec.Key("weights", formspec.Map(formspec.Num())).Note("bone: weight, normalised; default the stroke's bone, else by distance"),
	}}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Doc](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "Doc" {
				return "File"
			}
			return n
		},
		Types: map[reflect.Type]*formspec.Type{
			reflect.TypeFor[Point](): formspec.AnyOf(formspec.List(formspec.Num()).Labeled("[x,y,pressure?,strength?]"), formspec.Ref(pointObj)),
		},
		Notes: map[string]formspec.Note{
			"Doc.version":         {Required: true, Doc: "1"},
			"Doc.width":           {Required: true, Unit: "px"},
			"Doc.height":          {Required: true, Unit: "px"},
			"Doc.fps":             {Default: "24"},
			"Doc.start":           {Default: "1"},
			"Doc.end":             {Doc: "default the last keyframe or pose"},
			"Doc.loop":            {Doc: "recorded in the atlas"},
			"Doc.background":      {Doc: "#rrggbbaa; default transparent"},
			"Doc.armature":        {Doc: "bones the armature modifier bends strokes with"},
			"Armature.bones":      {Required: true, Doc: "rest pose"},
			"Armature.poses":      {Doc: "each bone eases between the keys naming it"},
			"Bone.name":           {Required: true},
			"Bone.parent":         {Doc: "an earlier bone"},
			"Bone.head":           {Required: true, Unit: "px", Type: formspec.Vec(formspec.Num(), 2)},
			"Bone.tail":           {Required: true, Unit: "px", Type: formspec.Vec(formspec.Num(), 2)},
			"Pose.frame":          {Required: true},
			"Pose.easing":         {Default: "linear", Enum: easings, Doc: "to each bone's next key"},
			"Pose.bones":          {Required: true, Doc: "by bone name"},
			"BonePose.rotation":   {Unit: "deg", Doc: "clockwise about the head"},
			"BonePose.location":   {Unit: "px", Type: formspec.Vec(formspec.Num(), 2), Doc: "head, in the parent's axes"},
			"BonePose.scale":      {Default: "[1,1]", Type: formspec.Vec(formspec.Num(), 2), Doc: "along, across"},
			"Layer.blend":         {Default: BlendRegular, Enum: blendModes},
			"Layer.opacity":       {Default: "1"},
			"Layer.interpolate":   {Doc: "tween strokes whose point counts match the next keyframe's"},
			"Layer.easing":        {Default: "linear", Enum: easings},
			"Layer.frames":        {Required: true},
			"Keyframe.frame":      {Required: true, Doc: "held until the next keyframe"},
			"Stroke.points":       {Required: true, Unit: "px", Doc: "y down"},
			"Stroke.thickness":    {Default: "8", Unit: "px", Doc: "line width at pressure 1"},
			"Stroke.color":        {Default: "'#ffffff'"},
			"Stroke.fill":         {Doc: "default color"},
			"Stroke.material":     {Default: MaterialLine, Enum: materials},
			"Stroke.cap":          {Default: CapRound, Enum: caps},
			"Stroke.bone":         {Doc: "weight its points to this bone"},
			"Modifier.type":       {Required: true, Enum: modTypes},
			"Modifier.mode":       {Doc: "build sequential|concurrent; subdivide simple|smooth; time normal|reverse|fixed|loop|pingpong"},
			"Modifier.transition": {Doc: "build grow|shrink|fade"},
			"Modifier.delay":      {Unit: "frames", Doc: "build: after its keyframe, or after startFrame; negative starts part-built"},
			"Modifier.startFrame": {Doc: "build: count delay from this frame instead of from each keyframe, so tweens do not restart it"},
			"Modifier.length":     {Unit: "frames", Doc: "build; default 8"},
			"Modifier.factor":     {Doc: "thickness, smooth, tint and opacity strength"},
			"Modifier.thickness":  {Unit: "px", Doc: "thickness: set every stroke's width"},
			"Modifier.amplitude":  {Unit: "px", Doc: "noise: displacement along the normal"},
			"Modifier.scale":      {Unit: "px", Default: "32", Doc: "noise wavelength along the stroke"},
			"Modifier.step":       {Unit: "frames", Default: "4", Doc: "noise: frames each pattern holds; 0 never changes"},
			"Modifier.pressure":   {Doc: "noise: thickness variation, 0..1"},
			"Modifier.strength":   {Doc: "noise: alpha variation, 0..1"},
			"Modifier.location":   {Unit: "px"},
			"Modifier.rotation":   {Unit: "deg"},
			"Modifier.size":       {Default: "[1,1]"},
			"Modifier.pivot":      {Unit: "px", Doc: "default the canvas centre"},
			"Modifier.steps":      {Default: "1"},
			"Modifier.level":      {Default: "1"},
			"Modifier.distance":   {Unit: "px", Default: "1", Doc: "simplify: Ramer-Douglas-Peucker tolerance"},
			"Modifier.offset":     {Doc: "time: frames added, or with fixed the frame shown; noise: pattern shift in wavelengths"},
			"Modifier.speed":      {Default: "1", Doc: "time scale"},
			"Modifier.rangeFrom":  {Doc: "time loop range; default the file's start..end"},
			"Modifier.target":     {Default: "both", Doc: "tint and opacity: stroke|fill|both"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "strokes",
		Title: "kiln strokes: *.strokes.yaml, Grease Pencil-style 2D stroke animation; render with kiln strokes <file> -o sheet.png",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Pixels, y down; colours '#rrggbb' or '#rrggbbaa'.",
			"Layers draw in order, each over the ones before with its blend. Modifiers apply in order; time picks the frame first, wherever it is listed.",
			"armature (no keys) bends a layer by the bones posed at each frame; list it first, as Grease Pencil does.",
		},
		Root:    root,
		Example: presetExample,
	}, nil
}

const presetExample = `version: 1
width: 128
height: 128
end: 8
layers:
  - name: ink
    interpolate: true
    modifiers:
      - {type: build, length: 4}
      - {type: noise, amplitude: 1.5, seed: 3}
    frames:
      - frame: 1
        strokes:
          - {thickness: 10, color: '#ffe080', points: [[16, 96, 0.2], [64, 32, 1], [112, 96, 0.2]]}
      - frame: 8
        strokes:
          - {thickness: 10, color: '#ff6020', points: [[16, 64, 0.2], [64, 16, 1], [112, 64, 0.2]]}
`
