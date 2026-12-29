package scenesculptgrid

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural classroom, lecture hall, and campus interior prop presets for BuildSchool.
const (
	SchoolTypeStudentDesk       = "student-desk"
	SchoolTypeChalkboard        = "chalkboard"
	SchoolTypeTeacherLectern    = "teacher-lectern"
	SchoolTypeLockerRow         = "locker-row"
	SchoolTypeScienceBench      = "science-bench"
	SchoolTypeBookshelfUnit     = "bookshelf-unit"
	SchoolTypeCampusBench       = "campus-bench"
	SchoolTypeClassroomInterior = "classroom-interior"
)

// Supported visual styles for procedural school and campus assets.
const (
	SchoolStyleJapaneseHighschool = "japanese-highschool"
	SchoolStyleClassicIvy         = "classic-ivy"
	SchoolStyleModernCampus       = "modern-campus"
	SchoolStyleAbandonedSchool    = "abandoned-school"
)

// Defaults for procedural school prop generation.
const (
	DefaultSchoolType  = SchoolTypeStudentDesk
	DefaultSchoolStyle = SchoolStyleJapaneseHighschool
	DefaultSchoolSeed  = int64(1)
)

// SchoolTypes returns all 8 supported school presets in canonical order.
func SchoolTypes() []string {
	return []string{
		SchoolTypeStudentDesk,
		SchoolTypeChalkboard,
		SchoolTypeTeacherLectern,
		SchoolTypeLockerRow,
		SchoolTypeScienceBench,
		SchoolTypeBookshelfUnit,
		SchoolTypeCampusBench,
		SchoolTypeClassroomInterior,
	}
}

// SchoolStyles returns all 4 supported school visual styles in canonical order.
func SchoolStyles() []string {
	return []string{
		SchoolStyleJapaneseHighschool,
		SchoolStyleClassicIvy,
		SchoolStyleModernCampus,
		SchoolStyleAbandonedSchool,
	}
}

// SchoolOptions configures procedural classroom, lecture hall, and campus prop generation.
// Generated assets rest flush on y = 0 with deterministic geometry, UVs, outward unit
// normals, tangents, and distinct PBR materials.
type SchoolOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SchoolReport summarizes a generated procedural school asset.
type SchoolReport struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type schlDefaults struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

func schlDefaultDims(preset string) (schlDefaults, bool) {
	switch preset {
	case SchoolTypeStudentDesk:
		return schlDefaults{Width: 0.72, Depth: 1.05, Height: 0.78}, true
	case SchoolTypeChalkboard:
		return schlDefaults{Width: 3.60, Depth: 0.34, Height: 2.05}, true
	case SchoolTypeTeacherLectern:
		return schlDefaults{Width: 1.80, Depth: 1.35, Height: 1.36}, true
	case SchoolTypeLockerRow:
		return schlDefaults{Width: 2.10, Depth: 0.56, Height: 1.95}, true
	case SchoolTypeScienceBench:
		return schlDefaults{Width: 2.40, Depth: 1.35, Height: 1.32}, true
	case SchoolTypeBookshelfUnit:
		return schlDefaults{Width: 1.90, Depth: 0.44, Height: 1.38}, true
	case SchoolTypeCampusBench:
		return schlDefaults{Width: 2.85, Depth: 1.05, Height: 2.15}, true
	case SchoolTypeClassroomInterior:
		return schlDefaults{Width: 7.40, Depth: 6.80, Height: 3.20}, true
	default:
		return schlDefaults{}, false
	}
}

type schlStylePalette struct {
	plywoodOak      math3d.Vec4
	tubularSteel    math3d.Vec4
	chalkboardSlate math3d.Vec4
	labResin        math3d.Vec4
	brushedAlum     math3d.Vec4
	brassHardware   math3d.Vec4
	textbookRed     math3d.Vec4
	textbookBlue    math3d.Vec4
	textbookOchre   math3d.Vec4
	labGlass        math3d.Vec4
	clockLampBase   math3d.Vec4
	clockLampEmit   math3d.Vec3
	skyZenith       string
	skyHorizon      string
	skyGround       string
	ambientHex      string
	fogHex          string
	keyHex          string
	rimHex          string
	pointHex        string
	ambInt          float32
	iblInt          float32
	keyInt          float32
	rimInt          float32
	pointInt        float32
	fogDensity      float32
	exposure        float32
}

func schlResolveStyle(style string) (string, schlStylePalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultSchoolStyle
	}
	switch s {
	case SchoolStyleJapaneseHighschool:
		return s, schlStylePalette{
			plywoodOak:      math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.42, W: 1.0},
			tubularSteel:    math3d.Vec4{X: 0.42, Y: 0.46, Z: 0.45, W: 1.0},
			chalkboardSlate: math3d.Vec4{X: 0.11, Y: 0.28, Z: 0.20, W: 1.0},
			labResin:        math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
			brushedAlum:     math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
			brassHardware:   math3d.Vec4{X: 0.82, Y: 0.66, Z: 0.28, W: 1.0},
			textbookRed:     math3d.Vec4{X: 0.74, Y: 0.22, Z: 0.20, W: 1.0},
			textbookBlue:    math3d.Vec4{X: 0.20, Y: 0.36, Z: 0.62, W: 1.0},
			textbookOchre:   math3d.Vec4{X: 0.90, Y: 0.84, Z: 0.68, W: 1.0},
			labGlass:        math3d.Vec4{X: 0.78, Y: 0.92, Z: 0.96, W: 0.44},
			clockLampBase:   math3d.Vec4{X: 1.00, Y: 0.96, Z: 0.86, W: 1.0},
			clockLampEmit:   math3d.Vec3{X: 2.60, Y: 2.25, Z: 1.65},
			skyZenith:       "#5488c4",
			skyHorizon:      "#f2c896",
			skyGround:       "#6c5b49",
			ambientHex:      "#d9ccb8",
			fogHex:          "#e8d4b8",
			keyHex:          "#ffdfad",
			rimHex:          "#9ec4f0",
			pointHex:        "#ffe8b8",
			ambInt:          0.52,
			iblInt:          0.56,
			keyInt:          2.40,
			rimInt:          0.75,
			pointInt:        2.20,
			fogDensity:      0.006,
			exposure:        1.04,
		}, nil
	case SchoolStyleClassicIvy:
		return s, schlStylePalette{
			plywoodOak:      math3d.Vec4{X: 0.36, Y: 0.22, Z: 0.13, W: 1.0},
			tubularSteel:    math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.18, W: 1.0},
			chalkboardSlate: math3d.Vec4{X: 0.10, Y: 0.14, Z: 0.12, W: 1.0},
			labResin:        math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
			brushedAlum:     math3d.Vec4{X: 0.68, Y: 0.66, Z: 0.60, W: 1.0},
			brassHardware:   math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.26, W: 1.0},
			textbookRed:     math3d.Vec4{X: 0.52, Y: 0.11, Z: 0.14, W: 1.0},
			textbookBlue:    math3d.Vec4{X: 0.12, Y: 0.20, Z: 0.38, W: 1.0},
			textbookOchre:   math3d.Vec4{X: 0.82, Y: 0.74, Z: 0.54, W: 1.0},
			labGlass:        math3d.Vec4{X: 0.82, Y: 0.90, Z: 0.86, W: 0.42},
			clockLampBase:   math3d.Vec4{X: 1.00, Y: 0.90, Z: 0.72, W: 1.0},
			clockLampEmit:   math3d.Vec3{X: 2.80, Y: 2.05, Z: 1.10},
			skyZenith:       "#2b3c58",
			skyHorizon:      "#c29e78",
			skyGround:       "#382b20",
			ambientHex:      "#a8947c",
			fogHex:          "#786452",
			keyHex:          "#ffd49c",
			rimHex:          "#9cb0c8",
			pointHex:        "#ffc46e",
			ambInt:          0.42,
			iblInt:          0.48,
			keyInt:          2.10,
			rimInt:          0.65,
			pointInt:        2.50,
			fogDensity:      0.008,
			exposure:        1.02,
		}, nil
	case SchoolStyleModernCampus:
		return s, schlStylePalette{
			plywoodOak:      math3d.Vec4{X: 0.84, Y: 0.76, Z: 0.64, W: 1.0},
			tubularSteel:    math3d.Vec4{X: 0.22, Y: 0.25, Z: 0.29, W: 1.0},
			chalkboardSlate: math3d.Vec4{X: 0.12, Y: 0.30, Z: 0.34, W: 1.0},
			labResin:        math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.17, W: 1.0},
			brushedAlum:     math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1.0},
			brassHardware:   math3d.Vec4{X: 0.76, Y: 0.68, Z: 0.44, W: 1.0},
			textbookRed:     math3d.Vec4{X: 0.84, Y: 0.30, Z: 0.24, W: 1.0},
			textbookBlue:    math3d.Vec4{X: 0.18, Y: 0.50, Z: 0.78, W: 1.0},
			textbookOchre:   math3d.Vec4{X: 0.94, Y: 0.91, Z: 0.82, W: 1.0},
			labGlass:        math3d.Vec4{X: 0.72, Y: 0.92, Z: 0.98, W: 0.40},
			clockLampBase:   math3d.Vec4{X: 0.96, Y: 0.98, Z: 1.00, W: 1.0},
			clockLampEmit:   math3d.Vec3{X: 2.50, Y: 2.70, Z: 2.95},
			skyZenith:       "#4c84c8",
			skyHorizon:      "#d6e4f2",
			skyGround:       "#6c727a",
			ambientHex:      "#d2dce8",
			fogHex:          "#dce4ee",
			keyHex:          "#f7f9ff",
			rimHex:          "#b6d6ff",
			pointHex:        "#eef6ff",
			ambInt:          0.58,
			iblInt:          0.62,
			keyInt:          2.45,
			rimInt:          0.80,
			pointInt:        2.00,
			fogDensity:      0.004,
			exposure:        1.02,
		}, nil
	case SchoolStyleAbandonedSchool:
		return s, schlStylePalette{
			plywoodOak:      math3d.Vec4{X: 0.42, Y: 0.36, Z: 0.28, W: 1.0},
			tubularSteel:    math3d.Vec4{X: 0.28, Y: 0.22, Z: 0.19, W: 1.0},
			chalkboardSlate: math3d.Vec4{X: 0.15, Y: 0.20, Z: 0.16, W: 1.0},
			labResin:        math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.12, W: 1.0},
			brushedAlum:     math3d.Vec4{X: 0.48, Y: 0.49, Z: 0.45, W: 1.0},
			brassHardware:   math3d.Vec4{X: 0.48, Y: 0.42, Z: 0.24, W: 1.0},
			textbookRed:     math3d.Vec4{X: 0.44, Y: 0.22, Z: 0.20, W: 1.0},
			textbookBlue:    math3d.Vec4{X: 0.22, Y: 0.28, Z: 0.34, W: 1.0},
			textbookOchre:   math3d.Vec4{X: 0.60, Y: 0.56, Z: 0.44, W: 1.0},
			labGlass:        math3d.Vec4{X: 0.58, Y: 0.66, Z: 0.56, W: 0.48},
			clockLampBase:   math3d.Vec4{X: 0.86, Y: 0.90, Z: 0.68, W: 1.0},
			clockLampEmit:   math3d.Vec3{X: 1.45, Y: 1.75, Z: 0.85},
			skyZenith:       "#141b1c",
			skyHorizon:      "#444d46",
			skyGround:       "#1c1e19",
			ambientHex:      "#5a6458",
			fogHex:          "#363e36",
			keyHex:          "#bcc8b4",
			rimHex:          "#82967c",
			pointHex:        "#c4cc7a",
			ambInt:          0.28,
			iblInt:          0.32,
			keyInt:          1.45,
			rimInt:          0.55,
			pointInt:        1.85,
			fogDensity:      0.018,
			exposure:        0.96,
		}, nil
	default:
		return "", schlStylePalette{}, fmt.Errorf("scene: unsupported school style %q (want one of: %s)", style, strings.Join(SchoolStyles(), ", "))
	}
}

type schlResolvedOpts struct {
	preset  string
	style   string
	palette schlStylePalette
	width   float64
	depth   float64
	height  float64
	defDims schlDefaults
	seed    int64
}

func schlResolveOptions(opts SchoolOptions) (schlResolvedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultSchoolType
	}
	defs, ok := schlDefaultDims(preset)
	if !ok {
		return schlResolvedOpts{}, fmt.Errorf("scene: unsupported school type %q (want one of: %s)", opts.Type, strings.Join(SchoolTypes(), ", "))
	}

	style, pal, err := schlResolveStyle(opts.Style)
	if err != nil {
		return schlResolvedOpts{}, err
	}

	w := opts.Width
	if w == 0 {
		w = defs.Width
	}
	if !schlIsPosFinite(w) {
		return schlResolvedOpts{}, fmt.Errorf("scene: school width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defs.Depth
	}
	if !schlIsPosFinite(d) {
		return schlResolvedOpts{}, fmt.Errorf("scene: school depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defs.Height
	}
	if !schlIsPosFinite(h) {
		return schlResolvedOpts{}, fmt.Errorf("scene: school height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSchoolSeed
	}

	return schlResolvedOpts{
		preset:  preset,
		style:   style,
		palette: pal,
		width:   w,
		depth:   d,
		height:  h,
		defDims: defs,
		seed:    seed,
	}, nil
}

func schlIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// schlRNG is a deterministic xorshift64* PRNG for school prop variations.
type schlRNG struct {
	state uint64
}

func schlNewRNG(seed int64) *schlRNG {
	s := uint64(seed) ^ 0x5343484f4f4c3338
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &schlRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *schlRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *schlRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *schlRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

// schlMeshBuilder accumulates geometry for one PBR material slot.
type schlMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type schlBuilderSet struct {
	plywoodOak      schlMeshBuilder
	tubularSteel    schlMeshBuilder
	chalkboardSlate schlMeshBuilder
	labResin        schlMeshBuilder
	brushedAlum     schlMeshBuilder
	brassHardware   schlMeshBuilder
	textbookRed     schlMeshBuilder
	textbookBlue    schlMeshBuilder
	textbookOchre   schlMeshBuilder
	labGlass        schlMeshBuilder
	clockLampGlow   schlMeshBuilder
}

func schlAllBuilders(bs *schlBuilderSet) []*schlMeshBuilder {
	return []*schlMeshBuilder{
		&bs.plywoodOak,
		&bs.tubularSteel,
		&bs.chalkboardSlate,
		&bs.labResin,
		&bs.brushedAlum,
		&bs.brassHardware,
		&bs.textbookRed,
		&bs.textbookBlue,
		&bs.textbookOchre,
		&bs.labGlass,
		&bs.clockLampGlow,
	}
}

func schlVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func schlVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func schlVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func schlVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func schlVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func schlVecNorm(a [3]float64) [3]float64 {
	l := schlVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func schlRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func schlRotY(p [3]float64, yaw float64) [3]float64 {
	if yaw == 0 {
		return p
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	return [3]float64{p[0]*c + p[2]*s, p[1], -p[0]*s + p[2]*c}
}

func schlClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func schlToVec3(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

func schlPerpBasis(dir [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := schlVecNorm(schlVecCross(up, dir))
	v := schlVecNorm(schlVecCross(dir, u))
	return u, v
}

func (b *schlMeshBuilder) AddTri(a, c, d [3]float64, uvA, uvC, uvD [2]float64) {
	cr := schlVecCross(schlVecSub(c, a), schlVecSub(d, a))
	if schlVecLen(cr) < 1e-12 {
		return
	}
	nv := schlToVec3(schlVecNorm(cr))
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, schlToVec3(a), schlToVec3(c), schlToVec3(d))
	b.Nrm = append(b.Nrm, nv, nv, nv)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uvA[0]), Y: float32(uvA[1])},
		math3d.Vec2{X: float32(uvC[0]), Y: float32(uvC[1])},
		math3d.Vec2{X: float32(uvD[0]), Y: float32(uvD[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *schlMeshBuilder) AddQuad(a, c, d, e [3]float64, uScale, vScale float64) {
	if uScale < 1e-4 {
		uScale = 1
	}
	if vScale < 1e-4 {
		vScale = 1
	}
	uvA := [2]float64{0, 0}
	uvC := [2]float64{uScale, 0}
	uvD := [2]float64{uScale, vScale}
	uvE := [2]float64{0, vScale}
	b.AddTri(a, c, d, uvA, uvC, uvD)
	b.AddTri(a, d, e, uvA, uvD, uvE)
}

func (b *schlMeshBuilder) AddBox(center, size [3]float64, rx, ry, rz float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	corners := [8][3]float64{
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = schlVecAdd(schlRotEuler(corners[i], rx, ry, rz), center)
	}
	b.AddQuad(corners[4], corners[5], corners[6], corners[7], size[0], size[1])
	b.AddQuad(corners[1], corners[0], corners[3], corners[2], size[0], size[1])
	b.AddQuad(corners[5], corners[1], corners[2], corners[6], size[2], size[1])
	b.AddQuad(corners[0], corners[4], corners[7], corners[3], size[2], size[1])
	b.AddQuad(corners[7], corners[6], corners[2], corners[3], size[0], size[2])
	b.AddQuad(corners[0], corners[1], corners[5], corners[4], size[0], size[2])
}

func (b *schlMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := schlVecSub(p1, p0)
	length := schlVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := schlVecScale(axis, 1.0/length)
	u, v := schlPerpBasis(dir)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := schlVecAdd(schlVecScale(u, ca), schlVecScale(v, sa))
		ring0[i] = schlVecAdd(p0, schlVecScale(radial, r0))
		ring1[i] = schlVecAdd(p1, schlVecScale(radial, r1))
	}

	circ := math.Pi * (r0 + r1)
	if circ < 0.05 {
		circ = 0.05
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		u0 := float64(i) / float64(segs) * circ
		u1 := float64(i+1) / float64(segs) * circ
		b.AddTri(ring0[i], ring0[ni], ring1[ni], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, length})
		b.AddTri(ring0[i], ring1[ni], ring1[i], [2]float64{u0, 0}, [2]float64{u1, length}, [2]float64{u0, length})
	}
	if cap0 && r0 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p0, ring0[ni], ring0[i],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)})
		}
	}
	if cap1 && r1 > 1e-5 {
		for i := 0; i < segs; i++ {
			ni := (i + 1) % segs
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(ni) / float64(segs)
			b.AddTri(p1, ring1[i], ring1[ni],
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*math.Cos(a0), 0.5 + 0.5*math.Sin(a0)},
				[2]float64{0.5 + 0.5*math.Cos(a1), 0.5 + 0.5*math.Sin(a1)})
		}
	}
}

func (b *schlMeshBuilder) AddSphere(center [3]float64, radius float64, rings, segs int) {
	if rings < 4 {
		rings = 4
	}
	if segs < 6 {
		segs = 6
	}
	pts := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		y := math.Cos(phi) * radius
		sr := math.Sin(phi) * radius
		pts[r] = make([][3]float64, segs+1)
		for s := 0; s <= segs; s++ {
			th := 2.0 * math.Pi * float64(s) / float64(segs)
			pts[r][s] = [3]float64{
				center[0] + sr*math.Cos(th),
				center[1] + y,
				center[2] + sr*math.Sin(th),
			}
		}
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			p00 := pts[r][s]
			p10 := pts[r+1][s]
			p11 := pts[r+1][s+1]
			p01 := pts[r][s+1]
			if r > 0 {
				b.AddTri(p00, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u1, v0})
			}
			if r < rings-1 {
				b.AddTri(p00, p10, p11, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1})
			}
		}
	}
}

func (b *schlMeshBuilder) AddTorusArc(center [3]float64, majorR, minorR, a0, a1 float64, majSegs, minSegs int, rx, ry, rz float64) {
	if majSegs < 4 {
		majSegs = 4
	}
	if minSegs < 4 {
		minSegs = 4
	}
	rings := make([][][3]float64, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := a0 + (a1-a0)*float64(i)/float64(majSegs)
		cu, su := math.Cos(u), math.Sin(u)
		rings[i] = make([][3]float64, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := 2.0 * math.Pi * float64(j) / float64(minSegs)
			cv, sv := math.Cos(v), math.Sin(v)
			rad := majorR + minorR*cv
			local := [3]float64{rad * cu, minorR * sv, rad * su}
			rings[i][j] = schlVecAdd(schlRotEuler(local, rx, ry, rz), center)
		}
	}
	for i := 0; i < majSegs; i++ {
		u0 := float64(i) / float64(majSegs)
		u1 := float64(i+1) / float64(majSegs)
		for j := 0; j < minSegs; j++ {
			v0 := float64(j) / float64(minSegs)
			v1 := float64(j+1) / float64(minSegs)
			p00 := rings[i][j]
			p10 := rings[i+1][j]
			p11 := rings[i+1][j+1]
			p01 := rings[i][j+1]
			b.AddTri(p00, p10, p11, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1})
			b.AddTri(p00, p11, p01, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
}

func (b *schlMeshBuilder) ScaleShift(sx, sy, sz, dy float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * sx)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*sy + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * sz)

		nx := float64(b.Nrm[i].X) * invX
		ny := float64(b.Nrm[i].Y) * invY
		nz := float64(b.Nrm[i].Z) * invZ
		nn := schlVecNorm([3]float64{nx, ny, nz})
		b.Nrm[i] = schlToVec3(nn)
	}
}

func schlSetBoundsY(bs *schlBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range schlAllBuilders(bs) {
		for _, p := range b.Pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// schlLocalPt transforms a local point (lx, ly, lz) by yaw around Y and translates to (ox, 0, oz).
func schlLocalPt(ox, oz, yaw, lx, ly, lz float64) [3]float64 {
	r := schlRotY([3]float64{lx, ly, lz}, yaw)
	return [3]float64{ox + r[0], r[1], oz + r[2]}
}

func schlAddLocalBox(b *schlMeshBuilder, ox, oz, yaw float64, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	b.AddBox(schlLocalPt(ox, oz, yaw, cx, cy, cz), [3]float64{sx, sy, sz}, rx, yaw+ry, rz)
}

func schlPickBookBuilder(bs *schlBuilderSet, idx int) *schlMeshBuilder {
	switch idx % 3 {
	case 0:
		return &bs.textbookRed
	case 1:
		return &bs.textbookBlue
	default:
		return &bs.textbookOchre
	}
}

// schlBuildStudentDesk builds a tubular steel-and-plywood school desk with under-desk book cubby,
// side bag hook, matching tubular chair, open notebook, and pencil case.
func schlBuildStudentDesk(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	deskW := w * 0.92
	deskD := d * 0.44
	deskH := h * 0.93
	deskZ := -d * 0.24
	topThick := 0.026
	tubeR := 0.013

	// Plywood desktop with subtle beveled front/back trim.
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, deskH-topThick*0.5, deskZ, deskW, topThick, deskD, 0, 0, 0)

	// Under-desk steel book cubby (bottom pan, side cheeks, back wall).
	cubbyW := deskW * 0.84
	cubbyD := deskD * 0.80
	cubbyH := 0.11
	cubbyY := deskH - topThick - cubbyH
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, 0, cubbyY, deskZ, cubbyW, 0.012, cubbyD, 0, 0, 0)
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, -cubbyW*0.5, cubbyY+cubbyH*0.5, deskZ, 0.012, cubbyH, cubbyD, 0, 0, 0)
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, cubbyW*0.5, cubbyY+cubbyH*0.5, deskZ, 0.012, cubbyH, cubbyD, 0, 0, 0)
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, 0, cubbyY+cubbyH*0.5, deskZ-cubbyD*0.5, cubbyW, cubbyH, 0.012, 0, 0, 0)

	// Stacked book inside cubby.
	schlAddLocalBox(&bs.textbookBlue, ox, oz, yaw, -cubbyW*0.18, cubbyY+0.020, deskZ+0.01, 0.19, 0.024, 0.24, 0, 0.06, 0)
	schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, -cubbyW*0.18, cubbyY+0.020, deskZ+0.014, 0.18, 0.018, 0.23, 0, 0.06, 0)

	// Four tubular steel legs with rubber feet caps and horizontal crossbars.
	legX := deskW * 0.44
	legZ0 := deskZ - deskD*0.40
	legZ1 := deskZ + deskD*0.40
	for _, sx := range []float64{-1, 1} {
		lx := sx * legX
		bs.tubularSteel.AddCylinderBetween(pt(lx, 0.018, legZ0), pt(lx, deskH-topThick, legZ0), tubeR, tubeR, 10, true, true)
		bs.tubularSteel.AddCylinderBetween(pt(lx, 0.018, legZ1), pt(lx, deskH-topThick, legZ1), tubeR, tubeR, 10, true, true)
		// Rubber foot ferrules resting flush on y=0.
		bs.labResin.AddCylinderBetween(pt(lx, 0, legZ0), pt(lx, 0.022, legZ0), tubeR*1.25, tubeR*1.18, 10, true, true)
		bs.labResin.AddCylinderBetween(pt(lx, 0, legZ1), pt(lx, 0.022, legZ1), tubeR*1.25, tubeR*1.18, 10, true, true)
		// Side stretcher bar.
		bs.tubularSteel.AddCylinderBetween(pt(lx, 0.14, legZ0), pt(lx, 0.14, legZ1), tubeR*0.82, tubeR*0.82, 8, true, true)
	}
	// Rear lower crossbar.
	bs.tubularSteel.AddCylinderBetween(pt(-legX, 0.14, legZ0), pt(legX, 0.14, legZ0), tubeR*0.85, tubeR*0.85, 8, true, true)
	// Side bag hook on right side of desk.
	bs.brushedAlum.AddCylinderBetween(pt(legX+0.008, deskH-0.08, deskZ), pt(legX+0.042, deskH-0.08, deskZ), 0.005, 0.005, 8, true, true)
	bs.brushedAlum.AddCylinderBetween(pt(legX+0.042, deskH-0.08, deskZ), pt(legX+0.042, deskH-0.055, deskZ), 0.005, 0.005, 8, true, true)

	// Open notebook on desktop.
	nbYaw := rng.RangeF(-0.14, 0.14)
	nbX := -deskW * 0.12
	nbZ := deskZ + 0.02
	nbY := deskH + 0.004
	schlAddLocalBox(&bs.textbookBlue, ox, oz, yaw, nbX, nbY, nbZ, 0.30, 0.006, 0.21, 0, nbYaw, 0)
	schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, nbX-0.072, nbY+0.005, nbZ, 0.135, 0.005, 0.195, 0, nbYaw, 0.03)
	schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, nbX+0.072, nbY+0.005, nbZ, 0.135, 0.005, 0.195, 0, nbYaw, -0.03)

	// Pencil case & wooden pencil on right side of desktop.
	pcX := deskW * 0.25
	pcZ := deskZ - 0.06
	schlAddLocalBox(&bs.textbookRed, ox, oz, yaw, pcX, deskH+0.016, pcZ, 0.18, 0.032, 0.068, 0, rng.RangeF(-0.22, 0.22), 0)
	bs.brushedAlum.AddCylinderBetween(pt(pcX-0.085, deskH+0.032, pcZ), pt(pcX+0.085, deskH+0.032, pcZ), 0.004, 0.004, 6, true, true)
	bs.brassHardware.AddCylinderBetween(pt(nbX+0.14, deskH+0.007, nbZ+0.05), pt(nbX+0.27, deskH+0.007, nbZ+0.02), 0.004, 0.004, 6, true, true)

	// Matching student chair behind the desk (+Z side).
	chairJitterX := rng.RangeF(-0.03, 0.03)
	chairYaw := rng.RangeF(-0.10, 0.10)
	chairZ := d * 0.24
	chairW := deskW * 0.62
	chairD := 0.38
	seatH := h * 0.56
	backH := h * 0.98
	cTubeR := 0.011

	// Chair seat (plywood) and backrest (plywood).
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, chairJitterX, seatH, chairZ, chairW, 0.018, chairD, 0, chairYaw, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, chairJitterX, backH-0.09, chairZ+chairD*0.46, chairW*0.96, 0.16, 0.018, -0.08, chairYaw, 0)

	// Chair tubular legs and backrest uprights.
	cLegX := chairW * 0.44
	cLegZ0 := chairZ - chairD*0.42
	cLegZ1 := chairZ + chairD*0.44
	for _, sx := range []float64{-1, 1} {
		lx := chairJitterX + sx*cLegX
		bs.tubularSteel.AddCylinderBetween(pt(lx, 0.015, cLegZ0), pt(lx, seatH-0.008, cLegZ0), cTubeR, cTubeR, 8, true, true)
		bs.tubularSteel.AddCylinderBetween(pt(lx, 0.015, cLegZ1), pt(lx, backH-0.02, cLegZ1+0.02), cTubeR, cTubeR, 8, true, true)
		bs.tubularSteel.AddCylinderBetween(pt(lx, seatH-0.014, cLegZ0), pt(lx, seatH-0.014, cLegZ1), cTubeR*0.9, cTubeR*0.9, 8, true, true)
		bs.tubularSteel.AddCylinderBetween(pt(lx, 0.14, cLegZ0), pt(lx, 0.14, cLegZ1), cTubeR*0.78, cTubeR*0.78, 8, true, true)
		bs.labResin.AddCylinderBetween(pt(lx, 0, cLegZ0), pt(lx, 0.018, cLegZ0), cTubeR*1.22, cTubeR*1.15, 8, true, true)
		bs.labResin.AddCylinderBetween(pt(lx, 0, cLegZ1), pt(lx, 0.018, cLegZ1), cTubeR*1.22, cTubeR*1.15, 8, true, true)
	}
	bs.tubularSteel.AddCylinderBetween(pt(chairJitterX-cLegX, 0.14, cLegZ1), pt(chairJitterX+cLegX, 0.14, cLegZ1), cTubeR*0.8, cTubeR*0.8, 8, true, true)
}

// schlBuildChalkboard builds a wide aluminum-framed green slate classroom blackboard
// with lower chalk tray, felt duster, chalk sticks, and round wall clock mounted above.
func schlBuildChalkboard(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	boardW := w * 0.96
	boardH := h * 0.56
	boardBaseY := h * 0.24
	boardMidY := boardBaseY + boardH*0.5
	frameT := 0.048
	boardD := 0.042

	// Floor-standing rear wall mounting posts / wainscoting plinth so standalone asset sits flush on y=0.
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, h*0.12, -d*0.26, w*0.98, h*0.24, d*0.22, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, h*0.245, -d*0.24, w*1.00, 0.025, d*0.26, 0, 0, 0)
	for _, sx := range []float64{-0.46, 0.46} {
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, sx*w, h*0.52, -d*0.26, 0.055, h*0.96, 0.055, 0, 0, 0)
	}

	// Matte green slate chalkboard panel.
	schlAddLocalBox(&bs.chalkboardSlate, ox, oz, yaw, 0, boardMidY, -0.02, boardW-frameT*1.6, boardH-frameT*1.6, boardD, 0, 0, 0)

	// Brushed aluminum perimeter frame.
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, 0, boardBaseY+boardH-frameT*0.5, -0.015, boardW, frameT, boardD+0.025, 0, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, 0, boardBaseY+frameT*0.5, -0.015, boardW, frameT, boardD+0.025, 0, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, -boardW*0.5+frameT*0.5, boardMidY, -0.015, frameT, boardH, boardD+0.025, 0, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, boardW*0.5-frameT*0.5, boardMidY, -0.015, frameT, boardH, boardD+0.025, 0, 0, 0)

	// Full-width protruding aluminum chalk tray + front lip.
	trayY := boardBaseY + 0.01
	trayD := d * 0.46
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, 0, trayY, trayD*0.5, boardW*0.98, 0.016, trayD, 0, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, 0, trayY+0.016, trayD-0.008, boardW*0.98, 0.032, 0.014, 0, 0, 0)

	// Felt chalkboard duster / eraser resting on tray.
	dusterX := rng.RangeF(-0.35, 0.25) * boardW * 0.5
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, dusterX, trayY+0.036, trayD*0.48, 0.16, 0.026, 0.056, 0, 0.04, 0)
	schlAddLocalBox(&bs.labResin, ox, oz, yaw, dusterX, trayY+0.018, trayD*0.48, 0.16, 0.016, 0.056, 0, 0.04, 0)

	// Colored chalk sticks on tray.
	for i := 0; i < 4; i++ {
		cx := 0.25 + float64(i)*0.11 + rng.RangeF(-0.02, 0.02)
		b := &bs.textbookOchre
		if i == 1 {
			b = &bs.textbookRed
		} else if i == 2 {
			b = &bs.textbookBlue
		}
		b.AddCylinderBetween(pt(cx-0.038, trayY+0.015, trayD*0.45), pt(cx+0.038, trayY+0.015, trayD*0.52), 0.006, 0.006, 6, true, true)
	}

	// Pinned class schedule / notice sheets on far right of board.
	schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, boardW*0.36, boardMidY+0.12, 0.008, 0.24, 0.32, 0.006, 0, 0, 0.02)
	schlAddLocalBox(&bs.textbookRed, ox, oz, yaw, boardW*0.36, boardMidY+0.26, 0.013, 0.032, 0.032, 0.010, 0, 0, 0)

	// Round classroom wall clock mounted centered above the top frame.
	clockR := min(0.18, h*0.10)
	clockY := boardBaseY + boardH + clockR + 0.06
	if clockY+clockR > h {
		clockY = h - clockR
	}
	clockZ := 0.01
	// Clock housing rim & brushed aluminum bezel.
	bs.tubularSteel.AddCylinderBetween(pt(0, clockY, clockZ-0.045), pt(0, clockY, clockZ+0.012), clockR, clockR, 24, true, true)
	bs.brushedAlum.AddTorusArc(pt(0, clockY, clockZ+0.012), clockR*0.96, 0.012, 0, 2*math.Pi, 24, 8, math.Pi*0.5, yaw, 0)
	// Glowing warm clock face.
	bs.clockLampGlow.AddCylinderBetween(pt(0, clockY, clockZ+0.012), pt(0, clockY, clockZ+0.018), clockR*0.86, clockR*0.86, 24, true, true)
	// Clock hour & minute hands + center pin.
	bs.labResin.AddCylinderBetween(pt(0, clockY, clockZ+0.024), pt(clockR*0.46, clockY+clockR*0.24, clockZ+0.024), 0.007, 0.005, 6, true, true)
	bs.labResin.AddCylinderBetween(pt(0, clockY, clockZ+0.026), pt(-clockR*0.18, clockY+clockR*0.66, clockZ+0.026), 0.005, 0.004, 6, true, true)
	bs.brassHardware.AddSphere(pt(0, clockY, clockZ+0.028), 0.012, 6, 8)
}

// schlBuildTeacherLectern builds a raised wooden podium platform with front step,
// slanted lecture desk, stacked textbooks, and pointer stick.
func schlBuildTeacherLectern(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	// Raised wooden podium stage resting flush on y=0.
	podiumH := h * 0.14
	podiumW := w
	podiumD := d * 0.86
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, podiumH*0.5, -d*0.06, podiumW, podiumH, podiumD, 0, 0, 0)
	// Brass edge nosing strip along front of stage.
	schlAddLocalBox(&bs.brassHardware, ox, oz, yaw, 0, podiumH-0.010, -d*0.06+podiumD*0.5, podiumW*0.99, 0.020, 0.024, 0, 0, 0)
	// Front access step.
	stepW := podiumW * 0.42
	stepD := d * 0.22
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, podiumH*0.25, -d*0.06+podiumD*0.5+stepD*0.48, stepW, podiumH*0.5, stepD, 0, 0, 0)

	// Lectern cabinet body centered on podium.
	lecW := w * 0.44
	lecD := d * 0.40
	lecBaseY := podiumH
	lecBodyH := h - podiumH - 0.14
	lecZ := -d * 0.04

	// Plinth, side panels, front modesty panel, and interior shelf.
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, 0, lecBaseY+0.03, lecZ, lecW*0.92, 0.06, lecD*0.88, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, -lecW*0.46, lecBaseY+0.06+lecBodyH*0.5, lecZ, 0.035, lecBodyH, lecD*0.86, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, lecW*0.46, lecBaseY+0.06+lecBodyH*0.5, lecZ, 0.035, lecBodyH, lecD*0.86, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, lecBaseY+0.06+lecBodyH*0.5, lecZ+lecD*0.41, lecW*0.94, lecBodyH, 0.032, 0, 0, 0)
	// Decorative recessed trim frame on front panel.
	schlAddLocalBox(&bs.brassHardware, ox, oz, yaw, 0, lecBaseY+0.06+lecBodyH*0.55, lecZ+lecD*0.43, lecW*0.64, lecBodyH*0.52, 0.012, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, lecBaseY+0.06+lecBodyH*0.55, lecZ+lecD*0.436, lecW*0.58, lecBodyH*0.46, 0.010, 0, 0, 0)
	// Interior storage shelf.
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, lecBaseY+lecBodyH*0.50, lecZ-0.02, lecW*0.88, 0.024, lecD*0.74, 0, 0, 0)

	// Slanted top reading desk + book-stop lip.
	topY := lecBaseY + 0.06 + lecBodyH
	slant := 0.22 // tilted toward speaker (-Z)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, topY+0.02, lecZ, lecW*1.10, 0.032, lecD*1.12, slant, 0, 0)
	// Bottom book-stop lip on speaker side (-Z).
	schlAddLocalBox(&bs.brassHardware, ox, oz, yaw, 0, topY-0.02, lecZ-lecD*0.52, lecW*1.04, 0.036, 0.022, slant, 0, 0)

	// Stacked textbooks on top-left of lectern.
	bookBaseY := topY + 0.055
	for i := 0; i < 3; i++ {
		bk := schlPickBookBuilder(bs, i)
		by := bookBaseY + float64(i)*0.034
		jy := rng.RangeF(-0.08, 0.08)
		schlAddLocalBox(bk, ox, oz, yaw, -lecW*0.24, by, lecZ+0.02, 0.24, 0.028, 0.18, slant, jy, 0)
		schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, -lecW*0.24, by, lecZ+0.024, 0.225, 0.020, 0.17, slant, jy, 0)
	}

	// Open attendance register on right side.
	schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, lecW*0.20, topY+0.050, lecZ, 0.26, 0.014, 0.20, slant, 0.04, 0)

	// Wooden/brass pointer stick resting diagonally across the lectern top.
	bs.plywoodOak.AddCylinderBetween(
		pt(-lecW*0.42, topY+0.08, lecZ+0.08),
		pt(lecW*0.54, topY+0.03, lecZ-0.16),
		0.008, 0.004, 8, true, true,
	)
	bs.brassHardware.AddSphere(pt(lecW*0.54, topY+0.03, lecZ-0.16), 0.007, 6, 8)
}

// schlBuildLockerRow builds a bank of 5 tall vented school hallway lockers on a plinth
// with recessed doors, louver vents, rotary combination dials, and name tags.
func schlBuildLockerRow(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	plinthH := 0.10
	bodyH := h - plinthH
	numLockers := 5
	bayW := w / float64(numLockers)

	// Recessed dark plinth base flush on y=0.
	schlAddLocalBox(&bs.labResin, ox, oz, yaw, 0, plinthH*0.5, -0.02, w*0.99, plinthH, d*0.90, 0, 0, 0)

	// Main steel locker carcass (back, top, bottom, dividers).
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, 0, plinthH+bodyH*0.5, -d*0.04, w, bodyH, d*0.92, 0, 0, 0)
	// Sloped top dust cap.
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, 0, h-0.012, 0, w+0.012, 0.024, d*0.96, 0, 0, 0)

	ajarIdx := int(rng.NextU64() % uint64(numLockers))

	for i := 0; i < numLockers; i++ {
		cx := -w*0.5 + (float64(i)+0.5)*bayW
		doorW := bayW * 0.88
		doorH := bodyH * 0.94
		doorMidY := plinthH + bodyH*0.5
		doorZ := d*0.46 + 0.006

		// Slight deterministic door angle on one locker for lived-in feel.
		doorYaw := 0.0
		dxShift := 0.0
		dzShift := 0.0
		if i == ajarIdx {
			doorYaw = 0.16
			dxShift = 0.014
			dzShift = 0.028
		}

		// Door leaf.
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, cx+dxShift, doorMidY, doorZ+dzShift, doorW, doorH, 0.022, 0, doorYaw, 0)
		// Subtle accent trim strip on left edge of door.
		schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, cx-doorW*0.47+dxShift, doorMidY, doorZ+0.012+dzShift, 0.010, doorH*0.98, 0.008, 0, doorYaw, 0)

		// Upper and lower louvered ventilation slots (5 louvers top, 4 bottom).
		louverW := doorW * 0.64
		for lv := 0; lv < 5; lv++ {
			ly := plinthH + bodyH*0.86 - float64(lv)*0.032
			schlAddLocalBox(&bs.labResin, ox, oz, yaw, cx+dxShift, ly, doorZ+0.014+dzShift, louverW, 0.012, 0.012, 0.25, doorYaw, 0)
		}
		for lv := 0; lv < 4; lv++ {
			ly := plinthH + bodyH*0.16 - float64(lv)*0.032
			schlAddLocalBox(&bs.labResin, ox, oz, yaw, cx+dxShift, ly, doorZ+0.014+dzShift, louverW, 0.012, 0.012, 0.25, doorYaw, 0)
		}

		// Brushed aluminum name tag / number plate near top.
		tagY := plinthH + bodyH*0.92
		schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, cx+dxShift, tagY, doorZ+0.015+dzShift, doorW*0.44, 0.042, 0.008, 0, doorYaw, 0)
		schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, cx+dxShift, tagY, doorZ+0.019+dzShift, doorW*0.36, 0.028, 0.005, 0, doorYaw, 0)

		// Recessed handle cup and rotary combination dial on right side of door.
		hx := cx + doorW*0.30 + dxShift
		hy := plinthH + bodyH*0.54
		hz := doorZ + 0.016 + dzShift
		schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, hx, hy, hz, 0.048, 0.115, 0.016, 0, doorYaw, 0)
		bs.labResin.AddCylinderBetween(pt(hx, hy+0.018, hz+0.006), pt(hx, hy+0.018, hz+0.022), 0.018, 0.016, 12, true, true)
		bs.brushedAlum.AddCylinderBetween(pt(hx, hy+0.018, hz+0.022), pt(hx, hy+0.018, hz+0.027), 0.008, 0.007, 10, true, true)
		// Latch pull tab below dial.
		schlAddLocalBox(&bs.brassHardware, ox, oz, yaw, hx, hy-0.028, hz+0.014, 0.014, 0.036, 0.016, 0, doorYaw, 0)
	}
}

// schlBuildScienceBench builds a black-resin chemistry lab table with twin brass gas valves,
// glass Erlenmeyer flasks, wooden test-tube rack, and two steel lab stools.
func schlBuildScienceBench(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	tableW := w * 0.96
	tableD := d * 0.58
	tableH := h * 0.68
	tableZ := -d * 0.12
	topThick := 0.044

	// Thick chemical-resistant black-resin tabletop.
	schlAddLocalBox(&bs.labResin, ox, oz, yaw, 0, tableH-topThick*0.5, tableZ, tableW, topThick, tableD, 0, 0, 0)

	// Heavy tubular steel apron and four legs resting flush on y=0.
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, 0, tableH-topThick-0.045, tableZ, tableW*0.92, 0.09, tableD*0.88, 0, 0, 0)
	legX := tableW * 0.44
	legZ0 := tableZ - tableD*0.40
	legZ1 := tableZ + tableD*0.40
	for _, sx := range []float64{-1, 1} {
		for _, lz := range []float64{legZ0, legZ1} {
			schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, sx*legX, (tableH-topThick)*0.5, lz, 0.055, tableH-topThick, 0.055, 0, 0, 0)
		}
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, sx*legX, 0.16, tableZ, 0.036, 0.036, tableD*0.80, 0, 0, 0)
	}
	// Under-bench wooden storage cabinet on left bay.
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, -tableW*0.24, tableH*0.44, tableZ, tableW*0.36, tableH*0.64, tableD*0.76, 0, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, -tableW*0.12, tableH*0.52, tableZ+tableD*0.39, 0.016, 0.12, 0.016, 0, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, -tableW*0.36, tableH*0.52, tableZ+tableD*0.39, 0.016, 0.12, 0.016, 0, 0, 0)

	// Central reagent riser shelf along rear edge of bench.
	riserH := h * 0.28
	riserY := tableH + riserH
	for _, sx := range []float64{-0.36, 0.36} {
		bs.tubularSteel.AddCylinderBetween(pt(sx*tableW, tableH, tableZ-tableD*0.34), pt(sx*tableW, riserY, tableZ-tableD*0.34), 0.018, 0.018, 10, true, true)
	}
	schlAddLocalBox(&bs.labResin, ox, oz, yaw, 0, riserY, tableZ-tableD*0.34, tableW*0.82, 0.028, 0.22, 0, 0, 0)

	// Twin brass gas turret valves with angled nozzles.
	for _, gx := range []float64{-tableW * 0.26, tableW * 0.26} {
		gz := tableZ - tableD*0.18
		bs.brassHardware.AddCylinderBetween(pt(gx, tableH, gz), pt(gx, tableH+0.11, gz), 0.022, 0.018, 12, true, true)
		// Twin angled gas spigots.
		bs.brassHardware.AddCylinderBetween(pt(gx, tableH+0.08, gz), pt(gx-0.065, tableH+0.055, gz+0.045), 0.009, 0.006, 8, true, true)
		bs.brassHardware.AddCylinderBetween(pt(gx, tableH+0.08, gz), pt(gx+0.065, tableH+0.055, gz+0.045), 0.009, 0.006, 8, true, true)
		// Top valve knob.
		schlAddLocalBox(&bs.labResin, ox, oz, yaw, gx, tableH+0.125, gz, 0.042, 0.014, 0.014, 0, 0.3, 0)
	}

	// Glass Erlenmeyer flasks (conical body + cylindrical neck + liquid inside).
	flaskPositions := [][3]float64{
		{-tableW * 0.12, tableH, tableZ + 0.08},
		{tableW * 0.02, tableH, tableZ + 0.12},
		{-tableW * 0.20, riserY + 0.014, tableZ - tableD*0.34},
	}
	for i, fp := range flaskPositions {
		fx := fp[0] + rng.RangeF(-0.02, 0.02)
		fy := fp[1]
		fz := fp[2]
		scale := 1.0 - float64(i)*0.12
		// Colored liquid inside bottom of flask.
		liq := &bs.textbookBlue
		if i == 1 {
			liq = &bs.textbookRed
		} else if i == 2 {
			liq = &bs.textbookOchre
		}
		liq.AddCylinderBetween(pt(fx, fy+0.005, fz), pt(fx, fy+0.062*scale, fz), 0.052*scale, 0.032*scale, 14, true, true)
		// Translucent conical glass body & neck + flared lip.
		bs.labGlass.AddCylinderBetween(pt(fx, fy, fz), pt(fx, fy+0.115*scale, fz), 0.058*scale, 0.020*scale, 16, true, false)
		bs.labGlass.AddCylinderBetween(pt(fx, fy+0.115*scale, fz), pt(fx, fy+0.185*scale, fz), 0.020*scale, 0.022*scale, 14, false, true)
	}

	// Wooden test-tube rack holding 5 glass test tubes on right side of bench.
	rackX := tableW * 0.22
	rackZ := tableZ + 0.08
	rackW := 0.26
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, rackX, tableH+0.009, rackZ, rackW, 0.018, 0.078, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, rackX, tableH+0.105, rackZ, rackW, 0.016, 0.072, 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, rackX+sx*(rackW*0.46), tableH+0.058, rackZ, 0.016, 0.10, 0.072, 0, 0, 0)
	}
	for t := 0; t < 5; t++ {
		tx := rackX - 0.088 + float64(t)*0.044
		bs.labGlass.AddCylinderBetween(pt(tx, tableH+0.018, rackZ), pt(tx, tableH+0.175, rackZ), 0.010, 0.010, 10, true, true)
		if t%2 == 0 {
			schlPickBookBuilder(bs, t).AddCylinderBetween(pt(tx, tableH+0.022, rackZ), pt(tx, tableH+0.085, rackZ), 0.008, 0.008, 8, true, true)
		}
	}

	// Two round-seat steel lab stools tucked in front of the bench (+Z side).
	stoolH := tableH * 0.72
	stoolZ := tableZ + tableD*0.5 + 0.24
	for _, sx := range []float64{-tableW * 0.24, tableW * 0.24} {
		jx := sx + rng.RangeF(-0.04, 0.04)
		jz := stoolZ + rng.RangeF(-0.03, 0.03)
		// Round plywood seat.
		bs.plywoodOak.AddCylinderBetween(pt(jx, stoolH-0.026, jz), pt(jx, stoolH, jz), 0.165, 0.165, 18, true, true)
		// 4 splayed tubular steel legs + circular footring.
		for k := 0; k < 4; k++ {
			ang := math.Pi*0.25 + float64(k)*math.Pi*0.5
			ca, sa := math.Cos(ang), math.Sin(ang)
			bs.tubularSteel.AddCylinderBetween(
				pt(jx+ca*0.18, 0, jz+sa*0.18),
				pt(jx+ca*0.12, stoolH-0.024, jz+sa*0.12),
				0.012, 0.012, 8, true, true,
			)
		}
		bs.tubularSteel.AddTorusArc(pt(jx, 0.20, jz), 0.155, 0.009, 0, 2*math.Pi, 18, 8, 0, yaw, 0)
	}
}

// schlBuildBookshelfUnit builds a low modular classroom bookcase stocked with colorful
// textbooks, binder boxes, and a tilted desktop classroom globe on top.
func schlBuildBookshelfUnit(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	caseH := h * 0.74
	plinthH := 0.08
	panelT := 0.026

	// Plinth base, outer carcass, back panel, and 2 vertical dividers (3 bays).
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, plinthH*0.5, -0.01, w*0.98, plinthH, d*0.92, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, caseH-panelT*0.5, 0, w, panelT, d, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, plinthH+panelT*0.5, 0, w, panelT, d, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, -w*0.5+panelT*0.5, plinthH+(caseH-plinthH)*0.5, 0, panelT, caseH-plinthH, d, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, w*0.5-panelT*0.5, plinthH+(caseH-plinthH)*0.5, 0, panelT, caseH-plinthH, d, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, plinthH+(caseH-plinthH)*0.5, -d*0.5+0.01, w-panelT, caseH-plinthH, 0.018, 0, 0, 0)

	// Two interior vertical dividers & two horizontal shelves (3 tiers x 3 bays).
	bays := 3
	bayW := (w - panelT*4) / float64(bays)
	for div := 1; div < bays; div++ {
		dx := -w*0.5 + panelT*1.5 + float64(div)*(bayW+panelT)
		schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, dx, plinthH+(caseH-plinthH)*0.5, 0, panelT, caseH-plinthH-panelT, d*0.94, 0, 0, 0)
	}
	tiers := 3
	tierH := (caseH - plinthH - panelT*2) / float64(tiers)
	for tr := 1; tr < tiers; tr++ {
		sy := plinthH + panelT + float64(tr)*tierH
		schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, 0, sy, 0.005, w-panelT*2, 0.022, d*0.92, 0, 0, 0)
	}

	// Populate shelves with colorful textbooks and standing binder boxes.
	bookIdx := 0
	for bay := 0; bay < bays; bay++ {
		bayMinX := -w*0.5 + panelT + float64(bay)*(bayW+panelT) + 0.015
		bayMaxX := bayMinX + bayW - 0.03
		for tr := 0; tr < tiers; tr++ {
			shelfY := plinthH + panelT + float64(tr)*tierH + 0.011
			if bay == 2 && tr == 0 {
				// Standing binder boxes with spine labels in bottom-right bay.
				for b := 0; b < 4; b++ {
					bx := bayMinX + 0.05 + float64(b)*0.115
					if bx+0.05 > bayMaxX {
						break
					}
					bk := schlPickBookBuilder(bs, b+1)
					schlAddLocalBox(bk, ox, oz, yaw, bx, shelfY+tierH*0.42, 0.02, 0.088, tierH*0.80, d*0.66, 0, 0, 0)
					schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, bx, shelfY+tierH*0.54, 0.02+d*0.335, 0.052, 0.055, 0.006, 0, 0, 0)
				}
				continue
			}

			// Row of textbooks with varied heights, thicknesses, and occasional tilted end book.
			xCursor := bayMinX
			for xCursor < bayMaxX-0.06 {
				thick := rng.RangeF(0.026, 0.044)
				bh := tierH * rng.RangeF(0.62, 0.84)
				bd := d * rng.RangeF(0.58, 0.72)
				bk := schlPickBookBuilder(bs, bookIdx)
				bookIdx++
				tilt := 0.0
				if xCursor+thick > bayMaxX-0.09 && rng.Unit() > 0.45 {
					tilt = -0.18
					xCursor += 0.02
				}
				schlAddLocalBox(bk, ox, oz, yaw, xCursor+thick*0.5, shelfY+bh*0.5, 0.02, thick*0.92, bh, bd, 0, 0, tilt)
				xCursor += thick + 0.004
			}
		}
	}

	// Classroom globe on a brass meridian cradle sitting on top-right of the bookcase.
	globeX := w * 0.26
	globeR := min(0.15, (h-caseH)*0.40)
	globeBaseY := caseH
	// Turned wood base & brass stem.
	bs.plywoodOak.AddCylinderBetween(pt(globeX, globeBaseY, 0), pt(globeX, globeBaseY+0.028, 0), globeR*0.68, globeR*0.54, 16, true, true)
	bs.brassHardware.AddCylinderBetween(pt(globeX, globeBaseY+0.028, 0), pt(globeX, globeBaseY+0.075, 0), 0.014, 0.012, 10, true, true)
	globeCenterY := globeBaseY + 0.075 + globeR*1.08
	// Half-ring brass meridian arc.
	bs.brassHardware.AddTorusArc(pt(globeX, globeCenterY, 0), globeR*1.12, 0.008, -math.Pi*0.5, math.Pi*0.5, 16, 8, math.Pi*0.5, yaw, 0.35)
	// Blue ocean sphere + axial pins.
	bs.textbookBlue.AddSphere(pt(globeX, globeCenterY, 0), globeR, 12, 16)
	bs.brassHardware.AddCylinderBetween(
		pt(globeX-globeR*0.38, globeCenterY-globeR*1.05, 0),
		pt(globeX+globeR*0.38, globeCenterY+globeR*1.05, 0),
		0.006, 0.006, 8, true, true,
	)

	// Small stack of reference books on top-left of bookcase.
	for i := 0; i < 3; i++ {
		schlAddLocalBox(schlPickBookBuilder(bs, i+2), ox, oz, yaw, -w*0.28, caseH+0.016+float64(i)*0.032, 0.01, 0.28, 0.028, 0.20, 0, rng.RangeF(-0.10, 0.10), 0)
	}
}

// schlBuildCampusBench builds a slatted timber-and-cast-iron courtyard bench
// beside a roofed campus notice board with corkboard backing, flyers, and lamp bar.
func schlBuildCampusBench(bs *schlBuilderSet, ox, oz, yaw float64, w, d, h float64, rng *schlRNG) {
	pt := func(lx, ly, lz float64) [3]float64 {
		return schlLocalPt(ox, oz, yaw, lx, ly, lz)
	}

	// Courtyard bench on the left side (-X).
	benchX := -w * 0.22
	benchW := w * 0.52
	seatH := 0.45
	benchD := d * 0.54
	benchZ := d * 0.08

	// Three cast-iron bench leg frames with curved armrests.
	for _, lx := range []float64{-benchW * 0.44, 0, benchW * 0.44} {
		fx := benchX + lx
		// Front & rear iron legs resting flush on y=0.
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, fx, seatH*0.5, benchZ+benchD*0.36, 0.042, seatH, 0.048, 0, 0, 0)
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, fx, seatH*0.5, benchZ-benchD*0.36, 0.042, seatH, 0.048, 0, 0, 0)
		// Horizontal seat bracket & angled backrest support strut.
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, fx, seatH-0.02, benchZ, 0.038, 0.042, benchD*0.82, 0, 0, 0)
		bs.tubularSteel.AddCylinderBetween(
			pt(fx, seatH-0.02, benchZ-benchD*0.34),
			pt(fx, seatH+0.44, benchZ-benchD*0.48),
			0.020, 0.018, 8, true, true,
		)
		// Armrests on outer frames only.
		if lx != 0 {
			bs.tubularSteel.AddCylinderBetween(pt(fx, seatH, benchZ+benchD*0.34), pt(fx, seatH+0.20, benchZ+benchD*0.30), 0.016, 0.016, 8, true, true)
			bs.tubularSteel.AddCylinderBetween(pt(fx, seatH+0.20, benchZ+benchD*0.30), pt(fx, seatH+0.20, benchZ-benchD*0.38), 0.016, 0.016, 8, true, true)
		}
	}

	// Timber seat slats (5 slats) & backrest slats (4 slats).
	for s := 0; s < 5; s++ {
		sz := benchZ - benchD*0.30 + float64(s)*(benchD*0.64/4.0)
		schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, benchX, seatH+0.014, sz, benchW, 0.028, 0.072, 0, 0, 0)
	}
	for s := 0; s < 4; s++ {
		frac := float64(s) / 3.0
		sy := seatH + 0.14 + frac*0.28
		sz := benchZ - benchD*0.36 - frac*0.12
		schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, benchX, sy, sz, benchW, 0.068, 0.026, -0.26, 0, 0)
	}

	// Roofed campus notice board on the right side (+X).
	nbX := w * 0.30
	nbW := w * 0.38
	nbZ := -d * 0.16
	postH := h * 0.90
	postHalf := nbW * 0.46

	// Two steel support posts with concrete/iron foot plates flush on y=0.
	for _, sx := range []float64{-1, 1} {
		px := nbX + sx*postHalf
		schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, px, 0.025, nbZ, 0.14, 0.05, 0.14, 0, 0, 0)
		bs.tubularSteel.AddCylinderBetween(pt(px, 0.05, nbZ), pt(px, postH, nbZ), 0.036, 0.036, 12, true, true)
	}

	// Framed corkboard display case.
	boardY := h * 0.58
	boardH := h * 0.44
	schlAddLocalBox(&bs.plywoodOak, ox, oz, yaw, nbX, boardY, nbZ, nbW*0.92, boardH, 0.08, 0, 0, 0)
	schlAddLocalBox(&bs.textbookOchre, ox, oz, yaw, nbX, boardY, nbZ+0.044, nbW*0.84, boardH*0.86, 0.016, 0, 0, 0)

	// Pinned colorful club/event flyers on the notice board.
	flyerCoords := [][2]float64{
		{-0.26, 0.16}, {0.02, 0.18}, {0.26, 0.14},
		{-0.22, -0.14}, {0.06, -0.12}, {0.25, -0.16},
	}
	for i, fc := range flyerCoords {
		fx := nbX + fc[0]*nbW
		fy := boardY + fc[1]*boardH
		bk := schlPickBookBuilder(bs, i)
		schlAddLocalBox(bk, ox, oz, yaw, fx, fy, nbZ+0.056, 0.16, 0.21, 0.006, 0, 0, rng.RangeF(-0.08, 0.08))
		bs.brassHardware.AddSphere(pt(fx, fy+0.085, nbZ+0.062), 0.009, 6, 8)
	}

	// Gabled protective canopy roof + warm overhead lamp bar.
	roofY := postH + 0.05
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, nbX, roofY, nbZ+0.08, nbW*1.16, 0.038, 0.36, 0.22, 0, 0)
	schlAddLocalBox(&bs.tubularSteel, ox, oz, yaw, nbX, roofY, nbZ-0.08, nbW*1.16, 0.038, 0.36, -0.22, 0, 0)
	schlAddLocalBox(&bs.brushedAlum, ox, oz, yaw, nbX, postH-0.03, nbZ+0.14, nbW*0.76, 0.030, 0.055, 0, 0, 0)
	schlAddLocalBox(&bs.clockLampGlow, ox, oz, yaw, nbX, postH-0.048, nbZ+0.14, nbW*0.70, 0.016, 0.040, 0, 0, 0)
}

// schlBuildClassroomInterior builds a complete curated classroom vignette combining a plank floor,
// front & window walls, chalkboard with wall clock, teacher lectern, 2x3 grid of student desks,
// bookshelf unit, and glowing ceiling light fixtures.
func schlBuildClassroomInterior(bs *schlBuilderSet, w, d, h float64, rng *schlRNG) {
	floorT := 0.08
	// Hardwood classroom floor slab resting flush on y=0.
	schlAddLocalBox(&bs.plywoodOak, 0, 0, 0, 0, floorT*0.5, 0, w, floorT, d, 0, 0, 0)

	// Front chalkboard wall (-Z edge) with wainscot trim and baseboard.
	wallT := 0.14
	frontZ := -d*0.5 + wallT*0.5
	schlAddLocalBox(&bs.textbookOchre, 0, 0, 0, 0, floorT+(h-floorT)*0.5, frontZ, w, h-floorT, wallT, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, 0, 0, 0, 0, floorT+0.42, frontZ+wallT*0.5+0.012, w-0.04, 0.84, 0.024, 0, 0, 0)

	// Left window wall (-X edge) with mullioned translucent windows and sill.
	leftX := -w*0.5 + wallT*0.5
	// Lower wall below window sill.
	sillH := 0.96
	schlAddLocalBox(&bs.textbookOchre, 0, 0, 0, leftX, floorT+(sillH-floorT)*0.5, 0, wallT, sillH-floorT, d, 0, 0, 0)
	schlAddLocalBox(&bs.plywoodOak, 0, 0, 0, leftX+0.04, sillH, 0, wallT+0.08, 0.04, d-0.12, 0, 0, 0)
	// Upper header beam above windows.
	winTop := h - 0.36
	schlAddLocalBox(&bs.textbookOchre, 0, 0, 0, leftX, winTop+(h-winTop)*0.5, 0, wallT, h-winTop, d, 0, 0, 0)
	// Window pillars, aluminum mullions, and glowing sunlit glass panes.
	for i := 0; i < 4; i++ {
		pz := -d*0.44 + float64(i)*(d*0.88/3.0)
		schlAddLocalBox(&bs.textbookOchre, 0, 0, 0, leftX, (sillH+winTop)*0.5, pz, wallT, winTop-sillH, 0.24, 0, 0, 0)
	}
	for i := 0; i < 3; i++ {
		wz := -d*0.44 + (float64(i)+0.5)*(d*0.88/3.0)
		baySpan := d*0.88/3.0 - 0.24
		// Aluminum window frame & center mullion.
		schlAddLocalBox(&bs.brushedAlum, 0, 0, 0, leftX, (sillH+winTop)*0.5, wz, 0.06, winTop-sillH, 0.04, 0, 0, 0)
		schlAddLocalBox(&bs.brushedAlum, 0, 0, 0, leftX, sillH+(winTop-sillH)*0.45, wz, 0.06, 0.04, baySpan, 0, 0, 0)
		// Translucent glass pane.
		schlAddLocalBox(&bs.labGlass, 0, 0, 0, leftX, (sillH+winTop)*0.5, wz, 0.02, winTop-sillH-0.06, baySpan-0.04, 0, 0, 0)
	}

	// Chalkboard + clock mounted against the front wall.
	schlBuildChalkboard(bs, 0, frontZ+wallT*0.5+0.12, 0, 3.60, 0.34, 2.25, rng)

	// Teacher lectern on podium in front of chalkboard.
	schlBuildTeacherLectern(bs, 0, frontZ+1.15, 0, 1.80, 1.25, 1.32, rng)

	// 2x3 grid of student desks facing the chalkboard (2 rows deep, 3 columns wide).
	colOffsets := []float64{-1.85, 0.0, 1.85}
	rowOffsets := []float64{0.35, 2.05}
	for _, rz := range rowOffsets {
		for _, cx := range colOffsets {
			jx := cx + rng.RangeF(-0.04, 0.04)
			jz := rz + rng.RangeF(-0.04, 0.04)
			jyaw := rng.RangeF(-0.04, 0.04)
			schlBuildStudentDesk(bs, jx, jz, jyaw, 0.72, 1.05, 0.78, rng)
		}
	}

	// Bookshelf unit placed along the right side of the classroom (+X).
	schlBuildBookshelfUnit(bs, w*0.5-0.36, 0.60, -math.Pi*0.5, 1.90, 0.44, 1.38, rng)

	// Twin suspended glowing ceiling light fixtures.
	lightY := h - 0.16
	for _, lx := range []float64{-w * 0.20, w * 0.20} {
		for _, lz := range []float64{-0.80, 1.50} {
			// Suspension rods.
			bs.brushedAlum.AddCylinderBetween([3]float64{lx, lightY + 0.03, lz - 0.55}, [3]float64{lx, h, lz - 0.55}, 0.008, 0.008, 6, true, true)
			bs.brushedAlum.AddCylinderBetween([3]float64{lx, lightY + 0.03, lz + 0.55}, [3]float64{lx, h, lz + 0.55}, 0.008, 0.008, 6, true, true)
			// Housing & glowing fluorescent diffuser.
			schlAddLocalBox(&bs.brushedAlum, 0, 0, 0, lx, lightY+0.025, lz, 0.22, 0.042, 1.45, 0, 0, 0)
			schlAddLocalBox(&bs.clockLampGlow, 0, 0, 0, lx, lightY-0.005, lz, 0.18, 0.024, 1.40, 0, 0, 0)
		}
	}
}

// BuildSchool generates a procedural classroom, lecture hall, or campus interior prop
// aligned flush to y = 0 with clean UVs, outward unit normals, tangents, and distinct PBR materials.
func BuildSchool(opts SchoolOptions) (*scenemodel.Built, SchoolReport, error) {
	norm, err := schlResolveOptions(opts)
	if err != nil {
		return nil, SchoolReport{}, err
	}

	rng := schlNewRNG(norm.seed)
	var bs schlBuilderSet

	switch norm.preset {
	case SchoolTypeStudentDesk:
		schlBuildStudentDesk(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeChalkboard:
		schlBuildChalkboard(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeTeacherLectern:
		schlBuildTeacherLectern(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeLockerRow:
		schlBuildLockerRow(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeScienceBench:
		schlBuildScienceBench(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeBookshelfUnit:
		schlBuildBookshelfUnit(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeCampusBench:
		schlBuildCampusBench(&bs, 0, 0, 0, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	case SchoolTypeClassroomInterior:
		schlBuildClassroomInterior(&bs, norm.defDims.Width, norm.defDims.Depth, norm.defDims.Height, rng)
	}

	sx := norm.width / norm.defDims.Width
	sy := norm.height / norm.defDims.Height
	sz := norm.depth / norm.defDims.Depth

	minY, _ := schlSetBoundsY(&bs)
	dy := 0.0
	if !math.IsInf(minY, 0) {
		dy = -minY * sy
	}
	for _, b := range schlAllBuilders(&bs) {
		b.ScaleShift(sx, sy, sz, dy)
	}

	pal := norm.palette
	type schlSlot struct {
		name         string
		builder      *schlMeshBuilder
		color        math3d.Vec4
		roughness    float32
		metallic     float32
		transmission float32
		ior          float32
		doubleSided  bool
		emissive     math3d.Vec3
	}

	slots := []schlSlot{
		{
			name:      "plywood_oak",
			builder:   &bs.plywoodOak,
			color:     pal.plywoodOak,
			roughness: 0.58,
			metallic:  0.02,
		},
		{
			name:      "tubular_steel",
			builder:   &bs.tubularSteel,
			color:     pal.tubularSteel,
			roughness: 0.38,
			metallic:  0.76,
		},
		{
			name:      "chalkboard_slate",
			builder:   &bs.chalkboardSlate,
			color:     pal.chalkboardSlate,
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "lab_resin",
			builder:   &bs.labResin,
			color:     pal.labResin,
			roughness: 0.36,
			metallic:  0.06,
		},
		{
			name:      "brushed_aluminum",
			builder:   &bs.brushedAlum,
			color:     pal.brushedAlum,
			roughness: 0.28,
			metallic:  0.88,
		},
		{
			name:      "brass_hardware",
			builder:   &bs.brassHardware,
			color:     pal.brassHardware,
			roughness: 0.24,
			metallic:  0.90,
		},
		{
			name:      "textbook_red",
			builder:   &bs.textbookRed,
			color:     pal.textbookRed,
			roughness: 0.72,
			metallic:  0.0,
		},
		{
			name:      "textbook_blue",
			builder:   &bs.textbookBlue,
			color:     pal.textbookBlue,
			roughness: 0.72,
			metallic:  0.0,
		},
		{
			name:      "textbook_ochre",
			builder:   &bs.textbookOchre,
			color:     pal.textbookOchre,
			roughness: 0.84,
			metallic:  0.0,
		},
		{
			name:         "lab_glass",
			builder:      &bs.labGlass,
			color:        pal.labGlass,
			roughness:    0.08,
			metallic:     0.05,
			transmission: 0.62,
			ior:          1.48,
			doubleSided:  true,
		},
		{
			name:      "clock_lamp_glow",
			builder:   &bs.clockLampGlow,
			color:     pal.clockLampBase,
			roughness: 0.16,
			metallic:  0.0,
			emissive:  pal.clockLampEmit,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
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
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, SchoolReport{}, fmt.Errorf("scene: school %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:         sl.name,
			BaseColor:    sl.color,
			Roughness:    sl.roughness,
			Metallic:     sl.metallic,
			Transmission: sl.transmission,
			IOR:          sl.ior,
			DoubleSided:  sl.doubleSided,
			Emissive:     sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, SchoolReport{}, fmt.Errorf("scene: school %q produced no geometry", norm.preset)
	}

	nodeName := "school_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, SchoolReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := SchoolReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildSchoolSceneDoc builds an NSGo Game v4 SceneDoc showcasing the generated school
// GLB asset under curated classroom or campus lighting with hero framing.
func BuildSchoolSceneDoc(glbRelPath string, report SchoolReport) *sceneformat.SceneDoc {
	_, pal, err := schlResolveStyle(report.Style)
	if err != nil {
		_, pal, _ = schlResolveStyle(DefaultSchoolStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(1.8, radius*2.55)

	az := 0.46
	el := 0.24
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.80, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := schlLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(120.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.72)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	pointInt := pal.pointInt

	modelID := "school_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    schlRoundF32(camX),
			Y:    schlRoundF32(camY),
			PosZ: schlRoundF32(camZ),
			RotX: schlRoundF32(camPitch),
			RotY: schlRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "window_key",
			Name: "Classroom Window Key Light",
			X:    schlRoundF32(cx - dist*0.72),
			Y:    schlRoundF32(cy + dist*0.88),
			PosZ: schlRoundF32(cz + dist*0.52),
			RotX: -0.62,
			RotY: -0.68,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "hallway_rim",
			Name: "Hallway Bounce Rim Light",
			X:    schlRoundF32(cx + dist*0.78),
			Y:    schlRoundF32(cy + dist*0.54),
			PosZ: schlRoundF32(cz - dist*0.64),
			RotX: -0.36,
			RotY: 2.34,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "ceiling_accent",
			Name: "Classroom Ceiling Lamp Accent",
			X:    schlRoundF32(cx),
			Y:    schlRoundF32(max(1.40, spanY*0.92)),
			PosZ: schlRoundF32(cz + spanZ*0.12),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.pointHex,
				Intensity: &pointInt,
				Range:     schlRoundF32(max(6.0, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "School " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "School & Campus - " + report.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.skyZenith,
				Horizon: pal.skyHorizon,
				Ground:  pal.skyGround,
			},
			AmbientColor:     pal.ambientHex,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.25,
				HeightDensity: fogDensity,
			},
			Tonemapping: "aces",
			Exposure:    &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildSchoolSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated school asset.
func BuildSchoolSceneYAML(glbRelPath string, report SchoolReport) ([]byte, error) {
	doc := BuildSchoolSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate school scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode school scene: %w", err)
	}
	return raw, nil
}

func schlLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(schlClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func schlRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
