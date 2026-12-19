package modelview

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// Lighting selects how a model is lit in the component and in RenderStill.
type Lighting string

const (
	// LightingAuto uses Kiln's 3-point studio lookdev rig for non-scene models
	// and unlit scenes, and keeps a scene's own lighting when present.
	LightingAuto Lighting = ""
	// LightingStudio always replaces lighting with Kiln's 3-point studio lookdev rig.
	LightingStudio Lighting = "studio"
	// LightingScene keeps the source's own lighting (or Kiln's default fallback when unlit).
	LightingScene Lighting = "scene"
)

// Shading selects how geometry is shaded.
type Shading string

const (
	// ShadingLit draws full PBR materials and lighting (default).
	ShadingLit Shading = ""
	// ShadingClay overrides materials with neutral matte clay.
	ShadingClay Shading = "clay"
	// ShadingWireframe draws neutral matte clay with depth-tested triangle edges.
	ShadingWireframe Shading = "wireframe"
	// ShadingNormal draws world-space surface normals.
	ShadingNormal Shading = "normal"
	// ShadingUnlit draws textured base color plus emissive without lighting.
	ShadingUnlit Shading = "unlit"
	// ShadingMatcap draws a spherical matcap lookup (configured via Matcap preset).
	ShadingMatcap Shading = "matcap"
	// ShadingUV draws a UV checker grid to inspect texture coordinates and stretching.
	ShadingUV Shading = "uv"
	// ShadingFaceOrientation draws front faces blue and back faces red to inspect culling.
	ShadingFaceOrientation Shading = "face-orientation"
	// ShadingAO draws screen-space/baked ambient occlusion.
	ShadingAO Shading = "ao"
	// ShadingWeights draws skin weight heatmaps for rigged meshes.
	ShadingWeights Shading = "weights"
)

func normalizeShading(s Shading) Shading {
	switch s {
	case ShadingClay, ShadingWireframe, ShadingNormal,
		ShadingUnlit, ShadingMatcap, ShadingUV,
		ShadingFaceOrientation, ShadingAO, ShadingWeights:
		return s
	default:
		return ShadingLit
	}
}

func normalizeMatcap(m string) string {
	switch m {
	case kiln.MatcapClay, kiln.MatcapPearl, kiln.MatcapChrome, kiln.MatcapNormal:
		return m
	default:
		return kiln.MatcapClay
	}
}

func isCPURasterShading(s Shading) bool {
	switch normalizeShading(s) {
	case ShadingMatcap, ShadingUV, ShadingFaceOrientation, ShadingAO, ShadingWeights:
		return true
	default:
		return false
	}
}

func kilnShadingFor(s Shading) string {
	switch normalizeShading(s) {
	case ShadingClay, ShadingWireframe:
		return kiln.ShadingClay
	case ShadingNormal:
		return kiln.ShadingNormal
	case ShadingUnlit:
		return kiln.ShadingUnlit
	case ShadingMatcap:
		return kiln.ShadingMatcap
	case ShadingUV:
		return kiln.ShadingUV
	case ShadingFaceOrientation:
		return kiln.ShadingFaceOrientation
	case ShadingAO:
		return kiln.ShadingAO
	case ShadingWeights:
		return kiln.ShadingWeights
	default:
		return kiln.ShadingLit
	}
}

// shouldUseStudioLighting resolves Lighting for a scene of asset kind.
func shouldUseStudioLighting(mode Lighting, kind kiln.AssetKind, sc *kiln.Scene) bool {
	switch mode {
	case LightingStudio:
		return true
	case LightingScene:
		return false
	default:
		if kind != "" && kind != kiln.AssetScene {
			return true
		}
		if sc != nil && sc.Built() != nil && sc.Built().HasSceneLighting() {
			return false
		}
		return true
	}
}

// applyLighting applies mode to sc and returns a restore closure that reverts any override.
func applyLighting(sc *kiln.Scene, mode Lighting, kind kiln.AssetKind) func() {
	if sc == nil {
		return func() {}
	}
	if shouldUseStudioLighting(mode, kind, sc) {
		return sc.ApplyStudioLighting()
	}
	return func() {}
}
