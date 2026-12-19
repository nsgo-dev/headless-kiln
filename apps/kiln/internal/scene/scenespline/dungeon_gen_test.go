package scenespline

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestDungeonProceduralBSPDeterminismAndConnectivity(t *testing.T) {
	spec := DungeonSpec{
		Rooms:         6,
		Width:         20,
		Depth:         20,
		Seed:          1,
		Grid:          2.0,
		Height:        3.0,
		WallThickness: 0.3,
		Ceiling:       false,
	}

	scA, metaA, err := BuildDungeon(spec)
	if err != nil {
		t.Fatalf("BuildDungeon A: %v", err)
	}
	scB, metaB, err := BuildDungeon(spec)
	if err != nil {
		t.Fatalf("BuildDungeon B: %v", err)
	}

	if metaA.Source != "procedural" {
		t.Fatalf("source = %q, want procedural", metaA.Source)
	}
	if len(metaA.Rooms) < 4 {
		t.Fatalf("expected at least 4 rooms on 20x20 grid, got %d", len(metaA.Rooms))
	}
	if len(metaA.Lights) < len(metaA.Rooms) {
		t.Fatalf("expected at least one light per room (%d), got %d", len(metaA.Rooms), len(metaA.Lights))
	}
	if len(metaA.Doors) == 0 {
		t.Fatalf("expected doorways at room-corridor junctions, got 0\n%s", metaA.ASCII)
	}
	if !metaA.HasTangents || metaA.Vertices <= 0 || metaA.Triangles <= 0 {
		t.Fatalf("invalid mesh stats: %+v", metaA)
	}
	if !slices.Equal(metaA.Materials, []string{"floor", "wall", "trim"}) {
		t.Fatalf("materials = %v, want [floor wall trim]", metaA.Materials)
	}

	// Verify rooms do not overlap in grid coordinates.
	for i := range metaA.Rooms {
		a := metaA.Rooms[i]
		for j := i + 1; j < len(metaA.Rooms); j++ {
			b := metaA.Rooms[j]
			overlapX := a.CellX < b.CellX+b.Width && b.CellX < a.CellX+a.Width
			overlapZ := a.CellZ < b.CellZ+b.Depth && b.CellZ < a.CellZ+a.Depth
			if overlapX && overlapZ {
				t.Fatalf("rooms %d and %d overlap: %+v vs %+v", a.ID, b.ID, a, b)
			}
		}
	}

	// Verify player spawn exists and every room center is reachable via walkable cells.
	g, err := parseDungeonASCII(metaA.ASCII)
	if err != nil {
		t.Fatalf("re-parse ASCII: %v", err)
	}
	var start [2]int
	hasPlayer := false
	for _, sp := range metaA.Spawns {
		if sp.Kind == "player" {
			start = [2]int{sp.CellX, sp.CellZ}
			hasPlayer = true
			break
		}
	}
	if !hasPlayer {
		t.Fatalf("expected player spawn '@' in procedural dungeon")
	}
	visited := make([][]bool, g.rows)
	for r := range g.rows {
		visited[r] = make([]bool, g.cols)
	}
	queue := [][2]int{start}
	visited[start[1]][start[0]] = true
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, nz := cur[0]+d[0], cur[1]+d[1]
			if g.inBounds(nx, nz) && !visited[nz][nx] && g.isWalkable(nx, nz) {
				visited[nz][nx] = true
				queue = append(queue, [2]int{nx, nz})
			}
		}
	}
	for _, rm := range metaA.Rooms {
		rx := rm.CellX + rm.Width/2
		rz := rm.CellZ + rm.Depth/2
		if !visited[rz][rx] {
			t.Fatalf("room %d center (%d,%d) is not reachable from player spawn %v\n%s", rm.ID, rx, rz, start, metaA.ASCII)
		}
	}

	// Verify normals are unit length and GLB exports byte-identically.
	for _, part := range scA.Built.Drawables[0].Parts {
		for vi, n := range part.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("part %s normal %d not unit length: %.6f", part.Material.Name, vi, nLen)
			}
		}
	}
	glbA, reportA, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("procedural dungeon GLB is not deterministic")
	}
	if metaA.ASCII != metaB.ASCII || metaA.Triangles != metaB.Triangles || reportA.Materials != 3 {
		t.Fatalf("non-deterministic metadata or material count: mats=%d", reportA.Materials)
	}

	// Different seed should produce a different layout.
	specDiff := spec
	specDiff.Seed = 42
	_, metaDiff, err := BuildDungeon(specDiff)
	if err != nil {
		t.Fatalf("BuildDungeon seed 42: %v", err)
	}
	if metaDiff.ASCII == metaA.ASCII {
		t.Fatalf("expected different layout for seed 42 vs seed 1")
	}
}

func TestDungeonASCIITilemapAllTilesAndCeiling(t *testing.T) {
	ascii := strings.Join([]string{
		"###########",
		"#@..#..L..#",
		"#.P.D..C..#",
		"#L..#..S..#",
		"##D########",
		"#...#      ",
		"#####      ",
	}, "\n")

	sc, meta, err := BuildDungeon(DungeonSpec{
		MapText:       ascii,
		Grid:          2.0,
		Height:        3.0,
		WallThickness: 0.3,
		Ceiling:       true,
	})
	if err != nil {
		t.Fatalf("BuildDungeon ASCII: %v", err)
	}
	if meta.Source != "ascii" {
		t.Fatalf("source = %q, want ascii", meta.Source)
	}
	if meta.Cols != 11 || meta.Rows != 7 {
		t.Fatalf("dims = %dx%d, want 11x7", meta.Cols, meta.Rows)
	}
	if !slices.Equal(meta.Materials, []string{"floor", "wall", "trim", "ceiling"}) {
		t.Fatalf("materials = %v, want [floor wall trim ceiling]", meta.Materials)
	}
	if len(meta.Rooms) != 3 {
		t.Fatalf("rooms = %d, want 3", len(meta.Rooms))
	}
	if len(meta.Doors) != 2 {
		t.Fatalf("doors = %d, want 2", len(meta.Doors))
	}
	// Door 1 is at (4,2) with walls at (4,1) and (4,3) -> passage along X ("x").
	// Door 2 is at (2,4) with walls at (1,4) and (3,4) -> passage along Z ("z").
	if meta.Doors[0].Orientation != "x" || meta.Doors[1].Orientation != "z" {
		t.Fatalf("door orientations = [%s, %s], want [x, z]", meta.Doors[0].Orientation, meta.Doors[1].Orientation)
	}
	if len(meta.Lights) != 2 {
		t.Fatalf("lights = %d, want 2", len(meta.Lights))
	}

	spawnCounts := make(map[string]int)
	for _, sp := range meta.Spawns {
		spawnCounts[sp.Kind]++
	}
	for _, want := range []string{"player", "pillar", "chest", "stairs"} {
		if spawnCounts[want] != 1 {
			t.Errorf("spawn %q count = %d, want 1", want, spawnCounts[want])
		}
	}

	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB ASCII: %v", err)
	}
	if len(glb) == 0 || report.Materials != 4 {
		t.Fatalf("unexpected GLB export: bytes=%d materials=%d", len(glb), report.Materials)
	}
}

func TestDungeonHiddenWallFaceCulling(t *testing.T) {
	// A 2x2 solid wall block has 4 top faces + 8 outer side faces = 12 quads = 24 triangles.
	// Without internal face culling it would have 4 top + 16 side = 20 quads = 40 triangles.
	_, meta, err := BuildDungeon(DungeonSpec{
		MapText: "##\n##\n",
		Grid:    2.0,
		Height:  3.0,
	})
	if err != nil {
		t.Fatalf("BuildDungeon 2x2 wall: %v", err)
	}
	if meta.Triangles != 24 {
		t.Fatalf("2x2 wall triangles = %d, want 24 (internal faces must be culled)", meta.Triangles)
	}
	if !slices.Equal(meta.Materials, []string{"wall"}) {
		t.Fatalf("materials = %v, want [wall]", meta.Materials)
	}
}

func TestDungeonValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec DungeonSpec
	}{
		{"empty_map_spaces", DungeonSpec{MapText: "   \n  \n"}},
		{"unsupported_tile", DungeonSpec{MapText: "###\n#X#\n###"}},
		{"negative_grid", DungeonSpec{Grid: -1}},
		{"negative_height", DungeonSpec{Height: -2}},
		{"thick_wall", DungeonSpec{Grid: 2.0, WallThickness: 1.9}},
		{"too_small_proc", DungeonSpec{Width: 5, Depth: 5}},
		{"too_many_rooms", DungeonSpec{Rooms: 100}},
		{"bad_color", DungeonSpec{WallColor: "not-a-color"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildDungeon(tc.spec); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestDungeonSceneYAML(t *testing.T) {
	_, meta, err := BuildDungeon(DungeonSpec{
		Rooms:   4,
		Width:   16,
		Depth:   16,
		Seed:    3,
		Ceiling: true,
	})
	if err != nil {
		t.Fatalf("BuildDungeon: %v", err)
	}
	yml := BuildDungeonSceneYAML("level.glb", meta)
	for _, want := range []string{
		"version: 4",
		`model: "level.glb"`,
		"kind: point",
		"light_1",
		"current: true",
	} {
		if !strings.Contains(yml, want) {
			t.Errorf("scene YAML missing %q:\n%s", want, yml)
		}
	}
}
