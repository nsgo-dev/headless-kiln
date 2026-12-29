package impostorshader

import (
	"bytes"
	"embed"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/shadertemplate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"math"
	"strconv"
	"strings"
)

// Shader targets accepted by kiln billboard -shader.
const (
	TargetUnity  = "unity-hlsl"
	TargetUnreal = "unreal-hlsl"
	TargetGodot  = "godot"
	TargetWGSL   = "wgsl"
)

// Targets lists every shader target in the order kiln writes them.
var Targets = []string{TargetUnity, TargetUnreal, TargetGodot, TargetWGSL}

// Params holds the bake constants a generated shader embeds.
type Params struct {
	Grid        int
	Hemi        bool
	Center      [3]float64
	Radius      float64
	DepthNear   float64
	DepthFar    float64
	HasNormal   bool
	NormalSpace string
	HasDepth    bool
	AlphaCutoff float64
	// MarchSteps, RefineSteps and Shell tune the depth ray-march through each blended frame (zero picks the defaults): MarchSteps even steps through the depth range, RefineSteps halvings of each step that passes behind a surface, and Shell the depth, as a fraction of the depth range, of the surface behind each depth texel; a ray entering a surface deeper than that passes behind it.
	MarchSteps  int
	RefineSteps int
	Shell       float64
}

// Defaults of the depth ray-march, and the most steps a shader takes.
const (
	DefaultMarchSteps  = 8
	DefaultRefineSteps = 4
	DefaultShell       = 0.03
	MaxMarchSteps      = 64
	MaxRefineSteps     = 16
)

// withMarchDefaults returns p with its zero ray-march settings set to the defaults, or an error for settings out of range.
func (p Params) withMarchDefaults() (Params, error) {
	if p.MarchSteps == 0 {
		p.MarchSteps = DefaultMarchSteps
	}
	if p.RefineSteps == 0 {
		p.RefineSteps = DefaultRefineSteps
	}
	if p.Shell == 0 {
		p.Shell = DefaultShell
	}
	if p.MarchSteps < 1 || p.MarchSteps > MaxMarchSteps || p.RefineSteps < 0 || p.RefineSteps > MaxRefineSteps || !(p.Shell > 0 && p.Shell <= 1) {
		return p, fmt.Errorf("impostorshader: ray-march of %d steps and %d refinements through a shell %v of the depth range, want 1 to %d steps, 0 to %d refinements and a shell above 0 and at most 1", p.MarchSteps, p.RefineSteps, p.Shell, MaxMarchSteps, MaxRefineSteps)
	}
	return p, nil
}

// ParamsFromManifest returns the Params of the impostor m describes, clipping alpha below alphaCutoff.
func ParamsFromManifest(m mediatexdelight.ImpostorManifest, alphaCutoff float64) Params {
	sp := m.ShaderParams
	return Params{
		Grid:        sp.GridSize,
		Hemi:        sp.Hemisphere,
		Center:      sp.SphereCenter,
		Radius:      sp.SphereRadius,
		DepthNear:   sp.DepthNear,
		DepthFar:    sp.DepthFar,
		HasNormal:   m.Normal != "",
		NormalSpace: sp.NormalSpace,
		HasDepth:    m.Depth != "",
		AlphaCutoff: alphaCutoff,
	}
}

// File is one generated shader file, named relative to the shader output directory.
type File struct {
	Name string
	Data []byte
}

//go:embed templates/*.tmpl
var templateFS embed.FS

var templates = shadertemplate.Must(shadertemplate.New("").Option("missingkey=error").Funcs(shadertemplate.FuncMap{"f": floatLiteral, "wgslTex": AnimWGSLTexture, "mul": func(a, b int) int { return a * b }}).ParseFS(templateFS, "templates/*.tmpl"))

// engine describes how a target's object space and textures differ from Kiln's bake space: FromEngine is the target-language expression of v (in engine object space) in Kiln's right-handed Y-up axes, which is its own inverse for every target, Scale is engine units per metre and FlipV says the engine samples textures with v growing upward.
type engine struct {
	FromEngine string
	Scale      float64
	FlipV      bool
}

var engines = map[string]engine{
	// Unity's glTF importers (glTFast, UnityGLTF) mirror X into Unity's left-handed space and flip V.
	TargetUnity: {FromEngine: "float3(-v.x, v.y, v.z)", Scale: 1, FlipV: true},
	// Unreal's glTF importer swaps Y and Z into its left-handed Z-up space and imports metres as centimetres.
	TargetUnreal: {FromEngine: "float3(v.x, v.z, v.y)", Scale: 100},
	TargetGodot:  {FromEngine: "v", Scale: 1},
	TargetWGSL:   {FromEngine: "v", Scale: 1},
}

type templateData struct {
	Params
	engine
	Tangent  bool
	Animated bool // false: the templates write a static impostor's shaders, for the HLSL helpers both share
	// Struct names the HLSL struct holding the mapping, distinct per Unreal Custom expression since both land in one material shader.
	Struct string
}

// Generate returns the shader files for target with p's constants filled in.
func Generate(target string, p Params) ([]File, error) {
	eng, ok := engines[target]
	if !ok {
		return nil, fmt.Errorf("impostorshader: unknown target %q (want %s)", target, strings.Join(Targets, ", "))
	}
	if p.Grid < mediatexdelight.ImpostorMinGrid || p.Grid > mediatexdelight.ImpostorMaxGrid {
		return nil, fmt.Errorf("impostorshader: grid must be between %d and %d, got %d", mediatexdelight.ImpostorMinGrid, mediatexdelight.ImpostorMaxGrid, p.Grid)
	}
	if !(p.Radius > 0) || !(p.DepthFar > p.DepthNear) {
		return nil, fmt.Errorf("impostorshader: radius %v and depth range [%v, %v] must be positive", p.Radius, p.DepthNear, p.DepthFar)
	}
	p, err := p.withMarchDefaults()
	if err != nil {
		return nil, err
	}
	data := templateData{Params: p, engine: eng, Tangent: p.NormalSpace != mediatexdelight.ImpostorNormalSpaceWorld}
	type output struct{ template, name, hlslStruct string }
	var outputs []output
	switch target {
	case TargetUnity:
		outputs = []output{{"unity", "KilnImpostor.hlsl", "KilnImpostor"}}
	case TargetUnreal:
		outputs = []output{{"unreal_vertex", "KilnImpostorVertex.hlsl", "KilnImpostorVS"}, {"unreal_pixel", "KilnImpostorPixel.hlsl", "KilnImpostorPS"}, {"unreal_readme", "KilnImpostorUnreal.md", ""}}
	case TargetGodot:
		outputs = []output{{"godot", "kiln_impostor.gdshader", ""}}
	case TargetWGSL:
		outputs = []output{{"wgsl", WGSLFile, ""}}
	}
	files := make([]File, 0, len(outputs))
	for _, o := range outputs {
		data.Struct = o.hlslStruct
		var b bytes.Buffer
		if err := templates.ExecuteTemplate(&b, o.template, data); err != nil {
			return nil, fmt.Errorf("impostorshader: %s: %w", o.name, err)
		}
		files = append(files, File{Name: o.name, Data: b.Bytes()})
	}
	return files, nil
}

// floatLiteral formats v as a float literal every target language accepts: plain decimal notation with a fractional part.
func floatLiteral(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.ContainsRune(s, '.') {
		s += ".0"
	}
	return s
}
