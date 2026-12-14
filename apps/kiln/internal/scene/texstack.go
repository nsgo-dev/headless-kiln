package scene

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TextureDoc is a *.texture.yaml procedural material: base surface values and an ordered stack of pattern layers, each a scalar field that may paint the material's channels and feed later layers' masks and sums.
type TextureDoc struct {
	Version int      `yaml:"version"`
	Name    string   `yaml:"name,omitempty"`
	Size    *TexPair `yaml:"size,omitempty"`
	Seed    int64    `yaml:"seed,omitempty"`
	// Palette is a .hex palette file, relative to this file, holding every colour the file may write; kiln texture enforces it (LintPalette).
	Palette   string         `yaml:"palette,omitempty"`
	Color     string         `yaml:"color,omitempty"`
	Roughness *float64       `yaml:"roughness,omitempty"`
	Metallic  float64        `yaml:"metallic,omitempty"`
	Emissive  string         `yaml:"emissive,omitempty"`
	Bump      *float64       `yaml:"bump,omitempty"`
	Occlusion float64        `yaml:"occlusion,omitempty"`
	Tone      string         `yaml:"tone,omitempty"`
	Wear      *TextureWear   `yaml:"wear,omitempty"`
	Grime     *TextureGrime  `yaml:"grime,omitempty"`
	Layers    []TextureLayer `yaml:"layers,omitempty"`
	// Strips make the file a trim sheet: horizontal bands stacked from the top, each a preset or another texture file, in place of layers.
	Strips []TextureStrip `yaml:"strips,omitempty"`
}

// TextureStrip is one horizontal band of a trim sheet, as wide as the sheet.
type TextureStrip struct {
	Name    string  `yaml:"name"`
	Height  int     `yaml:"height"`
	Preset  string  `yaml:"preset,omitempty"`
	Texture string  `yaml:"texture,omitempty"`
	Seed    int64   `yaml:"seed,omitempty"`
	Scale   float64 `yaml:"scale,omitempty"`
}

// TextureWear is the convex-edge wear a baked curvature map drives.
type TextureWear struct {
	Color     string   `yaml:"color,omitempty"`
	Roughness *float64 `yaml:"roughness,omitempty"`
	Metallic  *float64 `yaml:"metallic,omitempty"`
	Amount    float64  `yaml:"amount,omitempty"`
	Chip      bool     `yaml:"chip,omitempty"`
}

// TextureGrime is the crevice dirt a baked AO or curvature map drives.
type TextureGrime struct {
	Color  string  `yaml:"color,omitempty"`
	Amount float64 `yaml:"amount,omitempty"`
}

// TextureLayer is one pattern of a texture stack.
type TextureLayer struct {
	Name               string      `yaml:"name,omitempty"`
	Pattern            string      `yaml:"pattern"`
	Period             *TexPair    `yaml:"period,omitempty"`
	Octaves            int         `yaml:"octaves,omitempty"`
	Lacunarity         *float64    `yaml:"lacunarity,omitempty"`
	Gain               *float64    `yaml:"gain,omitempty"`
	Seed               *int64      `yaml:"seed,omitempty"`
	Output             string      `yaml:"output,omitempty"`
	Metric             string      `yaml:"metric,omitempty"`
	Smoothness         *float64    `yaml:"smoothness,omitempty"`
	Offset             *float64    `yaml:"offset,omitempty"`
	Gap                *float64    `yaml:"gap,omitempty"`
	Bevel              *float64    `yaml:"bevel,omitempty"`
	Jitter             *float64    `yaml:"jitter,omitempty"`
	Count              int         `yaml:"count,omitempty"`
	Length             *float64    `yaml:"length,omitempty"`
	Width              *float64    `yaml:"width,omitempty"`
	Angle              float64     `yaml:"angle,omitempty"`
	Wave               string      `yaml:"wave,omitempty"`
	Distortion         *float64    `yaml:"distortion,omitempty"`
	Detail             int         `yaml:"detail,omitempty"`
	Scale              *int        `yaml:"scale,omitempty"`
	ScaleY             *int        `yaml:"scaleY,omitempty"`
	Of                 []string    `yaml:"of,omitempty"`
	Weights            []float64   `yaml:"weights,omitempty"`
	Bias               float64     `yaml:"bias,omitempty"`
	Warp               string      `yaml:"warp,omitempty"`
	WarpAmount         *float64    `yaml:"warpAmount,omitempty"`
	Levels             *[2]float64 `yaml:"levels,omitempty"`
	MapRange           *[4]float64 `yaml:"mapRange,omitempty"`
	MapClamp           *bool       `yaml:"mapClamp,omitempty"`
	MapInterp          string      `yaml:"mapInterp,omitempty"`
	Math               string      `yaml:"math,omitempty"`
	MathValue          *float64    `yaml:"mathValue,omitempty"`
	MathWith           string      `yaml:"mathWith,omitempty"`
	Pow                float64     `yaml:"pow,omitempty"`
	Steps              int         `yaml:"steps,omitempty"`
	Invert             bool        `yaml:"invert,omitempty"`
	Mask               string      `yaml:"mask,omitempty"`
	Opacity            *float64    `yaml:"opacity,omitempty"`
	Blend              string      `yaml:"blend,omitempty"`
	RampInterp         string      `yaml:"rampInterp,omitempty"`
	Color              TexColors   `yaml:"color,omitempty"`
	HSV                *[3]float64 `yaml:"hsv,omitempty"`
	BrightnessContrast *[2]float64 `yaml:"brightnessContrast,omitempty"`
	Roughness          TexValues   `yaml:"roughness,omitempty"`
	Metallic           TexValues   `yaml:"metallic,omitempty"`
	Height             float64     `yaml:"height,omitempty"`
	Emissive           TexColors   `yaml:"emissive,omitempty"`

	// floor is the smallest period each axis keeps under a scale below 1; built-in presets set it so their patterns keep their historical frequencies.
	floor [2]int
	// colorLin replaces Color with linear stops; built-in presets derive them from their sRGB colours exactly as before the layer stack.
	colorLin [][3]float64
}

// TexPair is a period: one count for both axes, or [u, v].
type TexPair [2]int

// UnmarshalYAML accepts an integer or a list of two integers.
func (p *TexPair) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var v int
		if err := n.Decode(&v); err != nil {
			return err
		}
		*p = TexPair{v, v}
		return nil
	}
	var v [2]int
	if err := n.Decode(&v); err != nil {
		return err
	}
	*p = TexPair(v)
	return nil
}

// TexValues is one value painted where the layer's field is high, or a ramp of values the field selects from.
type TexValues []float64

// UnmarshalYAML accepts a number or a list of numbers.
func (t *TexValues) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var v float64
		if err := n.Decode(&v); err != nil {
			return err
		}
		*t = TexValues{v}
		return nil
	}
	var v []float64
	if err := n.Decode(&v); err != nil {
		return err
	}
	*t = v
	return nil
}

// TexColorStop is one stop of a colour ramp: a CSS hex colour string, optionally with an explicit position in [0, 1].
type TexColorStop struct {
	Pos   *float64 `yaml:"pos,omitempty"`
	Color string   `yaml:"color"`
}

// TexColors is one colour painted where the layer's field is high, or a ramp of colours (hex strings or {pos, color} stops) the field selects from.
type TexColors []TexColorStop

// UnmarshalYAML accepts a colour string or a list of colour strings and/or {pos, color} stop mappings.
func (t *TexColors) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*t = TexColors{{Color: n.Value}}
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: colour must be a hex string or a list of stops", n.Line)
	}
	out := make(TexColors, 0, len(n.Content))
	for _, item := range n.Content {
		if item.Kind == yaml.ScalarNode {
			out = append(out, TexColorStop{Color: item.Value})
			continue
		}
		if item.Kind != yaml.MappingNode {
			return fmt.Errorf("line %d: colour ramp stop must be a hex string or {pos, color}", item.Line)
		}
		var stop TexColorStop
		for j := 0; j+1 < len(item.Content); j += 2 {
			k, v := item.Content[j].Value, item.Content[j+1]
			switch k {
			case "pos":
				var p float64
				if err := v.Decode(&p); err != nil {
					return err
				}
				stop.Pos = &p
			case "color":
				if err := v.Decode(&stop.Color); err != nil {
					return err
				}
			default:
				return fmt.Errorf("line %d: unknown colour stop key %q", item.Content[j].Line, k)
			}
		}
		out = append(out, stop)
	}
	*t = out
	return nil
}

type texPattern uint8

const (
	patNoise texPattern = iota
	patFBM
	patVoronoi
	patBricks
	patTiles
	patPlanks
	patStripes
	patGradient
	patScratches
	patWeave
	patSum
	patProduct
	patPerlin
	patMusgrave
	patRidged
	patHeteroTerrain
	patWave
	patChecker
	patLinearGradient
	patSphericalGradient
	patDiagonalGradient
)

// texPatternNames are the pattern names in texPattern order; texPatternAliases maps the alternative names.
var (
	texPatternNames = []string{
		"noise", "fbm", "voronoi", "bricks", "tiles", "planks", "stripes", "gradient", "scratches", "weave", "sum", "product",
		"perlin", "musgrave", "ridged", "hetero_terrain", "wave", "checker", "linear_gradient", "spherical_gradient", "diagonal_gradient",
	}
	texPatternAliases = map[string]texPattern{"cells": patVoronoi}
)

// texOutputs are the outputs each pattern offers, the first being its default.
var texOutputs = map[texPattern][]string{
	patVoronoi: {"f1", "edge", "cell", "f2", "smooth_f1", "f2_minus_f1"},
	patBricks:  {"height", "mask", "cell", "edge"},
	patTiles:   {"height", "mask", "cell", "edge"},
	patPlanks:  {"height", "mask", "cell", "edge"},
	patWeave:   {"height", "weft"},
	patWave:    {"bands", "rings"},
}

const (
	metricEuclidean = iota
	metricManhattan
	metricChebychev
)

var texMetrics = []string{"euclidean", "manhattan", "chebychev"}

const (
	rampLinear = iota
	rampConstant
	rampEase
	rampBSpline
)

var texRampInterps = []string{"linear", "constant", "ease", "bspline"}

const (
	mapInterpLinear = iota
	mapInterpStepped
	mapInterpSmoothstep
	mapInterpSmootherstep
)

var texMapInterps = []string{"linear", "stepped", "smoothstep", "smootherstep"}

const (
	mathNone = iota
	mathAbs
	mathSin
	mathCos
	mathFract
	mathSnap
	mathMin
	mathMax
	mathPingPong
)

var texMathOps = []string{"abs", "sin", "cos", "fract", "snap", "min", "max", "pingpong"}

// Derived fields read the stack's height as the layers before the reading layer leave it.
const (
	refNone      = math.MinInt32
	refHeight    = -1
	refSlope     = -2
	refCurvature = -3
	refCavity    = -4
)

var texDerivedNames = map[string]int{"height": refHeight, "slope": refSlope, "curvature": refCurvature, "cavity": refCavity}

var texWaves = []string{"sine", "triangle", "saw", "square"}

const (
	blendMix = iota
	blendMultiply
	blendAdd
	blendScreen
	blendOverlay
	blendDarken
	blendLighten
	blendSoftLight
	blendColorDodge
	blendColorBurn
	blendDifference
	blendExclusion
)

var texBlends = []string{
	"mix", "multiply", "add", "screen", "overlay",
	"darken", "lighten", "soft_light", "color_dodge", "color_burn", "difference", "exclusion",
}

// maxTextureLayers bounds a stack so one file cannot ask for unbounded per-texel work.
const maxTextureLayers = 64

// TextureStack is a validated layer stack ready to synthesize: a parsed *.texture.yaml or a built-in preset.
type TextureStack struct {
	// Name is the document's name, or the preset's.
	Name string
	// Size is the document's texture width and height, zero when it leaves them to the caller.
	Size [2]int
	// Seed is the document's seed, added to the caller's.
	Seed int64
	// Palette is the palette file the document names, relative to it, or "".
	Palette string

	baseColor [3]float64 // linear
	baseRough float64
	baseMetal float64
	baseEmis  [3]float64 // linear
	occlusion float64
	tone      int
	toneGain  float64
	spec      presetSpec
	layers    []texLayer
	stages    []int // first layer of each stage after the first
	emissive  bool
	// strips, when set, make the stack a trim sheet of these bands instead of layers.
	strips []trimStrip
}

// trimStrip is a compiled strip: rows y to y+height of the sheet, synthesized from a preset or, once ResolveStrips has read it, the stack of its texture file.
type trimStrip struct {
	name      string
	y, height int
	preset    ProcTexPreset
	texture   string
	stack     *TextureStack
	seed      int64
	scale     float64
}

// IsTrimSheet reports whether the stack is a trim sheet of strips.
func (st *TextureStack) IsTrimSheet() bool { return len(st.strips) > 0 }

// ResolveStrips parses the texture file each strip names; read returns a file's path and contents given the path the strip wrote, relative to the sheet's file.
func (st *TextureStack) ResolveStrips(read func(rel string) (string, []byte, error)) error {
	for i := range st.strips {
		s := &st.strips[i]
		if s.texture == "" || s.stack != nil {
			continue
		}
		path, raw, err := read(s.texture)
		if err != nil {
			return fmt.Errorf("strip %q: %w", s.name, err)
		}
		sub, ds := ParseTexture(path, raw)
		if len(ds) > 0 {
			return fmt.Errorf("strip %q: %s", s.name, ds[0].String())
		}
		if sub.IsTrimSheet() {
			return fmt.Errorf("strip %q: %s is a trim sheet itself; a strip takes a preset or a layer stack", s.name, path)
		}
		s.stack = sub
	}
	return nil
}

// TrimStrip is where a trim sheet's strip lies: rows Y to Y+Height, V0 to V1 in texture coordinates.
type TrimStrip struct {
	Name   string  `json:"name"`
	Y      int     `json:"y"`
	Height int     `json:"height"`
	V0     float64 `json:"v0"`
	V1     float64 `json:"v1"`
}

type texLayer struct {
	name        string
	kind        texPattern
	period      [2]int
	floor       [2]int
	octaves     int
	lacunarity  float64
	gain        float64
	count       int
	steps       int
	seed        uint64
	output      int
	metric      int
	smoothness  float64
	offset      float64
	gap         float64
	bevel       float64
	jitter      float64
	length      float64
	width       float64
	angle       float64
	wave        int
	distortion  float64
	detail      int
	of          []int
	weights     []float64
	bias        float64
	warp        int
	warpAmt     float64
	hasLevels   bool
	levels      [2]float64
	hasMapRange bool
	mapRange    [4]float64
	mapClamp    bool
	mapInterp   int
	mathOp      int
	mathVal     float64
	mathWith    int
	pow         float64
	invert      bool
	mask        int
	opacity     float64
	blend       int
	rampInterp  int
	color       [][3]float64
	colorPos    []float64
	hasHSV      bool
	hsv         [3]float64
	hasBC       bool
	bc          [2]float64
	rough       []float64
	metal       []float64
	height      float64
	emissive    [][3]float64
	emissivePos []float64
	stage       int
	src         int // index of the first layer sharing this layer's generator, whose outputs it reuses
}

func (l *texLayer) writes() bool {
	return len(l.color) > 0 || l.hasHSV || l.hasBC || len(l.rough) > 0 || len(l.metal) > 0 || l.height != 0 || len(l.emissive) > 0
}

// ParseTexture strictly decodes and validates a *.texture.yaml document.
func ParseTexture(path string, data []byte) (*TextureStack, []diag.Diagnostic) {
	var doc TextureDoc
	if ds := decodeStrict(path, "texture", data, &doc, nil); ds != nil {
		return nil, ds
	}
	var root yaml.Node
	_ = yaml.Unmarshal(data, &root)
	layerLine := func(seq string, i int, key string) (int, int) {
		if len(root.Content) == 0 {
			return 0, 0
		}
		top := root.Content[0]
		for k := 0; k+1 < len(top.Content); k += 2 {
			if top.Content[k].Value != seq || top.Content[k+1].Kind != yaml.SequenceNode || i >= len(top.Content[k+1].Content) {
				continue
			}
			item := top.Content[k+1].Content[i]
			for j := 0; key != "" && j+1 < len(item.Content); j += 2 {
				if item.Content[j].Value == key {
					return item.Content[j].Line, item.Content[j].Column
				}
			}
			return item.Line, item.Column
		}
		return 0, 0
	}
	st, errs := compileTexture(doc)
	var ds []diag.Diagnostic
	for _, e := range errs {
		d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: path, Field: e.field, Message: e.msg, Fix: e.fix}
		if e.layer >= 0 {
			seq := "layers"
			if e.strip {
				seq = "strips"
			}
			d.Line, d.Column = layerLine(seq, e.layer, e.key)
		}
		ds = append(ds, d)
	}
	if len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	return st, nil
}

type texErr struct {
	// layer is the index in layers, or in strips when strip is set, of the entry at fault, -1 for a top-level key.
	layer      int
	strip      bool
	key, field string
	msg, fix   string
}

func compileTexture(doc TextureDoc) (*TextureStack, []texErr) {
	var errs []texErr
	top := func(field, msg, fix string) {
		errs = append(errs, texErr{layer: -1, field: field, msg: msg, fix: fix})
	}
	if doc.Version != 1 {
		top("version", fmt.Sprintf("texture version must be 1, got %d", doc.Version), "set version: 1")
	}
	if doc.Size != nil && (!IsValidTextureSize(doc.Size[0]) || !IsValidTextureSize(doc.Size[1])) {
		top("size", fmt.Sprintf("size must be powers of two in 64..%d, got %v", MaxTextureSize, *doc.Size), "use 64, 128, 256, 512, 1024, 2048 or 4096, or [width, height] of those")
	}
	color := func(field, s string, def [3]float64) [3]float64 {
		if s == "" {
			return def
		}
		c, err := ParseHexColorRGB(s)
		if err != nil {
			top(field, err.Error(), "use a CSS hex colour like '#8a3b2a'")
			return def
		}
		return c
	}
	unit := func(field string, v float64) float64 {
		if math.IsNaN(v) || v < 0 || v > 1 {
			top(field, fmt.Sprintf("%s must be in [0, 1], got %v", field, v), "set a value from 0 to 1")
			return clampF64(v, 0, 1)
		}
		return v
	}
	st := &TextureStack{Name: doc.Name, Seed: doc.Seed, Palette: doc.Palette, tone: refNone, toneGain: 2}
	if doc.Size != nil {
		st.Size = *doc.Size
	}
	st.baseColor = srgbVecToLinear(color("color", doc.Color, [3]float64{0.5, 0.5, 0.5}))
	st.baseRough = 0.5
	if doc.Roughness != nil {
		st.baseRough = unit("roughness", *doc.Roughness)
	}
	st.baseMetal = unit("metallic", doc.Metallic)
	if doc.Emissive != "" {
		st.baseEmis = srgbVecToLinear(color("emissive", doc.Emissive, [3]float64{}))
		st.emissive = st.baseEmis != [3]float64{}
	}
	st.occlusion = unit("occlusion", doc.Occlusion)
	st.spec = presetSpec{bumpStrength: 1, wearRoughness: 0.3, grimeColor: [3]float64{0.15, 0.13, 0.11}, secondaryColor: [3]float64{0.75, 0.75, 0.75}}
	if doc.Bump != nil {
		if b := *doc.Bump; math.IsNaN(b) || math.IsInf(b, 0) || b < 0 {
			top("bump", fmt.Sprintf("bump must be non-negative, got %v", b), "set bump >= 0")
		} else {
			st.spec.bumpStrength = b
		}
	}
	if w := doc.Wear; w != nil {
		st.spec.secondaryColor = color("wear.color", w.Color, st.spec.secondaryColor)
		if w.Roughness != nil {
			st.spec.wearRoughness = unit("wear.roughness", *w.Roughness)
		}
		st.spec.wearMetallic = st.baseMetal
		if w.Metallic != nil {
			st.spec.wearMetallic = unit("wear.metallic", *w.Metallic)
		}
		st.spec.edgeWear = unit("wear.amount", w.Amount)
		st.spec.chip = w.Chip
	}
	if g := doc.Grime; g != nil {
		st.spec.grimeColor = color("grime.color", g.Color, st.spec.grimeColor)
		st.spec.creviceGrime = unit("grime.amount", g.Amount)
	}
	if len(doc.Strips) > 0 {
		return compileTrimSheet(doc, st, errs)
	}
	if len(doc.Layers) == 0 {
		top("layers", "a texture needs at least one layer", "add a layer such as {pattern: fbm, color: ['#404040', '#c0c0c0']}")
	}
	if len(doc.Layers) > maxTextureLayers {
		top("layers", fmt.Sprintf("a texture has at most %d layers, got %d", maxTextureLayers, len(doc.Layers)), "merge layers")
	}
	names := map[string]int{}
	for i := range doc.Layers {
		l, lerrs := compileLayer(i, &doc.Layers[i], names)
		errs = append(errs, lerrs...)
		if doc.Layers[i].Name != "" {
			names[doc.Layers[i].Name] = i
		}
		st.layers = append(st.layers, l)
		if len(l.emissive) > 0 {
			st.emissive = true
		}
	}
	if doc.Tone != "" {
		if i, ok := names[doc.Tone]; ok {
			st.tone = i
		} else {
			top("tone", fmt.Sprintf("tone %q names no layer", doc.Tone), "name a layer whose field shades a -basecolor input")
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	st.finish()
	return st, nil
}

// compileTrimSheet compiles a document of strips into st: the strips stack from the top and fill the sheet's height, which size sets (512 wide and their total tall by default). The keys that shape a layer stack's surface do not apply.
func compileTrimSheet(doc TextureDoc, st *TextureStack, errs []texErr) (*TextureStack, []texErr) {
	top := func(field, msg, fix string) {
		errs = append(errs, texErr{layer: -1, field: field, msg: msg, fix: fix})
	}
	for _, k := range []struct {
		key string
		set bool
	}{{"layers", len(doc.Layers) > 0}, {"color", doc.Color != ""}, {"roughness", doc.Roughness != nil}, {"metallic", doc.Metallic != 0}, {"emissive", doc.Emissive != ""}, {"bump", doc.Bump != nil}, {"occlusion", doc.Occlusion != 0}, {"tone", doc.Tone != ""}, {"wear", doc.Wear != nil}, {"grime", doc.Grime != nil}} {
		if k.set {
			top(k.key, fmt.Sprintf("%s does not apply to a trim sheet of strips", k.key), "set it in the texture file a strip names, or drop it")
		}
	}
	if len(doc.Strips) > maxTextureLayers {
		top("strips", fmt.Sprintf("a trim sheet has at most %d strips, got %d", maxTextureLayers, len(doc.Strips)), "merge strips")
	}
	names := map[string]bool{}
	y := 0
	for i, d := range doc.Strips {
		bad := func(key, msg, fix string) {
			errs = append(errs, texErr{layer: i, strip: true, key: key, field: fmt.Sprintf("strips[%d].%s", i, key), msg: msg, fix: fix})
		}
		s := trimStrip{name: d.Name, y: y, height: d.Height, texture: d.Texture, seed: d.Seed, scale: d.Scale}
		switch {
		case d.Name == "":
			bad("name", "a strip needs a name", "name the strip, as parts map onto it by name")
		case names[d.Name]:
			bad("name", fmt.Sprintf("strip %q is declared twice", d.Name), "give every strip its own name")
		}
		names[d.Name] = true
		if !IsValidTextureSize(d.Height) {
			bad("height", fmt.Sprintf("strip height must be a power of two in 64..%d texels, got %d", MaxTextureSize, d.Height), "use 64, 128, 256, 512, ...")
		}
		switch {
		case (d.Preset == "") == (d.Texture == ""):
			bad("preset", "a strip takes exactly one of preset and texture", "set preset: to a built-in preset or texture: to a *.texture.yaml file")
		case d.Preset != "":
			p, err := ParseProcTexPreset(d.Preset)
			if err != nil {
				bad("preset", err.Error(), "use one of "+strings.Join(ProcTexPresets(), ", "))
			}
			s.preset = p
		default:
			if l := strings.ToLower(d.Texture); !strings.HasSuffix(l, ".texture.yaml") && !strings.HasSuffix(l, ".texture.yml") {
				bad("texture", fmt.Sprintf("texture must name a *.texture.yaml file, got %q", d.Texture), "point texture at a layer stack, relative to this file")
			}
		}
		if math.IsNaN(d.Scale) || math.IsInf(d.Scale, 0) || d.Scale < 0 {
			bad("scale", fmt.Sprintf("scale must be positive, got %v", d.Scale), "omit scale or set a positive number")
		}
		st.strips = append(st.strips, s)
		y += max(d.Height, 0)
	}
	w, h := 512, y
	if doc.Size != nil {
		w, h = doc.Size[0], doc.Size[1]
	}
	if y != h || !IsValidTextureSize(h) {
		top("strips", fmt.Sprintf("the strips are %d texels tall in all, but the sheet is %d", y, h), "make the strip heights add up to the sheet's height, a power of two up to 4096")
	}
	st.Size = [2]int{w, h}
	if len(errs) > 0 {
		return nil, errs
	}
	return st, nil
}

func compileLayer(i int, d *TextureLayer, names map[string]int) (texLayer, []texErr) {
	var errs []texErr
	fail := func(key, msg, fix string) {
		field := fmt.Sprintf("layers[%d]", i)
		if key != "" {
			field += "." + key
		}
		errs = append(errs, texErr{layer: i, key: key, field: field, msg: msg, fix: fix})
	}
	l := texLayer{warp: refNone, mask: refNone, mathWith: refNone, opacity: 1, src: i, floor: d.floor, lacunarity: 2, gain: 0.5, smoothness: 0.25, detail: 2, mapClamp: true, mathVal: 0.5}
	pat := strings.ToLower(strings.TrimSpace(d.Pattern))
	if k := slices.Index(texPatternNames, pat); k >= 0 {
		l.kind = texPattern(k)
	} else if k, ok := texPatternAliases[pat]; ok {
		l.kind = k
	} else {
		fail("pattern", fmt.Sprintf("unknown pattern %q", d.Pattern), "use one of: "+strings.Join(texPatternNames, ", "))
		return l, errs
	}
	if d.Name != "" {
		l.name = d.Name
		if _, ok := texDerivedNames[d.Name]; ok {
			fail("name", fmt.Sprintf("%q is a derived field and cannot name a layer", d.Name), "rename the layer")
		} else if _, dup := names[d.Name]; dup {
			fail("name", fmt.Sprintf("layer name %q is used twice", d.Name), "give each layer its own name")
		}
	}
	ref := func(key, name string) int {
		if r, ok := texDerivedNames[name]; ok {
			return r
		}
		if j, ok := names[name]; ok {
			return j
		}
		fail(key, fmt.Sprintf("%s %q names no earlier layer", key, name), "name a layer above this one, or height, slope, curvature or cavity")
		return refNone
	}
	finite := func(key string, v float64) float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			fail(key, fmt.Sprintf("%s must be finite", key), "set a number")
			return 0
		}
		return v
	}
	frac := func(key string, p *float64, def float64) float64 {
		if p == nil {
			return def
		}
		if math.IsNaN(*p) || *p < 0 || *p > 1 {
			fail(key, fmt.Sprintf("%s must be in [0, 1], got %v", key, *p), "set a value from 0 to 1")
			return def
		}
		return *p
	}

	// Pattern parameters.
	defPeriod := map[texPattern]TexPair{
		patBricks: {4, 8}, patTiles: {4, 4}, patPlanks: {2, 6}, patStripes: {8, 0},
		patGradient: {4, 4}, patScratches: {4, 4}, patWeave: {32, 32},
		patChecker: {4, 4}, patLinearGradient: {1, 1}, patSphericalGradient: {1, 1}, patDiagonalGradient: {1, 1},
	}
	period, ok := defPeriod[l.kind]
	if !ok {
		period = TexPair{8, 8}
	}
	if d.Period != nil {
		period = *d.Period
	}
	if d.Scale != nil {
		if *d.Scale < 1 || *d.Scale > 1024 {
			fail("scale", fmt.Sprintf("scale must be in 1..1024, got %d", *d.Scale), "set scale from 1 to 1024")
		} else {
			period[0] = *d.Scale
			if d.ScaleY == nil {
				period[1] = *d.Scale
			}
		}
	}
	if d.ScaleY != nil {
		if *d.ScaleY < 1 || *d.ScaleY > 1024 {
			fail("scaleY", fmt.Sprintf("scaleY must be in 1..1024, got %d", *d.ScaleY), "set scaleY from 1 to 1024")
		} else {
			period[1] = *d.ScaleY
		}
	}
	l.period = period
	minP := 1
	if l.kind == patStripes {
		minP = 0
	}
	if l.kind != patSum && l.kind != patProduct {
		if period[0] < minP || period[1] < minP || period[0] > 1024 || period[1] > 1024 || period[0]+period[1] == 0 {
			fail("period", fmt.Sprintf("period must be whole counts in %d..1024, got %v", minP, [2]int(period)), "set period: 8 or [u, v]")
		}
		if (l.kind == patVoronoi || l.kind == patWeave) && period[0] != period[1] {
			fail("period", fmt.Sprintf("%s takes one period for both axes, got %v", pat, [2]int(period)), "set period to one number")
		}
	}
	l.octaves = 4
	if d.Octaves != 0 {
		if d.Octaves < 1 || d.Octaves > 8 {
			fail("octaves", fmt.Sprintf("octaves must be in 1..8, got %d", d.Octaves), "set octaves from 1 to 8")
		} else {
			l.octaves = d.Octaves
		}
	}
	if d.Lacunarity != nil {
		if math.IsNaN(*d.Lacunarity) || math.IsInf(*d.Lacunarity, 0) || *d.Lacunarity <= 0 || *d.Lacunarity > 16 {
			fail("lacunarity", fmt.Sprintf("lacunarity must be in (0, 16], got %v", *d.Lacunarity), "set lacunarity > 0, e.g. 2")
		} else {
			l.lacunarity = *d.Lacunarity
		}
	}
	if d.Gain != nil {
		if math.IsNaN(*d.Gain) || math.IsInf(*d.Gain, 0) || *d.Gain <= 0 || *d.Gain > 2 {
			fail("gain", fmt.Sprintf("gain must be in (0, 2], got %v", *d.Gain), "set gain in (0, 2], e.g. 0.5")
		} else {
			l.gain = *d.Gain
		}
	}
	seed := int64(0)
	if d.Seed != nil {
		seed = *d.Seed
	}
	l.seed = uint64(seed)
	if outs := texOutputs[l.kind]; d.Output != "" {
		if k := slices.Index(outs, d.Output); k >= 0 {
			l.output = k
		} else if outs == nil {
			fail("output", fmt.Sprintf("pattern %s has one output; output %q does not apply", pat, d.Output), "remove output")
		} else {
			fail("output", fmt.Sprintf("pattern %s has no output %q", pat, d.Output), "use one of: "+strings.Join(outs, ", "))
		}
	}
	if d.Metric != "" {
		if k := slices.Index(texMetrics, d.Metric); k >= 0 {
			l.metric = k
		} else {
			fail("metric", fmt.Sprintf("unknown metric %q", d.Metric), "use one of: "+strings.Join(texMetrics, ", "))
		}
	}
	l.smoothness = frac("smoothness", d.Smoothness, 0.25)
	if d.Distortion != nil {
		l.distortion = finite("distortion", *d.Distortion)
	}
	if d.Detail != 0 {
		if d.Detail < 1 || d.Detail > 8 {
			fail("detail", fmt.Sprintf("detail must be in 1..8, got %d", d.Detail), "set detail from 1 to 8")
		} else {
			l.detail = d.Detail
		}
	}
	switch l.kind {
	case patBricks:
		l.offset = frac("offset", d.Offset, 0.5)
	case patTiles:
		l.offset = frac("offset", d.Offset, 0)
	}
	gapDef, jitterDef, widthDef := 0.0, 0.0, 0.02
	switch l.kind {
	case patBricks, patTiles:
		gapDef = 0.05
	case patPlanks:
		gapDef = 0.03
	case patScratches:
		jitterDef = 1
	case patStripes:
		widthDef = 0.5
	}
	l.gap = frac("gap", d.Gap, gapDef)
	l.bevel = frac("bevel", d.Bevel, 0.1)
	l.jitter = frac("jitter", d.Jitter, jitterDef)
	l.count = 3
	if d.Count != 0 {
		if d.Count < 1 || d.Count > 16 {
			fail("count", fmt.Sprintf("count must be in 1..16, got %d", d.Count), "set count from 1 to 16")
		} else {
			l.count = d.Count
		}
	}
	l.length = 0.8
	if d.Length != nil {
		if math.IsNaN(*d.Length) || *d.Length <= 0 || *d.Length > 1 {
			fail("length", fmt.Sprintf("length must be in (0, 1], got %v", *d.Length), "set a cell fraction up to 1")
		} else {
			l.length = *d.Length
		}
	}
	l.width = widthDef
	if d.Width != nil {
		if math.IsNaN(*d.Width) || *d.Width <= 0 || *d.Width > 1 {
			fail("width", fmt.Sprintf("width must be in (0, 1], got %v", *d.Width), "set a cell fraction up to 1")
		} else {
			l.width = *d.Width
		}
	}
	l.angle = finite("angle", d.Angle)
	if d.Wave != "" {
		if k := slices.Index(texWaves, d.Wave); k >= 0 {
			if l.kind == patWave && d.Wave == "square" {
				fail("wave", fmt.Sprintf("wave pattern does not support %q profile", d.Wave), "use one of: sine, triangle, saw")
			} else {
				l.wave = k
			}
		} else {
			fail("wave", fmt.Sprintf("unknown wave %q", d.Wave), "use one of: "+strings.Join(texWaves, ", "))
		}
	}
	if l.kind == patSum || l.kind == patProduct {
		if len(d.Of) == 0 {
			fail("of", pat+" needs of: the layers it combines", "list earlier layer names in of")
		}
		for _, n := range d.Of {
			l.of = append(l.of, ref("of", n))
		}
		if l.kind == patSum {
			switch {
			case len(d.Weights) == 0:
				for range d.Of {
					l.weights = append(l.weights, 1)
				}
			case len(d.Weights) != len(d.Of):
				fail("weights", fmt.Sprintf("weights has %d values for %d layers in of", len(d.Weights), len(d.Of)), "give one weight per layer, or none")
			default:
				for _, w := range d.Weights {
					l.weights = append(l.weights, finite("weights", w))
				}
			}
			l.bias = finite("bias", d.Bias)
		}
	} else if len(d.Of) > 0 || len(d.Weights) > 0 {
		fail("of", "of and weights apply to sum and product", "remove them or use pattern: sum")
	}
	if d.Warp != "" {
		l.warp = ref("warp", d.Warp)
		l.warpAmt = 1
		if d.WarpAmount != nil {
			l.warpAmt = finite("warpAmount", *d.WarpAmount)
		}
	}

	// Shaping.
	if d.Levels != nil {
		l.hasLevels = true
		l.levels = [2]float64{finite("levels", d.Levels[0]), finite("levels", d.Levels[1])}
		if l.levels[0] > l.levels[1] {
			fail("levels", fmt.Sprintf("levels %v must not decrease", l.levels), "write [low, high]")
		}
	}
	if d.MapRange != nil {
		l.hasMapRange = true
		for k := range 4 {
			l.mapRange[k] = finite("mapRange", d.MapRange[k])
		}
	}
	if d.MapClamp != nil {
		l.mapClamp = *d.MapClamp
	}
	if d.MapInterp != "" {
		if k := slices.Index(texMapInterps, d.MapInterp); k >= 0 {
			l.mapInterp = k
		} else {
			fail("mapInterp", fmt.Sprintf("unknown mapInterp %q", d.MapInterp), "use one of: "+strings.Join(texMapInterps, ", "))
		}
	}
	if d.Math != "" {
		if k := slices.Index(texMathOps, d.Math); k >= 0 {
			l.mathOp = k + 1
		} else {
			fail("math", fmt.Sprintf("unknown math %q", d.Math), "use one of: "+strings.Join(texMathOps, ", "))
		}
	}
	if d.MathValue != nil {
		l.mathVal = finite("mathValue", *d.MathValue)
	}
	if d.MathWith != "" {
		l.mathWith = ref("mathWith", d.MathWith)
	}
	if d.Pow != 0 {
		if math.IsNaN(d.Pow) || d.Pow < 0 || math.IsInf(d.Pow, 0) {
			fail("pow", fmt.Sprintf("pow must be positive, got %v", d.Pow), "set pow > 0")
		} else {
			l.pow = d.Pow
		}
	}
	if d.Steps != 0 {
		if d.Steps < 2 || d.Steps > 64 {
			fail("steps", fmt.Sprintf("steps must be in 2..64, got %d", d.Steps), "set steps from 2 to 64")
		} else {
			l.steps = d.Steps
		}
	}
	l.invert = d.Invert

	// Channels.
	if d.Mask != "" {
		l.mask = ref("mask", d.Mask)
	}
	l.opacity = frac("opacity", d.Opacity, 1)
	if d.Blend != "" {
		if k := slices.Index(texBlends, d.Blend); k >= 0 {
			l.blend = k
		} else {
			fail("blend", fmt.Sprintf("unknown blend %q", d.Blend), "use one of: "+strings.Join(texBlends, ", "))
		}
	}
	if d.RampInterp != "" {
		if k := slices.Index(texRampInterps, d.RampInterp); k >= 0 {
			l.rampInterp = k
		} else {
			fail("rampInterp", fmt.Sprintf("unknown rampInterp %q", d.RampInterp), "use one of: "+strings.Join(texRampInterps, ", "))
		}
	}
	colors := func(key string, cs TexColors) ([][3]float64, []float64) {
		if len(cs) == 0 {
			return nil, nil
		}
		type stopItem struct {
			pos float64
			col [3]float64
		}
		hasPos := false
		for _, s := range cs {
			if s.Pos != nil {
				hasPos = true
				break
			}
		}
		items := make([]stopItem, 0, len(cs))
		for idx, s := range cs {
			c, err := ParseHexColorRGB(s.Color)
			if err != nil {
				fail(key, err.Error(), "use CSS hex colours like '#8a3b2a'")
				continue
			}
			p := 0.0
			if len(cs) > 1 {
				p = float64(idx) / float64(len(cs)-1)
			}
			if s.Pos != nil {
				if math.IsNaN(*s.Pos) || *s.Pos < 0 || *s.Pos > 1 {
					fail(key, fmt.Sprintf("%s stop pos must be in [0, 1], got %v", key, *s.Pos), "set pos from 0 to 1")
				} else {
					p = *s.Pos
				}
			}
			items = append(items, stopItem{pos: p, col: srgbVecToLinear(c)})
		}
		if hasPos && len(items) > 1 {
			slices.SortStableFunc(items, func(a, b stopItem) int {
				if a.pos < b.pos {
					return -1
				}
				if a.pos > b.pos {
					return 1
				}
				return 0
			})
		}
		out := make([][3]float64, len(items))
		var pos []float64
		if hasPos {
			pos = make([]float64, len(items))
		}
		for idx, it := range items {
			out[idx] = it.col
			if hasPos {
				pos[idx] = it.pos
			}
		}
		return out, pos
	}
	l.color, l.colorPos = colors("color", d.Color)
	if d.colorLin != nil {
		l.color = d.colorLin
		l.colorPos = nil
	}
	l.emissive, l.emissivePos = colors("emissive", d.Emissive)
	if d.HSV != nil {
		l.hasHSV = true
		l.hsv = [3]float64{finite("hsv", d.HSV[0]), finite("hsv", d.HSV[1]), finite("hsv", d.HSV[2])}
		if l.hsv[1] < 0 || l.hsv[2] < 0 {
			fail("hsv", fmt.Sprintf("hsv saturation and value multipliers must be non-negative, got %v", l.hsv), "use [hueShift, satMul >= 0, valMul >= 0]")
		}
	}
	if d.BrightnessContrast != nil {
		l.hasBC = true
		l.bc = [2]float64{finite("brightnessContrast", d.BrightnessContrast[0]), finite("brightnessContrast", d.BrightnessContrast[1])}
	}
	units := func(key string, vs []float64) []float64 {
		for _, v := range vs {
			if math.IsNaN(v) || v < 0 || v > 1 {
				fail(key, fmt.Sprintf("%s values must be in [0, 1], got %v", key, v), "set values from 0 to 1")
			}
		}
		return vs
	}
	l.rough = units("roughness", d.Roughness)
	l.metal = units("metallic", d.Metallic)
	l.height = finite("height", d.Height)
	return l, errs
}

// finish assigns stages and shared generators.
func (st *TextureStack) finish() {
	dirty := false
	stage := 0
	st.stages = nil
	for i := range st.layers {
		l := &st.layers[i]
		derived := l.mask < 0 && l.mask != refNone || l.warp < 0 && l.warp != refNone || l.mathWith < 0 && l.mathWith != refNone
		for _, r := range l.of {
			derived = derived || r < 0
		}
		if derived && dirty {
			stage++
			st.stages = append(st.stages, i)
			dirty = false
		}
		l.stage = stage
		if l.height != 0 {
			dirty = true
		}
		l.src = i
		for j := 0; j < i; j++ {
			if sameGenerator(&st.layers[j], l) {
				l.src = st.layers[j].src
				break
			}
		}
	}
}

// sameGenerator reports whether a and b evaluate the same generator, so b reuses a's outputs.
func sameGenerator(a, b *texLayer) bool {
	if a.kind != b.kind || a.kind == patSum || a.kind == patProduct || a.period != b.period || a.floor != b.floor || a.seed != b.seed || a.warp != b.warp || a.warpAmt != b.warpAmt || a.stage != b.stage {
		return false
	}
	return a.octaves == b.octaves && a.lacunarity == b.lacunarity && a.gain == b.gain && a.metric == b.metric && a.smoothness == b.smoothness && a.offset == b.offset && a.gap == b.gap && a.bevel == b.bevel && a.jitter == b.jitter && a.count == b.count && a.length == b.length && a.width == b.width && a.angle == b.angle && a.wave == b.wave && a.distortion == b.distortion && a.detail == b.detail
}
