package modelview

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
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
)

func normalizeShading(s Shading) Shading {
	switch s {
	case ShadingClay, ShadingWireframe, ShadingNormal:
		return s
	default:
		return ShadingLit
	}
}

func kilnShadingFor(s Shading) string {
	switch normalizeShading(s) {
	case ShadingClay, ShadingWireframe:
		return kiln.ShadingClay
	case ShadingNormal:
		return kiln.ShadingNormal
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
