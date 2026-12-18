package wfc

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// modularKit writes the default kiln modular kit's manifest to a directory, without its .glb files, which the rules never read.
func modularKit(t *testing.T) *Kit {
	t.Helper()
	res, err := scene.BuildModularKit(scene.ModularKitSpec{})
	if err != nil {
		t.Fatal(err)
	}
	return writeKit(t, res.Manifest)
}

func writeKit(t *testing.T, m scene.ModularKitManifest) *Kit {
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
	var pm scene.ModularKitPieceManifest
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
	m := scene.ModularKitManifest{Version: 1, Grid: 2, WallHeight: 3, Pieces: []scene.ModularKitPieceManifest{{
		Piece: "spur", File: "spur.glb",
		Connectors: []scene.ModularSnapConnector{{Name: "east", Position: [3]float64{1, 0, 0}, Normal: [3]float64{1, 0, 0}, ConnectorType: scene.ModularConnectorWallEdge}},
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
