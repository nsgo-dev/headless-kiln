package spawnwaves

import (
	"bytes"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/spawn"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d"
)

// tdMap is testdata/td.tmx: a road from the north gate and one from the west entrance, each turning along its corridor to the base.
var tdMap = filepath.Join("testdata", "td.tmx")

// ascii builds a map of 16-pixel tiles from rows: # blocked, S an entrance object, G the goal object; anything else is walkable.
func ascii(rows ...string) *Map {
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	m := NewMap(w, len(rows), 16, 16)
	for y, r := range rows {
		for x := range len(r) {
			mid := func(typ string) {
				m.Objects = append(m.Objects, Object{Type: typ, X: (float64(x) + 0.5) * 16, Y: (float64(y) + 0.5) * 16})
			}
			switch r[x] {
			case '#':
				m.Walk[y*w+x] = false
			case 'S':
				mid("spawn")
			case 'G':
				mid("goal")
			}
		}
	}
	return m
}

func loadTD(t *testing.T) *Map {
	t.Helper()
	m, err := Load(tdMap, "", Selectors{})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func options(preset string) Options {
	p, _ := DefaultPreset(preset)
	es, _ := ParseEnemies(DefaultEnemies)
	return Options{Preset: p, Enemies: es, Seed: 1, SimSeconds: DefaultSimSeconds, Speed: DefaultSpeed, Lifetime: DefaultLifetime}
}

func generate(t *testing.T, m *Map, opt Options) *Result {
	t.Helper()
	res, err := Generate(m, opt)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Severity+" "+d.Code+" "+d.Field)
	}
	return out
}

// TestLoadRoad reads the road layer as the walkable tiles, the gate and entrance objects as entrances and the base as the goal, each at its tile's middle where NSGo Game's tilemap draws it, and lays each path along its corridor's corners.
func TestLoadRoad(t *testing.T) {
	m := loadTD(t)
	walk := 0
	for _, w := range m.Walk {
		if w {
			walk++
		}
	}
	if m.Width != 16 || m.Height != 9 || walk != 31 {
		t.Fatalf("map %dx%d with %d walkable tiles, want 16x9 with 31", m.Width, m.Height, walk)
	}
	lay, ds := Plan(m, LayoutOptions{Paths: true})
	if len(ds) != 0 {
		t.Fatalf("diagnostics %v", codes(ds))
	}
	if lay.Goal == nil || lay.Goal.Name != "base" || lay.Goal.Tile != (Tile{X: 14, Y: 6}) || lay.Goal.Source != GoalObject {
		t.Fatalf("goal %+v", lay.Goal)
	}
	src, err := tilemap3d.Load(tdMap, "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Tile{"north": {X: 6, Y: 0}, "west": {X: 0, Y: 4}}
	if len(lay.Entrances) != 2 {
		t.Fatalf("entrances %+v", lay.Entrances)
	}
	for _, e := range lay.Entrances {
		if e.Tile != want[e.Name] || e.Source != SourceObject || !e.Reachable {
			t.Errorf("entrance %+v, want tile %v", e, want[e.Name])
		}
		p := src.Map.TileToWorld(e.Tile.X, e.Tile.Y)
		if e.Position != [2]float64{float64(p.X), float64(p.Y)} {
			t.Errorf("entrance %s at %v, NSGo Game draws its tile at %v", e.Name, e.Position, p)
		}
	}
	c := func(x, y int) [2]float64 { return [2]float64{(float64(x) + 0.5) * 16, (float64(y) + 0.5) * 16} }
	paths := map[string][][2]float64{
		"north": {c(6, 0), c(6, 2), c(10, 2), c(10, 4), c(14, 4), c(14, 6)},
		"west":  {c(0, 4), c(4, 4), c(4, 6), c(14, 6)},
	}
	for _, e := range lay.Entrances {
		if !slices.Equal(e.Path, paths[e.Name]) {
			t.Errorf("%s path %v, want %v", e.Name, e.Path, paths[e.Name])
		}
	}
	if l := lay.Entrances[0].PathLength; l != 14*16 {
		t.Errorf("north path is %g pixels, want 224", l)
	}
}

// TestBorderEntrances names each run of walkable border tiles from the top left, skipping the goal's.
func TestBorderEntrances(t *testing.T) {
	m := ascii(
		"###..###",
		"#......#",
		".......G",
		"#......#",
		"####.###")
	lay, ds := Plan(m, LayoutOptions{Paths: true})
	if len(ds) != 0 {
		t.Fatalf("diagnostics %v", codes(ds))
	}
	var got []string
	for _, e := range lay.Entrances {
		got = append(got, e.Name+"@"+e.Tile.String())
	}
	want := []string{"edge-n-1@3,0", "edge-s-1@4,4", "edge-w-1@0,2"}
	if !slices.Equal(got, want) {
		t.Errorf("entrances %v, want %v", got, want)
	}
	// Without a goal, td's paths lead to the walkable tile nearest the middle.
	lay, ds = Plan(ascii(
		"###.###",
		"#.....#",
		"#.....#",
		"###.###"), LayoutOptions{Paths: true})
	if lay.Goal == nil || lay.Goal.Source != GoalCenter || !slices.Equal(codes(ds), []string{"warning spawn-no-goal tiles[3,1]"}) {
		t.Errorf("goal %+v, diagnostics %v", lay.Goal, codes(ds))
	}
}

// TestUnreachableGoal reports an entrance walled off from the goal and writes no schedule.
func TestUnreachableGoal(t *testing.T) {
	m := ascii(
		"S..#...",
		"...#..G",
		"S......")
	m.Walk[2*7+3] = false
	res := generate(t, m, options(PresetTD))
	if res.Doc != nil {
		t.Error("a schedule was written")
	}
	want := []string{"error spawn-unreachable-goal points.spawn-1", "error spawn-unreachable-goal points.spawn-2"}
	if got := codes(res.Diags); !slices.Equal(got, want) {
		t.Errorf("diagnostics %v, want %v", got, want)
	}
	m.Walk[2*7+3] = true
	if res := generate(t, m, options(PresetTD)); res.Doc == nil || slices.ContainsFunc(res.Diags, func(d diag.Diagnostic) bool { return d.Severity == diag.Error }) {
		t.Errorf("an open road: %v", codes(res.Diags))
	}
}

// TestNoEntrance reports a closed room for an arena, while a survivors horde comes in from beyond the screen anyway.
func TestNoEntrance(t *testing.T) {
	room := []string{"#####", "#...#", "#...#", "#####"}
	res := generate(t, ascii(room...), options(PresetArena))
	if res.Doc != nil || !slices.Equal(codes(res.Diags), []string{"error spawn-no-entrance "}) {
		t.Errorf("arena: %v", codes(res.Diags))
	}
	res = generate(t, ascii(room...), options(PresetSurvivors))
	if res.Doc == nil || len(res.Diags) != 0 {
		t.Fatalf("survivors: %v", codes(res.Diags))
	}
	view := spawn.Rect{Max: spawn.Vec2{X: 80, Y: 64}}
	for _, mk := range res.Sim.Markers {
		if view.Contains(spawn.Vec2{X: mk.Position[0], Y: mk.Position[1]}) {
			t.Fatalf("a spawn at %v lies inside the view", mk.Position)
		}
	}
}

// TestPresetsValidateAndRoundTrip writes every preset's schedule for the road map, which NSGo Game's Validate accepts and Parse reads back unchanged.
func TestPresetsValidateAndRoundTrip(t *testing.T) {
	m := loadTD(t)
	for _, preset := range Presets {
		res := generate(t, m, options(preset))
		if res.Doc == nil {
			t.Fatalf("%s: no schedule: %v", preset, codes(res.Diags))
		}
		if err := spawn.Validate(res.Doc); err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
		data, err := res.Doc.Encode()
		if err != nil {
			t.Fatal(err)
		}
		back, err := spawn.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v\n%s", preset, err, data)
		}
		if !reflect.DeepEqual(back, res.Doc) {
			t.Errorf("%s: the schedule changed through Parse:\n%s", preset, data)
		}
		if len(res.Doc.Points) != 2 || len(res.Doc.Waves) != res.Preset.Waves || len(res.Doc.Curves) == 0 {
			t.Errorf("%s: %d points, %d waves, %d curves", preset, len(res.Doc.Points), len(res.Doc.Waves), len(res.Doc.Curves))
		}
		// Every entrance sees enemies, and only td walks paths.
		for _, e := range res.Entrances {
			if res.Sim.Used[e.Name] == 0 {
				t.Errorf("%s: entrance %s unused", preset, e.Name)
			}
		}
		if (len(res.Doc.Paths) == 2) != (preset == PresetTD) {
			t.Errorf("%s: %d paths", preset, len(res.Doc.Paths))
		}
		for _, d := range res.Diags {
			t.Errorf("%s: %s", preset, d.Message)
		}
	}
}

// TestTDSchedule pins td's shape: allDead waves with build breaks and gold rewards whose groups walk both paths, counts ramping up, the heavier enemies unlocked later, and an endless curve that begins after the waves clear and takes turns at both entrances.
func TestTDSchedule(t *testing.T) {
	opt := options(PresetTD)
	opt.SimSeconds = 600
	res := generate(t, loadTD(t), opt)
	doc := res.Doc
	if doc.MaxLive != 60 || doc.Waves[0].At != 4 || doc.Waves[1].At != 8 || doc.Waves[0].Clear != spawn.ClearAllDead || doc.Waves[9].Reward != "gold:65" {
		t.Fatalf("waves %+v", doc.Waves[:2])
	}
	total := func(w spawn.Wave) int {
		n := 0
		for _, g := range w.Groups {
			n += g.Count
		}
		return n
	}
	if total(doc.Waves[0]) != 8 || total(doc.Waves[9]) != 60 {
		t.Errorf("wave sizes %d and %d, want 8 and 60", total(doc.Waves[0]), total(doc.Waves[9]))
	}
	for _, g := range doc.Waves[0].Groups {
		if g.Enemy != "grunt" || g.SpawnAt.Kind != spawn.ShapePath {
			t.Errorf("first wave group %+v", g)
		}
	}
	if len(doc.Curves) != 1 || len(doc.Curves[0].SpawnAt.Names) != 2 || doc.Curves[0].SpawnAt.Pick != spawn.PickCycle || doc.Curves[0].Keyframes[0].At != res.EndlessAt || res.EndlessAt <= 0 {
		t.Errorf("curves %+v, endless at %g", doc.Curves, res.EndlessAt)
	}
	cleared := 0.0
	for _, ws := range res.Sim.Waves {
		if ws.Cleared == nil || ws.Spawns != ws.Planned {
			t.Fatalf("wave %+v", ws)
		}
		cleared = max(cleared, *ws.Cleared)
	}
	if res.EndlessAt != math.Ceil(cleared)+8 {
		t.Errorf("endless at %g, waves cleared at %g", res.EndlessAt, cleared)
	}
	sum := 0
	for _, n := range res.Sim.PerSecond {
		sum += n
	}
	if sum != res.Sim.Spawns || len(res.Sim.PerSecond) != 600 || res.Sim.PeakLive > doc.MaxLive {
		t.Errorf("%d spawns over %d seconds, %d counted; peak %d", res.Sim.Spawns, len(res.Sim.PerSecond), sum, res.Sim.PeakLive)
	}
}

// TestOverMaxLive warns when the waves want more enemies alive at once than maxLive lets out.
func TestOverMaxLive(t *testing.T) {
	opt := options(PresetTD)
	opt.Preset.MaxLive = 3
	res := generate(t, loadTD(t), opt)
	if !slices.Equal(codes(res.Diags), []string{"warning spawn-over-maxlive maxLive"}) || res.WaveDemand <= 3 || res.Sim.PeakLive != 3 {
		t.Errorf("diagnostics %v, demand %d, peak %d", codes(res.Diags), res.WaveDemand, res.Sim.PeakLive)
	}
}

// TestUnusedEntrance warns about an entrance no enemy came out of in the run.
func TestUnusedEntrance(t *testing.T) {
	opt := options(PresetArena)
	opt.Preset.Waves, opt.Preset.Count, opt.SimSeconds = 1, 1, 5
	res := generate(t, loadTD(t), opt)
	if got := codes(res.Diags); !slices.Equal(got, []string{"warning spawn-unused-entrance points.west"}) {
		t.Errorf("diagnostics %v", got)
	}
}

// TestDeterministic writes the same bytes and runs the same spawns for one seed, and other picks for another.
func TestDeterministic(t *testing.T) {
	m := loadTD(t)
	for _, preset := range Presets {
		a, b := generate(t, m, options(preset)), generate(t, m, options(preset))
		da, _ := a.Doc.Encode()
		db, _ := b.Doc.Encode()
		if !bytes.Equal(da, db) || !reflect.DeepEqual(a.Sim, b.Sim) {
			t.Errorf("%s: two runs differ", preset)
		}
		opt := options(preset)
		opt.Seed = 9
		dc, _ := generate(t, m, opt).Doc.Encode()
		if preset != PresetSurvivors && bytes.Equal(da, dc) {
			t.Errorf("%s: seed 9 wrote seed 1's schedule", preset)
		}
	}
}

// TestParseEnemies reads names with optional weights.
func TestParseEnemies(t *testing.T) {
	es, err := ParseEnemies(" bat, slime=2.5 ,golem=1")
	if err != nil || !slices.Equal(es, []Enemy{{"bat", 1}, {"slime", 2.5}, {"golem", 1}}) {
		t.Errorf("%v %v", es, err)
	}
	for _, bad := range []string{"", "bat,bat", "bat=0", "=2", "bat=x"} {
		if _, err := ParseEnemies(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestPreviewGolden(t *testing.T) {
	m := loadTD(t)
	res := generate(t, m, options(PresetTD))
	img := Preview(m, res.Layout, res.Sim, 4)
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 36 {
		t.Fatalf("preview is %v", b)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "preview.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.02})
}
