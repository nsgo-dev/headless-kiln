package toonshader

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// NSGo Game: a material file whose shader names a .wgsl file draws through render3d.CustomMaterial with the camera at @group(0), the params at @group(1) (the uniform block material, then each texture and its <name>_sampler) and the per-draw PBRDrawUniform at @group(2) (pkg/scenemodel/custom_shader.go and docs/public/en/scenemodel.md of v0.7.0). It uploads texture params without sRGB decoding (scenemodel dynamic.go:2209 passes srgb false to acquireTexture) and colour params as their sRGB components (render3d custom_material.go:745), and its scene include returns lit colour (pkg/scenemodel/custom_scene.go:84) but no light direction or intensity a toon ramp could step (https://github.com/nsgo-dev/nsgo-game/issues/4242), so kiln_toon.wgsl decodes and lights the surface itself and returns sRGB.

// File names of the NSGo Game files, relative to the engine's directory.
const (
	NSGoShader = "kiln_toon.wgsl"
	// NSGoWhite is the 1x1 white image the materials bind as kiln_base_texture, since a custom material binds every texture its shader samples; point the param at a base colour map to use one.
	NSGoWhite = "kiln_white.png"
)

// The styles kiln_style selects in kiln_toon.wgsl.
const (
	NSGoToon = iota
	NSGoMatCap
	NSGoHatch
)

// NSGoMaterials names the material file of each style, indexed by kiln_style.
var NSGoMaterials = []string{"kiln_toon.material.yaml", "kiln_matcap.material.yaml", "kiln_hatch.material.yaml"}

var nsgoMaterialNames = []string{"KilnToon", "KilnMatCap", "KilnHatch"}

// The params only the NSGo Game materials have: the style, the pack's MatCap and TAM with the TAM's tiling across the UVs, and the key light the shader cannot read from the scene, under the names the Unreal material gives it.
const (
	NSGoStyleParam       = "kiln_style"
	NSGoMatCapParam      = "kiln_matcap"
	NSGoTAMParam         = "kiln_tam"
	NSGoHatchTilingParam = "kiln_hatch_tiling"
	NSGoLightDirParam    = "kiln_light_direction"
	NSGoLightColorParam  = "kiln_light_color"
	NSGoAmbientParam     = "kiln_ambient_color"
)

// NSGoParameters lists the params only the NSGo Game materials have.
var NSGoParameters = []string{NSGoStyleParam, NSGoMatCapParam, NSGoTAMParam, NSGoHatchTilingParam, NSGoLightDirParam, NSGoLightColorParam, NSGoAmbientParam}

// NSGoOutlineParameters are the Parameters the NSGo Game materials leave out: a custom material draws one pass, so it has no outline.
var NSGoOutlineParameters = []string{"kiln_outline_color", "kiln_outline_width"}

// Defaults of the NSGo Game params: a key light above, in front and to the right, white, over the Unreal material's ambient (linear 0.08, 0.08, 0.1) in sRGB, and the TAM tiled four times across the UVs.
var (
	NSGoDefaultLightDir    = [3]float32{0.4, 0.8, 0.45}
	NSGoDefaultLightColor  = "#ffffff"
	NSGoDefaultAmbient     = "#505059"
	NSGoDefaultHatchTiling = float32(4)
)

// NSGoMaterial returns the NSGo Game material file (pkg/resource/material.go of v0.7.0) drawing style (NSGoToon, NSGoMatCap or NSGoHatch) through the WGSL shader at shader, with p's values and the pack's textures in packDir; base is the base colour map, and every path is slash-separated from the project root. It filters linearly without mipmaps, so the ramp's bands keep their edges, and repeats for the TAM, which the shader tiles; the shader keeps the other lookups inside their edges. It is encoded with resource.Encode and parsed back with resource.ParseAs.
func NSGoMaterial(p Parameters, style int, shader, packDir, base string) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if style < NSGoToon || style > NSGoHatch {
		return nil, fmt.Errorf("toonshader: NSGo Game style %d is not %d, %d or %d", style, NSGoToon, NSGoMatCap, NSGoHatch)
	}
	repeat := true
	m := &resource.Material{
		Header: resource.NewHeader(resource.KindMaterial),
		Name:   nsgoMaterialNames[style],
		Shader: shader,
		Filter: "linear",
		Repeat: &repeat,
		Params: resource.ShaderParams{
			Scalars: map[string]float32{
				NSGoStyleParam:             float32(style),
				"kiln_bands":               float32(p.Bands),
				"kiln_threshold":           float32(p.Threshold),
				"kiln_softness":            float32(p.Softness),
				"kiln_ramp_v":              float32(p.RampV),
				"kiln_specular_size":       float32(p.SpecularSize),
				"kiln_specular_smoothness": float32(p.SpecularSmoothness),
				"kiln_rim_strength":        float32(p.RimStrength),
				"kiln_alpha_cutoff":        float32(p.AlphaCutoff),
				NSGoHatchTilingParam:       NSGoDefaultHatchTiling,
			},
			Vec3: map[string][3]float32{NSGoLightDirParam: NSGoDefaultLightDir},
			Colors: map[string]string{
				"kiln_base_color":     p.BaseColor,
				"kiln_specular_color": p.SpecularColor,
				NSGoLightColorParam:   NSGoDefaultLightColor,
				NSGoAmbientParam:      NSGoDefaultAmbient,
			},
			Textures: map[string]resource.ShaderTexture{
				"kiln_base_texture": {Path: base},
				"kiln_toon_ramp":    {Path: packPath(packDir, p.ToonRamp)},
				"kiln_rim_lut":      {Path: packPath(packDir, p.RimLUT)},
				NSGoMatCapParam:     {Path: packPath(packDir, "matcap.png")},
				NSGoTAMParam:        {Path: packPath(packDir, "tam.png")},
			},
		},
	}
	data, err := resource.Encode(m)
	if err != nil {
		return nil, fmt.Errorf("toonshader: NSGo Game material: %w", err)
	}
	if _, err := resource.ParseAs[*resource.Material](data); err != nil {
		return nil, fmt.Errorf("toonshader: the written NSGo Game material does not load: %w", err)
	}
	return data, nil
}

// nsgoPackFiles returns the white base map and one material per style for the pack in packDir, a slash-separated path from the project root; the shader and the white map are in its nsgo directory.
func nsgoPackFiles(p Parameters, packDir string) ([]File, error) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	var white bytes.Buffer
	if err := png.Encode(&white, img); err != nil {
		return nil, fmt.Errorf("toonshader: %s: %w", NSGoWhite, err)
	}
	files := []File{{Name: NSGoWhite, Data: white.Bytes()}}
	base := packPath(packDir, TargetNSGo+"/"+NSGoWhite)
	if p.BaseTexture != "" {
		base = packPath(packDir, p.BaseTexture)
	}
	for style, name := range NSGoMaterials {
		data, err := NSGoMaterial(p, style, packPath(packDir, TargetNSGo+"/"+NSGoShader), packDir, base)
		if err != nil {
			return nil, err
		}
		files = append(files, File{Name: name, Data: data})
	}
	return files, nil
}
