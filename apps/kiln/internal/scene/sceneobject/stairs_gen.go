package sceneobject

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural game traversal types for BuildStairs.
const (
	StairsTypeStraight = "straight"
	StairsTypeLShaped  = "l-shaped"
	StairsTypeUShaped  = "u-shaped"
	StairsTypeSpiral   = "spiral"
	StairsTypeRamp     = "ramp"
	StairsTypeLadder   = "ladder"
)

// Supported material themes for BuildStairs.
const (
	StairsStyleStone    = "stone"
	StairsStyleWood     = "wood"
	StairsStyleMetal    = "metal"
	StairsStyleSciFi    = "scifi"
	StairsStyleConcrete = "concrete"
)

// Supported railing placements and turn directions for BuildStairs.
const (
	StairsRailingsBoth  = "both"
	StairsRailingsLeft  = "left"
	StairsRailingsRight = "right"
	StairsRailingsNone  = "none"

	StairsTurnLeft  = "left"
	StairsTurnRight = "right"
)

// What carries the steps of a staircase.
const (
	// StairsSupportFrame is a stringer along each side with a riser under each tread, or a spiral's column and struts.
	StairsSupportFrame = "frame"
	// StairsSupportSolid fills the staircase down to the ground.
	StairsSupportSolid = "solid"
	// StairsSupportNone leaves the treads floating.
	StairsSupportNone = "none"
)

// StairsSupports returns what can carry the steps of a staircase, the default first.
func StairsSupports() []string {
	return []string{StairsSupportFrame, StairsSupportSolid, StairsSupportNone}
}

// MaxStairsSteps is the most steps a staircase can be given.
const MaxStairsSteps = 128

// Default dimensions for procedural game stairs, ramps and ladders.
const (
	DefaultStairsType          = StairsTypeStraight
	DefaultStairsStyle         = StairsStyleStone
	DefaultStairsHeight        = 3.0
	DefaultStairsWidth         = 1.5
	DefaultLadderWidth         = 0.55
	DefaultStairsStepHeight    = 0.18
	DefaultLadderRungSpacing   = 0.30
	DefaultStairsStepDepth     = 0.28
	DefaultStairsRailings      = StairsRailingsBoth
	DefaultStairsRailingHeight = 1.0
	DefaultStairsTurn          = StairsTurnRight
	DefaultStairsSpiralTurns   = 1.0
	DefaultStairsSpiralRadius  = 1.5
	DefaultRampSlopeRatio      = 4.7 // ~12.0 deg accessible / character-controller slope
)

// StairsTypes returns all 6 supported traversal types in canonical order.
func StairsTypes() []string {
	return []string{
		StairsTypeStraight,
		StairsTypeLShaped,
		StairsTypeUShaped,
		StairsTypeSpiral,
		StairsTypeRamp,
		StairsTypeLadder,
	}
}

// StairsStyles returns all 5 supported material themes in canonical order.
func StairsStyles() []string {
	return []string{
		StairsStyleStone,
		StairsStyleWood,
		StairsStyleMetal,
		StairsStyleSciFi,
		StairsStyleConcrete,
	}
}

// StairsRailingModes returns all 4 supported railing modes in canonical order.
func StairsRailingModes() []string {
	return []string{
		StairsRailingsBoth,
		StairsRailingsLeft,
		StairsRailingsRight,
		StairsRailingsNone,
	}
}

// StairsSpec configures procedural game stairs, spiral staircase, ramp or ladder generation.
// Entry begins at Y = 0 and climbs to exact floor-to-floor rise Y = Height.
type StairsSpec struct {
	Type          string  `json:"type"`
	Style         string  `json:"style,omitempty"`
	Height        float64 `json:"height,omitempty"`
	Width         float64 `json:"width,omitempty"`
	StepHeight    float64 `json:"stepHeight,omitempty"`
	StepDepth     float64 `json:"stepDepth,omitempty"`
	Railings      string  `json:"railings,omitempty"`
	RailingHeight float64 `json:"railingHeight,omitempty"`
	Turn          string  `json:"turn,omitempty"`
	Turns         float64 `json:"turns,omitempty"`
	Radius        float64 `json:"radius,omitempty"`
	Length        float64 `json:"length,omitempty"`
	TiltDeg       float64 `json:"tiltDeg,omitempty"`
	BottomLanding float64 `json:"bottomLanding,omitempty"`
	TopLanding    float64 `json:"topLanding,omitempty"`

	// Steps is the exact number of steps or rungs, in place of the fewest that StepHeight allows.
	Steps int `json:"steps,omitempty"`
	// Support is one of StairsSupports.
	Support string `json:"support,omitempty"`
	// BaseColor is the #RRGGBB color of the treads and the structure, and RailColor that of the railings, in place of the style's.
	BaseColor string `json:"baseColor,omitempty"`
	RailColor string `json:"railColor,omitempty"`
}

// StairsStats summarizes a generated traversal mesh and its optional smooth collision proxy.
type StairsStats struct {
	Type               string         `json:"type"`
	Style              string         `json:"style"`
	Height             float64        `json:"height"`
	Width              float64        `json:"width"`
	StepCount          int            `json:"stepCount"`
	RiserHeight        float64        `json:"riserHeight"`
	TreadDepth         float64        `json:"treadDepth"`
	SlopeAngleDeg      float64        `json:"slopeAngleDeg"`
	Railings           string         `json:"railings"`
	RailingHeight      float64        `json:"railingHeight"`
	Turn               string         `json:"turn,omitempty"`
	Turns              float64        `json:"turns,omitempty"`
	Radius             float64        `json:"radius,omitempty"`
	Support            string         `json:"support,omitempty"`
	Length             float64        `json:"length,omitempty"`
	TiltDeg            float64        `json:"tiltDeg,omitempty"`
	BottomLanding      float64        `json:"bottomLanding,omitempty"`
	TopLanding         float64        `json:"topLanding,omitempty"`
	EntryAnchor        [3]float64     `json:"entryAnchor"`
	ExitAnchor         [3]float64     `json:"exitAnchor"`
	Vertices           int            `json:"vertices"`
	Triangles          int            `json:"triangles"`
	Materials          []string       `json:"materials"`
	Bounds             scenecore4.Box `json:"bounds"`
	HasTangents        bool           `json:"hasTangents"`
	CollisionVertices  int            `json:"collisionVertices,omitempty"`
	CollisionTriangles int            `json:"collisionTriangles,omitempty"`
}

type stairsMaterialPreset struct {
	treadColor     string
	treadRoughness float32
	treadMetallic  float32
	structColor    string
	structRough    float32
	structMetallic float32
	railColor      string
	railRoughness  float32
	railMetallic   float32
	accentColor    string
	accentRough    float32
	accentMetallic float32
	accentEmissive math3d.Vec3
}

func stairsStylePreset(style string) stairsMaterialPreset {
	switch style {
	case StairsStyleStone:
		return stairsMaterialPreset{
			treadColor:     "#969087",
			treadRoughness: 0.88,
			treadMetallic:  0.0,
			structColor:    "#7c776f",
			structRough:    0.92,
			structMetallic: 0.0,
			railColor:      "#aba59c",
			railRoughness:  0.84,
			railMetallic:   0.0,
			accentColor:    "#4a4e54",
			accentRough:    0.45,
			accentMetallic: 0.85,
		}
	case StairsStyleWood:
		return stairsMaterialPreset{
			treadColor:     "#8f6339",
			treadRoughness: 0.72,
			treadMetallic:  0.0,
			structColor:    "#634124",
			structRough:    0.78,
			structMetallic: 0.0,
			railColor:      "#7a5230",
			railRoughness:  0.64,
			railMetallic:   0.0,
			accentColor:    "#3d4147",
			accentRough:    0.42,
			accentMetallic: 0.85,
		}
	case StairsStyleMetal:
		return stairsMaterialPreset{
			treadColor:     "#59616a",
			treadRoughness: 0.42,
			treadMetallic:  0.84,
			structColor:    "#434a52",
			structRough:    0.46,
			structMetallic: 0.88,
			railColor:      "#d49d28",
			railRoughness:  0.38,
			railMetallic:   0.25,
			accentColor:    "#8a94a0",
			accentRough:    0.28,
			accentMetallic: 0.92,
		}
	case StairsStyleSciFi:
		return stairsMaterialPreset{
			treadColor:     "#3a424d",
			treadRoughness: 0.36,
			treadMetallic:  0.78,
			structColor:    "#282e37",
			structRough:    0.42,
			structMetallic: 0.85,
			railColor:      "#5a6574",
			railRoughness:  0.30,
			railMetallic:   0.88,
			accentColor:    "#2dd4bf",
			accentRough:    0.22,
			accentMetallic: 0.15,
			accentEmissive: math3d.Vec3{X: 0.15, Y: 0.95, Z: 0.85},
		}
	default: // StairsStyleConcrete
		return stairsMaterialPreset{
			treadColor:     "#a5a7a4",
			treadRoughness: 0.86,
			treadMetallic:  0.0,
			structColor:    "#8b8e8b",
			structRough:    0.90,
			structMetallic: 0.0,
			railColor:      "#4d535a",
			railRoughness:  0.40,
			railMetallic:   0.82,
			accentColor:    "#d9b026",
			accentRough:    0.55,
			accentMetallic: 0.10,
		}
	}
}

type resolvedStairsSpec struct {
	stairsType    string
	style         string
	height        float64
	width         float64
	stepHeight    float64
	stepDepth     float64
	railings      string
	railingHeight float64
	turn          string
	turns         float64
	radius        float64
	length        float64
	tiltDeg       float64
	bottomLanding float64
	topLanding    float64
	steps         int
	support       string
	preset        stairsMaterialPreset
	treadColor    math3d.Vec4
	structColor   math3d.Vec4
	railColor     math3d.Vec4
	accentColor   math3d.Vec4
	// stacked builds a flight for a stair core, stacked over the one below it: the core's walls carry its U-shaped mid-landing, so it has no posts down to the floor, and each tread stops flush with the riser above it, so no nosing hangs over the tread below and a navigation mesh walks every tread.
	Stacked bool `json:"-" yaml:"-" xml:"-"`
}

func ResolveStairsSpec(spec StairsSpec) (resolvedStairsSpec, error) {
	stType := strings.ToLower(strings.TrimSpace(spec.Type))
	if stType == "" {
		stType = DefaultStairsType
	}
	if now, ok := map[string]string{"l-turn": StairsTypeLShaped, "u-turn": StairsTypeUShaped}[stType]; ok {
		return resolvedStairsSpec{}, fmt.Errorf("scene: stairs type %s is now %s", stType, now)
	}
	validType := false
	for _, t := range StairsTypes() {
		if stType == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedStairsSpec{}, fmt.Errorf("scene: unsupported stairs type %q (want one of: %s)", spec.Type, strings.Join(StairsTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultStairsStyle
	}
	validStyle := false
	for _, s := range StairsStyles() {
		if style == s {
			validStyle = true
			break
		}
	}
	if !validStyle {
		return resolvedStairsSpec{}, fmt.Errorf("scene: unsupported stairs style %q (want one of: %s)", spec.Style, strings.Join(StairsStyles(), ", "))
	}

	height := spec.Height
	if height == 0 {
		height = DefaultStairsHeight
	}
	if !sceneprop.IsPositiveFinite(height) || height < 0.25 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: stairs height must be >= 0.25m, got %v", spec.Height)
	}

	width := spec.Width
	if width == 0 {
		if stType == StairsTypeLadder {
			width = DefaultLadderWidth
		} else {
			width = DefaultStairsWidth
		}
	}
	minWidth := 0.5
	if stType == StairsTypeLadder {
		minWidth = 0.3
	}
	if !sceneprop.IsPositiveFinite(width) || width < minWidth {
		return resolvedStairsSpec{}, fmt.Errorf("scene: stairs width must be >= %.2fm, got %v", minWidth, spec.Width)
	}

	stepHeight := spec.StepHeight
	if stepHeight == 0 {
		if stType == StairsTypeLadder {
			stepHeight = DefaultLadderRungSpacing
		} else {
			stepHeight = DefaultStairsStepHeight
		}
	}
	if !sceneprop.IsPositiveFinite(stepHeight) || stepHeight < 0.05 || stepHeight > 0.60 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: stairs step-height must be in [0.05, 0.60]m, got %v", spec.StepHeight)
	}

	stepDepth := spec.StepDepth
	if stepDepth == 0 {
		stepDepth = DefaultStairsStepDepth
	}
	if !sceneprop.IsPositiveFinite(stepDepth) || stepDepth < 0.12 || stepDepth > 1.0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: stairs step-depth must be in [0.12, 1.0]m, got %v", spec.StepDepth)
	}

	railings := strings.ToLower(strings.TrimSpace(spec.Railings))
	if railings == "" {
		railings = DefaultStairsRailings
	}
	validRailings := false
	for _, r := range StairsRailingModes() {
		if railings == r {
			validRailings = true
			break
		}
	}
	if !validRailings {
		return resolvedStairsSpec{}, fmt.Errorf("scene: unsupported railings mode %q (want one of: %s)", spec.Railings, strings.Join(StairsRailingModes(), ", "))
	}

	railingHeight := spec.RailingHeight
	if railingHeight == 0 {
		railingHeight = DefaultStairsRailingHeight
	}
	if !sceneprop.IsPositiveFinite(railingHeight) || railingHeight < 0.4 || railingHeight > 2.0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: railing-height must be in [0.4, 2.0]m, got %v", spec.RailingHeight)
	}

	turn := strings.ToLower(strings.TrimSpace(spec.Turn))
	if turn == "" {
		turn = DefaultStairsTurn
	}
	if turn != StairsTurnLeft && turn != StairsTurnRight {
		return resolvedStairsSpec{}, fmt.Errorf("scene: unsupported turn direction %q (want left or right)", spec.Turn)
	}

	turns := spec.Turns
	if turns == 0 {
		turns = DefaultStairsSpiralTurns
	}
	if !sceneprop.IsPositiveFinite(turns) || turns < 0.25 || turns > 6.0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: spiral turns must be in [0.25, 6.0], got %v", spec.Turns)
	}

	radius := spec.Radius
	if radius == 0 {
		radius = DefaultStairsSpiralRadius
	}
	if !sceneprop.IsPositiveFinite(radius) || radius < 0.6 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: spiral radius must be >= 0.6m, got %v", spec.Radius)
	}

	length := spec.Length
	if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: ramp length must be >= 0, got %v", spec.Length)
	}
	if stType == StairsTypeRamp {
		if length == 0 {
			length = height * DefaultRampSlopeRatio
		}
		if length < 0.5 {
			return resolvedStairsSpec{}, fmt.Errorf("scene: ramp length must be >= 0.5m, got %v", spec.Length)
		}
	}

	tiltDeg := spec.TiltDeg
	if math.IsNaN(tiltDeg) || math.IsInf(tiltDeg, 0) || tiltDeg < 0 || tiltDeg > 25.0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: ladder tilt must be in [0, 25] degrees, got %v", spec.TiltDeg)
	}

	bottomLanding := spec.BottomLanding
	if math.IsNaN(bottomLanding) || math.IsInf(bottomLanding, 0) || bottomLanding < 0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: bottom-landing must be >= 0, got %v", spec.BottomLanding)
	}
	topLanding := spec.TopLanding
	if math.IsNaN(topLanding) || math.IsInf(topLanding, 0) || topLanding < 0 {
		return resolvedStairsSpec{}, fmt.Errorf("scene: top-landing must be >= 0, got %v", spec.TopLanding)
	}

	steps, least := spec.Steps, fewestSteps(stType)
	if steps != 0 {
		if stType == StairsTypeRamp {
			return resolvedStairsSpec{}, fmt.Errorf("scene: a ramp has no steps")
		}
		if steps < least || steps > MaxStairsSteps {
			return resolvedStairsSpec{}, fmt.Errorf("scene: %s stairs take %d to %d steps, got %d", stType, least, MaxStairsSteps, steps)
		}
	}

	support := strings.ToLower(strings.TrimSpace(spec.Support))
	if support == "" {
		support = StairsSupportFrame
	}
	if !slices.Contains(StairsSupports(), support) {
		return resolvedStairsSpec{}, fmt.Errorf("scene: unsupported stairs support %q (want one of: %s)", spec.Support, strings.Join(StairsSupports(), ", "))
	}
	if support != StairsSupportFrame {
		if stType == StairsTypeRamp || stType == StairsTypeLadder {
			return resolvedStairsSpec{}, fmt.Errorf("scene: a %s takes no support other than %s", stType, StairsSupportFrame)
		}
		if support == StairsSupportSolid && stType == StairsTypeSpiral && turns > 1 {
			return resolvedStairsSpec{}, fmt.Errorf("scene: a solid spiral makes one turn at most, or it would fill the turn below, got %v", turns)
		}
	}

	preset := stairsStylePreset(style)
	for _, c := range []struct {
		flag, color string
		slots       []*string
	}{{"base-color", spec.BaseColor, []*string{&preset.treadColor, &preset.structColor}}, {"rail-color", spec.RailColor, []*string{&preset.railColor}}} {
		if c.color == "" {
			continue
		}
		if _, err := scenescatter.ParseCurveColor(c.color); err != nil {
			return resolvedStairsSpec{}, diag.Usagef("-%s must be #RRGGBB, got %q", c.flag, c.color)
		}
		for _, slot := range c.slots {
			*slot = c.color
		}
	}
	parseColor := func(raw string) math3d.Vec4 {
		col, err := scenescatter.ParseCurveColor(raw)
		if err != nil {
			return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
		}
		return col
	}

	return resolvedStairsSpec{
		stairsType:    stType,
		style:         style,
		height:        height,
		width:         width,
		stepHeight:    stepHeight,
		stepDepth:     stepDepth,
		railings:      railings,
		railingHeight: railingHeight,
		turn:          turn,
		turns:         turns,
		radius:        radius,
		length:        length,
		tiltDeg:       tiltDeg,
		bottomLanding: bottomLanding,
		topLanding:    topLanding,
		steps:         steps,
		support:       support,
		preset:        preset,
		treadColor:    parseColor(preset.treadColor),
		structColor:   parseColor(preset.structColor),
		railColor:     parseColor(preset.railColor),
		accentColor:   parseColor(preset.accentColor),
	}, nil
}

// fewestSteps is the least number of steps that make a staircase of a type.
func fewestSteps(stairsType string) int {
	switch stairsType {
	case StairsTypeStraight:
		return 1
	case StairsTypeSpiral:
		return 4
	default:
		return 2
	}
}

// stepCount is how many steps the staircase has: those asked for, or the fewest whose risers are within the step height.
func (n resolvedStairsSpec) stepCount() int {
	if n.steps > 0 {
		return n.steps
	}
	return max(fewestSteps(n.stairsType), int(math.Ceil(n.height/n.stepHeight-1e-9)))
}

// stairsMeshBuilder wraps bridgeMeshBuilder with sloped-prism and wedge helpers.
type stairsMeshBuilder struct {
	BridgeMeshBuilder
}

// addPrism8 emits a closed hexahedron defined by bottom quad (b0,b1,b2,b3) and
// top quad (t0,t1,t2,t3) ordered consistently around the perimeter.
func (b *stairsMeshBuilder) addPrism8(b0, b1, b2, b3, t0, t1, t2, t3 [3]float64) {
	quadNormal := func(p0, p1, p2 [3]float64) [3]float64 {
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		return scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	}
	center := [3]float64{
		(b0[0] + b1[0] + b2[0] + b3[0] + t0[0] + t1[0] + t2[0] + t3[0]) / 8.0,
		(b0[1] + b1[1] + b2[1] + b3[1] + t0[1] + t1[1] + t2[1] + t3[1]) / 8.0,
		(b0[2] + b1[2] + b2[2] + b3[2] + t0[2] + t1[2] + t2[2] + t3[2]) / 8.0,
	}
	addOutwardQuad := func(p0, p1, p2, p3 [3]float64) {
		n := quadNormal(p0, p1, p2)
		if scenescatter.CVecDot(n, n) <= 1e-12 {
			n = quadNormal(p0, p2, p3)
		}
		if scenescatter.CVecDot(n, n) <= 1e-12 {
			return
		}
		fc := [3]float64{
			(p0[0] + p1[0] + p2[0] + p3[0]) * 0.25,
			(p0[1] + p1[1] + p2[1] + p3[1]) * 0.25,
			(p0[2] + p1[2] + p2[2] + p3[2]) * 0.25,
		}
		out := [3]float64{fc[0] - center[0], fc[1] - center[1], fc[2] - center[2]}
		if scenescatter.CVecDot(n, out) < 0 {
			n = sceneprop.PVecScale(n, -1)
		}
		b.AddQuad(p0, p1, p2, p3, n)
	}

	addOutwardQuad(b0, b1, b2, b3) // bottom
	addOutwardQuad(t0, t1, t2, t3) // top
	addOutwardQuad(b0, b1, t1, t0) // side 0-1
	addOutwardQuad(b1, b2, t2, t1) // side 1-2
	addOutwardQuad(b2, b3, t3, t2) // side 2-3
	addOutwardQuad(b3, b0, t0, t3) // side 3-0
}

// addLocalBox emits an axis-aligned box in a local orthonormal frame (origin, right, up, fwd)
// spanning [r0, r1] along right, [u0, u1] along up, and [f0, f1] along fwd.
func (b *stairsMeshBuilder) AddLocalBox(origin, right, fwd [3]float64, r0, r1, y0, y1, f0, f1 float64) {
	if r1 <= r0+1e-9 || y1 <= y0+1e-9 || f1 <= f0+1e-9 {
		return
	}
	up := [3]float64{0, 1, 0}
	cr := 0.5 * (r0 + r1)
	cy := 0.5 * (y0 + y1)
	cf := 0.5 * (f0 + f1)
	center := [3]float64{
		origin[0] + cr*right[0] + cf*fwd[0],
		origin[1] + cy,
		origin[2] + cr*right[2] + cf*fwd[2],
	}
	b.AddOrientedBox(center, right, up, fwd, r1-r0, y1-y0, f1-f0)
}

// addSlopedSlab emits a closed sloped slab in a local frame (origin, right, fwd)
// spanning [r0, r1] along right, from (f0, yTop0) to (f1, yTop1) with vertical thickness thick below the top surface.
func (b *stairsMeshBuilder) addSlopedSlab(origin, right, fwd [3]float64, r0, r1, f0, yTop0, f1, yTop1, thick float64) {
	if r1 <= r0+1e-9 || f1 <= f0+1e-9 || thick <= 1e-9 {
		return
	}
	pt := func(r, y, f float64) [3]float64 {
		return [3]float64{
			origin[0] + r*right[0] + f*fwd[0],
			origin[1] + y,
			origin[2] + r*right[2] + f*fwd[2],
		}
	}
	t0 := pt(r0, yTop0, f0)
	t1 := pt(r1, yTop0, f0)
	t2 := pt(r1, yTop1, f1)
	t3 := pt(r0, yTop1, f1)

	b0 := pt(r0, yTop0-thick, f0)
	b1 := pt(r1, yTop0-thick, f0)
	b2 := pt(r1, yTop1-thick, f1)
	b3 := pt(r0, yTop1-thick, f1)

	b.addPrism8(b0, b1, b2, b3, t0, t1, t2, t3)
}

// addRampWedge emits a closed wedge sitting flush on yBase with sloped top surface
// from (f0, yTop0) to (f1, yTop1) spanning [r0, r1] along right.
func (b *stairsMeshBuilder) addRampWedge(origin, right, fwd [3]float64, r0, r1, f0, yTop0, f1, yTop1, yBase float64) {
	if r1 <= r0+1e-9 || f1 <= f0+1e-9 {
		return
	}
	pt := func(r, y, f float64) [3]float64 {
		return [3]float64{
			origin[0] + r*right[0] + f*fwd[0],
			origin[1] + y,
			origin[2] + r*right[2] + f*fwd[2],
		}
	}
	if yTop0 <= yBase+1e-6 {
		// True triangular wedge: front edge collapsed at yBase.
		p0 := pt(r0, yBase, f0)
		p1 := pt(r1, yBase, f0)
		p2 := pt(r1, yBase, f1)
		p3 := pt(r0, yBase, f1)
		t2 := pt(r1, yTop1, f1)
		t3 := pt(r0, yTop1, f1)

		// Bottom (-Y)
		b.AddQuad(p0, p1, p2, p3, [3]float64{0, -1, 0})
		// Back (+fwd)
		b.AddQuad(p3, p2, t2, t3, fwd)
		// Sloped top
		slopeDir := scenescatter.CVecNormalize([3]float64{(f1 - f0) * fwd[0], yTop1 - yBase, (f1 - f0) * fwd[2]})
		topN := scenescatter.CVecNormalize(scenescatter.SVecCross(right, slopeDir))
		if topN[1] < 0 {
			topN = sceneprop.PVecScale(topN, -1)
		}
		b.AddQuad(p0, p1, t2, t3, topN)
		// Left (-right) and right (+right) triangular sides
		b.AddTri(p0, p3, t3, sceneprop.PVecScale(right, -1))
		b.AddTri(p1, t2, p2, right)
		return
	}
	// Trapezoidal prism (starts above yBase).
	b0 := pt(r0, yBase, f0)
	b1 := pt(r1, yBase, f0)
	b2 := pt(r1, yBase, f1)
	b3 := pt(r0, yBase, f1)
	t0 := pt(r0, yTop0, f0)
	t1 := pt(r1, yTop0, f0)
	t2 := pt(r1, yTop1, f1)
	t3 := pt(r0, yTop1, f1)
	b.addPrism8(b0, b1, b2, b3, t0, t1, t2, t3)
}

// addSolidFlight emits the closed body under a flight's treads, from the ground at Y = 0 up to the underside of each tread.
func (b *stairsMeshBuilder) addSolidFlight(origin, right, fwd [3]float64, halfW float64, steps int, riserH, stepDepth, treadT float64) {
	ground := -origin[1]
	pt := func(r, y, f float64) [3]float64 {
		return [3]float64{
			origin[0] + r*right[0] + f*fwd[0],
			origin[1] + y,
			origin[2] + r*right[2] + f*fwd[2],
		}
	}
	down, up, back := [3]float64{0, -1, 0}, [3]float64{0, 1, 0}, sceneprop.PVecScale(fwd, -1)
	below := ground
	for i := range steps {
		f0, f1 := float64(i)*stepDepth, float64(i+1)*stepDepth
		top := float64(i+1)*riserH - treadT
		b.AddQuad(pt(-halfW, below, f0), pt(halfW, below, f0), pt(halfW, top, f0), pt(-halfW, top, f0), back)
		b.AddQuad(pt(-halfW, top, f0), pt(halfW, top, f0), pt(halfW, top, f1), pt(-halfW, top, f1), up)
		b.AddQuad(pt(-halfW, ground, f0), pt(halfW, ground, f0), pt(halfW, ground, f1), pt(-halfW, ground, f1), down)
		for _, side := range []float64{-1, 1} {
			r, n := side*halfW, sceneprop.PVecScale(right, side)
			corner := pt(r, ground, f1)
			b.AddTri(corner, pt(r, top, f1), pt(r, top, f0), n)
			b.AddTri(corner, pt(r, top, f0), pt(r, below, f0), n)
			if i > 0 {
				// The step below ends partway up this one's front edge.
				b.AddTri(corner, pt(r, below, f0), pt(r, ground, f0), n)
			}
		}
		below = top
	}
	end := float64(steps) * stepDepth
	b.AddQuad(pt(-halfW, ground, end), pt(halfW, ground, end), pt(halfW, below, end), pt(-halfW, below, end), fwd)
}

func stairsRailingSides(mode string) (left, right bool) {
	switch mode {
	case StairsRailingsBoth:
		return true, true
	case StairsRailingsLeft:
		return true, false
	case StairsRailingsRight:
		return false, true
	default:
		return false, false
	}
}

type stairsBuilders struct {
	tread   stairsMeshBuilder
	structB stairsMeshBuilder
	rail    stairsMeshBuilder
	accent  stairsMeshBuilder
	col     stairsMeshBuilder
}

// buildFlight emits a straight flight of steps starting at origin (bottom entry center)
// climbing along fwd with right = cross(fwd, +Y), and emits its smooth-slope collision proxy.
func buildFlight(sb *stairsBuilders, origin, fwd [3]float64, steps int, riserH, stepDepth, width float64, leftRail, rightRail bool, norm resolvedStairsSpec) {
	up := [3]float64{0, 1, 0}
	right := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd, up))
	halfW := width * 0.5
	totalRun := float64(steps) * stepDepth
	totalRise := float64(steps) * riserH

	stringerW := scenescatter.ClampFloat(width*0.055, 0.06, 0.12)
	stringerH := scenescatter.ClampFloat(riserH*1.35, 0.20, 0.34)
	treadT := scenescatter.ClampFloat(riserH*0.24, 0.035, 0.06)
	nosing := min(0.028, stepDepth*0.10)
	lip := 0.004
	if norm.Stacked {
		nosing, lip = 0, 0
	}
	riserT := 0.025
	innerHalfW := halfW - stringerW*0.5

	switch norm.support {
	case StairsSupportSolid:
		innerHalfW = halfW
		sb.structB.addSolidFlight(origin, right, fwd, halfW, steps, riserH, stepDepth, treadT)
	case StairsSupportNone:
		innerHalfW = halfW
	default:
		// Side stringers supporting the flight.
		for _, side := range []float64{-1, 1} {
			cx := side * (halfW - stringerW*0.5)
			sb.structB.addSlopedSlab(origin, right, fwd, cx-stringerW*0.5, cx+stringerW*0.5, 0, riserH*0.65, totalRun, totalRise, stringerH)
		}
	}

	// Individual treads, risers, and anti-slip nosing strips.
	for i := range steps {
		f0 := float64(i) * stepDepth
		f1 := float64(i+1) * stepDepth
		yBot := float64(i) * riserH
		yTop := float64(i+1) * riserH

		// Riser plate (closed for stone/concrete/wood, open-riser kick lip for metal/scifi).
		if norm.support != StairsSupportFrame {
			// The solid body has its own risers, and floating treads have none.
		} else if norm.style == StairsStyleMetal || norm.style == StairsStyleSciFi {
			sb.structB.AddLocalBox(origin, right, fwd, -innerHalfW, innerHalfW, yTop-treadT-0.03, yTop-treadT, f0, f0+riserT)
		} else {
			sb.structB.AddLocalBox(origin, right, fwd, -innerHalfW, innerHalfW, yBot, yTop-treadT, f0, f0+riserT)
		}

		// Tread slab with subtle front nosing overhang.
		sb.tread.AddLocalBox(origin, right, fwd, -innerHalfW, innerHalfW, yTop-treadT, yTop, f0-nosing, f1)

		// Front nosing accent strip flush with tread top.
		sb.accent.AddLocalBox(origin, right, fwd, -innerHalfW, innerHalfW, yTop-0.012, yTop+0.002, f0-nosing-lip, f0-nosing+0.028)
	}

	// Railings along left (-right) and/or right (+right) edges.
	buildFlightRailing := func(sideSign float64) {
		rx := sideSign * (halfW - stringerW*0.5)
		postR := scenescatter.ClampFloat(width*0.018, 0.022, 0.036)
		railR := scenescatter.ClampFloat(width*0.020, 0.024, 0.038)
		railH := norm.railingHeight

		pt := func(r, y, f float64) [3]float64 {
			return [3]float64{
				origin[0] + r*right[0] + f*fwd[0],
				origin[1] + y,
				origin[2] + r*right[2] + f*fwd[2],
			}
		}

		// Bottom and top newel posts.
		pBotBase := pt(rx, 0, 0.04)
		pBotTop := pt(rx, railH, 0.04)
		pTopBase := pt(rx, totalRise, totalRun-0.04)
		pTopTop := pt(rx, totalRise+railH, totalRun-0.04)

		if norm.style == StairsStyleStone || norm.style == StairsStyleConcrete || norm.style == StairsStyleWood {
			nw := postR * 2.2
			sb.rail.AddLocalBox(origin, right, fwd, rx-nw*0.5, rx+nw*0.5, 0, railH+0.04, 0.04-nw*0.5, 0.04+nw*0.5)
			sb.rail.AddLocalBox(origin, right, fwd, rx-nw*0.5, rx+nw*0.5, totalRise-riserH*0.5, totalRise+railH+0.04, totalRun-0.04-nw*0.5, totalRun-0.04+nw*0.5)
			sb.rail.AddBeamBetween(pBotTop, pTopTop, nw*1.05, nw*0.75)
		} else {
			sb.rail.AddTube(pBotBase, pBotTop, postR*1.2, 8)
			sb.rail.AddTube(pTopBase, pTopTop, postR*1.2, 8)
			sb.rail.AddTube(pBotTop, pTopTop, railR, 10)
			// Mid-rail for metal/scifi.
			sb.rail.AddTube(pt(rx, railH*0.52, 0.04), pt(rx, totalRise+railH*0.52, totalRun-0.04), railR*0.75, 8)
		}

		// Mounting flanges at newel bases.
		sb.accent.AddLocalBox(origin, right, fwd, rx-postR*1.8, rx+postR*1.8, 0, 0.025, 0.04-postR*1.8, 0.04+postR*1.8)
		sb.accent.AddLocalBox(origin, right, fwd, rx-postR*1.8, rx+postR*1.8, totalRise, totalRise+0.025, totalRun-0.04-postR*1.8, totalRun-0.04+postR*1.8)

		// Intermediate balusters spaced evenly along the flight.
		balusters := max(1, int(math.Round(totalRun/0.45))-1)
		for bi := 1; bi <= balusters; bi++ {
			t := float64(bi) / float64(balusters+1)
			f := 0.04 + t*(totalRun-0.08)
			yBase := t * totalRise
			yTop := yBase + railH
			sb.rail.AddTube(pt(rx, yBase, f), pt(rx, yTop, f), postR*0.65, 6)
		}
	}

	if leftRail {
		buildFlightRailing(-1)
	}
	if rightRail {
		buildFlightRailing(1)
	}

	// Smooth-slope collision proxy for the flight: single ramp from (0, 0) to (totalRun, totalRise).
	sb.col.addSlopedSlab(origin, right, fwd, -halfW, halfW, 0, 0, totalRun, totalRise, max(0.18, riserH))
}

// buildLandingSlab emits a horizontal landing platform with top surface at origin[1]
// spanning [r0, r1] along right and [f0, f1] along fwd, plus optional structural corner posts
// descending to Y = 0 and collision slab. In a solid staircase the platform itself reaches down to Y = 0.
func buildLandingSlab(sb *stairsBuilders, norm resolvedStairsSpec, origin, fwd [3]float64, r0, r1, f0, f1, thick float64, supportToGround bool) {
	up := [3]float64{0, 1, 0}
	right := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd, up))
	treadT := min(0.05, thick*0.3)
	if norm.support == StairsSupportSolid {
		thick = max(thick, origin[1])
	}

	// Walking top surface + structural slab underneath.
	sb.tread.AddLocalBox(origin, right, fwd, r0, r1, -treadT, 0, f0, f1)
	sb.structB.AddLocalBox(origin, right, fwd, r0, r1, -thick, -treadT, f0, f1)

	// Corner support columns down to Y = 0 when elevated.
	if supportToGround && origin[1] > thick+0.05 {
		postW := scenescatter.ClampFloat(min(r1-r0, f1-f0)*0.10, 0.10, 0.22)
		inset := postW * 0.65
		corners := [][2]float64{
			{r0 + inset, f0 + inset},
			{r1 - inset, f0 + inset},
			{r0 + inset, f1 - inset},
			{r1 - inset, f1 - inset},
		}
		for _, c := range corners {
			sb.structB.AddLocalBox(origin, right, fwd, c[0]-postW*0.5, c[0]+postW*0.5, -origin[1], -thick, c[1]-postW*0.5, c[1]+postW*0.5)
			sb.accent.AddLocalBox(origin, right, fwd, c[0]-postW*0.75, c[0]+postW*0.75, -origin[1], -origin[1]+0.03, c[1]-postW*0.75, c[1]+postW*0.75)
		}
	}

	// Smooth collision box for landing.
	sb.col.AddLocalBox(origin, right, fwd, r0, r1, -thick, 0, f0, f1)
}

// buildGuardRailSegment emits a horizontal railing segment connecting p0 to p1 at deck elevation.
func buildGuardRailSegment(sb *stairsBuilders, p0, p1 [3]float64, norm resolvedStairsSpec) {
	diff := [3]float64{p1[0] - p0[0], 0, p1[2] - p0[2]}
	length := math.Sqrt(scenescatter.CVecDot(diff, diff))
	if length < 0.08 {
		return
	}
	railH := norm.railingHeight
	railR := 0.026
	top0 := [3]float64{p0[0], p0[1] + railH, p0[2]}
	top1 := [3]float64{p1[0], p1[1] + railH, p1[2]}

	sb.rail.AddTube(top0, top1, railR, 8)
	if norm.style == StairsStyleMetal || norm.style == StairsStyleSciFi {
		sb.rail.AddTube(
			[3]float64{p0[0], p0[1] + railH*0.52, p0[2]},
			[3]float64{p1[0], p1[1] + railH*0.52, p1[2]},
			railR*0.75, 8,
		)
	}

	posts := max(2, int(math.Round(length/0.55))+1)
	for i := range posts {
		t := float64(i) / float64(posts-1)
		px := p0[0] + t*(p1[0]-p0[0])
		py := p0[1] + t*(p1[1]-p0[1])
		pz := p0[2] + t*(p1[2]-p0[2])
		sb.rail.AddTube([3]float64{px, py, pz}, [3]float64{px, py + railH, pz}, railR*0.72, 6)
	}
}

func buildStairsStraight(sb *stairsBuilders, norm resolvedStairsSpec) (stepCount int, riserH, treadDepth, slopeDeg float64, entry, exit [3]float64) {
	stepCount = norm.stepCount()
	riserH = norm.height / float64(stepCount)
	treadDepth = norm.stepDepth
	slopeDeg = math.Atan2(riserH, treadDepth) * 180.0 / math.Pi
	leftRail, rightRail := stairsRailingSides(norm.railings)
	fwd := [3]float64{0, 0, 1}
	right := [3]float64{-1, 0, 0}
	halfW := norm.width * 0.5
	landingT := 0.20

	zStart := 0.0
	entry = [3]float64{0, 0, 0}
	if norm.bottomLanding > 0 {
		buildLandingSlab(sb, norm, [3]float64{0, 0, 0}, fwd, -halfW, halfW, 0, norm.bottomLanding, landingT, false)
		zStart = norm.bottomLanding
	}

	flightOrigin := [3]float64{0, 0, zStart}
	buildFlight(sb, flightOrigin, fwd, stepCount, riserH, treadDepth, norm.width, leftRail, rightRail, norm)

	zFlightEnd := zStart + float64(stepCount)*treadDepth
	exit = [3]float64{0, norm.height, zFlightEnd}

	if norm.topLanding > 0 {
		topOrigin := [3]float64{0, norm.height, zFlightEnd}
		buildLandingSlab(sb, norm, topOrigin, fwd, -halfW, halfW, 0, norm.topLanding, landingT, true)
		railInset := scenescatter.ClampFloat(norm.width*0.03, 0.04, 0.08)
		if leftRail {
			r := -(halfW - railInset)
			p0 := [3]float64{topOrigin[0] + r*right[0], norm.height, zFlightEnd}
			p1 := [3]float64{topOrigin[0] + r*right[0], norm.height, zFlightEnd + norm.topLanding}
			buildGuardRailSegment(sb, p0, p1, norm)
		}
		if rightRail {
			r := halfW - railInset
			p0 := [3]float64{topOrigin[0] + r*right[0], norm.height, zFlightEnd}
			p1 := [3]float64{topOrigin[0] + r*right[0], norm.height, zFlightEnd + norm.topLanding}
			buildGuardRailSegment(sb, p0, p1, norm)
		}
		exit = [3]float64{0, norm.height, zFlightEnd + norm.topLanding}
	}

	return stepCount, riserH, treadDepth, slopeDeg, entry, exit
}

func buildStairsLShaped(sb *stairsBuilders, norm resolvedStairsSpec) (stepCount int, riserH, treadDepth, slopeDeg float64, entry, exit [3]float64) {
	stepCount = norm.stepCount()
	riserH = norm.height / float64(stepCount)
	treadDepth = norm.stepDepth
	slopeDeg = math.Atan2(riserH, treadDepth) * 180.0 / math.Pi
	leftRail, rightRail := stairsRailingSides(norm.railings)

	n1 := stepCount / 2
	n2 := stepCount - n1
	midY := float64(n1) * riserH
	halfW := norm.width * 0.5
	landingT := 0.22

	fwd1 := [3]float64{0, 0, 1}
	right1 := [3]float64{-1, 0, 0}

	zStart := 0.0
	entry = [3]float64{0, 0, 0}
	if norm.bottomLanding > 0 {
		buildLandingSlab(sb, norm, [3]float64{0, 0, 0}, fwd1, -halfW, halfW, 0, norm.bottomLanding, landingT, false)
		zStart = norm.bottomLanding
	}

	// Flight 1 along +Z.
	buildFlight(sb, [3]float64{0, 0, zStart}, fwd1, n1, riserH, treadDepth, norm.width, leftRail, rightRail, norm)
	zMid := zStart + float64(n1)*treadDepth

	// Square W x W mid-landing at Y = midY.
	midOrigin := [3]float64{0, midY, zMid}
	buildLandingSlab(sb, norm, midOrigin, fwd1, -halfW, halfW, 0, norm.width, landingT, true)

	// Flight 2 turns 90 deg left (+X) or right (-X) from mid-landing.
	var fwd2 [3]float64
	if norm.turn == StairsTurnRight {
		fwd2 = right1 // (-1, 0, 0)
	} else {
		fwd2 = sceneprop.PVecScale(right1, -1) // (+1, 0, 0)
	}
	right2 := scenescatter.CVecNormalize(scenescatter.SVecCross(fwd2, [3]float64{0, 1, 0}))

	f2Origin := [3]float64{
		fwd2[0] * halfW,
		midY,
		zMid + halfW,
	}
	buildFlight(sb, f2Origin, fwd2, n2, riserH, treadDepth, norm.width, leftRail, rightRail, norm)

	// Guard rails on the two closed outer edges of the mid-landing.
	if leftRail || rightRail {
		inset := scenescatter.ClampFloat(norm.width*0.03, 0.04, 0.08)
		// Far +Z edge of landing is always closed.
		buildGuardRailSegment(sb,
			[3]float64{-halfW + inset, midY, zMid + norm.width - inset},
			[3]float64{halfW - inset, midY, zMid + norm.width - inset},
			norm,
		)
		// Side edge opposite to Flight 2 exit is closed.
		closedX := -fwd2[0] * (halfW - inset)
		buildGuardRailSegment(sb,
			[3]float64{closedX, midY, zMid + inset},
			[3]float64{closedX, midY, zMid + norm.width - inset},
			norm,
		)
	}

	run2 := float64(n2) * treadDepth
	exit = [3]float64{
		f2Origin[0] + fwd2[0]*run2,
		norm.height,
		f2Origin[2] + fwd2[2]*run2,
	}

	if norm.topLanding > 0 {
		topOrigin := exit
		buildLandingSlab(sb, norm, topOrigin, fwd2, -halfW, halfW, 0, norm.topLanding, landingT, true)
		inset := scenescatter.ClampFloat(norm.width*0.03, 0.04, 0.08)
		if leftRail {
			r := -(halfW - inset)
			p0 := [3]float64{topOrigin[0] + r*right2[0], norm.height, topOrigin[2] + r*right2[2]}
			p1 := [3]float64{p0[0] + fwd2[0]*norm.topLanding, norm.height, p0[2] + fwd2[2]*norm.topLanding}
			buildGuardRailSegment(sb, p0, p1, norm)
		}
		if rightRail {
			r := halfW - inset
			p0 := [3]float64{topOrigin[0] + r*right2[0], norm.height, topOrigin[2] + r*right2[2]}
			p1 := [3]float64{p0[0] + fwd2[0]*norm.topLanding, norm.height, p0[2] + fwd2[2]*norm.topLanding}
			buildGuardRailSegment(sb, p0, p1, norm)
		}
		exit = [3]float64{
			topOrigin[0] + fwd2[0]*norm.topLanding,
			norm.height,
			topOrigin[2] + fwd2[2]*norm.topLanding,
		}
	}

	return stepCount, riserH, treadDepth, slopeDeg, entry, exit
}

func buildStairsUShaped(sb *stairsBuilders, norm resolvedStairsSpec) (stepCount int, riserH, treadDepth, slopeDeg float64, entry, exit [3]float64) {
	stepCount = norm.stepCount()
	riserH = norm.height / float64(stepCount)
	treadDepth = norm.stepDepth
	slopeDeg = math.Atan2(riserH, treadDepth) * 180.0 / math.Pi
	leftRail, rightRail := stairsRailingSides(norm.railings)

	n1 := stepCount / 2
	n2 := stepCount - n1
	midY := float64(n1) * riserH
	halfW := norm.width * 0.5
	wellGap := scenescatter.ClampFloat(norm.width*0.12, 0.12, 0.28)
	landingT := 0.22

	fwd1 := [3]float64{0, 0, 1}
	right1 := [3]float64{-1, 0, 0}

	zStart := 0.0
	entry = [3]float64{0, 0, 0}
	if norm.bottomLanding > 0 {
		buildLandingSlab(sb, norm, [3]float64{0, 0, 0}, fwd1, -halfW, halfW, 0, norm.bottomLanding, landingT, false)
		zStart = norm.bottomLanding
	}

	// Flight 1 climbs along +Z.
	buildFlight(sb, [3]float64{0, 0, zStart}, fwd1, n1, riserH, treadDepth, norm.width, leftRail, rightRail, norm)
	zMid := zStart + float64(n1)*treadDepth

	// Shift Flight 2 sideways in the turn direction by (width + wellGap).
	sideDir := right1 // right = -X
	if norm.turn == StairsTurnLeft {
		sideDir = sceneprop.PVecScale(right1, -1) // left = +X
	}
	shiftX := sideDir[0] * (norm.width + wellGap)

	// 180-degree mid-landing spanning both flights plus stairwell gap.
	var rMin, rMax float64
	if norm.turn == StairsTurnRight {
		// right1 is -X, so Flight 2 is at +shift along right1 (positive r).
		rMin = -halfW
		rMax = halfW + norm.width + wellGap
	} else {
		// Flight 2 is at negative r.
		rMin = -halfW - norm.width - wellGap
		rMax = halfW
	}
	midOrigin := [3]float64{0, midY, zMid}
	buildLandingSlab(sb, norm, midOrigin, fwd1, rMin, rMax, 0, norm.width, landingT, !norm.Stacked)

	// Guard rails around the outer perimeter of the 180-degree mid-landing.
	if leftRail || rightRail {
		inset := scenescatter.ClampFloat(norm.width*0.03, 0.04, 0.08)
		xMin := min(-rMax, -rMin) + inset
		xMax := max(-rMax, -rMin) - inset
		zBack := zMid + norm.width - inset
		// Back edge (+Z).
		buildGuardRailSegment(sb, [3]float64{xMin, midY, zBack}, [3]float64{xMax, midY, zBack}, norm)
		// Left and right outer edges of landing.
		buildGuardRailSegment(sb, [3]float64{xMin, midY, zMid + inset}, [3]float64{xMin, midY, zBack}, norm)
		buildGuardRailSegment(sb, [3]float64{xMax, midY, zMid + inset}, [3]float64{xMax, midY, zBack}, norm)
	}

	// Flight 2 climbs back along -Z.
	fwd2 := [3]float64{0, 0, -1}
	right2 := [3]float64{1, 0, 0}
	f2Origin := [3]float64{shiftX, midY, zMid}
	buildFlight(sb, f2Origin, fwd2, n2, riserH, treadDepth, norm.width, leftRail, rightRail, norm)

	run2 := float64(n2) * treadDepth
	exit = [3]float64{shiftX, norm.height, zMid - run2}

	if norm.topLanding > 0 {
		topOrigin := exit
		buildLandingSlab(sb, norm, topOrigin, fwd2, -halfW, halfW, 0, norm.topLanding, landingT, true)
		inset := scenescatter.ClampFloat(norm.width*0.03, 0.04, 0.08)
		if leftRail {
			r := -(halfW - inset)
			p0 := [3]float64{topOrigin[0] + r*right2[0], norm.height, topOrigin[2]}
			p1 := [3]float64{p0[0], norm.height, p0[2] - norm.topLanding}
			buildGuardRailSegment(sb, p0, p1, norm)
		}
		if rightRail {
			r := halfW - inset
			p0 := [3]float64{topOrigin[0] + r*right2[0], norm.height, topOrigin[2]}
			p1 := [3]float64{p0[0], norm.height, p0[2] - norm.topLanding}
			buildGuardRailSegment(sb, p0, p1, norm)
		}
		exit = [3]float64{shiftX, norm.height, zMid - run2 - norm.topLanding}
	}

	return stepCount, riserH, treadDepth, slopeDeg, entry, exit
}

func buildStairsSpiral(sb *stairsBuilders, norm resolvedStairsSpec) (stepCount int, riserH, treadDepth, slopeDeg float64, entry, exit [3]float64) {
	stepCount = norm.stepCount()
	riserH = norm.height / float64(stepCount)

	rOuter := norm.radius
	newelR := scenescatter.ClampFloat(rOuter*0.16, 0.10, 0.28)
	rInner := newelR * 0.90
	rWalk := newelR + 0.60*(rOuter-newelR)
	rMid := 0.5 * (newelR + rOuter)

	totalAngle := norm.turns * 2.0 * math.Pi
	dirSign := -1.0 // right-hand (clockwise from above)
	if norm.turn == StairsTurnLeft {
		dirSign = 1.0 // left-hand (counter-clockwise from above)
	}
	stepAngle := totalAngle / float64(stepCount)
	treadDepth = rWalk * stepAngle
	slopeDeg = math.Atan2(riserH, treadDepth) * 180.0 / math.Pi

	treadT := scenescatter.ClampFloat(riserH*0.26, 0.04, 0.07)
	overlapAngle := min(stepAngle*0.14, 0.05)

	// Central newel column with base collar and top finial cap.
	colTop := norm.height + norm.railingHeight*0.85
	sb.structB.AddCylinder(0, 0, 0, colTop, newelR, 16)
	sb.accent.AddCylinder(0, 0, 0, 0.06, newelR*1.32, 16)
	sb.accent.AddCylinder(0, 0, colTop, colTop+0.06, newelR*1.22, 16)

	polarPt := func(r, y, theta float64) [3]float64 {
		return [3]float64{r * math.Cos(theta), y, -r * math.Sin(theta)}
	}

	// Radial wedge treads with central sleeve collars and front nosing lips.
	for i := range stepCount {
		a0 := dirSign * (float64(i)*stepAngle - overlapAngle)
		a1 := dirSign * (float64(i+1) * stepAngle)
		yTop := float64(i+1) * riserH
		yBot := yTop - treadT

		// Central hub sleeve around newel column.
		if norm.support != StairsSupportSolid {
			sb.structB.AddCylinder(0, 0, yBot-0.02, yTop+0.01, newelR*1.12, 12)
		}

		// Wedge tread prism from rInner to rOuter.
		b0 := polarPt(rInner, yBot, a0)
		b1 := polarPt(rOuter, yBot, a0)
		b2 := polarPt(rOuter, yBot, a1)
		b3 := polarPt(rInner, yBot, a1)

		t0 := polarPt(rInner, yTop, a0)
		t1 := polarPt(rOuter, yTop, a0)
		t2 := polarPt(rOuter, yTop, a1)
		t3 := polarPt(rInner, yTop, a1)
		sb.tread.addPrism8(b0, b1, b2, b3, t0, t1, t2, t3)
		if norm.support == StairsSupportSolid {
			sb.structB.addPrism8(polarPt(rInner, 0, a0), polarPt(rOuter, 0, a0), polarPt(rOuter, 0, a1), polarPt(rInner, 0, a1), b0, b1, b2, b3)
		}

		// Subtle leading-edge accent strip.
		nosingEnd := a0 + dirSign*min(stepAngle*0.15, 0.04)
		sb.accent.addPrism8(
			polarPt(newelR*1.12, yTop-0.012, a0),
			polarPt(rOuter, yTop-0.012, a0),
			polarPt(rOuter, yTop-0.012, nosingEnd),
			polarPt(newelR*1.12, yTop-0.012, nosingEnd),
			polarPt(newelR*1.12, yTop+0.002, a0),
			polarPt(rOuter, yTop+0.002, a0),
			polarPt(rOuter, yTop+0.002, nosingEnd),
			polarPt(newelR*1.12, yTop+0.002, nosingEnd),
		)

		// Support strut under outer tread edge to previous tread for structural solidity.
		if i > 0 && norm.support == StairsSupportFrame {
			prevY := float64(i) * riserH
			pPrev := polarPt(rOuter-0.06, prevY, dirSign*float64(i)*stepAngle)
			pCurr := polarPt(rOuter-0.06, yBot, dirSign*float64(i)*stepAngle)
			sb.structB.AddTube(pPrev, pCurr, 0.018, 6)
		}
	}

	// Helical outer handrail and vertical balusters.
	if norm.railings != StairsRailingsNone {
		rRail := rOuter - 0.05
		railH := norm.railingHeight
		railR := 0.024
		postR := 0.016

		// Vertical balusters on each tread.
		for i := range stepCount {
			aMid := dirSign * (float64(i) + 0.5) * stepAngle
			yTread := float64(i+1) * riserH
			sb.rail.AddTube(polarPt(rRail, yTread, aMid), polarPt(rRail, yTread+railH, aMid), postR, 6)
			sb.accent.AddCylinder(rRail*math.Cos(aMid), -rRail*math.Sin(aMid), yTread, yTread+0.02, postR*1.6, 8)
		}
		// Start & end newel posts.
		endAngle := dirSign * totalAngle
		sb.rail.AddTube(polarPt(rRail, 0, 0), polarPt(rRail, railH, 0), postR*1.35, 8)
		sb.rail.AddTube(polarPt(rRail, norm.height, endAngle), polarPt(rRail, norm.height+railH, endAngle), postR*1.35, 8)

		// Smooth helical handrail (and mid-rail for metal/scifi).
		helixSegs := max(stepCount*2, 24)
		for si := range helixSegs {
			t0 := float64(si) / float64(helixSegs)
			t1 := float64(si+1) / float64(helixSegs)
			a0 := dirSign * t0 * totalAngle
			a1 := dirSign * t1 * totalAngle
			y0 := t0*norm.height + railH
			y1 := t1*norm.height + railH
			sb.rail.AddTube(polarPt(rRail, y0, a0), polarPt(rRail, y1, a1), railR, 8)
			if norm.style == StairsStyleMetal || norm.style == StairsStyleSciFi {
				sb.rail.AddTube(
					polarPt(rRail, t0*norm.height+railH*0.52, a0),
					polarPt(rRail, t1*norm.height+railH*0.52, a1),
					railR*0.72, 6,
				)
			}
		}
	}

	// Smooth helical collision proxy: central column + continuous helical ramp ribbon (no steps).
	sb.col.AddCylinder(0, 0, 0, norm.height, newelR, 12)
	colSegs := max(stepCount, 16)
	colThick := max(0.14, riserH)
	for si := range colSegs {
		t0 := float64(si) / float64(colSegs)
		t1 := float64(si+1) / float64(colSegs)
		a0 := dirSign * t0 * totalAngle
		a1 := dirSign * t1 * totalAngle
		y0 := t0 * norm.height
		y1 := t1 * norm.height
		sb.col.addPrism8(
			polarPt(rInner, max(0, y0-colThick), a0),
			polarPt(rOuter, max(0, y0-colThick), a0),
			polarPt(rOuter, max(0, y1-colThick), a1),
			polarPt(rInner, max(0, y1-colThick), a1),
			polarPt(rInner, y0, a0),
			polarPt(rOuter, y0, a0),
			polarPt(rOuter, y1, a1),
			polarPt(rInner, y1, a1),
		)
	}

	entry = polarPt(rMid, 0, 0)
	exit = polarPt(rMid, norm.height, dirSign*totalAngle)
	return stepCount, riserH, treadDepth, slopeDeg, entry, exit
}

func buildStairsRamp(sb *stairsBuilders, norm resolvedStairsSpec) (stepCount int, riserH, treadDepth, slopeDeg float64, entry, exit [3]float64) {
	fwd := [3]float64{0, 0, 1}
	right := [3]float64{-1, 0, 0}
	halfW := norm.width * 0.5
	landingT := 0.20
	leftRail, rightRail := stairsRailingSides(norm.railings)

	zStart := 0.0
	entry = [3]float64{0, 0, 0}
	if norm.bottomLanding > 0 {
		buildLandingSlab(sb, norm, [3]float64{0, 0, 0}, fwd, -halfW, halfW, 0, norm.bottomLanding, landingT, false)
		zStart = norm.bottomLanding
	}

	origin := [3]float64{0, 0, zStart}
	curbW := scenescatter.ClampFloat(norm.width*0.055, 0.06, 0.12)
	curbH := 0.10
	innerHalfW := halfW - curbW
	deckT := 0.12

	// Main sloped ramp deck & substructure.
	if norm.style == StairsStyleStone || norm.style == StairsStyleConcrete {
		// Solid masonry / concrete ramp wedge resting flush on Y = 0.
		sb.structB.addRampWedge(origin, right, fwd, -halfW, halfW, 0, 0, norm.length, norm.height-0.04, 0)
		sb.tread.addSlopedSlab(origin, right, fwd, -innerHalfW, innerHalfW, 0, 0, norm.length, norm.height, 0.05)
	} else {
		// Structural slab with support bents for wood / metal / scifi.
		sb.tread.addSlopedSlab(origin, right, fwd, -innerHalfW, innerHalfW, 0, 0, norm.length, norm.height, 0.05)
		sb.structB.addSlopedSlab(origin, right, fwd, -halfW, halfW, 0, -0.05, norm.length, norm.height-0.05, deckT)
		bays := max(1, int(math.Round(norm.length/3.0)))
		postW := scenescatter.ClampFloat(norm.width*0.07, 0.10, 0.18)
		for bi := 1; bi <= bays; bi++ {
			t := float64(bi) / float64(bays)
			fz := t * norm.length
			yTop := t*norm.height - 0.05 - deckT
			if yTop <= 0.08 {
				continue
			}
			for _, side := range []float64{-1, 1} {
				rx := side * (halfW - postW*0.7)
				sb.structB.AddLocalBox(origin, right, fwd, rx-postW*0.5, rx+postW*0.5, 0, yTop, fz-postW*0.5, fz+postW*0.5)
				sb.accent.AddLocalBox(origin, right, fwd, rx-postW*0.75, rx+postW*0.75, 0, 0.03, fz-postW*0.75, fz+postW*0.75)
			}
		}
	}

	// Side curbs along both left and right edges.
	for _, side := range []float64{-1, 1} {
		r0 := side*(halfW-curbW) - curbW*0.5
		if side > 0 {
			r0 = halfW - curbW
		} else {
			r0 = -halfW
		}
		r1 := r0 + curbW
		sb.structB.addSlopedSlab(origin, right, fwd, r0, r1, 0, curbH, norm.length, norm.height+curbH, curbH+0.06)
	}

	// Anti-slip transverse traction ribs along the walking surface.
	slopeLen := math.Hypot(norm.length, norm.height)
	ribCount := max(3, int(math.Round(slopeLen/0.35)))
	ribDepth := min(0.035, norm.length/float64(ribCount)*0.22)
	for i := 1; i < ribCount; i++ {
		t := float64(i) / float64(ribCount)
		f0 := t*norm.length - ribDepth*0.5
		f1 := t*norm.length + ribDepth*0.5
		y0 := (f0 / norm.length) * norm.height
		y1 := (f1 / norm.length) * norm.height
		sb.accent.addSlopedSlab(origin, right, fwd, -innerHalfW+0.02, innerHalfW-0.02, f0, y0+0.012, f1, y1+0.012, 0.016)
	}

	// Optional railings mounted on the side curbs.
	buildRampRailing := func(sideSign float64) {
		rx := sideSign * (halfW - curbW*0.5)
		railH := norm.railingHeight
		railR := 0.025
		postR := 0.020
		pt := func(r, y, f float64) [3]float64 {
			return [3]float64{
				origin[0] + r*right[0] + f*fwd[0],
				origin[1] + y,
				origin[2] + r*right[2] + f*fwd[2],
			}
		}
		sb.rail.AddTube(pt(rx, railH, 0.06), pt(rx, norm.height+railH, norm.length-0.06), railR, 8)
		sb.rail.AddTube(pt(rx, railH*0.52, 0.06), pt(rx, norm.height+railH*0.52, norm.length-0.06), railR*0.75, 6)
		posts := max(2, int(math.Round(norm.length/1.2))+1)
		for pi := range posts {
			t := float64(pi) / float64(posts-1)
			f := 0.06 + t*(norm.length-0.12)
			yBase := (f/norm.length)*norm.height + curbH*0.8
			yTop := (f/norm.length)*norm.height + railH
			sb.rail.AddTube(pt(rx, yBase, f), pt(rx, yTop, f), postR, 6)
		}
	}
	if leftRail {
		buildRampRailing(-1)
	}
	if rightRail {
		buildRampRailing(1)
	}

	// Smooth collision proxy for ramp (no anti-slip ribs, no railings).
	sb.col.addRampWedge(origin, right, fwd, -halfW, halfW, 0, 0, norm.length, norm.height, 0)

	zEnd := zStart + norm.length
	exit = [3]float64{0, norm.height, zEnd}
	if norm.topLanding > 0 {
		topOrigin := [3]float64{0, norm.height, zEnd}
		buildLandingSlab(sb, norm, topOrigin, fwd, -halfW, halfW, 0, norm.topLanding, landingT, true)
		exit = [3]float64{0, norm.height, zEnd + norm.topLanding}
	}

	slopeDeg = math.Atan2(norm.height, norm.length) * 180.0 / math.Pi
	return 0, 0, norm.length, slopeDeg, entry, exit
}

func buildStairsLadder(sb *stairsBuilders, norm resolvedStairsSpec) (stepCount int, riserH, treadDepth, slopeDeg float64, entry, exit [3]float64) {
	tiltRad := norm.tiltDeg * math.Pi / 180.0
	dxRun := norm.height * math.Tan(tiltRad)
	slopeDeg = 90.0 - norm.tiltDeg

	stepCount = norm.stepCount()
	riserH = norm.height / float64(stepCount)

	halfW := norm.width * 0.5
	railR := scenescatter.ClampFloat(norm.width*0.045, 0.020, 0.036)
	rungR := scenescatter.ClampFloat(railR*0.68, 0.014, 0.024)
	railX := halfW - railR
	standoffDepth := 0.18

	// Climbable direction vector along ladder rails.
	railTopZ := dxRun
	railExtH := 0.35
	railExtZ := railExtH * math.Tan(tiltRad)
	if norm.railings == StairsRailingsNone {
		railExtH = 0
		railExtZ = 0
	}

	// Side rails with bottom anchor footplates and optional top grab extensions.
	for _, side := range []float64{-1, 1} {
		cx := side * railX
		pBot := [3]float64{cx, 0, 0}
		pTop := [3]float64{cx, norm.height + railExtH, railTopZ + railExtZ}
		sb.structB.AddTube(pBot, pTop, railR, 10)
		// Bottom anchor footplate flush on Y = 0.
		sb.accent.AddBox(cx-railR*1.9, cx+railR*1.9, 0, 0.025, -railR*1.9, railR*1.9)
		// Top grab-rail return bracket toward wall when grab extension is present.
		if railExtH > 0 {
			pReturn := [3]float64{cx, norm.height + railExtH, railTopZ + railExtZ - standoffDepth}
			sb.structB.AddTube(pTop, pReturn, railR*0.85, 8)
		}
	}

	// Cylindrical rungs evenly distributed from base to top.
	for i := range stepCount {
		y := (float64(i) + 0.5) * riserH
		z := y * math.Tan(tiltRad)
		sb.tread.AddTube([3]float64{-railX, y, z}, [3]float64{railX, y, z}, rungR, 10)
	}

	// Wall standoff brackets + wall mounting flange plates along -Z.
	bracketCount := max(2, int(math.Round(norm.height/1.2))+1)
	for bi := range bracketCount {
		t := float64(bi) / float64(bracketCount-1)
		y := 0.25 + t*(norm.height-0.45)
		if norm.height < 0.7 {
			y = (0.2 + 0.6*t) * norm.height
		}
		z := y * math.Tan(tiltRad)
		for _, side := range []float64{-1, 1} {
			cx := side * railX
			sb.accent.AddTube([3]float64{cx, y, z}, [3]float64{cx, y, z - standoffDepth}, rungR*0.85, 8)
			sb.accent.AddBox(cx-railR*1.6, cx+railR*1.6, y-railR*1.6, y+railR*1.6, z-standoffDepth-0.018, z-standoffDepth)
		}
	}

	// Smooth collision proxy: clean oriented slab aligned with the ladder plane.
	ladderLen := math.Hypot(norm.height, dxRun)
	upDir := scenescatter.CVecNormalize([3]float64{0, norm.height, dxRun})
	fwdDir := scenescatter.CVecNormalize(scenescatter.SVecCross([3]float64{1, 0, 0}, upDir))
	mid := [3]float64{0, norm.height * 0.5, dxRun * 0.5}
	sb.col.AddOrientedBox(mid, [3]float64{1, 0, 0}, upDir, fwdDir, norm.width, ladderLen, 0.10)

	entry = [3]float64{0, 0, 0}
	exit = [3]float64{0, norm.height, dxRun}
	return stepCount, riserH, rungR * 2.0, slopeDeg, entry, exit
}

func buildCollisionScene(col *stairsMeshBuilder, nodeName string) (*sceneclothedit1.Scene, int, int, error) {
	if len(col.Pos) == 0 || len(col.Idx) == 0 {
		return nil, 0, 0, fmt.Errorf("scene: stairs collision proxy produced no geometry")
	}
	mesh := sceneuvupright.Mesh(render3d.Mesh{
		Positions: col.Pos,
		Normals:   col.Nrm,
		UVs:       col.Uv,
		Indices:   col.Idx,
	})
	if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
		return nil, 0, 0, fmt.Errorf("scene: stairs collision tangents: %w", err)
	}
	mat := scenemodel.Material{
		Name:      "collision",
		BaseColor: math3d.Vec4{X: 0.25, Y: 0.85, Z: 0.35, W: 1},
		Roughness: 0.9,
		Metallic:  0.0,
	}
	parts := []scenemodel.Part{{
		Mesh:       mesh,
		MeshID:     1,
		MaterialID: 1,
		Material:   mat,
	}}
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, 0, 0, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    1,
		Materials: 1,
	}
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: "collision"},
	}
	return sc, len(mesh.Positions), len(mesh.Indices) / 3, nil
}

// BuildStairs generates a deterministic procedural game traversal mesh (straight, l-shaped,
// u-shaped, spiral staircase, ramp, or ladder) along with a simplified smooth-slope
// character-controller collision proxy mesh.
// Output meshes have world-scale UVs (1 UV = 1m), unit normals, glTF tangents, and
// named PBR material slots ("tread", "structure", "railing", "accent").
func BuildStairs(spec StairsSpec) (visual *sceneclothedit1.Scene, collision *sceneclothedit1.Scene, stats StairsStats, err error) {
	norm, err := ResolveStairsSpec(spec)
	if err != nil {
		return nil, nil, StairsStats{}, err
	}
	return BuildStairsResolved(norm)
}

func BuildStairsResolved(norm resolvedStairsSpec) (visual *sceneclothedit1.Scene, collision *sceneclothedit1.Scene, stats StairsStats, err error) {
	var sb stairsBuilders
	var (
		stepCount  int
		riserH     float64
		treadDepth float64
		slopeDeg   float64
		entry      [3]float64
		exit       [3]float64
	)

	switch norm.stairsType {
	case StairsTypeStraight:
		stepCount, riserH, treadDepth, slopeDeg, entry, exit = buildStairsStraight(&sb, norm)
	case StairsTypeLShaped:
		stepCount, riserH, treadDepth, slopeDeg, entry, exit = buildStairsLShaped(&sb, norm)
	case StairsTypeUShaped:
		stepCount, riserH, treadDepth, slopeDeg, entry, exit = buildStairsUShaped(&sb, norm)
	case StairsTypeSpiral:
		stepCount, riserH, treadDepth, slopeDeg, entry, exit = buildStairsSpiral(&sb, norm)
	case StairsTypeRamp:
		stepCount, riserH, treadDepth, slopeDeg, entry, exit = buildStairsRamp(&sb, norm)
	case StairsTypeLadder:
		stepCount, riserH, treadDepth, slopeDeg, entry, exit = buildStairsLadder(&sb, norm)
	}

	type slotSpec struct {
		name      string
		builder   *stairsMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []slotSpec{
		{name: "tread", builder: &sb.tread, color: norm.treadColor, roughness: norm.preset.treadRoughness, metallic: norm.preset.treadMetallic},
		{name: "structure", builder: &sb.structB, color: norm.structColor, roughness: norm.preset.structRough, metallic: norm.preset.structMetallic},
		{name: "railing", builder: &sb.rail, color: norm.railColor, roughness: norm.preset.railRoughness, metallic: norm.preset.railMetallic},
		{name: "accent", builder: &sb.accent, color: norm.accentColor, roughness: norm.preset.accentRough, metallic: norm.preset.accentMetallic, emissive: norm.preset.accentEmissive},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, nil, StairsStats{}, fmt.Errorf("scene: stairs %s %s tangents: %w", norm.stairsType, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, nil, StairsStats{}, fmt.Errorf("scene: stairs type %q produced no geometry", norm.stairsType)
	}

	nodeName := "stairs_" + strings.ReplaceAll(norm.stairsType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, nil, StairsStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	visual = &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	colScene, colVerts, colTris, err := buildCollisionScene(&sb.col, nodeName+"_collision")
	if err != nil {
		return nil, nil, StairsStats{}, err
	}

	stats = StairsStats{
		Type:               norm.stairsType,
		Style:              norm.style,
		Height:             norm.height,
		Width:              norm.width,
		StepCount:          stepCount,
		RiserHeight:        riserH,
		TreadDepth:         treadDepth,
		SlopeAngleDeg:      slopeDeg,
		Railings:           norm.railings,
		RailingHeight:      norm.railingHeight,
		BottomLanding:      norm.bottomLanding,
		TopLanding:         norm.topLanding,
		EntryAnchor:        entry,
		ExitAnchor:         exit,
		Vertices:           totalVerts,
		Triangles:          totalTris,
		Materials:          usedMats,
		Bounds:             bounds,
		HasTangents:        hasTangents,
		CollisionVertices:  colVerts,
		CollisionTriangles: colTris,
	}
	if norm.support != StairsSupportFrame {
		stats.Support = norm.support
	}
	switch norm.stairsType {
	case StairsTypeLShaped, StairsTypeUShaped:
		stats.Turn = norm.turn
	case StairsTypeSpiral:
		stats.Turn = norm.turn
		stats.Turns = norm.turns
		stats.Radius = norm.radius
	case StairsTypeRamp:
		stats.Length = norm.length
	case StairsTypeLadder:
		stats.TiltDeg = norm.tiltDeg
	}

	return visual, colScene, stats, nil
}
