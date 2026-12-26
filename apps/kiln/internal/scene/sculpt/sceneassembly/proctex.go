package sceneassembly

import (
	"image"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// ProcTexOptions configures deterministic procedural PBR texture synthesis.
type ProcTexOptions struct {
	// Preset selects one of the built-in procedural PBR surface definitions.
	Preset sceneproctex.ProcTexPreset
	// Stack, when set, is synthesized instead of Preset; BaseColor, Roughness and Metallic apply to presets only.
	Stack *TextureStack
	// Size is the output width in texels, and its height unless Height is set (a power of two in 64..4096; default the stack's size, else the input mask size, else 512).
	Size int
	// Height, when set, is the output height in texels (a power of two in 64..4096), for a non-square texture.
	Height int
	// Seed offsets all deterministic procedural hashes.
	Seed int64
	// Scale multiplies the tiling frequency of the procedural pattern (> 0, default 1.0).
	Scale float64
	// BaseColor optionally overrides the preset's primary sRGB color ([0, 1]).
	BaseColor *[3]float64
	// SecondaryColor optionally overrides the preset's secondary / wear substrate sRGB color ([0, 1]).
	SecondaryColor *[3]float64
	// GrimeColor optionally overrides the preset's crevice dirt/grime sRGB color ([0, 1]).
	GrimeColor *[3]float64
	// Roughness optionally overrides the preset's [min, max] roughness range in [0, 1].
	Roughness *[2]float64
	// Metallic optionally overrides the preset's base metallic factor in [0, 1].
	Metallic *float64
	// BumpStrength optionally overrides the preset's micro-normal bump strength (>= 0).
	BumpStrength *float64
	// EdgeWear optionally overrides curvature-driven edge wear intensity in [0, 1].
	EdgeWear *float64
	// CreviceGrime optionally overrides AO/cavity-driven crevice grime intensity in [0, 1].
	CreviceGrime *float64
	// OwnRelief, without an AOMap or CurvatureMap, wears and soils the tile by the curvature of its own height field; an unset EdgeWear or CreviceGrime is then 0.
	OwnRelief bool
	// WearRoughness optionally overrides the exposed wear substrate roughness in [0, 1].
	WearRoughness *float64
	// WearMetallic optionally overrides the exposed wear substrate metallic in [0, 1].
	WearMetallic *float64

	// Optional baked input masks (sampled per texel; bilinearly resampled if dimensions differ).
	AOMap         image.Image
	CurvatureMap  image.Image
	BaseNormalMap image.Image
	BaseColorMap  image.Image
}
