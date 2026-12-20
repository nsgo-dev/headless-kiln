package localize

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/image/font/gofont/gobold"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

func TestContrastUnderKnownPairs(t *testing.T) {
	white, black := core.Color(0xffffffff), core.Color(0x000000ff)
	for _, c := range []struct {
		fg, bg core.Color
		want   float64
	}{
		{black, white, 21},
		{white, white, 1},
		{0x777777ff, white, 4.48}, // the classic just-failing grey
		{0x767676ff, white, 4.54}, // the lightest grey that passes 4.5:1 on white
		{0x0000ffff, white, 8.59},
		{0xff0000ff, white, 3.99},
	} {
		got, at := ContrastUnder(c.fg, []core.Color{c.bg}, a11y.VisionNormal)
		if math.Abs(got-c.want) > 0.01 || at != c.bg {
			t.Errorf("%s on %s: %.4f against %s, want %.2f", colora11y.Hex(c.fg), colora11y.Hex(c.bg), got, colora11y.Hex(at), c.want)
		}
	}
	// A half-transparent colour is composited over the background first: black at 0x80 over white is #7f7f7f.
	half, _ := ContrastUnder(0x00000080, []core.Color{white}, a11y.VisionNormal)
	if opaque, _ := ContrastUnder(0x7f7f7fff, []core.Color{white}, a11y.VisionNormal); half != opaque {
		t.Errorf("half-transparent black %.4f, #7f7f7f %.4f", half, opaque)
	}
	// The worst background wins, not the mean.
	got, at := ContrastUnder(black, []core.Color{white, 0x606060ff, 0xc0c0c0ff}, a11y.VisionNormal)
	if want := a11y.ContrastRatio(black, 0x606060ff); at != 0x606060ff || got != want || math.Abs(got-3.34) > 0.01 {
		t.Errorf("worst of three: %.4f against %s", got, colora11y.Hex(at))
	}
}

// bakeRuns bakes one locale of a texture recipe over strings and returns its runs.
func bakeRuns(t *testing.T, c *Chain, csv, recipe string) ([]BoxReport, []Run) {
	t.Helper()
	tb, err := ParseTable("s.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := ParseRecipe([]byte(recipe))
	if err != nil {
		t.Fatal(err)
	}
	_, reps, runs, err := BakeTexture(c, tb, tb.Locales[0], rec.Texture, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != len(rec.Texture.Boxes) {
		t.Fatalf("%d runs for %d boxes", len(runs), len(rec.Texture.Boxes))
	}
	return reps, runs
}

const a11yStrings = "key,en\nname,Bakery\ncaps,OPEN\n"

func a11yRecipe(bg, color string, size float64) string {
	return `version: 1
texture:
  width: 160
  height: 48
  background: '` + bg + `'
  boxes:
    - {key: name, rect: [4, 4, 152, 40], size: [` + ftoa(size) + `, ` + ftoa(size) + `], color: '` + color + `'}
`
}

func ftoa(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func TestCheckRunsFailAndPass(t *testing.T) {
	c := regularChain(t)
	o := A11yOptions{Scale: 1, MinPx: DefaultMinTextPx}

	_, runs := bakeRuns(t, c, a11yStrings, a11yRecipe("#ffffff", "#777777", 20))
	r := runs[0]
	if len(r.Under) != 1 || r.Under[0] != 0xffffffff || !r.Lower || r.Bold {
		t.Fatalf("run %+v", r)
	}
	got := CheckRun(r, o)
	if !got.LowContrast || got.LowContrastCVD || got.TooSmall || got.Large || got.MinContrast != MinContrast || got.Contrast != 4.47 || got.Background != "#ffffff" || got.Color != "#777777" {
		t.Errorf("grey on white: %+v", got)
	}
	ds := got.Diagnostics("en", "en/shop.png", 1)
	if len(ds) != 1 || ds[0].Code != diag.CodeLocalizeLowContrast || ds[0].Severity != diag.Error || ds[0].Field != "name" ||
		!strings.Contains(ds[0].Message, "en: en/shop.png: run name: contrast 4.47:1 of #777777 on #ffffff is below 4.5:1 for normal text") {
		t.Errorf("diagnostics %+v", ds)
	}

	_, runs = bakeRuns(t, c, a11yStrings, a11yRecipe("#ffffff", "#1a1a1a", 20))
	got = CheckRun(runs[0], o)
	if got.LowContrast || got.LowContrastCVD || got.TooSmall || got.Contrast < 17 || len(got.CVD) != 3 || got.Height != "x-height" {
		t.Errorf("near black on white: %+v", got)
	}
	if ds := got.Diagnostics("en", "en/shop.png", 1); len(ds) != 0 {
		t.Errorf("passing run reports %+v", ds)
	}
	// Go Regular's x-height is 0.53 em: 10.6 px at a 20 px em.
	if math.Abs(got.XHeight-20*c.Fonts[0].xHeight) > 0.01 || got.XHeight < 10 || got.XHeight > 11 || got.CapHeight <= got.XHeight {
		t.Errorf("heights %+v", got)
	}
}

func TestCheckRunLowContrastUnderDeuteranopia(t *testing.T) {
	// Red text on green: 4.6:1 for normal vision, but deuteranopia takes most of the red-green difference away.
	_, runs := bakeRuns(t, regularChain(t), a11yStrings, a11yRecipe("#00ff00", "#c30000", 20))
	got := CheckRun(runs[0], A11yOptions{Scale: 1, MinPx: DefaultMinTextPx})
	if got.LowContrast || !got.LowContrastCVD || got.Contrast < MinContrast {
		t.Fatalf("red on green: %+v", got)
	}
	byVision := map[string]float64{}
	for _, v := range got.CVD {
		byVision[v.Vision] = v.Contrast
	}
	if byVision["deuteranopia"] >= MinContrast || byVision["deuteranopia"] < 3 || byVision["protanopia"] < MinContrast {
		t.Errorf("simulated contrasts %v", byVision)
	}
	ds := got.Diagnostics("en", "en/shop.png", 1)
	if len(ds) != 1 || ds[0].Code != diag.CodeLocalizeLowContrastCVD || !strings.Contains(ds[0].Message, "under deuteranopia on #00ff00") || strings.Contains(ds[0].Message, "protanopia") {
		t.Errorf("diagnostics %+v", ds)
	}
}

func TestCheckRunSizeAndLargeText(t *testing.T) {
	c := regularChain(t)
	_, runs := bakeRuns(t, c, a11yStrings, a11yRecipe("#000000", "#ffffff", 12))
	small := CheckRun(runs[0], A11yOptions{Scale: 1, MinPx: DefaultMinTextPx})
	if !small.TooSmall || small.LowContrast || small.Height != "x-height" {
		t.Errorf("12 px em: %+v", small)
	}
	ds := small.Diagnostics("en", "en/shop.png", 1)
	if len(ds) != 1 || ds[0].Code != diag.CodeLocalizeTextTooSmall || !strings.Contains(ds[0].Message, "x-height 6.36px at display scale 1 is below 9px") {
		t.Errorf("diagnostics %+v", ds)
	}
	// Shown at twice the size, the same text is large enough, and at 24 display pixels WCAG counts it as large.
	big := CheckRun(runs[0], A11yOptions{Scale: 2, MinPx: DefaultMinTextPx})
	if big.TooSmall || !big.Large || big.MinContrast != MinContrastLarge || big.Size != 24 {
		t.Errorf("12 px em at scale 2: %+v", big)
	}

	// Text without lowercase letters is held to its cap height.
	tb, _ := ParseTable("s.csv", []byte(a11yStrings))
	rec, err := ParseRecipe([]byte(strings.Replace(a11yRecipe("#000000", "#ffffff", 12), "key: name", "key: caps", 1)))
	if err != nil {
		t.Fatal(err)
	}
	_, _, caps, err := BakeTexture(c, tb, "en", rec.Texture, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := CheckRun(caps[0], A11yOptions{Scale: 1, MinPx: 8}); got.Height != "cap-height" || got.TooSmall {
		t.Errorf("caps: %+v", got)
	}

	// A bold font is large from 14 points, 18.67 px.
	bold, err := ParseFont("go:bold", gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	bc, _ := NewChain(bold)
	_, runs = bakeRuns(t, bc, a11yStrings, a11yRecipe("#000000", "#ffffff", 20))
	if got := CheckRun(runs[0], A11yOptions{Scale: 1, MinPx: DefaultMinTextPx}); !runs[0].Bold || !got.Large {
		t.Errorf("20 px bold: bold %v, %+v", runs[0].Bold, got)
	}
}

func TestCheckRunWorstBackgroundOfAnImage(t *testing.T) {
	// The box straddles a white and a mid-grey half; black text fails only over the grey.
	tb, _ := ParseTable("s.csv", []byte("key,en\nname,mmmmmmmm\n"))
	rec, err := ParseRecipe([]byte(a11yRecipe("#ffffff", "#000000", 20)))
	if err != nil {
		t.Fatal(err)
	}
	base := image.NewNRGBA(image.Rect(0, 0, 160, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 160; x++ {
			v := uint8(0xff)
			if x >= 80 {
				v = 0x60
			}
			base.SetNRGBA(x, y, color.NRGBA{v, v, v, 0xff})
		}
	}
	_, _, runs, err := BakeTexture(regularChain(t), tb, "en", rec.Texture, base)
	if err != nil {
		t.Fatal(err)
	}
	got := CheckRun(runs[0], A11yOptions{Scale: 1, MinPx: DefaultMinTextPx})
	if len(runs[0].Under) != 2 || got.Background != "#606060" || !got.LowContrast || got.Contrast != 3.33 {
		t.Errorf("half grey: under %v, %+v", runs[0].Under, got)
	}
}

func TestA11yHeatmapGolden(t *testing.T) {
	tb, _ := ParseTable("s.csv", []byte("key,en\na,Low\nb,Hue\nc,tiny\nd,Fine\n"))
	rec, err := ParseRecipe([]byte(`version: 1
texture:
  width: 64
  height: 36
  background: '#00ff00'
  boxes:
    - {key: a, rect: [1, 1, 30, 16], size: [12, 12], color: '#40ff40'}
    - {key: b, rect: [33, 1, 30, 16], size: [12, 12], color: '#c30000'}
    - {key: c, rect: [1, 19, 30, 16], size: [8, 8], color: '#000000'}
    - {key: d, rect: [33, 19, 30, 16], size: [12, 12], color: '#000000'}
`))
	if err != nil {
		t.Fatal(err)
	}
	img, _, runs, err := BakeTexture(regularChain(t), tb, "en", rec.Texture, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Judge the 12 px boxes at a display scale where they are big enough, so each box shows one finding.
	checks := CheckRuns(runs, A11yOptions{Scale: 1, MinPx: 6})
	want := []struct{ low, cvd, small bool }{{true, false, false}, {false, true, false}, {false, false, true}, {false, false, false}}
	for i, w := range want {
		if c := checks[i]; c.LowContrast != w.low || c.LowContrastCVD != w.cvd || c.TooSmall != w.small {
			t.Errorf("box %s: %+v", c.Box, c)
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "a11y-heatmap.png"), Heatmap(img, runs, checks), gametest.GoldenTolerance{Channel: 8, MaxRatio: 0.02})
}
