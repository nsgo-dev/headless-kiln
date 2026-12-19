package mediaachieve

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

func TestPresetSizesAndNames(t *testing.T) {
	for _, tc := range []struct {
		preset           string
		sizes            []Size
		format           string
		unlocked, locked string
	}{
		{PresetSteam, []Size{{256, 256}}, FormatPNG, "LEVEL_20_ACHIEVED.png", "LEVEL_20_UNACHIEVED.png"},
		{PresetXbox, []Size{{1920, 1080}}, FormatPNG, "LEVEL_20.png", "LEVEL_20_locked.png"},
		{PresetPlayStation, []Size{{240, 240}}, FormatPNG, "LEVEL_20.png", "LEVEL_20_locked.png"},
		{PresetGeneric, []Size{{256, 256}, {128, 128}, {64, 64}}, FormatPNG, "LEVEL_20_unlocked_256x256.png", "LEVEL_20_locked_256x256.png"},
	} {
		p, err := LookupPreset(tc.preset)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Sizes) != len(tc.sizes) {
			t.Fatalf("%s sizes = %v, want %v", tc.preset, p.Sizes, tc.sizes)
		}
		for i := range p.Sizes {
			if p.Sizes[i] != tc.sizes[i] {
				t.Errorf("%s sizes = %v, want %v", tc.preset, p.Sizes, tc.sizes)
			}
		}
		f, err := p.CheckFormat("")
		if err != nil || f != tc.format {
			t.Errorf("%s default format = %q, %v", tc.preset, f, err)
		}
		if got := p.FileName("LEVEL_20", VariantUnlocked, p.Sizes[0], len(p.Sizes), f); got != tc.unlocked {
			t.Errorf("%s unlocked = %q, want %q", tc.preset, got, tc.unlocked)
		}
		if got := p.FileName("LEVEL_20", VariantLocked, p.Sizes[0], len(p.Sizes), f); got != tc.locked {
			t.Errorf("%s locked = %q, want %q", tc.preset, got, tc.locked)
		}
		if err := p.CheckSizes(p.Sizes); err != nil {
			t.Errorf("%s refuses its own sizes: %v", tc.preset, err)
		}
	}
	steam, _ := LookupPreset(PresetSteam)
	if got := steam.FileName("A", VariantLocked, Size{64, 64}, 2, FormatJPG); got != "A_UNACHIEVED_64x64.jpg" {
		t.Errorf("steam with two sizes = %q", got)
	}
	if f, err := steam.CheckFormat("jpeg"); err != nil || f != FormatJPG {
		t.Errorf("steam jpeg = %q, %v", f, err)
	}
	if err := steam.CheckSizes([]Size{{256, 128}}); err == nil {
		t.Error("steam accepts a non-square icon")
	}
	if err := steam.CheckSizes([]Size{{32, 32}}); err == nil {
		t.Error("steam accepts an icon below 64x64")
	}
	xbox, _ := LookupPreset(PresetXbox)
	if _, err := xbox.CheckFormat("jpg"); err == nil {
		t.Error("xbox accepts jpg")
	}
	if _, err := LookupPreset("switch"); err == nil {
		t.Error("an unknown preset is accepted")
	}
}

func TestParseSizes(t *testing.T) {
	got, err := ParseSizes("256, 64x32")
	if err != nil || len(got) != 2 || got[0] != (Size{256, 256}) || got[1] != (Size{64, 32}) {
		t.Fatalf("ParseSizes = %v, %v", got, err)
	}
	for _, bad := range []string{"", "8", "64x", "abc", "5000", "64,64"} {
		if _, err := ParseSizes(bad); err == nil {
			t.Errorf("ParseSizes(%q) accepted", bad)
		}
	}
}

func TestParseManifestYAMLAndJSON(t *testing.T) {
	m, err := ParseManifest("a.yaml", []byte("achievements:\n  - {id: A, model: a.glb, rarity: Epic, frame: Circle}\n  - {id: B, hidden: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Achievements) != 2 || m.Achievements[0].Rarity != "epic" || m.Achievements[0].Frame != FrameCircle || !m.Achievements[1].Hidden {
		t.Fatalf("parsed %+v", m.Achievements)
	}
	if m.Achievements[1].Line != 3 || m.Achievements[1].Column != 5 {
		t.Errorf("entry B at %d:%d, want 3:5", m.Achievements[1].Line, m.Achievements[1].Column)
	}
	j, err := ParseManifest("a.json", []byte(`[{"id": "A", "image": "a.png", "bg": "#102030"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := j.Achievements[0].BGColor(); !ok || c != (color.RGBA{0x10, 0x20, 0x30, 255}) {
		t.Errorf("bg = %v, %v", c, ok)
	}
}

func TestParseManifestErrorsCarryLocation(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"unknown key", "achievements:\n  - id: A\n    model: a.glb\n    colour: red\n", "m.yaml:4:5: unknown key \"colour\""},
		{"no id", "achievements:\n  - model: a.glb\n", "m.yaml:2:5: an achievement needs an id"},
		{"bad id", "achievements:\n  - {id: 'a b', model: a.glb}\n", "m.yaml:2:10: id \"a b\""},
		{"duplicate id", "achievements:\n  - {id: A, model: a.glb}\n  - {id: a, model: b.glb}\n", "m.yaml:3:10: id \"a\" repeats the id at line 2"},
		{"two sources", "achievements:\n  - {id: A, model: a.glb, image: a.png}\n", "m.yaml:2:34: achievement \"A\" names both model and image"},
		{"no source", "achievements:\n  - {id: A}\n", "m.yaml:2:5: achievement \"A\" needs a model, scene or image"},
		{"rarity", "achievements:\n  - {id: A, model: a.glb, rarity: mythic}\n", "m.yaml:2:35: rarity must be"},
		{"frame", "achievements:\n  - {id: A, model: a.glb, frame: hex}\n", "m.yaml:2:34: frame must be"},
		{"bg", "achievements:\n  - {id: A, model: a.glb, bg: red}\n", "m.yaml:2:31: bg must be"},
		{"type", "achievements:\n  - id: A\n    model: a.glb\n    hidden: maybe\n", "m.yaml:4: cannot unmarshal"},
		{"syntax", "achievements:\n  - id: A\n   model: [\n", "m.yaml:"},
		{"top key", "icons: []\n", "m.yaml:1:1: unknown key \"icons\""},
		{"empty list", "achievements: []\n", "m.yaml:1:15: achievements lists no achievement"},
		{"json key", "{\"achievements\": [{\"id\": \"A\", \"modle\": \"a.glb\"}]}", "m.yaml:1:31: unknown key \"modle\""},
	} {
		_, err := ParseManifest("m.yaml", []byte(tc.src))
		if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want prefix %q", tc.name, err, tc.want)
		}
		var me *Error
		if err != nil && !errors.As(err, &me) {
			t.Errorf("%s: %T is not an *Error", tc.name, err)
		} else if me != nil && tc.name != "syntax" && me.Line == 0 {
			t.Errorf("%s: no line in %v", tc.name, err)
		}
	}
}

// testItem is a framed item layer: a red disk with a green core on a transparent square.
func testItem(edge int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, edge, edge))
	c := float64(edge) / 2
	for y := range edge {
		for x := range edge {
			d := math.Hypot(float64(x)+0.5-c, float64(y)+0.5-c)
			col := color.RGBA{220, 40, 30, 255}
			if d < c*0.3 {
				col = color.RGBA{40, 200, 60, 255}
			}
			if d < c*0.7 {
				img.SetRGBA(x, y, col)
			}
		}
	}
	return img
}

// saturationStats returns the largest HSV saturation of an opaque pixel bright enough to measure, and the mean luma.
func saturationStats(img *image.RGBA) (maxSat, meanLuma float64) {
	n := 0
	for i := 0; i < len(img.Pix); i += 4 {
		a := float64(img.Pix[i+3])
		if a == 0 {
			continue
		}
		r, g, b := float64(img.Pix[i])/a, float64(img.Pix[i+1])/a, float64(img.Pix[i+2])/a
		v := math.Max(r, math.Max(g, b))
		if v*255 >= 32 && a >= 250 {
			maxSat = math.Max(maxSat, (v-math.Min(r, math.Min(g, b)))/v)
		}
		meanLuma += 0.2126*r + 0.7152*g + 0.0722*b
		n++
	}
	return maxSat, meanLuma / float64(max(n, 1))
}

func TestLockedIsDesaturatedAndDarker(t *testing.T) {
	size := Size{64, 64}
	for _, frame := range Frames {
		st := Style{Frame: frame, Rarity: "legendary"}
		item := testItem(ItemEdge(size, frame))
		unlocked := Unlocked(item, size, st)
		uSat, uLuma := saturationStats(unlocked)
		if uSat < 0.6 {
			t.Fatalf("%s: unlocked saturation %.2f, the test item should be vivid", frame, uSat)
		}
		for _, look := range LockedStyles {
			for _, glyph := range []bool{false, true} {
				locked := Locked(item, size, st, look, glyph)
				sat, luma := saturationStats(locked)
				limit := 0.02
				if look == LockedDim {
					limit = DimSaturation + 0.02
				}
				if sat > limit {
					t.Errorf("%s %s glyph=%v: saturation %.3f above %.3f", frame, look, glyph, sat, limit)
				}
				if luma >= uLuma*0.85 {
					t.Errorf("%s %s glyph=%v: mean luma %.3f not darker than unlocked %.3f", frame, look, glyph, luma, uLuma)
				}
			}
		}
	}
}

func TestHiddenPlaceholder(t *testing.T) {
	size := Size{64, 64}
	a := Hidden(size, Style{Frame: FrameSquare, Rarity: "epic"})
	b := Hidden(size, Style{Frame: FrameSquare, BG: color.RGBA{200, 0, 0, 255}, HasBG: true})
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Error("the hidden placeholder shows the achievement's colours")
	}
	if sat, _ := saturationStats(a); sat > 0.02 {
		t.Errorf("placeholder saturation %.3f", sat)
	}
	// The question mark is lighter than the backdrop around it.
	if mid, corner := a.RGBAAt(32, 40), a.RGBAAt(12, 40); mid.R <= corner.R+30 {
		t.Errorf("no question mark: centre %v, side %v", mid, corner)
	}
}

func TestComposeDeterministic(t *testing.T) {
	size := Size{48, 27}
	st := Style{Frame: FrameRound, Rarity: "rare"}
	item := testItem(ItemEdge(size, st.Frame))
	a := Locked(item, size, st, LockedDim, true)
	b := Locked(testItem(ItemEdge(size, st.Frame)), size, st, LockedDim, true)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Error("two draws differ")
	}
	sheet := Sheet([]SheetTile{{Unlocked(item, size, st), "A"}, {a, "LOCKED"}}, 2)
	again := Sheet([]SheetTile{{Unlocked(item, size, st), "A"}, {a, "LOCKED"}}, 2)
	if !bytes.Equal(sheet.Pix, again.Pix) || sheet.Bounds().Dx() != 2*48+2 {
		t.Errorf("sheet %v not deterministic or not 2 tiles wide", sheet.Bounds())
	}
}

// TestAchievementGolden holds 16x16 icons, 64x32 in all: unlocked, gray, silhouette and dim with a padlock in a round frame, then the hidden placeholder, a circle with bg, a frameless icon and a square gray icon with a padlock.
func TestAchievementGolden(t *testing.T) {
	size := Size{16, 16}
	round := Style{Frame: FrameRound, Rarity: "epic"}
	circle := Style{Frame: FrameCircle, BG: color.RGBA{0x20, 0x60, 0x90, 255}, HasBG: true}
	none := Style{Frame: FrameNone}
	square := Style{Frame: FrameSquare, Rarity: "legendary"}
	item := func(st Style) *image.RGBA { return testItem(ItemEdge(size, st.Frame)) }
	tiles := []*image.RGBA{
		Unlocked(item(round), size, round),
		Locked(item(round), size, round, LockedGray, false),
		Locked(item(round), size, round, LockedSilhouette, false),
		Locked(item(round), size, round, LockedDim, true),
		Hidden(size, round),
		Unlocked(item(circle), size, circle),
		Unlocked(item(none), size, none),
		Locked(item(square), size, square, LockedGray, true),
	}
	strip := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for i, tile := range tiles {
		over(strip, tile, image.Pt(i%4*16, i/4*16))
	}
	strip = Flatten(strip, color.RGBA{255, 255, 255, 255})
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "achievement-variants.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
