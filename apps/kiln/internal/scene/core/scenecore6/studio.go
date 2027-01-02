package scenecore6

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultAssetEnvironment builds DefaultAssetEnvironmentDoc through NSGo Game's
// scene builder so non-scene assets share the same environment defaults as
// scene files and imported models.
func DefaultAssetEnvironment() (scenemodel.Environment, error) {
	return scenecore3.BuildEnvironment(scenecore5.DefaultAssetEnvironmentDoc())
}

// ParseStudioPreset normalizes and validates a studio lighting preset name.
// Empty string defaults to StudioPreset3Point.
func ParseStudioPreset(s string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(s))
	if p == "" {
		return scenecore3.StudioPreset3Point, nil
	}
	for _, valid := range scenecore5.StudioPresets {
		if p == valid {
			return p, nil
		}
	}
	return "", fmt.Errorf("studio preset %q must be 3-point, rembrandt, rim, product, outdoor, dramatic or flat", s)
}

// stageGrey is the backdrop of a softbox studio, dark enough for a white model and light enough for a black one to stand out.
const stageGrey = 0x818489

// StageClear is the backdrop of the light softbox studios as drawn.
var StageClear = core.RGB(stageGrey)

func StudioRigFor(preset string) scenecore5.StudioRigSpec {
	rig := studioRig(preset)
	rig.StageColor, rig.StageClear, rig.Fill = rig.SkyColor, rig.SkyClear, 1
	switch preset {
	case scenecore3.StudioPresetRembrandt, scenecore3.StudioPresetRim:
		rig.Softbox = 0.3
	case scenecore3.StudioPresetDramatic:
		rig.Softbox = 0.2
	case scenecore3.StudioPresetOutdoor:
		rig.Softbox = 0.6
	default:
		rig.Softbox = 1
		rig.StageColor, rig.StageClear = math3d.Vec3{X: 0.22, Y: 0.23, Z: 0.25}, StageClear
		if preset != scenecore3.StudioPresetProduct && preset != scenecore3.StudioPresetFlat {
			// The key gives the model its form, so the shadow side has about a third of its light.
			rig.Fill = 0.33
		}
	}
	return rig
}

func studioRig(preset string) scenecore5.StudioRigSpec {
	switch preset {
	case scenecore3.StudioPresetRembrandt:
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_key", Color: "#ffebd2", Intensity: 3.2, Shadows: true, Pitch: -0.78, Yaw: 0.78},
				{Name: "_studio_fill", Color: "#8aa8d6", Intensity: 0.35, Shadows: false, Pitch: -0.25, Yaw: -0.95},
				{Name: "_studio_rim", Color: "#ffd8b0", Intensity: 0.9, Shadows: false, Pitch: -0.50, Yaw: 2.65},
			},
			AmbientColor: math3d.Vec3{X: 0.70, Y: 0.78, Z: 0.90},
			AmbientInt:   0.10,
			SkyColor:     math3d.Vec3{X: 0.018, Y: 0.020, Z: 0.026},
			SkyClear:     core.RGB(0x1f222a),
		}
	case scenecore3.StudioPresetRim:
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_rim_left", Color: "#d8ecff", Intensity: 3.4, Shadows: true, Pitch: -0.45, Yaw: 2.45},
				{Name: "_studio_rim_right", Color: "#ffe4c8", Intensity: 3.0, Shadows: false, Pitch: -0.45, Yaw: -2.45},
				{Name: "_studio_fill", Color: "#dce6f5", Intensity: 0.7, Shadows: false, Pitch: -0.25, Yaw: 0.10},
			},
			AmbientColor: math3d.Vec3{X: 0.75, Y: 0.80, Z: 0.90},
			AmbientInt:   0.12,
			SkyColor:     math3d.Vec3{X: 0.014, Y: 0.016, Z: 0.022},
			SkyClear:     core.RGB(0x1a1d26),
		}
	case scenecore3.StudioPresetProduct:
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_key_top", Color: "#ffffff", Intensity: 2.4, Shadows: true, Pitch: -1.05, Yaw: 0.35},
				{Name: "_studio_fill_left", Color: "#f2f6ff", Intensity: 1.4, Shadows: false, Pitch: -0.30, Yaw: -1.10},
				{Name: "_studio_fill_right", Color: "#fff8f0", Intensity: 1.3, Shadows: false, Pitch: -0.30, Yaw: 1.20},
				{Name: "_studio_kick_back", Color: "#ffffff", Intensity: 1.1, Shadows: false, Pitch: -0.55, Yaw: 3.00},
			},
			AmbientColor: math3d.Vec3{X: 0.96, Y: 0.97, Z: 0.99},
			AmbientInt:   0.38,
			SkyColor:     math3d.Vec3{X: 0.18, Y: 0.19, Z: 0.21},
			SkyClear:     core.RGB(0x74777d),
		}
	case scenecore3.StudioPresetOutdoor:
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_sun", Color: "#fff6e0", Intensity: 3.5, Shadows: true, Pitch: -0.85, Yaw: 0.70},
				{Name: "_studio_sky_fill", Color: "#9ec5ff", Intensity: 0.95, Shadows: false, Pitch: -1.20, Yaw: -1.20},
				{Name: "_studio_ground_bounce", Color: "#c8b498", Intensity: 0.40, Shadows: false, Pitch: 0.55, Yaw: -0.70},
			},
			AmbientColor: math3d.Vec3{X: 0.78, Y: 0.88, Z: 1.0},
			AmbientInt:   0.32,
			SkyColor:     math3d.Vec3{X: 0.12, Y: 0.24, Z: 0.46},
			SkyClear:     core.RGB(0x6188b8),
		}
	case scenecore3.StudioPresetDramatic:
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_key", Color: "#ffdfb8", Intensity: 3.8, Shadows: true, Pitch: -0.42, Yaw: 1.25},
				{Name: "_studio_rim", Color: "#8ab8ff", Intensity: 2.2, Shadows: false, Pitch: -0.60, Yaw: -2.20},
			},
			AmbientColor: math3d.Vec3{X: 0.55, Y: 0.62, Z: 0.78},
			AmbientInt:   0.08,
			SkyColor:     math3d.Vec3{X: 0.010, Y: 0.012, Z: 0.018},
			SkyClear:     core.RGB(0x151820),
		}
	case scenecore3.StudioPresetFlat:
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_front_left", Color: "#ffffff", Intensity: 1.2, Shadows: false, Pitch: -0.35, Yaw: 0.78},
				{Name: "_studio_front_right", Color: "#ffffff", Intensity: 1.2, Shadows: false, Pitch: -0.35, Yaw: -0.78},
				{Name: "_studio_back_left", Color: "#ffffff", Intensity: 1.0, Shadows: false, Pitch: -0.35, Yaw: 2.36},
				{Name: "_studio_back_right", Color: "#ffffff", Intensity: 1.0, Shadows: false, Pitch: -0.35, Yaw: -2.36},
			},
			AmbientColor: math3d.Vec3{X: 1.0, Y: 1.0, Z: 1.0},
			AmbientInt:   0.45,
			SkyColor:     math3d.Vec3{X: 0.055, Y: 0.058, Z: 0.064},
			SkyClear:     core.RGB(0x41444a),
		}
	default: // StudioPreset3Point
		return scenecore5.StudioRigSpec{
			Lights: []scenecore3.StudioLightSpec{
				{Name: "_studio_key", Color: "#fff4e6", Intensity: 2.6, Shadows: true, Pitch: -0.65, Yaw: -0.60, Beside: 3.24},
				{Name: "_studio_fill", Color: "#c8dcff", Intensity: 0.9, Shadows: false, Pitch: -0.35, Yaw: 0.85, Beside: 0.65},
				{Name: "_studio_rim", Color: "#ffe8d0", Intensity: 1.3, Shadows: false, Pitch: -0.55, Yaw: 2.75, Beside: 3},
			},
			AmbientColor: math3d.Vec3{X: 0.92, Y: 0.95, Z: 1.0},
			AmbientInt:   0.25,
			FloorAmbient: true,
			SkyColor:     math3d.Vec3{X: 0.032, Y: 0.036, Z: 0.044},
			SkyClear:     core.RGB(0x30343c),
		}
	}
}
