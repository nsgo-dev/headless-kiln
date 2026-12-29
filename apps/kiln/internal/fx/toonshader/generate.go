package toonshader

import (
	"bytes"
	"crypto/md5"
	"embed"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/shadertemplate"
)

// Engines Shaders writes for.
const (
	TargetGodot    = "godot"
	TargetUnityURP = "unity-urp"
	TargetUnreal   = "unreal"
	TargetNSGo     = "nsgo"
)

// Targets lists every engine in the order kiln writes them.
var Targets = []string{TargetGodot, TargetUnityURP, TargetUnreal, TargetNSGo}

// File names of the generated files, relative to the engine's directory.
const (
	GodotShader       = "kiln_toon.gdshader"
	GodotOutline      = "kiln_toon_outline.gdshader"
	GodotMaterialFile = "kiln_toon.tres"
	UnityShader       = "KilnToon.shader"
	UnityShaderName   = "Kiln/Toon"
	UnrealShade       = "KilnToon.hlsl"
	UnrealMask        = "KilnToonMask.hlsl"
	UnrealOutline     = "KilnToonOutline.hlsl"
	UnrealPackScript  = "kiln_toon.py"
)

// UnrealLightParameters are the parameters only the Unreal material has: the key light its graph cannot read from the scene.
var UnrealLightParameters = []string{"kiln_light_direction", "kiln_light_color", "kiln_ambient_color"}

// File is one generated file, named relative to the engine's output directory.
type File struct {
	Name string
	Data []byte
}

//go:embed templates/*.tmpl
var templateFS embed.FS

var templates = shadertemplate.Must(shadertemplate.New("").Option("missingkey=error").Funcs(shadertemplate.FuncMap{
	"f":     floatLiteral,
	"srgb":  func(hex string) string { return triple(mustHex(hex)) },
	"lin":   func(hex string) string { return triple(LinearHex(hex)) },
	"quote": strconv.Quote,
}).ParseFS(templateFS, "templates/*.tmpl"))

// shaderData is what the shader templates read: the parameters' values, which become each declaration's default, and the HLSL struct holding the shared functions.
type shaderData struct {
	Parameters
	MaxOutlineWidth float64
	Struct          string
	RampPath        string
	RimPath         string
}

func run(name string, data any) ([]byte, error) {
	var b bytes.Buffer
	if err := templates.ExecuteTemplate(&b, name, data); err != nil {
		return nil, fmt.Errorf("toonshader: %s: %w", name, err)
	}
	return b.Bytes(), nil
}

// Shaders returns the shader files of target with p's values as their defaults: kiln_toon.gdshader and kiln_toon_outline.gdshader for Godot; KilnToon.shader and its .meta, whose guid follows from the shader's text, for Unity URP; the Custom expression code KilnToon.hlsl, KilnToonMask.hlsl and KilnToonOutline.hlsl that UnrealLibrary's build_kiln_toon reads for Unreal; and kiln_toon.wgsl for NSGo Game, whose materials hold the values instead.
func Shaders(target string, p Parameters) ([]File, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	d := shaderData{Parameters: p, MaxOutlineWidth: MaxOutlineWidth}
	var outputs []struct{ template, name, hlslStruct string }
	switch target {
	case TargetGodot:
		outputs = []struct{ template, name, hlslStruct string }{{"godot", GodotShader, ""}, {"godot_outline", GodotOutline, ""}}
	case TargetUnityURP:
		outputs = []struct{ template, name, hlslStruct string }{{"unity", UnityShader, "KilnToonCore"}}
	case TargetUnreal:
		outputs = []struct{ template, name, hlslStruct string }{{"unreal_shade", UnrealShade, "KilnToonShade"}, {"unreal_mask", UnrealMask, ""}, {"unreal_outline", UnrealOutline, ""}}
	case TargetNSGo:
		outputs = []struct{ template, name, hlslStruct string }{{"nsgo", NSGoShader, ""}}
	default:
		return nil, fmt.Errorf("toonshader: unknown engine %q (want %s)", target, strings.Join(Targets, ", "))
	}
	var files []File
	for _, o := range outputs {
		d.Struct = o.hlslStruct
		data, err := run(o.template, d)
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: o.name, Data: data})
		if target == TargetUnityURP {
			meta, err := run("unity_meta", UnityShaderGUID(data))
			if err != nil {
				return nil, err
			}
			files = append(files, File{Name: o.name + ".meta", Data: meta})
		}
	}
	return files, nil
}

// UnrealLibrary returns the Python functions an Unreal editor script builds the toon materials with (build_kiln_toon, kiln_import_textures and kiln_instance), with p's values as the parameters' defaults. The script must import os and unreal first and keep the Shaders files beside itself.
func UnrealLibrary(p Parameters) (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	b, err := run("unreal_lib", shaderData{Parameters: p})
	return string(b), err
}

// PackFiles returns the Shaders of target and, for Godot, Unreal and NSGo Game, what puts them to use on the shader pack whose textures lie in packDir, relative to the engine's directory: Godot's kiln_toon.tres, a ShaderMaterial with the outline as its next pass, Unreal's kiln_toon.py, which imports the textures and builds the materials and their instances, and NSGo Game's kiln_toon, kiln_matcap and kiln_hatch .material.yaml files with the white base map kiln_white.png. NSGo Game names files from the project root, so for it packDir is the pack directory's slash-separated path from the project root, and the files are in its nsgo directory. Unity's materials are made in the editor, which assigns the textures.
func PackFiles(target string, p Parameters, packDir string) ([]File, error) {
	files, err := Shaders(target, p)
	if err != nil {
		return nil, err
	}
	ramp, rim := packPath(packDir, p.ToonRamp), packPath(packDir, p.RimLUT)
	switch target {
	case TargetGodot:
		c := mustHex(p.BaseColor)
		data, err := GodotMaterial{Name: "KilnToon", Shader: GodotShader, Outline: GodotOutline, Ramp: ramp, Rim: rim, Base: [4]float64{c[0], c[1], c[2], 1}, P: p}.Resource()
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: GodotMaterialFile, Data: data})
	case TargetUnreal:
		data, err := run("unreal_pack", shaderData{Parameters: p, RampPath: ramp, RimPath: rim})
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: UnrealPackScript, Data: data})
	case TargetNSGo:
		more, err := nsgoPackFiles(p, packDir)
		if err != nil {
			return nil, err
		}
		files = append(files, more...)
	}
	return files, nil
}

func packPath(dir, file string) string {
	if dir == "" || dir == "." {
		return file
	}
	return strings.TrimSuffix(dir, "/") + "/" + file
}

// GodotMaterial is a ShaderMaterial of kiln_toon.gdshader with a kiln_toon_outline.gdshader next pass; the paths are relative to the .tres.
type GodotMaterial struct {
	Name, Shader, Outline, Ramp, Rim string
	// BaseTexture is the base colour map, empty for none.
	BaseTexture string
	// Base is kiln_base_color as Godot stores it: sRGB with alpha.
	Base [4]float64
	P    Parameters
}

// Resource returns the material as a Godot 4 text resource (.tres).
func (m GodotMaterial) Resource() ([]byte, error) {
	if err := m.P.Validate(); err != nil {
		return nil, err
	}
	return run("godot_material", struct {
		GodotMaterial
		Base string
	}{m, strings.Join([]string{floatLiteral(m.Base[0]), floatLiteral(m.Base[1]), floatLiteral(m.Base[2]), floatLiteral(m.Base[3])}, ", ")})
}

// UnityShaderGUID is the guid of a generated shader's .meta: the MD5 of its text, so the same shader keeps its guid and a changed one gets a new one.
func UnityShaderGUID(shader []byte) string {
	sum := md5.Sum(shader)
	return hex.EncodeToString(sum[:])
}

func mustHex(s string) [3]float64 {
	c, err := ParseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

func triple(c [3]float64) string {
	return floatLiteral(c[0]) + ", " + floatLiteral(c[1]) + ", " + floatLiteral(c[2])
}

// floatLiteral formats v rounded to 6 decimals as a float literal every target language accepts: plain decimal notation with a fractional part.
func floatLiteral(v any) string {
	var x float64
	switch t := v.(type) {
	case float64:
		x = t
	case int:
		x = float64(t)
	default:
		panic(fmt.Sprintf("toonshader: float literal of %T", v))
	}
	if math.IsNaN(x) || math.IsInf(x, 0) {
		x = 0
	}
	x = math.Round(x*1e6) / 1e6
	if x == 0 {
		x = 0
	}
	s := strconv.FormatFloat(x, 'f', -1, 64)
	if !strings.ContainsRune(s, '.') {
		s += ".0"
	}
	return s
}
