package scenevfx

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported game VFX particle emitter presets.
const (
	EmitterPresetSparks       = "sparks"
	EmitterPresetFire         = "fire"
	EmitterPresetSmoke        = "smoke"
	EmitterPresetRain         = "rain"
	EmitterPresetSnow         = "snow"
	EmitterPresetMagicAura    = "magic-aura"
	EmitterPresetMuzzleFlash  = "muzzle-flash"
	EmitterPresetPortalVortex = "portal-vortex"
)

// Supported particle emitter spawn shapes.
const (
	EmitterShapePoint  = "point"
	EmitterShapeCone   = "cone"
	EmitterShapeSphere = "sphere"
	EmitterShapeRing   = "ring"
	EmitterShapeBox    = "box"
)

// Supported particle blend modes and quad alignments.
const (
	EmitterBlendAdditive = "additive"
	EmitterBlendAlpha    = "alpha"

	EmitterAlignBillboard = "billboard"
	EmitterAlignVelocity  = "velocity"

	DefaultEmitterPreset = EmitterPresetSparks
	DefaultEmitterSeed   = int64(1)
	DefaultEmitterScale  = 1.0
	EmitterSpecVersion   = 1
)

// EmitterPresets returns the canonical list of supported emitter preset names.
func EmitterPresets() []string {
	return []string{
		EmitterPresetSparks,
		EmitterPresetFire,
		EmitterPresetSmoke,
		EmitterPresetRain,
		EmitterPresetSnow,
		EmitterPresetMagicAura,
		EmitterPresetMuzzleFlash,
		EmitterPresetPortalVortex,
	}
}

// EmitterShapes returns the canonical list of supported emitter shape names.
func EmitterShapes() []string {
	return []string{
		EmitterShapePoint,
		EmitterShapeCone,
		EmitterShapeSphere,
		EmitterShapeRing,
		EmitterShapeBox,
	}
}

// EmitterSpec configures particle emitter generation and snapshot simulation.
// Nil pointer fields inherit the selected preset's calibrated defaults.
type EmitterSpec struct {
	Preset   string
	Name     string
	Shape    string
	Time     *float64
	Count    int
	Rate     *float64
	Lifetime float64
	Speed    *float64
	Gravity  *float64
	Spread   *float64
	Scale    float64
	Seed     int64
}

// EmitterColorStop defines an sRGB RGBA color keyframe along normalized particle life [0, 1].
type EmitterColorStop struct {
	T    float64    `json:"t"`
	RGBA [4]float64 `json:"rgba"`
}

// EmitterSizeStop defines a size multiplier keyframe along normalized particle life [0, 1].
type EmitterSizeStop struct {
	T     float64 `json:"t"`
	Scale float64 `json:"scale"`
}

// EmitterShapeSpec describes the emission volume in local metres.
type EmitterShapeSpec struct {
	Type        string     `json:"type"`
	Radius      float64    `json:"radius,omitempty"`
	InnerRadius float64    `json:"innerRadius,omitempty"`
	AngleDeg    float64    `json:"angleDeg,omitempty"`
	Extents     [3]float64 `json:"extents,omitempty"`
	Offset      [3]float64 `json:"offset,omitempty"`
	Direction   [3]float64 `json:"direction"`
}

// EmitterEmissionSpec describes continuous rate, initial burst, and live cap.
type EmitterEmissionSpec struct {
	Rate         float64 `json:"rate"`
	Burst        int     `json:"burst"`
	MaxParticles int     `json:"maxParticles"`
}

// EmitterPhysicsSpec describes forces acting on simulated particles.
type EmitterPhysicsSpec struct {
	Gravity        [3]float64 `json:"gravity"`
	Drag           float64    `json:"drag"`
	Turbulence     float64    `json:"turbulence"`
	TurbulenceFreq float64    `json:"turbulenceFreq"`
	Swirl          float64    `json:"swirl"`
}

// EmitterBounds is the axis-aligned bounding box of the simulated particle cloud in metres.
type EmitterBounds struct {
	Min [3]float64 `json:"min"`
	Max [3]float64 `json:"max"`
}

// EmitterDefinition is the engine-neutral JSON particle emitter specification
// compatible with Niagara, Unity Shuriken, and Godot GPUParticles.
type EmitterDefinition struct {
	Version          int                 `json:"version"`
	Name             string              `json:"name"`
	Preset           string              `json:"preset"`
	Seed             int64               `json:"seed"`
	SnapshotTime     float64             `json:"snapshotTime"`
	Duration         float64             `json:"duration"`
	Looping          bool                `json:"looping"`
	BlendMode        string              `json:"blendMode"`
	Alignment        string              `json:"alignment"`
	Shape            EmitterShapeSpec    `json:"shape"`
	Emission         EmitterEmissionSpec `json:"emission"`
	Lifetime         [2]float64          `json:"lifetime"`
	InitialSpeed     [2]float64          `json:"initialSpeed"`
	SpreadDeg        float64             `json:"spreadDeg"`
	InitialSize      [2]float64          `json:"initialSize"`
	Stretch          float64             `json:"stretch"`
	Physics          EmitterPhysicsSpec  `json:"physics"`
	ColorOverLife    []EmitterColorStop  `json:"colorOverLife"`
	SizeOverLife     []EmitterSizeStop   `json:"sizeOverLife"`
	EmissiveStrength float64             `json:"emissiveStrength"`
	Bounds           EmitterBounds       `json:"bounds"`
	ActiveParticles  int                 `json:"activeParticles"`
}

// SimulatedParticle holds one live particle evaluated at the snapshot time.
type SimulatedParticle struct {
	Position [3]float64
	Velocity [3]float64
	Age      float64
	Lifetime float64
	NormAge  float64
	Size     float64
	Roll     float64
	Color    [4]float64
}

// EmitterPreviewStats summarizes a baked particle preview GLB mesh.
type EmitterPreviewStats struct {
	Particles       int           `json:"particles"`
	Vertices        int           `json:"vertices"`
	Triangles       int           `json:"triangles"`
	Bounds          EmitterBounds `json:"bounds"`
	HasUVs          bool          `json:"hasUVs"`
	HasNormals      bool          `json:"hasNormals"`
	HasTangents     bool          `json:"hasTangents"`
	HasVertexColors bool          `json:"hasVertexColors"`
	BlendMode       string        `json:"blendMode"`
	Alignment       string        `json:"alignment"`
	Emissive        float64       `json:"emissive"`
}

// EmitterResult bundles the engine-neutral definition and live simulated particles.
type EmitterResult struct {
	Definition EmitterDefinition
	Particles  []SimulatedParticle
}

type emitterPresetTemplate struct {
	shape            EmitterShapeSpec
	emission         EmitterEmissionSpec
	duration         float64
	defaultTime      float64
	looping          bool
	blendMode        string
	alignment        string
	lifetime         [2]float64
	initialSpeed     [2]float64
	spreadDeg        float64
	initialSize      [2]float64
	stretch          float64
	physics          EmitterPhysicsSpec
	colorOverLife    []EmitterColorStop
	sizeOverLife     []EmitterSizeStop
	emissiveStrength float64
}

func lookupEmitterPreset(preset string) (emitterPresetTemplate, bool) {
	switch preset {
	case EmitterPresetSparks:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapeCone,
				Radius:    0.04,
				AngleDeg:  35,
				Direction: [3]float64{0, 1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 90, Burst: 40, MaxParticles: 160},
			duration:     2.0,
			defaultTime:  0.65,
			looping:      true,
			blendMode:    EmitterBlendAdditive,
			alignment:    EmitterAlignVelocity,
			lifetime:     [2]float64{0.4, 1.1},
			initialSpeed: [2]float64{3.5, 6.5},
			spreadDeg:    38,
			initialSize:  [2]float64{0.025, 0.055},
			stretch:      3.5,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, -9.81, 0},
				Drag:           0.8,
				Turbulence:     1.2,
				TurbulenceFreq: 2.5,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{1.0, 0.96, 0.82, 1.0}},
				{T: 0.35, RGBA: [4]float64{1.0, 0.55, 0.12, 0.95}},
				{T: 1.0, RGBA: [4]float64{0.75, 0.15, 0.02, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.7},
				{T: 0.15, Scale: 1.0},
				{T: 1.0, Scale: 0.15},
			},
			emissiveStrength: 3.5,
		}, true

	case EmitterPresetFire:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapeCone,
				Radius:    0.22,
				AngleDeg:  18,
				Direction: [3]float64{0, 1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 85, Burst: 0, MaxParticles: 140},
			duration:     2.0,
			defaultTime:  1.2,
			looping:      true,
			blendMode:    EmitterBlendAdditive,
			alignment:    EmitterAlignBillboard,
			lifetime:     [2]float64{0.6, 1.3},
			initialSpeed: [2]float64{1.0, 2.2},
			spreadDeg:    18,
			initialSize:  [2]float64{0.18, 0.36},
			stretch:      1.35,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, 2.4, 0},
				Drag:           0.6,
				Turbulence:     1.6,
				TurbulenceFreq: 1.8,
				Swirl:          0.4,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{1.0, 0.95, 0.7, 0.0}},
				{T: 0.12, RGBA: [4]float64{1.0, 0.78, 0.2, 0.95}},
				{T: 0.55, RGBA: [4]float64{0.95, 0.28, 0.04, 0.85}},
				{T: 1.0, RGBA: [4]float64{0.25, 0.06, 0.02, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.35},
				{T: 0.25, Scale: 1.0},
				{T: 0.75, Scale: 0.85},
				{T: 1.0, Scale: 0.2},
			},
			emissiveStrength: 3.0,
		}, true

	case EmitterPresetSmoke:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapeCone,
				Radius:    0.28,
				AngleDeg:  24,
				Direction: [3]float64{0, 1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 36, Burst: 0, MaxParticles: 100},
			duration:     3.5,
			defaultTime:  2.2,
			looping:      true,
			blendMode:    EmitterBlendAlpha,
			alignment:    EmitterAlignBillboard,
			lifetime:     [2]float64{1.8, 3.2},
			initialSpeed: [2]float64{0.5, 1.1},
			spreadDeg:    24,
			initialSize:  [2]float64{0.28, 0.52},
			stretch:      1.0,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, 0.65, 0},
				Drag:           0.9,
				Turbulence:     0.85,
				TurbulenceFreq: 0.9,
				Swirl:          0.2,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{0.32, 0.33, 0.35, 0.0}},
				{T: 0.18, RGBA: [4]float64{0.42, 0.43, 0.46, 0.55}},
				{T: 0.65, RGBA: [4]float64{0.58, 0.60, 0.63, 0.35}},
				{T: 1.0, RGBA: [4]float64{0.68, 0.70, 0.72, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.45},
				{T: 0.35, Scale: 1.0},
				{T: 1.0, Scale: 1.85},
			},
			emissiveStrength: 0.2,
		}, true

	case EmitterPresetRain:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapeBox,
				Extents:   [3]float64{2.5, 0.2, 2.5},
				Offset:    [3]float64{0, 4.0, 0},
				Direction: [3]float64{0, -1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 220, Burst: 0, MaxParticles: 220},
			duration:     2.0,
			defaultTime:  0.75,
			looping:      true,
			blendMode:    EmitterBlendAlpha,
			alignment:    EmitterAlignVelocity,
			lifetime:     [2]float64{0.55, 0.85},
			initialSpeed: [2]float64{7.0, 9.5},
			spreadDeg:    4,
			initialSize:  [2]float64{0.015, 0.028},
			stretch:      6.5,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, -9.81, 0},
				Drag:           0.1,
				Turbulence:     0.2,
				TurbulenceFreq: 0.5,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{0.72, 0.84, 0.96, 0.0}},
				{T: 0.1, RGBA: [4]float64{0.76, 0.88, 1.0, 0.65}},
				{T: 0.85, RGBA: [4]float64{0.68, 0.80, 0.95, 0.55}},
				{T: 1.0, RGBA: [4]float64{0.65, 0.78, 0.92, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.8},
				{T: 0.2, Scale: 1.0},
				{T: 1.0, Scale: 0.9},
			},
			emissiveStrength: 0.4,
		}, true

	case EmitterPresetSnow:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapeBox,
				Extents:   [3]float64{2.5, 0.25, 2.5},
				Offset:    [3]float64{0, 3.5, 0},
				Direction: [3]float64{0, -1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 70, Burst: 0, MaxParticles: 180},
			duration:     4.0,
			defaultTime:  2.4,
			looping:      true,
			blendMode:    EmitterBlendAlpha,
			alignment:    EmitterAlignBillboard,
			lifetime:     [2]float64{2.4, 3.8},
			initialSpeed: [2]float64{0.35, 0.75},
			spreadDeg:    18,
			initialSize:  [2]float64{0.035, 0.075},
			stretch:      1.0,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, -0.45, 0},
				Drag:           1.4,
				Turbulence:     0.9,
				TurbulenceFreq: 1.1,
				Swirl:          0.15,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{0.92, 0.96, 1.0, 0.0}},
				{T: 0.15, RGBA: [4]float64{0.95, 0.98, 1.0, 0.85}},
				{T: 0.8, RGBA: [4]float64{0.90, 0.95, 1.0, 0.75}},
				{T: 1.0, RGBA: [4]float64{0.88, 0.94, 1.0, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.5},
				{T: 0.2, Scale: 1.0},
				{T: 0.85, Scale: 0.95},
				{T: 1.0, Scale: 0.2},
			},
			emissiveStrength: 0.6,
		}, true

	case EmitterPresetMagicAura:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapeSphere,
				Radius:    0.85,
				Direction: [3]float64{0, 1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 75, Burst: 24, MaxParticles: 160},
			duration:     2.5,
			defaultTime:  1.3,
			looping:      true,
			blendMode:    EmitterBlendAdditive,
			alignment:    EmitterAlignBillboard,
			lifetime:     [2]float64{1.0, 2.0},
			initialSpeed: [2]float64{0.4, 1.1},
			spreadDeg:    180,
			initialSize:  [2]float64{0.06, 0.14},
			stretch:      1.0,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, 0.55, 0},
				Drag:           0.75,
				Turbulence:     1.1,
				TurbulenceFreq: 1.6,
				Swirl:          2.2,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{0.75, 0.98, 1.0, 0.0}},
				{T: 0.18, RGBA: [4]float64{0.25, 0.85, 1.0, 0.95}},
				{T: 0.65, RGBA: [4]float64{0.65, 0.30, 1.0, 0.80}},
				{T: 1.0, RGBA: [4]float64{0.35, 0.10, 0.85, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.2},
				{T: 0.25, Scale: 1.0},
				{T: 0.75, Scale: 0.8},
				{T: 1.0, Scale: 0.05},
			},
			emissiveStrength: 3.2,
		}, true

	case EmitterPresetMuzzleFlash:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:      EmitterShapePoint,
				Direction: [3]float64{0, 0, 1},
			},
			emission:     EmitterEmissionSpec{Rate: 0, Burst: 64, MaxParticles: 64},
			duration:     0.18,
			defaultTime:  0.045,
			looping:      false,
			blendMode:    EmitterBlendAdditive,
			alignment:    EmitterAlignVelocity,
			lifetime:     [2]float64{0.06, 0.14},
			initialSpeed: [2]float64{6.0, 14.0},
			spreadDeg:    28,
			initialSize:  [2]float64{0.06, 0.16},
			stretch:      2.8,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, 0, 0},
				Drag:           6.0,
				Turbulence:     2.5,
				TurbulenceFreq: 4.0,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{1.0, 0.99, 0.92, 1.0}},
				{T: 0.25, RGBA: [4]float64{1.0, 0.82, 0.30, 0.95}},
				{T: 0.65, RGBA: [4]float64{1.0, 0.38, 0.05, 0.65}},
				{T: 1.0, RGBA: [4]float64{0.40, 0.12, 0.02, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.6},
				{T: 0.2, Scale: 1.25},
				{T: 1.0, Scale: 0.15},
			},
			emissiveStrength: 4.5,
		}, true

	case EmitterPresetPortalVortex:
		return emitterPresetTemplate{
			shape: EmitterShapeSpec{
				Type:        EmitterShapeRing,
				Radius:      1.2,
				InnerRadius: 0.85,
				Direction:   [3]float64{0, 1, 0},
			},
			emission:     EmitterEmissionSpec{Rate: 110, Burst: 30, MaxParticles: 200},
			duration:     2.5,
			defaultTime:  1.4,
			looping:      true,
			blendMode:    EmitterBlendAdditive,
			alignment:    EmitterAlignVelocity,
			lifetime:     [2]float64{1.0, 1.8},
			initialSpeed: [2]float64{0.5, 1.2},
			spreadDeg:    25,
			initialSize:  [2]float64{0.06, 0.15},
			stretch:      2.2,
			physics: EmitterPhysicsSpec{
				Gravity:        [3]float64{0, 0.3, 0},
				Drag:           0.5,
				Turbulence:     0.9,
				TurbulenceFreq: 1.4,
				Swirl:          4.8,
			},
			colorOverLife: []EmitterColorStop{
				{T: 0.0, RGBA: [4]float64{0.35, 0.95, 1.0, 0.0}},
				{T: 0.2, RGBA: [4]float64{0.55, 0.40, 1.0, 0.95}},
				{T: 0.65, RGBA: [4]float64{0.85, 0.22, 0.95, 0.85}},
				{T: 1.0, RGBA: [4]float64{0.20, 0.05, 0.55, 0.0}},
			},
			sizeOverLife: []EmitterSizeStop{
				{T: 0.0, Scale: 0.25},
				{T: 0.25, Scale: 1.0},
				{T: 0.8, Scale: 0.7},
				{T: 1.0, Scale: 0.1},
			},
			emissiveStrength: 3.4,
		}, true
	}
	return emitterPresetTemplate{}, false
}

// EvaluateColorOverLife linearly interpolates RGBA stops at normalized age t in [0, 1].
func EvaluateColorOverLife(stops []EmitterColorStop, t float64) [4]float64 {
	if len(stops) == 0 {
		return [4]float64{1, 1, 1, 1}
	}
	if t <= stops[0].T {
		return clampRGBA(stops[0].RGBA)
	}
	last := stops[len(stops)-1]
	if t >= last.T {
		return clampRGBA(last.RGBA)
	}
	for i := 0; i < len(stops)-1; i++ {
		a, b := stops[i], stops[i+1]
		if t >= a.T && t <= b.T {
			span := b.T - a.T
			if span <= 1e-12 {
				return clampRGBA(b.RGBA)
			}
			f := (t - a.T) / span
			return clampRGBA([4]float64{
				a.RGBA[0] + (b.RGBA[0]-a.RGBA[0])*f,
				a.RGBA[1] + (b.RGBA[1]-a.RGBA[1])*f,
				a.RGBA[2] + (b.RGBA[2]-a.RGBA[2])*f,
				a.RGBA[3] + (b.RGBA[3]-a.RGBA[3])*f,
			})
		}
	}
	return clampRGBA(last.RGBA)
}

// EvaluateSizeOverLife linearly interpolates size curve stops at normalized age t in [0, 1].
func EvaluateSizeOverLife(stops []EmitterSizeStop, t float64) float64 {
	if len(stops) == 0 {
		return 1.0
	}
	if t <= stops[0].T {
		return math.Max(0, stops[0].Scale)
	}
	last := stops[len(stops)-1]
	if t >= last.T {
		return math.Max(0, last.Scale)
	}
	for i := 0; i < len(stops)-1; i++ {
		a, b := stops[i], stops[i+1]
		if t >= a.T && t <= b.T {
			span := b.T - a.T
			if span <= 1e-12 {
				return math.Max(0, b.Scale)
			}
			f := (t - a.T) / span
			return math.Max(0, a.Scale+(b.Scale-a.Scale)*f)
		}
	}
	return math.Max(0, last.Scale)
}

// BuildEmitter resolves a particle emitter specification and simulates its deterministic
// particle cloud at the requested snapshot time.
func BuildEmitter(spec EmitterSpec) (*EmitterResult, error) {
	preset := strings.ToLower(strings.TrimSpace(spec.Preset))
	if preset == "" {
		preset = DefaultEmitterPreset
	}
	tpl, ok := lookupEmitterPreset(preset)
	if !ok {
		return nil, fmt.Errorf("scene: unsupported emitter preset %q (want %s)", spec.Preset, strings.Join(EmitterPresets(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultEmitterScale
	}
	if !isFiniteF64(scale) || scale <= 0 {
		return nil, fmt.Errorf("scene: emitter scale must be finite and > 0, got %v", scale)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultEmitterSeed
	}

	snapTime := tpl.defaultTime
	if spec.Time != nil {
		snapTime = *spec.Time
	}
	if !isFiniteF64(snapTime) || snapTime < 0 {
		return nil, fmt.Errorf("scene: emitter time must be finite and >= 0, got %v", snapTime)
	}

	shape := tpl.shape
	if s := strings.ToLower(strings.TrimSpace(spec.Shape)); s != "" {
		switch s {
		case EmitterShapePoint, EmitterShapeCone, EmitterShapeSphere, EmitterShapeRing, EmitterShapeBox:
			shape.Type = s
			if s == EmitterShapeSphere && shape.Radius <= 0 {
				shape.Radius = 0.5
			}
			if s == EmitterShapeRing {
				if shape.Radius <= 0 {
					shape.Radius = 0.8
				}
				if shape.InnerRadius <= 0 || shape.InnerRadius >= shape.Radius {
					shape.InnerRadius = shape.Radius * 0.65
				}
			}
			if s == EmitterShapeCone && shape.AngleDeg <= 0 {
				shape.AngleDeg = 25
			}
			if s == EmitterShapeBox && shape.Extents == [3]float64{} {
				shape.Extents = [3]float64{0.5, 0.5, 0.5}
			}
		default:
			return nil, fmt.Errorf("scene: unsupported emitter shape %q (want %s)", spec.Shape, strings.Join(EmitterShapes(), ", "))
		}
	}

	// Apply spatial scale to shape geometry, initial sizes, and velocities.
	shape.Radius = scenescatter.Round6(shape.Radius * scale)
	shape.InnerRadius = scenescatter.Round6(shape.InnerRadius * scale)
	shape.Extents = [3]float64{
		scenescatter.Round6(shape.Extents[0] * scale),
		scenescatter.Round6(shape.Extents[1] * scale),
		scenescatter.Round6(shape.Extents[2] * scale),
	}
	shape.Offset = [3]float64{
		scenescatter.Round6(shape.Offset[0] * scale),
		scenescatter.Round6(shape.Offset[1] * scale),
		scenescatter.Round6(shape.Offset[2] * scale),
	}
	shape.Direction = normalizeVec3F64(shape.Direction)

	emission := tpl.emission
	if spec.Count < 0 {
		return nil, fmt.Errorf("scene: emitter count must be > 0, got %d", spec.Count)
	}
	if spec.Count > 0 {
		emission.MaxParticles = spec.Count
		if emission.Burst > 0 {
			if emission.Rate == 0 {
				emission.Burst = spec.Count
			} else if emission.Burst > spec.Count {
				emission.Burst = spec.Count
			}
		}
	}
	if spec.Rate != nil {
		if !isFiniteF64(*spec.Rate) || *spec.Rate < 0 {
			return nil, fmt.Errorf("scene: emitter rate must be finite and >= 0, got %v", *spec.Rate)
		}
		emission.Rate = *spec.Rate
	}

	lifetime := tpl.lifetime
	if spec.Lifetime < 0 || !isFiniteF64(spec.Lifetime) {
		return nil, fmt.Errorf("scene: emitter lifetime must be finite and > 0, got %v", spec.Lifetime)
	}
	if spec.Lifetime > 0 {
		mean := 0.5 * (tpl.lifetime[0] + tpl.lifetime[1])
		ratio := 1.0
		if mean > 1e-6 {
			ratio = spec.Lifetime / mean
		}
		lifetime = [2]float64{
			scenescatter.Round6(math.Max(1e-3, tpl.lifetime[0]*ratio)),
			scenescatter.Round6(math.Max(1e-3, tpl.lifetime[1]*ratio)),
		}
	}

	speed := [2]float64{
		scenescatter.Round6(tpl.initialSpeed[0] * scale),
		scenescatter.Round6(tpl.initialSpeed[1] * scale),
	}
	if spec.Speed != nil {
		if !isFiniteF64(*spec.Speed) || *spec.Speed < 0 {
			return nil, fmt.Errorf("scene: emitter speed must be finite and >= 0, got %v", *spec.Speed)
		}
		mean := 0.5 * (tpl.initialSpeed[0] + tpl.initialSpeed[1])
		if *spec.Speed == 0 {
			speed = [2]float64{0, 0}
		} else if mean > 1e-6 {
			ratio := (*spec.Speed * scale) / mean
			speed = [2]float64{
				scenescatter.Round6(tpl.initialSpeed[0] * ratio),
				scenescatter.Round6(tpl.initialSpeed[1] * ratio),
			}
		} else {
			speed = [2]float64{scenescatter.Round6(*spec.Speed * scale * 0.8), scenescatter.Round6(*spec.Speed * scale * 1.2)}
		}
	}

	spreadDeg := tpl.spreadDeg
	if spec.Spread != nil {
		if !isFiniteF64(*spec.Spread) || *spec.Spread < 0 || *spec.Spread > 360 {
			return nil, fmt.Errorf("scene: emitter spread must be in [0, 360], got %v", *spec.Spread)
		}
		spreadDeg = *spec.Spread
		if shape.Type == EmitterShapeCone {
			shape.AngleDeg = scenescatter.Round6(math.Min(180, spreadDeg))
		}
	}

	physics := tpl.physics
	physics.Gravity = [3]float64{
		scenescatter.Round6(physics.Gravity[0] * scale),
		scenescatter.Round6(physics.Gravity[1] * scale),
		scenescatter.Round6(physics.Gravity[2] * scale),
	}
	if spec.Gravity != nil {
		if !isFiniteF64(*spec.Gravity) {
			return nil, fmt.Errorf("scene: emitter gravity must be finite, got %v", *spec.Gravity)
		}
		physics.Gravity[1] = scenescatter.Round6(*spec.Gravity * scale)
	}
	physics.Turbulence = scenescatter.Round6(physics.Turbulence * scale)
	if scale > 1e-6 {
		physics.TurbulenceFreq = scenescatter.Round6(physics.TurbulenceFreq / scale)
	}

	initSize := [2]float64{
		scenescatter.Round6(tpl.initialSize[0] * scale),
		scenescatter.Round6(tpl.initialSize[1] * scale),
	}

	name := strings.TrimSpace(spec.Name)
	if name == "" {
		name = "emitter_" + strings.ReplaceAll(preset, "-", "_")
	}

	colorStops := make([]EmitterColorStop, len(tpl.colorOverLife))
	copy(colorStops, tpl.colorOverLife)
	sizeStops := make([]EmitterSizeStop, len(tpl.sizeOverLife))
	copy(sizeStops, tpl.sizeOverLife)

	def := EmitterDefinition{
		Version:          EmitterSpecVersion,
		Name:             name,
		Preset:           preset,
		Seed:             seed,
		SnapshotTime:     scenescatter.Round6(snapTime),
		Duration:         scenescatter.Round6(tpl.duration),
		Looping:          tpl.looping,
		BlendMode:        tpl.blendMode,
		Alignment:        tpl.alignment,
		Shape:            shape,
		Emission:         emission,
		Lifetime:         lifetime,
		InitialSpeed:     speed,
		SpreadDeg:        scenescatter.Round6(spreadDeg),
		InitialSize:      initSize,
		Stretch:          scenescatter.Round6(tpl.stretch),
		Physics:          physics,
		ColorOverLife:    colorStops,
		SizeOverLife:     sizeStops,
		EmissiveStrength: scenescatter.Round6(tpl.emissiveStrength),
	}

	particles := simulateEmitterParticles(def)
	def.ActiveParticles = len(particles)
	def.Bounds = computeEmitterBounds(particles, def.Shape.Offset)

	return &EmitterResult{
		Definition: def,
		Particles:  particles,
	}, nil
}

// BuildEmitterPreviewMesh bakes a simulated particle cloud into a deterministic glTF/GLB
// Scene with camera- or velocity-aligned billboard/ribbon quads, per-particle COLOR_0
// RGBA lifetime colors, [0,1]^2 UVs, normals, tangents, and an emissive PBR material.
func BuildEmitterPreviewMesh(res *EmitterResult) (*sceneclothedit1.Scene, EmitterPreviewStats, error) {
	if res == nil {
		return nil, EmitterPreviewStats{}, errors.New("scene: nil emitter result")
	}
	if len(res.Particles) == 0 {
		return nil, EmitterPreviewStats{}, fmt.Errorf("scene: emitter %q has 0 active particles at t=%v; cannot bake preview mesh", res.Definition.Name, res.Definition.SnapshotTime)
	}

	def := res.Definition
	n := len(res.Particles)
	positions := make([]math3d.Vec3, 0, n*4)
	normals := make([]math3d.Vec3, 0, n*4)
	uvs := make([]math3d.Vec2, 0, n*4)
	vcolors := make([]math3d.Vec4, 0, n*4)
	indices := make([]uint32, 0, n*6)

	// Canonical preview camera view vector (from front-right slightly elevated).
	viewDir := normalizeVec3F64([3]float64{0.35, 0.25, 0.90})
	worldUp := [3]float64{0, 1, 0}
	camRight := normalizeVec3F64(crossVec3F64(worldUp, viewDir))
	camUp := normalizeVec3F64(crossVec3F64(viewDir, camRight))

	var meanR, meanG, meanB float64

	for _, p := range res.Particles {
		halfW := math.Max(1e-4, p.Size*0.5)
		halfH := halfW

		var axisU, axisV, normal [3]float64
		velLen := lenVec3F64(p.Velocity)

		if def.Alignment == EmitterAlignVelocity && velLen > 1e-4 {
			axisV = scaleVec3F64(p.Velocity, 1.0/velLen)
			side := crossVec3F64(viewDir, axisV)
			if lenVec3F64(side) < 1e-4 {
				side = crossVec3F64(worldUp, axisV)
				if lenVec3F64(side) < 1e-4 {
					side = [3]float64{1, 0, 0}
				}
			}
			axisU = normalizeVec3F64(side)
			normal = normalizeVec3F64(crossVec3F64(axisU, axisV))
			stretch := math.Max(1.0, def.Stretch)
			// Scale streak length smoothly with speed while keeping bounds readable.
			speedFactor := math.Min(2.0, math.Max(0.45, velLen*0.35))
			halfH = halfW * stretch * speedFactor
		} else {
			cosR := math.Cos(p.Roll)
			sinR := math.Sin(p.Roll)
			axisU = addVec3F64(scaleVec3F64(camRight, cosR), scaleVec3F64(camUp, sinR))
			axisV = addVec3F64(scaleVec3F64(camRight, -sinR), scaleVec3F64(camUp, cosR))
			normal = viewDir
			if def.Stretch > 1.0 {
				halfH = halfW * def.Stretch
			}
		}

		du := scaleVec3F64(axisU, halfW)
		dv := scaleVec3F64(axisV, halfH)

		p0 := subVec3F64(subVec3F64(p.Position, du), dv)
		p1 := subVec3F64(addVec3F64(p.Position, du), dv)
		p2 := addVec3F64(addVec3F64(p.Position, du), dv)
		p3 := addVec3F64(subVec3F64(p.Position, du), dv)

		n32 := toVec3F32(normal)
		cLin := math3d.Vec4{
			X: srgbUnitToLinear(p.Color[0]),
			Y: srgbUnitToLinear(p.Color[1]),
			Z: srgbUnitToLinear(p.Color[2]),
			W: float32(emitterClamp01(p.Color[3])),
		}
		meanR += float64(cLin.X)
		meanG += float64(cLin.Y)
		meanB += float64(cLin.Z)

		base := uint32(len(positions))
		positions = append(positions, toVec3F32(p0), toVec3F32(p1), toVec3F32(p2), toVec3F32(p3))
		normals = append(normals, n32, n32, n32, n32)
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 1},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 0, Y: 0},
		)
		vcolors = append(vcolors, cLin, cLin, cLin, cLin)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	mesh := render3d.Mesh{
		Positions:    positions,
		Normals:      normals,
		UVs:          uvs,
		LinearColors: vcolors,
		Indices:      indices,
	}
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, EmitterPreviewStats{}, fmt.Errorf("scene: emitter preview tangents: %w", err)
	}

	invN := 1.0 / float64(n)
	em := def.EmissiveStrength
	emissive := math3d.Vec3{
		X: float32(meanR * invN * em),
		Y: float32(meanG * invN * em),
		Z: float32(meanB * invN * em),
	}

	mat := scenemodel.Material{
		Name:        def.Name + "_mat",
		BaseColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Emissive:    emissive,
		Roughness:   1.0,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
		Unlit:       true,
	}

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(def.Name)
	if err := root.AddChild(meshNode); err != nil {
		return nil, EmitterPreviewStats{}, err
	}
	part := scenemodel.Part{
		Mesh:         mesh,
		MeshID:       1,
		MaterialID:   1,
		Material:     mat,
		VertexColors: vcolors,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{def.Name: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: def.Name,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}

	bounds := computeMeshEmitterBounds(positions)
	sc := &sceneclothedit1.Scene{
		Path:          def.Name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: mat.Name},
	}
	stats := EmitterPreviewStats{
		Particles:       n,
		Vertices:        len(mesh.Positions),
		Triangles:       len(mesh.Indices) / 3,
		Bounds:          bounds,
		HasUVs:          len(mesh.UVs) == len(mesh.Positions),
		HasNormals:      len(mesh.Normals) == len(mesh.Positions),
		HasTangents:     len(mesh.Tangents) == len(mesh.Positions),
		HasVertexColors: len(vcolors) == len(mesh.Positions),
		BlendMode:       def.BlendMode,
		Alignment:       def.Alignment,
		Emissive:        scenescatter.Round6(def.EmissiveStrength),
	}
	return sc, stats, nil
}

// emitterRNG is a deterministic splitmix64 PRNG so simulation output is identical
// across platforms and Go toolchain versions.
type emitterRNG struct {
	state uint64
}

func newEmitterRNG(seed uint64) *emitterRNG {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return &emitterRNG{state: seed}
}

func (r *emitterRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *emitterRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *emitterRNG) rangeF64(lo, hi float64) float64 {
	if hi <= lo {
		return lo
	}
	return lo + (hi-lo)*r.Float64()
}

type spawnCandidate struct {
	id        int
	spawnTime float64
}

func simulateEmitterParticles(def EmitterDefinition) []SimulatedParticle {
	maxP := def.Emission.MaxParticles
	if maxP <= 0 {
		return nil
	}
	snapT := def.SnapshotTime
	maxLife := def.Lifetime[1]

	var candidates []spawnCandidate
	nextID := 0

	// Instantaneous burst at t = 0.
	if def.Emission.Burst > 0 && snapT <= maxLife {
		for i := 0; i < def.Emission.Burst; i++ {
			candidates = append(candidates, spawnCandidate{id: nextID, spawnTime: 0})
			nextID++
		}
	}

	// Continuous emission up to snapshotTime.
	if def.Emission.Rate > 0 {
		dtSpawn := 1.0 / def.Emission.Rate
		windowStart := math.Max(0, snapT-maxLife)
		startIdx := int(math.Floor(windowStart / dtSpawn))
		endIdx := int(math.Floor(snapT / dtSpawn))
		// Bound total candidates to avoid pathological rates.
		if endIdx-startIdx > maxP*8 {
			startIdx = endIdx - maxP*8
		}
		for idx := startIdx; idx <= endIdx; idx++ {
			baseT := float64(idx) * dtSpawn
			jitterRNG := newEmitterRNG(uint64(def.Seed) ^ uint64(idx+1)*0x517cc1b727220a95)
			jitter := (jitterRNG.Float64() - 0.5) * 0.6 * dtSpawn
			t := math.Max(0, math.Min(snapT, baseT+jitter))
			candidates = append(candidates, spawnCandidate{id: nextID + idx, spawnTime: t})
		}
	}

	// Simulate each candidate deterministically and retain those alive at snapT.
	live := make([]SimulatedParticle, 0, min(len(candidates), maxP))
	for _, cand := range candidates {
		pRNG := newEmitterRNG(uint64(def.Seed) ^ uint64(cand.id+1)*0x9e3779b97f4a7c15)
		life := pRNG.rangeF64(def.Lifetime[0], def.Lifetime[1])
		age := snapT - cand.spawnTime
		if age < 0 || age > life {
			continue
		}

		pos, dir := sampleEmitterShape(def.Shape, def.SpreadDeg, pRNG)
		spd := pRNG.rangeF64(def.InitialSpeed[0], def.InitialSpeed[1])
		vel := scaleVec3F64(dir, spd)
		baseSize := pRNG.rangeF64(def.InitialSize[0], def.InitialSize[1])
		roll := pRNG.rangeF64(0, 2*math.Pi)
		phase := pRNG.rangeF64(0, 2*math.Pi)

		pos, vel = integrateParticle(pos, vel, age, def.Physics, phase)

		normAge := 0.0
		if life > 1e-9 {
			normAge = emitterClamp01(age / life)
		}
		sizeScale := EvaluateSizeOverLife(def.SizeOverLife, normAge)
		col := EvaluateColorOverLife(def.ColorOverLife, normAge)

		live = append(live, SimulatedParticle{
			Position: pos,
			Velocity: vel,
			Age:      age,
			Lifetime: life,
			NormAge:  normAge,
			Size:     baseSize * sizeScale,
			Roll:     roll,
			Color:    col,
		})
	}

	// Keep the most recently spawned particles if over maxParticles.
	if len(live) > maxP {
		sort.SliceStable(live, func(i, j int) bool {
			return live[i].Age < live[j].Age
		})
		live = live[:maxP]
	}

	return live
}

func sampleEmitterShape(shape EmitterShapeSpec, spreadDeg float64, rng *emitterRNG) ([3]float64, [3]float64) {
	axis := normalizeVec3F64(shape.Direction)
	t1, t2 := orthonormalBasis(axis)
	var pos [3]float64
	var baseDir [3]float64

	switch shape.Type {
	case EmitterShapePoint:
		pos = shape.Offset
		baseDir = axis

	case EmitterShapeCone:
		r := shape.Radius * math.Sqrt(rng.Float64())
		phi := rng.rangeF64(0, 2*math.Pi)
		local := addVec3F64(scaleVec3F64(t1, r*math.Cos(phi)), scaleVec3F64(t2, r*math.Sin(phi)))
		pos = addVec3F64(shape.Offset, local)
		baseDir = axis

	case EmitterShapeSphere:
		u := rng.rangeF64(-1, 1)
		phi := rng.rangeF64(0, 2*math.Pi)
		s := math.Sqrt(math.Max(0, 1-u*u))
		radial := [3]float64{s * math.Cos(phi), u, s * math.Sin(phi)}
		r := shape.Radius * math.Cbrt(rng.Float64())
		pos = addVec3F64(shape.Offset, scaleVec3F64(radial, r))
		if spreadDeg >= 179.9 {
			return pos, radial
		}
		baseDir = axis

	case EmitterShapeRing:
		rIn := shape.InnerRadius
		rOut := shape.Radius
		if rOut < rIn {
			rOut = rIn
		}
		// Area-uniform sampling in annulus [rIn, rOut].
		r := math.Sqrt(rIn*rIn + rng.Float64()*(rOut*rOut-rIn*rIn))
		phi := rng.rangeF64(0, 2*math.Pi)
		radial := addVec3F64(scaleVec3F64(t1, math.Cos(phi)), scaleVec3F64(t2, math.Sin(phi)))
		pos = addVec3F64(shape.Offset, scaleVec3F64(radial, r))
		// Mix axial direction with gentle tangential swirl kick.
		tang := addVec3F64(scaleVec3F64(t1, -math.Sin(phi)), scaleVec3F64(t2, math.Cos(phi)))
		baseDir = normalizeVec3F64(addVec3F64(axis, scaleVec3F64(tang, 0.55)))

	case EmitterShapeBox:
		dx := rng.rangeF64(-shape.Extents[0], shape.Extents[0])
		dy := rng.rangeF64(-shape.Extents[1], shape.Extents[1])
		dz := rng.rangeF64(-shape.Extents[2], shape.Extents[2])
		pos = [3]float64{shape.Offset[0] + dx, shape.Offset[1] + dy, shape.Offset[2] + dz}
		baseDir = axis

	default:
		pos = shape.Offset
		baseDir = axis
	}

	dir := sampleConeDirection(baseDir, spreadDeg, rng)
	return pos, dir
}

func sampleConeDirection(axis [3]float64, spreadDeg float64, rng *emitterRNG) [3]float64 {
	if spreadDeg <= 1e-6 {
		return normalizeVec3F64(axis)
	}
	maxAngle := math.Min(180, spreadDeg) * math.Pi / 180.0
	cosMax := math.Cos(maxAngle)
	cosTheta := cosMax + (1-cosMax)*rng.Float64()
	sinTheta := math.Sqrt(math.Max(0, 1-cosTheta*cosTheta))
	phi := rng.rangeF64(0, 2*math.Pi)

	u, v := orthonormalBasis(axis)
	w := normalizeVec3F64(axis)
	d := addVec3F64(
		scaleVec3F64(w, cosTheta),
		addVec3F64(scaleVec3F64(u, sinTheta*math.Cos(phi)), scaleVec3F64(v, sinTheta*math.Sin(phi))),
	)
	return normalizeVec3F64(d)
}

func integrateParticle(pos, vel [3]float64, age float64, phys EmitterPhysicsSpec, phase float64) ([3]float64, [3]float64) {
	if age <= 1e-9 {
		return pos, vel
	}
	const targetDt = 1.0 / 60.0
	steps := int(math.Ceil(age / targetDt))
	if steps < 1 {
		steps = 1
	}
	if steps > 240 {
		steps = 240
	}
	dt := age / float64(steps)
	freq := phys.TurbulenceFreq
	if freq <= 0 {
		freq = 1.0
	}

	for s := 0; s < steps; s++ {
		acc := phys.Gravity

		// Linear aerodynamic drag.
		if phys.Drag > 0 {
			acc[0] -= phys.Drag * vel[0]
			acc[1] -= phys.Drag * vel[1]
			acc[2] -= phys.Drag * vel[2]
		}

		// Divergence-free analytical trigonometric curl turbulence.
		if phys.Turbulence > 0 {
			px := pos[0]*freq + phase
			py := pos[1]*freq + phase*1.31
			pz := pos[2]*freq + phase*0.73
			cx := (math.Cos(py) - math.Sin(pz)) + 0.45*(math.Cos(2*py+0.7)-math.Sin(2*pz-0.4))
			cy := (math.Cos(pz) - math.Sin(px)) + 0.45*(math.Cos(2*pz-0.5)-math.Sin(2*px+0.9))
			cz := (math.Cos(px) - math.Sin(py)) + 0.45*(math.Cos(2*px+0.3)-math.Sin(2*py-0.8))
			acc[0] += cx * phys.Turbulence * 0.5
			acc[1] += cy * phys.Turbulence * 0.5
			acc[2] += cz * phys.Turbulence * 0.5
		}

		// Tangential vortex swirl + gentle centripetal confinement around Y axis.
		if phys.Swirl != 0 {
			r := math.Hypot(pos[0], pos[2])
			if r > 1e-4 {
				tx := -pos[2] / r
				tz := pos[0] / r
				rx := pos[0] / r
				rz := pos[2] / r
				acc[0] += tx*phys.Swirl - rx*(0.25*math.Abs(phys.Swirl))
				acc[2] += tz*phys.Swirl - rz*(0.25*math.Abs(phys.Swirl))
			}
		}

		vel[0] += acc[0] * dt
		vel[1] += acc[1] * dt
		vel[2] += acc[2] * dt
		pos[0] += vel[0] * dt
		pos[1] += vel[1] * dt
		pos[2] += vel[2] * dt
	}
	return pos, vel
}

func computeEmitterBounds(particles []SimulatedParticle, fallback [3]float64) EmitterBounds {
	if len(particles) == 0 {
		f := [3]float64{scenescatter.Round6(fallback[0]), scenescatter.Round6(fallback[1]), scenescatter.Round6(fallback[2])}
		return EmitterBounds{Min: f, Max: f}
	}
	minV := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxV := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range particles {
		r := math.Max(0, p.Size*0.5)
		for k := 0; k < 3; k++ {
			if p.Position[k]-r < minV[k] {
				minV[k] = p.Position[k] - r
			}
			if p.Position[k]+r > maxV[k] {
				maxV[k] = p.Position[k] + r
			}
		}
	}
	return EmitterBounds{
		Min: [3]float64{scenescatter.Round6(minV[0]), scenescatter.Round6(minV[1]), scenescatter.Round6(minV[2])},
		Max: [3]float64{scenescatter.Round6(maxV[0]), scenescatter.Round6(maxV[1]), scenescatter.Round6(maxV[2])},
	}
}

func computeMeshEmitterBounds(positions []math3d.Vec3) EmitterBounds {
	if len(positions) == 0 {
		return EmitterBounds{}
	}
	minV := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxV := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range positions {
		coords := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for k := 0; k < 3; k++ {
			if coords[k] < minV[k] {
				minV[k] = coords[k]
			}
			if coords[k] > maxV[k] {
				maxV[k] = coords[k]
			}
		}
	}
	return EmitterBounds{
		Min: [3]float64{scenescatter.Round6(minV[0]), scenescatter.Round6(minV[1]), scenescatter.Round6(minV[2])},
		Max: [3]float64{scenescatter.Round6(maxV[0]), scenescatter.Round6(maxV[1]), scenescatter.Round6(maxV[2])},
	}
}

func emitterClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampRGBA(c [4]float64) [4]float64 {
	return [4]float64{emitterClamp01(c[0]), emitterClamp01(c[1]), emitterClamp01(c[2]), emitterClamp01(c[3])}
}

func lenVec3F64(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func normalizeVec3F64(v [3]float64) [3]float64 {
	l := lenVec3F64(v)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func addVec3F64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func subVec3F64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func scaleVec3F64(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

func crossVec3F64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func orthonormalBasis(axis [3]float64) ([3]float64, [3]float64) {
	w := normalizeVec3F64(axis)
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := normalizeVec3F64(crossVec3F64(ref, w))
	v := normalizeVec3F64(crossVec3F64(w, u))
	return u, v
}

func toVec3F32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}
