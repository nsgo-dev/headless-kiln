package wfc

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// modularKit writes the default kiln modular kit's manifest to a directory, without its .glb files, which the rules never read.
func modularKit(t *testing.T) *Kit {
	t.Helper()
	res, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{})
	if err != nil {
		t.Fatal(err)
	}
	return writeKit(t, res.Manifest)
}

func writeKit(t *testing.T, m scenevertex.ModularKitManifest) *Kit {
	t.Helper()
	dir := t.TempDir()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kit.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	k, err := LoadKit(dir)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func solve(t *testing.T, r *Rules, o Options) *Result {
	t.Helper()
	res, err := Solve(r, o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// worldConnectors are the connectors of piece at its cell and turn, in level coordinates, keyed by type and position at centimetres, worked out with the rotation matrix rather than the rules' face keys.
func worldConnectors(k *Kit, p Placement) map[string]bool {
	m := k.Manifest
	var pm scenevertex.ModularKitPieceManifest
	for _, q := range m.Pieces {
		if q.Piece == p.Piece {
			pm = q
		}
	}
	th := float64(p.Rot) * math.Pi / 180
	c, s := math.Cos(th), math.Sin(th)
	origin := [3]float64{float64(p.Cell[0]) * m.Grid, float64(p.Cell[1]) * m.WallHeight, float64(p.Cell[2]) * m.Grid}
	out := map[string]bool{}
	for _, cn := range pm.Connectors {
		x, y, z := cn.Position[0], cn.Position[1], cn.Position[2]
		w := [3]float64{origin[0] + c*x + s*z, origin[1] + y, origin[2] - s*x + c*z}
		nx, nz := c*cn.Normal[0]+s*cn.Normal[2], -s*cn.Normal[0]+c*cn.Normal[2]
		r := func(v float64) float64 { return math.Round(v) + 0 }
		out[fmt.Sprintf("%s %.0f %.0f %.0f %.0f %.0f %.0f", cn.ConnectorType, r(w[0]*100), r(w[1]*100), r(w[2]*100), r(nx), r(cn.Normal[1]), r(nz))] = true
	}
	return out
}

// onFace keeps the connectors on the plane between a cell and its neighbour across face d, pointing out of the cell.
func onFace(k *Kit, conns map[string]bool, cell [3]int, d int) []string {
	m := k.Manifest
	var out []string
	for key := range conns {
		var typ string
		var x, y, z, nx, ny, nz float64
		fmt.Sscanf(key, "%s %f %f %f %f %f %f", &typ, &x, &y, &z, &nx, &ny, &nz)
		n := [3]float64{nx, ny, nz}
		if n != [3]float64{float64(dirStep[d][0]), float64(dirStep[d][1]), float64(dirStep[d][2])} {
			continue
		}
		pos := [3]float64{x / 100, y / 100, z / 100}
		var plane float64
		switch d {
		case PosX, NegX:
			plane = (float64(cell[0]) + float64(dirStep[d][0])/2) * m.Grid
		case PosZ, NegZ:
			plane = (float64(cell[2]) + float64(dirStep[d][2])/2) * m.Grid
		case PosY:
			plane = float64(cell[1]+1) * m.WallHeight
		case NegY:
			plane = float64(cell[1]) * m.WallHeight
		}
		if math.Abs(pos[d/2]-plane) > 0.011 {
			continue
		}
		// The partner's connector points the other way.
		out = append(out, fmt.Sprintf("%s %.0f %.0f %.0f", typ, x, y, z))
	}
	slices.Sort(out)
	return out
}

func TestSolveDeterministicPerSeed(t *testing.T) {
	k := modularKit(t)
	r, err := KitRules(k, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Size: [3]int{8, 2, 8}, Seed: 7}
	a, b := solve(t, r, o), solve(t, r, o)
	if !a.Solved || !b.Solved {
		t.Fatalf("not solved: %+v %+v", a.Reason, b.Reason)
	}
	if !slices.Equal(a.Cells, b.Cells) || a.Decisions != b.Decisions || a.Backtracks != b.Backtracks {
		t.Fatal("the same seed gave different levels")
	}
	o.Seed = 8
	if c := solve(t, r, o); !c.Solved || slices.Equal(a.Cells, c.Cells) {
		t.Fatalf("seed 8 solved %v and matched seed 7", c.Solved)
	}
}

func TestSolveHonoursConnectors(t *testing.T) {
	k := modularKit(t)
	r, err := KitRules(k, RuleOptions{Weights: map[string]float64{"wall": 4, "wall_door": 1, "wall_window": 1, "corner_outer": 3, EmptyPiece: 2}})
	if err != nil {
		t.Fatal(err)
	}
	walls := 0
	for seed := range int64(6) {
		res := solve(t, r, Options{Size: [3]int{10, 1, 10}, Seed: seed})
		if !res.Solved {
			t.Fatalf("seed %d: %s %+v", seed, res.Reason, res.Contradictions)
		}
		pls := Placements(r, res)
		at := map[[3]int]Placement{}
		for _, p := range pls {
			at[p.Cell] = p
		}
		for _, p := range pls {
			if p.Piece == "wall" || p.Piece == "corner_outer" {
				walls++
			}
			conns := worldConnectors(k, p)
			for d := range 6 {
				nb := [3]int{p.Cell[0] + dirStep[d][0], p.Cell[1] + dirStep[d][1], p.Cell[2] + dirStep[d][2]}
				mine := onFace(k, conns, p.Cell, d)
				var theirs []string
				if q, ok := at[nb]; ok {
					theirs = onFace(k, worldConnectors(k, q), nb, d^1)
				}
				if nb[0] < 0 || nb[0] >= 10 || nb[1] != 0 || nb[2] < 0 || nb[2] >= 10 {
					continue
				}
				if !slices.Equal(mine, theirs) {
					t.Fatalf("seed %d: %s@%d at %v face %s carries %v, its neighbour %v", seed, p.Piece, p.Rot, p.Cell, DirNames[d], mine, theirs)
				}
			}
		}
	}
	if walls == 0 {
		t.Fatal("no seed placed a wall")
	}
}

func TestSolveHonoursPins(t *testing.T) {
	k := modularKit(t)
	r, err := KitRules(k, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	pins := []Pin{{Cell: [3]int{0, 0, 3}, Piece: "wall_door", Rot: 90}, {Cell: [3]int{6, 0, 6}, Piece: "corner_outer", Rot: 180}, {Cell: [3]int{3, 0, 3}, Piece: EmptyPiece, Rot: -1}, {Cell: [3]int{4, 0, 0}, Piece: "wall_window", Rot: -1}}
	res := solve(t, r, Options{Size: [3]int{7, 1, 7}, Seed: 3, Pins: pins})
	if !res.Solved {
		t.Fatalf("%s %+v", res.Reason, res.Contradictions)
	}
	for _, p := range pins {
		v := r.Variants[res.Cells[res.Index(p.Cell)]]
		if v.Piece != p.Piece || (p.Rot >= 0 && v.Rot != p.Rot) {
			t.Fatalf("pin %s holds %s", p, v.Name())
		}
	}
}

func TestSolveReportsContradiction(t *testing.T) {
	// One piece whose +X face carries a connector no piece offers on its -X face, and no empty cell: nothing but the last column can hold it.
	m := scenevertex.ModularKitManifest{Version: 1, Grid: 2, WallHeight: 3, Pieces: []scenevertex.ModularKitPieceManifest{{
		Piece: "spur", File: "spur.glb",
		Connectors: []scenevertex.ModularSnapConnector{{Name: "east", Position: [3]float64{1, 0, 0}, Normal: [3]float64{1, 0, 0}, ConnectorType: scenevertex.ModularConnectorWallEdge}},
	}}}
	k := writeKit(t, m)
	r, err := KitRules(k, RuleOptions{Weights: map[string]float64{EmptyPiece: 0}, Rotations: map[string][]int{"spur": {0}}})
	if err != nil {
		t.Fatal(err)
	}
	res := solve(t, r, Options{Size: [3]int{3, 1, 1}, Seed: 1})
	if res.Solved || res.Reason != ReasonImpossible || len(res.Contradictions) == 0 {
		t.Fatalf("got %+v", res)
	}
	for _, c := range res.Contradictions {
		if c.Cell[0] == 2 {
			t.Fatalf("the last column can hold the spur: %+v", res.Contradictions)
		}
	}
	// Adjacent pins that cannot meet.
	k = modularKit(t)
	r, err = KitRules(k, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	res = solve(t, r, Options{Size: [3]int{4, 1, 4}, Seed: 1, Pins: []Pin{{Cell: [3]int{1, 0, 1}, Piece: "wall", Rot: 0}, {Cell: [3]int{2, 0, 1}, Piece: "wall", Rot: 90}}})
	if res.Solved || res.Reason != ReasonImpossible || len(res.Contradictions) == 0 {
		t.Fatalf("got %+v", res)
	}
	c := res.Contradictions[0]
	if c.Pinned == "" || len(c.Neighbours) != 4 {
		t.Fatalf("contradiction %+v", c)
	}
	data, err := json.Marshal(res.Contradictions)
	if err != nil || len(data) == 0 {
		t.Fatal(err)
	}
}

// room is a 3x3 room drawn with the modular kit's corners, walls, a door and a floor.
var room = []Placement{
	{Cell: [3]int{0, 0, 0}, Piece: "corner_outer", Rot: 0},
	{Cell: [3]int{1, 0, 0}, Piece: "wall", Rot: 0},
	{Cell: [3]int{2, 0, 0}, Piece: "corner_outer", Rot: 270},
	{Cell: [3]int{0, 0, 1}, Piece: "wall", Rot: 90},
	{Cell: [3]int{1, 0, 1}, Piece: "floor", Rot: 0},
	{Cell: [3]int{2, 0, 1}, Piece: "wall_door", Rot: 90},
	{Cell: [3]int{0, 0, 2}, Piece: "corner_outer", Rot: 90},
	{Cell: [3]int{1, 0, 2}, Piece: "wall", Rot: 0},
	{Cell: [3]int{2, 0, 2}, Piece: "corner_outer", Rot: 180},
}

// adjacencies lists the neighbour pairs of a placed grid as "a face b", the space around it empty.
func adjacencies(pls []Placement, size [3]int) map[string]bool {
	name := map[[3]int]string{}
	for _, p := range pls {
		name[p.Cell] = fmt.Sprintf("%s@%d", p.Piece, p.Rot)
	}
	get := func(c [3]int) string {
		if n, ok := name[c]; ok {
			return n
		}
		return EmptyPiece
	}
	out := map[string]bool{}
	for z := -1; z <= size[2]; z++ {
		for y := -1; y <= size[1]; y++ {
			for x := -1; x <= size[0]; x++ {
				c := [3]int{x, y, z}
				for d := range 6 {
					nb := [3]int{x + dirStep[d][0], y + dirStep[d][1], z + dirStep[d][2]}
					if nb[0] < -1 || nb[1] < -1 || nb[2] < -1 || nb[0] > size[0] || nb[1] > size[1] || nb[2] > size[2] {
						continue
					}
					out[get(c)+" "+DirNames[d]+" "+get(nb)] = true
				}
			}
		}
	}
	return out
}

func TestLearnRulesFromExample(t *testing.T) {
	k := modularKit(t)
	path := filepath.Join(k.Dir, "room.scene.yaml")
	// Offset the room so reading it back has to shift it to the origin.
	shifted := slices.Clone(room)
	for i := range shifted {
		shifted[i].Cell[0] += 2
		shifted[i].Cell[2] -= 1
	}
	data, err := LevelScene(k, shifted, path, "room")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, size, err := ReadLevel(k, path)
	if err != nil {
		t.Fatal(err)
	}
	if size != [3]int{3, 1, 3} || !slices.Equal(got, room) {
		t.Fatalf("read back %v %v", size, got)
	}
	r, ex, err := LearnRules(k, path, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Placed != len(room) || len(r.Variants) != 1+8 {
		t.Fatalf("example %+v, %d variants", ex, len(r.Variants))
	}
	learned := adjacencies(room, size)
	index := map[string]int{}
	for i, v := range r.Variants {
		index[v.Name()] = i
	}
	for a := range r.Variants {
		for d := range 6 {
			for b := range r.Variants {
				key := r.Variants[a].Name() + " " + DirNames[d] + " " + r.Variants[b].Name()
				if r.Allows(a, d, b) != learned[key] {
					t.Fatalf("%s: allowed %v, in the example %v", key, r.Allows(a, d, b), learned[key])
				}
			}
		}
	}
	solvedRooms := 0
	for seed := range int64(8) {
		res := solve(t, r, Options{Size: [3]int{9, 1, 9}, Seed: seed, Border: BorderEmpty, Budget: 5000})
		if !res.Solved {
			continue
		}
		solvedRooms++
		pls := Placements(r, res)
		for key := range adjacencies(pls, res.Size) {
			if !learned[key] {
				t.Fatalf("seed %d: %s is not in the example", seed, key)
			}
		}
	}
	if solvedRooms == 0 {
		t.Fatal("no seed solved")
	}
	// The example's own size, with its door pinned, reproduces it.
	res := solve(t, r, Options{Size: size, Seed: 1, Border: BorderEmpty, Pins: []Pin{{Cell: [3]int{2, 0, 1}, Piece: "wall_door", Rot: 90}}})
	if !res.Solved {
		t.Fatalf("%s %+v", res.Reason, res.Contradictions)
	}
	if pls := Placements(r, res); !slices.Equal(pls, room) {
		t.Fatalf("got %v", pls)
	}
}

func TestKitRulesRejects(t *testing.T) {
	k := modularKit(t)
	for _, o := range []RuleOptions{
		{Weights: map[string]float64{"nope": 1}},
		{Weights: map[string]float64{"wall": -1}},
		{Rotations: map[string][]int{"wall": {45}}},
		{Rotations: map[string][]int{"nope": {0}}},
	} {
		if _, err := KitRules(k, o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
	r, err := KitRules(k, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []Options{
		{Size: [3]int{0, 1, 1}},
		{Size: [3]int{300, 1, 300}},
		{Size: [3]int{2, 1, 2}, Pins: []Pin{{Cell: [3]int{2, 0, 0}, Piece: "wall", Rot: -1}}},
		{Size: [3]int{2, 1, 2}, Pins: []Pin{{Cell: [3]int{0, 0, 0}, Piece: "nope", Rot: -1}}},
		{Size: [3]int{2, 1, 2}, Pins: []Pin{{Cell: [3]int{0, 0, 0}, Piece: "wall", Rot: 0}, {Cell: [3]int{0, 0, 0}, Piece: "floor", Rot: 0}}},
		{Size: [3]int{2, 1, 2}, Border: "wrap"},
	} {
		if _, err := Solve(r, o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}

// themeKit writes a kiln modular kit of the theme's manifest.
func themeKit(t *testing.T, theme string) *Kit {
	t.Helper()
	res, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{Theme: theme})
	if err != nil {
		t.Fatal(err)
	}
	return writeKit(t, res.Manifest)
}

// worldSockets are tile p's sockets in level coordinates, keyed by type and position at centimetres and by outward normal, worked out with the rotation matrix rather than the rules' face keys.
func worldSockets(k *Kit, p Placement) map[[3]int][]string {
	m := k.Manifest
	tl := m.Tiles[k.tileIndex(p.Piece)]
	th := float64(p.Rot) * math.Pi / 180
	c, s := math.Cos(th), math.Sin(th)
	origin := [3]float64{float64(p.Cell[0]) * m.Grid, float64(p.Cell[1]) * m.WallHeight, float64(p.Cell[2]) * m.Grid}
	out := map[[3]int][]string{}
	for _, sk := range tl.Sockets {
		x, y, z := sk.Position[0], sk.Position[1], sk.Position[2]
		w := [3]float64{origin[0] + c*x + s*z, origin[1] + y, origin[2] - s*x + c*z}
		n := [3]int{int(math.Round(c*sk.Normal[0] + s*sk.Normal[2])), int(math.Round(sk.Normal[1])), int(math.Round(-s*sk.Normal[0] + c*sk.Normal[2]))}
		out[n] = append(out[n], fmt.Sprintf("%s %.0f %.0f %.0f", sk.ConnectorType, math.Round(w[0]*100)+0, math.Round(w[1]*100)+0, math.Round(w[2]*100)+0))
	}
	for n := range out {
		slices.Sort(out[n])
	}
	return out
}

func hasSocket(list []string, typ string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return len(s) > len(typ) && s[:len(typ)+1] == typ+" " })
}

// checkRooms holds a tile level to what a room is: every socket on a face meets the same socket at the same place across it, so no floor runs out into an empty cell or past the grid and every wall runs on into a wall; each wall has a floor on its inner side and nothing on its outer one; doors stand on the ground storey.
func checkRooms(t *testing.T, k *Kit, res *Result, pls []Placement) (floors int) {
	t.Helper()
	at := map[[3]int]Placement{}
	for _, p := range pls {
		at[p.Cell] = p
	}
	steps := [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
	for _, p := range pls {
		mine := worldSockets(k, p)
		for _, d := range steps {
			nb := [3]int{p.Cell[0] + d[0], p.Cell[1] + d[1], p.Cell[2] + d[2]}
			inside := nb[0] >= 0 && nb[0] < res.Size[0] && nb[1] >= 0 && nb[1] < res.Size[1] && nb[2] >= 0 && nb[2] < res.Size[2]
			if !inside && d[1] != 0 {
				continue // below the ground storey and above the top one stay free
			}
			var theirs []string
			if q, ok := at[nb]; ok {
				theirs = worldSockets(k, q)[[3]int{-d[0], -d[1], -d[2]}]
			}
			if !slices.Equal(mine[d], theirs) {
				t.Fatalf("%s@%d at %v carries %v toward %v, its neighbour %v", p.Piece, p.Rot, p.Cell, mine[d], d, theirs)
			}
		}
		if p.Piece == "floor" {
			floors++
		}
		if p.Piece == "wall" || p.Piece == "wall_door" || p.Piece == "wall_window" {
			th := float64(p.Rot) * math.Pi / 180
			in := [3]int{int(math.Round(math.Sin(th))), 0, int(math.Round(math.Cos(th)))}
			inner, ok := at[[3]int{p.Cell[0] + in[0], p.Cell[1], p.Cell[2] + in[2]}]
			if !ok || !slices.ContainsFunc(k.Manifest.Tiles[k.tileIndex(inner.Piece)].Parts, func(pt scenevertex.ModularTilePart) bool { return pt.Piece == "floor" }) {
				t.Fatalf("%s@%d at %v has %+v on its inner side", p.Piece, p.Rot, p.Cell, inner)
			}
			outer := [3]int{p.Cell[0] - in[0], p.Cell[1], p.Cell[2] - in[2]}
			if q, ok := at[outer]; ok && hasSocket(worldSockets(k, q)[in], scenevertex.ModularSocketRoom) {
				t.Fatalf("%s@%d at %v backs onto the floor of %s@%d", p.Piece, p.Rot, p.Cell, q.Piece, q.Rot)
			}
			if p.Piece == "wall_door" && p.Cell[1] != 0 {
				t.Fatalf("a door on storey %d at %v", p.Cell[1], p.Cell)
			}
		}
	}
	return floors
}

func TestTileRulesMakeRooms(t *testing.T) {
	for _, theme := range scenevertex.ModularThemes() {
		k := themeKit(t, theme)
		r, err := TileRules(k, RuleOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Source != SourceTiles || len(r.Variants) != 1+len(k.Manifest.Tiles)*4 {
			t.Fatalf("%s: %s rules, %d variants", theme, r.Source, len(r.Variants))
		}
		floors, walls, doors := 0, 0, 0
		for seed := range int64(6) {
			res := solve(t, r, Options{Size: [3]int{12, 1, 12}, Seed: seed, Border: BorderEmpty})
			if !res.Solved {
				t.Fatalf("%s seed %d: %s %+v", theme, seed, res.Reason, res.Contradictions)
			}
			pls := Placements(r, res)
			floors += checkRooms(t, k, res, pls)
			for _, p := range pls {
				switch p.Piece {
				case "wall", "wall_window":
					walls++
				case "wall_door":
					doors++
				}
			}
		}
		if floors == 0 || walls == 0 || doors == 0 {
			t.Fatalf("%s: %d floors, %d walls, %d doors over six seeds", theme, floors, walls, doors)
		}
	}
}

func TestTileRulesStoreys(t *testing.T) {
	k := themeKit(t, scenevertex.ModularThemeCastle)
	r, err := TileRules(k, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for seed := range int64(3) {
		res := solve(t, r, Options{Size: [3]int{10, 2, 10}, Seed: seed, Border: BorderEmpty, Pins: []Pin{{Cell: [3]int{0, 1, 4}, Piece: "wall_window", Rot: 90}}})
		if !res.Solved {
			t.Fatalf("seed %d: %s %+v", seed, res.Reason, res.Contradictions)
		}
		checkRooms(t, k, res, Placements(r, res))
	}
	// A door above the ground storey stands on nothing that offers ground.
	res := solve(t, r, Options{Size: [3]int{6, 2, 6}, Seed: 1, Border: BorderEmpty, Pins: []Pin{{Cell: [3]int{0, 1, 2}, Piece: "wall_door", Rot: 90}}})
	if res.Solved {
		t.Fatal("a door stood on the upper storey")
	}
}

func TestTileRulesDeterministicPerSeed(t *testing.T) {
	k := themeKit(t, scenevertex.ModularThemeCastle)
	r, err := TileRules(k, RuleOptions{})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Size: [3]int{10, 1, 10}, Seed: 7, Border: BorderEmpty}
	a, b := solve(t, r, o), solve(t, r, o)
	if !a.Solved || !slices.Equal(a.Cells, b.Cells) || a.Decisions != b.Decisions || a.Backtracks != b.Backtracks {
		t.Fatal("the same seed gave different levels")
	}
	o.Seed = 8
	if c := solve(t, r, o); !c.Solved || slices.Equal(a.Cells, c.Cells) {
		t.Fatalf("seed 8 solved %v and matched seed 7", c.Solved)
	}
}

// TestTilesLeaveConnectorsAlone checks that a kit.json without tiles, as kiln modular wrote it before, loads and solves by its connectors exactly as the same kit with tiles does under KitRules.
func TestTilesLeaveConnectorsAlone(t *testing.T) {
	res, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{})
	if err != nil {
		t.Fatal(err)
	}
	withTiles := writeKit(t, res.Manifest)
	bare := res.Manifest
	bare.Tiles = nil
	old := writeKit(t, bare)
	if old.HasTiles() || !withTiles.HasTiles() {
		t.Fatal("HasTiles")
	}
	if _, err := TileRules(old, RuleOptions{}); err == nil {
		t.Fatal("tile rules from a kit with no tiles")
	}
	o := RuleOptions{Weights: map[string]float64{"wall": 4, "corner_outer": 3, EmptyPiece: 2}}
	ra, err := KitRules(old, o)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := KitRules(withTiles, o)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ra.Variants, rb.Variants) {
		t.Fatal("variants differ")
	}
	so := Options{Size: [3]int{8, 1, 8}, Seed: 5}
	if a, b := solve(t, ra, so), solve(t, rb, so); !a.Solved || !slices.Equal(a.Cells, b.Cells) {
		t.Fatal("the kit without tiles solved differently")
	}
}

func TestTileLevelScene(t *testing.T) {
	k := themeKit(t, scenevertex.ModularThemeCastle)
	m := k.Manifest
	path := filepath.Join(k.Dir, "room.scene.yaml")
	pls := []Placement{{Cell: [3]int{1, 0, 2}, Piece: "wall", Rot: 90, Tile: true}, {Cell: [3]int{2, 0, 2}, Piece: "floor", Rot: 0, Tile: true}}
	data, err := LevelScene(k, pls, path, "room")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: path})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]float64{}
	for _, o := range doc.Layers[0].Objects {
		got[o.ID] = [2]float64{float64(o.X), float64(o.PosZ)}
	}
	edge := -m.Grid/2 + m.WallThickness/2
	want := map[string][2]float64{
		"wall_1_0_2_floor": {m.Grid, 2 * m.Grid},
		// Turned 90, the wall along the cell's -Z edge runs along its -X edge.
		"wall_1_0_2_wall": {m.Grid + edge, 2 * m.Grid},
		"floor_2_0_2":     {2 * m.Grid, 2 * m.Grid},
	}
	if len(got) != len(want) {
		t.Fatalf("objects %v", got)
	}
	for id, w := range want {
		g, ok := got[id]
		if !ok || math.Abs(g[0]-w[0]) > 1e-4 || math.Abs(g[1]-w[1]) > 1e-4 {
			t.Fatalf("%s at %v, want %v", id, g, w)
		}
	}
}

func TestLoadKitRejectsTiles(t *testing.T) {
	res, err := scenevertex.BuildModularKit(scenevertex.ModularKitSpec{})
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(m *scenevertex.ModularKitManifest){
		func(m *scenevertex.ModularKitManifest) { m.Tiles[0].Tile = "" },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[0].Tile = EmptyPiece },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[1].Tile = m.Tiles[0].Tile },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[0].Weight = -1 },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[0].Parts = nil },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[0].Parts[0].Piece = "nope" },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[1].Parts[1].Piece = m.Tiles[1].Parts[0].Piece },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[1].Parts[1].Rot = 45 },
		func(m *scenevertex.ModularKitManifest) { m.Tiles[0].Sockets[0].ConnectorType = "" },
	} {
		m := res.Manifest
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		var cp scenevertex.ModularKitManifest
		if err := json.Unmarshal(data, &cp); err != nil {
			t.Fatal(err)
		}
		bad(&cp)
		data, err = json.Marshal(cp)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "kit.json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKit(dir); err == nil {
			t.Errorf("%+v: loaded", cp.Tiles[:2])
		}
	}
	k := modularKit(t)
	for _, o := range []RuleOptions{
		{Weights: map[string]float64{"corner_outer": 1}},
		{Rotations: map[string][]int{"ceiling": {0}}},
	} {
		if _, err := TileRules(k, o); err == nil {
			t.Errorf("%+v: no error for a piece no tile is named after", o)
		}
	}
}
