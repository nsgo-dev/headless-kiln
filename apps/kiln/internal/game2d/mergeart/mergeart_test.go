package mergeart

import (
	"bytes"
	"image"
	"image/draw"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/mergegame"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

func build(t *testing.T, o Options) *Set {
	t.Helper()
	s, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func allThemes(tiers int) []Chain {
	var cs []Chain
	for _, th := range Themes {
		cs = append(cs, Chain{ID: th.ID, Theme: th.ID, Tiers: tiers})
	}
	return cs
}

var genOpts = GeneratorOptions{Energy: 1, Charges: 6, Recharge: 90 * time.Second}

// TestDocumentsParse holds the chains and generators documents to what NSGo Game's mergegame parses, validates and checks against each other, with the tier IDs the atlas frames are named by.
func TestDocumentsParse(t *testing.T) {
	cs := append(allThemes(4), Chain{ID: "herb", Theme: "plant", Tiers: 2})
	s := build(t, Options{Chains: cs, Style: StyleFlat, Size: 16, GeneratorLevels: 3, Extras: Extras})
	data, err := mergegame.Encode(s.ChainsDocument())
	if err != nil {
		t.Fatal(err)
	}
	chains, err := mergegame.Parse(data)
	if err != nil {
		t.Fatalf("mergegame.Parse: %v\n%s", err, data)
	}
	if len(chains.Chains) != 2*len(cs) || chains.Chains[0].ID != "plant" || chains.Chains[len(cs)].ID != "plant_gen" {
		t.Fatalf("chains %v", chains.ChainIDs())
	}
	gens, ok := s.GeneratorsDocument(genOpts)
	if !ok {
		t.Fatal("no generators")
	}
	gdata, err := mergegame.EncodeGenerators(gens)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mergegame.ParseGenerators(gdata)
	if err != nil {
		t.Fatalf("mergegame.ParseGenerators: %v\n%s", err, gdata)
	}
	if err := parsed.Check(chains); err != nil {
		t.Fatalf("generators name items the chains lack: %v", err)
	}
	var ids []string
	for _, c := range chains.Chains {
		for i, tier := range c.Tiers {
			ids = append(ids, tier.ID)
			if i > 0 && tier.Value <= 2*c.Tiers[i-1].Value && tier.Value != 0 {
				t.Errorf("%s: %s is worth %d, not more than two of %s at %d", c.ID, tier.ID, tier.Value, c.Tiers[i-1].ID, c.Tiers[i-1].Value)
			}
		}
	}
	var frames []string
	for _, f := range s.Frames {
		if f.Kind != KindExtra {
			frames = append(frames, f.Name)
		}
	}
	if !slices.Equal(ids, frames) {
		t.Errorf("tier IDs %v, frames %v", ids, frames)
	}
	g, _ := parsed.Generator(mergegame.Item{Chain: "herb_gen", Tier: "herb_gen_3"})
	if len(g.Outputs) != 1 || g.Outputs[0].Item.Tier != "herb_1" || g.Charges != 18 || g.Recharge != 90*time.Second {
		t.Errorf("a 2-tier chain's level-3 generator drops only tier 1: %+v", g)
	}
	g, _ = parsed.Generator(mergegame.Item{Chain: "coin_gen", Tier: "coin_gen_3"})
	if len(g.Outputs) != 3 || g.Outputs[0].Weight != 4 || g.Outputs[2].Weight != 1 {
		t.Errorf("coin_gen_3 %+v", g)
	}
	if _, ok := build(t, Options{Chains: cs, Style: StyleFlat, Size: 16}).GeneratorsDocument(genOpts); ok {
		t.Error("GeneratorLevels 0 has a generators document")
	}
}

// TestAtlasLoads holds the atlas's frames to the set's, named by tier ID, generator and extra, as NSGo Game's sprite.LoadAtlas reads them.
func TestAtlasLoads(t *testing.T) {
	s := build(t, Options{Chains: allThemes(3), Style: StylePixel, Size: 16, GeneratorLevels: 2, Extras: []string{"crate"}})
	sheet, meta, err := s.Sheet("m.png", 5)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Rect.Dx() != 5*18-2 {
		t.Errorf("sheet %v", sheet.Rect)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:m.png"}, meta)
	if err != nil {
		t.Fatalf("LoadAtlas: %v", err)
	}
	if len(atlas.Frames) != 5*3+5*2+1 {
		t.Errorf("%d frames", len(atlas.Frames))
	}
	for _, name := range []string{"plant_1", "star_3", "gem_gen_2", "crate"} {
		if _, ok := atlas.Frames[name]; !ok {
			t.Errorf("no frame %q", name)
		}
	}
}

func opaque(img *image.NRGBA) (area int, box image.Rectangle) {
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.Pix[img.PixOffset(x, y)+3] > 32 {
				area++
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return area, box
}

// TestTiersGrow holds every theme's icons to grow with the tier in both styles: more opaque pixels than the tier below, and a bounding box no smaller.
func TestTiersGrow(t *testing.T) {
	for _, style := range Styles {
		for _, n := range []int{MinTiers, 5, MaxTiers} {
			s := build(t, Options{Chains: allThemes(n), Style: style, Size: 64})
			for _, th := range Themes {
				prevArea, prevBox := 0, image.Rectangle{}
				for tier := 1; tier <= n; tier++ {
					img, _ := s.Image(TierName(th.ID, tier))
					area, box := opaque(img)
					if area <= prevArea || box.Dx() < prevBox.Dx() || box.Dy() < prevBox.Dy() {
						t.Errorf("%s %d tiers, %s: tier %d covers %d pixels in %v, tier %d %d in %v", style, n, th.ID, tier, area, box, tier-1, prevArea, prevBox)
					}
					prevArea, prevBox = area, box
				}
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	o := Options{Chains: allThemes(5), Style: StyleFlat, Size: 24, GeneratorLevels: 2, Extras: Extras}
	a, _, _ := build(t, o).Sheet("a.png", 0)
	b, _, _ := build(t, o).Sheet("a.png", 0)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Error("two builds drew different sheets")
	}
}

func TestParseChains(t *testing.T) {
	cs, err := ParseChains("plant, herb=plant:6,coin:2", 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []Chain{{"plant", "plant", 5}, {"herb", "plant", 6}, {"coin", "coin", 2}}
	if !slices.Equal(cs, want) {
		t.Errorf("chains %+v", cs)
	}
	for _, bad := range []string{"", "plant,", "wood", "x=wood", "plant:1", "plant:9", "plant:x", "plant,plant", "a b=plant", "order=coin", "gem:3,gem=star"} {
		if _, err := ParseChains(bad, 5); err == nil {
			t.Errorf("ParseChains(%q) passed", bad)
		}
	}
}

func TestBuildRefuses(t *testing.T) {
	for _, o := range []Options{
		{Style: StyleFlat, Size: 16},
		{Chains: allThemes(3), Style: "vector", Size: 16},
		{Chains: allThemes(3), Style: StyleFlat, Size: 4},
		{Chains: allThemes(3), Style: StyleFlat, Size: 16, GeneratorLevels: 1},
		{Chains: allThemes(3), Style: StyleFlat, Size: 16, Extras: []string{"chest"}},
		{Chains: []Chain{{"a", "coin", 3}, {"a_gen", "gem", 2}}, Style: StyleFlat, Size: 16, GeneratorLevels: 2},
	} {
		if _, err := Build(o); err == nil {
			t.Errorf("Build(%+v) passed", o)
		}
	}
}

func TestPreview(t *testing.T) {
	s := build(t, Options{Chains: allThemes(4), Style: StyleFlat, Size: 16, GeneratorLevels: 2, Extras: []string{"crate"}})
	gens, _ := s.GeneratorsDocument(GeneratorOptions{Energy: 1, Charges: 3, Recharge: time.Minute})
	b, err := SampleBoard(s, gens, 7)
	if err != nil {
		t.Fatal(err)
	}
	if b.Width() != 7 || !b.IsLocked(mergegame.Cell{}) {
		t.Errorf("board %dx%d", b.Width(), b.Height())
	}
	drops := 0
	for _, c := range s.Chains {
		drops += b.Count(mergegame.Item{Chain: c.ID, Tier: TierName(c.ID, 1)})
	}
	if drops != 5*3 {
		t.Errorf("%d tier-1 drops, want three charges of each of 5 generators", drops)
	}
	img, missing, err := Preview(b, s)
	if err != nil || len(missing) != 0 || img.Rect.Dx() != 8*16 {
		t.Errorf("preview %v, missing %v, %v", img.Rect, missing, err)
	}
	again, _ := SampleBoard(s, gens, 7)
	if !slices.Equal(again.State().Items, b.State().Items) {
		t.Error("one seed, two boards")
	}
}

// TestGolden holds a strip of a seed, a top-tier flower, a gold coin and a gem generator in each style.
func TestGolden(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for row, style := range Styles {
		s := build(t, Options{Chains: allThemes(5), Style: style, Size: 16, GeneratorLevels: 2})
		for i, name := range []string{"plant_1", "plant_5", "coin_3", "gem_gen_2"} {
			src, _ := s.Image(name)
			draw.Draw(img, image.Rect(i*16, row*16, i*16+16, row*16+16), src, image.Point{}, draw.Src)
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "items.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}
