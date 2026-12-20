package fantasymap

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"
)

func generate(t *testing.T, o Options) *Map {
	t.Helper()
	m, err := Generate(o)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func smallOptions(seed uint64) Options {
	return Options{Seed: seed, Width: 480, Height: 320, Sea: DefaultSea, Kingdoms: 5, Towns: 18}
}

// TestRiversFlowDownhillToWater holds every river to strictly falling heights from its source, ending in the sea, a lake, or the river it joins, on a cell that river runs through.
func TestRiversFlowDownhillToWater(t *testing.T) {
	for _, seed := range []uint64{1, 2, 9} {
		m := generate(t, smallOptions(seed))
		if len(m.Rivers) < 3 {
			t.Fatalf("seed %d: only %d rivers", seed, len(m.Rivers))
		}
		for _, r := range m.Rivers {
			for i := 1; i < len(r.Cells); i++ {
				a, b := r.Cells[i-1], r.Cells[i]
				if m.Heights[b] >= m.Heights[a] {
					t.Fatalf("seed %d river %d climbs from cell %d (%.9f) to %d (%.9f)", seed, r.ID, a, m.Heights[a], b, m.Heights[b])
				}
				if m.cellDist(a, b) > math.Sqrt2+1e-9 {
					t.Fatalf("seed %d river %d jumps from cell %d to %d", seed, r.ID, a, b)
				}
			}
			end := r.Cells[len(r.Cells)-1]
			switch r.Mouth {
			case "sea", "lake":
				if !m.Water[end] || m.Ocean[end] != (r.Mouth == "sea") {
					t.Fatalf("seed %d river %d ends in %s on cell %d, water %v ocean %v", seed, r.ID, r.Mouth, end, m.Water[end], m.Ocean[end])
				}
			case "river":
				if r.Joins < 0 || r.Joins >= r.ID || !contains(m.Rivers[r.Joins].Cells, end) {
					t.Fatalf("seed %d river %d joins river %d at cell %d it does not run through", seed, r.ID, r.Joins, end)
				}
			default:
				t.Fatalf("seed %d river %d ends at %q; a generated map's rivers reach water", seed, r.ID, r.Mouth)
			}
			for _, c := range r.Cells[:len(r.Cells)-1] {
				if m.Water[c] {
					t.Fatalf("seed %d river %d crosses water at cell %d", seed, r.ID, c)
				}
			}
		}
	}
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// TestEveryLandCellDrains holds the depression fill: every land cell drains strictly downhill to water or the map's edge.
func TestEveryLandCellDrains(t *testing.T) {
	m := generate(t, smallOptions(4))
	for c := range m.Heights {
		if m.Water[c] {
			continue
		}
		steps := 0
		for cur := c; !m.Water[cur]; steps++ {
			d := int(m.Down[cur])
			if d < 0 {
				x, y := cur%m.GridW, cur/m.GridW
				if x != 0 && y != 0 && x != m.GridW-1 && y != m.GridH-1 {
					t.Fatalf("cell %d stops at inland cell %d", c, cur)
				}
				break
			}
			if m.Heights[d] >= m.Heights[cur] || steps > len(m.Heights) {
				t.Fatalf("cell %d does not drain downhill at %d", c, cur)
			}
			cur = d
		}
	}
}

// TestSettlementsOnLandAndApart places every settlement on land, in its kingdom, at least MinSpacing from every other, with one capital per kingdom.
func TestSettlementsOnLandAndApart(t *testing.T) {
	m := generate(t, smallOptions(3))
	if len(m.Kingdoms) != 5 || len(m.Settlements) != 5+18 {
		t.Fatalf("got %d kingdoms and %d settlements, want 5 and 23", len(m.Kingdoms), len(m.Settlements))
	}
	if m.MinSpacing < 8 {
		t.Fatalf("settlements only %.1f px apart", m.MinSpacing)
	}
	names := map[string]bool{}
	for i, s := range m.Settlements {
		x, y := m.Pos(s.Cell)
		if m.Water[s.Cell] || m.heightAt(x, y) <= m.SeaLevel {
			t.Fatalf("settlement %s stands in water", s.Name)
		}
		if int(m.Region[s.Cell]) != s.Kingdom {
			t.Fatalf("settlement %s is in kingdom %d, its cell in %d", s.Name, s.Kingdom, m.Region[s.Cell])
		}
		if names[s.Name] {
			t.Fatalf("two settlements are named %s", s.Name)
		}
		names[s.Name] = true
		if (i < len(m.Kingdoms)) != (s.Kind == "capital") {
			t.Fatalf("settlement %d is a %s", i, s.Kind)
		}
		for _, o := range m.Settlements[i+1:] {
			if d := m.pixelDist(s.Cell, o.Cell); d < m.MinSpacing-1e-9 {
				t.Fatalf("%s and %s are %.1f px apart, under %.1f", s.Name, o.Name, d, m.MinSpacing)
			}
		}
	}
	for k, kd := range m.Kingdoms {
		if m.Settlements[kd.Capital].Kingdom != k || m.Settlements[kd.Capital].Kind != "capital" {
			t.Fatalf("kingdom %s's capital is %+v", kd.Name, m.Settlements[kd.Capital])
		}
	}
}

// TestEveryLandCellHasKingdom holds the regions: every land cell and land pixel of the region layer belongs to a kingdom, water to none.
func TestEveryLandCellHasKingdom(t *testing.T) {
	m := generate(t, smallOptions(5))
	held := make([]int, len(m.Kingdoms))
	for i, r := range m.Region {
		switch {
		case m.Water[i] && r != -1:
			t.Fatalf("water cell %d is in kingdom %d", i, r)
		case !m.Water[i] && (r < 0 || int(r) >= len(m.Kingdoms)):
			t.Fatalf("land cell %d has kingdom %d", i, r)
		case r >= 0:
			held[r]++
		}
	}
	for k, n := range held {
		if n == 0 || n != m.Kingdoms[k].Cells {
			t.Fatalf("kingdom %d holds %d cells, counted %d", k, n, m.Kingdoms[k].Cells)
		}
	}
	l := m.Layers(Draw(m, StyleParchment))
	for i, v := range l.Land.Pix {
		reg := int(l.Region.Pix[2*i])<<8 | int(l.Region.Pix[2*i+1])
		if (v >= 128) != (reg > 0) || reg > len(m.Kingdoms) {
			t.Fatalf("pixel %d: land %d, region %d", i, v, reg)
		}
	}
}

// TestLabelsDoNotOverlap draws a crowded map in every style and holds the placed labels apart from each other and inside the frame, with most settlements named.
func TestLabelsDoNotOverlap(t *testing.T) {
	o := smallOptions(6)
	o.Width, o.Height, o.Towns = 640, 420, 40
	m := generate(t, o)
	for _, st := range []Style{StyleParchment, StyleAtlas, StyleInk} {
		r := Draw(m, st)
		named := 0
		for i, a := range r.Placed {
			if a.X < 0 || a.Y < 0 || a.X+a.W > float64(o.Width) || a.Y+a.H > float64(o.Height) {
				t.Fatalf("%s: label %q leaves the image", st, a.Text)
			}
			if a.Kind != "kingdom" && a.Kind != "sea" {
				named++
			}
			for _, b := range r.Placed[i+1:] {
				if (rect{a.X, a.Y, a.X + a.W, a.Y + a.H}).overlaps(rect{b.X, b.Y, b.X + b.W, b.Y + b.H}) {
					t.Fatalf("%s: labels %q and %q overlap", st, a.Text, b.Text)
				}
			}
		}
		if named < len(m.Settlements)*3/4 {
			t.Fatalf("%s: only %d of %d settlements are labelled", st, named, len(m.Settlements))
		}
	}
}

func encode(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestDeterministic draws the same map twice from one seed, byte for byte, and a different map from another seed.
func TestDeterministic(t *testing.T) {
	a := encode(t, Draw(generate(t, smallOptions(8)), StyleParchment).Image)
	b := encode(t, Draw(generate(t, smallOptions(8)), StyleParchment).Image)
	c := encode(t, Draw(generate(t, smallOptions(9)), StyleParchment).Image)
	if !bytes.Equal(a, b) {
		t.Fatal("the same seed drew different maps")
	}
	if bytes.Equal(a, c) {
		t.Fatal("different seeds drew the same map")
	}
}

// bump is a heightmap of one round island with three ridges and the valleys between them.
func bump(w, h int) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u, v := float64(x)/float64(w-1)*2-1, float64(y)/float64(h-1)*2-1
			d := math.Hypot(u*1.1, v)
			hgt := clamp01(1-d) * (0.6 + 0.4*math.Abs(math.Sin(3*math.Atan2(v, u))))
			g := uint16(math.Round(clamp01(hgt) * 65535))
			img.Pix[2*(y*w+x)], img.Pix[2*(y*w+x)+1] = byte(g>>8), byte(g)
		}
	}
	return img
}

// TestFromHeightmap draws a given heightmap: its island keeps the sea share asked for, its rivers reach the sea, and its kingdoms cover it.
func TestFromHeightmap(t *testing.T) {
	o := smallOptions(2)
	o.From = bump(96, 64)
	o.Sea = 0.6
	m := generate(t, o)
	water := 0
	for _, w := range m.Water {
		if w {
			water++
		}
	}
	if share := float64(water) / float64(len(m.Water)); math.Abs(share-0.6) > 0.03 {
		t.Fatalf("water covers %.3f of the map, want 0.6", share)
	}
	c := m.cellAt(240, 160)
	if m.Water[c] {
		t.Fatal("the island's centre is under water")
	}
	if len(m.Rivers) == 0 {
		t.Fatal("no rivers on the island")
	}
	for _, r := range m.Rivers {
		if r.Mouth == "edge" {
			t.Fatalf("river %d runs off the map from an island", r.ID)
		}
	}
	if len(m.Kingdoms) != 5 {
		t.Fatalf("%d kingdoms", len(m.Kingdoms))
	}
}

// TestGolden holds a tiny ink map of the heightmap island to a golden image.
func TestGolden(t *testing.T) {
	o := Options{Seed: 1, Width: 64, Height: 36, From: bump(64, 36), Sea: 0.55, Kingdoms: 2, Towns: 2}
	r := Draw(generate(t, o), StyleInk)
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "island-ink.png"), r.Image, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestWorldMap writes the settlements as a worldmap document NSGo Game parses back.
func TestWorldMap(t *testing.T) {
	m := generate(t, smallOptions(3))
	doc, err := m.WorldMap()
	if err != nil {
		t.Fatal(err)
	}
	data, err := worldmap.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	back, err := worldmap.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Rooms) != len(m.Settlements) || len(back.Markers) != len(m.Settlements) {
		t.Fatalf("%d rooms and %d markers for %d settlements", len(back.Rooms), len(back.Markers), len(m.Settlements))
	}
	wm, err := worldmap.New(back)
	if err != nil {
		t.Fatal(err)
	}
	x, y := m.Pos(m.Settlements[0].Cell)
	if room, first := wm.Visit(math2d.Vec2{X: float32(x), Y: float32(y)}); !first || room != back.Rooms[0].ID {
		t.Fatalf("visiting the first settlement found room %q, first visit %v", room, first)
	}
}

// TestValidate refuses options out of range.
func TestValidate(t *testing.T) {
	good := smallOptions(1)
	for name, o := range map[string]func(*Options){
		"small":    func(o *Options) { o.Width = 20 },
		"large":    func(o *Options) { o.Height = MaxSide + 1 },
		"sea":      func(o *Options) { o.Sea = 0.99 },
		"kingdoms": func(o *Options) { o.Kingdoms = 0 },
		"towns":    func(o *Options) { o.Towns = -1 },
	} {
		bad := good
		o(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s: accepted %+v", name, bad)
		}
	}
	if _, err := ParseStyle("watercolour"); err == nil {
		t.Error("accepted an unknown style")
	}
}
