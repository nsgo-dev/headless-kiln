package sceneassembly

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"go.yaml.in/yaml/v3"
)

// TextureDoc is a *.texture.yaml procedural material: base surface values and an ordered stack of pattern layers, each a scalar field that may paint the material's channels and feed later layers' masks and sums.
type TextureDoc struct {
	Version int                 `yaml:"version"`
	Name    string              `yaml:"name,omitempty"`
	Size    *scenecore3.TexPair `yaml:"size,omitempty"`
	Seed    int64               `yaml:"seed,omitempty"`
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
	// Graph makes the file a node graph in place of layers: named fields that read each other in any order, painted in the order its paint steps list.
	Graph *TextureGraph `yaml:"graph,omitempty"`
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
	Name               string              `yaml:"name,omitempty"`
	Pattern            string              `yaml:"pattern"`
	Period             *scenecore3.TexPair `yaml:"period,omitempty"`
	Octaves            int                 `yaml:"octaves,omitempty"`
	Lacunarity         *float64            `yaml:"lacunarity,omitempty"`
	Gain               *float64            `yaml:"gain,omitempty"`
	Seed               *int64              `yaml:"seed,omitempty"`
	Output             string              `yaml:"output,omitempty"`
	Metric             string              `yaml:"metric,omitempty"`
	Smoothness         *float64            `yaml:"smoothness,omitempty"`
	Offset             *float64            `yaml:"offset,omitempty"`
	Gap                *float64            `yaml:"gap,omitempty"`
	Bevel              *float64            `yaml:"bevel,omitempty"`
	Jitter             *float64            `yaml:"jitter,omitempty"`
	Count              int                 `yaml:"count,omitempty"`
	Length             *float64            `yaml:"length,omitempty"`
	Width              *float64            `yaml:"width,omitempty"`
	Angle              float64             `yaml:"angle,omitempty"`
	Wave               string              `yaml:"wave,omitempty"`
	Distortion         *float64            `yaml:"distortion,omitempty"`
	Detail             int                 `yaml:"detail,omitempty"`
	Scale              *int                `yaml:"scale,omitempty"`
	ScaleY             *int                `yaml:"scaleY,omitempty"`
	Of                 []string            `yaml:"of,omitempty"`
	Weights            []float64           `yaml:"weights,omitempty"`
	Bias               float64             `yaml:"bias,omitempty"`
	Warp               string              `yaml:"warp,omitempty"`
	WarpAmount         *float64            `yaml:"warpAmount,omitempty"`
	Levels             *[2]float64         `yaml:"levels,omitempty"`
	MapRange           *[4]float64         `yaml:"mapRange,omitempty"`
	MapClamp           *bool               `yaml:"mapClamp,omitempty"`
	MapInterp          string              `yaml:"mapInterp,omitempty"`
	Math               string              `yaml:"math,omitempty"`
	MathValue          *float64            `yaml:"mathValue,omitempty"`
	MathWith           string              `yaml:"mathWith,omitempty"`
	Pow                float64             `yaml:"pow,omitempty"`
	Steps              int                 `yaml:"steps,omitempty"`
	Invert             bool                `yaml:"invert,omitempty"`
	Mask               string              `yaml:"mask,omitempty"`
	Opacity            *float64            `yaml:"opacity,omitempty"`
	Blend              string              `yaml:"blend,omitempty"`
	RampInterp         string              `yaml:"rampInterp,omitempty"`
	Color              TexColors           `yaml:"color,omitempty"`
	HSV                *[3]float64         `yaml:"hsv,omitempty"`
	BrightnessContrast *[2]float64         `yaml:"brightnessContrast,omitempty"`
	Roughness          TexValues           `yaml:"roughness,omitempty"`
	Metallic           TexValues           `yaml:"metallic,omitempty"`
	Height             float64             `yaml:"height,omitempty"`
	Emissive           TexColors           `yaml:"emissive,omitempty"`

	// floor is the smallest period each axis keeps under a scale below 1; built-in presets set it so their patterns keep their historical frequencies.
	floor [2]int
	// colorLin replaces Color with linear stops; built-in presets derive them from their sRGB colours exactly as before the layer stack.
	colorLin [][3]float64
	// The keys only a graph node takes, which compileGraph copies from its TextureNode.
	vector, space, op string
	frequency, factor *float64
	value             *[3]float64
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
	PatNoise texPattern = iota
	PatFBM
	PatVoronoi
	PatBricks
	PatTiles
	PatPlanks
	PatStripes
	PatGradient
	PatScratches
	PatWeave
	PatSum
	PatProduct
	PatPerlin
	PatMusgrave
	PatRidged
	PatHeteroTerrain
	PatWave
	PatChecker
	PatLinearGradient
	PatSphericalGradient
	PatDiagonalGradient
	PatHexes
	PatSolid

	// The graph-only kinds follow: PatField is a paint step's or the height's read of a node, the rest are the node kinds texGraphKinds names.
	PatField
	PatHeightMap
	PatSlopeMap
	PatCurvatureMap
	PatCavityMap
	PatUV
	PatPosition
	PatNormal
	PatVector
	PatCombine
	PatSeparate
	PatVMath
	PatNoise3D
	PatFBM3D
	PatVoronoi3D
)

// texPatternNames are the pattern names in texPattern order; texPatternAliases maps the alternative names.
var (
	texPatternNames = []string{
		"noise", "fbm", "voronoi", "bricks", "tiles", "planks", "stripes", "gradient", "scratches", "weave", "sum", "product",
		"perlin", "musgrave", "ridged", "hetero_terrain", "wave", "checker", "linear_gradient", "spherical_gradient", "diagonal_gradient", "hexes", "solid",
	}
	texPatternAliases = map[string]texPattern{"cells": PatVoronoi}
)

// texOutputs are the outputs each pattern offers, the first being its default.
var texOutputs = map[texPattern][]string{
	PatVoronoi: {"f1", "edge", "cell", "f2", "smooth_f1", "f2_minus_f1"},
	PatBricks:  {"height", "mask", "cell", "edge"},
	PatTiles:   {"height", "mask", "cell", "edge"},
	PatPlanks:  {"height", "mask", "cell", "edge"},
	PatHexes:   {"height", "mask", "cell", "edge"},
	PatWeave:   {"height", "weft"},
	PatWave:    {"bands", "rings"},
	// Graph kinds.
	PatSeparate:  {"x", "y", "z"},
	PatVoronoi3D: {"f1", "edge", "cell"},
}

const (
	MetricEuclidean = iota
	MetricManhattan
	MetricChebychev
)

var TexMetrics = []string{"euclidean", "manhattan", "chebychev"}

const (
	RampLinear = iota
	RampConstant
	RampEase
	RampBSpline
)

var texRampInterps = []string{"linear", "constant", "ease", "bspline"}

const (
	MapInterpLinear = iota
	MapInterpStepped
	MapInterpSmoothstep
	MapInterpSmootherstep
)

var texMapInterps = []string{"linear", "stepped", "smoothstep", "smootherstep"}

const (
	MathNone = iota
	MathAbs
	MathSin
	MathCos
	MathFract
	MathSnap
	MathMin
	MathMax
	MathPingPong
)

var texMathOps = []string{"abs", "sin", "cos", "fract", "snap", "min", "max", "pingpong"}

// Derived fields read the stack's height as the layers before the reading layer leave it.
const (
	RefNone      = math.MinInt32
	RefHeight    = -1
	RefSlope     = -2
	RefCurvature = -3
	RefCavity    = -4
)

var texDerivedNames = map[string]int{"height": RefHeight, "slope": RefSlope, "curvature": RefCurvature, "cavity": RefCavity}

var texWaves = []string{"sine", "triangle", "saw", "square"}

const (
	BlendMix = iota
	BlendMultiply
	BlendAdd
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendSoftLight
	BlendColorDodge
	BlendColorBurn
	BlendDifference
	BlendExclusion
)

var TexBlends = []string{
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

	BaseColor [3]float64 `json:"-" yaml:"-" xml:"-"` // linear
	BaseRough float64
	BaseMetal float64    `json:"-" yaml:"-" xml:"-"`
	BaseEmis  [3]float64 `json:"-" yaml:"-" xml:"-"` // linear
	Occlusion float64
	Tone      int `json:"-" yaml:"-" xml:"-"`
	ToneGain  float64
	Spec      sceneproctex.PresetSpec
	Layers    []TexLayer `json:"-" yaml:"-" xml:"-"`
	Stages    []int      // first layer of each stage after the first
	Emissive  bool       `json:"-" yaml:"-" xml:"-"`
	// strips, when set, make the stack a trim sheet of these bands instead of layers.
	Strips []trimStrip `json:"-" yaml:"-" xml:"-"`
	// Graph reports a stack compiled from a graph: its layers are the nodes in dependency order, then a PatField layer per paint step and one for the height.
	Graph bool `json:"-" yaml:"-" xml:"-"`
	// Spatial reports a graph that samples a surface's position or normal, which only a model has, so it bakes onto one (Bake3DAtlas) and not into a flat tile.
	Spatial bool `json:"-" yaml:"-" xml:"-"`
}

// trimStrip is a compiled strip: rows y to y+height of the sheet, synthesized from a preset or, once ResolveStrips has read it, the stack of its texture file.
type trimStrip struct {
	Name      string `json:"-" yaml:"-" xml:"-"`
	Y, Height int
	Preset    sceneproctex.ProcTexPreset
	Texture   string        `json:"-" yaml:"-" xml:"-"`
	Stack     *TextureStack `json:"-" yaml:"-" xml:"-"`
	Seed      int64
	Scale     float64
}

// IsTrimSheet reports whether the stack is a trim sheet of strips.
func (st *TextureStack) IsTrimSheet() bool { return len(st.Strips) > 0 }

// ResolveStrips parses the texture file each strip names; read returns a file's path and contents given the path the strip wrote, relative to the sheet's file.
func (st *TextureStack) ResolveStrips(read func(rel string) (string, []byte, error)) error {
	for i := range st.Strips {
		s := &st.Strips[i]
		if s.Texture == "" || s.Stack != nil {
			continue
		}
		path, raw, err := read(s.Texture)
		if err != nil {
			return fmt.Errorf("strip %q: %w", s.Name, err)
		}
		sub, ds := ParseTexture(path, raw)
		if len(ds) > 0 {
			return fmt.Errorf("strip %q: %s", s.Name, ds[0].String())
		}
		if sub.IsTrimSheet() {
			return fmt.Errorf("strip %q: %s is a trim sheet itself; a strip takes a preset or a layer stack", s.Name, path)
		}
		s.Stack = sub
	}
	return nil
}

type TexLayer struct {
	name        string
	Kind        texPattern `json:"-" yaml:"-" xml:"-"`
	Period      [2]int     `json:"-" yaml:"-" xml:"-"`
	Floor       [2]int
	Octaves     int
	Lacunarity  float64 `json:"-" yaml:"-" xml:"-"`
	Gain        float64
	Count       int
	Steps       int `json:"-" yaml:"-" xml:"-"`
	Seed        uint64
	Output      int
	Metric      int `json:"-" yaml:"-" xml:"-"`
	Smoothness  float64
	Offset      float64 `json:"-" yaml:"-" xml:"-"`
	Gap         float64
	Bevel       float64
	Jitter      float64 `json:"-" yaml:"-" xml:"-"`
	Length      float64
	Width       float64 `json:"-" yaml:"-" xml:"-"`
	Angle       float64 `json:"-" yaml:"-" xml:"-"`
	Wave        int
	Distortion  float64
	Detail      int       `json:"-" yaml:"-" xml:"-"`
	Of          []int     `json:"-" yaml:"-" xml:"-"`
	Weights     []float64 `json:"-" yaml:"-" xml:"-"`
	Bias        float64   `json:"-" yaml:"-" xml:"-"`
	Warp        int
	WarpAmt     float64
	HasLevels   bool       `json:"-" yaml:"-" xml:"-"`
	Levels      [2]float64 `json:"-" yaml:"-" xml:"-"`
	HasMapRange bool
	MapRange    [4]float64
	MapClamp    bool `json:"-" yaml:"-" xml:"-"`
	MapInterp   int
	MathOp      int     `json:"-" yaml:"-" xml:"-"`
	MathVal     float64 `json:"-" yaml:"-" xml:"-"`
	MathWith    int
	Pow         float64
	Invert      bool `json:"-" yaml:"-" xml:"-"`
	Mask        int
	Opacity     float64
	Blend       int `json:"-" yaml:"-" xml:"-"`
	RampInterp  int
	Color       [][3]float64 `json:"-" yaml:"-" xml:"-"`
	ColorPos    []float64
	HasHSV      bool
	Hsv         [3]float64 `json:"-" yaml:"-" xml:"-"`
	HasBC       bool
	Bc          [2]float64
	Rough       []float64 `json:"-" yaml:"-" xml:"-"`
	Metal       []float64 `json:"-" yaml:"-" xml:"-"`
	Height      float64
	Emissive    [][3]float64 `json:"-" yaml:"-" xml:"-"`
	EmissivePos []float64
	Stage       int
	Src         int `json:"-" yaml:"-" xml:"-"` // index of the first layer sharing this layer's generator, whose outputs it reuses

	// Vec reports a graph node whose value is a vector rather than a field.
	Vec bool `json:"-" yaml:"-" xml:"-"`
	// Vector is the vector node a pattern reads its (u, v) from, or a 3D sampler its point, RefNone for the pattern's UV or the object-space position.
	Vector int `json:"-" yaml:"-" xml:"-"`
	// Space is a position or normal node's SpaceObject or SpaceWorld.
	Space int `json:"-" yaml:"-" xml:"-"`
	// Freq multiplies a 3D sampler's point.
	Freq float64 `json:"-" yaml:"-" xml:"-"`
	// VOp is a vmath node's operation, one of the VMath constants.
	VOp int `json:"-" yaml:"-" xml:"-"`
	// Factor is a vmath scale node's multiplier.
	Factor float64 `json:"-" yaml:"-" xml:"-"`
	// Value is a vector node's constant.
	Value [3]float64 `json:"-" yaml:"-" xml:"-"`
}

// Name is the layer's or graph node's name, "" for an unnamed layer or a graph's paint step.
func (l *TexLayer) Name() string { return l.name }

func (l *TexLayer) Writes() bool {
	return len(l.Color) > 0 || l.HasHSV || l.HasBC || len(l.Rough) > 0 || len(l.Metal) > 0 || l.Height != 0 || len(l.Emissive) > 0
}

// ParseTexture strictly decodes and validates a *.texture.yaml document.
func ParseTexture(path string, data []byte) (*TextureStack, []diag.Diagnostic) {
	var doc TextureDoc
	if ds := sceneparams.DecodeStrict(path, "texture", data, &doc, nil); ds != nil {
		return nil, ds
	}
	var root yaml.Node
	_ = yaml.Unmarshal(data, &root)
	// layerLine finds entry i of the sequence at the dotted path seq, such as layers or graph.nodes, and its key.
	layerLine := func(seq string, i int, key string) (int, int) {
		if len(root.Content) == 0 {
			return 0, 0
		}
		node := root.Content[0]
		for part := range strings.SplitSeq(seq, ".") {
			var next *yaml.Node
			for k := 0; node.Kind == yaml.MappingNode && k+1 < len(node.Content); k += 2 {
				if node.Content[k].Value == part {
					next = node.Content[k+1]
					break
				}
			}
			if next == nil {
				return 0, 0
			}
			node = next
		}
		if node.Kind != yaml.SequenceNode || i >= len(node.Content) {
			return 0, 0
		}
		item := node.Content[i]
		for j := 0; key != "" && j+1 < len(item.Content); j += 2 {
			if item.Content[j].Value == key {
				return item.Content[j].Line, item.Content[j].Column
			}
		}
		return item.Line, item.Column
	}
	st, errs := compileTexture(doc)
	var ds []diag.Diagnostic
	for _, e := range errs {
		d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: path, Field: e.field, Message: e.msg, Fix: e.fix}
		if e.layer >= 0 {
			seq := e.seq
			if seq == "" {
				seq = "layers"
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
	// layer is the index of the entry at fault in the sequence seq names (layers when empty, strips, graph.nodes or graph.paint), -1 for a top-level key.
	layer      int
	seq        string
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
	if doc.Size != nil && (!scenecore5.IsValidTextureSize(doc.Size[0]) || !scenecore5.IsValidTextureSize(doc.Size[1])) {
		top("size", fmt.Sprintf("size must be powers of two in 64..%d, got %v", scenecore3.MaxTextureSize, *doc.Size), "use 64, 128, 256, 512, 1024, 2048 or 4096, or [width, height] of those")
	}
	color := func(field, s string, def [3]float64) [3]float64 {
		if s == "" {
			return def
		}
		c, err := sceneproctex.ParseHexColorRGB(s)
		if err != nil {
			top(field, err.Error(), "use a CSS hex colour like '#8a3b2a'")
			return def
		}
		return c
	}
	unit := func(field string, v float64) float64 {
		if math.IsNaN(v) || v < 0 || v > 1 {
			top(field, fmt.Sprintf("%s must be in [0, 1], got %v", field, v), "set a value from 0 to 1")
			return scenesculpt.ClampF64(v, 0, 1)
		}
		return v
	}
	st := &TextureStack{Name: doc.Name, Seed: doc.Seed, Palette: doc.Palette, Tone: RefNone, ToneGain: 2}
	if doc.Size != nil {
		st.Size = *doc.Size
	}
	st.BaseColor = sceneproctex.SrgbVecToLinear(color("color", doc.Color, [3]float64{0.5, 0.5, 0.5}))
	st.BaseRough = 0.5
	if doc.Roughness != nil {
		st.BaseRough = unit("roughness", *doc.Roughness)
	}
	st.BaseMetal = unit("metallic", doc.Metallic)
	if doc.Emissive != "" {
		st.BaseEmis = sceneproctex.SrgbVecToLinear(color("emissive", doc.Emissive, [3]float64{}))
		st.Emissive = st.BaseEmis != [3]float64{}
	}
	st.Occlusion = unit("occlusion", doc.Occlusion)
	st.Spec = sceneproctex.PresetSpec{BumpStrength: 1, WearRoughness: 0.3, GrimeColor: [3]float64{0.15, 0.13, 0.11}, SecondaryColor: [3]float64{0.75, 0.75, 0.75}}
	if doc.Bump != nil {
		if b := *doc.Bump; math.IsNaN(b) || math.IsInf(b, 0) || b < 0 {
			top("bump", fmt.Sprintf("bump must be non-negative, got %v", b), "set bump >= 0")
		} else {
			st.Spec.BumpStrength = b
		}
	}
	if w := doc.Wear; w != nil {
		st.Spec.SecondaryColor = color("wear.color", w.Color, st.Spec.SecondaryColor)
		if w.Roughness != nil {
			st.Spec.WearRoughness = unit("wear.roughness", *w.Roughness)
		}
		st.Spec.WearMetallic = st.BaseMetal
		if w.Metallic != nil {
			st.Spec.WearMetallic = unit("wear.metallic", *w.Metallic)
		}
		st.Spec.EdgeWear = unit("wear.amount", w.Amount)
		st.Spec.Chip = w.Chip
	}
	if g := doc.Grime; g != nil {
		st.Spec.GrimeColor = color("grime.color", g.Color, st.Spec.GrimeColor)
		st.Spec.CreviceGrime = unit("grime.amount", g.Amount)
	}
	if len(doc.Strips) > 0 {
		return compileTrimSheet(doc, st, errs)
	}
	if doc.Graph != nil {
		return compileGraph(doc, st, errs)
	}
	if len(doc.Layers) == 0 {
		top("layers", "a texture needs at least one layer", "add a layer such as {pattern: fbm, color: ['#404040', '#c0c0c0']}")
	}
	if len(doc.Layers) > maxTextureLayers {
		top("layers", fmt.Sprintf("a texture has at most %d layers, got %d", maxTextureLayers, len(doc.Layers)), "merge layers")
	}
	names := map[string]int{}
	for i := range doc.Layers {
		l, lerrs := compileLayer(i, &doc.Layers[i], names, layerScope{seq: "layers"})
		errs = append(errs, lerrs...)
		if doc.Layers[i].Name != "" {
			names[doc.Layers[i].Name] = i
		}
		st.Layers = append(st.Layers, l)
		if len(l.Emissive) > 0 {
			st.Emissive = true
		}
	}
	if doc.Tone != "" {
		if i, ok := names[doc.Tone]; ok {
			st.Tone = i
		} else {
			top("tone", fmt.Sprintf("tone %q names no layer", doc.Tone), "name a layer whose field shades a -basecolor input")
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	st.Finish()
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
	}{{"layers", len(doc.Layers) > 0}, {"graph", doc.Graph != nil}, {"color", doc.Color != ""}, {"roughness", doc.Roughness != nil}, {"metallic", doc.Metallic != 0}, {"emissive", doc.Emissive != ""}, {"bump", doc.Bump != nil}, {"occlusion", doc.Occlusion != 0}, {"tone", doc.Tone != ""}, {"wear", doc.Wear != nil}, {"grime", doc.Grime != nil}} {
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
			errs = append(errs, texErr{layer: i, seq: "strips", key: key, field: fmt.Sprintf("strips[%d].%s", i, key), msg: msg, fix: fix})
		}
		s := trimStrip{Name: d.Name, Y: y, Height: d.Height, Texture: d.Texture, Seed: d.Seed, Scale: d.Scale}
		switch {
		case d.Name == "":
			bad("name", "a strip needs a name", "name the strip, as parts map onto it by name")
		case names[d.Name]:
			bad("name", fmt.Sprintf("strip %q is declared twice", d.Name), "give every strip its own name")
		}
		names[d.Name] = true
		if !scenecore5.IsValidTextureSize(d.Height) {
			bad("height", fmt.Sprintf("strip height must be a power of two in 64..%d texels, got %d", scenecore3.MaxTextureSize, d.Height), "use 64, 128, 256, 512, ...")
		}
		switch {
		case (d.Preset == "") == (d.Texture == ""):
			bad("preset", "a strip takes exactly one of preset and texture", "set preset: to a built-in preset or texture: to a *.texture.yaml file")
		case d.Preset != "":
			p, err := sceneproctex.ParseProcTexPreset(d.Preset)
			if err != nil {
				bad("preset", err.Error(), "use one of "+strings.Join(sceneproctex.ProcTexPresets(), ", "))
			}
			s.Preset = p
		default:
			if l := strings.ToLower(d.Texture); !strings.HasSuffix(l, ".texture.yaml") && !strings.HasSuffix(l, ".texture.yml") {
				bad("texture", fmt.Sprintf("texture must name a *.texture.yaml file, got %q", d.Texture), "point texture at a layer stack, relative to this file")
			}
		}
		if math.IsNaN(d.Scale) || math.IsInf(d.Scale, 0) || d.Scale < 0 {
			bad("scale", fmt.Sprintf("scale must be positive, got %v", d.Scale), "omit scale or set a positive number")
		}
		st.Strips = append(st.Strips, s)
		y += max(d.Height, 0)
	}
	w, h := 512, y
	if doc.Size != nil {
		w, h = doc.Size[0], doc.Size[1]
	}
	if y != h || !scenecore5.IsValidTextureSize(h) {
		top("strips", fmt.Sprintf("the strips are %d texels tall in all, but the sheet is %d", y, h), "make the strip heights add up to the sheet's height, a power of two up to 4096")
	}
	st.Size = [2]int{w, h}
	if len(errs) > 0 {
		return nil, errs
	}
	return st, nil
}

// layerScope is where compileLayer's entry sits: a layer, a graph node, which may name any node and take the graph's node kinds, or a graph paint step, which paints the field it names.
type layerScope struct {
	// seq is the entry's sequence: layers, graph.nodes or graph.paint.
	seq          string
	graph, paint bool
}

func compileLayer(i int, d *TextureLayer, names map[string]int, sc layerScope) (TexLayer, []texErr) {
	var errs []texErr
	fail := func(key, msg, fix string) {
		field := fmt.Sprintf("%s[%d]", sc.seq, i)
		if key != "" {
			field += "." + key
		}
		errs = append(errs, texErr{layer: i, seq: sc.seq, key: key, field: field, msg: msg, fix: fix})
	}
	l := TexLayer{Warp: RefNone, Mask: RefNone, MathWith: RefNone, Vector: RefNone, Opacity: 1, Src: i, Floor: d.floor, Lacunarity: 2, Gain: 0.5, Smoothness: 0.25, Detail: 2, MapClamp: true, MathVal: 0.5, Freq: 1, Factor: 1}
	pat := strings.ToLower(strings.TrimSpace(d.Pattern))
	ofKey := "of"
	switch {
	case sc.paint:
		l.Kind, pat, ofKey = PatField, "paint", "field"
	case slices.Contains(texPatternNames, pat):
		l.Kind = texPattern(slices.Index(texPatternNames, pat))
	case texPatternAliases[pat] != 0:
		l.Kind = texPatternAliases[pat]
	case sc.graph && texGraphKinds[pat] != 0:
		l.Kind = texGraphKinds[pat]
	case sc.graph:
		fail("node", fmt.Sprintf("unknown node %q", d.Pattern), "use one of: "+strings.Join(append(slices.Clone(texPatternNames), texGraphKindNames...), ", "))
		return l, errs
	default:
		fail("pattern", fmt.Sprintf("unknown pattern %q", d.Pattern), formspec.ValueFix("pattern", d.Pattern, texPatternNames, "use one of: "+strings.Join(texPatternNames, ", ")))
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
			if sc.graph {
				fail(key, fmt.Sprintf("%s %q: a graph reads a field's %s through a node", key, name, name), fmt.Sprintf("add a node {name: ..., node: %s, of: [<field>]} and name it here", name))
				return RefNone
			}
			return r
		}
		if j, ok := names[name]; ok {
			return j
		}
		if sc.graph {
			fail(key, fmt.Sprintf("%s %q names no node", key, name), "name a node of graph.nodes")
			return RefNone
		}
		fail(key, fmt.Sprintf("%s %q names no earlier layer", key, name), "name a layer above this one, or height, slope, curvature or cavity")
		return RefNone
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
	defPeriod := map[texPattern]scenecore3.TexPair{
		PatBricks: {4, 8}, PatTiles: {4, 4}, PatPlanks: {2, 6}, PatStripes: {8, 0},
		PatGradient: {4, 4}, PatScratches: {4, 4}, PatWeave: {32, 32},
		PatChecker: {4, 4}, PatLinearGradient: {1, 1}, PatSphericalGradient: {1, 1}, PatDiagonalGradient: {1, 1}, PatHexes: {7, 4},
	}
	period, ok := defPeriod[l.Kind]
	if !ok {
		period = scenecore3.TexPair{8, 8}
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
	l.Period = period
	minP := 1
	if l.Kind == PatStripes {
		minP = 0
	}
	if l.Kind == PatSolid && (d.Period != nil || d.Scale != nil || d.ScaleY != nil) {
		fail("period", "solid is the same everywhere and takes no period", "remove it")
	}
	if l.Kind >= PatField && (d.Period != nil || d.Scale != nil || d.ScaleY != nil) {
		fail("period", fmt.Sprintf("period applies to the 2D patterns, not to node %s", pat), "remove it; scale a 3D sampler's point with frequency")
	}
	if l.Kind != PatSum && l.Kind != PatProduct && l.Kind < PatField {
		if period[0] < minP || period[1] < minP || period[0] > 1024 || period[1] > 1024 || period[0]+period[1] == 0 {
			fail("period", fmt.Sprintf("period must be whole counts in %d..1024, got %v", minP, [2]int(period)), "set period: 8 or [u, v]")
		}
		if (l.Kind == PatVoronoi || l.Kind == PatWeave) && period[0] != period[1] {
			fail("period", fmt.Sprintf("%s takes one period for both axes, got %v", pat, [2]int(period)), "set period to one number")
		}
	}
	l.Octaves = 4
	if d.Octaves != 0 {
		if d.Octaves < 1 || d.Octaves > 8 {
			fail("octaves", fmt.Sprintf("octaves must be in 1..8, got %d", d.Octaves), "set octaves from 1 to 8")
		} else {
			l.Octaves = d.Octaves
		}
	}
	if d.Lacunarity != nil {
		if math.IsNaN(*d.Lacunarity) || math.IsInf(*d.Lacunarity, 0) || *d.Lacunarity <= 0 || *d.Lacunarity > 16 {
			fail("lacunarity", fmt.Sprintf("lacunarity must be in (0, 16], got %v", *d.Lacunarity), "set lacunarity > 0, e.g. 2")
		} else {
			l.Lacunarity = *d.Lacunarity
		}
	}
	if d.Gain != nil {
		if math.IsNaN(*d.Gain) || math.IsInf(*d.Gain, 0) || *d.Gain <= 0 || *d.Gain > 2 {
			fail("gain", fmt.Sprintf("gain must be in (0, 2], got %v", *d.Gain), "set gain in (0, 2], e.g. 0.5")
		} else {
			l.Gain = *d.Gain
		}
	}
	seed := int64(0)
	if d.Seed != nil {
		seed = *d.Seed
	}
	l.Seed = uint64(seed)
	if outs := texOutputs[l.Kind]; d.Output != "" {
		if k := slices.Index(outs, d.Output); k >= 0 {
			l.Output = k
		} else if outs == nil {
			fail("output", fmt.Sprintf("pattern %s has one output; output %q does not apply", pat, d.Output), "remove output")
		} else {
			fail("output", fmt.Sprintf("pattern %s has no output %q", pat, d.Output), "use one of: "+strings.Join(outs, ", "))
		}
	}
	if d.Metric != "" {
		if k := slices.Index(TexMetrics, d.Metric); k >= 0 {
			l.Metric = k
		} else {
			fail("metric", fmt.Sprintf("unknown metric %q", d.Metric), "use one of: "+strings.Join(TexMetrics, ", "))
		}
	}
	l.Smoothness = frac("smoothness", d.Smoothness, 0.25)
	if d.Distortion != nil {
		l.Distortion = finite("distortion", *d.Distortion)
	}
	if d.Detail != 0 {
		if d.Detail < 1 || d.Detail > 8 {
			fail("detail", fmt.Sprintf("detail must be in 1..8, got %d", d.Detail), "set detail from 1 to 8")
		} else {
			l.Detail = d.Detail
		}
	}
	switch l.Kind {
	case PatBricks:
		l.Offset = frac("offset", d.Offset, 0.5)
	case PatTiles:
		l.Offset = frac("offset", d.Offset, 0)
	}
	gapDef, jitterDef, widthDef := 0.0, 0.0, 0.02
	switch l.Kind {
	case PatBricks, PatTiles, PatHexes:
		gapDef = 0.05
	case PatPlanks:
		gapDef = 0.03
	case PatScratches:
		jitterDef = 1
	case PatStripes:
		widthDef = 0.5
	}
	l.Gap = frac("gap", d.Gap, gapDef)
	l.Bevel = frac("bevel", d.Bevel, 0.1)
	l.Jitter = frac("jitter", d.Jitter, jitterDef)
	l.Count = 3
	if d.Count != 0 {
		if d.Count < 1 || d.Count > 16 {
			fail("count", fmt.Sprintf("count must be in 1..16, got %d", d.Count), "set count from 1 to 16")
		} else {
			l.Count = d.Count
		}
	}
	l.Length = 0.8
	if d.Length != nil {
		if math.IsNaN(*d.Length) || *d.Length <= 0 || *d.Length > 1 {
			fail("length", fmt.Sprintf("length must be in (0, 1], got %v", *d.Length), "set a cell fraction up to 1")
		} else {
			l.Length = *d.Length
		}
	}
	l.Width = widthDef
	if d.Width != nil {
		if math.IsNaN(*d.Width) || *d.Width <= 0 || *d.Width > 1 {
			fail("width", fmt.Sprintf("width must be in (0, 1], got %v", *d.Width), "set a cell fraction up to 1")
		} else {
			l.Width = *d.Width
		}
	}
	l.Angle = finite("angle", d.Angle)
	if d.Wave != "" {
		if k := slices.Index(texWaves, d.Wave); k >= 0 {
			if l.Kind == PatWave && d.Wave == "square" {
				fail("wave", fmt.Sprintf("wave pattern does not support %q profile", d.Wave), "use one of: sine, triangle, saw")
			} else {
				l.Wave = k
			}
		} else {
			fail("wave", fmt.Sprintf("unknown wave %q", d.Wave), "use one of: "+strings.Join(texWaves, ", "))
		}
	}
	if l.Kind >= PatField && graphTakesOf(l.Kind) {
		for _, n := range d.Of {
			l.Of = append(l.Of, ref(ofKey, n))
		}
		if len(d.Weights) > 0 {
			fail("weights", "weights apply to sum", "remove weights")
		}
	} else if l.Kind == PatSum || l.Kind == PatProduct {
		if len(d.Of) == 0 {
			fail("of", pat+" needs of: the layers it combines", "list earlier layer names in of")
		}
		for _, n := range d.Of {
			l.Of = append(l.Of, ref("of", n))
		}
		if l.Kind == PatSum {
			switch {
			case len(d.Weights) == 0:
				for range d.Of {
					l.Weights = append(l.Weights, 1)
				}
			case len(d.Weights) != len(d.Of):
				fail("weights", fmt.Sprintf("weights has %d values for %d layers in of", len(d.Weights), len(d.Of)), "give one weight per layer, or none")
			default:
				for _, w := range d.Weights {
					l.Weights = append(l.Weights, finite("weights", w))
				}
			}
			l.Bias = finite("bias", d.Bias)
		}
	} else if len(d.Of) > 0 || len(d.Weights) > 0 {
		fail("of", "of and weights apply to sum and product", "remove them or use pattern: sum")
	}
	if sc.graph {
		compileGraphKeys(&l, d, pat, ref, fail)
	}
	if d.Warp != "" && l.Kind >= PatField {
		fail("warp", fmt.Sprintf("warp shifts a 2D pattern's UV, not node %s", pat), "feed the node a vector instead")
	} else if d.Warp != "" {
		l.Warp = ref("warp", d.Warp)
		l.WarpAmt = 1
		if d.WarpAmount != nil {
			l.WarpAmt = finite("warpAmount", *d.WarpAmount)
		}
	}

	// Shaping.
	if d.Levels != nil {
		l.HasLevels = true
		l.Levels = [2]float64{finite("levels", d.Levels[0]), finite("levels", d.Levels[1])}
		if l.Levels[0] > l.Levels[1] {
			fail("levels", fmt.Sprintf("levels %v must not decrease", l.Levels), "write [low, high]")
		}
	}
	if d.MapRange != nil {
		l.HasMapRange = true
		for k := range 4 {
			l.MapRange[k] = finite("mapRange", d.MapRange[k])
		}
	}
	if d.MapClamp != nil {
		l.MapClamp = *d.MapClamp
	}
	if d.MapInterp != "" {
		if k := slices.Index(texMapInterps, d.MapInterp); k >= 0 {
			l.MapInterp = k
		} else {
			fail("mapInterp", fmt.Sprintf("unknown mapInterp %q", d.MapInterp), "use one of: "+strings.Join(texMapInterps, ", "))
		}
	}
	if d.Math != "" {
		if k := slices.Index(texMathOps, d.Math); k >= 0 {
			l.MathOp = k + 1
		} else {
			fail("math", fmt.Sprintf("unknown math %q", d.Math), "use one of: "+strings.Join(texMathOps, ", "))
		}
	}
	if d.MathValue != nil {
		l.MathVal = finite("mathValue", *d.MathValue)
	}
	if d.MathWith != "" {
		l.MathWith = ref("mathWith", d.MathWith)
	}
	if d.Pow != 0 {
		if math.IsNaN(d.Pow) || d.Pow < 0 || math.IsInf(d.Pow, 0) {
			fail("pow", fmt.Sprintf("pow must be positive, got %v", d.Pow), "set pow > 0")
		} else {
			l.Pow = d.Pow
		}
	}
	if d.Steps != 0 {
		if d.Steps < 2 || d.Steps > 64 {
			fail("steps", fmt.Sprintf("steps must be in 2..64, got %d", d.Steps), "set steps from 2 to 64")
		} else {
			l.Steps = d.Steps
		}
	}
	l.Invert = d.Invert

	// Channels.
	if d.Mask != "" {
		l.Mask = ref("mask", d.Mask)
	}
	l.Opacity = frac("opacity", d.Opacity, 1)
	if d.Blend != "" {
		if k := slices.Index(TexBlends, d.Blend); k >= 0 {
			l.Blend = k
		} else {
			fail("blend", fmt.Sprintf("unknown blend %q", d.Blend), "use one of: "+strings.Join(TexBlends, ", "))
		}
	}
	if d.RampInterp != "" {
		if k := slices.Index(texRampInterps, d.RampInterp); k >= 0 {
			l.RampInterp = k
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
			c, err := sceneproctex.ParseHexColorRGB(s.Color)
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
			items = append(items, stopItem{pos: p, col: sceneproctex.SrgbVecToLinear(c)})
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
	l.Color, l.ColorPos = colors("color", d.Color)
	if d.colorLin != nil {
		l.Color = d.colorLin
		l.ColorPos = nil
	}
	l.Emissive, l.EmissivePos = colors("emissive", d.Emissive)
	if d.HSV != nil {
		l.HasHSV = true
		l.Hsv = [3]float64{finite("hsv", d.HSV[0]), finite("hsv", d.HSV[1]), finite("hsv", d.HSV[2])}
		if l.Hsv[1] < 0 || l.Hsv[2] < 0 {
			fail("hsv", fmt.Sprintf("hsv saturation and value multipliers must be non-negative, got %v", l.Hsv), "use [hueShift, satMul >= 0, valMul >= 0]")
		}
	}
	if d.BrightnessContrast != nil {
		l.HasBC = true
		l.Bc = [2]float64{finite("brightnessContrast", d.BrightnessContrast[0]), finite("brightnessContrast", d.BrightnessContrast[1])}
	}
	units := func(key string, vs []float64) []float64 {
		for _, v := range vs {
			if math.IsNaN(v) || v < 0 || v > 1 {
				fail(key, fmt.Sprintf("%s values must be in [0, 1], got %v", key, v), "set values from 0 to 1")
			}
		}
		return vs
	}
	l.Rough = units("roughness", d.Roughness)
	l.Metal = units("metallic", d.Metallic)
	l.Height = finite("height", d.Height)
	return l, errs
}

// finish assigns stages and shared generators.
func (st *TextureStack) Finish() {
	dirty := false
	stage := 0
	st.Stages = nil
	for i := range st.Layers {
		l := &st.Layers[i]
		derived := l.Mask < 0 && l.Mask != RefNone || l.Warp < 0 && l.Warp != RefNone || l.MathWith < 0 && l.MathWith != RefNone
		for _, r := range l.Of {
			derived = derived || r < 0
		}
		if derived && dirty {
			stage++
			st.Stages = append(st.Stages, i)
			dirty = false
		}
		l.Stage = stage
		if l.Height != 0 {
			dirty = true
		}
		l.Src = i
		for j := 0; j < i; j++ {
			if sameGenerator(&st.Layers[j], l) {
				l.Src = st.Layers[j].Src
				break
			}
		}
	}
}

// sameGenerator reports whether a and b evaluate the same generator, so b reuses a's outputs.
func sameGenerator(a, b *TexLayer) bool {
	if a.Kind != b.Kind || a.Kind == PatSum || a.Kind == PatProduct || a.Kind >= PatField || a.Vector != b.Vector || a.Period != b.Period || a.Floor != b.Floor || a.Seed != b.Seed || a.Warp != b.Warp || a.WarpAmt != b.WarpAmt || a.Stage != b.Stage {
		return false
	}
	return a.Octaves == b.Octaves && a.Lacunarity == b.Lacunarity && a.Gain == b.Gain && a.Metric == b.Metric && a.Smoothness == b.Smoothness && a.Offset == b.Offset && a.Gap == b.Gap && a.Bevel == b.Bevel && a.Jitter == b.Jitter && a.Count == b.Count && a.Length == b.Length && a.Width == b.Width && a.Angle == b.Angle && a.Wave == b.Wave && a.Distortion == b.Distortion && a.Detail == b.Detail
}
