package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported modular architectural piece types for BuildArchPiece.
const (
	ArchPieceWall       = "wall"
	ArchPieceWallDoor   = "wall-door"
	ArchPieceWallWindow = "wall-window"
	ArchPieceCorner     = "corner"
	ArchPieceFloor      = "floor"
	ArchPieceStairs     = "stairs"
	ArchPiecePillar     = "pillar"
	ArchPieceArchway    = "archway"
	ArchPieceRoofGable  = "roof-gable"
	ArchPieceFence      = "fence"
)

// Default dimensions, counts, and material colors for modular architecture pieces.
const (
	DefaultArchGrid         = 2.0
	DefaultArchHeight       = 3.0
	DefaultArchThickness    = 0.25
	DefaultArchDoorWidth    = 1.0
	DefaultArchDoorHeight   = 2.2
	DefaultArchWindowWidth  = 1.0
	DefaultArchWindowHeight = 1.2
	DefaultArchSillHeight   = 0.9
	DefaultArchSteps        = 12
	DefaultArchSegments     = 12
	DefaultArchRoofPitchDeg = 35.0

	DefaultArchWallColor  = "#d4cfc5"
	DefaultArchTrimColor  = "#8c7d6b"
	DefaultArchFloorColor = "#9e988e"

	archWallRoughness  = 0.85
	archTrimRoughness  = 0.65
	archFloorRoughness = 0.80
)

// ArchKitPieces returns all 10 modular architectural piece types in canonical kit order.
func ArchKitPieces() []string {
	return []string{
		ArchPieceWall,
		ArchPieceWallDoor,
		ArchPieceWallWindow,
		ArchPieceCorner,
		ArchPieceFloor,
		ArchPieceStairs,
		ArchPiecePillar,
		ArchPieceArchway,
		ArchPieceRoofGable,
		ArchPieceFence,
	}
}

// ArchSpec configures modular grid-snapped architectural piece generation.
// All pieces use a bottom-center pivot at (0, 0, 0). Wall, door, window, corner,
// stairs, pillar, archway, roof-gable and fence pieces rest on Y = 0; floor tiles
// place their top walking surface at Y = 0 (Y in [-Thickness, 0]) so vertical
// pieces sit flush on top of floor tiles with zero offset.
type ArchSpec struct {
	Piece        string  `json:"piece"`
	Grid         float64 `json:"grid,omitempty"`
	Height       float64 `json:"height,omitempty"`
	Thickness    float64 `json:"thickness,omitempty"`
	DoorWidth    float64 `json:"doorWidth,omitempty"`
	DoorHeight   float64 `json:"doorHeight,omitempty"`
	WindowWidth  float64 `json:"windowWidth,omitempty"`
	WindowHeight float64 `json:"windowHeight,omitempty"`
	SillHeight   float64 `json:"sillHeight,omitempty"`
	Steps        int     `json:"steps,omitempty"`
	Segments     int     `json:"segments,omitempty"`
	RoofPitchDeg float64 `json:"roofPitchDeg,omitempty"`
	NoTrim       bool    `json:"noTrim,omitempty"`
	WallColor    string  `json:"wallColor,omitempty"`
	TrimColor    string  `json:"trimColor,omitempty"`
	FloorColor   string  `json:"floorColor,omitempty"`
	// UVScale is the metres one UV repeat spans on every face (0 means 1, so 1 UV unit is 1 metre).
	UVScale float64 `json:"uvScale,omitempty"`
}

// ArchStats summarizes a generated modular architectural piece.
type ArchStats struct {
	Piece       string         `json:"piece"`
	Grid        float64        `json:"grid"`
	Height      float64        `json:"height"`
	Thickness   float64        `json:"thickness"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type resolvedArchSpec struct {
	piece        string
	grid         float64
	height       float64
	thickness    float64
	doorWidth    float64
	doorHeight   float64
	windowWidth  float64
	windowHeight float64
	sillHeight   float64
	steps        int
	segments     int
	roofPitchDeg float64
	noTrim       bool
	wallColor    math3d.Vec4
	trimColor    math3d.Vec4
	floorColor   math3d.Vec4
	uvScale      float64
}

func resolveArchSpec(spec ArchSpec) (resolvedArchSpec, error) {
	piece := strings.ToLower(strings.TrimSpace(spec.Piece))
	if piece == "" {
		piece = ArchPieceWall
	}
	validPiece := false
	for _, p := range ArchKitPieces() {
		if piece == p {
			validPiece = true
			break
		}
	}
	if !validPiece {
		return resolvedArchSpec{}, fmt.Errorf("scene: unsupported arch piece %q (want one of: %s)", spec.Piece, strings.Join(ArchKitPieces(), ", "))
	}

	grid := spec.Grid
	if grid == 0 {
		grid = DefaultArchGrid
	}
	if !IsPositiveFinite(grid) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch grid must be positive, got %v", spec.Grid)
	}

	height := spec.Height
	if height == 0 {
		height = DefaultArchHeight
	}
	if !IsPositiveFinite(height) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch height must be positive, got %v", spec.Height)
	}

	thickness := spec.Thickness
	if thickness == 0 {
		thickness = DefaultArchThickness
	}
	if !IsPositiveFinite(thickness) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch thickness must be positive, got %v", spec.Thickness)
	}
	if thickness >= grid {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch thickness (%v) must be smaller than grid (%v)", thickness, grid)
	}

	doorWidth := spec.DoorWidth
	if doorWidth == 0 {
		doorWidth = min(DefaultArchDoorWidth, grid*0.65)
	}
	if !IsPositiveFinite(doorWidth) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch door-width must be positive, got %v", spec.DoorWidth)
	}

	doorHeight := spec.DoorHeight
	if doorHeight == 0 {
		doorHeight = min(DefaultArchDoorHeight, height*0.80)
	}
	if !IsPositiveFinite(doorHeight) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch door-height must be positive, got %v", spec.DoorHeight)
	}

	windowWidth := spec.WindowWidth
	if windowWidth == 0 {
		windowWidth = min(DefaultArchWindowWidth, grid*0.65)
	}
	if !IsPositiveFinite(windowWidth) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch window-width must be positive, got %v", spec.WindowWidth)
	}

	windowHeight := spec.WindowHeight
	if windowHeight == 0 {
		windowHeight = min(DefaultArchWindowHeight, height*0.45)
	}
	if !IsPositiveFinite(windowHeight) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch window-height must be positive, got %v", spec.WindowHeight)
	}

	sillHeight := spec.SillHeight
	if sillHeight == 0 {
		sillHeight = min(DefaultArchSillHeight, height*0.30)
	}
	if !IsPositiveFinite(sillHeight) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch sill-height must be positive, got %v", spec.SillHeight)
	}

	steps := spec.Steps
	if steps == 0 {
		steps = DefaultArchSteps
	}
	if steps < 2 || steps > 64 {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch steps must be between 2 and 64, got %d", steps)
	}

	segments := spec.Segments
	if segments == 0 {
		segments = DefaultArchSegments
	}
	if segments < 4 || segments > 64 {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch segments must be between 4 and 64, got %d", segments)
	}

	pitch := spec.RoofPitchDeg
	if pitch == 0 {
		pitch = DefaultArchRoofPitchDeg
	}
	if math.IsNaN(pitch) || math.IsInf(pitch, 0) || pitch < 5 || pitch > 75 {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch roof-pitch must be between 5 and 75 degrees, got %v", spec.RoofPitchDeg)
	}

	// Piece-specific opening bounds checks.
	const minMargin = 0.04
	switch piece {
	case ArchPieceWallDoor, ArchPieceArchway:
		if doorWidth >= grid-minMargin {
			return resolvedArchSpec{}, fmt.Errorf("scene: %s door-width (%v) must leave wall piers within grid (%v)", piece, doorWidth, grid)
		}
		if doorHeight >= height-minMargin {
			return resolvedArchSpec{}, fmt.Errorf("scene: %s door-height (%v) must leave a header below height (%v)", piece, doorHeight, height)
		}
		if piece == ArchPieceArchway && doorHeight <= doorWidth*0.5+0.02 {
			return resolvedArchSpec{}, fmt.Errorf("scene: archway door-height (%v) must exceed half of door-width (%v)", doorHeight, doorWidth)
		}
	case ArchPieceWallWindow:
		if windowWidth >= grid-minMargin {
			return resolvedArchSpec{}, fmt.Errorf("scene: wall-window window-width (%v) must leave wall piers within grid (%v)", windowWidth, grid)
		}
		if sillHeight+windowHeight >= height-minMargin {
			return resolvedArchSpec{}, fmt.Errorf("scene: wall-window sill-height (%v) + window-height (%v) must leave a header below height (%v)", sillHeight, windowHeight, height)
		}
	}

	uvScale := spec.UVScale
	if uvScale == 0 {
		uvScale = 1
	}
	if !IsPositiveFinite(uvScale) {
		return resolvedArchSpec{}, fmt.Errorf("scene: arch uv-scale must be positive, got %v", spec.UVScale)
	}

	wallColStr := strings.TrimSpace(spec.WallColor)
	if wallColStr == "" {
		wallColStr = DefaultArchWallColor
	}
	wallCol, err := scenescatter.ParseCurveColor(wallColStr)
	if err != nil {
		return resolvedArchSpec{}, diag.Usagef("-wall-color: %v", err)
	}

	trimColStr := strings.TrimSpace(spec.TrimColor)
	if trimColStr == "" {
		trimColStr = DefaultArchTrimColor
	}
	trimCol, err := scenescatter.ParseCurveColor(trimColStr)
	if err != nil {
		return resolvedArchSpec{}, diag.Usagef("-trim-color: %v", err)
	}

	floorColStr := strings.TrimSpace(spec.FloorColor)
	if floorColStr == "" {
		floorColStr = DefaultArchFloorColor
	}
	floorCol, err := scenescatter.ParseCurveColor(floorColStr)
	if err != nil {
		return resolvedArchSpec{}, diag.Usagef("-floor-color: %v", err)
	}

	return resolvedArchSpec{
		piece:        piece,
		grid:         grid,
		height:       height,
		thickness:    thickness,
		doorWidth:    doorWidth,
		doorHeight:   doorHeight,
		windowWidth:  windowWidth,
		windowHeight: windowHeight,
		sillHeight:   sillHeight,
		steps:        steps,
		segments:     segments,
		roofPitchDeg: pitch,
		noTrim:       spec.NoTrim,
		wallColor:    wallCol,
		trimColor:    trimCol,
		floorColor:   floorCol,
		uvScale:      uvScale,
	}, nil
}

func IsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

// archMeshBuilder accumulates geometry for a single named material slot with
// deterministic world-scale planar UVs (1 UV unit = 1 meter).
type ArchMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

// worldPlanarUV projects p onto an orthonormal basis of the plane with unit normal n
// so that 1 UV unit equals exactly 1 meter on both axis-aligned and sloped faces.
func WorldPlanarUV(p, n [3]float64) math3d.Vec2 {
	var right, up [3]float64
	if math.Abs(n[1]) >= 0.99 {
		right = [3]float64{1, 0, 0}
		if n[1] >= 0 {
			up = [3]float64{0, 0, -1}
		} else {
			up = [3]float64{0, 0, 1}
		}
	} else {
		// right = normalize(cross((0,1,0), n)) = normalize((n.z, 0, -n.x))
		right = scenescatter.CVecNormalize([3]float64{n[2], 0, -n[0]})
		up = scenescatter.CVecNormalize(scenescatter.SVecCross(n, right))
	}
	return math3d.Vec2{
		X: float32(scenescatter.CVecDot(p, right)),
		Y: float32(scenescatter.CVecDot(p, up)),
	}
}

func (b *ArchMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nu := scenescatter.CVecNormalize(n)
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	cross := scenescatter.SVecCross(e1, e2)
	if scenescatter.CVecDot(cross, cross) <= 1e-18 {
		return
	}
	if scenescatter.CVecDot(cross, nu) < 0 {
		p1, p2 = p2, p1
	}
	base := uint32(len(b.Pos))
	nf := math3d.Vec3{X: float32(nu[0]), Y: float32(nu[1]), Z: float32(nu[2])}
	for _, p := range [3][3]float64{p0, p1, p2} {
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.Nrm = append(b.Nrm, nf)
		b.Uv = append(b.Uv, WorldPlanarUV(p, nu))
	}
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *ArchMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nu := scenescatter.CVecNormalize(n)
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	cross := scenescatter.SVecCross(e1, e2)
	if scenescatter.CVecDot(cross, nu) < 0 {
		p1, p3 = p3, p1
	}
	base := uint32(len(b.Pos))
	nf := math3d.Vec3{X: float32(nu[0]), Y: float32(nu[1]), Z: float32(nu[2])}
	for _, p := range [4][3]float64{p0, p1, p2, p3} {
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.Nrm = append(b.Nrm, nf)
		b.Uv = append(b.Uv, WorldPlanarUV(p, nu))
	}
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *ArchMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-9 || y1 <= y0+1e-9 || z1 <= z0+1e-9 {
		return
	}
	// Front (+Z)
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// Back (-Z)
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// Right (+X)
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// Left (-X)
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// Top (+Y)
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// Bottom (-Y)
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

// addCylinder emits a closed vertical cylinder/prism centered at (cx, cz) from y0 to y1
// with radius r and segs sides, using world-scale arc-length UVs on the shaft.
func (b *ArchMeshBuilder) AddCylinder(cx, cz, y0, y1, r float64, segs int) {
	if y1 <= y0+1e-9 || r <= 1e-9 || segs < 3 {
		return
	}
	smooth := segs >= 12
	circumference := 2.0 * math.Pi * r
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Go clockwise in (X, Z) so (p1-p0)x(p2-p0) points outward.
		p0 := [3]float64{cx + r*c0, y0, cz - r*s0}
		p1 := [3]float64{cx + r*c1, y0, cz - r*s1}
		p2 := [3]float64{cx + r*c1, y1, cz - r*s1}
		p3 := [3]float64{cx + r*c0, y1, cz - r*s0}

		u0 := float32(circumference * float64(i) / float64(segs))
		u1 := float32(circumference * float64(i+1) / float64(segs))
		v0 := float32(y0)
		v1 := float32(y1)

		var n0, n1 math3d.Vec3
		if smooth {
			n0 = math3d.Vec3{X: float32(c0), Y: 0, Z: float32(-s0)}
			n1 = math3d.Vec3{X: float32(c1), Y: 0, Z: float32(-s1)}
		} else {
			am := 0.5 * (a0 + a1)
			nm := math3d.Vec3{X: float32(math.Cos(am)), Y: 0, Z: float32(-math.Sin(am))}
			n0, n1 = nm, nm
		}

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
			math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
		)
		b.Nrm = append(b.Nrm, n0, n1, n1, n0)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: v0},
			math3d.Vec2{X: u1, Y: v0},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u0, Y: v1},
		)
		b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)

		// Top cap (+Y) and bottom cap (-Y).
		b.AddTri([3]float64{cx, y1, cz}, p3, p2, [3]float64{0, 1, 0})
		b.AddTri([3]float64{cx, y0, cz}, p1, p0, [3]float64{0, -1, 0})
	}
}

// addExtrudedQuadX emits a closed 4-sided prism whose cross-section in the YZ plane
// is the convex quad (q0, q1, q2, q3) extruded along X from x0 to x1.
func (b *ArchMeshBuilder) AddExtrudedQuadX(x0, x1 float64, q [4][2]float64) {
	if x1 <= x0+1e-9 {
		return
	}
	// Ensure q is CCW in (Z, Y) plane so outward edge normals are (dy, -dz).
	area := 0.0
	for i := range 4 {
		j := (i + 1) % 4
		area += q[i][0]*q[j][1] - q[j][0]*q[i][1]
	}
	if area < 0 {
		q[1], q[3] = q[3], q[1]
	}
	// Side faces along X.
	for i := range 4 {
		j := (i + 1) % 4
		dz := q[j][0] - q[i][0]
		dy := q[j][1] - q[i][1]
		// In (Z, Y) CCW, outward normal is (0, -dz, dy).
		n := scenescatter.CVecNormalize([3]float64{0, -dz, dy})
		p0 := [3]float64{x0, q[i][1], q[i][0]}
		p1 := [3]float64{x1, q[i][1], q[i][0]}
		p2 := [3]float64{x1, q[j][1], q[j][0]}
		p3 := [3]float64{x0, q[j][1], q[j][0]}
		b.AddQuad(p0, p1, p2, p3, n)
	}
	// End caps at x0 (-X) and x1 (+X).
	b.AddQuad(
		[3]float64{x0, q[0][1], q[0][0]},
		[3]float64{x0, q[1][1], q[1][0]},
		[3]float64{x0, q[2][1], q[2][0]},
		[3]float64{x0, q[3][1], q[3][0]},
		[3]float64{-1, 0, 0},
	)
	b.AddQuad(
		[3]float64{x1, q[0][1], q[0][0]},
		[3]float64{x1, q[3][1], q[3][0]},
		[3]float64{x1, q[2][1], q[2][0]},
		[3]float64{x1, q[1][1], q[1][0]},
		[3]float64{1, 0, 0},
	)
}

// BuildArchPiece generates a deterministic, grid-snapped modular architectural piece
// with named material slots ("wall", "trim", "floor"), world-scale planar UVs
// (1 UV unit = spec.UVScale metres, 1 by default), crisp normals, and glTF tangents.
func BuildArchPiece(spec ArchSpec) (*sceneclothedit1.Scene, ArchStats, error) {
	norm, err := resolveArchSpec(spec)
	if err != nil {
		return nil, ArchStats{}, err
	}

	var wallB, trimB, floorB ArchMeshBuilder
	switch norm.piece {
	case ArchPieceWall:
		buildArchWall(&wallB, &trimB, norm)
	case ArchPieceWallDoor:
		buildArchWallDoor(&wallB, &trimB, norm)
	case ArchPieceWallWindow:
		buildArchWallWindow(&wallB, &trimB, norm)
	case ArchPieceCorner:
		buildArchCorner(&wallB, &trimB, norm)
	case ArchPieceFloor:
		buildArchFloor(&floorB, norm)
	case ArchPieceStairs:
		buildArchStairs(&floorB, &trimB, norm)
	case ArchPiecePillar:
		buildArchPillar(&wallB, &trimB, norm)
	case ArchPieceArchway:
		buildArchArchway(&wallB, &trimB, norm)
	case ArchPieceRoofGable:
		buildArchRoofGable(&wallB, &trimB, &floorB, norm)
	case ArchPieceFence:
		buildArchFence(&wallB, &trimB, norm)
	}

	type slotSpec struct {
		name      string
		builder   *ArchMeshBuilder
		color     math3d.Vec4
		roughness float32
	}
	slots := []slotSpec{
		{name: "wall", builder: &wallB, color: norm.wallColor, roughness: archWallRoughness},
		{name: "trim", builder: &trimB, color: norm.trimColor, roughness: archTrimRoughness},
		{name: "floor", builder: &floorB, color: norm.floorColor, roughness: archFloorRoughness},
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
		if norm.uvScale != 1 {
			for i, uv := range sl.builder.Uv {
				sl.builder.Uv[i] = math3d.Vec2{X: float32(float64(uv.X) / norm.uvScale), Y: float32(float64(uv.Y) / norm.uvScale)}
			}
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, ArchStats{}, fmt.Errorf("scene: arch %s %s tangents: %w", norm.piece, sl.name, err)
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
			Metallic:  0,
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
		return nil, ArchStats{}, fmt.Errorf("scene: arch piece %q produced no geometry", norm.piece)
	}

	nodeName := "arch_" + strings.ReplaceAll(norm.piece, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, ArchStats{}, err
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
	stats := ArchStats{
		Piece:       norm.piece,
		Grid:        norm.grid,
		Height:      norm.height,
		Thickness:   norm.thickness,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

func archTrimDims(norm resolvedArchSpec) (baseH, crownH, trimD float64) {
	baseH = min(0.12, norm.height*0.08)
	crownH = min(0.10, norm.height*0.06)
	trimD = min(0.025, norm.thickness*0.15)
	return
}

func addWallMoldingSpan(trim *ArchMeshBuilder, x0, x1, y0, y1, halfT, trimD float64) {
	if x1 <= x0+1e-6 {
		return
	}
	trim.AddBox(x0, x1, y0, y1, halfT, halfT+trimD)
	trim.AddBox(x0, x1, y0, y1, -halfT-trimD, -halfT)
}

func buildArchWall(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	halfT := norm.thickness * 0.5
	wall.AddBox(-halfG, halfG, 0, norm.height, -halfT, halfT)

	if !norm.noTrim {
		baseH, crownH, trimD := archTrimDims(norm)
		addWallMoldingSpan(trim, -halfG, halfG, 0, baseH, halfT, trimD)
		addWallMoldingSpan(trim, -halfG, halfG, norm.height-crownH, norm.height, halfT, trimD)
	}
}

func buildArchWallDoor(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	halfT := norm.thickness * 0.5
	halfD := norm.doorWidth * 0.5
	dh := norm.doorHeight

	// Left pier, right pier, header above opening.
	wall.AddBox(-halfG, -halfD, 0, norm.height, -halfT, halfT)
	wall.AddBox(halfD, halfG, 0, norm.height, -halfT, halfT)
	wall.AddBox(-halfD, halfD, dh, norm.height, -halfT, halfT)

	if !norm.noTrim {
		baseH, crownH, trimD := archTrimDims(norm)
		frameW := min(0.08, (halfG-halfD)*0.5)
		jambT := min(0.04, norm.doorWidth*0.08)

		// Interior jamb liners and top lintel liner inside the doorway.
		trim.AddBox(-halfD, -halfD+jambT, 0, dh, -halfT-trimD, halfT+trimD)
		trim.AddBox(halfD-jambT, halfD, 0, dh, -halfT-trimD, halfT+trimD)
		trim.AddBox(-halfD, halfD, dh-jambT, dh, -halfT-trimD, halfT+trimD)

		// Exterior front/back jamb casings and top lintel casing.
		if frameW > 1e-4 {
			addWallMoldingSpan(trim, -halfD-frameW, -halfD, 0, dh+frameW, halfT, trimD)
			addWallMoldingSpan(trim, halfD, halfD+frameW, 0, dh+frameW, halfT, trimD)
			lintelTop := min(norm.height-crownH, dh+frameW)
			addWallMoldingSpan(trim, -halfD, halfD, dh, lintelTop, halfT, trimD)
		}

		// Baseboards stop cleanly at the door casing; crown runs continuously.
		addWallMoldingSpan(trim, -halfG, -halfD-frameW, 0, baseH, halfT, trimD)
		addWallMoldingSpan(trim, halfD+frameW, halfG, 0, baseH, halfT, trimD)
		addWallMoldingSpan(trim, -halfG, halfG, norm.height-crownH, norm.height, halfT, trimD)
	}
}

func buildArchWallWindow(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	halfT := norm.thickness * 0.5
	halfW := norm.windowWidth * 0.5
	sillY := norm.sillHeight
	topY := sillY + norm.windowHeight

	// Left pier, right pier, lower apron below sill, upper header above window.
	wall.AddBox(-halfG, -halfW, 0, norm.height, -halfT, halfT)
	wall.AddBox(halfW, halfG, 0, norm.height, -halfT, halfT)
	wall.AddBox(-halfW, halfW, 0, sillY, -halfT, halfT)
	wall.AddBox(-halfW, halfW, topY, norm.height, -halfT, halfT)

	if !norm.noTrim {
		baseH, crownH, trimD := archTrimDims(norm)
		frameW := min(0.07, (halfG-halfW)*0.45)
		jambT := min(0.04, min(norm.windowWidth, norm.windowHeight)*0.08)
		sillH := min(0.06, sillY*0.25)
		sillProj := trimD * 1.8

		// Projecting window sill ledge.
		trim.AddBox(-halfW-frameW, halfW+frameW, sillY-sillH, sillY+jambT*0.5, -halfT-sillProj, halfT+sillProj)

		// Jamb liners and head liner.
		trim.AddBox(-halfW, -halfW+jambT, sillY, topY, -halfT-trimD, halfT+trimD)
		trim.AddBox(halfW-jambT, halfW, sillY, topY, -halfT-trimD, halfT+trimD)
		trim.AddBox(-halfW, halfW, topY-jambT, topY, -halfT-trimD, halfT+trimD)

		// Outer casings around the opening.
		if frameW > 1e-4 {
			headTop := min(norm.height-crownH, topY+frameW)
			addWallMoldingSpan(trim, -halfW-frameW, -halfW, sillY, headTop, halfT, trimD)
			addWallMoldingSpan(trim, halfW, halfW+frameW, sillY, headTop, halfT, trimD)
			addWallMoldingSpan(trim, -halfW, halfW, topY, headTop, halfT, trimD)
		}

		// Mullion crossbars (vertical + horizontal) centered in the opening.
		mullW := min(0.03, min(norm.windowWidth, norm.windowHeight)*0.05)
		mullD := min(0.03, halfT*0.5)
		midY := 0.5 * (sillY + topY)
		trim.AddBox(-mullW*0.5, mullW*0.5, sillY+jambT*0.5, topY-jambT, -mullD, mullD)
		trim.AddBox(-halfW+jambT, halfW-jambT, midY-mullW*0.5, midY+mullW*0.5, -mullD, mullD)

		// Baseboard & crown molding.
		addWallMoldingSpan(trim, -halfG, halfG, 0, baseH, halfT, trimD)
		addWallMoldingSpan(trim, -halfG, halfG, norm.height-crownH, norm.height, halfT, trimD)
	}
}

func buildArchCorner(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	halfT := norm.thickness * 0.5

	// L-shaped 90-degree corner:
	// Leg A connects to a wall at -X: X in [-halfG, +halfT], Z in [-halfT, +halfT].
	// Leg B connects to a 90-deg rotated wall at +Z: X in [-halfT, +halfT], Z in [+halfT, +halfG].
	wall.AddBox(-halfG, halfT, 0, norm.height, -halfT, halfT)
	wall.AddBox(-halfT, halfT, 0, norm.height, halfT, halfG)

	if !norm.noTrim {
		baseH, crownH, trimD := archTrimDims(norm)
		addCornerMoldingBand := func(y0, y1 float64) {
			// Outer -Z face (extends past +halfT by trimD to form clean mitered outer corner).
			trim.AddBox(-halfG, halfT+trimD, y0, y1, -halfT-trimD, -halfT)
			// Outer +X face (from -halfT to +halfG).
			trim.AddBox(halfT, halfT+trimD, y0, y1, -halfT, halfG)
			// Inner +Z face along Leg A (stops at -halfT).
			trim.AddBox(-halfG, -halfT, y0, y1, halfT, halfT+trimD)
			// Inner -X face along Leg B (starts at +halfT+trimD so it doesn't overlap inner +Z).
			trim.AddBox(-halfT-trimD, -halfT, y0, y1, halfT+trimD, halfG)
		}
		addCornerMoldingBand(0, baseH)
		addCornerMoldingBand(norm.height-crownH, norm.height)
	}
}

func buildArchFloor(floor *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	// Top walking surface sits at Y = 0 so walls and props placed at Y = 0 rest flush on the floor.
	floor.AddBox(-halfG, halfG, -norm.thickness, 0, -halfG, halfG)
}

func buildArchStairs(floor, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	steps := norm.steps
	stepDepth := norm.grid / float64(steps)
	stepRise := norm.height / float64(steps)

	stringerW := 0.0
	if !norm.noTrim {
		stringerW = min(0.08, norm.grid*0.06)
	}
	innerHalfW := halfG - stringerW

	// Build each step as a watertight solid column from Y=0 to its tread top,
	// emitting only exterior faces so the stairs have a solid underside with zero internal faces.
	for i := range steps {
		z0 := -halfG + float64(i)*stepDepth
		z1 := -halfG + float64(i+1)*stepDepth
		yBot := float64(i) * stepRise
		yTop := float64(i+1) * stepRise

		// Front riser face (-Z) from yBot to yTop.
		floor.AddQuad(
			[3]float64{innerHalfW, yBot, z0},
			[3]float64{-innerHalfW, yBot, z0},
			[3]float64{-innerHalfW, yTop, z0},
			[3]float64{innerHalfW, yTop, z0},
			[3]float64{0, 0, -1},
		)
		// Top tread face (+Y) at yTop.
		floor.AddQuad(
			[3]float64{-innerHalfW, yTop, z1},
			[3]float64{innerHalfW, yTop, z1},
			[3]float64{innerHalfW, yTop, z0},
			[3]float64{-innerHalfW, yTop, z0},
			[3]float64{0, 1, 0},
		)
		// Left (-X) and right (+X) solid side walls from Y=0 to yTop.
		floor.AddQuad(
			[3]float64{-innerHalfW, 0, z0},
			[3]float64{-innerHalfW, 0, z1},
			[3]float64{-innerHalfW, yTop, z1},
			[3]float64{-innerHalfW, yTop, z0},
			[3]float64{-1, 0, 0},
		)
		floor.AddQuad(
			[3]float64{innerHalfW, 0, z1},
			[3]float64{innerHalfW, 0, z0},
			[3]float64{innerHalfW, yTop, z0},
			[3]float64{innerHalfW, yTop, z1},
			[3]float64{1, 0, 0},
		)
	}
	// Solid underside bottom face (-Y) at Y=0.
	floor.AddQuad(
		[3]float64{-innerHalfW, 0, -halfG},
		[3]float64{innerHalfW, 0, -halfG},
		[3]float64{innerHalfW, 0, halfG},
		[3]float64{-innerHalfW, 0, halfG},
		[3]float64{0, -1, 0},
	)
	// Solid back face (+Z) at Z=+halfG.
	floor.AddQuad(
		[3]float64{-innerHalfW, 0, halfG},
		[3]float64{innerHalfW, 0, halfG},
		[3]float64{innerHalfW, norm.height, halfG},
		[3]float64{-innerHalfW, norm.height, halfG},
		[3]float64{0, 0, 1},
	)

	// Side stringers: sloped carriage walls enclosing left and right edges.
	if !norm.noTrim && stringerW > 1e-6 {
		capRise := min(stepRise*1.15, norm.height*0.18)
		// Cross-section in (Z, Y) plane: bottom (-halfG,0) -> (+halfG,0) -> (+halfG,height) -> (-halfG,capRise).
		quad := [4][2]float64{
			{-halfG, 0},
			{halfG, 0},
			{halfG, norm.height},
			{-halfG, capRise},
		}
		trim.AddExtrudedQuadX(-halfG, -innerHalfW, quad)
		trim.AddExtrudedQuadX(innerHalfW, halfG, quad)
	}
}

func buildArchPillar(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	plinthW := min(norm.grid*0.48, max(norm.thickness*1.8, 0.45))
	halfP := plinthW * 0.5
	plinthH := min(0.24, norm.height*0.10)
	collarH := min(0.08, norm.height*0.03)
	capH := min(0.20, norm.height*0.08)
	neckH := min(0.08, norm.height*0.03)

	shaftR := plinthW * 0.34
	collarW := plinthW * 0.84
	halfC := collarW * 0.5

	shaftY0 := 0.0
	shaftY1 := norm.height

	if !norm.noTrim {
		// Base plinth + stepped collar.
		trim.AddBox(-halfP, halfP, 0, plinthH, -halfP, halfP)
		trim.AddBox(-halfC, halfC, plinthH, plinthH+collarH, -halfC, halfC)

		// Capital necking + abacus crown.
		trim.AddBox(-halfC, halfC, norm.height-capH-neckH, norm.height-capH, -halfC, halfC)
		trim.AddBox(-halfP, halfP, norm.height-capH, norm.height, -halfP, halfP)

		shaftY0 = plinthH + collarH
		shaftY1 = norm.height - capH - neckH
	}

	wall.AddCylinder(0, 0, shaftY0, shaftY1, shaftR, norm.segments)
}

func buildArchArchway(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	halfT := norm.thickness * 0.5
	r := norm.doorWidth * 0.5
	springY := norm.doorHeight - r
	segs := norm.segments

	// Left and right solid piers.
	wall.AddBox(-halfG, -r, 0, norm.height, -halfT, halfT)
	wall.AddBox(r, halfG, 0, norm.height, -halfT, halfT)

	// Spandrel and arched soffit above the semicircular passage.
	for i := range segs {
		// Sweep angle from pi (left, -r) to 0 (right, +r).
		a0 := math.Pi * (1.0 - float64(i)/float64(segs))
		a1 := math.Pi * (1.0 - float64(i+1)/float64(segs))
		x0, y0 := r*math.Cos(a0), springY+r*math.Sin(a0)
		x1, y1 := r*math.Cos(a1), springY+r*math.Sin(a1)

		// Front (+Z) spandrel quad.
		wall.AddQuad(
			[3]float64{x0, y0, halfT},
			[3]float64{x1, y1, halfT},
			[3]float64{x1, norm.height, halfT},
			[3]float64{x0, norm.height, halfT},
			[3]float64{0, 0, 1},
		)
		// Back (-Z) spandrel quad.
		wall.AddQuad(
			[3]float64{x1, y1, -halfT},
			[3]float64{x0, y0, -halfT},
			[3]float64{x0, norm.height, -halfT},
			[3]float64{x1, norm.height, -halfT},
			[3]float64{0, 0, -1},
		)
		// Top (+Y) cap of spandrel.
		wall.AddQuad(
			[3]float64{x0, norm.height, halfT},
			[3]float64{x1, norm.height, halfT},
			[3]float64{x1, norm.height, -halfT},
			[3]float64{x0, norm.height, -halfT},
			[3]float64{0, 1, 0},
		)
		// Underside soffit of arch curve (normal points toward arch center).
		am := 0.5 * (a0 + a1)
		soffitN := [3]float64{-math.Cos(am), -math.Sin(am), 0}
		wall.AddQuad(
			[3]float64{x0, y0, -halfT},
			[3]float64{x1, y1, -halfT},
			[3]float64{x1, y1, halfT},
			[3]float64{x0, y0, halfT},
			soffitN,
		)
	}

	if !norm.noTrim {
		baseH, crownH, trimD := archTrimDims(norm)
		trimW := min(0.08, min((halfG-r)*0.5, norm.height-norm.doorHeight-crownH))
		if trimW > 1e-4 {
			// Vertical pilaster jamb casings up to springY.
			addWallMoldingSpan(trim, -r-trimW, -r, 0, springY, halfT, trimD)
			addWallMoldingSpan(trim, r, r+trimW, 0, springY, halfT, trimD)

			// Semicircular archivolt molding bands on front (+Z) and back (-Z).
			rOut := r + trimW
			for i := range segs {
				a0 := math.Pi * (1.0 - float64(i)/float64(segs))
				a1 := math.Pi * (1.0 - float64(i+1)/float64(segs))
				c0, s0 := math.Cos(a0), math.Sin(a0)
				c1, s1 := math.Cos(a1), math.Sin(a1)

				ix0, iy0 := r*c0, springY+r*s0
				ix1, iy1 := r*c1, springY+r*s1
				ox0, oy0 := rOut*c0, springY+rOut*s0
				ox1, oy1 := rOut*c1, springY+rOut*s1

				am := 0.5 * (a0 + a1)
				outN := [3]float64{math.Cos(am), math.Sin(am), 0}
				inN := [3]float64{-math.Cos(am), -math.Sin(am), 0}

				// Front archivolt (+Z)
				zIn, zOut := halfT, halfT+trimD
				trim.AddQuad([3]float64{ix0, iy0, zOut}, [3]float64{ix1, iy1, zOut}, [3]float64{ox1, oy1, zOut}, [3]float64{ox0, oy0, zOut}, [3]float64{0, 0, 1})
				trim.AddQuad([3]float64{ox0, oy0, zIn}, [3]float64{ox1, oy1, zIn}, [3]float64{ox1, oy1, zOut}, [3]float64{ox0, oy0, zOut}, outN)
				trim.AddQuad([3]float64{ix0, iy0, zOut}, [3]float64{ix1, iy1, zOut}, [3]float64{ix1, iy1, zIn}, [3]float64{ix0, iy0, zIn}, inN)

				// Back archivolt (-Z)
				zInB, zOutB := -halfT, -halfT-trimD
				trim.AddQuad([3]float64{ix1, iy1, zOutB}, [3]float64{ix0, iy0, zOutB}, [3]float64{ox0, oy0, zOutB}, [3]float64{ox1, oy1, zOutB}, [3]float64{0, 0, -1})
				trim.AddQuad([3]float64{ox1, oy1, zInB}, [3]float64{ox0, oy0, zInB}, [3]float64{ox0, oy0, zOutB}, [3]float64{ox1, oy1, zOutB}, outN)
				trim.AddQuad([3]float64{ix1, iy1, zOutB}, [3]float64{ix0, iy0, zOutB}, [3]float64{ix0, iy0, zInB}, [3]float64{ix1, iy1, zInB}, inN)
			}
		}

		// Baseboards on piers and continuous crown molding.
		addWallMoldingSpan(trim, -halfG, -r-trimW, 0, baseH, halfT, trimD)
		addWallMoldingSpan(trim, r+trimW, halfG, 0, baseH, halfT, trimD)
		addWallMoldingSpan(trim, -halfG, halfG, norm.height-crownH, norm.height, halfT, trimD)
	}
}

func buildArchRoofGable(wall, trim, floor *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	pitchRad := norm.roofPitchDeg * math.Pi / 180.0
	tanP := math.Tan(pitchRad)
	ridgeH := halfG * tanP
	overhang := min(0.20, norm.grid*0.10)
	deckT := min(norm.thickness, 0.16)
	// Vertical thickness of the roof deck perpendicular to slope.
	deckVert := deckT / math.Cos(pitchRad)

	// Gable triangular prism infill sitting at Y=0, X in [-halfG, halfG], Z in [-halfG, halfG].
	// Left (-X) gable triangle.
	wall.AddTri([3]float64{-halfG, 0, -halfG}, [3]float64{-halfG, 0, halfG}, [3]float64{-halfG, ridgeH, 0}, [3]float64{-1, 0, 0})
	// Right (+X) gable triangle.
	wall.AddTri([3]float64{halfG, 0, halfG}, [3]float64{halfG, 0, -halfG}, [3]float64{halfG, ridgeH, 0}, [3]float64{1, 0, 0})
	// Bottom (-Y) soffit base at Y=0.
	wall.AddQuad([3]float64{-halfG, 0, -halfG}, [3]float64{halfG, 0, -halfG}, [3]float64{halfG, 0, halfG}, [3]float64{-halfG, 0, halfG}, [3]float64{0, -1, 0})

	// Pitched roof slopes with eaves overhang along +/-Z.
	eaveZ := halfG + overhang
	eaveY := -overhang * tanP

	// Front (+Z) slope prism.
	frontSlope := [4][2]float64{
		{0, ridgeH},
		{eaveZ, eaveY},
		{eaveZ, eaveY + deckVert},
		{0, ridgeH + deckVert},
	}
	floor.AddExtrudedQuadX(-halfG, halfG, frontSlope)

	// Back (-Z) slope prism.
	backSlope := [4][2]float64{
		{-eaveZ, eaveY},
		{0, ridgeH},
		{0, ridgeH + deckVert},
		{-eaveZ, eaveY + deckVert},
	}
	floor.AddExtrudedQuadX(-halfG, halfG, backSlope)

	if !norm.noTrim {
		// Ridge beam cap along the peak.
		ridgeW := min(0.08, deckT*0.6)
		ridgeCapH := min(0.06, deckVert*0.45)
		trim.AddBox(-halfG, halfG, ridgeH+deckVert-0.01, ridgeH+deckVert+ridgeCapH, -ridgeW, ridgeW)

		// Eaves fascia boards along +Z and -Z eaves.
		fasciaT := min(0.04, overhang*0.35)
		trim.AddBox(-halfG, halfG, eaveY, eaveY+deckVert, eaveZ, eaveZ+fasciaT)
		trim.AddBox(-halfG, halfG, eaveY, eaveY+deckVert, -eaveZ-fasciaT, -eaveZ)
	}
}

func buildArchFence(wall, trim *ArchMeshBuilder, norm resolvedArchSpec) {
	halfG := norm.grid * 0.5
	fenceH := min(norm.height*0.40, 1.2)
	postW := min(0.10, min(norm.thickness*0.6, norm.grid*0.08))
	halfPW := postW * 0.5
	railH := min(0.06, fenceH*0.08)
	railD := postW * 0.65
	halfRD := railD * 0.5

	// End posts sit flush against [-halfG, +halfG] so adjacent fences tile cleanly.
	postBuilder := trim
	if norm.noTrim {
		postBuilder = wall
	}
	postBuilder.AddBox(-halfG, -halfG+postW, 0, fenceH, -halfPW, halfPW)
	postBuilder.AddBox(halfG-postW, halfG, 0, fenceH, -halfPW, halfPW)

	if !norm.noTrim {
		capOver := postW * 0.15
		capH := min(0.035, fenceH*0.04)
		trim.AddBox(-halfG-capOver*0.2, -halfG+postW+capOver, fenceH, fenceH+capH, -halfPW-capOver, halfPW+capOver)
		trim.AddBox(halfG-postW-capOver, halfG+capOver*0.2, fenceH, fenceH+capH, -halfPW-capOver, halfPW+capOver)
	}

	// Top and bottom horizontal rails between posts.
	spanX0 := -halfG + postW
	spanX1 := halfG - postW
	topRailY0 := fenceH - railH*1.6
	topRailY1 := topRailY0 + railH
	botRailY0 := fenceH * 0.12
	botRailY1 := botRailY0 + railH

	postBuilder.AddBox(spanX0, spanX1, topRailY0, topRailY1, -halfRD, halfRD)
	postBuilder.AddBox(spanX0, spanX1, botRailY0, botRailY1, -halfRD, halfRD)

	// Vertical balusters evenly spaced between the posts.
	span := spanX1 - spanX0
	if span > 0.05 {
		balCount := max(3, int(math.Round(span/0.20)))
		balW := min(0.035, span/(float64(balCount)*2.4))
		halfBW := balW * 0.5
		step := span / float64(balCount+1)
		for i := 1; i <= balCount; i++ {
			cx := spanX0 + float64(i)*step
			wall.AddBox(cx-halfBW, cx+halfBW, botRailY1, topRailY0, -halfBW, halfBW)
		}
	}
}
