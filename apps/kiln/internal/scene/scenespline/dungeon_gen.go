package scenespline

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Default dimensions, counts, and material colors for procedural and ASCII dungeon generation.
const (
	DefaultDungeonGrid          = 2.0
	DefaultDungeonHeight        = 3.0
	DefaultDungeonWallThickness = 0.3
	DefaultDungeonRooms         = 6
	DefaultDungeonWidth         = 20
	DefaultDungeonDepth         = 20
	DefaultDungeonSeed          = 1

	DefaultDungeonFloorColor   = "#6f6a63"
	DefaultDungeonWallColor    = "#8d867b"
	DefaultDungeonTrimColor    = "#595047"
	DefaultDungeonCeilingColor = "#4e4a45"

	dungeonFloorRoughness   = 0.85
	dungeonWallRoughness    = 0.88
	dungeonTrimRoughness    = 0.72
	dungeonCeilingRoughness = 0.90

	minDungeonSize = 9
	maxDungeonSize = 128
)

// DungeonSpec configures procedural BSP or ASCII tilemap 3D dungeon generation.
type DungeonSpec struct {
	MapText       string  `json:"mapText,omitempty"`
	Rooms         int     `json:"rooms,omitempty"`
	Width         int     `json:"width,omitempty"`
	Depth         int     `json:"depth,omitempty"`
	Seed          int64   `json:"seed,omitempty"`
	Grid          float64 `json:"grid,omitempty"`
	Height        float64 `json:"height,omitempty"`
	WallThickness float64 `json:"wallThickness,omitempty"`
	Ceiling       bool    `json:"ceiling,omitempty"`
	FloorColor    string  `json:"floorColor,omitempty"`
	WallColor     string  `json:"wallColor,omitempty"`
	TrimColor     string  `json:"trimColor,omitempty"`
	CeilingColor  string  `json:"ceilingColor,omitempty"`
}

// DungeonRoom describes a room rectangle in both grid and world coordinates.
type DungeonRoom struct {
	ID     int            `json:"id"`
	CellX  int            `json:"cellX"`
	CellZ  int            `json:"cellZ"`
	Width  int            `json:"width"`
	Depth  int            `json:"depth"`
	Center [3]float64     `json:"center"`
	Bounds scenecore4.Box `json:"bounds"`
}

// DungeonDoor describes a doorway arch placement at a room-corridor junction or 'D' tile.
type DungeonDoor struct {
	ID          int        `json:"id"`
	CellX       int        `json:"cellX"`
	CellZ       int        `json:"cellZ"`
	Orientation string     `json:"orientation"` // "x" (passage along X) or "z" (passage along Z)
	Position    [3]float64 `json:"position"`
}

// DungeonSpawn describes a gameplay spawn marker ('@' player, 'C' chest, 'S' stairs, 'P' pillar).
type DungeonSpawn struct {
	Kind     string     `json:"kind"`
	CellX    int        `json:"cellX"`
	CellZ    int        `json:"cellZ"`
	Position [3]float64 `json:"position"`
}

// DungeonLight describes a torch/lantern point light marker ('L' tile).
type DungeonLight struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	CellX     int        `json:"cellX"`
	CellZ     int        `json:"cellZ"`
	Position  [3]float64 `json:"position"`
	Color     string     `json:"color"`
	Intensity float64    `json:"intensity"`
	Range     float64    `json:"range"`
}

// DungeonMetadata summarizes the generated dungeon layout, spawns, lights, and mesh stats.
type DungeonMetadata struct {
	Source        string         `json:"source"`
	Seed          int64          `json:"seed,omitempty"`
	Cols          int            `json:"cols"`
	Rows          int            `json:"rows"`
	Grid          float64        `json:"grid"`
	Height        float64        `json:"height"`
	WallThickness float64        `json:"wallThickness"`
	Ceiling       bool           `json:"ceiling"`
	Rooms         []DungeonRoom  `json:"rooms"`
	Doors         []DungeonDoor  `json:"doors"`
	Spawns        []DungeonSpawn `json:"spawns"`
	Lights        []DungeonLight `json:"lights"`
	Materials     []string       `json:"materials"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	ASCII         string         `json:"ascii"`
}

type resolvedDungeonSpec struct {
	mapText       string
	rooms         int
	width         int
	depth         int
	seed          int64
	grid          float64
	height        float64
	wallThickness float64
	ceiling       bool
	floorColor    math3d.Vec4
	wallColor     math3d.Vec4
	trimColor     math3d.Vec4
	ceilingColor  math3d.Vec4
}

func resolveDungeonSpec(spec DungeonSpec) (resolvedDungeonSpec, error) {
	grid := spec.Grid
	if grid == 0 {
		grid = DefaultDungeonGrid
	}
	if !sceneprop.IsPositiveFinite(grid) {
		return resolvedDungeonSpec{}, fmt.Errorf("scene: dungeon grid must be positive, got %v", spec.Grid)
	}

	height := spec.Height
	if height == 0 {
		height = DefaultDungeonHeight
	}
	if !sceneprop.IsPositiveFinite(height) {
		return resolvedDungeonSpec{}, fmt.Errorf("scene: dungeon height must be positive, got %v", spec.Height)
	}

	wallT := spec.WallThickness
	if wallT == 0 {
		wallT = DefaultDungeonWallThickness
	}
	if !sceneprop.IsPositiveFinite(wallT) {
		return resolvedDungeonSpec{}, fmt.Errorf("scene: dungeon wall-thickness must be positive, got %v", spec.WallThickness)
	}
	if wallT >= grid*0.9 {
		return resolvedDungeonSpec{}, fmt.Errorf("scene: dungeon wall-thickness (%v) must be smaller than 0.9*grid (%v)", wallT, grid*0.9)
	}

	rooms := spec.Rooms
	if rooms == 0 {
		rooms = DefaultDungeonRooms
	}
	if rooms < 1 || rooms > 64 {
		return resolvedDungeonSpec{}, fmt.Errorf("scene: dungeon rooms must be between 1 and 64, got %d", rooms)
	}

	width := spec.Width
	if width == 0 {
		width = DefaultDungeonWidth
	}
	depth := spec.Depth
	if depth == 0 {
		depth = DefaultDungeonDepth
	}
	if spec.MapText == "" {
		if width < minDungeonSize || width > maxDungeonSize || depth < minDungeonSize || depth > maxDungeonSize {
			return resolvedDungeonSpec{}, fmt.Errorf("scene: procedural dungeon size must be between %dx%d and %dx%d, got %dx%d",
				minDungeonSize, minDungeonSize, maxDungeonSize, maxDungeonSize, width, depth)
		}
	}

	floorColStr := strings.TrimSpace(spec.FloorColor)
	if floorColStr == "" {
		floorColStr = DefaultDungeonFloorColor
	}
	floorCol, err := scenescatter.ParseCurveColor(floorColStr)
	if err != nil {
		return resolvedDungeonSpec{}, diag.Usagef("-floor-color: %v", err)
	}

	wallColStr := strings.TrimSpace(spec.WallColor)
	if wallColStr == "" {
		wallColStr = DefaultDungeonWallColor
	}
	wallCol, err := scenescatter.ParseCurveColor(wallColStr)
	if err != nil {
		return resolvedDungeonSpec{}, diag.Usagef("-wall-color: %v", err)
	}

	trimColStr := strings.TrimSpace(spec.TrimColor)
	if trimColStr == "" {
		trimColStr = DefaultDungeonTrimColor
	}
	trimCol, err := scenescatter.ParseCurveColor(trimColStr)
	if err != nil {
		return resolvedDungeonSpec{}, diag.Usagef("-trim-color: %v", err)
	}

	ceilColStr := strings.TrimSpace(spec.CeilingColor)
	if ceilColStr == "" {
		ceilColStr = DefaultDungeonCeilingColor
	}
	ceilCol, err := scenescatter.ParseCurveColor(ceilColStr)
	if err != nil {
		return resolvedDungeonSpec{}, diag.Usagef("-ceiling-color: %v", err)
	}

	return resolvedDungeonSpec{
		mapText:       spec.MapText,
		rooms:         rooms,
		width:         width,
		depth:         depth,
		seed:          spec.Seed,
		grid:          grid,
		height:        height,
		wallThickness: wallT,
		ceiling:       spec.Ceiling,
		floorColor:    floorCol,
		wallColor:     wallCol,
		trimColor:     trimCol,
		ceilingColor:  ceilCol,
	}, nil
}

type dungeonGrid struct {
	cols  int
	rows  int
	cells [][]byte
}

func newDungeonGrid(cols, rows int, fill byte) *dungeonGrid {
	cells := make([][]byte, rows)
	for r := range rows {
		row := make([]byte, cols)
		for c := range cols {
			row[c] = fill
		}
		cells[r] = row
	}
	return &dungeonGrid{cols: cols, rows: rows, cells: cells}
}

func (g *dungeonGrid) inBounds(x, z int) bool {
	return x >= 0 && x < g.cols && z >= 0 && z < g.rows
}

func (g *dungeonGrid) At(x, z int) byte {
	if !g.inBounds(x, z) {
		return ' '
	}
	return g.cells[z][x]
}

func (g *dungeonGrid) Set(x, z int, ch byte) {
	if g.inBounds(x, z) {
		g.cells[z][x] = ch
	}
}

func (g *dungeonGrid) isWall(x, z int) bool {
	return g.At(x, z) == '#'
}

func (g *dungeonGrid) isWalkable(x, z int) bool {
	switch g.At(x, z) {
	case '.', 'D', 'P', 'S', 'C', 'L', '@':
		return true
	default:
		return false
	}
}

func (g *dungeonGrid) toASCII() string {
	lines := make([]string, g.rows)
	for r := range g.rows {
		lines[r] = string(g.cells[r])
	}
	return strings.Join(lines, "\n")
}

func parseDungeonASCII(text string) (*dungeonGrid, error) {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	rawLines := strings.Split(normalized, "\n")

	// Trim leading and trailing blank lines.
	start := 0
	for start < len(rawLines) && strings.TrimSpace(rawLines[start]) == "" {
		start++
	}
	end := len(rawLines)
	for end > start && strings.TrimSpace(rawLines[end-1]) == "" {
		end--
	}
	lines := rawLines[start:end]
	if len(lines) == 0 {
		return nil, fmt.Errorf("scene: dungeon ASCII map is empty")
	}

	maxCols := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if len(line) > maxCols {
			maxCols = len(line)
		}
	}
	if maxCols == 0 {
		return nil, fmt.Errorf("scene: dungeon ASCII map has zero width")
	}
	if maxCols > maxDungeonSize || len(lines) > maxDungeonSize {
		return nil, fmt.Errorf("scene: dungeon ASCII map (%dx%d) exceeds maximum size %dx%d",
			maxCols, len(lines), maxDungeonSize, maxDungeonSize)
	}

	g := newDungeonGrid(maxCols, len(lines), ' ')
	nonVoid := 0
	for z, line := range lines {
		line = strings.TrimRight(line, " \t")
		for x := range len(line) {
			ch := line[x]
			switch ch {
			case '#', '.', 'D', 'P', 'S', 'C', 'L', '@', ' ':
				g.Set(x, z, ch)
				if ch != ' ' {
					nonVoid++
				}
			default:
				return nil, fmt.Errorf("scene: dungeon ASCII map row %d col %d: unsupported tile %q (valid: #, ., D, P, S, C, L, @, space)", z+1, x+1, ch)
			}
		}
	}
	if nonVoid == 0 {
		return nil, fmt.Errorf("scene: dungeon ASCII map contains no tiles")
	}
	return g, nil
}

type rect2i struct {
	x, z, w, h int
}

func (r rect2i) Center() (int, int) {
	return r.x + r.w/2, r.z + r.h/2
}

// splitBSPLeaves partitions root by repeatedly cutting its largest splittable leaf in two until there are target leaves or none can be cut. A cut leaves at least minLeaf cells on either side; splitX allows cuts across x (dividing w) and splitZ cuts across z.
func splitBSPLeaves(root rect2i, target, minLeaf int, splitX, splitZ bool, rng *rand.Rand) []rect2i {
	leaves := []rect2i{root}
	for len(leaves) < target {
		bestIdx := -1
		bestArea := -1
		for i, lf := range leaves {
			canSplitX := splitX && lf.w >= minLeaf*2
			canSplitZ := splitZ && lf.h >= minLeaf*2
			if !canSplitX && !canSplitZ {
				continue
			}
			area := lf.w * lf.h
			if area > bestArea {
				bestArea = area
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			break
		}

		lf := leaves[bestIdx]
		canSplitX := splitX && lf.w >= minLeaf*2
		canSplitZ := splitZ && lf.h >= minLeaf*2
		var splitVert bool
		switch {
		case canSplitX && !canSplitZ:
			splitVert = true
		case !canSplitX && canSplitZ:
			splitVert = false
		default:
			if lf.w > lf.h+2 {
				splitVert = true
			} else if lf.h > lf.w+2 {
				splitVert = false
			} else {
				splitVert = rng.IntN(2) == 0
			}
		}

		var a, b rect2i
		if splitVert {
			minCut := minLeaf
			maxCut := lf.w - minLeaf
			cut := minCut
			if maxCut > minCut {
				cut = minCut + rng.IntN(maxCut-minCut+1)
			}
			a = rect2i{x: lf.x, z: lf.z, w: cut, h: lf.h}
			b = rect2i{x: lf.x + cut, z: lf.z, w: lf.w - cut, h: lf.h}
		} else {
			minCut := minLeaf
			maxCut := lf.h - minLeaf
			cut := minCut
			if maxCut > minCut {
				cut = minCut + rng.IntN(maxCut-minCut+1)
			}
			a = rect2i{x: lf.x, z: lf.z, w: lf.w, h: cut}
			b = rect2i{x: lf.x, z: lf.z + cut, w: lf.w, h: lf.h - cut}
		}

		leaves[bestIdx] = a
		leaves = append(leaves, b)
	}
	return leaves
}

func generateProceduralDungeon(cols, rows, targetRooms int, seed int64) (*dungeonGrid, []rect2i) {
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
	g := newDungeonGrid(cols, rows, '#')

	// Interior partitionable area leaves a 1-cell solid wall perimeter.
	leaves := splitBSPLeaves(rect2i{x: 1, z: 1, w: cols - 2, h: rows - 2}, targetRooms, 5, true, true, rng)

	// Carve one rectangular room inside each leaf with a 1-cell margin where possible
	// so neighboring rooms never merge accidentally without a wall between them.
	rooms := make([]rect2i, 0, len(leaves))
	for _, lf := range leaves {
		// Reserve 1 cell on the right/bottom inside each partition to guarantee separation.
		availW := lf.w - 1
		availH := lf.h - 1
		if availW < 3 {
			availW = lf.w
		}
		if availH < 3 {
			availH = lf.h
		}
		minW := min(3, availW)
		minH := min(3, availH)
		maxW := max(minW, availW)
		maxH := max(minH, availH)

		rw := minW
		if maxW > minW {
			rw = minW + rng.IntN(maxW-minW+1)
		}
		rh := minH
		if maxH > minH {
			rh = minH + rng.IntN(maxH-minH+1)
		}

		padX := availW - rw
		padZ := availH - rh
		rx := lf.x
		if padX > 0 {
			rx += rng.IntN(padX + 1)
		}
		rz := lf.z
		if padZ > 0 {
			rz += rng.IntN(padZ + 1)
		}
		// Keep strictly inside outer wall border [1, cols-2] x [1, rows-2].
		if rx+rw > cols-1 {
			rx = max(1, cols-1-rw)
		}
		if rz+rh > rows-1 {
			rz = max(1, rows-1-rh)
		}
		rm := rect2i{x: rx, z: rz, w: rw, h: rh}
		rooms = append(rooms, rm)
		for z := rm.z; z < rm.z+rm.h; z++ {
			for x := rm.x; x < rm.x+rm.w; x++ {
				g.Set(x, z, '.')
			}
		}
	}

	// Sort rooms deterministically by (z, x).
	sort.Slice(rooms, func(i, j int) bool {
		if rooms[i].z != rooms[j].z {
			return rooms[i].z < rooms[j].z
		}
		return rooms[i].x < rooms[j].x
	})

	// Track which cells belong to rooms vs corridors.
	inRoom := make([][]bool, rows)
	for z := range rows {
		inRoom[z] = make([]bool, cols)
	}
	for _, rm := range rooms {
		for z := rm.z; z < rm.z+rm.h; z++ {
			for x := rm.x; x < rm.x+rm.w; x++ {
				inRoom[z][x] = true
			}
		}
	}

	// Connect all rooms via Prim's MST on room centers using Manhattan distance,
	// carving 1-cell-wide L-shaped corridors.
	if len(rooms) > 1 {
		connected := make([]bool, len(rooms))
		connected[0] = true
		for range len(rooms) - 1 {
			bestU, bestV := -1, -1
			bestDist := math.MaxInt
			for u := range rooms {
				if !connected[u] {
					continue
				}
				ux, uz := rooms[u].Center()
				for v := range rooms {
					if connected[v] {
						continue
					}
					vx, vz := rooms[v].Center()
					d := scenesculpt.AbsInt(ux-vx) + scenesculpt.AbsInt(uz-vz)
					if d < bestDist {
						bestDist = d
						bestU, bestV = u, v
					}
				}
			}
			if bestV < 0 {
				break
			}
			connected[bestV] = true
			ux, uz := rooms[bestU].Center()
			vx, vz := rooms[bestV].Center()
			carveLCorridor(g, ux, uz, vx, vz, rng.IntN(2) == 0)
		}
	}

	// Place doorways 'D' at room-corridor junctions where a corridor cell touches a room
	// and is flanked by walls on its perpendicular sides.
	for z := 1; z < rows-1; z++ {
		for x := 1; x < cols-1; x++ {
			if g.At(x, z) != '.' || inRoom[z][x] {
				continue
			}
			touchesRoom := (z > 0 && inRoom[z-1][x]) ||
				(z+1 < rows && inRoom[z+1][x]) ||
				(x > 0 && inRoom[z][x-1]) ||
				(x+1 < cols && inRoom[z][x+1])
			if !touchesRoom {
				continue
			}
			// Do not place two doors orthogonally adjacent.
			if g.At(x-1, z) == 'D' || g.At(x+1, z) == 'D' || g.At(x, z-1) == 'D' || g.At(x, z+1) == 'D' {
				continue
			}
			horizPassage := g.isWall(x, z-1) && g.isWall(x, z+1) && g.isWalkable(x-1, z) && g.isWalkable(x+1, z)
			vertPassage := g.isWall(x-1, z) && g.isWall(x+1, z) && g.isWalkable(x, z-1) && g.isWalkable(x, z+1)
			if horizPassage || vertPassage {
				g.Set(x, z, 'D')
			}
		}
	}

	// Helper to check if a cell is immediately adjacent to a doorway (avoid blocking doorways).
	nearDoor := func(x, z int) bool {
		return g.At(x-1, z) == 'D' || g.At(x+1, z) == 'D' || g.At(x, z-1) == 'D' || g.At(x, z+1) == 'D'
	}

	// Place interior features per room:
	// - Player spawn '@' in room 0 center
	// - Corner pillars 'P' in large rooms (w >= 5 && h >= 5)
	// - Stairs 'S' in the last room (when rooms >= 2)
	// - Chest spawns 'C' in non-start rooms (or room 0 if single room)
	// - Torch/lantern lights 'L' in every room
	for i, rm := range rooms {
		cx, cz := rm.Center()
		if i == 0 {
			g.Set(cx, cz, '@')
		}

		// Corner pillars inset by 1 cell from room corners in rooms >= 5x5.
		if rm.w >= 5 && rm.h >= 5 {
			corners := [][2]int{
				{rm.x + 1, rm.z + 1},
				{rm.x + rm.w - 2, rm.z + 1},
				{rm.x + 1, rm.z + rm.h - 2},
				{rm.x + rm.w - 2, rm.z + rm.h - 2},
			}
			for _, pt := range corners {
				if g.At(pt[0], pt[1]) == '.' && !nearDoor(pt[0], pt[1]) {
					g.Set(pt[0], pt[1], 'P')
				}
			}
		}

		// Stairs in the last room when there are at least 2 rooms.
		if i == len(rooms)-1 && len(rooms) >= 2 {
			placed := false
			candidates := [][2]int{
				{rm.x + rm.w - 1, cz},
				{rm.x, cz},
				{cx, rm.z + rm.h - 1},
				{cx, rm.z},
			}
			for _, pt := range candidates {
				if g.At(pt[0], pt[1]) == '.' && !nearDoor(pt[0], pt[1]) {
					g.Set(pt[0], pt[1], 'S')
					placed = true
					break
				}
			}
			if !placed && g.At(cx, cz) == '.' {
				g.Set(cx, cz, 'S')
			}
		}

		// Chest / prop spawn in rooms (prefer non-start rooms, or a corner of room 0 if single room).
		if i > 0 || len(rooms) == 1 {
			candidates := [][2]int{
				{rm.x, rm.z},
				{rm.x + rm.w - 1, rm.z},
				{rm.x, rm.z + rm.h - 1},
				{rm.x + rm.w - 1, rm.z + rm.h - 1},
				{cx, cz},
			}
			for _, pt := range candidates {
				if g.At(pt[0], pt[1]) == '.' && !nearDoor(pt[0], pt[1]) {
					g.Set(pt[0], pt[1], 'C')
					break
				}
			}
		}

		// Light marker 'L' in every room (prefer a wall-adjacent cell so torches mount cleanly, else center).
		lightPlaced := false
		lightCandidates := [][2]int{
			{cx, rm.z},
			{rm.x, cz},
			{rm.x + rm.w - 1, cz},
			{cx, rm.z + rm.h - 1},
			{cx, cz},
		}
		for _, pt := range lightCandidates {
			if g.At(pt[0], pt[1]) == '.' && !nearDoor(pt[0], pt[1]) {
				g.Set(pt[0], pt[1], 'L')
				lightPlaced = true
				break
			}
		}
		if !lightPlaced {
			for z := rm.z; z < rm.z+rm.h && !lightPlaced; z++ {
				for x := rm.x; x < rm.x+rm.w && !lightPlaced; x++ {
					if g.At(x, z) == '.' {
						g.Set(x, z, 'L')
						lightPlaced = true
					}
				}
			}
		}
	}

	return g, rooms
}

func carveLCorridor(g *dungeonGrid, x0, z0, x1, z1 int, horizFirst bool) {
	carveLineX := func(fromX, toX, z int) {
		step := 1
		if toX < fromX {
			step = -1
		}
		for x := fromX; ; x += step {
			if g.At(x, z) == '#' {
				g.Set(x, z, '.')
			}
			if x == toX {
				break
			}
		}
	}
	carveLineZ := func(fromZ, toZ, x int) {
		step := 1
		if toZ < fromZ {
			step = -1
		}
		for z := fromZ; ; z += step {
			if g.At(x, z) == '#' {
				g.Set(x, z, '.')
			}
			if z == toZ {
				break
			}
		}
	}
	if horizFirst {
		carveLineX(x0, x1, z0)
		carveLineZ(z0, z1, x1)
	} else {
		carveLineZ(z0, z1, x0)
		carveLineX(x0, x1, z1)
	}
}

// detectASCIIRooms identifies connected walkable regions separated by walls or doorways ('D')
// and returns their grid bounding rectangles in deterministic (z, x) order.
func detectASCIIRooms(g *dungeonGrid) []rect2i {
	visited := make([][]bool, g.rows)
	for z := range g.rows {
		visited[z] = make([]bool, g.cols)
	}
	var rects []rect2i
	for z := range g.rows {
		for x := range g.cols {
			if visited[z][x] || !g.isWalkable(x, z) || g.At(x, z) == 'D' {
				continue
			}
			// BFS flood fill over walkable non-door cells.
			queue := [][2]int{{x, z}}
			visited[z][x] = true
			minX, maxX := x, x
			minZ, maxZ := z, z
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				cx, cz := cur[0], cur[1]
				if cx < minX {
					minX = cx
				}
				if cx > maxX {
					maxX = cx
				}
				if cz < minZ {
					minZ = cz
				}
				if cz > maxZ {
					maxZ = cz
				}
				dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
				for _, d := range dirs {
					nx, nz := cx+d[0], cz+d[1]
					if g.inBounds(nx, nz) && !visited[nz][nx] && g.isWalkable(nx, nz) && g.At(nx, nz) != 'D' {
						visited[nz][nx] = true
						queue = append(queue, [2]int{nx, nz})
					}
				}
			}
			rects = append(rects, rect2i{x: minX, z: minZ, w: maxX - minX + 1, h: maxZ - minZ + 1})
		}
	}
	return rects
}

// DungeonPlan lays out the dungeon BuildDungeon would build from spec, an ASCII map (spec.MapText) or a BSP room-and-corridor layout (spec.Width, Depth, Rooms and Seed), without building its geometry: one row per line in BuildDungeon's tile characters, '#' wall, '.' floor, ' ' void and 'D', 'P', 'S', 'C', 'L' and '@' for the doors, pillars, stairs, chests, lights and player start, each row as wide as the widest.
func DungeonPlan(spec DungeonSpec) ([]string, error) {
	norm, err := resolveDungeonSpec(spec)
	if err != nil {
		return nil, err
	}
	var g *dungeonGrid
	if norm.mapText != "" {
		if g, err = parseDungeonASCII(norm.mapText); err != nil {
			return nil, err
		}
	} else {
		g, _ = generateProceduralDungeon(norm.width, norm.depth, norm.rooms, norm.seed)
	}
	rows := make([]string, g.rows)
	for r := range g.rows {
		rows[r] = string(g.cells[r])
	}
	return rows, nil
}

// BuildDungeon generates a deterministic 3D game dungeon from either an ASCII tilemap
// (when spec.MapText is non-empty) or a procedural BSP room-and-corridor layout.
// Geometry uses world-scale planar UVs (1 UV = 1m), named material slots
// ("floor", "wall", "trim", and optionally "ceiling"), glTF tangents, and hidden
// internal wall face culling between adjacent wall cells.
func BuildDungeon(spec DungeonSpec) (*sceneclothedit1.Scene, DungeonMetadata, error) {
	norm, err := resolveDungeonSpec(spec)
	if err != nil {
		return nil, DungeonMetadata{}, err
	}

	var (
		grid      *dungeonGrid
		roomRects []rect2i
		source    string
	)
	if norm.mapText != "" {
		source = "ascii"
		grid, err = parseDungeonASCII(norm.mapText)
		if err != nil {
			return nil, DungeonMetadata{}, err
		}
		roomRects = detectASCIIRooms(grid)
	} else {
		source = "procedural"
		grid, roomRects = generateProceduralDungeon(norm.width, norm.depth, norm.rooms, norm.seed)
	}

	cellSize := norm.grid
	wallH := norm.height
	wallT := norm.wallThickness
	slabT := min(wallT, cellSize*0.25)
	originX := -float64(grid.cols) * cellSize * 0.5
	originZ := -float64(grid.rows) * cellSize * 0.5

	cellBounds := func(cx, cz int) (x0, x1, z0, z1 float64) {
		x0 = originX + float64(cx)*cellSize
		x1 = x0 + cellSize
		z0 = originZ + float64(cz)*cellSize
		z1 = z0 + cellSize
		return
	}
	cellCenter := func(cx, cz int) (float64, float64) {
		return originX + (float64(cx)+0.5)*cellSize, originZ + (float64(cz)+0.5)*cellSize
	}

	var floorB, wallB, trimB, ceilB sceneprop.ArchMeshBuilder
	baseH := min(0.14, wallH*0.06)
	crownH := min(0.10, wallH*0.04)
	trimD := min(0.04, wallT*0.20)

	doors := make([]DungeonDoor, 0)
	spawns := make([]DungeonSpawn, 0)
	lights := make([]DungeonLight, 0)

	for cz := range grid.rows {
		for cx := range grid.cols {
			ch := grid.At(cx, cz)
			if ch == ' ' {
				continue
			}
			x0, x1, z0, z1 := cellBounds(cx, cz)
			midX, midZ := cellCenter(cx, cz)

			if ch == '#' {
				// Solid wall cell: skip internal hidden faces between adjacent wall cells.
				// Top cap (+Y) for crisp cutaway views.
				wallB.AddQuad(
					[3]float64{x0, wallH, z1},
					[3]float64{x1, wallH, z1},
					[3]float64{x1, wallH, z0},
					[3]float64{x0, wallH, z0},
					[3]float64{0, 1, 0},
				)
				// +X face
				if !grid.isWall(cx+1, cz) {
					wallB.AddQuad(
						[3]float64{x1, 0, z1},
						[3]float64{x1, 0, z0},
						[3]float64{x1, wallH, z0},
						[3]float64{x1, wallH, z1},
						[3]float64{1, 0, 0},
					)
					if grid.isWalkable(cx+1, cz) {
						trimB.AddBox(x1, x1+trimD, 0, baseH, z0, z1)
						trimB.AddBox(x1, x1+trimD, wallH-crownH, wallH, z0, z1)
					}
				}
				// -X face
				if !grid.isWall(cx-1, cz) {
					wallB.AddQuad(
						[3]float64{x0, 0, z0},
						[3]float64{x0, 0, z1},
						[3]float64{x0, wallH, z1},
						[3]float64{x0, wallH, z0},
						[3]float64{-1, 0, 0},
					)
					if grid.isWalkable(cx-1, cz) {
						trimB.AddBox(x0-trimD, x0, 0, baseH, z0, z1)
						trimB.AddBox(x0-trimD, x0, wallH-crownH, wallH, z0, z1)
					}
				}
				// +Z face
				if !grid.isWall(cx, cz+1) {
					wallB.AddQuad(
						[3]float64{x0, 0, z1},
						[3]float64{x1, 0, z1},
						[3]float64{x1, wallH, z1},
						[3]float64{x0, wallH, z1},
						[3]float64{0, 0, 1},
					)
					if grid.isWalkable(cx, cz+1) {
						trimB.AddBox(x0, x1, 0, baseH, z1, z1+trimD)
						trimB.AddBox(x0, x1, wallH-crownH, wallH, z1, z1+trimD)
					}
				}
				// -Z face
				if !grid.isWall(cx, cz-1) {
					wallB.AddQuad(
						[3]float64{x1, 0, z0},
						[3]float64{x0, 0, z0},
						[3]float64{x0, wallH, z0},
						[3]float64{x1, wallH, z0},
						[3]float64{0, 0, -1},
					)
					if grid.isWalkable(cx, cz-1) {
						trimB.AddBox(x0, x1, 0, baseH, z0-trimD, z0)
						trimB.AddBox(x0, x1, wallH-crownH, wallH, z0-trimD, z0)
					}
				}
				continue
			}

			// Walkable cell: emit floor top (+Y) and bottom (-Y), plus outer edges where neighbor is void.
			floorB.AddQuad(
				[3]float64{x0, 0, z1},
				[3]float64{x1, 0, z1},
				[3]float64{x1, 0, z0},
				[3]float64{x0, 0, z0},
				[3]float64{0, 1, 0},
			)
			floorB.AddQuad(
				[3]float64{x0, -slabT, z0},
				[3]float64{x1, -slabT, z0},
				[3]float64{x1, -slabT, z1},
				[3]float64{x0, -slabT, z1},
				[3]float64{0, -1, 0},
			)
			if !grid.isWalkable(cx+1, cz) {
				floorB.AddQuad(
					[3]float64{x1, -slabT, z1},
					[3]float64{x1, -slabT, z0},
					[3]float64{x1, 0, z0},
					[3]float64{x1, 0, z1},
					[3]float64{1, 0, 0},
				)
			}
			if !grid.isWalkable(cx-1, cz) {
				floorB.AddQuad(
					[3]float64{x0, -slabT, z0},
					[3]float64{x0, -slabT, z1},
					[3]float64{x0, 0, z1},
					[3]float64{x0, 0, z0},
					[3]float64{-1, 0, 0},
				)
			}
			if !grid.isWalkable(cx, cz+1) {
				floorB.AddQuad(
					[3]float64{x0, -slabT, z1},
					[3]float64{x1, -slabT, z1},
					[3]float64{x1, 0, z1},
					[3]float64{x0, 0, z1},
					[3]float64{0, 0, 1},
				)
			}
			if !grid.isWalkable(cx, cz-1) {
				floorB.AddQuad(
					[3]float64{x1, -slabT, z0},
					[3]float64{x0, -slabT, z0},
					[3]float64{x0, 0, z0},
					[3]float64{x1, 0, z0},
					[3]float64{0, 0, -1},
				)
			}

			// Optional ceiling slab over walkable cells with hidden internal side culling.
			if norm.ceiling {
				cy0, cy1 := wallH, wallH+slabT
				ceilB.AddQuad(
					[3]float64{x0, cy0, z0},
					[3]float64{x1, cy0, z0},
					[3]float64{x1, cy0, z1},
					[3]float64{x0, cy0, z1},
					[3]float64{0, -1, 0},
				)
				ceilB.AddQuad(
					[3]float64{x0, cy1, z1},
					[3]float64{x1, cy1, z1},
					[3]float64{x1, cy1, z0},
					[3]float64{x0, cy1, z0},
					[3]float64{0, 1, 0},
				)
				if !grid.isWalkable(cx+1, cz) {
					ceilB.AddQuad(
						[3]float64{x1, cy0, z1},
						[3]float64{x1, cy0, z0},
						[3]float64{x1, cy1, z0},
						[3]float64{x1, cy1, z1},
						[3]float64{1, 0, 0},
					)
				}
				if !grid.isWalkable(cx-1, cz) {
					ceilB.AddQuad(
						[3]float64{x0, cy0, z0},
						[3]float64{x0, cy0, z1},
						[3]float64{x0, cy1, z1},
						[3]float64{x0, cy1, z0},
						[3]float64{-1, 0, 0},
					)
				}
				if !grid.isWalkable(cx, cz+1) {
					ceilB.AddQuad(
						[3]float64{x0, cy0, z1},
						[3]float64{x1, cy0, z1},
						[3]float64{x1, cy1, z1},
						[3]float64{x0, cy1, z1},
						[3]float64{0, 0, 1},
					)
				}
				if !grid.isWalkable(cx, cz-1) {
					ceilB.AddQuad(
						[3]float64{x1, cy0, z0},
						[3]float64{x0, cy0, z0},
						[3]float64{x0, cy1, z0},
						[3]float64{x1, cy1, z0},
						[3]float64{0, 0, -1},
					)
				}
			}

			// Tile-specific architectural details and gameplay metadata.
			switch ch {
			case 'D':
				orient := "z" // passage along Z (arch spans X) by default
				if grid.isWall(cx, cz-1) && grid.isWall(cx, cz+1) && !(grid.isWall(cx-1, cz) && grid.isWall(cx+1, cz)) {
					orient = "x" // passage along X (arch spans Z)
				}
				buildDungeonDoorway(&wallB, &trimB, x0, x1, z0, z1, wallH, wallT, orient)
				doors = append(doors, DungeonDoor{
					ID:          len(doors) + 1,
					CellX:       cx,
					CellZ:       cz,
					Orientation: orient,
					Position:    [3]float64{midX, 0, midZ},
				})

			case 'P':
				buildDungeonPillar(&wallB, &trimB, midX, midZ, cellSize, wallH, wallT)
				spawns = append(spawns, DungeonSpawn{
					Kind:     "pillar",
					CellX:    cx,
					CellZ:    cz,
					Position: [3]float64{midX, 0, midZ},
				})

			case 'S':
				buildDungeonStairs(&floorB, &trimB, grid, cx, cz, x0, x1, z0, z1, wallH)
				spawns = append(spawns, DungeonSpawn{
					Kind:     "stairs",
					CellX:    cx,
					CellZ:    cz,
					Position: [3]float64{midX, 0, midZ},
				})

			case 'C':
				spawns = append(spawns, DungeonSpawn{
					Kind:     "chest",
					CellX:    cx,
					CellZ:    cz,
					Position: [3]float64{midX, 0, midZ},
				})

			case '@':
				spawns = append(spawns, DungeonSpawn{
					Kind:     "player",
					CellX:    cx,
					CellZ:    cz,
					Position: [3]float64{midX, 0, midZ},
				})

			case 'L':
				lx, ly, lz, lkind := buildDungeonLightFixture(&trimB, grid, cx, cz, x0, x1, z0, z1, wallH)
				lights = append(lights, DungeonLight{
					ID:        fmt.Sprintf("light_%d", len(lights)+1),
					Kind:      lkind,
					CellX:     cx,
					CellZ:     cz,
					Position:  [3]float64{lx, ly, lz},
					Color:     "#ffaa55",
					Intensity: 4.5,
					Range:     max(cellSize*4.0, 6.0),
				})
			}
		}
	}

	// Build room metadata list.
	metaRooms := make([]DungeonRoom, 0, len(roomRects))
	for i, rm := range roomRects {
		rx0 := originX + float64(rm.x)*cellSize
		rx1 := rx0 + float64(rm.w)*cellSize
		rz0 := originZ + float64(rm.z)*cellSize
		rz1 := rz0 + float64(rm.h)*cellSize
		metaRooms = append(metaRooms, DungeonRoom{
			ID:    i + 1,
			CellX: rm.x,
			CellZ: rm.z,
			Width: rm.w,
			Depth: rm.h,
			Center: [3]float64{
				0.5 * (rx0 + rx1),
				0,
				0.5 * (rz0 + rz1),
			},
			Bounds: scenecore4.Box{
				Min: [3]float64{rx0, 0, rz0},
				Max: [3]float64{rx1, wallH, rz1},
			},
		})
	}

	type slotSpec struct {
		name      string
		builder   *sceneprop.ArchMeshBuilder
		color     math3d.Vec4
		roughness float32
	}
	slots := []slotSpec{
		{name: "floor", builder: &floorB, color: norm.floorColor, roughness: dungeonFloorRoughness},
		{name: "wall", builder: &wallB, color: norm.wallColor, roughness: dungeonWallRoughness},
		{name: "trim", builder: &trimB, color: norm.trimColor, roughness: dungeonTrimRoughness},
		{name: "ceiling", builder: &ceilB, color: norm.ceilingColor, roughness: dungeonCeilingRoughness},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    = make([]string, 0, len(slots))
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
			return nil, DungeonMetadata{}, fmt.Errorf("scene: dungeon %s tangents: %w", sl.name, err)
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
		return nil, DungeonMetadata{}, fmt.Errorf("scene: dungeon produced no geometry")
	}

	const nodeName = "dungeon"
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, DungeonMetadata{}, err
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
	meta := DungeonMetadata{
		Source:        source,
		Seed:          norm.seed,
		Cols:          grid.cols,
		Rows:          grid.rows,
		Grid:          norm.grid,
		Height:        norm.height,
		WallThickness: norm.wallThickness,
		Ceiling:       norm.ceiling,
		Rooms:         metaRooms,
		Doors:         doors,
		Spawns:        spawns,
		Lights:        lights,
		Materials:     usedMats,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Bounds:        bounds,
		HasTangents:   hasTangents,
		ASCII:         grid.toASCII(),
	}
	return sc, meta, nil
}

func buildDungeonDoorway(wall, trim *sceneprop.ArchMeshBuilder, x0, x1, z0, z1, wallH, wallT float64, orient string) {
	span := x1 - x0
	openW := min(span*0.62, max(span-wallT*2.0, span*0.45))
	openH := min(wallH*0.78, 2.35)
	pierW := 0.5 * (span - openW)
	halfT := wallT * 0.5
	trimW := min(0.08, pierW*0.4)
	trimD := min(0.035, halfT*0.3)

	if orient == "z" {
		// Passage runs along Z; arch spans X across [x0, x1], centered at midZ.
		midZ := 0.5 * (z0 + z1)
		tz0, tz1 := midZ-halfT, midZ+halfT
		wall.AddBox(x0, x0+pierW, 0, wallH, tz0, tz1)
		wall.AddBox(x1-pierW, x1, 0, wallH, tz0, tz1)
		wall.AddBox(x0+pierW, x1-pierW, openH, wallH, tz0, tz1)

		// Stone jambs and lintel trim.
		trim.AddBox(x0+pierW-trimW, x0+pierW, 0, openH+trimW, tz0-trimD, tz1+trimD)
		trim.AddBox(x1-pierW, x1-pierW+trimW, 0, openH+trimW, tz0-trimD, tz1+trimD)
		trim.AddBox(x0+pierW-trimW, x1-pierW+trimW, openH, min(wallH, openH+trimW*1.4), tz0-trimD, tz1+trimD)
	} else {
		// Passage runs along X; arch spans Z across [z0, z1], centered at midX.
		midX := 0.5 * (x0 + x1)
		tx0, tx1 := midX-halfT, midX+halfT
		wall.AddBox(tx0, tx1, 0, wallH, z0, z0+pierW)
		wall.AddBox(tx0, tx1, 0, wallH, z1-pierW, z1)
		wall.AddBox(tx0, tx1, openH, wallH, z0+pierW, z1-pierW)

		trim.AddBox(tx0-trimD, tx1+trimD, 0, openH+trimW, z0+pierW-trimW, z0+pierW)
		trim.AddBox(tx0-trimD, tx1+trimD, 0, openH+trimW, z1-pierW, z1-pierW+trimW)
		trim.AddBox(tx0-trimD, tx1+trimD, openH, min(wallH, openH+trimW*1.4), z0+pierW-trimW, z1-pierW+trimW)
	}
}

func buildDungeonPillar(wall, trim *sceneprop.ArchMeshBuilder, cx, cz, cellSize, wallH, wallT float64) {
	r := min(cellSize*0.20, max(wallT*0.85, 0.18))
	baseH := min(0.22, wallH*0.09)
	capH := min(0.18, wallH*0.07)
	plinthR := r * 1.28

	// Base plinth, octagonal shaft, capital.
	trim.AddBox(cx-plinthR, cx+plinthR, 0, baseH, cz-plinthR, cz+plinthR)
	wall.AddCylinder(cx, cz, baseH, wallH-capH, r, 8)
	trim.AddBox(cx-plinthR, cx+plinthR, wallH-capH, wallH, cz-plinthR, cz+plinthR)
}

func buildDungeonStairs(floor, trim *sceneprop.ArchMeshBuilder, g *dungeonGrid, cx, cz int, x0, x1, z0, z1, wallH float64) {
	const steps = 6
	totalRise := min(wallH*0.60, 1.8)
	stepRise := totalRise / float64(steps)
	stringerW := min(0.08, (x1-x0)*0.06)

	// Orient stairs to climb away from an adjacent walkable cell (prefer +Z, -Z, +X, -X).
	dir := 0 // 0: climb +Z, 1: climb -Z, 2: climb +X, 3: climb -X
	switch {
	case g.isWalkable(cx, cz-1) && !g.isWalkable(cx, cz+1):
		dir = 0
	case g.isWalkable(cx, cz+1) && !g.isWalkable(cx, cz-1):
		dir = 1
	case g.isWalkable(cx-1, cz) && !g.isWalkable(cx+1, cz):
		dir = 2
	case g.isWalkable(cx+1, cz) && !g.isWalkable(cx-1, cz):
		dir = 3
	}

	switch dir {
	case 0, 1:
		stepD := (z1 - z0) / float64(steps)
		for i := range steps {
			h := float64(i+1) * stepRise
			var sz0, sz1 float64
			if dir == 0 {
				sz0 = z0 + float64(i)*stepD
				sz1 = sz0 + stepD
			} else {
				sz1 = z1 - float64(i)*stepD
				sz0 = sz1 - stepD
			}
			floor.AddBox(x0+stringerW, x1-stringerW, 0, h, sz0, sz1)
		}
		trim.AddBox(x0, x0+stringerW, 0, totalRise*0.5, z0, z1)
		trim.AddBox(x1-stringerW, x1, 0, totalRise*0.5, z0, z1)
	default:
		stepD := (x1 - x0) / float64(steps)
		for i := range steps {
			h := float64(i+1) * stepRise
			var sx0, sx1 float64
			if dir == 2 {
				sx0 = x0 + float64(i)*stepD
				sx1 = sx0 + stepD
			} else {
				sx1 = x1 - float64(i)*stepD
				sx0 = sx1 - stepD
			}
			floor.AddBox(sx0, sx1, 0, h, z0+stringerW, z1-stringerW)
		}
		trim.AddBox(x0, x1, 0, totalRise*0.5, z0, z0+stringerW)
		trim.AddBox(x0, x1, 0, totalRise*0.5, z1-stringerW, z1)
	}
}

func buildDungeonLightFixture(trim *sceneprop.ArchMeshBuilder, g *dungeonGrid, cx, cz int, x0, x1, z0, z1, wallH float64) (lx, ly, lz float64, kind string) {
	midX := 0.5 * (x0 + x1)
	midZ := 0.5 * (z0 + z1)
	torchY := min(wallH*0.68, 2.1)
	offset := min((x1-x0)*0.12, 0.22)

	// Mount a wall torch sconce if any orthogonal neighbor is a wall; otherwise place a standing lantern brazier.
	switch {
	case g.isWall(cx, cz-1):
		trim.AddBox(midX-0.05, midX+0.05, torchY-0.32, torchY-0.04, z0, z0+offset)
		return midX, torchY, z0 + offset + 0.08, "torch"
	case g.isWall(cx, cz+1):
		trim.AddBox(midX-0.05, midX+0.05, torchY-0.32, torchY-0.04, z1-offset, z1)
		return midX, torchY, z1 - offset - 0.08, "torch"
	case g.isWall(cx-1, cz):
		trim.AddBox(x0, x0+offset, torchY-0.32, torchY-0.04, midZ-0.05, midZ+0.05)
		return x0 + offset + 0.08, torchY, midZ, "torch"
	case g.isWall(cx+1, cz):
		trim.AddBox(x1-offset, x1, torchY-0.32, torchY-0.04, midZ-0.05, midZ+0.05)
		return x1 - offset - 0.08, torchY, midZ, "torch"
	default:
		standH := min(wallH*0.36, 1.0)
		trim.AddBox(midX-0.16, midX+0.16, 0, 0.14, midZ-0.16, midZ+0.16)
		trim.AddBox(midX-0.07, midX+0.07, 0.14, standH-0.14, midZ-0.07, midZ+0.07)
		trim.AddBox(midX-0.18, midX+0.18, standH-0.14, standH, midZ-0.18, midZ+0.18)
		return midX, standH + 0.25, midZ, "lantern"
	}
}

// BuildDungeonSceneYAML formats a ready-to-render NSGo Game scene YAML file referencing
// glbRelPath with a sensible camera and point lights placed at every DungeonLight marker.
func BuildDungeonSceneYAML(glbRelPath string, meta DungeonMetadata) string {
	var b strings.Builder
	b.WriteString("version: 4\n")
	b.WriteString("name: Dungeon\n")
	b.WriteString("environment:\n")
	b.WriteString("  sky:\n")
	b.WriteString("    kind: color\n")
	b.WriteString("    color: '#111318'\n")
	b.WriteString("  ambientIntensity: 0.24\n")
	b.WriteString("  tonemapping: aces\n")
	b.WriteString("  exposure: 1.1\n")
	b.WriteString("layers:\n")
	b.WriteString("  - name: main\n")
	b.WriteString("    objects:\n")

	// Camera placement: interior eye-level view when ceiling is enclosed, elevated cutaway overview otherwise.
	var camX, camY, camZ, rotX, rotY float64
	if meta.Ceiling {
		camY = min(meta.Height*0.58, 1.65)
		if len(meta.Rooms) > 0 {
			camX = meta.Rooms[0].Center[0]
			camZ = meta.Rooms[0].Center[2]
		}
		for _, sp := range meta.Spawns {
			if sp.Kind == "player" {
				camX = sp.Position[0]
				camZ = sp.Position[2]
				break
			}
		}
		// Aim toward the first doorway if available so the interior frame has depth.
		if len(meta.Doors) > 0 {
			dx := meta.Doors[0].Position[0] - camX
			dz := meta.Doors[0].Position[2] - camZ
			if dx*dx+dz*dz > 1e-4 {
				rotY = math.Atan2(-dx, -dz)
			}
		}
		rotX = -0.08
	} else {
		spanX := meta.Bounds.Max[0] - meta.Bounds.Min[0]
		spanZ := meta.Bounds.Max[2] - meta.Bounds.Min[2]
		span := max(spanX, spanZ)
		if span < 4 {
			span = 4
		}
		midX := 0.5 * (meta.Bounds.Min[0] + meta.Bounds.Max[0])
		midZ := 0.5 * (meta.Bounds.Min[2] + meta.Bounds.Max[2])
		camX = midX
		camY = span * 0.92
		camZ = midZ + span*0.78
		rotX = -0.82
		rotY = 0
	}

	fmt.Fprintf(&b, "      - id: cam\n")
	fmt.Fprintf(&b, "        x: %.4f\n", camX)
	fmt.Fprintf(&b, "        \"y\": %.4f\n", camY)
	fmt.Fprintf(&b, "        posZ: %.4f\n", camZ)
	fmt.Fprintf(&b, "        rotX: %.4f\n", rotX)
	fmt.Fprintf(&b, "        rotY: %.4f\n", rotY)
	b.WriteString("        camera:\n")
	b.WriteString("          fov: 50\n")
	b.WriteString("          current: true\n")

	// Subtle overhead moonlight/fill directional light so rooms without torches remain legible.
	b.WriteString("      - id: fill_light\n")
	b.WriteString("        \"y\": 10\n")
	b.WriteString("        rotX: -1.1\n")
	b.WriteString("        rotY: 0.4\n")
	b.WriteString("        light:\n")
	b.WriteString("          kind: directional\n")
	b.WriteString("          color: '#a8b8d8'\n")
	b.WriteString("          intensity: 0.65\n")

	// Reference the exported dungeon GLB.
	fmt.Fprintf(&b, "      - id: dungeon\n")
	fmt.Fprintf(&b, "        model: %q\n", glbRelPath)

	// Place point lights at every 'L' marker.
	for _, l := range meta.Lights {
		fmt.Fprintf(&b, "      - id: %s\n", l.ID)
		fmt.Fprintf(&b, "        x: %.4f\n", l.Position[0])
		fmt.Fprintf(&b, "        \"y\": %.4f\n", l.Position[1])
		fmt.Fprintf(&b, "        posZ: %.4f\n", l.Position[2])
		b.WriteString("        light:\n")
		b.WriteString("          kind: point\n")
		fmt.Fprintf(&b, "          color: '%s'\n", l.Color)
		fmt.Fprintf(&b, "          intensity: %.2f\n", l.Intensity)
		fmt.Fprintf(&b, "          range: %.2f\n", l.Range)
	}

	return b.String()
}
