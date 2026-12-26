// Package toonshader writes the engine shaders that draw the cel shading of Kiln's toon look (NSGo Game's toon shading, as `kiln import -look toon` previews it) from the lookup textures `kiln gen tex shader -type pack` writes: a Godot 4 spatial shader with an inverted-hull next pass, a Unity URP ShaderLab shader with an outline pass, an Unreal editor script that builds the material and its outline overlay from Custom expressions, and an NSGo Game custom WGSL material that also draws the pack's MatCap and TAM hatching.
package toonshader

import (
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// Parameters are the material parameters every engine's toon shader declares, under the same names in each engine and in shader_pack.json. Colours are sRGB #rrggbb, as the pack writes them; textures are file names, empty for none.
type Parameters struct {
	BaseColor   string `json:"kiln_base_color"`
	BaseTexture string `json:"kiln_base_texture"`
	// ToonRamp is the pack's toon_ramp.png: the colour a light leaves across N·L, read at RampU along U and at RampV down the rows of a 2D ramp.
	ToonRamp string `json:"kiln_toon_ramp"`
	// Bands and Threshold place the ramp's band edges as NSGo Game places them: the first edge at N·L Threshold and the last at 1.
	Bands     int     `json:"kiln_bands"`
	Threshold float64 `json:"kiln_threshold"`
	// Softness widens the shadow edge a shadow map casts across the bands, as NSGo Game's toon shading softens it.
	Softness float64 `json:"kiln_softness"`
	RampV    float64 `json:"kiln_ramp_v"`
	// SpecularColor, SpecularSize and SpecularSmoothness are the cel highlight: pow(N·H, 32) stepped at 1 - SpecularSize, softened by SpecularSmoothness.
	SpecularColor      string  `json:"kiln_specular_color"`
	SpecularSize       float64 `json:"kiln_specular_size"`
	SpecularSmoothness float64 `json:"kiln_specular_smoothness"`
	// RimLUT is the pack's rim_lut.png, read at (N·V, 1 - N·L) and scaled by RimStrength.
	RimLUT      string  `json:"kiln_rim_lut"`
	RimStrength float64 `json:"kiln_rim_strength"`
	// OutlineColor and OutlineWidth are the inverted hull's colour and its width in pixels at the render target's height.
	OutlineColor string  `json:"kiln_outline_color"`
	OutlineWidth float64 `json:"kiln_outline_width"`
	// AlphaCutoff discards pixels whose base alpha is below it; 0 keeps every pixel.
	AlphaCutoff float64 `json:"kiln_alpha_cutoff"`
}

// Defaults beyond what the shader pack records.
const (
	DefaultSpecularSize       = 0.5
	DefaultSpecularSmoothness = 0.05
	DefaultRimStrength        = 1.0
	DefaultOutlineColor       = "#1a1426"
	DefaultOutlineWidth       = 2.0
	MaxOutlineWidth           = 64.0
	MinBands                  = 2
	MaxBands                  = 8
)

// PackParameters returns the parameters of a shader pack whose ramp has bands bands and softness softness, with its specular colour and the outline given; the rest take their defaults.
func PackParameters(bands int, softness float64, specularColor, outlineColor string, outlineWidth float64) Parameters {
	return Parameters{
		BaseColor:          "#ffffff",
		ToonRamp:           "toon_ramp.png",
		Bands:              bands,
		Threshold:          1 / float64(max(bands, 1)),
		Softness:           softness,
		SpecularColor:      specularColor,
		SpecularSize:       DefaultSpecularSize,
		SpecularSmoothness: DefaultSpecularSmoothness,
		RimLUT:             "rim_lut.png",
		RimStrength:        DefaultRimStrength,
		OutlineColor:       outlineColor,
		OutlineWidth:       outlineWidth,
	}
}

// Validate reports the first parameter out of the range every shader assumes.
func (p Parameters) Validate() error {
	for _, c := range []struct{ name, v string }{{"kiln_base_color", p.BaseColor}, {"kiln_specular_color", p.SpecularColor}, {"kiln_outline_color", p.OutlineColor}} {
		if _, err := ParseHex(c.v); err != nil {
			return fmt.Errorf("toonshader: %s: %w", c.name, err)
		}
	}
	if p.Bands < MinBands || p.Bands > MaxBands {
		return fmt.Errorf("toonshader: kiln_bands must be between %d and %d, got %d", MinBands, MaxBands, p.Bands)
	}
	for _, r := range []struct {
		name      string
		v, lo, hi float64
	}{
		{"kiln_threshold", p.Threshold, -1, 0.999},
		{"kiln_softness", p.Softness, 0, 1},
		{"kiln_ramp_v", p.RampV, 0, 1},
		{"kiln_specular_size", p.SpecularSize, 0, 1},
		{"kiln_specular_smoothness", p.SpecularSmoothness, 0, 0.5},
		{"kiln_rim_strength", p.RimStrength, 0, 1},
		{"kiln_outline_width", p.OutlineWidth, 0, MaxOutlineWidth},
		{"kiln_alpha_cutoff", p.AlphaCutoff, 0, 1},
	} {
		if math.IsNaN(r.v) || r.v < r.lo || r.v > r.hi {
			return fmt.Errorf("toonshader: %s must be between %v and %v, got %v", r.name, r.lo, r.hi, r.v)
		}
	}
	if p.ToonRamp == "" || p.RimLUT == "" {
		return fmt.Errorf("toonshader: kiln_toon_ramp and kiln_rim_lut name the pack's textures")
	}
	return nil
}

// Kind is how an engine declares a parameter.
type Kind string

const (
	KindColor   Kind = "color"
	KindTexture Kind = "texture"
	KindFloat   Kind = "float"
)

// Param is one entry of Names.
type Param struct {
	Name string
	Kind Kind
}

// Names lists every parameter in the order the shaders declare them, with its kind, from Parameters' JSON names.
func Names() []Param {
	t := reflect.TypeFor[Parameters]()
	out := make([]Param, 0, t.NumField())
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		k := KindFloat
		switch {
		case f.Type.Kind() == reflect.String && strings.HasSuffix(name, "_color"):
			k = KindColor
		case f.Type.Kind() == reflect.String:
			k = KindTexture
		}
		out = append(out, Param{Name: name, Kind: k})
	}
	return out
}

// ParseHex parses an sRGB #rrggbb colour into channels in [0, 1].
func ParseHex(s string) ([3]float64, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) != 6 {
		return [3]float64{}, fmt.Errorf("want #rrggbb, got %q", s)
	}
	var c [3]float64
	for i := range 3 {
		v, err := strconv.ParseUint(h[2*i:2*i+2], 16, 8)
		if err != nil {
			return [3]float64{}, fmt.Errorf("want #rrggbb, got %q", s)
		}
		c[i] = float64(v) / 255
	}
	return c, nil
}

// SRGBToLinear decodes one sRGB channel.
func SRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// LinearHex returns the linear channels of an sRGB #rrggbb colour Validate accepted.
func LinearHex(s string) [3]float64 {
	c, _ := ParseHex(s)
	return [3]float64{SRGBToLinear(c[0]), SRGBToLinear(c[1]), SRGBToLinear(c[2])}
}
