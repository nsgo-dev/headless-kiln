package mediasprite

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func thcTestOptions() mediatrimsheet.TexHairCardOptions {
	return mediatrimsheet.TexHairCardOptions{
		Width: 64, Height: 36, Tiles: 4, Strands: 24, Clumps: 2,
		Clump: mediatrimsheet.DefaultTexHairCardClump, Kink: mediatrimsheet.DefaultTexHairCardKink, KinkFreq: mediatrimsheet.DefaultTexHairCardKinkFreq,
		Roughness: mediatrimsheet.DefaultTexHairCardRoughness, LengthVar: mediatrimsheet.DefaultTexHairCardLengthVar,
		Thickness: 1.2, Taper: mediatrimsheet.DefaultTexHairCardTaper, Jitter: mediatrimsheet.DefaultTexHairCardJitter,
		Dilate: 2, RootColor: mediatrimsheet.DefaultTexHairCardRootColor, TipColor: mediatrimsheet.DefaultTexHairCardTipColor, Seed: 7,
	}
}

// TestTexHairCardMaps checks the atlas layout and what each map means: roots sit at the top and are dark in the root-to-tip map, and the per-strand maps are empty exactly where the alpha is.
func TestTexHairCardMaps(t *testing.T) {
	o := thcTestOptions()
	o.Width, o.Height = 128, 96
	maps, rep, err := mediatrimsheet.GenerateTexHairCard(o)
	if err != nil {
		t.Fatal(err)
	}
	if rep.StrandsDrawn != o.Tiles*o.Strands || len(rep.Tiles) != o.Tiles {
		t.Fatalf("report %+v", rep)
	}
	if rep.Tiles[0].U0 != 0 || rep.Tiles[o.Tiles-1].U1 != 1 || rep.Tiles[1].U0 != rep.Tiles[0].U1 {
		t.Fatalf("tiles do not partition U: %+v", rep.Tiles)
	}
	if rep.AlphaCoverage < 0.05 || rep.AlphaCoverage > 0.9 {
		t.Fatalf("alpha coverage %v", rep.AlphaCoverage)
	}
	W, H := o.Width, o.Height
	var top, bottom, rootSumTop, rootSumBottom float64
	for y := range H {
		for x := range W {
			p := 4 * (y*W + x)
			a := maps.Albedo.Pix[p+3]
			if a != maps.Alpha.Pix[p] {
				t.Fatalf("alpha map %d differs from albedo alpha %d at %d,%d", maps.Alpha.Pix[p], a, x, y)
			}
			if a == 0 {
				if maps.ID.Pix[p] != 0 || maps.Depth.Pix[p] != 0 || maps.RootTip.Pix[p] != 0 {
					t.Fatalf("per-strand maps not empty under zero alpha at %d,%d", x, y)
				}
				continue
			}
			if maps.ID.Pix[p] == 0 {
				t.Fatalf("covered pixel %d,%d has no strand ID", x, y)
			}
			if y < H/4 {
				top++
				rootSumTop += float64(maps.RootTip.Pix[p])
			} else if y >= 3*H/4 {
				bottom++
				rootSumBottom += float64(maps.RootTip.Pix[p])
			}
		}
	}
	if top == 0 || bottom == 0 || rootSumTop/top >= rootSumBottom/bottom {
		t.Fatalf("root-to-tip map does not run from roots at the top to tips at the bottom: top %v (%v px), bottom %v (%v px)", rootSumTop/max(top, 1), top, rootSumBottom/max(bottom, 1), bottom)
	}
}

// TestTexHairCardDeterministic checks that a seed fixes the atlas and another seed changes it.
func TestTexHairCardDeterministic(t *testing.T) {
	o := thcTestOptions()
	a, _, err := mediatrimsheet.GenerateTexHairCard(o)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := mediatrimsheet.GenerateTexHairCard(o)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Albedo.Pix, b.Albedo.Pix) || !bytes.Equal(a.ID.Pix, b.ID.Pix) {
		t.Fatal("same seed gave different atlases")
	}
	o.Seed = 8
	c, _, err := mediatrimsheet.GenerateTexHairCard(o)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a.Albedo.Pix, c.Albedo.Pix) {
		t.Fatal("another seed gave the same atlas")
	}
}

// TestTexHairCardClump checks that clumping draws the strands together: full clumping leaves less of the tile covered at the tips than none.
func TestTexHairCardClump(t *testing.T) {
	cover := func(clump float64) int {
		o := thcTestOptions()
		o.Width, o.Height, o.Tiles, o.Clumps, o.Kink, o.Roughness, o.LengthVar = 96, 96, 1, 1, 0, 0, 0
		o.Clump = clump
		maps, _, err := mediatrimsheet.GenerateTexHairCard(o)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		y := o.Height * 4 / 5
		for x := range o.Width {
			if maps.Alpha.Pix[4*(y*o.Width+x)] > 0 {
				n++
			}
		}
		return n
	}
	if loose, tight := cover(0), cover(1); tight >= loose {
		t.Fatalf("clump 1 covers %d columns near the tips, clump 0 covers %d", tight, loose)
	}
}

func TestTexHairCardRejects(t *testing.T) {
	for name, edit := range map[string]func(*mediatrimsheet.TexHairCardOptions){
		"tiles":     func(o *mediatrimsheet.TexHairCardOptions) { o.Tiles = 0 },
		"narrow":    func(o *mediatrimsheet.TexHairCardOptions) { o.Width, o.Tiles = 16, 16 },
		"clump":     func(o *mediatrimsheet.TexHairCardOptions) { o.Clump = 1.5 },
		"thickness": func(o *mediatrimsheet.TexHairCardOptions) { o.Thickness = 0 },
		"color":     func(o *mediatrimsheet.TexHairCardOptions) { o.TipColor = "#zz0000" },
	} {
		o := thcTestOptions()
		edit(&o)
		if _, _, err := mediatrimsheet.GenerateTexHairCard(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestTexHairCardGolden holds a 64x36 atlas within the cross-architecture pixel tolerance.
func TestTexHairCardGolden(t *testing.T) {
	maps, _, err := mediatrimsheet.GenerateTexHairCard(thcTestOptions())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "golden", "hair-card-atlas.png")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(path, maps.Albedo); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, maps.Albedo, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

func TestTexHairCardFile(t *testing.T) {
	dir := t.TempDir()
	o := thcTestOptions()
	o.OutAlpha, o.OutDepth, o.OutRootTip, o.OutID, o.OutFlow = filepath.Join(dir, "a.png"), filepath.Join(dir, "d.png"), filepath.Join(dir, "r.png"), filepath.Join(dir, "i.png"), filepath.Join(dir, "f.png")
	rep, err := mediatrimsheet.GenerateTexHairCardFile(filepath.Join(dir, "atlas.png"), o)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{rep.Output, rep.OutAlpha, rep.OutDepth, rep.OutRootTip, rep.OutID, rep.OutFlow} {
		if st, err := os.Stat(p); err != nil || st.Size() == 0 {
			t.Fatalf("%s: %v", p, err)
		}
	}
}
