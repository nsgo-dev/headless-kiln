package tilemap

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// ldtkRulesPlans are every 3x3 plan, each cell open or solid, so every cell's neighbourhood runs off the edge but the middle one's, and random plans from 1x1 to 12x9.
func ldtkRulesPlans() []*Plan {
	var out []*Plan
	for n := range 512 {
		p := &Plan{Width: 3, Height: 3, Open: make([]bool, 9)}
		for i := range p.Open {
			p.Open[i] = n&(1<<i) != 0
		}
		out = append(out, p)
	}
	rng := rand.New(rand.NewPCG(7, 8))
	for range 200 {
		out = append(out, randomPlan(rng, 1+rng.IntN(12), 1+rng.IntN(9)))
	}
	return out
}

// ldtkCSV is the collision IntGrid LDtk writes for m.
func ldtkCSV(m *Map) []int {
	csv := make([]int, len(m.Solid))
	for i, s := range m.Solid {
		if s {
			csv[i] = ldtkWallValue
		}
	}
	return csv
}

// TestLDtkRulesMatchBuild evaluates the rules of both tile layers on the IntGrid of every plan of ldtkRulesPlans, as LDtk applies them, and checks each cell against the tile Build picks for it: with a tileset drawing every neighbourhood once the rule offers exactly Build's tile, with one drawing some twice it offers Build's among the tiles of its neighbourhood, and with one drawing only some neighbourhoods no rule tiles the cells Build leaves empty.
func TestLDtkRulesMatchBuild(t *testing.T) {
	for _, l := range []tileset.Layout{tileset.Blob, tileset.WangEdge} {
		full := fullTileset(l)
		twice := fullTileset(l)
		twice.Masks = append(twice.Masks, twice.Masks...)
		twice.TileCount *= 2
		partial := fullTileset(l)
		for id := range partial.Masks {
			if id%3 == 1 {
				partial.Masks[id] = -1
			}
		}
		for _, tc := range []struct {
			name string
			ts   *Tileset
		}{{"full", full}, {"twice", twice}, {"partial", partial}} {
			uid := 0
			next := func() int { uid++; return uid }
			rules := map[string][]ldtkRuleGroup{Ground: {ldtkRules(tc.ts, Ground, next)}, Walls: {ldtkRules(tc.ts, Walls, next)}}
			if n := len(rules[Ground][0].Rules); tc.name == "full" && n != len(full.Masks) {
				t.Fatalf("%s %s: %d rules for %d neighbourhoods", l, tc.name, n, len(full.Masks))
			}
			empty := 0
			for pi, p := range ldtkRulesPlans() {
				m := build(t, tc.ts, p, Options{Layers: []string{Ground, Walls}, Seed: int64(pi)})
				csv := ldtkCSV(m)
				has := map[int]bool{}
				for _, v := range csv {
					has[v] = true
				}
				for _, tl := range m.Layers {
					for i, c := range tl.Cells {
						r := ldtkMatch(rules[tl.Name], csv, m.Width, has, i%m.Width, i/m.Width)
						switch {
						case r == nil:
							if !c.Empty() {
								t.Fatalf("%s %s plan %d %v: no rule tiles %s cell %d, Build placed tile %d", l, tc.name, pi, p.Open, tl.Name, i, c.Tile)
							}
							empty++
						case c.Empty():
							t.Fatalf("%s %s plan %d %v: rule %d tiles %s cell %d, Build left it empty", l, tc.name, pi, p.Open, r.UID, tl.Name, i)
						case tc.name == "full" && !slices.EqualFunc(r.TileRectsIDs, [][]int{{c.Tile}}, slices.Equal):
							t.Fatalf("%s plan %d %v: rule %d offers %v for %s cell %d, Build placed tile %d", l, pi, p.Open, r.UID, r.TileRectsIDs, tl.Name, i, c.Tile)
						case !slices.ContainsFunc(r.TileRectsIDs, func(id []int) bool { return id[0] == c.Tile }):
							t.Fatalf("%s %s plan %d %v: rule %d offers %v for %s cell %d, Build placed tile %d", l, tc.name, pi, p.Open, r.UID, r.TileRectsIDs, tl.Name, i, c.Tile)
						}
					}
				}
			}
			if tc.name == "partial" && empty == 0 {
				t.Errorf("%s partial: every cell has a tile", l)
			}
		}
	}
}

// ldtkRulesCase is the ASCII map with ground and walls laid out with a tileset of layout l.
func ldtkRulesCase(t *testing.T, l tileset.Layout) *Map {
	t.Helper()
	p, err := ASCIIPlan(asciiMap)
	if err != nil {
		t.Fatal(err)
	}
	return build(t, fullTileset(l), p, Options{Layers: []string{Ground, Walls, Decor}, Seed: 3})
}

// TestLDtkAutoRulesMatchTMX writes the map with auto-layer rules: NSGo Game's LDtk loader draws the tiles the project bakes as its Tiled loader draws the TMX of the same map, and makes the same cells solid.
func TestLDtkAutoRulesMatchTMX(t *testing.T) {
	for _, l := range []tileset.Layout{tileset.Blob, tileset.WangEdge} {
		m := ldtkRulesCase(t, l)
		data, err := m.LDtkAutoRules("sheet.png")
		if err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		x, err := m.TMX("", "sheet.png")
		if err != nil {
			t.Fatal(err)
		}
		gx, err := gametilemap.LoadTiled(x, gametilemap.TilesetLoader{})
		if err != nil {
			t.Fatal(err)
		}
		gl, err := gametilemap.LoadLDtk(data, "", nil)
		if err != nil {
			t.Fatalf("%s: NSGo Game cannot load the project: %v", l, err)
		}
		var names []string
		for _, ly := range gl.Layers {
			names = append(names, ly.Name)
		}
		if !slices.Equal(names, []string{Ground, Walls}) {
			t.Fatalf("%s: NSGo Game draws layers %v, want ground under walls", l, names)
		}
		for _, tl := range m.Layers {
			ll, lx := gl.Layer(tl.Name), gx.Layer(tl.Name)
			if ll.Width != m.Width || ll.Height != m.Height || !slices.Equal(ll.Data, lx.Data) {
				t.Fatalf("%s: NSGo Game reads layer %s as %dx%d %v from the project and %v from the TMX", l, tl.Name, ll.Width, ll.Height, ll.Data, lx.Data)
			}
		}
		for i, s := range m.Solid {
			if got := gl.FlagsAt(i%m.Width, i/m.Width); (got == gametilemap.TileSolid) != s || !s && got != 0 {
				t.Fatalf("%s: cell %d has flags %v in the project, solid %v", l, i, got, s)
			}
		}
	}
}

// ldtkRuleKeys and ldtkGroupKeys are the fields LDtk 1.5.3's JSON schema requires of an auto-layer rule and a rule group (https://ldtk.io/files/JSON_SCHEMA.json), and outOfBoundsValue, which LDtk writes, null or not.
var (
	ldtkRuleKeys  = []string{"active", "alpha", "breakOnMatch", "chance", "checker", "flipX", "flipY", "invalidated", "outOfBoundsValue", "pattern", "perlinActive", "perlinOctaves", "perlinScale", "perlinSeed", "pivotX", "pivotY", "size", "tileMode", "tileRandomXMax", "tileRandomXMin", "tileRandomYMax", "tileRandomYMin", "tileRectsIds", "tileXOffset", "tileYOffset", "uid", "xModulo", "xOffset", "yModulo", "yOffset"}
	ldtkGroupKeys = []string{"active", "biomeRequirementMode", "color", "icon", "isOptional", "name", "requiredBiomeValues", "rules", "uid", "usesWizard"}
)

// TestLDtkAutoRulesShape checks the project's auto-layers against LDtk's schema: each tile layer an AutoLayer of the tileset reading the collision IntGrid, with one rule group of 3x3 rules holding every field LDtk requires; its tiles keyed by their rule and cell as LDtk keys them on loading; every UID distinct and below nextUid; and the same bytes from two writes.
func TestLDtkAutoRulesShape(t *testing.T) {
	m := ldtkRulesCase(t, tileset.Blob)
	data, err := m.LDtkAutoRules("sheet.png")
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := m.LDtkAutoRules("sheet.png"); !bytes.Equal(data, again) {
		t.Fatal("two writes differ")
	}
	var raw struct {
		NextUID int `json:"nextUid"`
		Defs    struct {
			Layers []struct {
				Type           string                       `json:"__type"`
				Identifier     string                       `json:"identifier"`
				UID            int                          `json:"uid"`
				TilesetDefUID  *int                         `json:"tilesetDefUid"`
				AutoSourceUID  *int                         `json:"autoSourceLayerDefUid"`
				AutoRuleGroups []map[string]json.RawMessage `json:"autoRuleGroups"`
			} `json:"layers"`
		} `json:"defs"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	var doc ldtkProject
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	uids := map[int]bool{doc.Defs.Tilesets[0].UID: true, doc.Levels[0].UID: true}
	colUID := -1
	for _, d := range raw.Defs.Layers {
		uids[d.UID] = true
		if d.Identifier == LDtkCollision {
			colUID = d.UID
		}
	}
	rules := map[int][]int{}
	for _, d := range raw.Defs.Layers {
		if d.Identifier != Ground && d.Identifier != Walls {
			if len(d.AutoRuleGroups) != 0 {
				t.Errorf("layer %s has rules", d.Identifier)
			}
			continue
		}
		if d.Type != "AutoLayer" || d.TilesetDefUID == nil || *d.TilesetDefUID != doc.Defs.Tilesets[0].UID || d.AutoSourceUID == nil || *d.AutoSourceUID != colUID || len(d.AutoRuleGroups) != 1 {
			t.Fatalf("layer %s: %s of tileset %v reading layer %v with %d rule groups", d.Identifier, d.Type, d.TilesetDefUID, d.AutoSourceUID, len(d.AutoRuleGroups))
		}
		g := d.AutoRuleGroups[0]
		for _, k := range ldtkGroupKeys {
			if _, ok := g[k]; !ok {
				t.Errorf("layer %s: rule group has no %s", d.Identifier, k)
			}
		}
		var rs []map[string]json.RawMessage
		if err := json.Unmarshal(g["rules"], &rs); err != nil || len(rs) != len(tileset.Tiles(tileset.Blob)) {
			t.Fatalf("layer %s: %d rules (%v)", d.Identifier, len(rs), err)
		}
		for _, r := range rs {
			for _, k := range ldtkRuleKeys {
				if _, ok := r[k]; !ok {
					t.Errorf("layer %s: a rule has no %s", d.Identifier, k)
				}
			}
			var rule ldtkAutoRule
			if err := json.Unmarshal(mustJSON(t, r), &rule); err != nil {
				t.Fatal(err)
			}
			if rule.Size != 3 || len(rule.Pattern) != 9 || rule.Pattern[4] == 0 || rule.OutOfBoundsValue == nil || rule.TileMode != "Single" || rule.Checker != "None" || len(rule.TileRectsIDs) != 1 || len(rule.TileRectsIDs[0]) != 1 {
				t.Fatalf("layer %s: rule %+v", d.Identifier, rule)
			}
			rules[rule.UID] = rule.TileRectsIDs[0]
		}
		var gu struct {
			UID int `json:"uid"`
		}
		if err := json.Unmarshal(mustJSON(t, g), &gu); err != nil {
			t.Fatal(err)
		}
		uids[gu.UID] = true
	}
	for u := range rules {
		if uids[u] {
			t.Fatalf("uid %d repeats", u)
		}
		uids[u] = true
	}
	for u := range uids {
		if u >= raw.NextUID {
			t.Fatalf("uid %d is not below nextUid %d", u, raw.NextUID)
		}
	}
	tiles := 0
	for _, li := range doc.Levels[0].LayerInstances {
		if li.Identifier != Ground && li.Identifier != Walls {
			continue
		}
		if li.Type != "AutoLayer" || li.TilesetRelPath == nil || *li.TilesetRelPath != "sheet.png" || len(li.GridTiles) != 0 || len(li.IntGridCSV) != 0 {
			t.Fatalf("layer %s: %s of %v with %d grid tiles", li.Identifier, li.Type, li.TilesetRelPath, len(li.GridTiles))
		}
		cells := m.Layers[slices.IndexFunc(m.Layers, func(l TileLayer) bool { return l.Name == li.Identifier })].Cells
		seen := map[int]bool{}
		for _, at := range li.AutoLayerTiles {
			if len(at.D) != 2 || seen[at.D[1]] || at.D[1] < 0 || at.D[1] >= len(cells) {
				t.Fatalf("layer %s: tile %+v", li.Identifier, at)
			}
			i := at.D[1]
			seen[i] = true
			col, row := m.Tileset.Coords(at.T)
			if at.T != cells[i].Tile || rules[at.D[0]][0] != at.T || at.Px != [2]int{i % li.CWid * 16, i / li.CWid * 16} || at.Src != [2]int{col * 16, row * 16} || at.F != 0 || at.A != 1 {
				t.Fatalf("layer %s: tile %+v of cell %d, which holds %d", li.Identifier, at, i, cells[i].Tile)
			}
		}
		for i, c := range cells {
			if seen[i] == c.Empty() {
				t.Fatalf("layer %s: cell %d holds %d, baked %v", li.Identifier, i, c.Tile, seen[i])
			}
		}
		tiles += len(li.AutoLayerTiles)
	}
	if tiles == 0 {
		t.Fatal("no tiles baked")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestLDtkAutoRulesRefuses checks the maps rules cannot tile: one of a wang-corner tileset, whose terrain is at its tiles' corners, and one with a flipped tile.
func TestLDtkAutoRulesRefuses(t *testing.T) {
	if _, err := ldtkRulesCase(t, tileset.WangCorner).LDtkAutoRules("sheet.png"); err == nil || !strings.Contains(err.Error(), "wang-corner") {
		t.Errorf("wang-corner: %v", err)
	}
	m := ldtkRulesCase(t, tileset.Blob)
	m.Layers[0].Cells[slices.IndexFunc(m.Layers[0].Cells, func(c Cell) bool { return !c.Empty() })].FlipH = true
	if _, err := m.LDtkAutoRules("sheet.png"); err == nil || !strings.Contains(err.Error(), "flips") {
		t.Errorf("a flipped tile: %v", err)
	}
	if _, err := m.LDtk("sheet.png"); err != nil {
		t.Errorf("without rules, a flipped tile: %v", err)
	}
}
