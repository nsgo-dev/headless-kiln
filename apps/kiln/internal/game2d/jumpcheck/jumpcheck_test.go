package jumpcheck

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/platformer"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// ascii builds a level of 16-pixel tiles from rows: # solid, = one-way, ^ hazard, @ the player's start, E an exit, * a coin; anything else is air.
func ascii(t *testing.T, rows ...string) *Level {
	t.Helper()
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	lv := NewLevel(w, len(rows), 16, 16)
	for y, r := range rows {
		for x := range len(r) {
			mid := func(typ string) {
				lv.Objects = append(lv.Objects, Object{Type: typ, X: (float64(x) + 0.5) * 16, Y: (float64(y) + 0.5) * 16})
			}
			switch r[x] {
			case '#':
				lv.Set(x, y, Solid)
			case '=':
				lv.Set(x, y, OneWay)
			case '^':
				lv.Set(x, y, Hazard)
			case '@':
				mid("player")
			case 'E':
				mid("exit")
			case '*':
				mid("coin")
			}
		}
	}
	return lv
}

// exact is a controller whose arcs are easy to work out by hand: at 60 steps a second it runs 1.5 pixels a step from the first, a jump rises 72.5 pixels in 30 steps and is back at its height after 59, it does not cut jumps short, and it has no coyote time, wall jumps, air jumps or dash.
func exact() platformer.Config {
	return platformer.Config{Version: platformer.CurrentVersion, JumpSpeed: 300, JumpCut: 1, Gravity: 600, RunSpeed: 90}
}

func check(t *testing.T, lv *Level, cfg platformer.Config) *Result {
	t.Helper()
	res, err := Check(lv, Options{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if res.Exhausted {
		t.Fatalf("the search ran out of budget after %d steps", res.Steps)
	}
	return res
}

func codes(res *Result) []string {
	var out []string
	for _, d := range res.Diags {
		out = append(out, d.Code)
	}
	return out
}

func reached(res *Result, kind string) bool {
	for _, t := range res.Targets {
		if t.Kind == kind && !t.Reached {
			return false
		}
	}
	return true
}

// gapLevel is a floor with a bottomless gap of n tiles between the start and the exit.
func gapLevel(t *testing.T, n int) *Level {
	t.Helper()
	air := strings.Repeat(".", 8+n)
	return ascii(t, air, air, air, air, air,
		".@...."+strings.Repeat(".", n)+".E",
		"####"+strings.Repeat(".", n)+"####")
}

// TestGapAtMaxJumpDistance holds the exact controller to its arc: from the edge at 1.5 pixels a step it is airborne for 59 steps, so the 12-pixel player's front lands at most 100 pixels past the edge it took off from, across a 6-tile gap of 96 pixels but not a 7-tile one.
func TestGapAtMaxJumpDistance(t *testing.T) {
	for n := 1; n <= 8; n++ {
		res := check(t, gapLevel(t, n), exact())
		if got, want := reached(res, KindExit), n <= 6; got != want {
			t.Errorf("gap of %d tiles: exit reached %v, want %v (%v)", n, got, want, codes(res))
		}
	}
}

// TestGapDefaultController finds the widest gap NSGo Game's default controller crosses, and holds every narrower gap crossable and the next one not.
func TestGapDefaultController(t *testing.T) {
	widest := 0
	for n := 1; n <= 10; n++ {
		if reached(check(t, gapLevel(t, n), platformer.DefaultConfig()), KindExit) {
			if widest != n-1 {
				t.Fatalf("a %d-tile gap is crossable but a %d-tile one is not", n, n-1)
			}
			widest = n
		}
	}
	// 284 up at 720 down is about 0.79 s in the air at 98 a second: 77 pixels, plus coyote time and the player's width.
	if widest < 4 || widest > 6 {
		t.Errorf("the default controller crosses gaps up to %d tiles, want 4 to 6", widest)
	}
}

// TestCoyoteTime holds that coyote time carries the player further: 300 ms of it falls 17 steps past the edge before the jump, which with the jump's shorter fall back to the ground lands about 118 pixels on, across the 7-tile gap that 0 ms cannot cross.
func TestCoyoteTime(t *testing.T) {
	cfg := exact()
	if reached(check(t, gapLevel(t, 7), cfg), KindExit) {
		t.Fatal("without coyote time a 7-tile gap is crossable")
	}
	cfg.CoyoteTime = 300 * time.Millisecond
	if !reached(check(t, gapLevel(t, 7), cfg), KindExit) {
		t.Error("with 300ms of coyote time a 7-tile gap is not crossable")
	}
	if reached(check(t, gapLevel(t, 8), cfg), KindExit) {
		t.Error("with 300ms of coyote time an 8-tile gap is crossable")
	}
}

// ledgeLevel puts the exit on a ledge h tiles above the floor.
func ledgeLevel(t *testing.T, h int) *Level {
	t.Helper()
	rows := []string{}
	for range 12 - h {
		rows = append(rows, "............")
	}
	rows[len(rows)-1] = ".@.......E.."
	for range h {
		rows = append(rows, ".......#####")
	}
	return ascii(t, append(rows, "############")...)
}

// TestLedgeAboveJumpHeight holds the exact controller's 72.5-pixel jump to a ledge 4 tiles up and not 5, and an air jump or wall jumps up the ledge's face to the one 5 tiles up.
func TestLedgeAboveJumpHeight(t *testing.T) {
	if !reached(check(t, ledgeLevel(t, 4), exact()), KindExit) {
		t.Error("a ledge 4 tiles up is not reachable")
	}
	res := check(t, ledgeLevel(t, 5), exact())
	if reached(res, KindExit) || !slices.Contains(codes(res), diag.CodeJumpUnreachable) {
		t.Errorf("a ledge 5 tiles up is reachable: %v", codes(res))
	}
	air := exact()
	air.AirJumps = 1
	if !reached(check(t, ledgeLevel(t, 5), air), KindExit) {
		t.Error("with an air jump a ledge 5 tiles up is not reachable")
	}
	wall := exact()
	wall.WallJumpSpeedX, wall.WallJumpSpeedY, wall.WallJumpLock, wall.WallCoyoteTime, wall.WallSlideSpeed = 120, 300, 100*time.Millisecond, 80*time.Millisecond, 60
	res = check(t, ledgeLevel(t, 5), wall)
	if !reached(res, KindExit) {
		t.Error("with wall jumps a ledge 5 tiles up is not reachable")
	}
	if res.Wall == 0 {
		t.Error("no wall was clung to")
	}
}

// pitLevel has a pit 5 tiles deep, 80 pixels, between the start and the exit, which a jump crosses and nothing climbs out of.
func pitLevel(t *testing.T) *Level {
	return ascii(t,
		"................",
		"................",
		"................",
		".@............E.",
		"######...#######",
		"######...#######",
		"######...#######",
		"######...#######",
		"######...#######",
		"################")
}

func TestPitIsTrap(t *testing.T) {
	res := check(t, pitLevel(t), exact())
	if !reached(res, KindExit) {
		t.Fatalf("the exit across the pit is not reachable: %v", codes(res))
	}
	if len(res.Traps) != 1 || len(res.Softlocks) != 0 {
		t.Fatalf("traps %+v softlocks %+v, want the pit as one trap", res.Traps, res.Softlocks)
	}
	if r := res.Traps[0]; r.Min != (Tile{6, 8}) || r.Max != (Tile{8, 8}) {
		t.Errorf("trap %+v, want the pit floor from 6,8 to 8,8", r)
	}
	var d *diag.Diagnostic
	for i := range res.Diags {
		if res.Diags[i].Code == diag.CodeJumpTrap {
			d = &res.Diags[i]
		}
	}
	if d == nil || d.Severity != diag.Error || d.Field != "tiles[6,8]" {
		t.Errorf("trap diagnostic %+v", d)
	}
	// Without an exit the pit is still a trap, but only a warning.
	lv := pitLevel(t)
	lv.Objects = slices.DeleteFunc(lv.Objects, func(o Object) bool { return o.Type == "exit" })
	res = check(t, lv, exact())
	if len(res.Traps) != 1 || res.Diags[0].Severity != diag.Warning {
		t.Errorf("without an exit: traps %+v, diagnostics %+v", res.Traps, res.Diags)
	}
}

// TestSoftlock drops the player through a one-way floor into a closed chamber: the room above it, which leads only into the chamber, is a softlock and the chamber a trap.
func TestSoftlock(t *testing.T) {
	res := check(t, ascii(t,
		"..................",
		"..................",
		".@..............E.",
		"#######....#######",
		"#######....#######",
		"#######....#######",
		"#######....#######",
		"#######....#######",
		"#######====#######",
		"#######....#######",
		"#######....#######",
		"#######....#######",
		"#######....#######",
		"##################"), exact())
	if !reached(res, KindExit) {
		t.Fatalf("exit not reached: %v", codes(res))
	}
	if len(res.Traps) != 1 || len(res.Softlocks) != 1 {
		t.Fatalf("traps %+v softlocks %+v, want one of each", res.Traps, res.Softlocks)
	}
	if res.Traps[0].Min.Y != 12 || res.Softlocks[0].Min.Y != 7 {
		t.Errorf("trap %+v softlock %+v, want the chamber floor on row 12 and the platform on row 7", res.Traps[0], res.Softlocks[0])
	}
}

// TestOneWayPlatform holds that the player jumps up through a one-way platform onto it, and drops back through, but not through a solid one.
func TestOneWayPlatform(t *testing.T) {
	rows := func(floor string) []string {
		return []string{
			"########",
			"..E.....",
			floor,
			"........",
			"........",
			".@......",
			"########"}
	}
	res := check(t, ascii(t, rows("========")...), exact())
	if !reached(res, KindExit) {
		t.Errorf("the exit on the one-way platform is not reachable: %v", codes(res))
	}
	if len(res.Traps) != 0 {
		t.Errorf("dropping back through the platform should leave no trap: %+v", res.Traps)
	}
	if reached(check(t, ascii(t, rows("########")...), exact()), KindExit) {
		t.Error("the exit above a solid ceiling is reachable")
	}
}

// TestHazard holds that the player does not walk through spikes, and that a coin over them is only reached by jumping.
func TestHazard(t *testing.T) {
	res := check(t, ascii(t,
		"............",
		"............",
		"............",
		"......*.....",
		".@........E.",
		"####^^^^####"), exact())
	if !reached(res, KindExit) || !reached(res, KindPickup) {
		t.Errorf("targets %+v", res.Targets)
	}
	res = check(t, ascii(t,
		"............",
		"..........E.",
		".@..........",
		"####^^^^^^^^",
		"############"), exact())
	if reached(res, KindExit) {
		t.Error("the exit past 8 tiles of spikes is reachable")
	}
}

func TestDeterministic(t *testing.T) {
	cfg := platformer.DefaultConfig()
	cfg.AirJumps, cfg.DashSpeed, cfg.DashTime = 1, 240, 150*time.Millisecond
	var docs [][]byte
	for range 2 {
		res := check(t, pitLevel(t), cfg)
		t.Logf("%d steps, %d moves, %d ground and %d wall places", res.Steps, res.Moves, res.Ground, res.Wall)
		j, err := json.Marshal(struct {
			*Result
			D []diag.Diagnostic
		}{res, res.Diags})
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, Overlay(pitLevel(t), res, 4)); err != nil {
			t.Fatal(err)
		}
		docs = append(docs, append(j, b.Bytes()...))
	}
	if !bytes.Equal(docs[0], docs[1]) {
		t.Error("two runs differ")
	}
}

func TestOverlayGolden(t *testing.T) {
	lv := ascii(t,
		"................",
		"................",
		"..*.............",
		"####............",
		".@...........E..",
		"######...#######",
		"######...#######",
		"######=========.",
		"################")
	res := check(t, lv, exact())
	img := Overlay(lv, res, 4)
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 36 {
		t.Fatalf("overlay is %v", b)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "overlay.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.02})
}

func TestBudget(t *testing.T) {
	res, err := Check(pitLevel(t), Options{Config: exact(), Budget: 500})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Exhausted || res.Steps != 500 || !slices.Contains(codes(res), diag.CodeJumpBudget) {
		t.Fatalf("exhausted %v steps %d codes %v", res.Exhausted, res.Steps, codes(res))
	}
	for _, d := range res.Diags {
		if d.Severity == diag.Error {
			t.Errorf("an exhausted search reports %s as an error", d.Code)
		}
	}
}

func TestStartErrors(t *testing.T) {
	if _, err := Check(ascii(t, "....", "####"), Options{Config: exact()}); err == nil || !strings.Contains(err.Error(), "-start") {
		t.Errorf("no spawn: %v", err)
	}
	if _, err := Check(ascii(t, "....", "####"), Options{Config: exact(), Start: &Tile{9, 0}}); err == nil {
		t.Error("a start outside the level passes")
	}
	if _, err := Check(ascii(t, ".@..", "...."), Options{Config: exact()}); err == nil {
		t.Error("a level with no ground passes")
	}
	res, err := Check(ascii(t, "....", "####", "####"), Options{Config: exact(), Start: &Tile{1, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(res); !slices.Equal(got, []string{diag.CodeJumpStartInvalid}) {
		t.Errorf("start in a wall: %v", got)
	}
	res, err = Check(ascii(t, ".@..", "....", "#..#"), Options{Config: exact()})
	if err != nil {
		t.Fatal(err)
	}
	if got := codes(res); !slices.Equal(got, []string{diag.CodeJumpStartInvalid}) {
		t.Errorf("start over the void: %v", got)
	}
}

// TestTiledLevel reads a Tiled map whose tiles say what they are by property and class, with the spawn, exit and coin as objects.
func TestTiledLevel(t *testing.T) {
	lv, err := Load(filepath.Join("testdata", "level.tmx"), "", Selectors{})
	if err != nil {
		t.Fatal(err)
	}
	if lv.Width != 12 || lv.Height != 7 || lv.Count(Solid) != 22 || lv.Count(OneWay) != 3 || lv.Count(Hazard) != 2 {
		t.Fatalf("%dx%d level with %d solid, %d one-way and %d hazard tiles", lv.Width, lv.Height, lv.Count(Solid), lv.Count(OneWay), lv.Count(Hazard))
	}
	res := check(t, lv, exact())
	if len(res.Targets) != 2 || !reached(res, KindExit) || !reached(res, KindPickup) {
		t.Errorf("targets %+v, diagnostics %v", res.Targets, codes(res))
	}
	// -hazard names the one-way class instead: the platform turns deadly and the coin over it is out of reach.
	lv, err = Load(filepath.Join("testdata", "level.tmx"), "", Selectors{Hazard: []string{"ledge"}})
	if err != nil {
		t.Fatal(err)
	}
	if lv.Count(Hazard) != 3 || lv.Count(OneWay) != 0 {
		t.Fatalf("with -hazard ledge: %d hazard and %d one-way tiles", lv.Count(Hazard), lv.Count(OneWay))
	}
}

// TestKilnTilemapLevel reads the Tiled map and the LDtk project kiln tilemap lays out from an ASCII plan: the Tiled map's collision rectangles and the LDtk collision IntGrid are the solid tiles, and the decor points and entities the player, the stairs and the chest.
func TestKilnTilemapLevel(t *testing.T) {
	plan, err := tilemap.ASCIIPlan(strings.Join([]string{
		"##############",
		"#............#",
		"#..C.........#",
		"#####........#",
		"#............#",
		"#............#",
		"#............#",
		"#.@.......S..#",
		"######..######",
		"######..######",
		"######..######",
		"######..######",
		"######..######",
		"##############",
	}, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	tiles := tileset.Tiles(tileset.Blob)
	ts := &tilemap.Tileset{Layout: tileset.Blob, Shape: tilemap.Square, Name: "ground", TileWidth: 16, TileHeight: 16, FloorHeight: 16, Columns: 8, TileCount: len(tiles), Image: "sheet.png", ImageWidth: 128, ImageHeight: 16 * ((len(tiles) + 7) / 8)}
	for _, tl := range tiles {
		ts.Masks = append(ts.Masks, tl.Mask)
	}
	m, err := tilemap.Build(ts, plan, tilemap.Options{Layers: []string{tilemap.Ground, tilemap.Walls, tilemap.Decor}})
	if err != nil {
		t.Fatal(err)
	}
	tmx, err := m.TMX("", "sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	ldtk, err := m.LDtk("sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{"level.tmx": tmx, "level.ldtk": ldtk} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"level.tmx", "level.ldtk"} {
		t.Run(name, func(t *testing.T) { checkKilnTilemap(t, filepath.Join(dir, name)) })
	}
}

func checkKilnTilemap(t *testing.T, file string) {
	lv, err := Load(file, "", Selectors{})
	if err != nil {
		t.Fatal(err)
	}
	if lv.Width != 14 || lv.Height != 14 || lv.At(0, 0) != Solid || lv.At(3, 3) != Solid || lv.At(1, 1) != Empty || lv.At(6, 12) != Empty || lv.Count(Solid) != 106 {
		t.Fatalf("cells read wrong: %v", lv.Cells)
	}
	res := check(t, lv, exact())
	if res.Start != (Tile{2, 7}) {
		t.Errorf("start %v, want the @ at 2,7", res.Start)
	}
	// The chest's shelf is 5 tiles up, above the exact controller's jump, and the pit 5 tiles deep.
	if len(res.Targets) != 2 || res.Targets[0].Name != "stairs" || !res.Targets[0].Reached || res.Targets[1].Name != "chest" || res.Targets[1].Reached {
		t.Errorf("targets %+v", res.Targets)
	}
	if len(res.Traps) != 1 || res.Traps[0].Min != (Tile{6, 12}) {
		t.Errorf("traps %+v, want the pit floor", res.Traps)
	}
}

// TestDropInput drops the player through a one-way floor onto the exit below it with the controller's own drop input, platformer.Config.DropThrough since NSGo Game 4149: down with a jump press by default, down alone with DropDown, and never with DropNone.
func TestDropInput(t *testing.T) {
	lv := func() *Level {
		return ascii(t,
			"#........#",
			"#.@......#",
			"#========#",
			"#........#",
			"#..E.....#",
			"##########")
	}
	for drop, want := range map[platformer.DropInput]bool{platformer.DropDownJump: true, platformer.DropDown: true, platformer.DropNone: false} {
		cfg := exact()
		cfg.DropThrough = drop
		if got := reached(check(t, lv(), cfg), KindExit); got != want {
			t.Errorf("drop_through %q: exit reached %v, want %v", drop, got, want)
		}
	}
}

// TestDashDirections holds that a dash up at the top of a jump reaches a ledge 98 pixels above the player's head, beyond the 72.5-pixel jump and a horizontal dash, once platformer.Config.DashDirections (NSGo Game 4149) lets the controller dash up.
func TestDashDirections(t *testing.T) {
	lv := func() *Level {
		return ascii(t,
			"#####",
			"#.E.#",
			"#...#",
			"#...#",
			"#...#",
			"#...#",
			"#...#",
			"#...#",
			"#.@.#",
			"#####")
	}
	for dirs, want := range map[platformer.DashDirections]bool{platformer.DashHorizontal: false, platformer.DashFour: true, platformer.DashEight: true} {
		cfg := exact()
		cfg.DashSpeed, cfg.DashTime, cfg.DashDirections = 300, 150*time.Millisecond, dirs
		if got := reached(check(t, lv(), cfg), KindExit); got != want {
			t.Errorf("dash_directions %q: exit reached %v, want %v", dirs, got, want)
		}
	}
}
