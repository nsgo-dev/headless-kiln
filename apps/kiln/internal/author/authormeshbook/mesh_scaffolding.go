package authormeshbook

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mscfStyleSteel   = "steel"
	mscfStyleTimber  = "timber"
	mscfStyleBamboo  = "bamboo"
	mscfStyleRolling = "rolling"
	mscfStyleStage   = "stage"

	mscfMinBays   = 1
	mscfMaxBays   = 6
	mscfMinFloors = 1
	mscfMaxFloors = 6

	mscfDefaultBays        = 2
	mscfDefaultFloors      = 2
	mscfDefaultBayWidth    = 2.2
	mscfDefaultDepth       = 1.2
	mscfDefaultFloorHeight = 2.0

	mscfTubeSegs  = 8
	mscfWheelSegs = 12 // divisible by 4 so wheel bottom lands on Y=0 exactly
	mscfEps       = 1e-12
)

// MeshScaffoldingOptions configures BuildMeshScaffolding and WriteMeshScaffoldingGLB
// (procedural modular scaffolding generator for steel, timber, bamboo, rolling, and stage styles).
type MeshScaffoldingOptions struct {
	// Style selects the scaffolding style: "steel", "timber", "bamboo", "rolling", or "stage"
	// (default "steel").
	Style string
	// Bays is the horizontal bay count along X in [1, 6] (default 2).
	Bays int
	// Floors is the vertical tier count along Y in [1, 6] (default 2).
	Floors int
	// BayWidth is the width of one modular bay along X in metres (> 0, default 2.2).
	BayWidth float64
	// Depth is the platform depth along Z in metres (> 0, default 1.2).
	Depth float64
	// FloorHeight is the vertical height of one floor tier in metres (> 0, default 2.0).
	FloorHeight float64
	// Ladder adds a vertical climbing access ladder connecting all floors when true (default true).
	Ladder bool
	// Rails adds safety guardrails and toe-boards along outer deck edges when true (default true).
	Rails bool
	// FrameColor is the optional sRGB #RRGGBB hex base color of the structural frame material
	// (empty uses the style default).
	FrameColor string
	// PlankColor is the optional sRGB #RRGGBB hex base color of the deck plank material
	// (empty uses the style default).
	PlankColor string
	// Seed controls deterministic subtle plank variation (default 0).
	Seed int64
}

// DefaultMeshScaffoldingOptions returns the default procedural scaffolding options.
func DefaultMeshScaffoldingOptions() MeshScaffoldingOptions {
	return MeshScaffoldingOptions{
		Style:       mscfStyleSteel,
		Bays:        mscfDefaultBays,
		Floors:      mscfDefaultFloors,
		BayWidth:    mscfDefaultBayWidth,
		Depth:       mscfDefaultDepth,
		FloorHeight: mscfDefaultFloorHeight,
		Ladder:      true,
		Rails:       true,
		FrameColor:  "",
		PlankColor:  "",
		Seed:        0,
	}
}

// MeshScaffoldingReport summarizes a BuildMeshScaffolding or WriteMeshScaffoldingGLB run.
type MeshScaffoldingReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Bays        int        `json:"bays"`
	Floors      int        `json:"floors"`
	BayWidth    float64    `json:"bayWidth"`
	Depth       float64    `json:"depth"`
	FloorHeight float64    `json:"floorHeight"`
	Ladder      bool       `json:"ladder"`
	Rails       bool       `json:"rails"`
	FrameColor  string     `json:"frameColor"`
	PlankColor  string     `json:"plankColor"`
	Seed        int64      `json:"seed"`
	Materials   int        `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mscfStylePalette struct {
	frameHex       string
	plankHex       string
	accentHex      string
	frameRough     float32
	frameMetallic  float32
	plankRough     float32
	plankMetallic  float32
	accentRough    float32
	accentMetallic float32
	accentName     string
}

func mscfPaletteForStyle(style string) mscfStylePalette {
	switch style {
	case mscfStyleTimber:
		return mscfStylePalette{
			frameHex:       "#6e4f34",
			plankHex:       "#8b6845",
			accentHex:      "#9c8462",
			frameRough:     0.85,
			frameMetallic:  0.0,
			plankRough:     0.88,
			plankMetallic:  0.0,
			accentRough:    0.92,
			accentMetallic: 0.0,
			accentName:     "lashing",
		}
	case mscfStyleBamboo:
		return mscfStylePalette{
			frameHex:       "#7f9452",
			plankHex:       "#b89b6a",
			accentHex:      "#2e2a24",
			frameRough:     0.58,
			frameMetallic:  0.0,
			plankRough:     0.78,
			plankMetallic:  0.0,
			accentRough:    0.85,
			accentMetallic: 0.0,
			accentName:     "tie_nodes",
		}
	case mscfStyleRolling:
		return mscfStylePalette{
			frameHex:       "#3b6ea5",
			plankHex:       "#4e5358",
			accentHex:      "#d9532f",
			frameRough:     0.35,
			frameMetallic:  0.65,
			plankRough:     0.72,
			plankMetallic:  0.25,
			accentRough:    0.45,
			accentMetallic: 0.30,
			accentName:     "safety_hardware",
		}
	case mscfStyleStage:
		return mscfStylePalette{
			frameHex:       "#b8bec4",
			plankHex:       "#2c3035",
			accentHex:      "#d9a31e",
			frameRough:     0.28,
			frameMetallic:  0.88,
			plankRough:     0.68,
			plankMetallic:  0.15,
			accentRough:    0.40,
			accentMetallic: 0.40,
			accentName:     "safety_rail",
		}
	default: // steel
		return mscfStylePalette{
			frameHex:       "#7b848c",
			plankHex:       "#a68356",
			accentHex:      "#e0a81e",
			frameRough:     0.36,
			frameMetallic:  0.82,
			plankRough:     0.82,
			plankMetallic:  0.0,
			accentRough:    0.42,
			accentMetallic: 0.35,
			accentName:     "safety_rail",
		}
	}
}

func mscfIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mscfCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mscfCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mscfParseHexColor(raw, field string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return "#" + strings.ToLower(s[1:]), math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mscfNormalizeOptions(o *MeshScaffoldingOptions) (palette mscfStylePalette, frameCol, plankCol, accentCol math3d.Vec4, err error) {
	o.Style = strings.ToLower(strings.TrimSpace(o.Style))
	if o.Style == "" {
		o.Style = mscfStyleSteel
	}
	switch o.Style {
	case mscfStyleSteel, mscfStyleTimber, mscfStyleBamboo, mscfStyleRolling, mscfStyleStage:
	default:
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{},
			fmt.Errorf("gen mesh scaffolding: unknown style %q (want steel, timber, bamboo, rolling, or stage)", o.Style)
	}
	if o.Bays < mscfMinBays || o.Bays > mscfMaxBays {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{},
			fmt.Errorf("gen mesh scaffolding: bays must be in [%d, %d], got %d", mscfMinBays, mscfMaxBays, o.Bays)
	}
	if o.Floors < mscfMinFloors || o.Floors > mscfMaxFloors {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{},
			fmt.Errorf("gen mesh scaffolding: floors must be in [%d, %d], got %d", mscfMinFloors, mscfMaxFloors, o.Floors)
	}
	if !mscfIsFinite(o.BayWidth) || o.BayWidth <= 0 {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{},
			fmt.Errorf("gen mesh scaffolding: bay-width must be finite and > 0, got %v", o.BayWidth)
	}
	if !mscfIsFinite(o.Depth) || o.Depth <= 0 {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{},
			fmt.Errorf("gen mesh scaffolding: depth must be finite and > 0, got %v", o.Depth)
	}
	if !mscfIsFinite(o.FloorHeight) || o.FloorHeight <= 0 {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{},
			fmt.Errorf("gen mesh scaffolding: floor-height must be finite and > 0, got %v", o.FloorHeight)
	}

	palette = mscfPaletteForStyle(o.Style)
	if strings.TrimSpace(o.FrameColor) == "" {
		o.FrameColor = palette.frameHex
	}
	if strings.TrimSpace(o.PlankColor) == "" {
		o.PlankColor = palette.plankHex
	}
	o.FrameColor, frameCol, err = mscfParseHexColor(o.FrameColor, "frame-color")
	if err != nil {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	o.PlankColor, plankCol, err = mscfParseHexColor(o.PlankColor, "plank-color")
	if err != nil {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	_, accentCol, err = mscfParseHexColor(palette.accentHex, "accent-color")
	if err != nil {
		return mscfStylePalette{}, math3d.Vec4{}, math3d.Vec4{}, math3d.Vec4{}, err
	}
	return palette, frameCol, plankCol, accentCol, nil
}

// mscfRNG is a deterministic SplitMix64 generator for subtle plank variation.
type mscfRNG struct {
	state uint64
}

func mscfNewRNG(seed int64) *mscfRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mscfRNG{state: s}
}

func (r *mscfRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// signed returns a deterministic float64 in [-1, 1].
func (r *mscfRNG) Signed() float64 {
	u := float64(r.NextU64()>>11) / float64(1<<53)
	return u*2.0 - 1.0
}

type mscfVec3 struct {
	x, y, z float64
}

func mscfSub(a, b mscfVec3) mscfVec3 {
	return mscfVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mscfAdd(a, b mscfVec3) mscfVec3 {
	return mscfVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mscfScale(a mscfVec3, s float64) mscfVec3 {
	return mscfVec3{a.x * s, a.y * s, a.z * s}
}

func mscfCross(a, b mscfVec3) mscfVec3 {
	return mscfVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mscfNorm(v mscfVec3) (mscfVec3, bool) {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < mscfEps || !mscfIsFinite(l) {
		return mscfVec3{}, false
	}
	return mscfVec3{v.x / l, v.y / l, v.z / l}, true
}

func mscfBoxUV(p, n mscfVec3) math3d.Vec2 {
	ax, ay, az := math.Abs(n.x), math.Abs(n.y), math.Abs(n.z)
	var u, v float64
	switch {
	case ay >= ax && ay >= az:
		u, v = p.x, p.z
	case ax >= az:
		u, v = p.z, p.y
	default:
		u, v = p.x, p.y
	}
	return math3d.Vec2{
		X: mscfCleanZero32(float32(u)),
		Y: mscfCleanZero32(float32(v)),
	}
}

type mscfMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mscfMeshBuilder) AddVertex(p, n mscfVec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{
		X: mscfCleanZero32(float32(p.x)),
		Y: mscfCleanZero32(float32(p.y)),
		Z: mscfCleanZero32(float32(p.z)),
	})
	b.normals = append(b.normals, math3d.Vec3{
		X: mscfCleanZero32(float32(n.x)),
		Y: mscfCleanZero32(float32(n.y)),
		Z: mscfCleanZero32(float32(n.z)),
	})
	b.uvs = append(b.uvs, uv)
	return idx
}

func (b *mscfMeshBuilder) AddQuad(p0, p1, p2, p3 mscfVec3) {
	n, ok := mscfNorm(mscfCross(mscfSub(p1, p0), mscfSub(p2, p0)))
	if !ok {
		n, ok = mscfNorm(mscfCross(mscfSub(p2, p0), mscfSub(p3, p0)))
		if !ok {
			return
		}
	}
	v0 := b.AddVertex(p0, n, mscfBoxUV(p0, n))
	v1 := b.AddVertex(p1, n, mscfBoxUV(p1, n))
	v2 := b.AddVertex(p2, n, mscfBoxUV(p2, n))
	v3 := b.AddVertex(p3, n, mscfBoxUV(p3, n))
	b.indices = append(b.indices, v0, v1, v2, v0, v2, v3)
}

func (b *mscfMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < mscfEps || y1-y0 < mscfEps || z1-z0 < mscfEps {
		return
	}
	// +Z front
	b.AddQuad(mscfVec3{x0, y0, z1}, mscfVec3{x1, y0, z1}, mscfVec3{x1, y1, z1}, mscfVec3{x0, y1, z1})
	// -Z back
	b.AddQuad(mscfVec3{x1, y0, z0}, mscfVec3{x0, y0, z0}, mscfVec3{x0, y1, z0}, mscfVec3{x1, y1, z0})
	// +X right
	b.AddQuad(mscfVec3{x1, y0, z1}, mscfVec3{x1, y0, z0}, mscfVec3{x1, y1, z0}, mscfVec3{x1, y1, z1})
	// -X left
	b.AddQuad(mscfVec3{x0, y0, z0}, mscfVec3{x0, y0, z1}, mscfVec3{x0, y1, z1}, mscfVec3{x0, y1, z0})
	// +Y top
	b.AddQuad(mscfVec3{x0, y1, z1}, mscfVec3{x1, y1, z1}, mscfVec3{x1, y1, z0}, mscfVec3{x0, y1, z0})
	// -Y bottom
	b.AddQuad(mscfVec3{x0, y0, z0}, mscfVec3{x1, y0, z0}, mscfVec3{x1, y0, z1}, mscfVec3{x0, y0, z1})
}

// addOrientedBeam emits a closed rectangular prism along segment a -> c.
func (b *mscfMeshBuilder) AddOrientedBeam(a, c mscfVec3, halfW, halfH float64) {
	dir, ok := mscfNorm(mscfSub(c, a))
	if !ok || halfW <= mscfEps || halfH <= mscfEps {
		return
	}
	upRef := mscfVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.99 {
		upRef = mscfVec3{1, 0, 0}
	}
	right, ok := mscfNorm(mscfCross(upRef, dir))
	if !ok {
		return
	}
	up, ok := mscfNorm(mscfCross(dir, right))
	if !ok {
		return
	}
	rw := mscfScale(right, halfW)
	uh := mscfScale(up, halfH)

	a0 := mscfSub(mscfSub(a, rw), uh)
	a1 := mscfSub(mscfAdd(a, rw), uh)
	a2 := mscfAdd(mscfAdd(a, rw), uh)
	a3 := mscfAdd(mscfSub(a, rw), uh)

	b0 := mscfSub(mscfSub(c, rw), uh)
	b1 := mscfSub(mscfAdd(c, rw), uh)
	b2 := mscfAdd(mscfAdd(c, rw), uh)
	b3 := mscfAdd(mscfSub(c, rw), uh)

	// Start cap (-dir) and end cap (+dir)
	b.AddQuad(a1, a0, a3, a2)
	b.AddQuad(b0, b1, b2, b3)
	// Top (+up) and bottom (-up)
	b.AddQuad(b3, b2, a2, a3)
	b.AddQuad(a0, a1, b1, b0)
	// Right (+right) and left (-right)
	b.AddQuad(b1, a1, a2, b2)
	b.AddQuad(a0, b0, b3, a3)
}

// addTube emits a closed cylindrical tube with smooth outward radial normals along segment a -> c.
func (b *mscfMeshBuilder) AddTube(a, c mscfVec3, radius float64, segs int) {
	diff := mscfSub(c, a)
	length := math.Sqrt(diff.x*diff.x + diff.y*diff.y + diff.z*diff.z)
	if length < mscfEps || radius <= mscfEps {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := mscfScale(diff, 1.0/length)
	upRef := mscfVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.99 {
		upRef = mscfVec3{1, 0, 0}
	}
	right, ok := mscfNorm(mscfCross(upRef, dir))
	if !ok {
		return
	}
	up, ok := mscfNorm(mscfCross(dir, right))
	if !ok {
		return
	}

	// Side surface with smooth outward radial normals.
	ringA := make([]uint32, segs+1)
	ringB := make([]uint32, segs+1)
	circ := 2.0 * math.Pi * radius
	for i := 0; i <= segs; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mscfAdd(mscfScale(right, ct), mscfScale(up, st))
		pa := mscfAdd(a, mscfScale(rad, radius))
		pb := mscfAdd(c, mscfScale(rad, radius))
		u := float32(float64(i) / float64(segs) * circ)
		ringA[i] = b.AddVertex(pa, rad, math3d.Vec2{X: mscfCleanZero32(u), Y: 0})
		ringB[i] = b.AddVertex(pb, rad, math3d.Vec2{X: mscfCleanZero32(u), Y: mscfCleanZero32(float32(length))})
	}
	for i := 0; i < segs; i++ {
		b.indices = append(b.indices,
			ringA[i], ringA[i+1], ringB[i+1],
			ringA[i], ringB[i+1], ringB[i],
		)
	}

	// End caps with exact outward normals (-dir at a, +dir at c).
	negDir := mscfScale(dir, -1.0)
	centerA := b.AddVertex(a, negDir, math3d.Vec2{X: 0.5, Y: 0.5})
	centerB := b.AddVertex(c, dir, math3d.Vec2{X: 0.5, Y: 0.5})
	capA := make([]uint32, segs)
	capB := make([]uint32, segs)
	for i := range segs {
		theta := 2.0 * math.Pi * float64(i) / float64(segs)
		ct, st := math.Cos(theta), math.Sin(theta)
		rad := mscfAdd(mscfScale(right, ct), mscfScale(up, st))
		pa := mscfAdd(a, mscfScale(rad, radius))
		pb := mscfAdd(c, mscfScale(rad, radius))
		uv := math3d.Vec2{
			X: mscfCleanZero32(float32(0.5 + 0.5*ct)),
			Y: mscfCleanZero32(float32(0.5 + 0.5*st)),
		}
		capA[i] = b.AddVertex(pa, negDir, uv)
		capB[i] = b.AddVertex(pb, dir, uv)
	}
	for i := range segs {
		next := (i + 1) % segs
		// Start cap (-dir): (centerA, capA[next], capA[i])
		b.indices = append(b.indices, centerA, capA[next], capA[i])
		// End cap (+dir): (centerB, capB[i], capB[next])
		b.indices = append(b.indices, centerB, capB[i], capB[next])
	}
}

func (b *mscfMeshBuilder) Mesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.positions,
		Normals:   b.normals,
		UVs:       b.uvs,
		Indices:   b.indices,
	})
}

type mscfBuilders struct {
	frame  *mscfMeshBuilder
	planks *mscfMeshBuilder
	accent *mscfMeshBuilder
	rng    *mscfRNG
}

func mscfNewBuilders(seed int64) mscfBuilders {
	return mscfBuilders{
		frame:  &mscfMeshBuilder{},
		planks: &mscfMeshBuilder{},
		accent: &mscfMeshBuilder{},
		rng:    mscfNewRNG(seed),
	}
}

func mscfRailHeight(floorHeight float64) float64 {
	return min(1.05, floorHeight*0.85)
}

func mscfBayXs(bays int, bayWidth float64) []float64 {
	totalW := float64(bays) * bayWidth
	xMin := -totalW * 0.5
	xs := make([]float64, bays+1)
	for i := 0; i <= bays; i++ {
		xs[i] = xMin + float64(i)*bayWidth
	}
	return xs
}

// mscfLadderCenterX returns the X coordinate of the access ladder in the rightmost bay.
func mscfLadderCenterX(xs []float64, bayWidth float64) (centerX, halfW float64) {
	halfW = min(0.21, bayWidth*0.18)
	rightBayEnd := xs[len(xs)-1]
	offset := min(0.45, bayWidth*0.28)
	if offset < halfW+0.08 {
		offset = bayWidth * 0.5
	}
	return rightBayEnd - offset, halfW
}

// mscfEmitPlankDeck emits modular planks along X across each bay for one floor level.
func mscfEmitPlankDeck(
	b *mscfMeshBuilder,
	rng *mscfRNG,
	xs []float64,
	zMin, zMax, topY, plankThick, zInset, xOverhang, jitterThick, jitterY, jitterX float64,
	targetPlankWidth float64,
) {
	availZ := (zMax - zMin) - 2.0*zInset
	if availZ <= 0.05 {
		availZ = max(0.05, zMax-zMin)
		zInset = 0
	}
	gap := min(0.016, availZ*0.04)
	count := int(math.Round(availZ / targetPlankWidth))
	if count < 2 {
		count = 2
	}
	if count > 8 {
		count = 8
	}
	plankW := (availZ - gap*float64(count-1)) / float64(count)
	if plankW <= 0.02 {
		plankW = availZ / float64(count)
		gap = 0
	}

	for bi := 0; bi < len(xs)-1; bi++ {
		bx0 := xs[bi] - xOverhang
		bx1 := xs[bi+1] + xOverhang
		for pi := range count {
			pz0 := zMin + zInset + float64(pi)*(plankW+gap)
			pz1 := pz0 + plankW
			dt := rng.Signed() * jitterThick
			dy := rng.Signed() * jitterY
			dx0 := rng.Signed() * jitterX
			dx1 := rng.Signed() * jitterX
			thick := max(0.018, plankThick+dt)
			py1 := topY + dy
			py0 := max(0.01, py1-thick)
			b.AddBox(bx0+dx0, py0, pz0, bx1+dx1, py1, pz1)
		}
	}
}

// mscfEmitFrontRailWithGap emits a horizontal rail along z=zFront from xMin to xMax,
// leaving a clean ladder access gap when hasGap is true.
func mscfEmitFrontRailWithGap(
	emit func(x0, x1 float64),
	xMin, xMax, gapCenter, gapHalf float64,
	hasGap bool,
) {
	if !hasGap {
		emit(xMin, xMax)
		return
	}
	g0 := max(xMin, gapCenter-gapHalf)
	g1 := min(xMax, gapCenter+gapHalf)
	if g0-xMin > 0.06 {
		emit(xMin, g0)
	}
	if xMax-g1 > 0.06 {
		emit(g1, xMax)
	}
}

func mscfBuildSteel(mb mscfBuilders, opts MeshScaffoldingOptions) {
	xs := mscfBayXs(opts.Bays, opts.BayWidth)
	xMin, xMax := xs[0], xs[len(xs)-1]
	zMin, zMax := -opts.Depth*0.5, opts.Depth*0.5
	railH := mscfRailHeight(opts.FloorHeight)
	topDeckY := float64(opts.Floors) * opts.FloorHeight

	stdR := 0.024
	ledR := 0.020
	braceR := 0.015
	railR := 0.018
	plateH := 0.015
	plateHalf := 0.075
	baseTieY := min(0.18, opts.FloorHeight*0.2)

	topPostY := topDeckY + 0.14
	if opts.Rails {
		topPostY = topDeckY + railH + 0.06
	}

	// Base plates, jack-screw collars, and vertical tubular standards.
	for _, x := range xs {
		for _, z := range []float64{zMin, zMax} {
			mb.frame.AddBox(x-plateHalf, 0, z-plateHalf, x+plateHalf, plateH, z+plateHalf)
			mb.frame.AddTube(mscfVec3{x, plateH, z}, mscfVec3{x, baseTieY, z}, 0.032, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x, plateH, z}, mscfVec3{x, topPostY, z}, stdR, mscfTubeSegs)
		}
		// Base transom
		mb.frame.AddTube(mscfVec3{x, baseTieY, zMin}, mscfVec3{x, baseTieY, zMax}, ledR, mscfTubeSegs)
	}
	// Base front & back ledgers
	mb.frame.AddTube(mscfVec3{xMin, baseTieY, zMin}, mscfVec3{xMax, baseTieY, zMin}, ledR, mscfTubeSegs)
	mb.frame.AddTube(mscfVec3{xMin, baseTieY, zMax}, mscfVec3{xMax, baseTieY, zMax}, ledR, mscfTubeSegs)

	ladCX, ladHalfW := mscfLadderCenterX(xs, opts.BayWidth)
	gapHalf := ladHalfW + 0.10

	for f := 1; f <= opts.Floors; f++ {
		fy := float64(f) * opts.FloorHeight
		prevY := float64(f-1) * opts.FloorHeight
		if f == 1 {
			prevY = baseTieY
		}
		deckThick := 0.042
		ledgerY := fy - deckThick - ledR

		// Horizontal ledgers along X (front & back).
		mb.frame.AddTube(mscfVec3{xMin, ledgerY, zMin}, mscfVec3{xMax, ledgerY, zMin}, ledR, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xMin, ledgerY, zMax}, mscfVec3{xMax, ledgerY, zMax}, ledR, mscfTubeSegs)

		// Transoms along Z at each standard and mid-bay support.
		for bi, x := range xs {
			mb.frame.AddTube(mscfVec3{x, ledgerY, zMin}, mscfVec3{x, ledgerY, zMax}, ledR, mscfTubeSegs)
			if bi < opts.Bays {
				midX := (xs[bi] + xs[bi+1]) * 0.5
				mb.frame.AddTube(mscfVec3{midX, ledgerY, zMin}, mscfVec3{midX, ledgerY, zMax}, ledR*0.85, mscfTubeSegs)
			}
		}

		// X-diagonal cross-braces on back face per bay.
		for bi := range opts.Bays {
			x0, x1 := xs[bi], xs[bi+1]
			mb.frame.AddTube(mscfVec3{x0, prevY, zMin - stdR}, mscfVec3{x1, ledgerY, zMin - stdR}, braceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x1, prevY, zMin - stdR}, mscfVec3{x0, ledgerY, zMin - stdR}, braceR, mscfTubeSegs)
		}
		// End-face X-braces.
		for _, ex := range []float64{xMin, xMax} {
			sign := -1.0
			if ex == xMax {
				sign = 1.0
			}
			bx := ex + sign*stdR
			mb.frame.AddTube(mscfVec3{bx, prevY, zMin}, mscfVec3{bx, ledgerY, zMax}, braceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{bx, prevY, zMax}, mscfVec3{bx, ledgerY, zMin}, braceR, mscfTubeSegs)
		}

		// Planked walk deck.
		mscfEmitPlankDeck(mb.planks, mb.rng, xs, zMin, zMax, fy, deckThick, 0.04, 0.015, 0.004, 0.003, 0.012, 0.24)

		// Safety guardrails and toe-boards.
		if opts.Rails {
			toeH := min(0.14, railH*0.22)
			toeT := 0.022
			midY := fy + railH*0.5
			topY := fy + railH

			// Back rails + toe-board
			mb.accent.AddTube(mscfVec3{xMin, midY, zMin}, mscfVec3{xMax, midY, zMin}, railR, mscfTubeSegs)
			mb.accent.AddTube(mscfVec3{xMin, topY, zMin}, mscfVec3{xMax, topY, zMin}, railR, mscfTubeSegs)
			mb.accent.AddBox(xMin, fy, zMin-toeT*0.5, xMax, fy+toeH, zMin+toeT*0.5)

			// End rails + toe-boards
			for _, ex := range []float64{xMin, xMax} {
				mb.accent.AddTube(mscfVec3{ex, midY, zMin}, mscfVec3{ex, midY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddTube(mscfVec3{ex, topY, zMin}, mscfVec3{ex, topY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddBox(ex-toeT*0.5, fy, zMin, ex+toeT*0.5, fy+toeH, zMax)
			}

			// Front rails + toe-board (with ladder access gap when ladder enabled)
			mscfEmitFrontRailWithGap(func(a, b float64) {
				mb.accent.AddTube(mscfVec3{a, midY, zMax}, mscfVec3{b, midY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddTube(mscfVec3{a, topY, zMax}, mscfVec3{b, topY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddBox(a, fy, zMax-toeT*0.5, b, fy+toeH, zMax+toeT*0.5)
			}, xMin, xMax, ladCX, gapHalf, opts.Ladder)
		}
	}

	// Vertical climbing access ladder on front face.
	if opts.Ladder {
		lz := zMax + 0.09
		ladTop := topDeckY + 0.35
		if opts.Rails {
			ladTop = topDeckY + railH
		}
		xL := ladCX - ladHalfW
		xR := ladCX + ladHalfW
		mb.frame.AddTube(mscfVec3{xL, 0, lz}, mscfVec3{xL, ladTop, lz}, 0.018, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xR, 0, lz}, mscfVec3{xR, ladTop, lz}, 0.018, mscfTubeSegs)
		rungStep := 0.28
		for ry := 0.24; ry <= topDeckY-0.08; ry += rungStep {
			mb.frame.AddTube(mscfVec3{xL, ry, lz}, mscfVec3{xR, ry, lz}, 0.012, mscfTubeSegs)
		}
		// Standoff tie brackets at each floor.
		for f := 1; f <= opts.Floors; f++ {
			ty := float64(f)*opts.FloorHeight - 0.06
			mb.frame.AddTube(mscfVec3{xL, ty, zMax}, mscfVec3{xL, ty, lz}, 0.014, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{xR, ty, zMax}, mscfVec3{xR, ty, lz}, 0.014, mscfTubeSegs)
		}
	}
}

func mscfBuildTimber(mb mscfBuilders, opts MeshScaffoldingOptions) {
	xs := mscfBayXs(opts.Bays, opts.BayWidth)
	xMin, xMax := xs[0], xs[len(xs)-1]
	zMin, zMax := -opts.Depth*0.5, opts.Depth*0.5
	railH := mscfRailHeight(opts.FloorHeight)
	topDeckY := float64(opts.Floors) * opts.FloorHeight

	postHalf := 0.055
	beamHalf := 0.042
	braceHalf := 0.032
	sillH := 0.04
	sillHalf := 0.11
	overhang := 0.12

	topPostY := topDeckY + 0.18
	if opts.Rails {
		topPostY = topDeckY + railH + 0.08
	}

	// Timber sill pads at Y=0 and chunky square posts.
	for _, x := range xs {
		for _, z := range []float64{zMin, zMax} {
			mb.frame.AddBox(x-sillHalf, 0, z-sillHalf, x+sillHalf, sillH, z+sillHalf)
			mb.frame.AddBox(x-postHalf, sillH, z-postHalf, x+postHalf, topPostY, z+postHalf)
		}
	}

	ladCX, ladHalfW := mscfLadderCenterX(xs, opts.BayWidth)
	gapHalf := ladHalfW + 0.12

	for f := 1; f <= opts.Floors; f++ {
		fy := float64(f) * opts.FloorHeight
		prevY := float64(f-1) * opts.FloorHeight
		if f == 1 {
			prevY = sillH + 0.06
		}
		plankThick := 0.055
		ledgerY := fy - plankThick - beamHalf

		// Protruding horizontal timber ledgers along X.
		mb.frame.AddBox(xMin-overhang, ledgerY-beamHalf, zMin-beamHalf, xMax+overhang, ledgerY+beamHalf, zMin+beamHalf)
		mb.frame.AddBox(xMin-overhang, ledgerY-beamHalf, zMax-beamHalf, xMax+overhang, ledgerY+beamHalf, zMax+beamHalf)

		// Putlogs / transoms along Z with rope lashings at post joints.
		for bi, x := range xs {
			mb.frame.AddBox(x-beamHalf, ledgerY-beamHalf, zMin-overhang, x+beamHalf, ledgerY+beamHalf, zMax+overhang)
			// Rope lashing wraps around post-ledger joints.
			for _, z := range []float64{zMin, zMax} {
				wrap := postHalf + 0.018
				mb.accent.AddBox(x-wrap, ledgerY-beamHalf-0.025, z-wrap, x+wrap, ledgerY+beamHalf+0.025, z+wrap)
			}
			if bi < opts.Bays {
				midX := (xs[bi] + xs[bi+1]) * 0.5
				mb.frame.AddBox(midX-beamHalf*0.8, ledgerY-beamHalf*0.8, zMin-0.04, midX+beamHalf*0.8, ledgerY+beamHalf*0.8, zMax+0.04)
			}
		}

		// Diagonal timber braces on back face and ends.
		for bi := range opts.Bays {
			x0, x1 := xs[bi], xs[bi+1]
			bz := zMin - postHalf - braceHalf*0.6
			mb.frame.AddOrientedBeam(mscfVec3{x0, prevY, bz}, mscfVec3{x1, ledgerY, bz}, braceHalf, braceHalf)
			mb.frame.AddOrientedBeam(mscfVec3{x1, prevY, bz}, mscfVec3{x0, ledgerY, bz}, braceHalf, braceHalf)
		}
		for _, ex := range []float64{xMin, xMax} {
			sign := -1.0
			if ex == xMax {
				sign = 1.0
			}
			bx := ex + sign*(postHalf+braceHalf*0.6)
			mb.frame.AddOrientedBeam(mscfVec3{bx, prevY, zMin}, mscfVec3{bx, ledgerY, zMax}, braceHalf, braceHalf)
			mb.frame.AddOrientedBeam(mscfVec3{bx, prevY, zMax}, mscfVec3{bx, ledgerY, zMin}, braceHalf, braceHalf)
		}

		// Rough timber plank catwalks.
		mscfEmitPlankDeck(mb.planks, mb.rng, xs, zMin, zMax, fy, plankThick, 0.06, 0.04, 0.008, 0.005, 0.028, 0.26)

		// Timber guardrails and toe-boards.
		if opts.Rails {
			toeH := min(0.15, railH*0.22)
			railThick := 0.032
			midY := fy + railH*0.5
			topY := fy + railH

			// Back rails + toe-board
			mb.frame.AddBox(xMin-0.06, midY-railThick, zMin-railThick, xMax+0.06, midY+railThick, zMin+railThick)
			mb.frame.AddBox(xMin-0.06, topY-railThick, zMin-railThick, xMax+0.06, topY+railThick, zMin+railThick)
			mb.planks.AddBox(xMin, fy, zMin-0.02, xMax, fy+toeH, zMin+0.02)

			// End rails + toe-boards
			for _, ex := range []float64{xMin, xMax} {
				mb.frame.AddBox(ex-railThick, midY-railThick, zMin-0.06, ex+railThick, midY+railThick, zMax+0.06)
				mb.frame.AddBox(ex-railThick, topY-railThick, zMin-0.06, ex+railThick, topY+railThick, zMax+0.06)
				mb.planks.AddBox(ex-0.02, fy, zMin, ex+0.02, fy+toeH, zMax)
			}

			// Front rails + toe-board with ladder access gap
			mscfEmitFrontRailWithGap(func(a, b float64) {
				mb.frame.AddBox(a, midY-railThick, zMax-railThick, b, midY+railThick, zMax+railThick)
				mb.frame.AddBox(a, topY-railThick, zMax-railThick, b, topY+railThick, zMax+railThick)
				mb.planks.AddBox(a, fy, zMax-0.02, b, fy+toeH, zMax+0.02)
			}, xMin, xMax, ladCX, gapHalf, opts.Ladder)

			// Rope lashings at top guardrail corners.
			for _, x := range xs {
				for _, z := range []float64{zMin, zMax} {
					wrap := postHalf + 0.015
					mb.accent.AddBox(x-wrap, topY-0.045, z-wrap, x+wrap, topY+0.045, z+wrap)
				}
			}
		}
	}

	// Wooden rung ladder.
	if opts.Ladder {
		lz := zMax + postHalf + 0.09
		ladTop := topDeckY + 0.35
		if opts.Rails {
			ladTop = topDeckY + railH
		}
		xL := ladCX - ladHalfW
		xR := ladCX + ladHalfW
		mb.frame.AddBox(xL-0.028, 0, lz-0.036, xL+0.028, ladTop, lz+0.036)
		mb.frame.AddBox(xR-0.028, 0, lz-0.036, xR+0.028, ladTop, lz+0.036)
		for ry := 0.26; ry <= topDeckY-0.08; ry += 0.30 {
			mb.frame.AddBox(xL-0.01, ry-0.02, lz-0.02, xR+0.01, ry+0.02, lz+0.02)
		}
		for f := 1; f <= opts.Floors; f++ {
			ty := float64(f)*opts.FloorHeight - 0.07
			mb.accent.AddBox(xL-0.038, ty-0.035, zMax-0.02, xL+0.038, ty+0.035, lz+0.042)
			mb.accent.AddBox(xR-0.038, ty-0.035, zMax-0.02, xR+0.038, ty+0.035, lz+0.042)
		}
	}
}

func mscfBuildBamboo(mb mscfBuilders, opts MeshScaffoldingOptions) {
	xs := mscfBayXs(opts.Bays, opts.BayWidth)
	xMin, xMax := xs[0], xs[len(xs)-1]
	zMin, zMax := -opts.Depth*0.5, opts.Depth*0.5
	railH := mscfRailHeight(opts.FloorHeight)
	topDeckY := float64(opts.Floors) * opts.FloorHeight

	poleR := 0.025
	ledgerR := 0.021
	braceR := 0.018
	nodeR := 0.030
	tieR := 0.034
	overhang := 0.14
	baseTieY := min(0.22, opts.FloorHeight*0.22)

	topPostY := topDeckY + 0.20
	if opts.Rails {
		topPostY = topDeckY + railH + 0.10
	}

	// Vertical bamboo poles grounded at Y=0 with periodic bamboo culm node rings.
	for _, x := range xs {
		for _, z := range []float64{zMin, zMax} {
			mb.frame.AddTube(mscfVec3{x, 0, z}, mscfVec3{x, topPostY, z}, poleR, mscfTubeSegs)
			for ny := 0.42; ny < topPostY-0.12; ny += 0.45 {
				mb.frame.AddTube(mscfVec3{x, ny - 0.009, z}, mscfVec3{x, ny + 0.009, z}, nodeR, mscfTubeSegs)
			}
			// Base tie-node.
			mb.accent.AddTube(mscfVec3{x, baseTieY - 0.03, z}, mscfVec3{x, baseTieY + 0.03, z}, tieR, mscfTubeSegs)
		}
		mb.frame.AddTube(mscfVec3{x, baseTieY, zMin - overhang*0.6}, mscfVec3{x, baseTieY, zMax + overhang*0.6}, ledgerR, mscfTubeSegs)
	}
	mb.frame.AddTube(mscfVec3{xMin - overhang, baseTieY, zMin}, mscfVec3{xMax + overhang, baseTieY, zMin}, ledgerR, mscfTubeSegs)
	mb.frame.AddTube(mscfVec3{xMin - overhang, baseTieY, zMax}, mscfVec3{xMax + overhang, baseTieY, zMax}, ledgerR, mscfTubeSegs)

	ladCX, ladHalfW := mscfLadderCenterX(xs, opts.BayWidth)
	gapHalf := ladHalfW + 0.10

	for f := 1; f <= opts.Floors; f++ {
		fy := float64(f) * opts.FloorHeight
		prevY := float64(f-1) * opts.FloorHeight
		if f == 1 {
			prevY = baseTieY
		}
		plankThick := 0.034
		ledgerY := fy - plankThick - ledgerR

		// Double bamboo ledger poles along X (authentic HK lashed grid).
		mb.frame.AddTube(mscfVec3{xMin - overhang, ledgerY, zMin}, mscfVec3{xMax + overhang, ledgerY, zMin}, ledgerR, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xMin - overhang, ledgerY, zMax}, mscfVec3{xMax + overhang, ledgerY, zMax}, ledgerR, mscfTubeSegs)
		midTierY := (prevY + ledgerY) * 0.5
		mb.frame.AddTube(mscfVec3{xMin - overhang*0.5, midTierY, zMin - poleR}, mscfVec3{xMax + overhang*0.5, midTierY, zMin - poleR}, braceR, mscfTubeSegs)

		// Bamboo transoms + dark nylon/hemp tie-nodes at every standard joint.
		for bi, x := range xs {
			mb.frame.AddTube(mscfVec3{x, ledgerY, zMin - overhang*0.6}, mscfVec3{x, ledgerY, zMax + overhang*0.6}, ledgerR, mscfTubeSegs)
			for _, z := range []float64{zMin, zMax} {
				mb.accent.AddTube(mscfVec3{x, ledgerY - 0.035, z}, mscfVec3{x, ledgerY + 0.035, z}, tieR, mscfTubeSegs)
			}
			mb.accent.AddTube(mscfVec3{x, midTierY - 0.025, zMin}, mscfVec3{x, midTierY + 0.025, zMin}, tieR*0.92, mscfTubeSegs)
			if bi < opts.Bays {
				midX := (xs[bi] + xs[bi+1]) * 0.5
				mb.frame.AddTube(mscfVec3{midX, ledgerY, zMin - 0.04}, mscfVec3{midX, ledgerY, zMax + 0.04}, ledgerR*0.85, mscfTubeSegs)
			}
		}

		// Diagonal bamboo lattice braces across back and ends.
		for bi := range opts.Bays {
			x0, x1 := xs[bi], xs[bi+1]
			bz := zMin - poleR - braceR*0.6
			mb.frame.AddTube(mscfVec3{x0, prevY, bz}, mscfVec3{x1, ledgerY, bz}, braceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x1, prevY, bz}, mscfVec3{x0, ledgerY, bz}, braceR, mscfTubeSegs)
			// Center X tie-node.
			cx := (x0 + x1) * 0.5
			cy := (prevY + ledgerY) * 0.5
			mb.accent.AddBox(cx-0.03, cy-0.03, bz-0.03, cx+0.03, cy+0.03, bz+0.03)
		}
		for _, ex := range []float64{xMin, xMax} {
			sign := -1.0
			if ex == xMax {
				sign = 1.0
			}
			bx := ex + sign*(poleR+braceR*0.6)
			mb.frame.AddTube(mscfVec3{bx, prevY, zMin}, mscfVec3{bx, ledgerY, zMax}, braceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{bx, prevY, zMax}, mscfVec3{bx, ledgerY, zMin}, braceR, mscfTubeSegs)
		}

		// Narrow lashed plank walkways.
		mscfEmitPlankDeck(mb.planks, mb.rng, xs, zMin, zMax, fy, plankThick, 0.09, 0.025, 0.005, 0.004, 0.018, 0.28)

		// Bamboo safety guardrails.
		if opts.Rails {
			midY := fy + railH*0.5
			topY := fy + railH
			mb.frame.AddTube(mscfVec3{xMin - overhang*0.5, midY, zMin}, mscfVec3{xMax + overhang*0.5, midY, zMin}, braceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{xMin - overhang*0.5, topY, zMin}, mscfVec3{xMax + overhang*0.5, topY, zMin}, braceR, mscfTubeSegs)
			for _, ex := range []float64{xMin, xMax} {
				mb.frame.AddTube(mscfVec3{ex, midY, zMin - 0.05}, mscfVec3{ex, midY, zMax + 0.05}, braceR, mscfTubeSegs)
				mb.frame.AddTube(mscfVec3{ex, topY, zMin - 0.05}, mscfVec3{ex, topY, zMax + 0.05}, braceR, mscfTubeSegs)
			}
			mscfEmitFrontRailWithGap(func(a, b float64) {
				mb.frame.AddTube(mscfVec3{a, midY, zMax}, mscfVec3{b, midY, zMax}, braceR, mscfTubeSegs)
				mb.frame.AddTube(mscfVec3{a, topY, zMax}, mscfVec3{b, topY, zMax}, braceR, mscfTubeSegs)
			}, xMin, xMax, ladCX, gapHalf, opts.Ladder)
			for _, x := range xs {
				for _, z := range []float64{zMin, zMax} {
					mb.accent.AddTube(mscfVec3{x, topY - 0.025, z}, mscfVec3{x, topY + 0.025, z}, tieR*0.92, mscfTubeSegs)
				}
			}
		}
	}

	// Lashed bamboo ladder.
	if opts.Ladder {
		lz := zMax + 0.09
		ladTop := topDeckY + 0.35
		if opts.Rails {
			ladTop = topDeckY + railH
		}
		xL := ladCX - ladHalfW
		xR := ladCX + ladHalfW
		mb.frame.AddTube(mscfVec3{xL, 0, lz}, mscfVec3{xL, ladTop, lz}, 0.020, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xR, 0, lz}, mscfVec3{xR, ladTop, lz}, 0.020, mscfTubeSegs)
		for ry := 0.25; ry <= topDeckY-0.08; ry += 0.28 {
			mb.frame.AddTube(mscfVec3{xL - 0.02, ry, lz}, mscfVec3{xR + 0.02, ry, lz}, 0.014, mscfTubeSegs)
			mb.accent.AddBox(xL-0.024, ry-0.02, lz-0.024, xL+0.024, ry+0.02, lz+0.024)
			mb.accent.AddBox(xR-0.024, ry-0.02, lz-0.024, xR+0.024, ry+0.02, lz+0.024)
		}
		for f := 1; f <= opts.Floors; f++ {
			ty := float64(f)*opts.FloorHeight - 0.06
			mb.frame.AddTube(mscfVec3{xL, ty, zMax}, mscfVec3{xL, ty, lz}, 0.014, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{xR, ty, zMax}, mscfVec3{xR, ty, lz}, 0.014, mscfTubeSegs)
		}
	}
}

func mscfBuildRolling(mb mscfBuilders, opts MeshScaffoldingOptions) {
	xs := mscfBayXs(opts.Bays, opts.BayWidth)
	xMin, xMax := xs[0], xs[len(xs)-1]
	zMin, zMax := -opts.Depth*0.5, opts.Depth*0.5
	railH := mscfRailHeight(opts.FloorHeight)
	topDeckY := float64(opts.Floors) * opts.FloorHeight

	wheelR := 0.075
	wheelHalfW := 0.022
	casterTopY := wheelR*2.0 + 0.05 // 0.20m
	baseFrameY := casterTopY + 0.03
	stdR := 0.022
	ledR := 0.018
	braceR := 0.014
	railR := 0.018

	topPostY := topDeckY + 0.12
	if opts.Rails {
		topPostY = topDeckY + railH + 0.05
	}

	// Caster wheels (resting precisely at Y=0) + fork yokes + brake tabs + vertical standards.
	for _, x := range xs {
		for _, z := range []float64{zMin, zMax} {
			// Cylindrical wheel with axis along Z so bottom vertex lands at Y = wheelR - wheelR = 0.0.
			mb.accent.AddTube(
				mscfVec3{x, wheelR, z - wheelHalfW},
				mscfVec3{x, wheelR, z + wheelHalfW},
				wheelR, mscfWheelSegs,
			)
			// Wheel hub axle.
			mb.frame.AddTube(
				mscfVec3{x, wheelR, z - wheelHalfW - 0.012},
				mscfVec3{x, wheelR, z + wheelHalfW + 0.012},
				0.014, mscfTubeSegs,
			)
			// Fork yoke legs + swivel top plate.
			mb.frame.AddBox(x-0.024, wheelR, z-wheelHalfW-0.012, x+0.024, casterTopY, z-wheelHalfW-0.002)
			mb.frame.AddBox(x-0.024, wheelR, z+wheelHalfW+0.002, x+0.024, casterTopY, z+wheelHalfW+0.012)
			mb.frame.AddBox(x-0.042, casterTopY-0.016, z-0.042, x+0.042, casterTopY, z+0.042)
			// Lockable foot brake tab.
			mb.accent.AddBox(x+0.025, wheelR+0.03, z-0.016, x+0.075, wheelR+0.048, z+0.016)
			// Vertical tubular standard.
			mb.frame.AddTube(mscfVec3{x, casterTopY, z}, mscfVec3{x, topPostY, z}, stdR, mscfTubeSegs)
		}
		mb.frame.AddTube(mscfVec3{x, baseFrameY, zMin}, mscfVec3{x, baseFrameY, zMax}, ledR, mscfTubeSegs)
	}
	mb.frame.AddTube(mscfVec3{xMin, baseFrameY, zMin}, mscfVec3{xMax, baseFrameY, zMin}, ledR, mscfTubeSegs)
	mb.frame.AddTube(mscfVec3{xMin, baseFrameY, zMax}, mscfVec3{xMax, baseFrameY, zMax}, ledR, mscfTubeSegs)

	ladCX, ladHalfW := mscfLadderCenterX(xs, opts.BayWidth)
	gapHalf := ladHalfW + 0.10

	for f := 1; f <= opts.Floors; f++ {
		fy := float64(f) * opts.FloorHeight
		prevY := float64(f-1) * opts.FloorHeight
		if f == 1 {
			prevY = baseFrameY
		}
		deckThick := 0.040
		ledgerY := fy - deckThick - ledR

		// Perimeter frame tubes.
		mb.frame.AddTube(mscfVec3{xMin, ledgerY, zMin}, mscfVec3{xMax, ledgerY, zMin}, ledR, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xMin, ledgerY, zMax}, mscfVec3{xMax, ledgerY, zMax}, ledR, mscfTubeSegs)
		for _, x := range xs {
			mb.frame.AddTube(mscfVec3{x, ledgerY, zMin}, mscfVec3{x, ledgerY, zMax}, ledR, mscfTubeSegs)
		}

		// Diagonal stiffening braces on back and ends.
		for bi := range opts.Bays {
			x0, x1 := xs[bi], xs[bi+1]
			mb.frame.AddTube(mscfVec3{x0, prevY, zMin - stdR}, mscfVec3{x1, ledgerY, zMin - stdR}, braceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x1, prevY, zMin - stdR}, mscfVec3{x0, ledgerY, zMin - stdR}, braceR, mscfTubeSegs)
		}
		for _, ex := range []float64{xMin, xMax} {
			sign := -1.0
			if ex == xMax {
				sign = 1.0
			}
			bx := ex + sign*stdR
			mb.frame.AddTube(mscfVec3{bx, prevY, zMin}, mscfVec3{bx, ledgerY, zMax}, braceR, mscfTubeSegs)
		}

		// Modular deck panels.
		mscfEmitPlankDeck(mb.planks, mb.rng, xs, zMin, zMax, fy, deckThick, 0.03, 0.0, 0.002, 0.002, 0.004, 0.42)

		// Wrap-around safety guardrails and kick-plates.
		if opts.Rails {
			toeH := min(0.14, railH*0.22)
			toeT := 0.020
			midY := fy + railH*0.5
			topY := fy + railH

			mb.accent.AddTube(mscfVec3{xMin, midY, zMin}, mscfVec3{xMax, midY, zMin}, railR, mscfTubeSegs)
			mb.accent.AddTube(mscfVec3{xMin, topY, zMin}, mscfVec3{xMax, topY, zMin}, railR, mscfTubeSegs)
			mb.accent.AddBox(xMin, fy, zMin-toeT*0.5, xMax, fy+toeH, zMin+toeT*0.5)

			for _, ex := range []float64{xMin, xMax} {
				mb.accent.AddTube(mscfVec3{ex, midY, zMin}, mscfVec3{ex, midY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddTube(mscfVec3{ex, topY, zMin}, mscfVec3{ex, topY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddBox(ex-toeT*0.5, fy, zMin, ex+toeT*0.5, fy+toeH, zMax)
			}

			mscfEmitFrontRailWithGap(func(a, b float64) {
				mb.accent.AddTube(mscfVec3{a, midY, zMax}, mscfVec3{b, midY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddTube(mscfVec3{a, topY, zMax}, mscfVec3{b, topY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddBox(a, fy, zMax-toeT*0.5, b, fy+toeH, zMax+toeT*0.5)
			}, xMin, xMax, ladCX, gapHalf, opts.Ladder)
		}
	}

	// Climbing access ladder (starts from base frame height so casters stay clear of ground).
	if opts.Ladder {
		lz := zMax + 0.08
		ladTop := topDeckY + 0.30
		if opts.Rails {
			ladTop = topDeckY + railH
		}
		xL := ladCX - ladHalfW
		xR := ladCX + ladHalfW
		mb.frame.AddTube(mscfVec3{xL, baseFrameY, lz}, mscfVec3{xL, ladTop, lz}, 0.017, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xR, baseFrameY, lz}, mscfVec3{xR, ladTop, lz}, 0.017, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xL, baseFrameY, zMax}, mscfVec3{xL, baseFrameY, lz}, 0.014, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xR, baseFrameY, zMax}, mscfVec3{xR, baseFrameY, lz}, 0.014, mscfTubeSegs)
		for ry := baseFrameY + 0.24; ry <= topDeckY-0.08; ry += 0.28 {
			mb.frame.AddTube(mscfVec3{xL, ry, lz}, mscfVec3{xR, ry, lz}, 0.012, mscfTubeSegs)
		}
		for f := 1; f <= opts.Floors; f++ {
			ty := float64(f)*opts.FloorHeight - 0.06
			mb.frame.AddTube(mscfVec3{xL, ty, zMax}, mscfVec3{xL, ty, lz}, 0.014, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{xR, ty, zMax}, mscfVec3{xR, ty, lz}, 0.014, mscfTubeSegs)
		}
	}
}

// mscfEmitTriangularTrussColumn emits a 3-chord vertical triangular truss column with zig-zag web lacing.
func mscfEmitTriangularTrussColumn(b *mscfMeshBuilder, cx, cz, y0, y1, radius, chordR, laceR float64) {
	if y1-y0 < 0.05 {
		return
	}
	var pts [3][2]float64
	for i := range 3 {
		ang := -math.Pi/2.0 + float64(i)*2.0*math.Pi/3.0
		pts[i] = [2]float64{cx + radius*math.Cos(ang), cz + radius*math.Sin(ang)}
		b.AddTube(mscfVec3{pts[i][0], y0, pts[i][1]}, mscfVec3{pts[i][0], y1, pts[i][1]}, chordR, mscfTubeSegs)
	}
	// Horizontal ring ties at bottom & top.
	for _, y := range []float64{y0 + 0.04, y1 - 0.04} {
		for i := range 3 {
			j := (i + 1) % 3
			b.AddTube(mscfVec3{pts[i][0], y, pts[i][1]}, mscfVec3{pts[j][0], y, pts[j][1]}, laceR, mscfTubeSegs)
		}
	}
	// Zig-zag diagonal web lacing on all 3 faces.
	step := min(0.32, (y1-y0)/3.0)
	if step < 0.08 {
		step = 0.08
	}
	nSeg := int(math.Max(1, math.Round((y1-y0)/step)))
	dy := (y1 - y0) / float64(nSeg)
	for s := range nSeg {
		ya := y0 + float64(s)*dy
		yb := ya + dy
		for i := range 3 {
			j := (i + 1) % 3
			if s%2 == 0 {
				b.AddTube(mscfVec3{pts[i][0], ya, pts[i][1]}, mscfVec3{pts[j][0], yb, pts[j][1]}, laceR, mscfTubeSegs)
			} else {
				b.AddTube(mscfVec3{pts[j][0], ya, pts[j][1]}, mscfVec3{pts[i][0], yb, pts[i][1]}, laceR, mscfTubeSegs)
			}
		}
	}
}

// mscfEmitTrussGirderX emits a horizontal 2-chord web truss girder along X at constant Z.
func mscfEmitTrussGirderX(b *mscfMeshBuilder, x0, x1, yBot, yTop, z, chordR, laceR float64) {
	if x1-x0 < 0.05 {
		return
	}
	b.AddTube(mscfVec3{x0, yBot, z}, mscfVec3{x1, yBot, z}, chordR, mscfTubeSegs)
	b.AddTube(mscfVec3{x0, yTop, z}, mscfVec3{x1, yTop, z}, chordR, mscfTubeSegs)
	nSeg := int(math.Max(2, math.Round((x1-x0)/0.32)))
	dx := (x1 - x0) / float64(nSeg)
	for s := range nSeg {
		xa := x0 + float64(s)*dx
		xb := xa + dx
		if s%2 == 0 {
			b.AddTube(mscfVec3{xa, yBot, z}, mscfVec3{xb, yTop, z}, laceR, mscfTubeSegs)
		} else {
			b.AddTube(mscfVec3{xa, yTop, z}, mscfVec3{xb, yBot, z}, laceR, mscfTubeSegs)
		}
	}
}

func mscfBuildStage(mb mscfBuilders, opts MeshScaffoldingOptions) {
	xs := mscfBayXs(opts.Bays, opts.BayWidth)
	xMin, xMax := xs[0], xs[len(xs)-1]
	zMin, zMax := -opts.Depth*0.5, opts.Depth*0.5
	railH := mscfRailHeight(opts.FloorHeight)
	topDeckY := float64(opts.Floors) * opts.FloorHeight

	plateH := 0.025
	plateHalf := 0.17
	trussR := min(0.10, min(opts.BayWidth, opts.Depth)*0.12)
	chordR := 0.017
	laceR := 0.010
	girderH := min(0.22, opts.FloorHeight*0.20)
	railR := 0.019

	topPostY := topDeckY + 0.16
	if opts.Rails {
		topPostY = topDeckY + railH + 0.06
	}

	// Heavy base plates at Y=0 and vertical triangular steel truss columns.
	for _, x := range xs {
		for _, z := range []float64{zMin, zMax} {
			mb.frame.AddBox(x-plateHalf, 0, z-plateHalf, x+plateHalf, plateH, z+plateHalf)
			mscfEmitTriangularTrussColumn(mb.frame, x, z, plateH, topPostY, trussR, chordR, laceR)
		}
	}

	ladCX, ladHalfW := mscfLadderCenterX(xs, opts.BayWidth)
	gapHalf := ladHalfW + 0.10

	for f := 1; f <= opts.Floors; f++ {
		fy := float64(f) * opts.FloorHeight
		deckThick := 0.055
		gTop := fy - deckThick - chordR
		gBot := max(plateH+0.04, gTop-girderH)

		// Horizontal truss girders along X (front & back).
		for bi := range opts.Bays {
			mscfEmitTrussGirderX(mb.frame, xs[bi], xs[bi+1], gBot, gTop, zMin, chordR, laceR)
			mscfEmitTrussGirderX(mb.frame, xs[bi], xs[bi+1], gBot, gTop, zMax, chordR, laceR)
		}
		// Cross-girders along Z at each column.
		for _, x := range xs {
			mb.frame.AddTube(mscfVec3{x, gBot, zMin}, mscfVec3{x, gBot, zMax}, chordR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x, gTop, zMin}, mscfVec3{x, gTop, zMax}, chordR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x, gBot, zMin}, mscfVec3{x, gTop, zMax}, laceR, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{x, gTop, zMin}, mscfVec3{x, gBot, zMax}, laceR, mscfTubeSegs)
		}

		// Elevated heavy-duty modular stage deck panels.
		mscfEmitPlankDeck(mb.planks, mb.rng, xs, zMin, zMax, fy, deckThick, 0.02, 0.0, 0.002, 0.002, 0.003, 0.55)

		// Industrial hazard-yellow guardrails + kick-plates.
		if opts.Rails {
			toeH := min(0.15, railH*0.22)
			toeT := 0.024
			midY := fy + railH*0.5
			topY := fy + railH

			mb.accent.AddTube(mscfVec3{xMin, midY, zMin}, mscfVec3{xMax, midY, zMin}, railR, mscfTubeSegs)
			mb.accent.AddTube(mscfVec3{xMin, topY, zMin}, mscfVec3{xMax, topY, zMin}, railR, mscfTubeSegs)
			mb.accent.AddBox(xMin, fy, zMin-toeT*0.5, xMax, fy+toeH, zMin+toeT*0.5)

			for _, ex := range []float64{xMin, xMax} {
				mb.accent.AddTube(mscfVec3{ex, midY, zMin}, mscfVec3{ex, midY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddTube(mscfVec3{ex, topY, zMin}, mscfVec3{ex, topY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddBox(ex-toeT*0.5, fy, zMin, ex+toeT*0.5, fy+toeH, zMax)
			}

			mscfEmitFrontRailWithGap(func(a, b float64) {
				mb.accent.AddTube(mscfVec3{a, midY, zMax}, mscfVec3{b, midY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddTube(mscfVec3{a, topY, zMax}, mscfVec3{b, topY, zMax}, railR, mscfTubeSegs)
				mb.accent.AddBox(a, fy, zMax-toeT*0.5, b, fy+toeH, zMax+toeT*0.5)
			}, xMin, xMax, ladCX, gapHalf, opts.Ladder)
		}
	}

	// Vertical steel access ladder.
	if opts.Ladder {
		lz := zMax + trussR + 0.08
		ladTop := topDeckY + 0.35
		if opts.Rails {
			ladTop = topDeckY + railH
		}
		xL := ladCX - ladHalfW
		xR := ladCX + ladHalfW
		mb.frame.AddTube(mscfVec3{xL, 0, lz}, mscfVec3{xL, ladTop, lz}, 0.018, mscfTubeSegs)
		mb.frame.AddTube(mscfVec3{xR, 0, lz}, mscfVec3{xR, ladTop, lz}, 0.018, mscfTubeSegs)
		for ry := 0.24; ry <= topDeckY-0.08; ry += 0.28 {
			mb.frame.AddTube(mscfVec3{xL, ry, lz}, mscfVec3{xR, ry, lz}, 0.012, mscfTubeSegs)
		}
		for f := 1; f <= opts.Floors; f++ {
			ty := float64(f)*opts.FloorHeight - 0.07
			mb.frame.AddTube(mscfVec3{xL, ty, zMax}, mscfVec3{xL, ty, lz}, 0.014, mscfTubeSegs)
			mb.frame.AddTube(mscfVec3{xR, ty, zMax}, mscfVec3{xR, ty, lz}, 0.014, mscfTubeSegs)
		}
	}
}

// BuildMeshScaffolding constructs a procedural modular scaffolding asset grounded at Y = 0.
func BuildMeshScaffolding(opts MeshScaffoldingOptions) (*scenemodel.Built, MeshScaffoldingReport, error) {
	palette, frameCol, plankCol, accentCol, err := mscfNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshScaffoldingReport{}, err
	}

	mb := mscfNewBuilders(opts.Seed)
	switch opts.Style {
	case mscfStyleSteel:
		mscfBuildSteel(mb, opts)
	case mscfStyleTimber:
		mscfBuildTimber(mb, opts)
	case mscfStyleBamboo:
		mscfBuildBamboo(mb, opts)
	case mscfStyleRolling:
		mscfBuildRolling(mb, opts)
	case mscfStyleStage:
		mscfBuildStage(mb, opts)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("scaffolding")
	root.AddChild(node)

	var parts []scenemodel.Part
	appendPart := func(b *mscfMeshBuilder, name string, baseColor math3d.Vec4, rough, metallic float32) {
		if len(b.indices) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh:       b.Mesh(),
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      name,
				BaseColor: baseColor,
				Roughness: rough,
				Metallic:  metallic,
			},
		})
	}

	appendPart(mb.frame, "frame", frameCol, palette.frameRough, palette.frameMetallic)
	appendPart(mb.planks, "planks", plankCol, palette.plankRough, palette.plankMetallic)
	appendPart(mb.accent, palette.accentName, accentCol, palette.accentRough, palette.accentMetallic)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"scaffolding": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "scaffolding",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	var bMin, bMax [3]float64
	hasBounds := false
	totalVerts := 0
	totalTris := 0
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			pt := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			if !hasBounds {
				bMin, bMax = pt, pt
				hasBounds = true
				continue
			}
			for axis := range 3 {
				bMin[axis] = min(bMin[axis], pt[axis])
				bMax[axis] = max(bMax[axis], pt[axis])
			}
		}
	}
	for axis := range 3 {
		bMin[axis] = mscfCleanZero64(bMin[axis])
		bMax[axis] = mscfCleanZero64(bMax[axis])
	}

	rep := MeshScaffoldingReport{
		Style:       opts.Style,
		Bays:        opts.Bays,
		Floors:      opts.Floors,
		BayWidth:    mscfCleanZero64(opts.BayWidth),
		Depth:       mscfCleanZero64(opts.Depth),
		FloorHeight: mscfCleanZero64(opts.FloorHeight),
		Ladder:      opts.Ladder,
		Rails:       opts.Rails,
		FrameColor:  opts.FrameColor,
		PlankColor:  opts.PlankColor,
		Seed:        opts.Seed,
		Materials:   len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

// WriteMeshScaffoldingGLB generates modular scaffolding and writes it atomically to outPath as a GLB file.
func WriteMeshScaffoldingGLB(outPath string, opts MeshScaffoldingOptions) (MeshScaffoldingReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshScaffoldingReport{}, errors.New("gen mesh scaffolding: output path is required")
	}
	built, rep, err := BuildMeshScaffolding(opts)
	if err != nil {
		return MeshScaffoldingReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshScaffoldingReport{}, fmt.Errorf("gen mesh scaffolding: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshScaffoldingReport{}, fmt.Errorf("gen mesh scaffolding: mkdir: %w", err)
	}
	if err := mscfWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshScaffoldingReport{}, fmt.Errorf("gen mesh scaffolding: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mscfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshscaffolding-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
