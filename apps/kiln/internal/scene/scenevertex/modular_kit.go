package scenevertex

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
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

// Supported modular kit themes for BuildModularKit.
const (
	ModularThemeSciFi      = "scifi"
	ModularThemeDungeon    = "dungeon"
	ModularThemeIndustrial = "industrial"
	ModularThemeCastle     = "castle"
	ModularThemeOffice     = "office"
)

// Canonical 8-piece modular kit piece names.
const (
	ModularPieceWall        = "wall"
	ModularPieceWallDoor    = "wall_door"
	ModularPieceWallWindow  = "wall_window"
	ModularPieceCornerOuter = "corner_outer"
	ModularPieceCornerInner = "corner_inner"
	ModularPieceFloor       = "floor"
	ModularPieceCeiling     = "ceiling"
	ModularPiecePillar      = "pillar"
)

// Typed snap connector categories written to kit.json.
const (
	ModularConnectorWallEdge  = "wall_edge"
	ModularConnectorFloorEdge = "floor_edge"
	ModularConnectorDoorFrame = "door_frame"
	ModularConnectorPillarTop = "pillar_top"
)

// Default dimensions and validation tolerance for modular level kits.
const (
	DefaultModularTheme      = ModularThemeSciFi
	DefaultModularGrid       = 4.0
	DefaultModularWallHeight = 3.0
	DefaultModularTolerance  = 0.01

	ModularKitManifestVersion = 1
)

// ModularThemes returns all 5 supported modular kit themes in canonical order.
func ModularThemes() []string {
	return []string{
		ModularThemeSciFi,
		ModularThemeDungeon,
		ModularThemeIndustrial,
		ModularThemeCastle,
		ModularThemeOffice,
	}
}

// ModularKitPieces returns all 8 canonical modular kit pieces in generation order.
func ModularKitPieces() []string {
	return []string{
		ModularPieceWall,
		ModularPieceWallDoor,
		ModularPieceWallWindow,
		ModularPieceCornerOuter,
		ModularPieceCornerInner,
		ModularPieceFloor,
		ModularPieceCeiling,
		ModularPiecePillar,
	}
}

// ModularConnectorTypes returns all valid snap connector types.
func ModularConnectorTypes() []string {
	return []string{
		ModularConnectorWallEdge,
		ModularConnectorFloorEdge,
		ModularConnectorDoorFrame,
		ModularConnectorPillarTop,
	}
}

// ModularKitSpec configures generation of a full 8-piece grid-snapped modular kit.
type ModularKitSpec struct {
	Theme      string  `json:"theme,omitempty"`
	Grid       float64 `json:"grid,omitempty"`
	WallHeight float64 `json:"wallHeight,omitempty"`
}

// ModularSnapConnector describes one typed engine snap point on a modular piece.
type ModularSnapConnector struct {
	Name          string     `json:"name"`
	Position      [3]float64 `json:"position"`
	Normal        [3]float64 `json:"normal"`
	ConnectorType string     `json:"connectorType"`
}

// ModularKitPieceManifest records one piece's footprint, pivot, geometry stats and snap connectors.
type ModularKitPieceManifest struct {
	Piece         string                 `json:"piece"`
	File          string                 `json:"file"`
	GridFootprint [2]int                 `json:"gridFootprint"`
	Pivot         [3]float64             `json:"pivot"`
	Bounds        scenecore4.Box         `json:"bounds"`
	Vertices      int                    `json:"vertices"`
	Triangles     int                    `json:"triangles"`
	Materials     []string               `json:"materials"`
	HasTangents   bool                   `json:"hasTangents"`
	Connectors    []ModularSnapConnector `json:"connectors"`
}

// ModularKitManifest is the engine-ready kit.json manifest emitted alongside the 8 GLB pieces.
type ModularKitManifest struct {
	Version       int                       `json:"version"`
	Theme         string                    `json:"theme"`
	Grid          float64                   `json:"grid"`
	WallHeight    float64                   `json:"wallHeight"`
	WallThickness float64                   `json:"wallThickness"`
	SlabThickness float64                   `json:"slabThickness"`
	Units         string                    `json:"units"`
	Pieces        []ModularKitPieceManifest `json:"pieces"`
	// Tiles are what kiln wfc places in a cell when the kit lists them; older kits leave them out and wfc falls back to the pieces' connectors.
	Tiles []ModularKitTile `json:"tiles,omitempty"`
}

// Socket types of modular tiles: what crosses a tile's face at a point.
const (
	// ModularSocketRoom is a room's floor running on across the face.
	ModularSocketRoom = "room"
	// ModularSocketWall is a wall running on across the face.
	ModularSocketWall = "wall"
	// ModularSocketGround marks a tile's underside that only the ground may meet, since no tile offers it on top: a door stands on the ground storey.
	ModularSocketGround = "ground"
)

// ModularKitTile is what kiln wfc places in one grid cell: one or more of the kit's pieces, and sockets saying what crosses each face of the cell. Tiles exist because the stock walls stand on their cell's centre line while floors fill theirs, so piece by piece a floor can never meet the wall that encloses it; a tile puts the floor and the wall along its edge in one cell.
type ModularKitTile struct {
	Tile string `json:"tile"`
	// Weight is how often wfc draws the tile relative to the others; 0 or absent weighs 1.
	Weight float64           `json:"weight,omitempty"`
	Parts  []ModularTilePart `json:"parts"`
	// Sockets are typed points on the cell's faces, in the cell's frame as connectors are in a piece's; two tiles neighbour when the faces they share carry the same sockets at the same places.
	Sockets []ModularSnapConnector `json:"sockets"`
}

// ModularTilePart is one piece of a tile, placed from the cell's origin by Offset in metres and turned Rot degrees about +Y as rotY turns it, both in the tile's frame.
type ModularTilePart struct {
	Piece  string     `json:"piece"`
	Offset [3]float64 `json:"offset,omitzero"`
	Rot    int        `json:"rot,omitempty"`
}

// ModularKitPiece holds one built piece scene alongside its manifest entry.
type ModularKitPiece struct {
	Scene    *sceneclothedit1.Scene
	Manifest ModularKitPieceManifest
}

// ModularKitResult holds all 8 generated piece scenes and the complete kit manifest.
type ModularKitResult struct {
	Manifest ModularKitManifest
	Pieces   []ModularKitPiece
}

// ModularValidateOptions configures grid and pivot auditing of existing modular GLB assets.
type ModularValidateOptions struct {
	Grid       float64 `json:"grid,omitempty"`
	WallHeight float64 `json:"wallHeight,omitempty"`
	Tolerance  float64 `json:"tolerance,omitempty"`
}

// ModularValidationIssue records one grid, pivot, height or manifest violation.
type ModularValidationIssue struct {
	Piece    string `json:"piece"`
	File     string `json:"file"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// ModularPieceAudit summarizes validation measurements for one GLB piece.
type ModularPieceAudit struct {
	Piece       string                   `json:"piece"`
	File        string                   `json:"file"`
	Passed      bool                     `json:"passed"`
	Bounds      scenecore4.Box           `json:"bounds"`
	Size        [3]float64               `json:"size"`
	PivotOffset [3]float64               `json:"pivotOffset"`
	Overhang    [2]float64               `json:"overhang"`
	Issues      []ModularValidationIssue `json:"issues"`
}

// ModularValidationReport summarizes a modular kit or single-GLB grid audit.
type ModularValidationReport struct {
	Target     string                   `json:"target"`
	Grid       float64                  `json:"grid"`
	WallHeight float64                  `json:"wallHeight"`
	Tolerance  float64                  `json:"tolerance"`
	Passed     bool                     `json:"passed"`
	Checked    int                      `json:"checked"`
	Errors     int                      `json:"errors"`
	Warnings   int                      `json:"warnings"`
	Pieces     []ModularPieceAudit      `json:"pieces"`
	Issues     []ModularValidationIssue `json:"issues"`
}

type modularThemePalette struct {
	wallColor    math3d.Vec4
	wallRough    float32
	wallMetal    float32
	trimColor    math3d.Vec4
	trimRough    float32
	trimMetal    float32
	floorColor   math3d.Vec4
	floorRough   float32
	floorMetal   float32
	accentColor  math3d.Vec4
	accentRough  float32
	accentMetal  float32
	accentEmiss  math3d.Vec3
	accentEmStr  float32
	pillarSides  int
	hasMidRail   bool
	hasVerticals bool
	hasCeilingG  bool
}

type resolvedModularSpec struct {
	theme         string
	grid          float64
	wallHeight    float64
	wallThickness float64
	slabThickness float64
	doorWidth     float64
	doorHeight    float64
	windowWidth   float64
	windowHeight  float64
	sillHeight    float64
	pillarHalf    float64
	palette       modularThemePalette
}

func resolveModularSpec(spec ModularKitSpec) (resolvedModularSpec, error) {
	theme := strings.ToLower(strings.TrimSpace(spec.Theme))
	if theme == "" {
		theme = DefaultModularTheme
	}
	palette, ok := modularPaletteForTheme(theme)
	if !ok {
		return resolvedModularSpec{}, fmt.Errorf("scene: unsupported modular theme %q (want one of: %s)", spec.Theme, strings.Join(ModularThemes(), ", "))
	}

	grid := spec.Grid
	if grid == 0 {
		grid = DefaultModularGrid
	}
	if !sceneprop.IsPositiveFinite(grid) || grid < 0.5 || grid > 64.0 {
		return resolvedModularSpec{}, fmt.Errorf("scene: modular grid must be in [0.5, 64] metres, got %v", spec.Grid)
	}

	wallHeight := spec.WallHeight
	if wallHeight == 0 {
		wallHeight = DefaultModularWallHeight
	}
	if !sceneprop.IsPositiveFinite(wallHeight) || wallHeight < 0.5 || wallHeight > 32.0 {
		return resolvedModularSpec{}, fmt.Errorf("scene: modular wall-height must be in [0.5, 32] metres, got %v", spec.WallHeight)
	}

	wallThickness := clampF(grid*0.08, 0.16, min(0.40, grid*0.25))
	slabThickness := clampF(grid*0.05, 0.12, min(0.24, wallHeight*0.25))

	doorWidth := clampF(grid*0.38, min(0.85, grid*0.45), grid-2.0*wallThickness-0.20)
	if doorWidth < grid*0.25 {
		doorWidth = grid * 0.35
	}
	doorHeight := clampF(wallHeight*0.76, min(1.8, wallHeight*0.65), wallHeight-0.25)
	if doorHeight >= wallHeight-0.12 {
		doorHeight = wallHeight * 0.72
	}

	windowWidth := clampF(grid*0.44, min(0.80, grid*0.45), grid-2.0*wallThickness-0.20)
	if windowWidth < grid*0.25 {
		windowWidth = grid * 0.38
	}
	sillHeight := wallHeight * 0.30
	windowHeight := wallHeight * 0.42
	if sillHeight+windowHeight >= wallHeight-0.15 {
		windowHeight = wallHeight * 0.36
	}

	pillarHalf := clampF(wallThickness*0.85, 0.14, min(0.45, grid*0.22))

	return resolvedModularSpec{
		theme:         theme,
		grid:          grid,
		wallHeight:    wallHeight,
		wallThickness: wallThickness,
		slabThickness: slabThickness,
		doorWidth:     doorWidth,
		doorHeight:    doorHeight,
		windowWidth:   windowWidth,
		windowHeight:  windowHeight,
		sillHeight:    sillHeight,
		pillarHalf:    pillarHalf,
		palette:       palette,
	}, nil
}

func clampF(v, lo, hi float64) float64 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mustHexColor(hex string) math3d.Vec4 {
	c, err := scenescatter.ParseCurveColor(hex)
	if err != nil {
		return math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}
	}
	return c
}

func modularPaletteForTheme(theme string) (modularThemePalette, bool) {
	switch theme {
	case ModularThemeSciFi:
		return modularThemePalette{
			wallColor:    mustHexColor("#4c5664"),
			wallRough:    0.42,
			wallMetal:    0.55,
			trimColor:    mustHexColor("#272e38"),
			trimRough:    0.35,
			trimMetal:    0.75,
			floorColor:   mustHexColor("#353c46"),
			floorRough:   0.50,
			floorMetal:   0.45,
			accentColor:  mustHexColor("#38d9f5"),
			accentRough:  0.18,
			accentMetal:  0.15,
			accentEmiss:  math3d.Vec3{X: 0.22, Y: 0.85, Z: 0.96},
			accentEmStr:  2.2,
			pillarSides:  8,
			hasMidRail:   true,
			hasVerticals: true,
			hasCeilingG:  true,
		}, true
	case ModularThemeDungeon:
		return modularThemePalette{
			wallColor:    mustHexColor("#6d675e"),
			wallRough:    0.90,
			wallMetal:    0.0,
			trimColor:    mustHexColor("#433c35"),
			trimRough:    0.78,
			trimMetal:    0.18,
			floorColor:   mustHexColor("#544f48"),
			floorRough:   0.88,
			floorMetal:   0.0,
			accentColor:  mustHexColor("#2f2c29"),
			accentRough:  0.55,
			accentMetal:  0.65,
			pillarSides:  8,
			hasMidRail:   false,
			hasVerticals: true,
			hasCeilingG:  false,
		}, true
	case ModularThemeIndustrial:
		return modularThemePalette{
			wallColor:    mustHexColor("#7e8286"),
			wallRough:    0.76,
			wallMetal:    0.25,
			trimColor:    mustHexColor("#3b4046"),
			trimRough:    0.48,
			trimMetal:    0.72,
			floorColor:   mustHexColor("#5c5f63"),
			floorRough:   0.70,
			floorMetal:   0.35,
			accentColor:  mustHexColor("#d69e2e"),
			accentRough:  0.45,
			accentMetal:  0.20,
			pillarSides:  4,
			hasMidRail:   true,
			hasVerticals: true,
			hasCeilingG:  true,
		}, true
	case ModularThemeCastle:
		return modularThemePalette{
			wallColor:    mustHexColor("#a9a192"),
			wallRough:    0.86,
			wallMetal:    0.0,
			trimColor:    mustHexColor("#7c7468"),
			trimRough:    0.82,
			trimMetal:    0.0,
			floorColor:   mustHexColor("#898276"),
			floorRough:   0.84,
			floorMetal:   0.0,
			accentColor:  mustHexColor("#5b4636"),
			accentRough:  0.72,
			accentMetal:  0.10,
			pillarSides:  16,
			hasMidRail:   false,
			hasVerticals: true,
			hasCeilingG:  false,
		}, true
	case ModularThemeOffice:
		return modularThemePalette{
			wallColor:    mustHexColor("#e3e1dc"),
			wallRough:    0.80,
			wallMetal:    0.0,
			trimColor:    mustHexColor("#8e949c"),
			trimRough:    0.38,
			trimMetal:    0.45,
			floorColor:   mustHexColor("#787f87"),
			floorRough:   0.78,
			floorMetal:   0.0,
			accentColor:  mustHexColor("#8ec5dc"),
			accentRough:  0.12,
			accentMetal:  0.15,
			pillarSides:  4,
			hasMidRail:   false,
			hasVerticals: false,
			hasCeilingG:  true,
		}, true
	default:
		return modularThemePalette{}, false
	}
}

// BuildModularKit generates a complete 8-piece grid-snapped modular level kit
// with deterministic geometry, clean UVs/normals/tangents, zero boundary overhang,
// and an engine-ready kit.json snap-connector manifest.
func BuildModularKit(spec ModularKitSpec) (*ModularKitResult, error) {
	norm, err := resolveModularSpec(spec)
	if err != nil {
		return nil, err
	}

	pieceNames := ModularKitPieces()
	pieces := make([]ModularKitPiece, 0, len(pieceNames))
	manifestPieces := make([]ModularKitPieceManifest, 0, len(pieceNames))

	for _, name := range pieceNames {
		sc, pm, err := buildModularPiece(name, norm)
		if err != nil {
			return nil, err
		}
		pieces = append(pieces, ModularKitPiece{
			Scene:    sc,
			Manifest: pm,
		})
		manifestPieces = append(manifestPieces, pm)
	}

	manifest := ModularKitManifest{
		Version:       ModularKitManifestVersion,
		Theme:         norm.theme,
		Grid:          modularRound6(norm.grid),
		WallHeight:    modularRound6(norm.wallHeight),
		WallThickness: modularRound6(norm.wallThickness),
		SlabThickness: modularRound6(norm.slabThickness),
		Units:         "meters",
		Pieces:        manifestPieces,
		Tiles:         modularTiles(norm),
	}

	return &ModularKitResult{
		Manifest: manifest,
		Pieces:   pieces,
	}, nil
}

func modularRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func roundVec3(v [3]float64) [3]float64 {
	return [3]float64{modularRound6(v[0]), modularRound6(v[1]), modularRound6(v[2])}
}

// modularTiles are the stock kit's room tiles for kiln wfc. Each holds a floor; a wall, door or window runs along the cell's -Z edge just inside it, as corner_inner's wings run along -X and -Z, so rooms are rectangles of floor closed by walls whose outer faces are flush with the cell edges. The outer side of a wall carries no socket, so it faces empty cells or another room's wall. Under and over each tile the sockets repeat its walls, so storeys stack wall on wall, and a door's underside is ground, so doors stand on the ground storey only. corner_outer and ceiling take part in no tile.
func modularTiles(norm resolvedModularSpec) []ModularKitTile {
	h := modularRound6(norm.grid / 2)
	top := modularRound6(norm.wallHeight)
	lo := modularRound6(-norm.grid/2 + norm.wallThickness/2)
	sock := func(name, typ string, pos, n [3]float64) ModularSnapConnector {
		return ModularSnapConnector{Name: name, Position: pos, Normal: n, ConnectorType: typ}
	}
	floor := []ModularSnapConnector{
		sock("room_east", ModularSocketRoom, [3]float64{h, 0, 0}, [3]float64{1, 0, 0}),
		sock("room_west", ModularSocketRoom, [3]float64{-h, 0, 0}, [3]float64{-1, 0, 0}),
		sock("room_south", ModularSocketRoom, [3]float64{0, 0, h}, [3]float64{0, 0, 1}),
		sock("room_north", ModularSocketRoom, [3]float64{0, 0, -h}, [3]float64{0, 0, -1}),
		sock("room_bottom", ModularSocketRoom, [3]float64{0, 0, 0}, [3]float64{0, -1, 0}),
		sock("room_top", ModularSocketRoom, [3]float64{0, top, 0}, [3]float64{0, 1, 0}),
	}
	wall := func(bottom string) []ModularSnapConnector {
		return []ModularSnapConnector{
			sock("room_south", ModularSocketRoom, [3]float64{0, 0, h}, [3]float64{0, 0, 1}),
			sock("wall_east", ModularSocketWall, [3]float64{h, 0, lo}, [3]float64{1, 0, 0}),
			sock("wall_west", ModularSocketWall, [3]float64{-h, 0, lo}, [3]float64{-1, 0, 0}),
			sock("wall_bottom", bottom, [3]float64{0, 0, lo}, [3]float64{0, -1, 0}),
			sock("wall_top", ModularSocketWall, [3]float64{0, top, lo}, [3]float64{0, 1, 0}),
		}
	}
	corner := []ModularSnapConnector{
		sock("wall_east", ModularSocketWall, [3]float64{h, 0, lo}, [3]float64{1, 0, 0}),
		sock("wall_south", ModularSocketWall, [3]float64{lo, 0, h}, [3]float64{0, 0, 1}),
		sock("wall_bottom_x", ModularSocketWall, [3]float64{0, 0, lo}, [3]float64{0, -1, 0}),
		sock("wall_bottom_z", ModularSocketWall, [3]float64{lo, 0, 0}, [3]float64{0, -1, 0}),
		sock("wall_top_x", ModularSocketWall, [3]float64{0, top, lo}, [3]float64{0, 1, 0}),
		sock("wall_top_z", ModularSocketWall, [3]float64{lo, top, 0}, [3]float64{0, 1, 0}),
	}
	onFloor := func(piece string, offset [3]float64) []ModularTilePart {
		return []ModularTilePart{{Piece: ModularPieceFloor}, {Piece: piece, Offset: offset}}
	}
	edge := [3]float64{0, 0, lo}
	return []ModularKitTile{
		{Tile: ModularPieceFloor, Weight: 100, Parts: []ModularTilePart{{Piece: ModularPieceFloor}}, Sockets: floor},
		{Tile: ModularPieceWall, Weight: 50, Parts: onFloor(ModularPieceWall, edge), Sockets: wall(ModularSocketWall)},
		{Tile: ModularPieceWallDoor, Weight: 5, Parts: onFloor(ModularPieceWallDoor, edge), Sockets: wall(ModularSocketGround)},
		{Tile: ModularPieceWallWindow, Weight: 8, Parts: onFloor(ModularPieceWallWindow, edge), Sockets: wall(ModularSocketWall)},
		{Tile: ModularPieceCornerInner, Weight: 4, Parts: onFloor(ModularPieceCornerInner, [3]float64{}), Sockets: corner},
		{Tile: ModularPiecePillar, Weight: 3, Parts: onFloor(ModularPiecePillar, [3]float64{}), Sockets: floor},
	}
}

func buildModularPiece(piece string, norm resolvedModularSpec) (*sceneclothedit1.Scene, ModularKitPieceManifest, error) {
	var wallB, trimB, floorB, accentB sceneprop.ArchMeshBuilder
	var connectors []ModularSnapConnector

	switch piece {
	case ModularPieceWall:
		connectors = buildModularWall(&wallB, &trimB, &accentB, norm)
	case ModularPieceWallDoor:
		connectors = buildModularWallDoor(&wallB, &trimB, &accentB, norm)
	case ModularPieceWallWindow:
		connectors = buildModularWallWindow(&wallB, &trimB, &accentB, norm)
	case ModularPieceCornerOuter:
		connectors = buildModularCornerOuter(&wallB, &trimB, &accentB, norm)
	case ModularPieceCornerInner:
		connectors = buildModularCornerInner(&wallB, &trimB, &accentB, norm)
	case ModularPieceFloor:
		connectors = buildModularFloor(&floorB, &trimB, &accentB, norm)
	case ModularPieceCeiling:
		connectors = buildModularCeiling(&floorB, &trimB, &accentB, norm)
	case ModularPiecePillar:
		connectors = buildModularPillar(&wallB, &trimB, &accentB, norm)
	default:
		return nil, ModularKitPieceManifest{}, fmt.Errorf("scene: unknown modular piece %q", piece)
	}

	p := norm.palette
	type slotSpec struct {
		name      string
		builder   *sceneprop.ArchMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []slotSpec{
		{name: "wall", builder: &wallB, color: p.wallColor, roughness: p.wallRough, metallic: p.wallMetal},
		{name: "trim", builder: &trimB, color: p.trimColor, roughness: p.trimRough, metallic: p.trimMetal},
		{name: "floor", builder: &floorB, color: p.floorColor, roughness: p.floorRough, metallic: p.floorMetal},
		{
			name:      "accent",
			builder:   &accentB,
			color:     p.accentColor,
			roughness: p.accentRough,
			metallic:  p.accentMetal,
			emissive: math3d.Vec3{
				X: p.accentEmiss.X * p.accentEmStr,
				Y: p.accentEmiss.Y * p.accentEmStr,
				Z: p.accentEmiss.Z * p.accentEmStr,
			},
		},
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
			return nil, ModularKitPieceManifest{}, fmt.Errorf("scene: modular %s %s tangents: %w", piece, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, v := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(v.X))
			bounds.Min[1] = min(bounds.Min[1], float64(v.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(v.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(v.X))
			bounds.Max[1] = max(bounds.Max[1], float64(v.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(v.Z))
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
		return nil, ModularKitPieceManifest{}, fmt.Errorf("scene: modular piece %q produced no geometry", piece)
	}

	bounds.Min = roundVec3(bounds.Min)
	bounds.Max = roundVec3(bounds.Max)

	nodeName := "modular_" + piece
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, ModularKitPieceManifest{}, err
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
		Path:          piece + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	pm := ModularKitPieceManifest{
		Piece:         piece,
		File:          piece + ".glb",
		GridFootprint: [2]int{1, 1},
		Pivot:         [3]float64{0, 0, 0},
		Bounds:        bounds,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Materials:     usedMats,
		HasTangents:   hasTangents,
		Connectors:    connectors,
	}
	return sc, pm, nil
}

// modularWallRelief computes recessed core half-thickness and trim relief depth
// so all trim sits strictly inside [-halfT, +halfT] with zero boundary overhang.
func modularWallRelief(norm resolvedModularSpec) (coreHalfT, halfT, baseH, crownH float64) {
	halfT = norm.wallThickness * 0.5
	trimD := min(0.03, halfT*0.22)
	coreHalfT = halfT - trimD
	baseH = min(0.16, norm.wallHeight*0.07)
	crownH = min(0.14, norm.wallHeight*0.06)
	return
}

// addModularWallTrimSpan adds flush baseboard, crown and theme-specific relief bands
// on both faces of a wall span [x0, x1], strictly within [-halfT, +halfT].
func addModularWallTrimSpan(trim, accent *sceneprop.ArchMeshBuilder, x0, x1 float64, norm resolvedModularSpec) {
	if x1 <= x0+1e-4 {
		return
	}
	coreHalfT, halfT, baseH, crownH := modularWallRelief(norm)
	// Baseboard & crown molding flush to +/-halfT.
	trim.AddBox(x0, x1, 0, baseH, coreHalfT, halfT)
	trim.AddBox(x0, x1, 0, baseH, -halfT, -coreHalfT)
	trim.AddBox(x0, x1, norm.wallHeight-crownH, norm.wallHeight, coreHalfT, halfT)
	trim.AddBox(x0, x1, norm.wallHeight-crownH, norm.wallHeight, -halfT, -coreHalfT)

	// Optional mid-rail / dado band for sci-fi and industrial themes.
	if norm.palette.hasMidRail {
		railY0 := norm.wallHeight * 0.36
		railH := min(0.08, norm.wallHeight*0.03)
		trim.AddBox(x0, x1, railY0, railY0+railH, coreHalfT, halfT)
		trim.AddBox(x0, x1, railY0, railY0+railH, -halfT, -coreHalfT)
	}

	// Sci-fi emissive accent strip or industrial safety stripe.
	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		stripH := min(0.05, norm.wallHeight*0.02)
		stripY0 := norm.wallHeight - crownH - stripH - 0.04
		if norm.theme == ModularThemeIndustrial {
			stripY0 = baseH + 0.02
		}
		if stripY0 > baseH && stripY0+stripH < norm.wallHeight-crownH {
			accent.AddBox(x0, x1, stripY0, stripY0+stripH, coreHalfT, halfT)
			accent.AddBox(x0, x1, stripY0, stripY0+stripH, -halfT, -coreHalfT)
		}
	}
}

func addModularWallVerticalRibs(trim *sceneprop.ArchMeshBuilder, x0, x1 float64, norm resolvedModularSpec) {
	if !norm.palette.hasVerticals || x1-x0 < 0.4 {
		return
	}
	coreHalfT, halfT, baseH, crownH := modularWallRelief(norm)
	ribW := min(0.10, (x1-x0)*0.08)
	// Place end pilasters flush with x0 and x1 (never exceeding [x0, x1]).
	trim.AddBox(x0, x0+ribW, baseH, norm.wallHeight-crownH, coreHalfT, halfT)
	trim.AddBox(x0, x0+ribW, baseH, norm.wallHeight-crownH, -halfT, -coreHalfT)
	trim.AddBox(x1-ribW, x1, baseH, norm.wallHeight-crownH, coreHalfT, halfT)
	trim.AddBox(x1-ribW, x1, baseH, norm.wallHeight-crownH, -halfT, -coreHalfT)
}

func buildModularWall(wall, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	coreHalfT, _, _, _ := modularWallRelief(norm)

	// Main wall core spanning exactly X in [-halfG, +halfG], Y in [0, H].
	wall.AddBox(-halfG, halfG, 0, norm.wallHeight, -coreHalfT, coreHalfT)
	addModularWallTrimSpan(trim, accent, -halfG, halfG, norm)
	addModularWallVerticalRibs(trim, -halfG, halfG, norm)

	// Add centered vertical rib on full wall for structural rhythm.
	if norm.palette.hasVerticals {
		coreH, halfT, baseH, crownH := modularWallRelief(norm)
		ribHalf := min(0.05, norm.grid*0.02)
		trim.AddBox(-ribHalf, ribHalf, baseH, norm.wallHeight-crownH, coreH, halfT)
		trim.AddBox(-ribHalf, ribHalf, baseH, norm.wallHeight-crownH, -halfT, -coreH)
	}

	return []ModularSnapConnector{
		{Name: "wall_left", Position: roundVec3([3]float64{-halfG, 0, 0}), Normal: [3]float64{-1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_right", Position: roundVec3([3]float64{halfG, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_bottom", Position: [3]float64{0, 0, 0}, Normal: [3]float64{0, -1, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "wall_top", Position: roundVec3([3]float64{0, norm.wallHeight, 0}), Normal: [3]float64{0, 1, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularWallDoor(wall, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	halfDW := norm.doorWidth * 0.5
	coreHalfT, halfT, baseH, crownH := modularWallRelief(norm)

	// Left pier, right pier, and header above doorway.
	wall.AddBox(-halfG, -halfDW, 0, norm.wallHeight, -coreHalfT, coreHalfT)
	wall.AddBox(halfDW, halfG, 0, norm.wallHeight, -coreHalfT, coreHalfT)
	wall.AddBox(-halfDW, halfDW, norm.doorHeight, norm.wallHeight, -coreHalfT, coreHalfT)

	// Doorway jambs & lintel frame flush to [-halfT, +halfT].
	frameW := min(0.10, min((halfG-halfDW)*0.45, norm.wallHeight-norm.doorHeight-crownH))
	if frameW < 0.04 {
		frameW = 0.04
	}
	// Left & right jambs spanning full wall thickness [-halfT, +halfT].
	trim.AddBox(-halfDW-frameW, -halfDW, 0, norm.doorHeight+frameW, -halfT, halfT)
	trim.AddBox(halfDW, halfDW+frameW, 0, norm.doorHeight+frameW, -halfT, halfT)
	// Header lintel across top of doorway.
	trim.AddBox(-halfDW-frameW, halfDW+frameW, norm.doorHeight, norm.doorHeight+frameW, -halfT, halfT)

	// Threshold sill strip flush at Y=0.
	threshH := min(0.03, baseH*0.35)
	trim.AddBox(-halfDW, halfDW, 0, threshH, -coreHalfT, coreHalfT)

	// Baseboard on piers and continuous crown molding across full span.
	trim.AddBox(-halfG, -halfDW-frameW, 0, baseH, coreHalfT, halfT)
	trim.AddBox(-halfG, -halfDW-frameW, 0, baseH, -halfT, -coreHalfT)
	trim.AddBox(halfDW+frameW, halfG, 0, baseH, coreHalfT, halfT)
	trim.AddBox(halfDW+frameW, halfG, 0, baseH, -halfT, -coreHalfT)
	trim.AddBox(-halfG, halfG, norm.wallHeight-crownH, norm.wallHeight, coreHalfT, halfT)
	trim.AddBox(-halfG, halfG, norm.wallHeight-crownH, norm.wallHeight, -halfT, -coreHalfT)

	// Accent strip above doorway header for scifi/industrial.
	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		stripH := min(0.05, norm.wallHeight*0.02)
		stripY0 := norm.doorHeight + frameW + 0.03
		if stripY0+stripH < norm.wallHeight-crownH {
			accent.AddBox(-halfDW, halfDW, stripY0, stripY0+stripH, coreHalfT, halfT)
			accent.AddBox(-halfDW, halfDW, stripY0, stripY0+stripH, -halfT, -coreHalfT)
		}
	}

	return []ModularSnapConnector{
		{Name: "wall_left", Position: roundVec3([3]float64{-halfG, 0, 0}), Normal: [3]float64{-1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_right", Position: roundVec3([3]float64{halfG, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "door_front", Position: roundVec3([3]float64{0, 0, halfT}), Normal: [3]float64{0, 0, 1}, ConnectorType: ModularConnectorDoorFrame},
		{Name: "door_back", Position: roundVec3([3]float64{0, 0, -halfT}), Normal: [3]float64{0, 0, -1}, ConnectorType: ModularConnectorDoorFrame},
		{Name: "wall_bottom", Position: [3]float64{0, 0, 0}, Normal: [3]float64{0, -1, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "wall_top", Position: roundVec3([3]float64{0, norm.wallHeight, 0}), Normal: [3]float64{0, 1, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularWallWindow(wall, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	halfWW := norm.windowWidth * 0.5
	winBot := norm.sillHeight
	winTop := norm.sillHeight + norm.windowHeight
	coreHalfT, halfT, baseH, crownH := modularWallRelief(norm)

	// Left pier, right pier, lower apron, and upper header.
	wall.AddBox(-halfG, -halfWW, 0, norm.wallHeight, -coreHalfT, coreHalfT)
	wall.AddBox(halfWW, halfG, 0, norm.wallHeight, -coreHalfT, coreHalfT)
	wall.AddBox(-halfWW, halfWW, 0, winBot, -coreHalfT, coreHalfT)
	wall.AddBox(-halfWW, halfWW, winTop, norm.wallHeight, -coreHalfT, coreHalfT)

	// Window casing frame flush within [-halfT, +halfT].
	frameW := min(0.08, min((halfG-halfWW)*0.4, norm.wallHeight-winTop-crownH))
	if frameW < 0.03 {
		frameW = 0.03
	}
	trim.AddBox(-halfWW-frameW, -halfWW, winBot-frameW, winTop+frameW, -halfT, halfT)
	trim.AddBox(halfWW, halfWW+frameW, winBot-frameW, winTop+frameW, -halfT, halfT)
	trim.AddBox(-halfWW-frameW, halfWW+frameW, winBot-frameW, winBot, -halfT, halfT)
	trim.AddBox(-halfWW-frameW, halfWW+frameW, winTop, winTop+frameW, -halfT, halfT)

	// Center vertical mullion bar (and cross-bar for industrial/dungeon).
	mullW := min(0.035, norm.windowWidth*0.04)
	trim.AddBox(-mullW*0.5, mullW*0.5, winBot, winTop, -coreHalfT*0.5, coreHalfT*0.5)
	if norm.theme == ModularThemeIndustrial || norm.theme == ModularThemeDungeon {
		midY := 0.5 * (winBot + winTop)
		trim.AddBox(-halfWW, halfWW, midY-mullW*0.5, midY+mullW*0.5, -coreHalfT*0.5, coreHalfT*0.5)
	}

	// Recessed glazing pane inside window opening for office/scifi/industrial.
	if norm.theme == ModularThemeOffice || norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		paneHalf := min(0.012, coreHalfT*0.18)
		accent.AddBox(-halfWW, halfWW, winBot, winTop, -paneHalf, paneHalf)
	}

	// Continuous baseboard and crown molding across full span.
	trim.AddBox(-halfG, halfG, 0, baseH, coreHalfT, halfT)
	trim.AddBox(-halfG, halfG, 0, baseH, -halfT, -coreHalfT)
	trim.AddBox(-halfG, halfG, norm.wallHeight-crownH, norm.wallHeight, coreHalfT, halfT)
	trim.AddBox(-halfG, halfG, norm.wallHeight-crownH, norm.wallHeight, -halfT, -coreHalfT)

	return []ModularSnapConnector{
		{Name: "wall_left", Position: roundVec3([3]float64{-halfG, 0, 0}), Normal: [3]float64{-1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_right", Position: roundVec3([3]float64{halfG, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_bottom", Position: [3]float64{0, 0, 0}, Normal: [3]float64{0, -1, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "wall_top", Position: roundVec3([3]float64{0, norm.wallHeight, 0}), Normal: [3]float64{0, 1, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularCornerOuter(wall, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	coreHalfT, halfT, baseH, crownH := modularWallRelief(norm)

	// L-shaped outer corner with wings extending to X = +halfG and Z = +halfG,
	// meeting at the corner post [-halfT, +halfT] x [-halfT, +halfT].
	// Wing A along +X: X in [-coreHalfT, +halfG], Z in [-coreHalfT, +coreHalfT].
	wall.AddBox(-coreHalfT, halfG, 0, norm.wallHeight, -coreHalfT, coreHalfT)
	// Wing B along +Z: X in [-coreHalfT, +coreHalfT], Z in [+coreHalfT, +halfG].
	wall.AddBox(-coreHalfT, coreHalfT, 0, norm.wallHeight, coreHalfT, halfG)

	// Corner reinforcement pilaster at [-halfT, +halfT] x [-halfT, +halfT].
	trim.AddBox(-halfT, halfT, 0, norm.wallHeight, -halfT, halfT)

	// Baseboard and crown along Wing A (+X) and Wing B (+Z).
	trim.AddBox(halfT, halfG, 0, baseH, coreHalfT, halfT)
	trim.AddBox(halfT, halfG, 0, baseH, -halfT, -coreHalfT)
	trim.AddBox(halfT, halfG, norm.wallHeight-crownH, norm.wallHeight, coreHalfT, halfT)
	trim.AddBox(halfT, halfG, norm.wallHeight-crownH, norm.wallHeight, -halfT, -coreHalfT)

	trim.AddBox(coreHalfT, halfT, 0, baseH, halfT, halfG)
	trim.AddBox(-halfT, -coreHalfT, 0, baseH, halfT, halfG)
	trim.AddBox(coreHalfT, halfT, norm.wallHeight-crownH, norm.wallHeight, halfT, halfG)
	trim.AddBox(-halfT, -coreHalfT, norm.wallHeight-crownH, norm.wallHeight, halfT, halfG)

	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		stripH := min(0.05, norm.wallHeight*0.02)
		stripY0 := norm.wallHeight - crownH - stripH - 0.04
		if norm.theme == ModularThemeIndustrial {
			stripY0 = baseH + 0.02
		}
		if stripY0 > baseH && stripY0+stripH < norm.wallHeight-crownH {
			accent.AddBox(halfT, halfG, stripY0, stripY0+stripH, coreHalfT, halfT)
			accent.AddBox(halfT, halfG, stripY0, stripY0+stripH, -halfT, -coreHalfT)
			accent.AddBox(coreHalfT, halfT, stripY0, stripY0+stripH, halfT, halfG)
			accent.AddBox(-halfT, -coreHalfT, stripY0, stripY0+stripH, halfT, halfG)
		}
	}

	return []ModularSnapConnector{
		{Name: "wall_east", Position: roundVec3([3]float64{halfG, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_south", Position: roundVec3([3]float64{0, 0, halfG}), Normal: [3]float64{0, 0, 1}, ConnectorType: ModularConnectorWallEdge},
		{Name: "corner_bottom", Position: [3]float64{0, 0, 0}, Normal: [3]float64{0, -1, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "corner_top", Position: roundVec3([3]float64{0, norm.wallHeight, 0}), Normal: [3]float64{0, 1, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularCornerInner(wall, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	T := norm.wallThickness
	coreHalfT, halfT, baseH, crownH := modularWallRelief(norm)
	trimD := halfT - coreHalfT

	// Concave L-corner hugging the -X and -Z perimeter of the grid cell [-halfG, +halfG]^2.
	// Wing A along -Z edge: X in [-halfG, +halfG], Z in [-halfG, -halfG + T].
	zInner := -halfG + T
	xInner := -halfG + T
	wall.AddBox(-halfG, halfG, 0, norm.wallHeight, -halfG, zInner-trimD)
	// Wing B along -X edge: X in [-halfG, -halfG + T], Z in [-halfG + T, +halfG].
	wall.AddBox(-halfG, xInner-trimD, 0, norm.wallHeight, zInner-trimD, halfG)

	// Interior concave corner trim column & baseboard/crown along interior faces.
	colW := min(0.14, T*0.5)
	trim.AddBox(xInner-trimD, xInner+colW, 0, norm.wallHeight, zInner-trimD, zInner+colW)

	// Baseboard & crown on Wing A interior (+Z face) and Wing B interior (+X face).
	trim.AddBox(xInner+colW, halfG, 0, baseH, zInner-trimD, zInner)
	trim.AddBox(xInner+colW, halfG, norm.wallHeight-crownH, norm.wallHeight, zInner-trimD, zInner)
	trim.AddBox(xInner-trimD, xInner, 0, baseH, zInner+colW, halfG)
	trim.AddBox(xInner-trimD, xInner, norm.wallHeight-crownH, norm.wallHeight, zInner+colW, halfG)

	// Outer perimeter cap trim to keep bounds exact at [-halfG, +halfG].
	trim.AddBox(-halfG, halfG, 0, baseH, -halfG, -halfG+trimD)
	trim.AddBox(-halfG, -halfG+trimD, 0, baseH, -halfG, halfG)

	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		stripH := min(0.05, norm.wallHeight*0.02)
		stripY0 := norm.wallHeight - crownH - stripH - 0.04
		if norm.theme == ModularThemeIndustrial {
			stripY0 = baseH + 0.02
		}
		if stripY0 > baseH && stripY0+stripH < norm.wallHeight-crownH {
			accent.AddBox(xInner+colW, halfG, stripY0, stripY0+stripH, zInner-trimD, zInner)
			accent.AddBox(xInner-trimD, xInner, stripY0, stripY0+stripH, zInner+colW, halfG)
		}
	}

	return []ModularSnapConnector{
		{Name: "wall_east", Position: roundVec3([3]float64{halfG, 0, -halfG + halfT}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "wall_south", Position: roundVec3([3]float64{-halfG + halfT, 0, halfG}), Normal: [3]float64{0, 0, 1}, ConnectorType: ModularConnectorWallEdge},
		{Name: "corner_bottom", Position: [3]float64{0, 0, 0}, Normal: [3]float64{0, -1, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "corner_top", Position: roundVec3([3]float64{0, norm.wallHeight, 0}), Normal: [3]float64{0, 1, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularFloor(floor, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	slab := norm.slabThickness
	border := min(0.14, norm.grid*0.06)
	lipH := min(0.025, slab*0.20)

	// Main structural slab below Y=0 so walking surface is flush at Y=0.
	floor.AddBox(-halfG, halfG, -slab, -lipH, -halfG, halfG)
	// Inner deck plate flush to Y=0.
	floor.AddBox(-halfG+border, halfG-border, -lipH, 0, -halfG+border, halfG-border)

	// Perimeter trim frame flush at Y=0 and exact [-halfG, +halfG] edges.
	trim.AddBox(-halfG, halfG, -lipH, 0, -halfG, -halfG+border)
	trim.AddBox(-halfG, halfG, -lipH, 0, halfG-border, halfG)
	trim.AddBox(-halfG, -halfG+border, -lipH, 0, -halfG+border, halfG-border)
	trim.AddBox(halfG-border, halfG, -lipH, 0, -halfG+border, halfG-border)

	// Subtle center accent inlay flush with Y=0 for sci-fi / industrial.
	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		inlay := min(0.08, norm.grid*0.03)
		accent.AddBox(-inlay, inlay, -lipH*0.5, 0, -halfG+border, halfG-border)
	}

	return []ModularSnapConnector{
		{Name: "floor_north", Position: roundVec3([3]float64{0, 0, -halfG}), Normal: [3]float64{0, 0, -1}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "floor_south", Position: roundVec3([3]float64{0, 0, halfG}), Normal: [3]float64{0, 0, 1}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "floor_west", Position: roundVec3([3]float64{-halfG, 0, 0}), Normal: [3]float64{-1, 0, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "floor_east", Position: roundVec3([3]float64{halfG, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularCeiling(floor, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	halfG := norm.grid * 0.5
	slab := norm.slabThickness
	beamH := min(0.06, slab*0.35)
	beamW := min(0.14, norm.grid*0.06)

	// Upper ceiling deck slab sitting from Y=beamH to Y=slab so placing at Y=wallHeight
	// makes the underside sit flush at Y=wallHeight.
	floor.AddBox(-halfG, halfG, beamH, slab, -halfG, halfG)

	// Perimeter coffer beams flush at Y=0 and exact [-halfG, +halfG].
	trim.AddBox(-halfG, halfG, 0, beamH, -halfG, -halfG+beamW)
	trim.AddBox(-halfG, halfG, 0, beamH, halfG-beamW, halfG)
	trim.AddBox(-halfG, -halfG+beamW, 0, beamH, -halfG+beamW, halfG-beamW)
	trim.AddBox(halfG-beamW, halfG, 0, beamH, -halfG+beamW, halfG-beamW)

	// Cross-beams for sci-fi, industrial and office grid ceilings.
	if norm.palette.hasCeilingG {
		midW := beamW * 0.5
		trim.AddBox(-midW, midW, 0, beamH, -halfG+beamW, halfG-beamW)
		trim.AddBox(-halfG+beamW, halfG-beamW, 0, beamH, -midW, midW)
	}

	// Recessed ceiling light panel flush inside coffer.
	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeOffice {
		lightHalf := min(0.45, norm.grid*0.16)
		accent.AddBox(-lightHalf, lightHalf, beamH*0.5, beamH, -lightHalf, lightHalf)
	}

	return []ModularSnapConnector{
		{Name: "ceiling_north", Position: roundVec3([3]float64{0, 0, -halfG}), Normal: [3]float64{0, 0, -1}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "ceiling_south", Position: roundVec3([3]float64{0, 0, halfG}), Normal: [3]float64{0, 0, 1}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "ceiling_west", Position: roundVec3([3]float64{-halfG, 0, 0}), Normal: [3]float64{-1, 0, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "ceiling_east", Position: roundVec3([3]float64{halfG, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorFloorEdge},
	}
}

func buildModularPillar(wall, trim, accent *sceneprop.ArchMeshBuilder, norm resolvedModularSpec) []ModularSnapConnector {
	ph := norm.pillarHalf
	plinthH := min(0.24, norm.wallHeight*0.10)
	capH := min(0.22, norm.wallHeight*0.09)
	shaftHalf := ph * 0.78

	// Base plinth and top capital strictly within [-ph, +ph] x [0, H].
	trim.AddBox(-ph, ph, 0, plinthH, -ph, ph)
	trim.AddBox(-ph, ph, norm.wallHeight-capH, norm.wallHeight, -ph, ph)

	// Theme-specific shaft geometry.
	if norm.palette.pillarSides >= 8 {
		wall.AddCylinder(0, 0, plinthH, norm.wallHeight-capH, shaftHalf, norm.palette.pillarSides)
	} else if norm.theme == ModularThemeIndustrial {
		// Steel I-beam H-column shaft.
		flangeT := shaftHalf * 0.35
		webHalf := shaftHalf * 0.25
		wall.AddBox(-shaftHalf, shaftHalf, plinthH, norm.wallHeight-capH, -shaftHalf, -shaftHalf+flangeT)
		wall.AddBox(-shaftHalf, shaftHalf, plinthH, norm.wallHeight-capH, shaftHalf-flangeT, shaftHalf)
		wall.AddBox(-webHalf, webHalf, plinthH, norm.wallHeight-capH, -shaftHalf+flangeT, shaftHalf-flangeT)
	} else {
		wall.AddBox(-shaftHalf, shaftHalf, plinthH, norm.wallHeight-capH, -shaftHalf, shaftHalf)
	}

	// Collar accent ring for scifi/industrial.
	if norm.theme == ModularThemeSciFi || norm.theme == ModularThemeIndustrial {
		bandH := min(0.06, norm.wallHeight*0.025)
		bandY0 := norm.wallHeight - capH - bandH - 0.04
		if bandY0 > plinthH {
			bandHalf := min(ph, shaftHalf+0.02)
			accent.AddBox(-bandHalf, bandHalf, bandY0, bandY0+bandH, -bandHalf, bandHalf)
		}
	}

	return []ModularSnapConnector{
		{Name: "pillar_base", Position: [3]float64{0, 0, 0}, Normal: [3]float64{0, -1, 0}, ConnectorType: ModularConnectorFloorEdge},
		{Name: "pillar_top", Position: roundVec3([3]float64{0, norm.wallHeight, 0}), Normal: [3]float64{0, 1, 0}, ConnectorType: ModularConnectorPillarTop},
		{Name: "pillar_east", Position: roundVec3([3]float64{ph, 0, 0}), Normal: [3]float64{1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "pillar_west", Position: roundVec3([3]float64{-ph, 0, 0}), Normal: [3]float64{-1, 0, 0}, ConnectorType: ModularConnectorWallEdge},
		{Name: "pillar_south", Position: roundVec3([3]float64{0, 0, ph}), Normal: [3]float64{0, 0, 1}, ConnectorType: ModularConnectorWallEdge},
		{Name: "pillar_north", Position: roundVec3([3]float64{0, 0, -ph}), Normal: [3]float64{0, 0, -1}, ConnectorType: ModularConnectorWallEdge},
	}
}

// ValidateModularKit audits a directory of modular .glb pieces (and optional kit.json)
// or a single .glb file against the target metric grid, pivot alignment and wall height.
func ValidateModularKit(targetPath string, opts ModularValidateOptions) (*ModularValidationReport, error) {
	if strings.TrimSpace(targetPath) == "" {
		return nil, fmt.Errorf("scene: modular validate target path is required")
	}
	info, err := os.Stat(targetPath)
	if err != nil {
		return nil, fmt.Errorf("scene: modular validate target: %w", err)
	}

	tol := opts.Tolerance
	if tol == 0 {
		tol = DefaultModularTolerance
	}
	if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
		return nil, fmt.Errorf("scene: modular validate tolerance must be >= 0, got %v", opts.Tolerance)
	}

	grid := opts.Grid
	wallHeight := opts.WallHeight

	var manifest *ModularKitManifest
	manifestByFile := make(map[string]ModularKitPieceManifest)
	var glbFiles []string

	if info.IsDir() {
		manifestPath := filepath.Join(targetPath, "kit.json")
		if raw, err := os.ReadFile(manifestPath); err == nil {
			var m ModularKitManifest
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, fmt.Errorf("scene: parse %s: %w", manifestPath, err)
			}
			manifest = &m
			for _, pm := range m.Pieces {
				manifestByFile[strings.ToLower(pm.File)] = pm
			}
			if grid == 0 && m.Grid > 0 {
				grid = m.Grid
			}
			if wallHeight == 0 && m.WallHeight > 0 {
				wallHeight = m.WallHeight
			}
		}

		entries, err := os.ReadDir(targetPath)
		if err != nil {
			return nil, fmt.Errorf("scene: read dir %s: %w", targetPath, err)
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if strings.EqualFold(filepath.Ext(e.Name()), ".glb") {
				glbFiles = append(glbFiles, filepath.Join(targetPath, e.Name()))
			}
		}
		sort.Strings(glbFiles)
		if len(glbFiles) == 0 {
			return nil, fmt.Errorf("scene: no .glb files found in %s", targetPath)
		}
	} else {
		if !strings.EqualFold(filepath.Ext(targetPath), ".glb") {
			return nil, fmt.Errorf("scene: modular validate expects a directory or .glb file, got %q", targetPath)
		}
		glbFiles = []string{targetPath}
	}

	if grid == 0 {
		grid = DefaultModularGrid
	}
	if !sceneprop.IsPositiveFinite(grid) {
		return nil, fmt.Errorf("scene: modular validate grid must be positive, got %v", opts.Grid)
	}
	if wallHeight == 0 {
		wallHeight = DefaultModularWallHeight
	}
	if !sceneprop.IsPositiveFinite(wallHeight) {
		return nil, fmt.Errorf("scene: modular validate wall-height must be positive, got %v", opts.WallHeight)
	}

	report := &ModularValidationReport{
		Target:     targetPath,
		Grid:       modularRound6(grid),
		WallHeight: modularRound6(wallHeight),
		Tolerance:  tol,
		Passed:     true,
		Pieces:     make([]ModularPieceAudit, 0, len(glbFiles)),
		Issues:     []ModularValidationIssue{},
	}

	// If kit.json is present, verify every declared piece exists on disk and connectors are valid.
	if manifest != nil {
		validTypes := make(map[string]bool)
		for _, ct := range ModularConnectorTypes() {
			validTypes[ct] = true
		}
		halfG := grid * 0.5
		for _, pm := range manifest.Pieces {
			pPath := filepath.Join(targetPath, pm.File)
			if _, err := os.Stat(pPath); err != nil {
				iss := ModularValidationIssue{
					Piece:    pm.Piece,
					File:     pm.File,
					Code:     "missing_piece_file",
					Severity: "error",
					Message:  fmt.Sprintf("manifest references missing piece file %q", pm.File),
				}
				report.Issues = append(report.Issues, iss)
				report.Errors++
				report.Passed = false
			}
			for _, conn := range pm.Connectors {
				if !validTypes[conn.ConnectorType] {
					iss := ModularValidationIssue{
						Piece:    pm.Piece,
						File:     pm.File,
						Code:     "invalid_connector_type",
						Severity: "error",
						Message:  fmt.Sprintf("connector %q has unknown connectorType %q", conn.Name, conn.ConnectorType),
					}
					report.Issues = append(report.Issues, iss)
					report.Errors++
					report.Passed = false
				}
				nLen := math.Sqrt(conn.Normal[0]*conn.Normal[0] + conn.Normal[1]*conn.Normal[1] + conn.Normal[2]*conn.Normal[2])
				if math.Abs(nLen-1.0) > 1e-3 {
					iss := ModularValidationIssue{
						Piece:    pm.Piece,
						File:     pm.File,
						Code:     "non_unit_connector_normal",
						Severity: "error",
						Message:  fmt.Sprintf("connector %q normal length %.4f is not unit length", conn.Name, nLen),
					}
					report.Issues = append(report.Issues, iss)
					report.Errors++
					report.Passed = false
				}
				if math.Abs(conn.Position[0]) > halfG+tol || math.Abs(conn.Position[2]) > halfG+tol {
					iss := ModularValidationIssue{
						Piece:    pm.Piece,
						File:     pm.File,
						Code:     "connector_out_of_grid",
						Severity: "error",
						Message:  fmt.Sprintf("connector %q position [%.3f, %.3f, %.3f] exceeds grid half-extent %.3fm", conn.Name, conn.Position[0], conn.Position[1], conn.Position[2], halfG),
					}
					report.Issues = append(report.Issues, iss)
					report.Errors++
					report.Passed = false
				}
			}
		}
	}

	for _, file := range glbFiles {
		base := filepath.Base(file)
		pm, hasManifest := manifestByFile[strings.ToLower(base)]
		pieceKind := inferModularPieceKind(base)
		if hasManifest && pm.Piece != "" {
			pieceKind = pm.Piece
		}
		cellsX, cellsZ := 1, 1
		if hasManifest && pm.GridFootprint[0] > 0 && pm.GridFootprint[1] > 0 {
			cellsX, cellsZ = pm.GridFootprint[0], pm.GridFootprint[1]
		}

		audit, err := auditModularGLB(file, pieceKind, cellsX, cellsZ, grid, wallHeight, tol)
		if err != nil {
			iss := ModularValidationIssue{
				Piece:    pieceKind,
				File:     base,
				Code:     "load_error",
				Severity: "error",
				Message:  err.Error(),
			}
			audit = ModularPieceAudit{
				Piece:  pieceKind,
				File:   base,
				Passed: false,
				Issues: []ModularValidationIssue{iss},
			}
		}

		report.Checked++
		report.Pieces = append(report.Pieces, audit)
		for _, iss := range audit.Issues {
			report.Issues = append(report.Issues, iss)
			if iss.Severity == "error" {
				report.Errors++
				report.Passed = false
			} else {
				report.Warnings++
			}
		}
	}

	return report, nil
}

func inferModularPieceKind(filename string) string {
	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))
	stem = strings.ReplaceAll(stem, "-", "_")
	switch stem {
	case ModularPieceWall, ModularPieceWallDoor, ModularPieceWallWindow,
		ModularPieceCornerOuter, ModularPieceCornerInner,
		ModularPieceFloor, ModularPieceCeiling, ModularPiecePillar:
		return stem
	}
	switch {
	case strings.Contains(stem, "corner_outer"):
		return ModularPieceCornerOuter
	case strings.Contains(stem, "corner_inner"):
		return ModularPieceCornerInner
	case strings.Contains(stem, "door"):
		return ModularPieceWallDoor
	case strings.Contains(stem, "window"):
		return ModularPieceWallWindow
	case strings.Contains(stem, "floor"):
		return ModularPieceFloor
	case strings.Contains(stem, "ceiling"):
		return ModularPieceCeiling
	case strings.Contains(stem, "pillar"):
		return ModularPiecePillar
	case strings.Contains(stem, "wall"):
		return ModularPieceWall
	default:
		return stem
	}
}

func auditModularGLB(filePath, pieceKind string, cellsX, cellsZ int, grid, wallHeight, tol float64) (ModularPieceAudit, error) {
	abs, err := filepath.Abs(filePath)
	if err != nil {
		return ModularPieceAudit{}, err
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	if err != nil {
		return ModularPieceAudit{}, err
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return ModularPieceAudit{}, errors.New(d.Message)
		}
	}

	meshes := sceneclothedit3.WorldMeshes(sc)
	if len(meshes) == 0 {
		return ModularPieceAudit{}, fmt.Errorf("no geometry found in %s", filepath.Base(filePath))
	}

	bounds := scenecore4.Box{
		Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	vertCount := 0
	for _, m := range meshes {
		for _, v := range m.Verts {
			bounds.Min[0] = min(bounds.Min[0], v[0])
			bounds.Min[1] = min(bounds.Min[1], v[1])
			bounds.Min[2] = min(bounds.Min[2], v[2])
			bounds.Max[0] = max(bounds.Max[0], v[0])
			bounds.Max[1] = max(bounds.Max[1], v[1])
			bounds.Max[2] = max(bounds.Max[2], v[2])
			vertCount++
		}
	}
	if vertCount == 0 {
		return ModularPieceAudit{}, fmt.Errorf("mesh has zero vertices in %s", filepath.Base(filePath))
	}

	size := [3]float64{
		bounds.Max[0] - bounds.Min[0],
		bounds.Max[1] - bounds.Min[1],
		bounds.Max[2] - bounds.Min[2],
	}
	centerX := 0.5 * (bounds.Min[0] + bounds.Max[0])
	centerZ := 0.5 * (bounds.Min[2] + bounds.Max[2])

	maxHalfX := float64(cellsX) * grid * 0.5
	maxHalfZ := float64(cellsZ) * grid * 0.5

	overX := max(0.0, max(-bounds.Min[0]-maxHalfX, bounds.Max[0]-maxHalfX))
	overZ := max(0.0, max(-bounds.Min[2]-maxHalfZ, bounds.Max[2]-maxHalfZ))

	yPivotErr := bounds.Min[1]
	if pieceKind == ModularPieceFloor {
		yPivotErr = bounds.Max[1]
	}

	pivotOffset := [3]float64{modularRound6(centerX), modularRound6(yPivotErr), modularRound6(centerZ)}
	if pieceKind == ModularPieceCornerOuter {
		// Outer corner pivot sits at the L-junction (0, 0, 0) rather than bounding-box center.
		pivotOffset[0] = modularRound6(bounds.Max[0] - maxHalfX)
		pivotOffset[2] = modularRound6(bounds.Max[2] - maxHalfZ)
	}

	base := filepath.Base(filePath)
	audit := ModularPieceAudit{
		Piece:       pieceKind,
		File:        base,
		Passed:      true,
		Bounds:      scenecore4.Box{Min: roundVec3(bounds.Min), Max: roundVec3(bounds.Max)},
		Size:        roundVec3(size),
		PivotOffset: pivotOffset,
		Overhang:    [2]float64{modularRound6(overX), modularRound6(overZ)},
		Issues:      []ModularValidationIssue{},
	}

	addErr := func(code, msg string) {
		audit.Passed = false
		audit.Issues = append(audit.Issues, ModularValidationIssue{
			Piece:    pieceKind,
			File:     base,
			Code:     code,
			Severity: "error",
			Message:  msg,
		})
	}

	// 1. Grid boundary overhang checks.
	if overX > tol {
		addErr("grid_overhang_x", fmt.Sprintf("X bounds [%.4f, %.4f] overhang grid half-extent %.4fm by %.4fm (tol %.4fm)", bounds.Min[0], bounds.Max[0], maxHalfX, overX, tol))
	}
	if overZ > tol {
		addErr("grid_overhang_z", fmt.Sprintf("Z bounds [%.4f, %.4f] overhang grid half-extent %.4fm by %.4fm (tol %.4fm)", bounds.Min[2], bounds.Max[2], maxHalfZ, overZ, tol))
	}

	// 2. Pivot alignment checks.
	if pieceKind == ModularPieceCornerOuter {
		if math.Abs(bounds.Max[0]-maxHalfX) > tol || math.Abs(bounds.Max[2]-maxHalfZ) > tol {
			addErr("pivot_misaligned", fmt.Sprintf("corner_outer wing tips (X=%.4f, Z=%.4f) do not meet grid half-extents (%.4f, %.4f) within tol %.4fm", bounds.Max[0], bounds.Max[2], maxHalfX, maxHalfZ, tol))
		}
	} else {
		if math.Abs(centerX) > tol || math.Abs(centerZ) > tol {
			addErr("pivot_misaligned", fmt.Sprintf("XZ bounding center (%.4f, %.4f) is offset from pivot (0, 0) beyond tol %.4fm", centerX, centerZ, tol))
		}
	}
	if math.Abs(yPivotErr) > tol {
		if pieceKind == ModularPieceFloor {
			addErr("pivot_y_misaligned", fmt.Sprintf("floor top surface Y=%.4f is not flush at Y=0 (tol %.4fm)", bounds.Max[1], tol))
		} else {
			addErr("pivot_y_misaligned", fmt.Sprintf("piece base Y=%.4f is not grounded at Y=0 (tol %.4fm)", bounds.Min[1], tol))
		}
	}

	// 3. Height checks.
	switch pieceKind {
	case ModularPieceFloor, ModularPieceCeiling:
		if size[1] <= tol {
			addErr("height_mismatch", fmt.Sprintf("%s slab thickness %.4fm is degenerate", pieceKind, size[1]))
		}
	default:
		if math.Abs(size[1]-wallHeight) > tol {
			addErr("height_mismatch", fmt.Sprintf("height %.4fm does not match target wall-height %.4fm (diff %.4fm, tol %.4fm)", size[1], wallHeight, math.Abs(size[1]-wallHeight), tol))
		}
	}

	return audit, nil
}
