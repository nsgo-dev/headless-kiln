package mediatexsynth

import (
	"bytes"
	"embed"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/shadertemplate"
)

// Shader targets accepted by kiln texsynth -shader.
const (
	TargetGLSL   = "glsl"
	TargetUnity  = "unity-hlsl"
	TargetUnreal = "unreal-hlsl"
	TargetGodot  = "godot"
	TargetWGSL   = "wgsl"
)

// Targets lists every shader target in the order kiln writes them.
var Targets = []string{TargetGLSL, TargetUnity, TargetUnreal, TargetGodot, TargetWGSL}

// MapNamePattern is what a map's name must match, since it names shader functions and uniforms.
var MapNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ShaderMap is one Gaussianized map a generated shader samples.
type ShaderMap struct {
	Name     string
	Gauss    string
	LUT      string
	Origin   [3]float64
	Axes     [3][3]float64
	LUTWidth int
	SRGB     bool
}

// ShaderMapOf returns the ShaderMap of m, named name, with its files named gauss and lut.
func ShaderMapOf(name, gauss, lut string, m *StochasticMap, srgb bool) ShaderMap {
	return ShaderMap{Name: name, Gauss: gauss, LUT: lut, Origin: m.Origin, Axes: m.Axes, LUTWidth: m.LUTWidth, SRGB: srgb}
}

// File is one generated shader file, named relative to the shader output directory.
type File struct {
	Name string
	Data []byte
}

//go:embed templates/*.tmpl
var templateFS embed.FS

var templates = shadertemplate.Must(shadertemplate.New("").Option("missingkey=error").Funcs(shadertemplate.FuncMap{"f": floatLiteral}).ParseFS(templateFS, "templates/*.tmpl"))

type shaderMap struct {
	ShaderMap
	Pascal string
	// GodotOut is the fragment() statement that writes the map to Godot's matching output, empty for a name Godot has no output for.
	GodotOut string
}

type templateData struct {
	Maps      []shaderMap
	Map       shaderMap
	GridScale float64
	// Struct names the HLSL struct holding the sampling, distinct per Unreal Custom expression since all of them land in one material shader.
	Struct string
}

// godotOutputs maps a map's name to the Godot spatial output it fills and the swizzle of the value it takes.
var godotOutputs = map[string][2]string{
	"base":      {"ALBEDO", ""},
	"albedo":    {"ALBEDO", ""},
	"normal":    {"NORMAL_MAP", ""},
	"roughness": {"ROUGHNESS", ".r"},
	"metallic":  {"METALLIC", ".r"},
	"ao":        {"AO", ".r"},
	"occlusion": {"AO", ".r"},
	"emission":  {"EMISSION", ""},
}

// Generate returns target's shader files sampling maps, the first of which is the base colour the NSGo Game shader draws.
func Generate(target string, maps []ShaderMap) ([]File, error) {
	if len(maps) == 0 {
		return nil, fmt.Errorf("mediatexsynth: no maps to generate a shader for")
	}
	data := templateData{GridScale: GridScale, Struct: "KilnStochastic"}
	seen := map[string]bool{}
	for _, m := range maps {
		if !MapNamePattern.MatchString(m.Name) {
			return nil, fmt.Errorf("mediatexsynth: map name %q must match %s", m.Name, MapNamePattern)
		}
		if seen[m.Name] {
			return nil, fmt.Errorf("mediatexsynth: map name %q appears twice", m.Name)
		}
		if m.LUTWidth < StochasticMinLUT || m.LUTWidth > StochasticMaxLUT {
			return nil, fmt.Errorf("mediatexsynth: map %q LUT width %d is outside %d to %d", m.Name, m.LUTWidth, StochasticMinLUT, StochasticMaxLUT)
		}
		seen[m.Name] = true
		sm := shaderMap{ShaderMap: m, Pascal: pascal(m.Name)}
		if out, ok := godotOutputs[m.Name]; ok {
			call := fmt.Sprintf("kiln_%s(%s_gauss, %s_lut, uv, dx, dy, g)", m.Name, m.Name, m.Name)
			if m.SRGB {
				call = "kiln_srgb_to_linear(" + call + ")"
			}
			sm.GodotOut = fmt.Sprintf("%s = %s%s;", out[0], call, out[1])
		}
		data.Maps = append(data.Maps, sm)
	}
	exec := func(name, tmpl string, d templateData) (File, error) {
		var b bytes.Buffer
		if err := templates.ExecuteTemplate(&b, tmpl, d); err != nil {
			return File{}, fmt.Errorf("mediatexsynth: %s: %w", name, err)
		}
		return File{Name: name, Data: b.Bytes()}, nil
	}
	var specs [][2]string
	switch target {
	case TargetGLSL:
		specs = [][2]string{{"kiln_stochastic.glsl", "glsl"}}
	case TargetUnity:
		specs = [][2]string{{"KilnStochastic.hlsl", "unity"}}
	case TargetGodot:
		specs = [][2]string{{"kiln_stochastic.gdshader", "godot"}}
	case TargetWGSL:
		specs = [][2]string{{"kiln_stochastic.wgsl", "wgsl"}}
	case TargetUnreal:
		var files []File
		for _, m := range data.Maps {
			d := data
			d.Map, d.Maps, d.Struct = m, []shaderMap{m}, "KilnStochastic"+m.Pascal
			f, err := exec("KilnStochastic"+m.Pascal+".hlsl", "unreal", d)
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		f, err := exec("KilnStochasticUnreal.md", "unreal_readme", data)
		if err != nil {
			return nil, err
		}
		return append(files, f), nil
	default:
		return nil, fmt.Errorf("mediatexsynth: unknown shader target %q (want %s)", target, strings.Join(Targets, ", "))
	}
	var files []File
	for _, s := range specs {
		f, err := exec(s[0], s[1], data)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// pascal turns a snake_case map name into PascalCase.
func pascal(name string) string {
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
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
