package sceneobject

import (
	"fmt"
	"math"
	"strings"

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

// Supported procedural game interior furniture pieces for BuildFurniture.
const (
	FurniturePieceTable     = "table"
	FurniturePieceChair     = "chair"
	FurniturePieceBed       = "bed"
	FurniturePieceBookshelf = "bookshelf"
	FurniturePieceDesk      = "desk"
	FurniturePieceCabinet   = "cabinet"
	FurniturePieceCouch     = "couch"
	FurniturePieceLamp      = "lamp"
	FurniturePieceRug       = "rug"
)

// Supported visual styles for BuildFurniture.
const (
	FurnitureStyleMedieval = "medieval"
	FurnitureStyleModern   = "modern"
	FurnitureStyleSciFi    = "scifi"
	FurnitureStyleTavern   = "tavern"
)

// Default parameters for procedural interior furniture generation.
const (
	DefaultFurniturePiece = FurniturePieceTable
	DefaultFurnitureStyle = FurnitureStyleMedieval
	DefaultFurnitureScale = 1.0
	DefaultFurnitureSeed  = int64(1)
)

// FurniturePieces returns all 9 supported interior furniture piece names in canonical order.
func FurniturePieces() []string {
	return []string{
		FurniturePieceTable,
		FurniturePieceChair,
		FurniturePieceBed,
		FurniturePieceBookshelf,
		FurniturePieceDesk,
		FurniturePieceCabinet,
		FurniturePieceCouch,
		FurniturePieceLamp,
		FurniturePieceRug,
	}
}

// FurnitureStyles returns all 4 supported furniture style names in canonical order.
func FurnitureStyles() []string {
	return []string{
		FurnitureStyleMedieval,
		FurnitureStyleModern,
		FurnitureStyleSciFi,
		FurnitureStyleTavern,
	}
}

// FurnitureSpec configures procedural game interior furniture generation.
// All pieces are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type FurnitureSpec struct {
	Piece string  `json:"piece"`
	Style string  `json:"style,omitempty"`
	Scale float64 `json:"scale,omitempty"`
	Seed  int64   `json:"seed,omitempty"`
}

// FurnitureStats summarizes a generated procedural furniture piece.
type FurnitureStats struct {
	Piece       string         `json:"piece"`
	Style       string         `json:"style"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type FurnitureMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type furnitureStylePalette struct {
	primary  FurnitureMatDef
	metal    FurnitureMatDef
	fabric   FurnitureMatDef
	accent   FurnitureMatDef
	emissive FurnitureMatDef
}

type resolvedFurnitureSpec struct {
	piece   string
	style   string
	scale   float64
	seed    int64
	palette furnitureStylePalette
}

func FurnColor(hex string) math3d.Vec4 {
	c, err := scenescatter.ParseCurveColor(hex)
	if err != nil {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}
	return c
}

func FurnEmissive(hex string, strength float32) math3d.Vec3 {
	c := FurnColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func resolveFurniturePalette(style string) (furnitureStylePalette, bool) {
	switch style {
	case FurnitureStyleMedieval:
		return furnitureStylePalette{
			primary:  FurnitureMatDef{Color: FurnColor("#543822"), Roughness: 0.78, Metallic: 0.0},
			metal:    FurnitureMatDef{Color: FurnColor("#2f3338"), Roughness: 0.42, Metallic: 0.85},
			fabric:   FurnitureMatDef{Color: FurnColor("#7a2228"), Roughness: 0.90, Metallic: 0.0},
			accent:   FurnitureMatDef{Color: FurnColor("#c8a96e"), Roughness: 0.84, Metallic: 0.04},
			emissive: FurnitureMatDef{Color: FurnColor("#ffaa38"), Roughness: 0.15, Metallic: 0.0, Emissive: FurnEmissive("#ffaa38", 2.8)},
		}, true
	case FurnitureStyleModern:
		return furnitureStylePalette{
			primary:  FurnitureMatDef{Color: FurnColor("#7c563a"), Roughness: 0.46, Metallic: 0.0},
			metal:    FurnitureMatDef{Color: FurnColor("#9ea6b0"), Roughness: 0.28, Metallic: 0.88},
			fabric:   FurnitureMatDef{Color: FurnColor("#54606d"), Roughness: 0.84, Metallic: 0.0},
			accent:   FurnitureMatDef{Color: FurnColor("#d6cfc2"), Roughness: 0.82, Metallic: 0.0},
			emissive: FurnitureMatDef{Color: FurnColor("#fff0cc"), Roughness: 0.12, Metallic: 0.0, Emissive: FurnEmissive("#fff0cc", 2.4)},
		}, true
	case FurnitureStyleSciFi:
		return furnitureStylePalette{
			primary:  FurnitureMatDef{Color: FurnColor("#485260"), Roughness: 0.36, Metallic: 0.65},
			metal:    FurnitureMatDef{Color: FurnColor("#222831"), Roughness: 0.30, Metallic: 0.82},
			fabric:   FurnitureMatDef{Color: FurnColor("#2e3844"), Roughness: 0.68, Metallic: 0.08},
			accent:   FurnitureMatDef{Color: FurnColor("#8ea4b8"), Roughness: 0.40, Metallic: 0.35},
			emissive: FurnitureMatDef{Color: FurnColor("#22d8f0"), Roughness: 0.12, Metallic: 0.0, Emissive: FurnEmissive("#22d8f0", 3.0)},
		}, true
	case FurnitureStyleTavern:
		return furnitureStylePalette{
			primary:  FurnitureMatDef{Color: FurnColor("#8c5c30"), Roughness: 0.82, Metallic: 0.0},
			metal:    FurnitureMatDef{Color: FurnColor("#3b3938"), Roughness: 0.48, Metallic: 0.80},
			fabric:   FurnitureMatDef{Color: FurnColor("#6b3c24"), Roughness: 0.72, Metallic: 0.02},
			accent:   FurnitureMatDef{Color: FurnColor("#315238"), Roughness: 0.90, Metallic: 0.0},
			emissive: FurnitureMatDef{Color: FurnColor("#ff9c2a"), Roughness: 0.18, Metallic: 0.0, Emissive: FurnEmissive("#ff9c2a", 2.6)},
		}, true
	default:
		return furnitureStylePalette{}, false
	}
}

func resolveFurnitureSpec(spec FurnitureSpec) (resolvedFurnitureSpec, error) {
	piece := strings.ToLower(strings.TrimSpace(spec.Piece))
	if piece == "" {
		piece = DefaultFurniturePiece
	}
	validPiece := false
	for _, p := range FurniturePieces() {
		if piece == p {
			validPiece = true
			break
		}
	}
	if !validPiece {
		return resolvedFurnitureSpec{}, fmt.Errorf("scene: unsupported furniture piece %q (want one of: %s)", spec.Piece, strings.Join(FurniturePieces(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultFurnitureStyle
	}
	palette, ok := resolveFurniturePalette(style)
	if !ok {
		return resolvedFurnitureSpec{}, fmt.Errorf("scene: unsupported furniture style %q (want one of: %s)", spec.Style, strings.Join(FurnitureStyles(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultFurnitureScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedFurnitureSpec{}, fmt.Errorf("scene: furniture scale must be positive, got %v", spec.Scale)
	}

	return resolvedFurnitureSpec{
		piece:   piece,
		style:   style,
		scale:   scale,
		seed:    spec.Seed,
		palette: palette,
	}, nil
}

// furnitureMeshBuilder extends propMeshBuilder with chamfered boxes, positioned lathes,
// and tilted box primitives tailored for interior furniture geometry.
type FurnitureMeshBuilder struct {
	sceneprop.PropMeshBuilder
}

// addLatheAt revolves a (y, r) profile around the vertical axis at (cx, cz).
func (b *FurnitureMeshBuilder) AddLatheAt(cx, cz float64, rings []sceneprop.LatheRing, segs int, capBottom, capTop bool) {
	start := len(b.Pos)
	b.AddLathe(rings, segs, capBottom, capTop)
	if cx == 0 && cz == 0 {
		return
	}
	dx := float32(cx)
	dz := float32(cz)
	for i := start; i < len(b.Pos); i++ {
		b.Pos[i].X += dx
		b.Pos[i].Z += dz
	}
}

// addTaperedLeg emits a vertical tapered cylinder centered at (cx, cz) from y0 to y1.
func (b *FurnitureMeshBuilder) addTaperedLeg(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-9 || (rBot <= 1e-9 && rTop <= 1e-9) {
		return
	}
	b.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: y0, R: rBot},
		{Y: y1, R: rTop},
	}, segs, true, true)
}

// addBeveledBox emits a box spanning [x0, x1] x [y0, y1] x [z0, z1] with chamfered
// top and bottom horizontal rims of width bevel.
func (b *FurnitureMeshBuilder) AddBeveledBox(x0, x1, y0, y1, z0, z1, bevel float64) {
	sx, sy, sz := x1-x0, y1-y0, z1-z0
	if sx <= 1e-9 || sy <= 1e-9 || sz <= 1e-9 {
		return
	}
	bv := min(bevel, min(sx, sz)*0.32)
	bv = min(bv, sy*0.32)
	if bv <= 1e-6 {
		b.AddBox(x0, x1, y0, y1, z0, z1)
		return
	}

	ix0, ix1 := x0+bv, x1-bv
	iz0, iz1 := z0+bv, z1-bv
	by0, by1 := y0+bv, y1-bv

	// Top (+Y) and bottom (-Y) flat caps.
	b.AddQuad(
		[3]float64{ix0, y1, iz1},
		[3]float64{ix1, y1, iz1},
		[3]float64{ix1, y1, iz0},
		[3]float64{ix0, y1, iz0},
		[3]float64{0, 1, 0},
	)
	b.AddQuad(
		[3]float64{ix0, y0, iz0},
		[3]float64{ix1, y0, iz0},
		[3]float64{ix1, y0, iz1},
		[3]float64{ix0, y0, iz1},
		[3]float64{0, -1, 0},
	)

	// Middle vertical side walls between by0 and by1.
	b.AddQuad([3]float64{x0, by0, z1}, [3]float64{x1, by0, z1}, [3]float64{x1, by1, z1}, [3]float64{x0, by1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, by0, z0}, [3]float64{x0, by0, z0}, [3]float64{x0, by1, z0}, [3]float64{x1, by1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, by0, z1}, [3]float64{x1, by0, z0}, [3]float64{x1, by1, z0}, [3]float64{x1, by1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, by0, z0}, [3]float64{x0, by0, z1}, [3]float64{x0, by1, z1}, [3]float64{x0, by1, z0}, [3]float64{-1, 0, 0})

	// Upper 45-degree bevel faces connecting outer rim at by1 to inner top cap at y1.
	invS2 := 1.0 / math.Sqrt2
	b.AddQuad([3]float64{x0, by1, z1}, [3]float64{x1, by1, z1}, [3]float64{ix1, y1, iz1}, [3]float64{ix0, y1, iz1}, [3]float64{0, invS2, invS2})
	b.AddQuad([3]float64{x1, by1, z0}, [3]float64{x0, by1, z0}, [3]float64{ix0, y1, iz0}, [3]float64{ix1, y1, iz0}, [3]float64{0, invS2, -invS2})
	b.AddQuad([3]float64{x1, by1, z1}, [3]float64{x1, by1, z0}, [3]float64{ix1, y1, iz0}, [3]float64{ix1, y1, iz1}, [3]float64{invS2, invS2, 0})
	b.AddQuad([3]float64{x0, by1, z0}, [3]float64{x0, by1, z1}, [3]float64{ix0, y1, iz1}, [3]float64{ix0, y1, iz0}, [3]float64{-invS2, invS2, 0})

	// Lower 45-degree bevel faces connecting inner bottom cap at y0 to outer rim at by0.
	b.AddQuad([3]float64{ix0, y0, iz1}, [3]float64{ix1, y0, iz1}, [3]float64{x1, by0, z1}, [3]float64{x0, by0, z1}, [3]float64{0, -invS2, invS2})
	b.AddQuad([3]float64{ix1, y0, iz0}, [3]float64{ix0, y0, iz0}, [3]float64{x0, by0, z0}, [3]float64{x1, by0, z0}, [3]float64{0, -invS2, -invS2})
	b.AddQuad([3]float64{ix1, y0, iz1}, [3]float64{ix1, y0, iz0}, [3]float64{x1, by0, z0}, [3]float64{x1, by0, z1}, [3]float64{invS2, -invS2, 0})
	b.AddQuad([3]float64{ix0, y0, iz0}, [3]float64{ix0, y0, iz1}, [3]float64{x0, by0, z1}, [3]float64{x0, by0, z0}, [3]float64{-invS2, -invS2, 0})
}

// addTiltedBoxZ emits an oriented box rotated by tiltZ radians around the Z axis,
// positioned so its lowest vertex rests cleanly on yBot.
func (b *FurnitureMeshBuilder) addTiltedBoxZ(cx, yBot, cz, sx, sy, sz, tiltZ float64) {
	c, s := math.Cos(tiltZ), math.Sin(tiltZ)
	ax := [3]float64{c, s, 0}
	ay := [3]float64{-s, c, 0}
	az := [3]float64{0, 0, 1}
	halfH := 0.5 * (sx*math.Abs(s) + sy*math.Abs(c))
	b.AddOrientedBox([3]float64{cx, yBot + halfH, cz}, ax, ay, az, sx, sy, sz)
}

// addTiltedBoxX emits an oriented box rotated by tiltX radians around the X axis,
// positioned so its lowest vertex rests cleanly on yBot.
func (b *FurnitureMeshBuilder) AddTiltedBoxX(cx, yBot, cz, sx, sy, sz, tiltX float64) {
	c, s := math.Cos(tiltX), math.Sin(tiltX)
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, c, s}
	az := [3]float64{0, -s, c}
	halfH := 0.5 * (sy*math.Abs(c) + sz*math.Abs(s))
	b.AddOrientedBox([3]float64{cx, yBot + halfH, cz}, ax, ay, az, sx, sy, sz)
}

type furnitureBuilders struct {
	primary     FurnitureMeshBuilder
	metal       FurnitureMeshBuilder
	fabric      FurnitureMeshBuilder
	accent      FurnitureMeshBuilder
	emissive    FurnitureMeshBuilder
	bookCrimson FurnitureMeshBuilder
	bookNavy    FurnitureMeshBuilder
	bookForest  FurnitureMeshBuilder
	bookOchre   FurnitureMeshBuilder
	bookPlum    FurnitureMeshBuilder
	bookPages   FurnitureMeshBuilder
}

func (fb *furnitureBuilders) bookCover(idx int) *FurnitureMeshBuilder {
	switch idx % 5 {
	case 0:
		return &fb.bookCrimson
	case 1:
		return &fb.bookNavy
	case 2:
		return &fb.bookForest
	case 3:
		return &fb.bookOchre
	default:
		return &fb.bookPlum
	}
}

// BuildFurniture generates a deterministic, ground-aligned (Y=0, facing +Z) interior
// furniture piece with style-specific silhouette and PBR material slots, world-scale UVs,
// unit normals, and glTF tangents.
func BuildFurniture(spec FurnitureSpec) (*sceneclothedit1.Scene, FurnitureStats, error) {
	norm, err := resolveFurnitureSpec(spec)
	if err != nil {
		return nil, FurnitureStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var fb furnitureBuilders

	switch norm.piece {
	case FurniturePieceTable:
		buildFurnitureTable(&fb, norm.style, norm.scale, rng)
	case FurniturePieceChair:
		buildFurnitureChair(&fb, norm.style, norm.scale, rng)
	case FurniturePieceBed:
		buildFurnitureBed(&fb, norm.style, norm.scale, rng)
	case FurniturePieceBookshelf:
		buildFurnitureBookshelf(&fb, norm.style, norm.scale, rng)
	case FurniturePieceDesk:
		buildFurnitureDesk(&fb, norm.style, norm.scale, rng)
	case FurniturePieceCabinet:
		buildFurnitureCabinet(&fb, norm.style, norm.scale, rng)
	case FurniturePieceCouch:
		buildFurnitureCouch(&fb, norm.style, norm.scale, rng)
	case FurniturePieceLamp:
		buildFurnitureLamp(&fb, norm.style, norm.scale, rng)
	case FurniturePieceRug:
		buildFurnitureRug(&fb, norm.style, norm.scale, rng)
	}

	type slotSpec struct {
		name    string
		builder *FurnitureMeshBuilder
		mat     FurnitureMatDef
	}
	pal := norm.palette
	slots := []slotSpec{
		{name: "primary", builder: &fb.primary, mat: pal.primary},
		{name: "metal", builder: &fb.metal, mat: pal.metal},
		{name: "fabric", builder: &fb.fabric, mat: pal.fabric},
		{name: "accent", builder: &fb.accent, mat: pal.accent},
		{name: "emissive", builder: &fb.emissive, mat: pal.emissive},
		{name: "book_crimson", builder: &fb.bookCrimson, mat: FurnitureMatDef{Color: FurnColor("#8b2635"), Roughness: 0.76, Metallic: 0.0}},
		{name: "book_navy", builder: &fb.bookNavy, mat: FurnitureMatDef{Color: FurnColor("#24426b"), Roughness: 0.74, Metallic: 0.0}},
		{name: "book_forest", builder: &fb.bookForest, mat: FurnitureMatDef{Color: FurnColor("#28593c"), Roughness: 0.78, Metallic: 0.0}},
		{name: "book_ochre", builder: &fb.bookOchre, mat: FurnitureMatDef{Color: FurnColor("#b57c2b"), Roughness: 0.72, Metallic: 0.04}},
		{name: "book_plum", builder: &fb.bookPlum, mat: FurnitureMatDef{Color: FurnColor("#59335c"), Roughness: 0.76, Metallic: 0.0}},
		{name: "book_pages", builder: &fb.bookPages, mat: FurnitureMatDef{Color: FurnColor("#e8dec8"), Roughness: 0.90, Metallic: 0.0}},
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
			return nil, FurnitureStats{}, fmt.Errorf("scene: furniture %s %s tangents: %w", norm.piece, sl.name, err)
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
			Name:        sl.name,
			DoubleSided: sl.name == "metal", // seen from both sides
			BaseColor:   sl.mat.Color,
			Roughness:   sl.mat.Roughness,
			Metallic:    sl.mat.Metallic,
			Emissive:    sl.mat.Emissive,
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
		return nil, FurnitureStats{}, fmt.Errorf("scene: furniture %q (%s) produced no geometry", norm.piece, norm.style)
	}

	nodeName := "furniture_" + norm.piece + "_" + norm.style
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, FurnitureStats{}, err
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

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := FurnitureStats{
		Piece:       norm.piece,
		Style:       norm.style,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// buildFurnitureTable constructs a dining or tavern table (~0.75m tall) with legs,
// apron, stretchers, and a beveled tabletop tailored to the chosen style.
func buildFurnitureTable(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	h := rng.RangeF(0.74, 0.76) * s

	switch style {
	case FurnitureStyleTavern:
		// Round tavern table with thick beveled tabletop, iron rim band, 4 sturdy legs, and X-stretcher.
		rad := rng.RangeF(0.60, 0.66) * s
		topT := 0.055 * s
		bevel := 0.014 * s
		yUnder := h - topT

		// Beveled circular tabletop via lathe profile.
		fb.primary.AddLathe([]sceneprop.LatheRing{
			{Y: yUnder, R: rad - bevel},
			{Y: yUnder + bevel, R: rad},
			{Y: h - bevel, R: rad},
			{Y: h, R: rad - bevel},
		}, 28, true, true)

		// Hammered iron rim band around the tabletop perimeter.
		fb.metal.AddLathe([]sceneprop.LatheRing{
			{Y: yUnder + bevel*0.7, R: rad + 0.005*s},
			{Y: h - bevel*0.7, R: rad + 0.005*s},
		}, 28, false, false)

		// Circular apron ring under tabletop.
		apronH := 0.085 * s
		fb.primary.AddCylinder(0, 0, yUnder-apronH, yUnder, rad*0.72, 24)

		// Four stout turned legs and low cross-stretchers.
		legDist := rad * 0.64
		for i := range 4 {
			ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
			lx := legDist * math.Cos(ang)
			lz := legDist * math.Sin(ang)
			fb.primary.AddLatheAt(lx, lz, []sceneprop.LatheRing{
				{Y: 0, R: 0.044 * s},
				{Y: 0.06 * s, R: 0.048 * s},
				{Y: 0.14 * s, R: 0.036 * s},
				{Y: 0.42 * s, R: 0.045 * s},
				{Y: yUnder, R: 0.042 * s},
			}, 12, true, true)
		}
		// X-stretcher bars connecting opposite legs.
		span := legDist * 2.0
		diagA := [3]float64{math.Sqrt2 * 0.5, 0, math.Sqrt2 * 0.5}
		diagB := [3]float64{-math.Sqrt2 * 0.5, 0, math.Sqrt2 * 0.5}
		up := [3]float64{0, 1, 0}
		fb.primary.AddOrientedBox([3]float64{0, 0.18 * s, 0}, diagA, up, diagB, span, 0.042*s, 0.042*s)
		fb.primary.AddOrientedBox([3]float64{0, 0.18 * s, 0}, diagB, up, sceneprop.PVecScale(diagA, -1), span, 0.042*s, 0.042*s)
		// Central iron boss at stretcher junction.
		fb.metal.AddBox(-0.045*s, 0.045*s, 0.155*s, 0.205*s, -0.045*s, 0.045*s)

	case FurnitureStyleModern:
		// Sleek rectangular walnut dining table with thin beveled top and tapered cylindrical legs.
		w := rng.RangeF(1.50, 1.62) * s
		d := rng.RangeF(0.82, 0.88) * s
		topT := 0.034 * s
		yUnder := h - topT

		fb.primary.AddBeveledBox(-w*0.5, w*0.5, yUnder, h, -d*0.5, d*0.5, 0.009*s)

		// Recessed steel apron frame.
		apronH := 0.048 * s
		apronT := 0.022 * s
		ax := w*0.5 - 0.08*s
		az := d*0.5 - 0.08*s
		fb.metal.AddBox(-ax, ax, yUnder-apronH, yUnder, az-apronT, az)
		fb.metal.AddBox(-ax, ax, yUnder-apronH, yUnder, -az, -az+apronT)
		fb.metal.AddBox(-ax, -ax+apronT, yUnder-apronH, yUnder, -az+apronT, az-apronT)
		fb.metal.AddBox(ax-apronT, ax, yUnder-apronH, yUnder, -az+apronT, az-apronT)

		// Four tapered legs with brushed metal ferrules at the floor.
		lx := ax - 0.02*s
		lz := az - 0.02*s
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.metal.addTaperedLeg(sx*lx, sz*lz, 0, 0.06*s, 0.018*s, 0.020*s, 14)
				fb.primary.addTaperedLeg(sx*lx, sz*lz, 0.06*s, yUnder, 0.020*s, 0.032*s, 14)
			}
		}

	case FurnitureStyleSciFi:
		// Cantilevered alloy table with twin floor skids, angled pedestal struts, and emissive trim.
		w := rng.RangeF(1.54, 1.66) * s
		d := rng.RangeF(0.84, 0.90) * s
		topT := 0.046 * s
		yUnder := h - topT

		fb.primary.AddBeveledBox(-w*0.5, w*0.5, yUnder, h, -d*0.5, d*0.5, 0.014*s)
		// Central inset tech pad on tabletop.
		fb.accent.AddBeveledBox(-w*0.36, w*0.36, h-0.002*s, h+0.005*s, -d*0.32, d*0.32, 0.002*s)
		// Emissive perimeter accent strip along front and back edges.
		fb.emissive.AddBox(-w*0.42, w*0.42, yUnder+0.016*s, yUnder+0.028*s, d*0.5-0.004*s, d*0.5+0.004*s)
		fb.emissive.AddBox(-w*0.42, w*0.42, yUnder+0.016*s, yUnder+0.028*s, -d*0.5-0.004*s, -d*0.5+0.004*s)

		// Under-deck chassis box.
		fb.metal.AddBeveledBox(-w*0.42, w*0.42, yUnder-0.055*s, yUnder, -d*0.34, d*0.34, 0.010*s)

		// Twin pedestal skids resting flush on Y=0 + angled struts + crossbar.
		px := w * 0.34
		for _, sx := range []float64{-1, 1} {
			cx := sx * px
			// Floor skid.
			fb.metal.AddBeveledBox(cx-0.055*s, cx+0.055*s, 0, 0.048*s, -d*0.38, d*0.38, 0.010*s)
			// Twin vertical/angled pedestal columns.
			fb.primary.AddBox(cx-0.042*s, cx+0.042*s, 0.045*s, yUnder-0.05*s, -0.18*s, -0.06*s)
			fb.primary.AddBox(cx-0.042*s, cx+0.042*s, 0.045*s, yUnder-0.05*s, 0.06*s, 0.18*s)
			// Metal collar plates.
			fb.metal.AddBox(cx-0.052*s, cx+0.052*s, 0.30*s, 0.38*s, -0.20*s, 0.20*s)
		}
		// Central tie-beam stretcher.
		fb.metal.AddBox(-px, px, 0.16*s, 0.22*s, -0.045*s, 0.045*s)

	default: // medieval
		// Heavy oak rectangular dining table with thick beveled top, deep apron, H-stretcher, and iron brackets.
		w := rng.RangeF(1.56, 1.70) * s
		d := rng.RangeF(0.84, 0.92) * s
		topT := 0.056 * s
		yUnder := h - topT

		fb.primary.AddBeveledBox(-w*0.5, w*0.5, yUnder, h, -d*0.5, d*0.5, 0.012*s)

		apronH := 0.095 * s
		apronT := 0.032 * s
		legW := 0.078 * s
		lx := w*0.5 - 0.11*s
		lz := d*0.5 - 0.10*s

		// Four stout square oak legs resting flush on Y=0.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx, cz := sx*lx, sz*lz
				fb.primary.AddBox(cx-legW*0.5, cx+legW*0.5, 0, yUnder, cz-legW*0.5, cz+legW*0.5)
				// Iron foot shoe & top corner bracket.
				fb.metal.AddBox(cx-legW*0.54, cx+legW*0.54, 0, 0.055*s, cz-legW*0.54, cz+legW*0.54)
				fb.metal.AddBox(cx-legW*0.56, cx+legW*0.56, yUnder-apronH*0.85, yUnder-0.01*s, cz-legW*0.56, cz+legW*0.56)
			}
		}

		// Deep apron rails.
		fb.primary.AddBox(-lx, lx, yUnder-apronH, yUnder, lz-apronT*0.5, lz+apronT*0.5)
		fb.primary.AddBox(-lx, lx, yUnder-apronH, yUnder, -lz-apronT*0.5, -lz+apronT*0.5)
		fb.primary.AddBox(-lx-apronT*0.5, -lx+apronT*0.5, yUnder-apronH, yUnder, -lz, lz)
		fb.primary.AddBox(lx-apronT*0.5, lx+apronT*0.5, yUnder-apronH, yUnder, -lz, lz)

		// Low H-stretcher.
		stY0, stY1 := 0.14*s, 0.195*s
		fb.primary.AddBox(-lx-0.025*s, -lx+0.025*s, stY0, stY1, -lz, lz)
		fb.primary.AddBox(lx-0.025*s, lx+0.025*s, stY0, stY1, -lz, lz)
		fb.primary.AddBox(-lx, lx, stY0+0.005*s, stY1-0.005*s, -0.028*s, 0.028*s)
	}
}

// buildFurnitureChair constructs a 4-legged chair (~0.45m seat height) with backrest,
// cross-slats, and seat cushion, facing +Z.
func buildFurnitureChair(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	seatH := rng.RangeF(0.44, 0.46) * s
	w := rng.RangeF(0.45, 0.49) * s
	d := rng.RangeF(0.45, 0.49) * s

	switch style {
	case FurnitureStyleModern:
		seatT := 0.032 * s
		cushT := 0.042 * s
		ySeatBot := seatH - seatT - cushT*0.5

		// Seat frame and plush upholstered cushion.
		fb.primary.AddBeveledBox(-w*0.5, w*0.5, ySeatBot, ySeatBot+seatT, -d*0.5, d*0.5, 0.006*s)
		fb.fabric.AddBeveledBox(-w*0.47, w*0.47, ySeatBot+seatT, seatH+cushT*0.5, -d*0.46, d*0.47, 0.014*s)

		// Four tapered legs resting on Y=0.
		lx, lz := w*0.42, d*0.41
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.metal.addTaperedLeg(sx*lx, sz*lz, 0, 0.04*s, 0.014*s, 0.015*s, 12)
				fb.primary.addTaperedLeg(sx*lx, sz*lz, 0.04*s, ySeatBot, 0.015*s, 0.022*s, 12)
			}
		}

		// Gently reclined rear stiles and two wide horizontal backrest slats.
		backH := 0.46 * s
		for _, sx := range []float64{-1, 1} {
			fb.primary.AddTiltedBoxX(sx*lx, ySeatBot+seatT*0.5, -lz-0.02*s, 0.032*s, backH, 0.030*s, -0.10)
		}
		fb.primary.AddTiltedBoxX(0, ySeatBot+seatT+0.15*s, -lz-0.035*s, w*0.90, 0.085*s, 0.024*s, -0.10)
		fb.primary.AddTiltedBoxX(0, ySeatBot+seatT+0.30*s, -lz-0.050*s, w*0.92, 0.115*s, 0.026*s, -0.10)
		// Subtle upholstered back pad on top slat.
		fb.fabric.AddTiltedBoxX(0, ySeatBot+seatT+0.31*s, -lz-0.036*s, w*0.80, 0.095*s, 0.020*s, -0.10)

	case FurnitureStyleSciFi:
		seatT := 0.038 * s
		cushT := 0.038 * s
		ySeatBot := seatH - seatT - cushT*0.5

		// Twin floor sled runners resting flush on Y=0.
		lx := w * 0.43
		for _, sx := range []float64{-1, 1} {
			cx := sx * lx
			fb.metal.AddBeveledBox(cx-0.022*s, cx+0.022*s, 0, 0.028*s, -d*0.46, d*0.46, 0.005*s)
			// Front and rear struts rising to seat chassis.
			fb.metal.AddBox(cx-0.018*s, cx+0.018*s, 0.024*s, ySeatBot, d*0.32, d*0.38)
			fb.metal.AddBox(cx-0.018*s, cx+0.018*s, 0.024*s, ySeatBot, -d*0.38, -d*0.32)
		}
		// Cross-brace under seat.
		fb.metal.AddBox(-lx, lx, 0.16*s, 0.19*s, -0.02*s, 0.02*s)

		// Alloy seat pan + sculpted tech-weave cushion.
		fb.primary.AddBeveledBox(-w*0.5, w*0.5, ySeatBot, ySeatBot+seatT, -d*0.5, d*0.5, 0.010*s)
		fb.fabric.AddBeveledBox(-w*0.45, w*0.45, ySeatBot+seatT, seatH+cushT*0.5, -d*0.44, d*0.45, 0.012*s)

		// Reclined armored backrest spine + segmented pads + vertical emissive accent.
		backH := 0.49 * s
		fb.primary.AddTiltedBoxX(0, ySeatBot+seatT*0.5, -d*0.46, w*0.82, backH, 0.036*s, -0.12)
		fb.fabric.AddTiltedBoxX(0, ySeatBot+seatT+0.06*s, -d*0.42, w*0.68, 0.15*s, 0.026*s, -0.12)
		fb.fabric.AddTiltedBoxX(0, ySeatBot+seatT+0.25*s, -d*0.44, w*0.72, 0.18*s, 0.026*s, -0.12)
		fb.emissive.AddTiltedBoxX(0, ySeatBot+seatT+0.12*s, -d*0.49, 0.028*s, 0.30*s, 0.012*s, -0.12)

	case FurnitureStyleTavern:
		// Rustic tavern chair with heavy legs, perimeter stretchers, leather seat cushion, and spindle back.
		seatT := 0.044 * s
		cushT := 0.032 * s
		ySeatBot := seatH - seatT - cushT*0.5

		lx, lz := w*0.42, d*0.42
		legR := 0.025 * s
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.primary.AddLatheAt(sx*lx, sz*lz, []sceneprop.LatheRing{
					{Y: 0, R: legR},
					{Y: 0.10 * s, R: legR * 1.12},
					{Y: 0.22 * s, R: legR * 0.90},
					{Y: ySeatBot, R: legR * 1.05},
				}, 10, true, true)
			}
		}
		// Stretchers.
		fb.primary.AddBox(-lx, lx, 0.14*s, 0.175*s, lz-0.015*s, lz+0.015*s)
		fb.primary.AddBox(-lx, lx, 0.14*s, 0.175*s, -lz-0.015*s, -lz+0.015*s)
		fb.primary.AddBox(-lx-0.015*s, -lx+0.015*s, 0.17*s, 0.205*s, -lz, lz)
		fb.primary.AddBox(lx-0.015*s, lx+0.015*s, 0.17*s, 0.205*s, -lz, lz)

		// Thick plank seat + worn leather cushion.
		fb.primary.AddBeveledBox(-w*0.5, w*0.5, ySeatBot, ySeatBot+seatT, -d*0.5, d*0.5, 0.008*s)
		fb.fabric.AddBeveledBox(-w*0.44, w*0.44, ySeatBot+seatT, seatH+cushT*0.5, -d*0.42, d*0.44, 0.010*s)

		// Backrest stiles, 3 vertical spindles, and heavy top rail.
		backTop := seatH + 0.45*s
		for _, sx := range []float64{-1, 1} {
			fb.primary.AddBox(sx*lx-0.024*s, sx*lx+0.024*s, ySeatBot+seatT, backTop, -lz-0.022*s, -lz+0.022*s)
		}
		fb.primary.AddBeveledBox(-w*0.50, w*0.50, backTop-0.075*s, backTop, -lz-0.028*s, -lz+0.028*s, 0.008*s)
		fb.primary.AddBox(-lx, lx, ySeatBot+seatT+0.08*s, ySeatBot+seatT+0.12*s, -lz-0.018*s, -lz+0.018*s)
		for _, fx := range []float64{-0.11, 0, 0.11} {
			fb.primary.AddCylinder(fx*s, -lz, ySeatBot+seatT+0.11*s, backTop-0.07*s, 0.014*s, 8)
		}
		// Iron corner straps on top rail.
		fb.metal.AddBox(-w*0.505, -w*0.44, backTop-0.068*s, backTop-0.008*s, -lz-0.032*s, -lz+0.032*s)
		fb.metal.AddBox(w*0.44, w*0.505, backTop-0.068*s, backTop-0.008*s, -lz-0.032*s, -lz+0.032*s)

	default: // medieval
		// High-backed timber chair with square legs, perimeter stretchers, cushion, cross-slats, and finials.
		seatT := 0.040 * s
		cushT := 0.040 * s
		ySeatBot := seatH - seatT - cushT*0.5
		backTop := seatH + 0.54*s
		legW := 0.044 * s
		lx, lz := w*0.43, d*0.43

		// Front legs stop under seat; rear posts continue up to form backrest stiles.
		for _, sx := range []float64{-1, 1} {
			fb.primary.AddBox(sx*lx-legW*0.5, sx*lx+legW*0.5, 0, ySeatBot, lz-legW*0.5, lz+legW*0.5)
			fb.primary.AddBox(sx*lx-legW*0.5, sx*lx+legW*0.5, 0, backTop, -lz-legW*0.5, -lz+legW*0.5)
			// Turned finials on rear posts.
			fb.primary.AddLatheAt(sx*lx, -lz, []sceneprop.LatheRing{
				{Y: backTop, R: 0.022 * s},
				{Y: backTop + 0.018*s, R: 0.014 * s},
				{Y: backTop + 0.042*s, R: 0.026 * s},
				{Y: backTop + 0.062*s, R: 0.006 * s},
			}, 10, true, true)
		}

		// Stretchers.
		fb.primary.AddBox(-lx, lx, 0.13*s, 0.165*s, lz-0.014*s, lz+0.014*s)
		fb.primary.AddBox(-lx, lx, 0.13*s, 0.165*s, -lz-0.014*s, -lz+0.014*s)
		fb.primary.AddBox(-lx-0.014*s, -lx+0.014*s, 0.15*s, 0.185*s, -lz, lz)
		fb.primary.AddBox(lx-0.014*s, lx+0.014*s, 0.15*s, 0.185*s, -lz, lz)

		// Seat board and crimson wool cushion.
		fb.primary.AddBeveledBox(-w*0.5, w*0.5, ySeatBot, ySeatBot+seatT, -d*0.5, d*0.5, 0.008*s)
		fb.fabric.AddBeveledBox(-w*0.44, w*0.44, ySeatBot+seatT, seatH+cushT*0.5, -d*0.40, d*0.44, 0.012*s)

		// Three horizontal cross-slats + vertical center splat + iron corner studs.
		for _, frac := range []float64{0.25, 0.56, 0.86} {
			sy := seatH + frac*(backTop-seatH)
			fb.primary.AddBox(-lx, lx, sy-0.032*s, sy+0.032*s, -lz-0.014*s, -lz+0.014*s)
		}
		fb.primary.AddBox(-0.045*s, 0.045*s, seatH+0.12*s, backTop-0.06*s, -lz-0.012*s, -lz+0.012*s)
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBox(sx*lx-0.026*s, sx*lx+0.026*s, backTop-0.095*s, backTop-0.055*s, -lz-0.025*s, -lz+0.025*s)
		}
	}
}

// buildFurnitureBed constructs a bed with frame, headboard/footboard, mattress,
// folded blanket, and pillows. Headboard sits at -Z, foot faces +Z.
func buildFurnitureBed(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	w := rng.RangeF(1.48, 1.56) * s
	l := rng.RangeF(2.04, 2.12) * s

	var (
		legH   float64
		frameH float64
		mattH  float64
		headH  float64
		footH  float64
	)

	switch style {
	case FurnitureStyleModern:
		legH = 0.14 * s
		frameH = 0.16 * s
		mattH = 0.22 * s
		headH = 1.08 * s
		footH = legH + frameH + 0.04*s

		// Four short tapered legs.
		lx, lz := w*0.46, l*0.46
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.metal.addTaperedLeg(sx*lx, sz*lz, 0, legH, 0.022*s, 0.032*s, 12)
			}
		}
		// Platform frame.
		fb.primary.AddBeveledBox(-w*0.5, w*0.5, legH, legH+frameH, -l*0.5, l*0.5, 0.012*s)
		// Upholstered headboard panel.
		fb.primary.AddBeveledBox(-w*0.52, w*0.52, legH, headH, -l*0.5-0.07*s, -l*0.5, 0.014*s)
		fb.fabric.AddBeveledBox(-w*0.48, w*0.48, legH+frameH+0.06*s, headH-0.05*s, -l*0.5-0.01*s, -l*0.5+0.045*s, 0.016*s)

	case FurnitureStyleSciFi:
		legH = 0.18 * s
		frameH = 0.16 * s
		mattH = 0.20 * s
		headH = 1.16 * s
		footH = legH + frameH + 0.08*s

		// Twin floor skids resting on Y=0.
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBeveledBox(sx*w*0.36-0.08*s, sx*w*0.36+0.08*s, 0, legH, -l*0.42, l*0.42, 0.014*s)
		}
		// Armored bunk chassis.
		fb.primary.AddBeveledBox(-w*0.52, w*0.52, legH, legH+frameH, -l*0.52, l*0.52, 0.020*s)
		// Under-chassis emissive accent strip along sides and foot.
		fb.emissive.AddBox(-w*0.525, -w*0.515, legH+0.04*s, legH+0.065*s, -l*0.44, l*0.44)
		fb.emissive.AddBox(w*0.515, w*0.525, legH+0.04*s, legH+0.065*s, -l*0.44, l*0.44)
		fb.emissive.AddBox(-w*0.42, w*0.42, legH+0.04*s, legH+0.065*s, l*0.515, l*0.525)

		// Headboard with glowing status bar and low foot rim.
		fb.primary.AddBeveledBox(-w*0.52, w*0.52, legH, headH, -l*0.52-0.08*s, -l*0.50, 0.022*s)
		fb.metal.AddBox(-w*0.44, w*0.44, headH-0.28*s, headH-0.14*s, -l*0.505, -l*0.485)
		fb.emissive.AddBox(-w*0.38, w*0.38, headH-0.23*s, headH-0.19*s, -l*0.49, -l*0.475)
		fb.primary.AddBeveledBox(-w*0.50, w*0.50, legH+frameH, footH, l*0.48, l*0.52, 0.010*s)

	case FurnitureStyleTavern:
		legH = 0.20 * s
		frameH = 0.16 * s
		mattH = 0.21 * s
		headH = 1.14 * s
		footH = 0.72 * s

		postW := 0.082 * s
		px, pz := w*0.5-postW*0.5, l*0.5-postW*0.5
		for _, sx := range []float64{-1, 1} {
			fb.primary.AddBox(sx*px-postW*0.5, sx*px+postW*0.5, 0, headH, -pz-postW*0.5, -pz+postW*0.5)
			fb.primary.AddBox(sx*px-postW*0.5, sx*px+postW*0.5, 0, footH, pz-postW*0.5, pz+postW*0.5)
		}
		// Side rails and horizontal plank headboard/footboard.
		fb.primary.AddBox(-w*0.5, w*0.5, legH, legH+frameH, -l*0.5+postW*0.4, l*0.5-postW*0.4)
		for i := range 3 {
			y0 := legH + frameH + 0.05*s + float64(i)*0.22*s
			fb.primary.AddBeveledBox(-px, px, y0, y0+0.19*s, -pz-0.024*s, -pz+0.024*s, 0.006*s)
		}
		fb.primary.AddBeveledBox(-px, px, legH+frameH+0.04*s, footH-0.05*s, pz-0.024*s, pz+0.024*s, 0.006*s)
		// Iron corner brackets.
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBox(sx*px-postW*0.54, sx*px+postW*0.54, legH+0.02*s, legH+frameH-0.02*s, pz-postW*0.54, pz+postW*0.54)
			fb.metal.AddBox(sx*px-postW*0.54, sx*px+postW*0.54, legH+0.02*s, legH+frameH-0.02*s, -pz-postW*0.54, -pz+postW*0.54)
		}

	default: // medieval
		legH = 0.22 * s
		frameH = 0.16 * s
		mattH = 0.20 * s
		headH = 1.24 * s
		footH = 0.80 * s

		postW := 0.088 * s
		px, pz := w*0.5-postW*0.5, l*0.5-postW*0.5
		for _, sx := range []float64{-1, 1} {
			fb.primary.AddBox(sx*px-postW*0.5, sx*px+postW*0.5, 0, headH, -pz-postW*0.5, -pz+postW*0.5)
			fb.primary.AddBox(sx*px-postW*0.5, sx*px+postW*0.5, 0, footH, pz-postW*0.5, pz+postW*0.5)
			// Turned post finials.
			for _, pair := range [][2]float64{{-pz, headH}, {pz, footH}} {
				fb.primary.AddLatheAt(sx*px, pair[0], []sceneprop.LatheRing{
					{Y: pair[1], R: 0.042 * s},
					{Y: pair[1] + 0.025*s, R: 0.026 * s},
					{Y: pair[1] + 0.068*s, R: 0.048 * s},
					{Y: pair[1] + 0.105*s, R: 0.010 * s},
				}, 12, true, true)
			}
		}
		// Frame box + paneled headboard & footboard with iron bands.
		fb.primary.AddBox(-w*0.5, w*0.5, legH, legH+frameH, -l*0.5+postW*0.4, l*0.5-postW*0.4)
		fb.primary.AddBeveledBox(-px, px, legH+frameH, headH-0.06*s, -pz-0.028*s, -pz+0.028*s, 0.008*s)
		fb.primary.AddBeveledBox(-px, px, legH+frameH, footH-0.05*s, pz-0.028*s, pz+0.028*s, 0.008*s)
		fb.metal.AddBox(-px+0.04*s, px-0.04*s, headH-0.22*s, headH-0.17*s, -pz-0.032*s, -pz+0.032*s)
		fb.metal.AddBox(-px+0.04*s, px-0.04*s, footH-0.16*s, footH-0.12*s, pz-0.032*s, pz+0.032*s)
	}

	// Mattress resting inside the frame.
	yMattBot := legH + frameH - 0.02*s
	yMattTop := yMattBot + mattH
	mw := w*0.5 - 0.055*s
	ml := l*0.5 - 0.085*s
	fb.accent.AddBeveledBox(-mw, mw, yMattBot, yMattTop, -ml, ml, 0.032*s)

	// Folded blanket covering the lower 62% of the bed (+Z end), with a top fold-back cuff.
	blanketZ0 := -ml * 0.24
	blanketZ1 := ml + 0.015*s
	fb.fabric.AddBeveledBox(-mw-0.018*s, mw+0.018*s, yMattBot+0.04*s, yMattTop+0.024*s, blanketZ0, blanketZ1, 0.022*s)
	// Folded blanket cuff along the top edge.
	fb.fabric.AddBeveledBox(-mw-0.022*s, mw+0.022*s, yMattTop+0.010*s, yMattTop+0.048*s, blanketZ0-0.02*s, blanketZ0+0.16*s, 0.014*s)

	// Two plump pillows near the headboard (-Z).
	pillowW := mw * 0.84
	pillowD := 0.34 * s
	pillowH := 0.13 * s
	pillowZ := -ml + pillowD*0.5 + 0.06*s
	for _, sx := range []float64{-1, 1} {
		pcx := sx * (mw*0.48 + rng.RangeF(-0.01, 0.01)*s)
		fb.accent.AddBeveledBox(pcx-pillowW*0.5, pcx+pillowW*0.5, yMattTop-0.01*s, yMattTop+pillowH, pillowZ-pillowD*0.5, pillowZ+pillowD*0.5, 0.036*s)
	}
}

// buildFurnitureBookshelf constructs an upright bookcase (~2.0m tall) with shelves
// and procedurally packed, variably sized, colored, and occasionally tilted books.
func buildFurnitureBookshelf(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	h := rng.RangeF(1.96, 2.04) * s
	w := rng.RangeF(0.98, 1.08) * s
	d := rng.RangeF(0.34, 0.38) * s

	sideT := 0.036 * s
	backT := 0.020 * s
	shelfT := 0.028 * s
	plinthH := 0.10 * s
	crownH := 0.07 * s
	numShelves := 5

	switch style {
	case FurnitureStyleModern:
		sideT = 0.026 * s
		shelfT = 0.022 * s
		plinthH = 0.12 * s
		crownH = 0.030 * s
		// Four slim tapered feet resting on Y=0.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.metal.addTaperedLeg(sx*(w*0.5-0.06*s), sz*(d*0.5-0.05*s), 0, plinthH, 0.014*s, 0.020*s, 10)
			}
		}
		// Clean carcass.
		fb.primary.AddBox(-w*0.5, -w*0.5+sideT, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(w*0.5-sideT, w*0.5, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(-w*0.5+sideT, w*0.5-sideT, plinthH, h-crownH, -d*0.5, -d*0.5+backT)
		fb.primary.AddBeveledBox(-w*0.5, w*0.5, h-crownH, h, -d*0.5, d*0.5, 0.006*s)

	case FurnitureStyleSciFi:
		sideT = 0.040 * s
		shelfT = 0.026 * s
		plinthH = 0.11 * s
		crownH = 0.08 * s
		// Heavy floor base plate.
		fb.metal.AddBeveledBox(-w*0.52, w*0.52, 0, plinthH, -d*0.52, d*0.52, 0.012*s)
		// Alloy side uprights + ribbed exterior rails.
		fb.primary.AddBox(-w*0.5, -w*0.5+sideT, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(w*0.5-sideT, w*0.5, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(-w*0.5+sideT, w*0.5-sideT, plinthH, h-crownH, -d*0.5, -d*0.5+backT)
		// Crown cap + under-crown emissive LED strip.
		fb.primary.AddBeveledBox(-w*0.52, w*0.52, h-crownH, h, -d*0.52, d*0.52, 0.014*s)
		fb.emissive.AddBox(-w*0.44, w*0.44, h-crownH-0.014*s, h-crownH, d*0.36, d*0.44)
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBox(sx*(w*0.5+0.004*s)-0.008*s, sx*(w*0.5+0.004*s)+0.008*s, plinthH+0.10*s, h-crownH-0.10*s, d*0.30, d*0.46)
		}

	case FurnitureStyleTavern:
		sideT = 0.044 * s
		shelfT = 0.032 * s
		plinthH = 0.10 * s
		crownH = 0.06 * s
		// Chunky plank base skirt & side walls.
		fb.primary.AddBox(-w*0.51, w*0.51, 0, plinthH, -d*0.5, d*0.51)
		fb.primary.AddBox(-w*0.5, -w*0.5+sideT, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(w*0.5-sideT, w*0.5, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(-w*0.5+sideT, w*0.5-sideT, plinthH, h-crownH, -d*0.5, -d*0.5+backT)
		fb.primary.AddBeveledBox(-w*0.53, w*0.53, h-crownH, h, -d*0.51, d*0.53, 0.010*s)
		// Iron corner brackets.
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBox(sx*(w*0.5-0.02*s)-0.028*s, sx*(w*0.5-0.02*s)+0.028*s, h-crownH-0.08*s, h-crownH, d*0.42, d*0.51)
		}

	default: // medieval
		// Stepped plinth, stout side walls, stepped cornice, and wrought-iron corner mounts.
		fb.primary.AddBeveledBox(-w*0.52, w*0.52, 0, plinthH, -d*0.5, d*0.52, 0.010*s)
		fb.primary.AddBox(-w*0.5, -w*0.5+sideT, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(w*0.5-sideT, w*0.5, plinthH, h-crownH, -d*0.5, d*0.5)
		fb.primary.AddBox(-w*0.5+sideT, w*0.5-sideT, plinthH, h-crownH, -d*0.5, -d*0.5+backT)
		fb.primary.AddBeveledBox(-w*0.54, w*0.54, h-crownH, h, -d*0.52, d*0.54, 0.014*s)
		// Iron corner brackets at top & bottom.
		for _, sx := range []float64{-1, 1} {
			for _, yPos := range []float64{plinthH + 0.04*s, h - crownH - 0.06*s} {
				fb.metal.AddBox(sx*(w*0.5-0.015*s)-0.024*s, sx*(w*0.5-0.015*s)+0.024*s, yPos-0.028*s, yPos+0.028*s, d*0.45, d*0.51)
			}
		}
	}

	// Horizontal shelves and procedurally packed books!
	innerX0 := -w*0.5 + sideT
	innerX1 := w*0.5 - sideT
	innerZ0 := -d*0.5 + backT
	innerZ1 := d*0.5 - 0.015*s

	usableH := (h - crownH) - plinthH
	bayH := usableH / float64(numShelves)

	for si := range numShelves {
		yShelfBot := plinthH + float64(si)*bayH
		yShelfTop := yShelfBot + shelfT
		fb.primary.AddBox(innerX0, innerX1, yShelfBot, yShelfTop, innerZ0, innerZ1)

		// Pack books across this shelf bay.
		maxBookH := bayH - shelfT - 0.045*s
		xCur := innerX0 + 0.015*s
		xLimit := innerX1 - 0.018*s
		bookIdx := 0

		for xCur < xLimit-0.04*s {
			// Occasionally insert a small open gap so the preceding or next book can lean.
			if bookIdx > 2 && rng.Float64() < 0.14 && xCur+0.12*s < xLimit {
				gap := rng.RangeF(0.05, 0.11) * s
				// Add a tilted leaning book right before the gap.
				bkT := rng.RangeF(0.024, 0.040) * s
				bkH := rng.RangeF(0.62, 0.84) * maxBookH
				bkD := rng.RangeF(0.64, 0.84) * (innerZ1 - innerZ0)
				tilt := rng.RangeF(0.18, 0.34) // leans right into the gap
				leanShift := 0.5*bkH*math.Sin(tilt) + bkT*0.5
				if xCur+leanShift+0.02*s < xLimit {
					cov := fb.bookCover(rng.Intn(5))
					bz := innerZ1 - bkD*0.5 - rng.RangeF(0.005, 0.025)*s
					cov.addTiltedBoxZ(xCur+leanShift*0.65, yShelfTop, bz, bkT, bkH, bkD, -tilt)
					xCur += leanShift + gap
					bookIdx++
					continue
				}
			}

			bkT := rng.RangeF(0.022, 0.048) * s
			if xCur+bkT > xLimit {
				break
			}
			bkH := rng.RangeF(0.58, 0.90) * maxBookH
			bkD := rng.RangeF(0.62, 0.88) * (innerZ1 - innerZ0)
			zFront := innerZ1 - rng.RangeF(0.004, 0.032)*s
			zBack := zFront - bkD

			cov := fb.bookCover(rng.Intn(5))
			// Book spine and covers (slightly taller/deeper than page block).
			cov.AddBox(xCur, xCur+bkT, yShelfTop, yShelfTop+bkH, zBack, zFront)
			// Recessed page block visible at the top edge.
			pageInset := min(0.004*s, bkT*0.22)
			fb.bookPages.AddBox(xCur+pageInset, xCur+bkT-pageInset, yShelfTop+bkH-0.002*s, yShelfTop+bkH+0.002*s, zBack+0.008*s, zFront-0.010*s)

			xCur += bkT + rng.RangeF(0.002, 0.006)*s
			bookIdx++
		}
	}
}

// buildFurnitureDesk constructs a writing/work desk (~0.75m tall) with side drawers,
// handles, modesty back panel, and a beveled desktop surface facing +Z.
func buildFurnitureDesk(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	h := rng.RangeF(0.74, 0.76) * s
	w := rng.RangeF(1.40, 1.50) * s
	d := rng.RangeF(0.68, 0.74) * s
	topT := 0.040 * s
	if style == FurnitureStyleModern {
		topT = 0.032 * s
	} else if style == FurnitureStyleMedieval || style == FurnitureStyleTavern {
		topT = 0.048 * s
	}
	yUnder := h - topT

	// Beveled desktop surface.
	fb.primary.AddBeveledBox(-w*0.5, w*0.5, yUnder, h, -d*0.5, d*0.5, 0.010*s)

	// Desk blotter / work pad on the left-center knee area.
	fb.fabric.AddBeveledBox(-w*0.40, w*0.08, h-0.001*s, h+0.006*s, -d*0.30, d*0.34, 0.002*s)

	// Right-side drawer pedestal housing 3 drawers facing +Z.
	pedW := w * 0.30
	pedX0 := w*0.5 - pedW - 0.03*s
	pedX1 := w*0.5 - 0.03*s
	pedZ0 := -d*0.5 + 0.04*s
	pedZ1 := d*0.5 - 0.05*s
	pedY0 := 0.06 * s
	if style == FurnitureStyleModern {
		pedY0 = 0.14 * s
	}

	// Pedestal carcass + legs/plinth down to Y=0.
	fb.primary.AddBox(pedX0, pedX1, pedY0, yUnder, pedZ0, pedZ1)
	if style == FurnitureStyleModern {
		for _, px := range []float64{pedX0 + 0.04*s, pedX1 - 0.04*s} {
			for _, pz := range []float64{pedZ0 + 0.04*s, pedZ1 - 0.04*s} {
				fb.metal.addTaperedLeg(px, pz, 0, pedY0, 0.014*s, 0.020*s, 10)
			}
		}
	} else {
		fb.primary.AddBox(pedX0-0.008*s, pedX1+0.008*s, 0, pedY0, pedZ0-0.005*s, pedZ1+0.005*s)
	}

	// Three stacked drawer fronts with metal pulls on +Z face.
	drawerPad := 0.022 * s
	drawerSpanY := (yUnder - pedY0) - 2*drawerPad
	drawerH := (drawerSpanY - 2*0.014*s) / 3.0
	for di := range 3 {
		dy0 := pedY0 + drawerPad + float64(di)*(drawerH+0.014*s)
		dy1 := dy0 + drawerH
		fb.primary.AddBeveledBox(pedX0+0.018*s, pedX1-0.018*s, dy0, dy1, pedZ1, pedZ1+0.022*s, 0.005*s)
		// Drawer handle.
		hcx := 0.5 * (pedX0 + pedX1)
		hcy := 0.5 * (dy0 + dy1)
		fb.metal.AddBox(hcx-0.055*s, hcx+0.055*s, hcy-0.010*s, hcy+0.010*s, pedZ1+0.022*s, pedZ1+0.044*s)
	}

	// Left-side support legs + top apron + modesty back panel.
	lx := -w*0.5 + 0.08*s
	lz := d*0.5 - 0.08*s
	switch style {
	case FurnitureStyleModern:
		for _, sz := range []float64{-1, 1} {
			fb.metal.addTaperedLeg(lx, sz*lz, 0, 0.05*s, 0.016*s, 0.018*s, 12)
			fb.primary.addTaperedLeg(lx, sz*lz, 0.05*s, yUnder, 0.018*s, 0.028*s, 12)
		}
		fb.primary.AddBox(lx, pedX0, yUnder-0.055*s, yUnder, -d*0.5+0.06*s, -d*0.5+0.085*s)
	case FurnitureStyleSciFi:
		fb.metal.AddBeveledBox(lx-0.04*s, lx+0.04*s, 0, 0.04*s, -d*0.44, d*0.44, 0.008*s)
		fb.primary.AddBox(lx-0.032*s, lx+0.032*s, 0.038*s, yUnder, -d*0.40, d*0.40)
		// Modesty panel & glowing edge trim.
		fb.metal.AddBox(lx, pedX0, 0.24*s, yUnder, -d*0.5+0.05*s, -d*0.5+0.08*s)
		fb.emissive.AddBox(-w*0.46, w*0.46, yUnder+0.012*s, yUnder+0.024*s, d*0.5-0.003*s, d*0.5+0.004*s)
	default: // medieval & tavern
		legW := 0.064 * s
		for _, sz := range []float64{-1, 1} {
			fb.primary.AddBox(lx-legW*0.5, lx+legW*0.5, 0, yUnder, sz*lz-legW*0.5, sz*lz+legW*0.5)
			fb.metal.AddBox(lx-legW*0.54, lx+legW*0.54, 0, 0.05*s, sz*lz-legW*0.54, sz*lz+legW*0.54)
		}
		// Side stretcher on left legs + modesty back panel + center knee drawer.
		fb.primary.AddBox(lx-0.022*s, lx+0.022*s, 0.16*s, 0.21*s, -lz, lz)
		fb.primary.AddBox(lx, pedX0, 0.22*s, yUnder, -d*0.5+0.05*s, -d*0.5+0.08*s)
		// Slim center pencil drawer above knee space.
		fb.primary.AddBeveledBox(lx+0.06*s, pedX0-0.04*s, yUnder-0.095*s, yUnder-0.015*s, d*0.5-0.09*s, d*0.5-0.05*s, 0.005*s)
		cx := 0.5 * (lx + 0.06*s + pedX0 - 0.04*s)
		fb.metal.AddBox(cx-0.045*s, cx+0.045*s, yUnder-0.062*s, yUnder-0.044*s, d*0.5-0.05*s, d*0.5-0.028*s)
	}
}

// buildFurnitureCabinet constructs a storage cupboard (~1.30m tall) with recessed
// framed door panels, hinges, and handles facing +Z.
func buildFurnitureCabinet(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	h := rng.RangeF(1.26, 1.38) * s
	w := rng.RangeF(0.92, 1.02) * s
	d := rng.RangeF(0.46, 0.52) * s

	plinthH := 0.10 * s
	topH := 0.055 * s
	if style == FurnitureStyleModern {
		plinthH = 0.14 * s
		topH = 0.032 * s
	}

	// Base legs or plinth resting flush on Y=0.
	switch style {
	case FurnitureStyleModern:
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.metal.addTaperedLeg(sx*(w*0.5-0.06*s), sz*(d*0.5-0.06*s), 0, plinthH, 0.016*s, 0.024*s, 12)
			}
		}
	case FurnitureStyleSciFi:
		fb.metal.AddBeveledBox(-w*0.52, w*0.52, 0, plinthH, -d*0.52, d*0.52, 0.012*s)
	default:
		fb.primary.AddBeveledBox(-w*0.52, w*0.52, 0, plinthH, -d*0.50, d*0.52, 0.008*s)
	}

	// Main cabinet carcass.
	yBody0 := plinthH
	yBody1 := h - topH
	fb.primary.AddBox(-w*0.5, w*0.5, yBody0, yBody1, -d*0.5, d*0.5-0.028*s)

	// Top overhanging beveled crown/lid.
	over := 0.024 * s
	if style == FurnitureStyleModern {
		over = 0.006 * s
	}
	fb.primary.AddBeveledBox(-w*0.5-over, w*0.5+over, yBody1, h, -d*0.5-over*0.5, d*0.5+over, 0.010*s)

	// Double doors on +Z face with recessed center panels, hinges, and handles.
	doorGap := 0.010 * s
	doorMargin := 0.028 * s
	doorW := (w - 2*doorMargin - doorGap) * 0.5
	doorY0 := yBody0 + 0.030*s
	doorY1 := yBody1 - 0.030*s
	zDoorBack := d*0.5 - 0.028*s
	zDoorFront := d * 0.5
	stileW := 0.058 * s

	for _, side := range []int{-1, 1} {
		var dx0, dx1 float64
		if side < 0 {
			dx0 = -w*0.5 + doorMargin
			dx1 = dx0 + doorW
		} else {
			dx1 = w*0.5 - doorMargin
			dx0 = dx1 - doorW
		}

		// Recessed inner panel (inset by 0.014m from door front).
		fb.accent.AddBox(dx0+stileW*0.7, dx1-stileW*0.7, doorY0+stileW*0.7, doorY1-stileW*0.7, zDoorBack, zDoorFront-0.014*s)

		// Raised perimeter stiles & rails forming the recessed door frame.
		fb.primary.AddBeveledBox(dx0, dx0+stileW, doorY0, doorY1, zDoorBack, zDoorFront, 0.004*s)
		fb.primary.AddBeveledBox(dx1-stileW, dx1, doorY0, doorY1, zDoorBack, zDoorFront, 0.004*s)
		fb.primary.AddBeveledBox(dx0+stileW, dx1-stileW, doorY0, doorY0+stileW, zDoorBack, zDoorFront, 0.004*s)
		fb.primary.AddBeveledBox(dx0+stileW, dx1-stileW, doorY1-stileW, doorY1, zDoorBack, zDoorFront, 0.004*s)

		// Exterior barrel hinges on the outer edge of each door.
		hingeX := dx0
		if side > 0 {
			hingeX = dx1
		}
		for _, hyFrac := range []float64{0.20, 0.80} {
			hy := doorY0 + hyFrac*(doorY1-doorY0)
			fb.metal.AddCylinder(hingeX, zDoorFront+0.004*s, hy-0.032*s, hy+0.032*s, 0.009*s, 8)
			if style == FurnitureStyleMedieval || style == FurnitureStyleTavern {
				// Wrought-iron strap extending across door face.
				strapX0, strapX1 := hingeX, hingeX+0.12*s
				if side > 0 {
					strapX0, strapX1 = hingeX-0.12*s, hingeX
				}
				fb.metal.AddBox(strapX0, strapX1, hy-0.016*s, hy+0.016*s, zDoorFront, zDoorFront+0.008*s)
			}
		}

		// Door handle near the inner seam.
		handleX := dx1 - 0.036*s
		if side > 0 {
			handleX = dx0 + 0.036*s
		}
		handleY := doorY0 + 0.52*(doorY1-doorY0)
		fb.metal.AddBox(handleX-0.010*s, handleX+0.010*s, handleY-0.065*s, handleY+0.065*s, zDoorFront+0.012*s, zDoorFront+0.030*s)
		fb.metal.AddBox(handleX-0.008*s, handleX+0.008*s, handleY-0.055*s, handleY-0.040*s, zDoorFront, zDoorFront+0.014*s)
		fb.metal.AddBox(handleX-0.008*s, handleX+0.008*s, handleY+0.040*s, handleY+0.055*s, zDoorFront, zDoorFront+0.014*s)
	}

	if style == FurnitureStyleSciFi {
		// Vertical glowing status strip along the center divider.
		fb.emissive.AddBox(-0.004*s, 0.004*s, doorY0+0.12*s, doorY1-0.12*s, zDoorFront-0.006*s, zDoorFront+0.004*s)
	}
}

// buildFurnitureCouch constructs a sofa or bench (~0.44m seat height, ~2.0m wide)
// with armrests, seat cushions, and reclined back cushions facing +Z.
func buildFurnitureCouch(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	w := rng.RangeF(1.90, 2.06) * s
	d := rng.RangeF(0.84, 0.90) * s
	seatH := rng.RangeF(0.43, 0.45) * s
	armW := 0.14 * s
	armH := 0.64 * s
	backH := 0.86 * s
	legH := 0.13 * s
	baseT := 0.14 * s

	if style == FurnitureStyleMedieval || style == FurnitureStyleTavern {
		armW = 0.10 * s
		legH = 0.18 * s
		baseT = 0.11 * s
	} else if style == FurnitureStyleSciFi {
		armW = 0.12 * s
		legH = 0.14 * s
		baseT = 0.13 * s
	}

	// Legs or base skids resting flush on Y=0.
	lx, lz := w*0.5-0.08*s, d*0.5-0.08*s
	switch style {
	case FurnitureStyleModern:
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.metal.addTaperedLeg(sx*lx, sz*lz, 0, legH, 0.018*s, 0.028*s, 12)
			}
		}
	case FurnitureStyleSciFi:
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBeveledBox(sx*(w*0.5-0.12*s)-0.05*s, sx*(w*0.5-0.12*s)+0.05*s, 0, legH, -d*0.44, d*0.44, 0.010*s)
		}
	default:
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				fb.primary.AddBox(sx*lx-0.036*s, sx*lx+0.036*s, 0, legH, sz*lz-0.036*s, sz*lz+0.036*s)
			}
		}
	}

	// Structural seat deck & rear backrest frame.
	yDeckTop := legH + baseT
	fb.primary.AddBeveledBox(-w*0.5, w*0.5, legH, yDeckTop, -d*0.5, d*0.5, 0.012*s)
	fb.primary.AddBeveledBox(-w*0.5, w*0.5, yDeckTop, backH, -d*0.5, -d*0.5+0.13*s, 0.016*s)

	// Left and right armrests.
	for _, sx := range []float64{-1, 1} {
		var ax0, ax1 float64
		if sx < 0 {
			ax0, ax1 = -w*0.5, -w*0.5+armW
		} else {
			ax0, ax1 = w*0.5-armW, w*0.5
		}
		if style == FurnitureStyleModern {
			fb.fabric.AddBeveledBox(ax0, ax1, legH+0.02*s, armH, -d*0.5+0.02*s, d*0.5-0.02*s, 0.024*s)
		} else {
			fb.primary.AddBeveledBox(ax0, ax1, yDeckTop, armH, -d*0.5+0.02*s, d*0.5-0.03*s, 0.016*s)
			// Padded arm cap.
			fb.fabric.AddBeveledBox(ax0+0.01*s, ax1-0.01*s, armH-0.01*s, armH+0.035*s, -d*0.42, d*0.42, 0.012*s)
		}
	}

	if style == FurnitureStyleSciFi {
		fb.emissive.AddBox(-w*0.42, w*0.42, legH+0.025*s, legH+0.048*s, d*0.5-0.004*s, d*0.5+0.004*s)
	} else if style == FurnitureStyleMedieval || style == FurnitureStyleTavern {
		for _, sx := range []float64{-1, 1} {
			fb.metal.AddBox(sx*(w*0.5-0.04*s)-0.025*s, sx*(w*0.5-0.04*s)+0.025*s, legH+0.02*s, yDeckTop-0.02*s, d*0.46, d*0.505)
		}
	}

	// Three segmented beveled seat cushions and three reclined back cushions.
	innerW := w - 2*armW - 0.02*s
	cushGap := 0.014 * s
	cushW := (innerW - 2*cushGap) / 3.0
	cushH := max(0.11*s, seatH-yDeckTop+0.02*s)
	cushZ0 := -d*0.5 + 0.14*s
	cushZ1 := d*0.5 + 0.02*s

	for ci := range 3 {
		cx0 := -innerW*0.5 + float64(ci)*(cushW+cushGap)
		cx1 := cx0 + cushW
		cx := 0.5 * (cx0 + cx1)
		fb.fabric.AddBeveledBox(cx0, cx1, yDeckTop-0.005*s, yDeckTop+cushH, cushZ0, cushZ1, 0.026*s)
		// Reclined back cushion resting on the seat cushion.
		fb.fabric.AddTiltedBoxX(cx, yDeckTop+cushH-0.02*s, -d*0.5+0.22*s, cushW-0.01*s, 0.39*s, 0.14*s, -0.18)
	}

	// Two decorative accent throw pillows at the outer corners.
	for _, sx := range []float64{-1, 1} {
		px := sx * (innerW*0.5 - 0.13*s)
		fb.accent.addTiltedBoxZ(px, yDeckTop+cushH-0.01*s, -d*0.5+0.34*s, 0.24*s, 0.24*s, 0.09*s, -sx*0.20)
	}
}

// buildFurnitureLamp constructs a standing floor lamp, medieval candelabra, sci-fi
// light pylon, or tavern lantern stand (~1.65m tall) with an emissive light source.
func buildFurnitureLamp(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	h := rng.RangeF(1.60, 1.72) * s

	switch style {
	case FurnitureStyleMedieval:
		// Wrought-iron standing candelabra with 3 branches, wax candles, and emissive flames.
		// Heavy stepped base + tripod feet resting on Y=0.
		fb.metal.AddLathe([]sceneprop.LatheRing{
			{Y: 0, R: 0.22 * s},
			{Y: 0.04 * s, R: 0.20 * s},
			{Y: 0.09 * s, R: 0.12 * s},
			{Y: 0.14 * s, R: 0.042 * s},
			{Y: 0.72 * s, R: 0.026 * s},
			{Y: 0.78 * s, R: 0.052 * s},
			{Y: 0.84 * s, R: 0.024 * s},
			{Y: h - 0.28*s, R: 0.022 * s},
		}, 16, true, true)

		// Three decorative iron tripod ribs at base.
		for i := range 3 {
			ang := float64(i) * 2.0 * math.Pi / 3.0
			ax := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
			ay := [3]float64{0, 1, 0}
			az := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
			center := [3]float64{ax[0] * 0.14 * s, 0.035 * s, ax[2] * 0.14 * s}
			fb.metal.AddOrientedBox(center, ax, ay, az, 0.24*s, 0.07*s, 0.035*s)
		}

		// Cross-arm bar holding 3 candle cups (center + left + right).
		armY := h - 0.30*s
		fb.metal.AddBox(-0.26*s, 0.26*s, armY-0.018*s, armY+0.018*s, -0.018*s, 0.018*s)

		candlePositions := [][2]float64{{-0.24 * s, armY + 0.02*s}, {0, armY + 0.07*s}, {0.24 * s, armY + 0.02*s}}
		for _, cp := range candlePositions {
			cx, cy := cp[0], cp[1]
			// Drip cup.
			fb.metal.AddLatheAt(cx, 0, []sceneprop.LatheRing{
				{Y: cy - 0.02*s, R: 0.024 * s},
				{Y: cy + 0.01*s, R: 0.058 * s},
				{Y: cy + 0.022*s, R: 0.054 * s},
			}, 14, true, true)
			// Wax candle cylinder.
			candleTop := cy + 0.18*s
			fb.accent.AddCylinder(cx, 0, cy+0.018*s, candleTop, 0.024*s, 12)
			// Teardrop emissive flame.
			fb.emissive.AddLatheAt(cx, 0, []sceneprop.LatheRing{
				{Y: candleTop, R: 0.005 * s},
				{Y: candleTop + 0.022*s, R: 0.018 * s},
				{Y: candleTop + 0.052*s, R: 0.012 * s},
				{Y: candleTop + 0.078*s, R: 0.002 * s},
			}, 10, true, true)
		}

	case FurnitureStyleSciFi:
		// Sci-fi hexagonal/octagonal light pylon with glowing vertical emissive core & emitter fins.
		fb.metal.AddLathe([]sceneprop.LatheRing{
			{Y: 0, R: 0.24 * s},
			{Y: 0.06 * s, R: 0.22 * s},
			{Y: 0.14 * s, R: 0.15 * s},
		}, 8, true, true)

		// Central glowing emissive core column.
		fb.emissive.AddCylinder(0, 0, 0.14*s, h-0.10*s, 0.056*s, 12)

		// Four armored vertical emitter fins framing the core.
		for i := range 4 {
			ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
			ax := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
			ay := [3]float64{0, 1, 0}
			az := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
			center := [3]float64{ax[0] * 0.095 * s, 0.5 * (0.14*s + h - 0.08*s), ax[2] * 0.095 * s}
			fb.primary.AddOrientedBox(center, ax, ay, az, 0.055*s, h-0.22*s, 0.032*s)
		}

		// Intermediate stabilizer collar rings & top emitter cap.
		for _, frac := range []float64{0.35, 0.68} {
			ry := h * frac
			fb.metal.AddTorus([3]float64{0, ry, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, 0.105*s, 0.016*s, 16, 8)
		}
		fb.metal.AddLathe([]sceneprop.LatheRing{
			{Y: h - 0.12*s, R: 0.13 * s},
			{Y: h - 0.04*s, R: 0.10 * s},
			{Y: h, R: 0.05 * s},
		}, 8, true, true)

	case FurnitureStyleTavern:
		// Rustic timber-and-iron floor lantern stand with cantilevered bracket & hanging lantern.
		fb.primary.AddBox(-0.22*s, 0.22*s, 0, 0.06*s, -0.055*s, 0.055*s)
		fb.primary.AddBox(-0.055*s, 0.055*s, 0, 0.06*s, -0.22*s, 0.22*s)
		// Main vertical timber post.
		fb.primary.AddBox(-0.042*s, 0.042*s, 0.05*s, h, -0.042*s, 0.042*s)
		// Iron collar and top cantilevered arm projecting toward +Z.
		fb.metal.AddBox(-0.048*s, 0.048*s, h-0.18*s, h-0.12*s, -0.048*s, 0.048*s)
		fb.metal.AddBox(-0.018*s, 0.018*s, h-0.06*s, h-0.02*s, 0, 0.30*s)

		// Hanging iron lantern at z = +0.26*s.
		lz := 0.26 * s
		lanTop := h - 0.12*s
		lanBot := lanTop - 0.28*s
		fb.metal.AddCylinder(0, lz, lanTop, h-0.05*s, 0.008*s, 8)
		fb.metal.AddLatheAt(0, lz, []sceneprop.LatheRing{
			{Y: lanTop - 0.04*s, R: 0.105 * s},
			{Y: lanTop + 0.02*s, R: 0.035 * s},
		}, 8, true, true)
		fb.metal.AddLatheAt(0, lz, []sceneprop.LatheRing{
			{Y: lanBot, R: 0.075 * s},
			{Y: lanBot + 0.03*s, R: 0.098 * s},
		}, 8, true, true)
		// Glowing amber emissive core inside the lantern.
		fb.emissive.AddCylinder(0, lz, lanBot+0.03*s, lanTop-0.04*s, 0.062*s, 10)
		// Four iron cage bars around the lantern core.
		for i := range 4 {
			ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
			bx := 0.088 * s * math.Cos(ang)
			bz := lz + 0.088*s*math.Sin(ang)
			fb.metal.AddCylinder(bx, bz, lanBot+0.02*s, lanTop-0.03*s, 0.008*s, 6)
		}

	default: // modern
		// Weighted circular base, slender brushed-steel stem, tapered fabric shade, and glowing bulb.
		fb.metal.AddLathe([]sceneprop.LatheRing{
			{Y: 0, R: 0.19 * s},
			{Y: 0.028 * s, R: 0.185 * s},
			{Y: 0.045 * s, R: 0.045 * s},
			{Y: h - 0.32*s, R: 0.015 * s},
		}, 20, true, true)

		// Emissive warm bulb at top of stem.
		bulbY0 := h - 0.30*s
		fb.emissive.AddLathe([]sceneprop.LatheRing{
			{Y: bulbY0, R: 0.022 * s},
			{Y: bulbY0 + 0.04*s, R: 0.055 * s},
			{Y: bulbY0 + 0.09*s, R: 0.050 * s},
			{Y: bulbY0 + 0.12*s, R: 0.012 * s},
		}, 16, true, true)

		// Tapered fabric drum shade (outer + inner wall via thin closed lathe).
		shadeY0 := h - 0.34*s
		shadeY1 := h
		rBot := 0.22 * s
		rTop := 0.16 * s
		tWall := 0.010 * s
		fb.fabric.AddLathe([]sceneprop.LatheRing{
			{Y: shadeY0, R: rBot - tWall},
			{Y: shadeY0, R: rBot},
			{Y: shadeY1, R: rTop},
			{Y: shadeY1, R: rTop - tWall},
			{Y: shadeY0, R: rBot - tWall},
		}, 24, false, false)
	}
}

// buildFurnitureRug constructs a woven floor carpet resting flat on Y = 0 with subtle
// thickness, decorative border trim, inner pattern accents, and style-specific edges.
func buildFurnitureRug(fb *furnitureBuilders, style string, s float64, rng *sceneprop.PropRNG) {
	w := rng.RangeF(1.65, 1.90) * s
	d := rng.RangeF(2.25, 2.55) * s
	thick := 0.015 * s
	borderW := 0.16 * s

	// Main woven rug field resting flush on Y=0.
	fb.fabric.AddBeveledBox(-w*0.5, w*0.5, 0, thick, -d*0.5, d*0.5, 0.004*s)

	// Decorative border trim raised subtly by 0.002m along all 4 sides.
	yTrim0 := thick - 0.001*s
	yTrim1 := thick + 0.0025*s
	inset := 0.06 * s
	bx0, bx1 := -w*0.5+inset, w*0.5-inset
	bz0, bz1 := -d*0.5+inset, d*0.5-inset

	fb.accent.AddBox(bx0, bx1, yTrim0, yTrim1, bz1-borderW, bz1)
	fb.accent.AddBox(bx0, bx1, yTrim0, yTrim1, bz0, bz0+borderW)
	fb.accent.AddBox(bx0, bx0+borderW, yTrim0, yTrim1, bz0+borderW, bz1-borderW)
	fb.accent.AddBox(bx1-borderW, bx1, yTrim0, yTrim1, bz0+borderW, bz1-borderW)

	switch style {
	case FurnitureStyleSciFi:
		// Metallic corner brackets + glowing perimeter trim strips.
		fb.metal.AddBox(-w*0.5, -w*0.5+0.20*s, 0, thick+0.004*s, -d*0.5, -d*0.5+0.20*s)
		fb.metal.AddBox(w*0.5-0.20*s, w*0.5, 0, thick+0.004*s, -d*0.5, -d*0.5+0.20*s)
		fb.metal.AddBox(-w*0.5, -w*0.5+0.20*s, 0, thick+0.004*s, d*0.5-0.20*s, d*0.5)
		fb.metal.AddBox(w*0.5-0.20*s, w*0.5, 0, thick+0.004*s, d*0.5-0.20*s, d*0.5)
		fb.emissive.AddBox(-w*0.36, w*0.36, thick, thick+0.003*s, d*0.5-0.035*s, d*0.5-0.015*s)
		fb.emissive.AddBox(-w*0.36, w*0.36, thick, thick+0.003*s, -d*0.5+0.015*s, -d*0.5+0.035*s)

	case FurnitureStyleModern:
		// Crisp geometric center stripes.
		for _, dz := range []float64{-0.35, 0, 0.35} {
			fb.accent.AddBox(-w*0.30, w*0.30, yTrim0, yTrim1, dz*s-0.045*s, dz*s+0.045*s)
		}

	default: // medieval & tavern
		// Center woven medallion diamond + fringe tassels along -Z and +Z ends.
		diagA := [3]float64{math.Sqrt2 * 0.5, 0, math.Sqrt2 * 0.5}
		diagB := [3]float64{-math.Sqrt2 * 0.5, 0, math.Sqrt2 * 0.5}
		up := [3]float64{0, 1, 0}
		medSide := min(w, d) * 0.28
		fb.accent.AddOrientedBox([3]float64{0, thick + 0.0015*s, 0}, diagA, up, diagB, medSide, 0.003*s, medSide)

		// Woven fringe tassels at both ends resting on Y=0.
		tasselCount := 14
		tasselLen := 0.075 * s
		tasselW := 0.028 * s
		for i := range tasselCount {
			tx := -w*0.46 + (w*0.92)*float64(i)/float64(tasselCount-1)
			fb.accent.AddBox(tx-tasselW*0.5, tx+tasselW*0.5, 0, thick*0.45, d*0.5, d*0.5+tasselLen)
			fb.accent.AddBox(tx-tasselW*0.5, tx+tasselW*0.5, 0, thick*0.45, -d*0.5-tasselLen, -d*0.5)
		}
	}
}
