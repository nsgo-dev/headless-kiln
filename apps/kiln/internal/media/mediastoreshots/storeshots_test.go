package mediastoreshots

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediastoreart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"golang.org/x/image/font/gofont/gobold"
)

func testChain(t *testing.T) *localize.Chain {
	t.Helper()
	f, err := localize.ParseFont("gobold", gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	c, err := localize.NewChain(f)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// testFrame is a w×h opaque frame of colour bands with a bright square in the middle, so a layout that crops or stretches it shows.
func testFrame(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(40+150*x/w), uint8(90+100*y/h), 150, 255
			if x > w*3/8 && x < w*5/8 && y > h*3/8 && y < h*5/8 {
				img.Pix[o], img.Pix[o+1], img.Pix[o+2] = 250, 210, 60
			}
		}
	}
	return img
}

func testShots(t *testing.T, n int) []Shot {
	t.Helper()
	shots, err := DefaultShots(n)
	if err != nil {
		t.Fatal(err)
	}
	for i := range shots {
		shots[i].Caption = "Build your kingdom"
		shots[i].Subtitle = "Over 200 hand-made levels"
	}
	return shots
}

// TestClassSizes holds every class to the size its store documents, in both orientations, and inside the store's side and aspect limits.
func TestClassSizes(t *testing.T) {
	want := map[string][2]int{
		"iphone-6.9": {1320, 2868}, "iphone-6.5": {1242, 2688}, "ipad-13": {2064, 2752},
		"play-phone": {1080, 1920}, "play-tablet-7": {1440, 2560}, "play-tablet-10": {1800, 3200},
	}
	if len(Classes) != len(want) {
		t.Fatalf("%d classes, want %d", len(Classes), len(want))
	}
	for _, tg := range Targets(Classes, []string{Portrait, Landscape}) {
		w, h := tg.Size()
		ws := want[tg.Name]
		if tg.Orientation == Landscape {
			ws = [2]int{ws[1], ws[0]}
		}
		if [2]int{w, h} != ws {
			t.Errorf("%s is %dx%d, want %v", tg.Key(), w, h, ws)
		}
		lo, hi := tg.SideRange()
		l := StoreLimits[tg.Store]
		if lo > 0 && min(w, h) < lo || hi > 0 && max(w, h) > hi || l.MaxRatio > 0 && float64(max(w, h)) > l.MaxRatio*float64(min(w, h)) {
			t.Errorf("%s %dx%d breaks %s's limits", tg.Key(), w, h, tg.Store)
		}
		if tg.Store == Play && tg.Bezel == BezelTablet && w*16 != h*9 && h*16 != w*9 {
			t.Errorf("%s %dx%d is not 9:16", tg.Key(), w, h)
		}
	}
	if l := StoreLimits[AppStore]; l.MinShots != 1 || l.MaxShots != 10 {
		t.Errorf("App Store limits %+v", l)
	}
	if l := StoreLimits[Play]; l.MinShots != 2 || l.MaxShots != 8 || l.MaxBytes != 8<<20 {
		t.Errorf("Play limits %+v", l)
	}
}

// TestComposeLayout lays a frame out at every size, portrait and landscape frames each, with and without a device: the image has the store size and is opaque, the caption and subtitle stay inside the safe margin, apart from each other and from the device, and the device stays inside the safe area.
func TestComposeLayout(t *testing.T) {
	chain := testChain(t)
	sh := testShots(t, 1)[0]
	for _, tg := range Targets(Classes, []string{Portrait, Landscape}) {
		for _, fr := range []*image.RGBA{testFrame(90, 160), testFrame(160, 90)} {
			for _, device := range []bool{true, false} {
				sh.Device = device
				c, err := Compose(tg, fr, sh, sh.Caption, sh.Subtitle, chain)
				if err != nil {
					t.Fatal(err)
				}
				w, h := tg.Size()
				name := tg.Key()
				if c.Img.Rect != image.Rect(0, 0, w, h) || !c.Img.Opaque() {
					t.Fatalf("%s: image %v opaque %v", name, c.Img.Rect, c.Img.Opaque())
				}
				safe := c.Layout.Safe
				if m := min(w, h) * 6 / 100; safe.Min.X < m || safe.Min.Y < m || w-safe.Max.X < m || h-safe.Max.Y < m {
					t.Errorf("%s: safe area %v under a 6%% margin", name, safe)
				}
				for _, tx := range []Text{c.Caption, c.Subtitle} {
					if tx.Bounds.Empty() || tx.Fit.Overflow || !tx.Bounds.In(safe) || tx.Bounds.Overlaps(c.Body) {
						t.Errorf("%s device %v: text %v (overflow %v) safe %v body %v", name, device, tx.Bounds, tx.Fit.Overflow, safe, c.Body)
					}
				}
				if c.Caption.Bounds.Overlaps(c.Subtitle.Bounds) || c.Caption.Bounds.Min.Y >= c.Subtitle.Bounds.Min.Y {
					t.Errorf("%s: caption %v and subtitle %v", name, c.Caption.Bounds, c.Subtitle.Bounds)
				}
				if !c.Body.In(c.Layout.Region) || !c.Screen.In(c.Body) || (device != (c.Screen != c.Body)) {
					t.Errorf("%s device %v: body %v screen %v region %v", name, device, c.Body, c.Screen, c.Layout.Region)
				}
				if fa, sa := float64(fr.Rect.Dx())/float64(fr.Rect.Dy()), float64(c.Screen.Dx())/float64(c.Screen.Dy()); sa/fa < 0.98 || sa/fa > 1.02 {
					t.Errorf("%s: screen %v does not keep the frame's aspect %.3f", name, c.Screen, fa)
				}
			}
		}
	}
}

// TestCaptionShrinksAndWraps fits a long caption by wrapping it over lines at a smaller size, and reports one that cannot fit at the smallest size.
func TestCaptionShrinksAndWraps(t *testing.T) {
	chain := testChain(t)
	tg := Target{Class: Classes[0], Orientation: Portrait}
	sh := testShots(t, 1)[0]
	short, err := Compose(tg, testFrame(90, 160), sh, "Play", "", chain)
	if err != nil {
		t.Fatal(err)
	}
	long, err := Compose(tg, testFrame(90, 160), sh, "Forge legendary blades from the ores of a hundred hand-made islands", "", chain)
	if err != nil {
		t.Fatal(err)
	}
	if short.Caption.Fit.Size != short.Layout.CaptionMax || len(short.Caption.Fit.Lines) != 1 {
		t.Errorf("short caption at %g px in %d lines, want %g px in one", short.Caption.Fit.Size, len(short.Caption.Fit.Lines), short.Layout.CaptionMax)
	}
	if long.Caption.Fit.Overflow || long.Caption.Fit.Size >= short.Caption.Fit.Size || len(long.Caption.Fit.Lines) < 2 || !long.Caption.Bounds.In(long.Layout.CaptionBox) {
		t.Errorf("long caption: %+v at %v in box %v", long.Caption.Fit.Lines, long.Caption.Bounds, long.Layout.CaptionBox)
	}
	sh.Caption, sh.Subtitle = strings.Repeat("Unbreakable", 12), ""
	res, err := Build(Options{Targets: []Target{tg}, Shots: []Shot{sh}, Frames: []*image.RGBA{testFrame(90, 160)}, Chain: chain}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeLocalizeOverflow || res.Diagnostics[0].Severity != diag.Error || res.Diagnostics[0].Field != "shot1.caption" {
		t.Fatalf("diagnostics %+v", res.Diagnostics)
	}
	f := res.Sets[0].Files[0]
	if f.CaptionSize != long.Layout.CaptionMin || f.CaptionRect == nil {
		t.Errorf("unfittable caption drawn at %g px, rect %v", f.CaptionSize, f.CaptionRect)
	}
	r := image.Rect(f.CaptionRect[0], f.CaptionRect[1], f.CaptionRect[0]+f.CaptionRect[2], f.CaptionRect[1]+f.CaptionRect[3])
	if !r.In(long.Layout.CaptionBox) {
		t.Errorf("unfittable caption %v leaves its box %v", r, long.Layout.CaptionBox)
	}
}

// TestCheckCounts holds each store to its count limits: App Store 1 to 10 per size, Google Play 2 to 8 per device type.
func TestCheckCounts(t *testing.T) {
	tgs := Targets(Classes, []string{Portrait, Landscape})
	for _, tc := range []struct {
		n    int
		want []string
	}{
		{0, []string{"iphone-6.9", "iphone-6.5", "ipad-13", "play-phone", "play-tablet-7", "play-tablet-10"}},
		{1, []string{"play-phone", "play-tablet-7", "play-tablet-10"}},
		{2, nil},
		{8, nil},
		{9, []string{"play-phone", "play-tablet-7", "play-tablet-10"}},
		{10, []string{"play-phone", "play-tablet-7", "play-tablet-10"}},
		{11, []string{"iphone-6.9", "iphone-6.5", "ipad-13", "play-phone", "play-tablet-7", "play-tablet-10"}},
	} {
		var got []string
		for _, d := range CheckCounts(tgs, tc.n) {
			if d.Severity != diag.Error || d.Code != diag.CodeStoreShotsRule {
				t.Errorf("%d shots: %+v", tc.n, d)
			}
			got = append(got, d.Field)
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%d shots: errors for %v, want %v", tc.n, got, tc.want)
		}
	}
	d := CheckCounts([]Target{{Class: Classes[3], Orientation: Portrait}}, 1)[0]
	if !strings.Contains(d.Message, "2 to 8") || !strings.Contains(d.Message, "Google Play") {
		t.Errorf("message %q", d.Message)
	}
}

// TestBuildLocales writes one set per locale and target from a string table, falls back to the captions file's text with a warning where a locale lacks a string, and lays the same inputs out to the same bytes every time.
func TestBuildLocales(t *testing.T) {
	chain := testChain(t)
	table, err := localize.ParseTable("captions.csv", []byte("key,en,ja\nshot1.caption,Build your kingdom,Build your kingdom JA\nshot1.subtitle,Over 200 levels,\nshot2.caption,Raid the dungeon,Raid JA\n"))
	if err != nil {
		t.Fatal(err)
	}
	shots := testShots(t, 2)
	tgs := []Target{{Class: Classes[0], Orientation: Portrait}, {Class: Classes[5], Orientation: Portrait}}
	build := func() (Result, map[string][]byte) {
		files := map[string][]byte{}
		res, err := Build(Options{Targets: tgs, Shots: shots, Frames: []*image.RGBA{testFrame(90, 160), testFrame(90, 160)}, Chain: chain, Table: table, Locales: []string{"en", "ja"}, PreviewHeight: 100}, func(as *mediastoreart.Asset, f *File) error {
			files[f.Path] = as.Data
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return res, files
	}
	res, files := build()
	if len(res.Sets) != 4 || len(files) != 8 || len(res.Preview) != 8 {
		t.Fatalf("%d sets, %d files, %d previews", len(res.Sets), len(files), len(res.Preview))
	}
	wantDirs := []string{"en/appstore/iphone-6.9-portrait", "en/play/play-tablet-10-portrait", "ja/appstore/iphone-6.9-portrait", "ja/play/play-tablet-10-portrait"}
	for i, s := range res.Sets {
		if s.Dir != wantDirs[i] || len(s.Files) != 2 || s.Files[0].Path != s.Dir+"/01.png" || s.Files[1].Path != s.Dir+"/02.png" {
			t.Errorf("set %d: %+v", i, s)
		}
	}
	if c := res.Sets[2].Files[0]; c.Caption != "Build your kingdom JA" || c.Subtitle != shots[0].Subtitle || res.Sets[0].Files[0].Subtitle != "Over 200 levels" {
		t.Errorf("ja shot 1 %+v, en %+v", c, res.Sets[0].Files[0])
	}
	// Both locales lack shot2.subtitle, and ja shot1.subtitle: an empty CSV cell is a missing string.
	var missing []string
	for _, d := range res.Diagnostics {
		if d.Code != diag.CodeLocalizeMissingString || d.Severity != diag.Warning {
			t.Errorf("unexpected %s", d.String())
		}
		missing = append(missing, d.Field)
	}
	if strings.Join(missing, ",") != "shot2.subtitle,shot1.subtitle,shot2.subtitle" {
		t.Errorf("missing strings %v", missing)
	}
	if res.Sets[0].Files[1].Subtitle != shots[1].Subtitle {
		t.Errorf("fallback subtitle %q", res.Sets[0].Files[1].Subtitle)
	}
	for p, data := range files {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		want := [2]int{1800, 3200}
		if strings.Contains(p, "iphone") {
			want = [2]int{1320, 2868}
		}
		if [2]int{cfg.Width, cfg.Height} != want {
			t.Errorf("%s is %dx%d, want %v", p, cfg.Width, cfg.Height, want)
		}
		if data[25] != 2 {
			t.Errorf("%s has PNG colour type %d, want 2 (RGB without alpha)", p, data[25])
		}
	}
	_, again := build()
	for p, data := range files {
		if !bytes.Equal(data, again[p]) {
			t.Errorf("%s differs between runs", p)
		}
	}
}

// TestParseCaptions reads defaults and per-shot overrides and rejects what a set cannot use.
func TestParseCaptions(t *testing.T) {
	shots, err := ParseCaptions([]byte("background: '#102030'\ndevice: false\nshots:\n  - id: forge\n    caption: Forge\n    device: true\n    color: '#ffcc00'\n  - caption: Raid\n    background: '#000000,#334455'\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(shots) != 2 || shots[0].ID != "forge" || !shots[0].Device || shots[0].Color.R != 0xff || shots[1].ID != "shot2" || shots[1].Device || shots[1].Background.Kind != "gradient" || shots[0].Background.Kind != "solid" {
		t.Fatalf("shots %+v", shots)
	}
	for _, bad := range []string{"", "shots: []\n", "shots:\n  - caption: a\n    colour: '#fff'\n", "shots:\n  - background: none\n", "shots:\n  - id: a\n  - id: a\n", "shots:\n  - id: 'a/b'\n", "shots:\n  - color: red\n"} {
		if _, err := ParseCaptions([]byte(bad), ""); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if _, err := ParseTargets("iphone-6.9,watch"); err == nil {
		t.Error("unknown target parsed")
	}
	if cs, err := ParseTargets("play,ipad-13"); err != nil || len(cs) != 4 || cs[0].Name != "ipad-13" {
		t.Errorf("targets %v %v", cs, err)
	}
	if o, _ := Orientations("auto", 160, 90); o[0] != Landscape {
		t.Errorf("auto for a wide frame is %v", o)
	}
	if _, err := Orientations("sideways", 1, 1); err == nil {
		t.Error("unknown orientation parsed")
	}
}

// TestComposeGolden holds the look of a Play phone landscape screenshot in a device, at 64x36.
func TestComposeGolden(t *testing.T) {
	sh := testShots(t, 1)[0]
	c, err := Compose(Target{Class: Classes[3], Orientation: Landscape}, testFrame(160, 90), sh, sh.Caption, sh.Subtitle, testChain(t))
	if err != nil {
		t.Fatal(err)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "play-phone-landscape.png"), mediatexdelight.Resize(c.Img, 64, 36), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
