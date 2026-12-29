package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// MeshTableStyleTavern builds a heavy medieval timber trestle table with iron brackets.
	MeshTableStyleTavern = "tavern"
	// MeshTableStyleRound builds a circular pub/dining pedestal table with turned column and 4 splayed feet.
	MeshTableStyleRound = "round"
	// MeshTableStyleWorkbench builds a crafting/blacksmith workbench with butcher-block top, shelf, vise, and pegboard.
	MeshTableStyleWorkbench = "workbench"
	// MeshTableStyleBanquet builds a long medieval great-hall feast table with carved apron, turned legs, and runner.
	MeshTableStyleBanquet = "banquet"
	// MeshTableStyleSciFi builds a futuristic chamfered tactical briefing / holo-table with emissive display glass.
	MeshTableStyleSciFi = "scifi"

	// DefaultMeshTableStyle is the default table style.
	DefaultMeshTableStyle = MeshTableStyleTavern
	// DefaultMeshTableLength is the default overall table length in metres.
	DefaultMeshTableLength = 1.6
	// DefaultMeshTableWidth is the default overall table width in metres.
	DefaultMeshTableWidth = 0.9
	// DefaultMeshTableHeight is the default overall tabletop height in metres.
	DefaultMeshTableHeight = 0.78
	// DefaultMeshTablePlanks is the default plank count for planked tabletops.
	DefaultMeshTablePlanks = 4
	// MinMeshTablePlanks is the minimum allowed plank count.
	MinMeshTablePlanks = 1
	// MaxMeshTablePlanks is the maximum allowed plank count.
	MaxMeshTablePlanks = 16
	// DefaultMeshTableSeed is the default deterministic variation seed.
	DefaultMeshTableSeed = 1

	mtblMinDim = 0.25
	mtblMaxDim = 12.0
	mtblEps    = 1e-9
)

// MeshTableOptions configures BuildMeshTableBuilt and BuildMeshTableGLB.
type MeshTableOptions struct {
	// Style selects the table archetype: tavern, round, workbench, banquet, or scifi.
	Style string
	// Length is the overall table length along X in metres (default 1.6).
	Length float64
	// Width is the overall table width along Z in metres (default 0.9).
	Width float64
	// Height is the tabletop surface height along Y in metres (default 0.78).
	Height float64
	// Planks is the number of wood planks on tabletops for tavern/workbench/banquet (1..16, default 4).
	Planks int
	// Shelf adds a lower storage shelf between the legs (defaults to true for workbench).
	Shelf bool
	// Backboard adds a rear tool-pegboard backboard (primarily for workbench; defaults to true for workbench).
	Backboard bool
	// Runner adds a draped cloth table runner along the tabletop (primarily for banquet; defaults to true for banquet).
	Runner bool
	// TopColor is an optional sRGB #RRGGBB override for the tabletop material.
	TopColor string
	// LegColor is an optional sRGB #RRGGBB override for the legs and structural frame material.
	LegColor string
	// AccentColor is an optional sRGB #RRGGBB override for hardware, cloth runner, or holo-display accents.
	AccentColor string
	// Seed controls deterministic subtle plank and detail variations.
	Seed int64
}

// MeshTableReport summarizes a generated procedural table mesh.
type MeshTableReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Planks    int        `json:"planks"`
	Shelf     bool       `json:"shelf"`
	Backboard bool       `json:"backboard"`
	Runner    bool       `json:"runner"`
	Seed      int64      `json:"seed"`
	Parts     int        `json:"parts"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Bytes     int        `json:"bytes,omitempty"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

// ValidMeshTableStyles returns the supported table style identifiers in canonical order.
func ValidMeshTableStyles() []string {
	return []string{
		MeshTableStyleTavern,
		MeshTableStyleRound,
		MeshTableStyleWorkbench,
		MeshTableStyleBanquet,
		MeshTableStyleSciFi,
	}
}

// DefaultMeshTableOptions returns the default options for BuildMeshTableBuilt and BuildMeshTableGLB.
func DefaultMeshTableOptions() MeshTableOptions {
	return DefaultMeshTableOptionsForStyle(DefaultMeshTableStyle)
}

// DefaultMeshTableOptionsForStyle returns style-aware defaults for the given table style.
func DefaultMeshTableOptionsForStyle(style string) MeshTableOptions {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultMeshTableStyle
	}
	opts := MeshTableOptions{
		Style:  s,
		Length: DefaultMeshTableLength,
		Width:  DefaultMeshTableWidth,
		Height: DefaultMeshTableHeight,
		Planks: DefaultMeshTablePlanks,
		Seed:   DefaultMeshTableSeed,
	}
	switch s {
	case MeshTableStyleWorkbench:
		opts.Shelf = true
		opts.Backboard = true
	case MeshTableStyleBanquet:
		opts.Runner = true
	}
	return opts
}

// ParseMeshTableColor parses an sRGB "#RRGGBB" (or "RRGGBB") hex string into linear RGBA.
func ParseMeshTableColor(s string) (math3d.Vec4, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) != 6 {
		return math3d.Vec4{}, fmt.Errorf("gen mesh table: color %q must be #RRGGBB", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return math3d.Vec4{}, fmt.Errorf("gen mesh table: invalid hex color %q", s)
	}
	return math3d.Vec4{
		X: mtblSRGBToLinear(uint8(v >> 16)),
		Y: mtblSRGBToLinear(uint8(v >> 8)),
		Z: mtblSRGBToLinear(uint8(v)),
		W: 1.0,
	}, nil
}

func mtblSRGBToLinear(c uint8) float32 {
	x := float64(c) / 255.0
	if x <= 0.04045 {
		return float32(x / 12.92)
	}
	return float32(math.Pow((x+0.055)/1.055, 2.4))
}

func mtblIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtblCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtblClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// mtblRNG is a deterministic splitmix64 PRNG for subtle plank variation.
type mtblRNG struct {
	state uint64
}

func mtblNewRNG(seed int64) *mtblRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mtblRNG{state: s}
}

func (r *mtblRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// signed returns a deterministic float64 in [-1, 1].
func (r *mtblRNG) Signed() float64 {
	u := float64(r.NextUint64()>>11) / float64(1<<53)
	return u*2.0 - 1.0
}

type mtblMatPalette struct {
	top    scenemodel.Material
	legs   scenemodel.Material
	accent scenemodel.Material
}

func mtblNormalizeOptions(opts *MeshTableOptions) (mtblMatPalette, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = DefaultMeshTableStyle
	}
	switch opts.Style {
	case MeshTableStyleTavern, MeshTableStyleRound, MeshTableStyleWorkbench, MeshTableStyleBanquet, MeshTableStyleSciFi:
	default:
		return mtblMatPalette{}, fmt.Errorf("gen mesh table: unsupported style %q (want one of: %s)", opts.Style, strings.Join(ValidMeshTableStyles(), ", "))
	}

	if !mtblIsFinite(opts.Length) || opts.Length < mtblMinDim || opts.Length > mtblMaxDim {
		return mtblMatPalette{}, fmt.Errorf("gen mesh table: length must be in [%.2f, %.2f], got %v", mtblMinDim, mtblMaxDim, opts.Length)
	}
	if !mtblIsFinite(opts.Width) || opts.Width < mtblMinDim || opts.Width > mtblMaxDim {
		return mtblMatPalette{}, fmt.Errorf("gen mesh table: width must be in [%.2f, %.2f], got %v", mtblMinDim, mtblMaxDim, opts.Width)
	}
	if !mtblIsFinite(opts.Height) || opts.Height < mtblMinDim || opts.Height > mtblMaxDim {
		return mtblMatPalette{}, fmt.Errorf("gen mesh table: height must be in [%.2f, %.2f], got %v", mtblMinDim, mtblMaxDim, opts.Height)
	}
	if opts.Planks < MinMeshTablePlanks || opts.Planks > MaxMeshTablePlanks {
		return mtblMatPalette{}, fmt.Errorf("gen mesh table: planks must be in [%d, %d], got %d", MinMeshTablePlanks, MaxMeshTablePlanks, opts.Planks)
	}

	var topHex, legHex, accentHex string
	var pal mtblMatPalette

	switch opts.Style {
	case MeshTableStyleTavern:
		topHex, legHex, accentHex = "#6e472b", "#4d311d", "#30343a"
		pal.top = scenemodel.Material{Name: "table_top", Roughness: 0.72, Metallic: 0.0}
		pal.legs = scenemodel.Material{Name: "table_legs", Roughness: 0.78, Metallic: 0.0}
		pal.accent = scenemodel.Material{Name: "table_accent", Roughness: 0.45, Metallic: 0.85}
	case MeshTableStyleRound:
		topHex, legHex, accentHex = "#7a4f30", "#593822", "#a88446"
		pal.top = scenemodel.Material{Name: "table_top", Roughness: 0.48, Metallic: 0.0, Clearcoat: 0.25, ClearcoatRoughness: 0.3}
		pal.legs = scenemodel.Material{Name: "table_legs", Roughness: 0.55, Metallic: 0.0}
		pal.accent = scenemodel.Material{Name: "table_accent", Roughness: 0.32, Metallic: 0.88}
	case MeshTableStyleWorkbench:
		topHex, legHex, accentHex = "#9b6e42", "#5e4229", "#3c444e"
		pal.top = scenemodel.Material{Name: "table_top", Roughness: 0.65, Metallic: 0.0}
		pal.legs = scenemodel.Material{Name: "table_legs", Roughness: 0.75, Metallic: 0.0}
		pal.accent = scenemodel.Material{Name: "table_accent", Roughness: 0.42, Metallic: 0.82}
	case MeshTableStyleBanquet:
		topHex, legHex, accentHex = "#5c3822", "#462a19", "#7c1f28"
		pal.top = scenemodel.Material{Name: "table_top", Roughness: 0.55, Metallic: 0.0, Clearcoat: 0.15, ClearcoatRoughness: 0.35}
		pal.legs = scenemodel.Material{Name: "table_legs", Roughness: 0.60, Metallic: 0.0}
		pal.accent = scenemodel.Material{Name: "table_accent", Roughness: 0.88, Metallic: 0.0}
	case MeshTableStyleSciFi:
		topHex, legHex, accentHex = "#2c3542", "#1d232c", "#28c8ff"
		pal.top = scenemodel.Material{Name: "table_top", Roughness: 0.35, Metallic: 0.72}
		pal.legs = scenemodel.Material{Name: "table_legs", Roughness: 0.40, Metallic: 0.80}
		pal.accent = scenemodel.Material{Name: "table_accent", Roughness: 0.12, Metallic: 0.15, Clearcoat: 0.80, ClearcoatRoughness: 0.10}
	}

	if strings.TrimSpace(opts.TopColor) != "" {
		topHex = opts.TopColor
	}
	if strings.TrimSpace(opts.LegColor) != "" {
		legHex = opts.LegColor
	}
	if strings.TrimSpace(opts.AccentColor) != "" {
		accentHex = opts.AccentColor
	}

	var err error
	if pal.top.BaseColor, err = ParseMeshTableColor(topHex); err != nil {
		return mtblMatPalette{}, diag.Usagef("-top-color: %v", err)
	}
	if pal.legs.BaseColor, err = ParseMeshTableColor(legHex); err != nil {
		return mtblMatPalette{}, diag.Usagef("-leg-color: %v", err)
	}
	if pal.accent.BaseColor, err = ParseMeshTableColor(accentHex); err != nil {
		return mtblMatPalette{}, diag.Usagef("-accent-color: %v", err)
	}
	if opts.Style == MeshTableStyleSciFi {
		const emissiveStrength float32 = 1.4
		pal.accent.Emissive = math3d.Vec3{
			X: pal.accent.BaseColor.X * emissiveStrength,
			Y: pal.accent.BaseColor.Y * emissiveStrength,
			Z: pal.accent.BaseColor.Z * emissiveStrength,
		}
	}
	return pal, nil
}

// mtblMeshBuilder accumulates triangles with guaranteed outward unit normals and clean UVs.
type mtblMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mtblMeshBuilder) AddVertex(p [3]float64, n [3]float64, uv [2]float64) uint32 {
	n = mtblVecNorm(n)
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.normals = append(b.normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
	return idx
}

func (b *mtblMeshBuilder) AddTri(i0, i1, i2 uint32) {
	b.indices = append(b.indices, i0, i1, i2)
}

// addQuad adds a CCW quad (v0, v1, v2, v3) as two triangles.
func (b *mtblMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := mtblVecSub(p1, p0)
	e2 := mtblVecSub(p2, p0)
	n := mtblVecNorm(mtblVecCross(e1, e2))
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	i3 := b.AddVertex(p3, n, uv3)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

func mtblVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mtblVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mtblVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mtblVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mtblVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mtblVecNorm(a [3]float64) [3]float64 {
	l := mtblVecLen(a)
	if l <= mtblEps {
		return [3]float64{0, 1, 0}
	}
	inv := 1.0 / l
	return [3]float64{a[0] * inv, a[1] * inv, a[2] * inv}
}

// mtblAddBox appends an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mtblAddBox(b *mtblMeshBuilder, cx, cy, cz, sx, sy, sz float64) {
	if sx <= mtblEps || sy <= mtblEps || sz <= mtblEps {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Y (top)
	b.AddQuad(
		[3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz},
	)
	// -Y (bottom)
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz},
	)
	// +Z (front)
	b.AddQuad(
		[3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy},
	)
	// -Z (back)
	b.AddQuad(
		[3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sy}, [2]float64{0, sy},
	)
	// +X (right)
	b.AddQuad(
		[3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy},
	)
	// -X (left)
	b.AddQuad(
		[3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{sz, 0}, [2]float64{sz, sy}, [2]float64{0, sy},
	)
}

// mtblAddBeveledBox appends an axis-aligned box with chamfered top and bottom edges.
func mtblAddBeveledBox(b *mtblMeshBuilder, cx, cy, cz, sx, sy, sz, bevel float64) {
	if sx <= mtblEps || sy <= mtblEps || sz <= mtblEps {
		return
	}
	maxB := math.Min(sx, math.Min(sy, sz)) * 0.35
	bv := mtblClamp(bevel, 0, maxB)
	if bv <= 1e-5 {
		mtblAddBox(b, cx, cy, cz, sx, sy, sz)
		return
	}

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ix, iz := hx-bv, hz-bv

	// Four horizontal loops at y = -hy, -hy+bv, +hy-bv, +hy.
	rings := [4][4][3]float64{
		{ // bottom inner
			{cx - ix, cy - hy, cz + iz},
			{cx + ix, cy - hy, cz + iz},
			{cx + ix, cy - hy, cz - iz},
			{cx - ix, cy - hy, cz - iz},
		},
		{ // bottom outer
			{cx - hx, cy - hy + bv, cz + hz},
			{cx + hx, cy - hy + bv, cz + hz},
			{cx + hx, cy - hy + bv, cz - hz},
			{cx - hx, cy - hy + bv, cz - hz},
		},
		{ // top outer
			{cx - hx, cy + hy - bv, cz + hz},
			{cx + hx, cy + hy - bv, cz + hz},
			{cx + hx, cy + hy - bv, cz - hz},
			{cx - hx, cy + hy - bv, cz - hz},
		},
		{ // top inner
			{cx - ix, cy + hy, cz + iz},
			{cx + ix, cy + hy, cz + iz},
			{cx + ix, cy + hy, cz - iz},
			{cx - ix, cy + hy, cz - iz},
		},
	}

	// Bottom cap (-Y)
	b.AddQuad(rings[0][3], rings[0][2], rings[0][1], rings[0][0],
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})
	// Top cap (+Y)
	b.AddQuad(rings[3][0], rings[3][1], rings[3][2], rings[3][3],
		[2]float64{0, 0}, [2]float64{sx, 0}, [2]float64{sx, sz}, [2]float64{0, sz})

	// Side bands between consecutive rings.
	for r := range 3 {
		for s := range 4 {
			ns := (s + 1) % 4
			p0 := rings[r][s]
			p1 := rings[r][ns]
			p2 := rings[r+1][ns]
			p3 := rings[r+1][s]
			w := mtblVecLen(mtblVecSub(p1, p0))
			h := mtblVecLen(mtblVecSub(p3, p0))
			b.AddQuad(p0, p1, p2, p3,
				[2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, h}, [2]float64{0, h})
		}
	}
}

// mtblAddOrientedBox appends a rectangular beam from p0 to p1 with cross-section (w, h).
func mtblAddOrientedBox(b *mtblMeshBuilder, p0, p1 [3]float64, w, h float64) {
	axis := mtblVecSub(p1, p0)
	length := mtblVecLen(axis)
	if length <= mtblEps || w <= mtblEps || h <= mtblEps {
		return
	}
	dir := mtblVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	right := mtblVecNorm(mtblVecCross(dir, ref))
	up := mtblVecNorm(mtblVecCross(right, dir))

	hw, hh := w*0.5, h*0.5
	corner := func(base [3]float64, sx, sy float64) [3]float64 {
		return mtblVecAdd(mtblVecAdd(base, mtblVecScale(right, sx)), mtblVecScale(up, sy))
	}

	a0 := corner(p0, -hw, -hh)
	a1 := corner(p0, +hw, -hh)
	a2 := corner(p0, +hw, +hh)
	a3 := corner(p0, -hw, +hh)

	b0 := corner(p1, -hw, -hh)
	b1 := corner(p1, +hw, -hh)
	b2 := corner(p1, +hw, +hh)
	b3 := corner(p1, -hw, +hh)

	// Start cap (normal -dir): a0, a3, a2, a1 -> cross(a3-a0, a2-a0) = up x right = -dir
	b.AddQuad(a0, a3, a2, a1, [2]float64{0, 0}, [2]float64{0, h}, [2]float64{w, h}, [2]float64{w, 0})
	// End cap (normal +dir): b0, b1, b2, b3 -> cross(b1-b0, b2-b0) = right x up = +dir
	b.AddQuad(b0, b1, b2, b3, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, h}, [2]float64{0, h})

	// 4 side faces along the beam (outward normals: -up, +right, +up, -right)
	// Bottom (-up): a0, a1, b1, b0 -> cross(right, dir) = -up? Wait: right x up = dir => dir x right = up => right x dir = -up.
	b.AddQuad(a0, a1, b1, b0, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, length}, [2]float64{0, length})
	// Right (+right): a1, a2, b2, b1 -> cross(up, dir) = +right.
	b.AddQuad(a1, b1, b2, a2, [2]float64{0, 0}, [2]float64{0, length}, [2]float64{h, length}, [2]float64{h, 0})
	// Top (+up): a2, a3, b3, b2 -> cross(-right, dir) = +up.
	b.AddQuad(a2, b2, b3, a3, [2]float64{0, 0}, [2]float64{0, length}, [2]float64{w, length}, [2]float64{w, 0})
	// Left (-right): a3, a0, b0, b3 -> cross(-up, dir) = -right.
	b.AddQuad(a3, b3, b0, a0, [2]float64{0, 0}, [2]float64{0, length}, [2]float64{h, length}, [2]float64{h, 0})
}

// mtblAddCylinder appends a tapered cylinder from p0 (radius r0) to p1 (radius r1).
func mtblAddCylinder(b *mtblMeshBuilder, p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := mtblVecSub(p1, p0)
	length := mtblVecLen(axis)
	if length <= mtblEps || (r0 <= mtblEps && r1 <= mtblEps) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := mtblVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mtblVecNorm(mtblVecCross(dir, ref))
	vAxis := mtblVecNorm(mtblVecCross(dir, uAxis))

	dr := r0 - r1
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		rad0 := mtblVecAdd(mtblVecScale(uAxis, c0), mtblVecScale(vAxis, s0))
		rad1 := mtblVecAdd(mtblVecScale(uAxis, c1), mtblVecScale(vAxis, s1))

		q0 := mtblVecAdd(p0, mtblVecScale(rad0, r0))
		q1 := mtblVecAdd(p0, mtblVecScale(rad1, r0))
		q2 := mtblVecAdd(p1, mtblVecScale(rad1, r1))
		q3 := mtblVecAdd(p1, mtblVecScale(rad0, r1))

		n0 := mtblVecNorm(mtblVecAdd(mtblVecScale(rad0, length), mtblVecScale(dir, dr)))
		n1 := mtblVecNorm(mtblVecAdd(mtblVecScale(rad1, length), mtblVecScale(dir, dr)))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i0 := b.AddVertex(q0, n0, [2]float64{u0, 0})
		i1 := b.AddVertex(q1, n1, [2]float64{u1, 0})
		i2 := b.AddVertex(q2, n1, [2]float64{u1, length})
		i3 := b.AddVertex(q3, n0, [2]float64{u0, length})
		b.AddTri(i0, i1, i2)
		b.AddTri(i0, i2, i3)
	}

	if cap0 && r0 > mtblEps {
		negDir := mtblVecScale(dir, -1)
		center := b.AddVertex(p0, negDir, [2]float64{0.5, 0.5})
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			q0 := mtblVecAdd(p0, mtblVecScale(mtblVecAdd(mtblVecScale(uAxis, c0), mtblVecScale(vAxis, s0)), r0))
			q1 := mtblVecAdd(p0, mtblVecScale(mtblVecAdd(mtblVecScale(uAxis, c1), mtblVecScale(vAxis, s1)), r0))
			v0 := b.AddVertex(q0, negDir, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
			v1 := b.AddVertex(q1, negDir, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
			// Ensure outward (-dir) winding: uAxis x vAxis = dir, so reverse order gives -dir.
			b.AddTri(center, v1, v0)
		}
	}
	if cap1 && r1 > mtblEps {
		center := b.AddVertex(p1, dir, [2]float64{0.5, 0.5})
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			q0 := mtblVecAdd(p1, mtblVecScale(mtblVecAdd(mtblVecScale(uAxis, c0), mtblVecScale(vAxis, s0)), r1))
			q1 := mtblVecAdd(p1, mtblVecScale(mtblVecAdd(mtblVecScale(uAxis, c1), mtblVecScale(vAxis, s1)), r1))
			v0 := b.AddVertex(q0, dir, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
			v1 := b.AddVertex(q1, dir, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
			b.AddTri(center, v0, v1)
		}
	}
}

// mtblAddLathe revolves a 2D profile (radius, y) around the vertical axis at (cx, cz).
// Profile points must be ordered from bottom to top (increasing y).
func mtblAddLathe(b *mtblMeshBuilder, cx, cz float64, profile [][2]float64, segs int, capBottom, capTop bool) {
	if len(profile) < 2 {
		return
	}
	if segs < 6 {
		segs = 6
	}

	vCoord := 0.0
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen <= mtblEps {
			continue
		}
		// Outward normal in (r, y) plane for bottom-to-top profile is (dy, -dr).
		nr := dy / segLen
		ny := -dr / segLen

		vNext := vCoord + segLen
		for i := range segs {
			// Sweep angle clockwise in XZ (theta decreasing) so CCW winding faces outward.
			a0 := -2.0 * math.Pi * float64(i) / float64(segs)
			a1 := -2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p2 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p3 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			n0 := [3]float64{nr * c0, ny, nr * s0}
			n1 := [3]float64{nr * c1, ny, nr * s1}

			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			i0 := b.AddVertex(p0, n0, [2]float64{u0, vCoord})
			i1 := b.AddVertex(p1, n1, [2]float64{u1, vCoord})
			i2 := b.AddVertex(p2, n1, [2]float64{u1, vNext})
			i3 := b.AddVertex(p3, n0, [2]float64{u0, vNext})
			b.AddTri(i0, i1, i2)
			b.AddTri(i0, i2, i3)
		}
		vCoord = vNext
	}

	if capBottom && profile[0][0] > mtblEps {
		r0, y0 := profile[0][0], profile[0][1]
		n := [3]float64{0, -1, 0}
		center := b.AddVertex([3]float64{cx, y0, cz}, n, [2]float64{0.5, 0.5})
		for i := range segs {
			a0 := 2.0 * math.Pi * float64(i) / float64(segs)
			a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := b.AddVertex([3]float64{cx + r0*c0, y0, cz + r0*s0}, n, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
			v1 := b.AddVertex([3]float64{cx + r0*c1, y0, cz + r0*s1}, n, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
			b.AddTri(center, v0, v1)
		}
	}
	if capTop && profile[len(profile)-1][0] > mtblEps {
		r1, y1 := profile[len(profile)-1][0], profile[len(profile)-1][1]
		n := [3]float64{0, 1, 0}
		center := b.AddVertex([3]float64{cx, y1, cz}, n, [2]float64{0.5, 0.5})
		for i := range segs {
			a0 := -2.0 * math.Pi * float64(i) / float64(segs)
			a1 := -2.0 * math.Pi * float64(i+1) / float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			v0 := b.AddVertex([3]float64{cx + r1*c0, y1, cz + r1*s0}, n, [2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
			v1 := b.AddVertex([3]float64{cx + r1*c1, y1, cz + r1*s1}, n, [2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
			b.AddTri(center, v0, v1)
		}
	}
}

// mtblOctagonRing returns 8 CCW (looking from +Y) vertices of a chamfered rectangle in XZ at height y.
func mtblOctagonRing(cx, y, cz, hx, hz, chamfer float64) [8][3]float64 {
	c := mtblClamp(chamfer, 0.005, math.Min(hx, hz)*0.48)
	return [8][3]float64{
		{cx - hx + c, y, cz + hz},
		{cx + hx - c, y, cz + hz},
		{cx + hx, y, cz + hz - c},
		{cx + hx, y, cz - hz + c},
		{cx + hx - c, y, cz - hz},
		{cx - hx + c, y, cz - hz},
		{cx - hx, y, cz - hz + c},
		{cx - hx, y, cz + hz - c},
	}
}

// mtblAddOctagonPrism appends a chamfered-corner prism with optional top/bottom edge bevels.
func mtblAddOctagonPrism(b *mtblMeshBuilder, cx, y0, y1, cz, sx, sz, chamfer, bevel float64) {
	if sx <= mtblEps || sz <= mtblEps || y1-y0 <= mtblEps {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	bv := mtblClamp(bevel, 0, math.Min(y1-y0, math.Min(hx, hz))*0.35)

	var rings [][8][3]float64
	if bv > 1e-4 {
		rings = [][8][3]float64{
			mtblOctagonRing(cx, y0, cz, hx-bv, hz-bv, chamfer*0.85),
			mtblOctagonRing(cx, y0+bv, cz, hx, hz, chamfer),
			mtblOctagonRing(cx, y1-bv, cz, hx, hz, chamfer),
			mtblOctagonRing(cx, y1, cz, hx-bv, hz-bv, chamfer*0.85),
		}
	} else {
		rings = [][8][3]float64{
			mtblOctagonRing(cx, y0, cz, hx, hz, chamfer),
			mtblOctagonRing(cx, y1, cz, hx, hz, chamfer),
		}
	}

	// Side faces
	for r := 0; r < len(rings)-1; r++ {
		for s := range 8 {
			ns := (s + 1) % 8
			p0, p1 := rings[r][s], rings[r][ns]
			p2, p3 := rings[r+1][ns], rings[r+1][s]
			w := mtblVecLen(mtblVecSub(p1, p0))
			h := mtblVecLen(mtblVecSub(p3, p0))
			b.AddQuad(p0, p1, p2, p3, [2]float64{0, 0}, [2]float64{w, 0}, [2]float64{w, h}, [2]float64{0, h})
		}
	}

	// Bottom cap (-Y)
	bot := rings[0]
	nBot := [3]float64{0, -1, 0}
	cBot := b.AddVertex([3]float64{cx, y0, cz}, nBot, [2]float64{0.5, 0.5})
	for s := range 8 {
		ns := (s + 1) % 8
		v0 := b.AddVertex(bot[s], nBot, [2]float64{0.5 + (bot[s][0]-cx)/sx, 0.5 + (bot[s][2]-cz)/sz})
		v1 := b.AddVertex(bot[ns], nBot, [2]float64{0.5 + (bot[ns][0]-cx)/sx, 0.5 + (bot[ns][2]-cz)/sz})
		b.AddTri(cBot, v1, v0)
	}

	// Top cap (+Y)
	top := rings[len(rings)-1]
	nTop := [3]float64{0, 1, 0}
	cTop := b.AddVertex([3]float64{cx, y1, cz}, nTop, [2]float64{0.5, 0.5})
	for s := range 8 {
		ns := (s + 1) % 8
		v0 := b.AddVertex(top[s], nTop, [2]float64{0.5 + (top[s][0]-cx)/sx, 0.5 + (top[s][2]-cz)/sz})
		v1 := b.AddVertex(top[ns], nTop, [2]float64{0.5 + (top[ns][0]-cx)/sx, 0.5 + (top[ns][2]-cz)/sz})
		b.AddTri(cTop, v0, v1)
	}
}

// mtblAddOctagonFrame appends a hollow chamfered-rectangle rim bezel between outer and inner rings.
func mtblAddOctagonFrame(b *mtblMeshBuilder, cx, y0, y1, cz, sx, sz, chamfer, rimW float64) {
	hx, hz := sx*0.5, sz*0.5
	ihx, ihz := hx-rimW, hz-rimW
	if ihx <= 0.02 || ihz <= 0.02 {
		return
	}
	ic := math.Max(0.01, chamfer-rimW*0.42)

	oBot := mtblOctagonRing(cx, y0, cz, hx, hz, chamfer)
	oTop := mtblOctagonRing(cx, y1, cz, hx, hz, chamfer)
	iBot := mtblOctagonRing(cx, y0, cz, ihx, ihz, ic)
	iTop := mtblOctagonRing(cx, y1, cz, ihx, ihz, ic)

	for s := range 8 {
		ns := (s + 1) % 8
		// Outer wall
		wOut := mtblVecLen(mtblVecSub(oBot[ns], oBot[s]))
		h := y1 - y0
		b.AddQuad(oBot[s], oBot[ns], oTop[ns], oTop[s], [2]float64{0, 0}, [2]float64{wOut, 0}, [2]float64{wOut, h}, [2]float64{0, h})
		// Inner wall (faces inward)
		wIn := mtblVecLen(mtblVecSub(iBot[ns], iBot[s]))
		b.AddQuad(iBot[ns], iBot[s], iTop[s], iTop[ns], [2]float64{0, 0}, [2]float64{wIn, 0}, [2]float64{wIn, h}, [2]float64{0, h})
		// Top rim face (+Y)
		b.AddQuad(oTop[s], oTop[ns], iTop[ns], iTop[s], [2]float64{0, 0}, [2]float64{wOut, 0}, [2]float64{wIn, rimW}, [2]float64{0, rimW})
		// Bottom rim face (-Y)
		b.AddQuad(iBot[s], iBot[ns], oBot[ns], oBot[s], [2]float64{0, 0}, [2]float64{wIn, 0}, [2]float64{wOut, rimW}, [2]float64{0, rimW})
	}
}

// mtblAddPlankedTop appends a multi-plank wooden tabletop with subtle deterministic variation.
func mtblAddPlankedTop(b *mtblMeshBuilder, length, width, topY, topT float64, planks int, rng *mtblRNG) {
	gap := 0.0
	if planks > 1 {
		gap = math.Min(0.005, (width/float64(planks))*0.05)
	}
	plankW := (width - gap*float64(planks-1)) / float64(planks)
	bevel := math.Min(topT*0.18, plankW*0.14)
	zStart := -width*0.5 + plankW*0.5

	for i := range planks {
		zc := zStart + float64(i)*(plankW+gap)
		lenJitter := rng.Signed() * math.Min(0.006, length*0.004)
		thickJitter := rng.Signed() * math.Min(0.002, topT*0.03)
		yJitter := rng.Signed() * math.Min(0.0012, topT*0.02)

		pLen := length + lenJitter
		pThick := topT + thickJitter
		cy := topY - pThick*0.5 + yJitter
		mtblAddBeveledBox(b, 0, cy, zc, pLen, pThick, plankW, bevel)
	}
}

// mtblAddTavern generates a medieval timber trestle table.
func mtblAddTavern(top, legs, accent *mtblMeshBuilder, opts MeshTableOptions, rng *mtblRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	topT := mtblClamp(H*0.085, 0.045, 0.095)
	topBotY := H - topT

	// Multi-plank tabletop
	mtblAddPlankedTop(top, L, W, H, topT, opts.Planks, rng)

	// Under-table cross battens/cleats
	legX := L * 0.35
	cleatH := mtblClamp(H*0.045, 0.028, 0.055)
	cleatW := mtblClamp(L*0.05, 0.045, 0.085)
	for _, side := range []float64{-1, 1} {
		mtblAddBox(legs, side*legX, topBotY-cleatH*0.5, 0, cleatW, cleatH, W*0.84)
	}

	// Trestle A-frame legs at left and right ends
	footH := mtblClamp(H*0.085, 0.05, 0.085)
	footW := mtblClamp(L*0.065, 0.06, 0.11)
	strutW := footW * 0.85
	strutH := mtblClamp(W*0.085, 0.05, 0.09)
	stretcherY := H * 0.28

	for _, side := range []float64{-1, 1} {
		x := side * legX
		// Grounded foot beam (sits directly on Y = 0)
		mtblAddBeveledBox(legs, x, footH*0.5, 0, footW, footH, W*0.88, footH*0.14)
		// Upper bolster beam under cleat
		bolsterY := topBotY - cleatH - footH*0.4
		mtblAddBeveledBox(legs, x, bolsterY, 0, footW*0.92, footH*0.8, W*0.78, footH*0.12)

		// Angled A-frame struts
		for _, zs := range []float64{-1, 1} {
			pBot := [3]float64{x, footH * 0.75, zs * W * 0.34}
			pTop := [3]float64{x, bolsterY, zs * W * 0.14}
			mtblAddOrientedBox(legs, pBot, pTop, strutW, strutH)
		}
		// Horizontal cross-tie at stretcher height
		mtblAddBox(legs, x, stretcherY, 0, footW*0.82, footH*0.72, W*0.56)
	}

	// Wedged stretcher beam connecting the trestles
	stretcherLen := legX*2.0 + footW*2.4
	stretcherH := mtblClamp(H*0.08, 0.048, 0.085)
	stretcherW := mtblClamp(W*0.075, 0.045, 0.08)
	mtblAddBeveledBox(legs, 0, stretcherY, 0, stretcherLen, stretcherH, stretcherW, stretcherH*0.12)

	// Wooden wedge pegs pinning the stretcher outside each trestle
	pegW := stretcherW * 0.55
	pegH := stretcherH * 1.9
	for _, side := range []float64{-1, 1} {
		px := side * (legX + footW*0.72)
		p0 := [3]float64{px - side*0.008, stretcherY - pegH*0.48, 0}
		p1 := [3]float64{px + side*0.008, stretcherY + pegH*0.52, 0}
		mtblAddOrientedBox(legs, p0, p1, pegW*0.75, pegW)
	}

	// Iron corner brackets & bolts
	brLen := mtblClamp(math.Min(L, W)*0.12, 0.06, 0.14)
	brThick := 0.008
	brH := topT * 0.92
	boltR := math.Min(0.009, brLen*0.12)
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			// X-edge bracket plate
			mtblAddBox(accent, xs*(L*0.5-brLen*0.5), topBotY+topT*0.5, zs*(W*0.5+brThick*0.4), brLen, brH, brThick)
			// Z-edge bracket plate
			mtblAddBox(accent, xs*(L*0.5+brThick*0.4), topBotY+topT*0.5, zs*(W*0.5-brLen*0.5), brThick, brH, brLen)
			// Top corner cap strap
			mtblAddBox(accent, xs*(L*0.5-brLen*0.42), H+brThick*0.35, zs*(W*0.5-brLen*0.42), brLen*0.86, brThick*0.8, brLen*0.86)
			// Corner bolt head
			bx := xs * (L*0.5 - brLen*0.45)
			bz := zs * (W*0.5 - brLen*0.45)
			mtblAddCylinder(accent, [3]float64{bx, H + brThick*0.7, bz}, [3]float64{bx, H + brThick*1.6, bz}, boltR, boltR*0.85, 6, false, true)
		}
		// Iron collar strap around stretcher joint
		mtblAddBox(accent, xs*legX, stretcherY, 0, footW*1.08, stretcherH*1.16, stretcherW*1.28)
	}

	// Optional lower storage shelf
	if opts.Shelf {
		shelfT := mtblClamp(H*0.035, 0.022, 0.04)
		shelfY := stretcherY + stretcherH*0.5 + shelfT*0.5
		shelfL := legX*2.0 - footW*0.9
		shelfW := W * 0.50
		mtblAddPlankedTop(legs, shelfL, shelfW, shelfY+shelfT*0.5, shelfT, 3, rng)
	}
}

// mtblAddRound generates a circular pub/dining pedestal table.
func mtblAddRound(top, legs, accent *mtblMeshBuilder, opts MeshTableOptions) {
	R := 0.5 * math.Min(opts.Length, opts.Width)
	H := opts.Height
	topT := mtblClamp(H*0.075, 0.04, 0.085)
	topBotY := H - topT
	bevel := math.Min(topT*0.24, R*0.05)

	// Beveled round tabletop (lathe profile from underside to top)
	topProfile := [][2]float64{
		{R * 0.72, topBotY},
		{R - bevel, topBotY},
		{R, topBotY + bevel},
		{R, H - bevel},
		{R - bevel, H},
	}
	mtblAddLathe(top, 0, 0, topProfile, 32, true, true)

	// Mounting hub under tabletop
	hubH := mtblClamp(H*0.055, 0.03, 0.06)
	hubProfile := [][2]float64{
		{R * 0.28, topBotY - hubH},
		{R * 0.34, topBotY},
	}
	mtblAddLathe(legs, 0, 0, hubProfile, 24, true, false)

	// Turned central pedestal column
	baseY := H * 0.14
	colTopY := topBotY - hubH
	colSpan := colTopY - baseY
	colR := mtblClamp(R*0.18, 0.045, 0.13)

	colProfile := [][2]float64{
		{colR * 1.15, baseY * 0.55},
		{colR * 1.15, baseY},
		{colR * 0.92, baseY + colSpan*0.06},
		{colR * 0.68, baseY + colSpan*0.16},
		{colR * 0.98, baseY + colSpan*0.30},
		{colR * 1.08, baseY + colSpan*0.42},
		{colR * 0.92, baseY + colSpan*0.54},
		{colR * 0.62, baseY + colSpan*0.66},
		{colR * 0.78, baseY + colSpan*0.74},
		{colR * 0.58, baseY + colSpan*0.84},
		{colR * 0.85, baseY + colSpan*0.94},
		{colR * 1.05, colTopY},
	}
	mtblAddLathe(legs, 0, 0, colProfile, 24, true, false)

	// Brass decorative collar rings at lower and upper neck of the column
	for _, ringFrac := range []float64{0.16, 0.74} {
		ry := baseY + colSpan*ringFrac
		ringR := colR * 0.82
		ringH := math.Max(0.012, colSpan*0.035)
		ringProf := [][2]float64{
			{ringR * 0.88, ry - ringH*0.5},
			{ringR, ry - ringH*0.25},
			{ringR, ry + ringH*0.25},
			{ringR * 0.88, ry + ringH*0.5},
		}
		mtblAddLathe(accent, 0, 0, ringProf, 24, false, false)
	}

	// 4 splayed claw/cross feet resting cleanly at Y = 0
	footReach := R * 0.76
	footW := mtblClamp(R*0.13, 0.036, 0.085)
	footH := mtblClamp(H*0.075, 0.038, 0.075)
	padH := footH * 0.45

	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)

		p0 := [3]float64{ca * colR * 0.75, baseY * 1.15, sa * colR * 0.75}
		p1 := [3]float64{ca * footReach * 0.55, baseY * 0.68, sa * footReach * 0.55}
		p2 := [3]float64{ca * footReach * 0.90, padH * 0.65, sa * footReach * 0.90}

		mtblAddOrientedBox(legs, p0, p1, footW, footH)
		mtblAddOrientedBox(legs, p1, p2, footW*0.9, footH*0.82)

		// Grounded claw foot pad + brass cap
		padP0 := [3]float64{ca * footReach * 0.84, padH * 0.5, sa * footReach * 0.84}
		padP1 := [3]float64{ca * footReach, padH * 0.5, sa * footReach}
		mtblAddOrientedBox(accent, padP0, padP1, footW*0.95, padH)
	}

	// Optional circular lower shelf around the pedestal column
	if opts.Shelf {
		shelfR := R * 0.48
		shelfT := mtblClamp(H*0.032, 0.02, 0.038)
		shelfY := baseY + colSpan*0.28
		sProf := [][2]float64{
			{shelfR - 0.008, shelfY - shelfT*0.5},
			{shelfR, shelfY - shelfT*0.25},
			{shelfR, shelfY + shelfT*0.25},
			{shelfR - 0.008, shelfY + shelfT*0.5},
		}
		mtblAddLathe(legs, 0, 0, sProf, 24, true, true)
	}
}

// mtblAddWorkbench generates a crafting/blacksmith/survival workbench.
func mtblAddWorkbench(top, legs, accent *mtblMeshBuilder, opts MeshTableOptions, rng *mtblRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	topT := mtblClamp(H*0.11, 0.06, 0.11)
	topBotY := H - topT

	// Thick butcher-block laminated top
	mtblAddPlankedTop(top, L, W, H, topT, opts.Planks, rng)

	// End-cap breadboard trim strips
	capW := mtblClamp(L*0.03, 0.025, 0.05)
	for _, xs := range []float64{-1, 1} {
		mtblAddBeveledBox(top, xs*(L*0.5-capW*0.4), topBotY+topT*0.5, 0, capW, topT*1.02, W*1.01, topT*0.12)
	}

	// 4 heavy square timber legs
	legS := mtblClamp(math.Min(L, W)*0.095, 0.055, 0.10)
	lx := L*0.5 - legS*0.95
	lz := W*0.5 - legS*0.95
	for _, xs := range []float64{-1, 1} {
		for _, zs := range []float64{-1, 1} {
			mtblAddBox(legs, xs*lx, topBotY*0.5, zs*lz, legS, topBotY, legS)
		}
	}

	// Upper apron rails under tabletop
	apronH := mtblClamp(H*0.11, 0.06, 0.11)
	apronT := legS * 0.45
	apronY := topBotY - apronH*0.5
	for _, zs := range []float64{-1, 1} {
		mtblAddBox(legs, 0, apronY, zs*lz, lx*2.0-legS, apronH, apronT)
	}
	for _, xs := range []float64{-1, 1} {
		mtblAddBox(legs, xs*lx, apronY, 0, apronT, apronH, lz*2.0-legS)
	}

	// Lower stretcher rails
	shelfY := H * 0.24
	railH := mtblClamp(H*0.065, 0.04, 0.07)
	for _, zs := range []float64{-1, 1} {
		mtblAddBox(legs, 0, shelfY, zs*lz, lx*2.0-legS, railH, apronT)
	}
	for _, xs := range []float64{-1, 1} {
		mtblAddBox(legs, xs*lx, shelfY, 0, apronT, railH, lz*2.0-legS)
	}

	// Lower storage shelf
	if opts.Shelf {
		shelfT := mtblClamp(H*0.032, 0.02, 0.038)
		shelfL := lx*2.0 - legS*0.2
		shelfW := lz*2.0 - legS*0.2
		mtblAddPlankedTop(legs, shelfL, shelfW, shelfY+railH*0.5+shelfT, shelfT, 3, rng)
	}

	// Side vise jaw (front-left)
	viseX := -L * 0.28
	viseW := mtblClamp(L*0.20, 0.18, 0.34)
	viseH := mtblClamp(topT*1.35, 0.08, 0.14)
	viseD := mtblClamp(W*0.06, 0.035, 0.065)
	viseGap := 0.035
	jawZ := W*0.5 + viseGap + viseD*0.5
	jawY := H - viseH*0.55

	// Wooden jaw liner + cast-iron outer jaw plate
	mtblAddBeveledBox(top, viseX, jawY, jawZ-viseD*0.32, viseW*0.96, viseH*0.94, viseD*0.45, 0.005)
	mtblAddBeveledBox(accent, viseX, jawY, jawZ+viseD*0.18, viseW, viseH, viseD*0.6, 0.006)

	// Twin steel guide rods
	rodR := mtblClamp(viseH*0.085, 0.007, 0.013)
	for _, xs := range []float64{-1, 1} {
		rx := viseX + xs*viseW*0.34
		mtblAddCylinder(accent, [3]float64{rx, jawY, W*0.5 - 0.04}, [3]float64{rx, jawY, jawZ + viseD*0.55}, rodR, rodR, 10, true, true)
	}
	// Central threaded screw spindle & hub
	screwR := rodR * 1.35
	hubZ := jawZ + viseD*0.75
	mtblAddCylinder(accent, [3]float64{viseX, jawY, W*0.5 - 0.04}, [3]float64{viseX, jawY, hubZ + 0.035}, screwR, screwR, 12, true, true)
	mtblAddCylinder(accent, [3]float64{viseX, jawY, hubZ}, [3]float64{viseX, jawY, hubZ + 0.032}, screwR*1.6, screwR*1.6, 12, true, true)
	// Cross-bar tommy handle
	handleHalf := mtblClamp(viseW*0.48, 0.09, 0.16)
	handleR := rodR * 0.85
	mtblAddCylinder(accent,
		[3]float64{viseX - handleHalf, jawY - 0.01, hubZ + 0.018},
		[3]float64{viseX + handleHalf, jawY + 0.01, hubZ + 0.018},
		handleR, handleR, 10, true, true)

	// Rear tool-pegboard backboard
	if opts.Backboard {
		boardH := mtblClamp(H*0.72, 0.38, 0.68)
		postS := legS * 0.72
		backZ := -W*0.5 + postS*0.5
		// Two vertical uprights
		for _, xs := range []float64{-1, 1} {
			mtblAddBox(legs, xs*lx, H+boardH*0.5, backZ, postS, boardH, postS)
		}
		// Top header rail & top tool ledge
		railT := postS * 0.85
		mtblAddBox(legs, 0, H+boardH-railT*0.5, backZ, lx*2.0+postS, railT, postS)
		ledgeD := mtblClamp(W*0.14, 0.08, 0.15)
		mtblAddBeveledBox(top, 0, H+boardH+0.014, backZ+ledgeD*0.35, L*0.96, 0.028, ledgeD, 0.004)

		// Pegboard panel
		panelT := 0.018
		panelH := boardH - railT - 0.02
		panelY := H + panelH*0.5 + 0.01
		mtblAddBox(legs, 0, panelY, backZ-postS*0.18, lx*2.0-postS*0.6, panelH, panelT)

		// Metallic magnetic tool strip + hanging pegs
		stripW := (lx*2.0 - postS*1.2) * 0.82
		stripY := H + boardH*0.66
		stripZ := backZ - postS*0.18 + panelT*0.5 + 0.008
		mtblAddBox(accent, 0, stripY, stripZ, stripW, 0.032, 0.016)

		pegCount := 5
		pegSpan := stripW * 0.86
		pegY := H + boardH*0.38
		for i := range pegCount {
			frac := 0.0
			if pegCount > 1 {
				frac = float64(i)/float64(pegCount-1) - 0.5
			}
			px := frac * pegSpan
			mtblAddCylinder(accent,
				[3]float64{px, pegY, stripZ - 0.006},
				[3]float64{px, pegY + 0.006, stripZ + 0.045},
				0.0055, 0.005, 8, false, true)
		}
	}
}

// mtblAddBanquet generates a long medieval great-hall feast table.
func mtblAddBanquet(top, legs, accent *mtblMeshBuilder, opts MeshTableOptions, rng *mtblRNG) {
	L, W, H := opts.Length, opts.Width, opts.Height
	topT := mtblClamp(H*0.075, 0.045, 0.085)
	topBotY := H - topT

	// Multi-plank tabletop with perimeter molding trim
	mtblAddPlankedTop(top, L, W, H, topT, opts.Planks, rng)
	trimH := topT * 0.45
	trimW := 0.018
	for _, zs := range []float64{-1, 1} {
		mtblAddBeveledBox(top, 0, topBotY+trimH*0.5, zs*(W*0.5+trimW*0.35), L+trimW*1.4, trimH, trimW, 0.004)
	}
	for _, xs := range []float64{-1, 1} {
		mtblAddBeveledBox(top, xs*(L*0.5+trimW*0.35), topBotY+trimH*0.5, 0, trimW, trimH, W+trimW*1.4, 0.004)
	}

	// Carved apron frame with recessed molding bands
	legS := mtblClamp(math.Min(L, W)*0.095, 0.06, 0.105)
	lx := L*0.5 - legS*1.15
	lz := W*0.5 - legS*1.15
	apronH := mtblClamp(H*0.14, 0.08, 0.14)
	apronT := legS * 0.42
	apronY := topBotY - apronH*0.5

	for _, zs := range []float64{-1, 1} {
		mtblAddBox(legs, 0, apronY, zs*lz, lx*2.0-legS*0.4, apronH, apronT)
		// Decorative raised molding strips along apron top & bottom
		mtblAddBox(legs, 0, topBotY-apronH+0.012, zs*(lz+apronT*0.42), lx*2.0-legS*0.9, 0.018, 0.014)
		mtblAddBox(legs, 0, topBotY-0.014, zs*(lz+apronT*0.42), lx*2.0-legS*0.9, 0.018, 0.014)
	}
	for _, xs := range []float64{-1, 1} {
		mtblAddBox(legs, xs*lx, apronY, 0, apronT, apronH, lz*2.0-legS*0.4)
		mtblAddBox(legs, xs*(lx+apronT*0.42), topBotY-apronH+0.012, 0, 0.014, 0.018, lz*2.0-legS*0.9)
	}

	// Turned baluster legs (4 legs, or 6 legs when L >= 2.2)
	legXs := []float64{-lx, lx}
	if L >= 2.2 {
		legXs = []float64{-lx, 0, lx}
	}
	footBlockH := mtblClamp(H*0.14, 0.07, 0.13)
	topBlockH := apronH * 1.05
	balBotY := footBlockH
	balTopY := topBotY - topBlockH
	balSpan := balTopY - balBotY
	balR := legS * 0.46

	for _, x := range legXs {
		for _, zs := range []float64{-1, 1} {
			z := zs * lz
			// Grounded square foot block (Y = 0..footBlockH)
			mtblAddBeveledBox(legs, x, footBlockH*0.5, z, legS, footBlockH, legS, legS*0.08)
			// Top square apron block
			mtblAddBox(legs, x, topBotY-topBlockH*0.5, z, legS, topBlockH, legS)
			// Turned baluster middle shaft
			if balSpan > 0.05 {
				prof := [][2]float64{
					{balR * 0.92, balBotY},
					{balR * 0.72, balBotY + balSpan*0.14},
					{balR * 1.02, balBotY + balSpan*0.32},
					{balR * 1.12, balBotY + balSpan*0.50},
					{balR * 0.96, balBotY + balSpan*0.68},
					{balR * 0.68, balBotY + balSpan*0.84},
					{balR * 0.92, balTopY},
				}
				mtblAddLathe(legs, x, z, prof, 16, true, true)
			}
		}
	}

	// H-stretcher rails connecting the legs at footBlockH
	strY := footBlockH * 0.65
	strH := mtblClamp(H*0.055, 0.035, 0.06)
	strW := legS * 0.55
	for _, x := range legXs {
		mtblAddBox(legs, x, strY, 0, strW, strH, lz*2.0-legS*0.4)
	}
	mtblAddBox(legs, 0, strY, 0, lx*2.0-legS*0.2, strH, strW)

	// Optional lower shelf
	if opts.Shelf {
		shelfT := mtblClamp(H*0.03, 0.02, 0.036)
		mtblAddPlankedTop(legs, lx*2.0-legS*0.6, lz*1.4, strY+strH*0.5+shelfT, shelfT, 3, rng)
	}

	// Optional draped table runner cloth
	if opts.Runner {
		runnerW := W * 0.34
		dropLen := math.Min(H*0.38, 0.34)
		mtblAddDrapedRunner(accent, L+trimW*1.6, runnerW, H+0.002, dropLen, 0.008)
	}
}

// mtblAddDrapedRunner generates a closed 3D cloth strip draped across the tabletop and down both ends.
func mtblAddDrapedRunner(b *mtblMeshBuilder, length, width, topY, dropLen, thickness float64) {
	halfL := length * 0.5
	halfW := width * 0.5
	curveR := 0.025
	if curveR > dropLen*0.35 {
		curveR = dropLen * 0.35
	}

	// Build a centerline path in the XY plane from left drop bottom -> left edge -> tabletop -> right edge -> right drop bottom.
	type pt2 struct{ x, y float64 }
	var path []pt2

	// Left hanging drop (bottom to curve start)
	dropSteps := 5
	for i := range dropSteps {
		t := float64(i) / float64(dropSteps)
		y := topY - dropLen + t*(dropLen-curveR)
		x := -halfL - curveR
		path = append(path, pt2{x, y})
	}
	// Left corner curve (quarter circle)
	curveSteps := 4
	for i := 0; i <= curveSteps; i++ {
		ang := math.Pi - float64(i)/float64(curveSteps)*(math.Pi*0.5)
		x := -halfL + math.Cos(ang)*curveR
		y := (topY - curveR) + math.Sin(ang)*curveR
		path = append(path, pt2{x, y})
	}
	// Flat tabletop middle
	path = append(path, pt2{0, topY})
	// Right corner curve
	for i := 0; i <= curveSteps; i++ {
		ang := math.Pi*0.5 - float64(i)/float64(curveSteps)*(math.Pi*0.5)
		x := halfL + math.Cos(ang)*curveR
		y := (topY - curveR) + math.Sin(ang)*curveR
		path = append(path, pt2{x, y})
	}
	// Right hanging drop (curve end to bottom)
	for i := 1; i <= dropSteps; i++ {
		t := float64(i) / float64(dropSteps)
		y := (topY - curveR) - t*(dropLen-curveR)
		x := halfL + curveR
		path = append(path, pt2{x, y})
	}

	// Sample across Z with subtle pleats on the hanging ends.
	zSteps := 6
	nP := len(path)
	topGrid := make([][][3]float64, nP)
	botGrid := make([][][3]float64, nP)

	for i := range nP {
		// Compute local tangent & outward normal in XY.
		var tx, ty float64
		switch {
		case i == 0:
			tx, ty = path[1].x-path[0].x, path[1].y-path[0].y
		case i == nP-1:
			tx, ty = path[i].x-path[i-1].x, path[i].y-path[i-1].y
		default:
			tx, ty = path[i+1].x-path[i-1].x, path[i+1].y-path[i-1].y
		}
		tl := math.Hypot(tx, ty)
		if tl <= mtblEps {
			tx, ty = 1, 0
		} else {
			tx /= tl
			ty /= tl
		}
		// Outward normal for path going left-to-right over top is (-ty, tx).
		nx, ny := -ty, tx

		// Subtle cloth pleat wave stronger near the hanging bottom ends.
		hangAmt := math.Max(0, (topY-curveR-path[i].y)/math.Max(dropLen, 0.05))

		topGrid[i] = make([][3]float64, zSteps+1)
		botGrid[i] = make([][3]float64, zSteps+1)
		for j := 0; j <= zSteps; j++ {
			zf := float64(j)/float64(zSteps)*2.0 - 1.0
			z := zf * halfW
			pleat := math.Sin(zf*math.Pi*2.0) * 0.005 * hangAmt
			topGrid[i][j] = [3]float64{
				path[i].x + nx*(thickness+pleat),
				path[i].y + ny*(thickness+pleat),
				z,
			}
			botGrid[i][j] = [3]float64{
				path[i].x + nx*pleat,
				path[i].y + ny*pleat,
				z,
			}
		}
	}

	// Emit outer (top), inner (bottom), and side-edge quads.
	for i := 0; i < nP-1; i++ {
		u0 := float64(i) / float64(nP-1)
		u1 := float64(i+1) / float64(nP-1)
		for j := range zSteps {
			v0 := float64(j) / float64(zSteps)
			v1 := float64(j+1) / float64(zSteps)
			// Outer cloth surface
			b.AddQuad(
				topGrid[i][j+1], topGrid[i+1][j+1], topGrid[i+1][j], topGrid[i][j],
				[2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0}, [2]float64{u0, v0},
			)
			// Inner cloth surface
			b.AddQuad(
				botGrid[i][j], botGrid[i+1][j], botGrid[i+1][j+1], botGrid[i][j+1],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
		// -Z edge
		b.AddQuad(
			botGrid[i+1][0], botGrid[i][0], topGrid[i][0], topGrid[i+1][0],
			[2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 0.05}, [2]float64{u1, 0.05},
		)
		// +Z edge
		b.AddQuad(
			botGrid[i][zSteps], botGrid[i+1][zSteps], topGrid[i+1][zSteps], topGrid[i][zSteps],
			[2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 0.05}, [2]float64{u0, 0.05},
		)
	}
	// Close the two hanging hem ends.
	for j := range zSteps {
		v0 := float64(j) / float64(zSteps)
		v1 := float64(j+1) / float64(zSteps)
		// Start hem (i = 0)
		b.AddQuad(
			botGrid[0][j+1], botGrid[0][j], topGrid[0][j], topGrid[0][j+1],
			[2]float64{v1, 0}, [2]float64{v0, 0}, [2]float64{v0, 0.05}, [2]float64{v1, 0.05},
		)
		// End hem (i = nP-1)
		b.AddQuad(
			botGrid[nP-1][j], botGrid[nP-1][j+1], topGrid[nP-1][j+1], topGrid[nP-1][j],
			[2]float64{v0, 0}, [2]float64{v1, 0}, [2]float64{v1, 0.05}, [2]float64{v0, 0.05},
		)
	}
}

// mtblAddSciFi generates a futuristic chamfered tactical briefing / holo-table.
func mtblAddSciFi(top, legs, accent *mtblMeshBuilder, opts MeshTableOptions) {
	L, W, H := opts.Length, opts.Width, opts.Height
	hullT := mtblClamp(H*0.13, 0.075, 0.14)
	recessD := math.Min(0.018, hullT*0.22)
	chamfer := math.Min(L, W) * 0.16
	rimW := mtblClamp(math.Min(L, W)*0.11, 0.06, 0.13)

	hullBotY := H - hullT
	deckY := H - recessD

	// Lower chamfered octagonal chassis hull
	mtblAddOctagonPrism(top, 0, hullBotY, deckY, 0, L, W, chamfer, hullT*0.18)

	// Recessed rim bezel around the perimeter
	mtblAddOctagonFrame(legs, 0, deckY, H, 0, L*0.98, W*0.98, chamfer*0.96, rimW)

	// Emissive-ready central display glass surface recessed inside the bezel
	dispL := L*0.98 - rimW*2.05
	dispW := W*0.98 - rimW*2.05
	dispChamfer := math.Max(0.015, chamfer*0.96-rimW*0.42)
	if dispL > 0.05 && dispW > 0.05 {
		mtblAddOctagonPrism(accent, 0, deckY-0.002, deckY+0.006, 0, dispL, dispW, dispChamfer, 0)
	}

	// Central holo-projector emitter ring & side indicator strips
	ringR := math.Min(dispL, dispW) * 0.24
	if ringR > 0.04 {
		ringProf := [][2]float64{
			{ringR * 0.84, deckY + 0.006},
			{ringR, deckY + 0.006},
			{ringR, deckY + 0.014},
			{ringR * 0.88, deckY + 0.016},
		}
		mtblAddLathe(legs, 0, 0, ringProf, 24, false, false)
	}
	// Side glowing accent strips along the front/back hull flanks
	stripL := L * 0.42
	for _, zs := range []float64{-1, 1} {
		mtblAddBox(accent, 0, hullBotY+hullT*0.42, zs*(W*0.5+0.002), stripL, 0.012, 0.006)
	}

	// Under-chassis central tech core housing
	coreH := hullT * 0.55
	mtblAddOctagonPrism(legs, 0, hullBotY-coreH, hullBotY, 0, L*0.64, W*0.58, chamfer*0.6, coreH*0.2)

	// Angled armored metal legs (twin pedestals at left & right)
	pedX := L * 0.30
	footH := mtblClamp(H*0.065, 0.04, 0.07)
	footL := mtblClamp(L*0.14, 0.12, 0.24)
	footW := W * 0.78
	colW := mtblClamp(L*0.075, 0.055, 0.11)
	colD := mtblClamp(W*0.095, 0.055, 0.10)

	for _, xs := range []float64{-1, 1} {
		// Grounded chamfered base pad (Y = 0..footH)
		mtblAddOctagonPrism(legs, xs*(pedX+L*0.05), 0, footH, 0, footL, footW, footL*0.25, footH*0.18)

		// Two splayed angled columns per pedestal leaning inward toward the core
		for _, zs := range []float64{-1, 1} {
			pBot := [3]float64{xs * (pedX + L*0.05), footH * 0.7, zs * footW * 0.34}
			pTop := [3]float64{xs * (pedX - L*0.04), hullBotY - coreH*0.35, zs * W * 0.22}
			mtblAddOrientedBox(legs, pBot, pTop, colW, colD)
		}
		// Horizontal armored brace between the two columns
		mtblAddBox(legs, xs*(pedX+L*0.01), H*0.32, 0, colW*0.85, colD*0.7, footW*0.56)
	}

	// Central spine beam linking the two pedestals
	spineY := H * 0.32
	mtblAddBeveledBox(legs, 0, spineY, 0, pedX*2.0, colD*0.75, colD*0.95, 0.008)

	// Optional lower equipment rack/shelf
	if opts.Shelf {
		shelfT := mtblClamp(H*0.035, 0.022, 0.04)
		shelfY := spineY + colD*0.38
		mtblAddOctagonPrism(legs, 0, shelfY, shelfY+shelfT, 0, pedX*1.85, W*0.48, chamfer*0.4, 0.005)
		mtblAddBox(accent, 0, shelfY+shelfT*0.5, W*0.24+0.002, pedX*1.1, 0.008, 0.005)
	}
}

// mtblGroundAndBounds shifts all non-empty builders along Y so global minY == 0
// and returns the final bounding box.
func mtblGroundAndBounds(builders []*mtblMeshBuilder) ([3]float64, [3]float64) {
	hasAny := false
	minV := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxV := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, b := range builders {
		for _, p := range b.positions {
			hasAny = true
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minV[0] {
				minV[0] = x
			}
			if y < minV[1] {
				minV[1] = y
			}
			if z < minV[2] {
				minV[2] = z
			}
			if x > maxV[0] {
				maxV[0] = x
			}
			if y > maxV[1] {
				maxV[1] = y
			}
			if z > maxV[2] {
				maxV[2] = z
			}
		}
	}
	if !hasAny {
		return [3]float64{}, [3]float64{}
	}

	shiftY := float32(-minV[1])
	if math.Abs(minV[1]) > 1e-7 {
		for _, b := range builders {
			for i := range b.positions {
				b.positions[i].Y += shiftY
			}
		}
		maxV[1] -= minV[1]
		minV[1] = 0
	}
	return [3]float64{mtblCleanZero(minV[0]), mtblCleanZero(minV[1]), mtblCleanZero(minV[2])},
		[3]float64{mtblCleanZero(maxV[0]), mtblCleanZero(maxV[1]), mtblCleanZero(maxV[2])}
}

// BuildMeshTableBuilt generates a grounded procedural table scene in memory.
func BuildMeshTableBuilt(opts MeshTableOptions) (*scenemodel.Built, MeshTableReport, error) {
	pal, err := mtblNormalizeOptions(&opts)
	if err != nil {
		return nil, MeshTableReport{}, err
	}

	rng := mtblNewRNG(opts.Seed)
	topB := &mtblMeshBuilder{}
	legsB := &mtblMeshBuilder{}
	accentB := &mtblMeshBuilder{}

	switch opts.Style {
	case MeshTableStyleTavern:
		mtblAddTavern(topB, legsB, accentB, opts, rng)
	case MeshTableStyleRound:
		mtblAddRound(topB, legsB, accentB, opts)
	case MeshTableStyleWorkbench:
		mtblAddWorkbench(topB, legsB, accentB, opts, rng)
	case MeshTableStyleBanquet:
		mtblAddBanquet(topB, legsB, accentB, opts, rng)
	case MeshTableStyleSciFi:
		mtblAddSciFi(topB, legsB, accentB, opts)
	}

	allBuilders := []*mtblMeshBuilder{topB, legsB, accentB}
	bMin, bMax := mtblGroundAndBounds(allBuilders)

	type bucket struct {
		builder *mtblMeshBuilder
		mat     scenemodel.Material
	}
	buckets := []bucket{
		{builder: topB, mat: pal.top},
		{builder: legsB, mat: pal.legs},
		{builder: accentB, mat: pal.accent},
	}

	root := scene3d.NewNode("main")
	tableNode := scene3d.NewNode("table")
	if err := root.AddChild(tableNode); err != nil {
		return nil, MeshTableReport{}, fmt.Errorf("gen mesh table: build scene graph: %w", err)
	}

	var (
		parts     []scenemodel.Part
		matNames  []string
		totalVert int
		totalTri  int
	)
	for _, bk := range buckets {
		if len(bk.builder.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.builder.positions,
				Normals:   bk.builder.normals,
				UVs:       bk.builder.uvs,
				Indices:   authorwinding.FaceOutward(bk.builder.positions, bk.builder.normals, bk.builder.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   bk.mat,
		})
		matNames = append(matNames, bk.mat.Name)
		totalVert += len(parts[len(parts)-1].Mesh.Positions)
		totalTri += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"table": tableNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   tableNode,
			Object: "table",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshTableReport{
		Style:     opts.Style,
		Length:    mtblCleanZero(opts.Length),
		Width:     mtblCleanZero(opts.Width),
		Height:    mtblCleanZero(opts.Height),
		Planks:    opts.Planks,
		Shelf:     opts.Shelf,
		Backboard: opts.Backboard,
		Runner:    opts.Runner,
		Seed:      opts.Seed,
		Parts:     len(parts),
		Materials: matNames,
		Vertices:  totalVert,
		Triangles: totalTri,
		BoundsMin: bMin,
		BoundsMax: bMax,
	}
	return built, rep, nil
}

// BuildMeshTableGLB generates a procedural table and writes the resulting GLB atomically to outPath.
func BuildMeshTableGLB(outPath string, opts MeshTableOptions) (MeshTableReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTableReport{}, errors.New("gen mesh table: output path is required")
	}

	built, rep, err := BuildMeshTableBuilt(opts)
	if err != nil {
		return MeshTableReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTableReport{}, fmt.Errorf("gen mesh table: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return MeshTableReport{}, fmt.Errorf("gen mesh table: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshtable-*.glb.tmp")
	if err != nil {
		return MeshTableReport{}, fmt.Errorf("gen mesh table: create temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return MeshTableReport{}, fmt.Errorf("gen mesh table: write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return MeshTableReport{}, fmt.Errorf("gen mesh table: close temp file: %w", err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return MeshTableReport{}, fmt.Errorf("gen mesh table: rename output: %w", err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}
