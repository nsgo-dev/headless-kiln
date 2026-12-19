package pixellint

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Test colours: an outline, three shades of a ramp, a red, a half-transparent outline and a blend halfway between the outline and the middle shade.
var testColors = map[byte]color.NRGBA{
	'.': {},
	'K': {20, 20, 30, 255},
	'a': {60, 40, 120, 255},
	'b': {110, 80, 180, 255},
	'c': {170, 140, 230, 255},
	'r': {200, 40, 40, 255},
	'h': {20, 20, 30, 128},
	'x': {65, 50, 105, 255},
}

// sprite draws rows of characters, one pixel each, in testColors.
func sprite(t *testing.T, rows ...string) *image.NRGBA {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, len(rows[0]), len(rows)))
	for y, row := range rows {
		if len(row) != len(rows[0]) {
			t.Fatalf("row %d is %d wide, want %d", y, len(row), len(rows[0]))
		}
		for x := range len(row) {
			c, ok := testColors[row[x]]
			if !ok {
				t.Fatalf("no test colour %q", row[x])
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// upscale enlarges img by f with nearest-neighbour sampling, f possibly not whole.
func upscale(img *image.NRGBA, f float64) *image.NRGBA {
	w, h := int(float64(img.Rect.Dx())*f), int(float64(img.Rect.Dy())*f)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			out.SetNRGBA(x, y, img.NRGBAAt(int(float64(x)/f), int(float64(y)/f)))
		}
	}
	return out
}

func lint(img *image.NRGBA, opt Options, rules ...string) Result {
	if len(rules) > 0 {
		opt.Rules = rules
	}
	return Lint(img, img.Rect, opt)
}

func issuesOf(res Result, rule string) []Issue {
	var out []Issue
	for _, is := range res.Issues {
		if is.Rule == rule {
			out = append(out, is)
		}
	}
	return out
}

// box is a clean sprite: a 1-pixel outline around a flat fill, which no rule flags.
var box = []string{
	"........",
	".KKKKKK.",
	".KbbbbK.",
	".KbbbbK.",
	".KbbbbK.",
	".KKKKKK.",
	"........",
}

func TestCleanSprite(t *testing.T) {
	for _, s := range []float64{1, 2, 3} {
		res := lint(upscale(sprite(t, box...), s), Options{MaxColors: DefaultMaxColors})
		if len(res.Issues) != 0 {
			t.Errorf("%gx: clean box has issues %+v", s, res.Issues)
		}
		if res.Scale != int(s) || !res.ScaleDetected || res.Colors != 2 {
			t.Errorf("%gx: scale %d (detected %v), %d colours", s, res.Scale, res.ScaleDetected, res.Colors)
		}
	}
}

func TestOrphans(t *testing.T) {
	flawed := slices.Clone(box)
	flawed[3] = ".KbrbbK."
	res := lint(sprite(t, flawed...), Options{}, RuleOrphans)
	if len(res.Issues) != 1 || res.Issues[0].X != 3 || res.Issues[0].Y != 3 || res.Issues[0].Severity != Warning {
		t.Fatalf("orphans %+v, want one warning at 3,3", res.Issues)
	}
	// At 2x the orphan is a 2x2 block, one art pixel.
	res = lint(upscale(sprite(t, flawed...), 2), Options{}, RuleOrphans)
	if res.Scale != 2 || len(res.Issues) != 1 || res.Issues[0].Count != 1 || res.Issues[0].Marks[0] != image.Rect(6, 6, 8, 8) {
		t.Fatalf("2x: scale %d, orphans %+v", res.Scale, res.Issues)
	}
	if res := lint(sprite(t, box...), Options{}, RuleOrphans); len(res.Issues) != 0 {
		t.Errorf("clean box has orphans %+v", res.Issues)
	}
	// A transparent pixel is never an orphan, nor is a dithered pixel touching its colour diagonally.
	dither := sprite(t, "......", ".abab.", ".baba.", ".abab.", "......")
	if res := lint(dither, Options{}, RuleOrphans); len(res.Issues) != 0 {
		t.Errorf("dither has orphans %+v", res.Issues)
	}
}

func TestDoubles(t *testing.T) {
	doubled := sprite(t,
		"K.......",
		".K......",
		".KK.....",
		"...K....",
		"....K...",
	)
	res := lint(doubled, Options{}, RuleDoubles)
	if len(res.Issues) != 1 || res.Issues[0].X != 1 || res.Issues[0].Y != 2 {
		t.Fatalf("doubles %+v, want one at 1,2", res.Issues)
	}
	clean := sprite(t,
		"K.......",
		".K......",
		"..K.....",
		"...K....",
		"....KKKK",
	)
	if res := lint(clean, Options{}, RuleDoubles); len(res.Issues) != 0 {
		t.Errorf("clean diagonal has doubles %+v", res.Issues)
	}
	// A square corner of a 1-pixel outline, and an L of three pixels on its own, are not doubles.
	if res := lint(sprite(t, box...), Options{}, RuleDoubles); len(res.Issues) != 0 {
		t.Errorf("box corners are doubles %+v", res.Issues)
	}
	if res := lint(sprite(t, ".....", ".K...", ".KK..", "....."), Options{}, RuleDoubles); len(res.Issues) != 0 {
		t.Errorf("a lone L is a double %+v", res.Issues)
	}
}

// staircase fills everything below a descending top edge whose steps have the given run lengths.
func staircase(runs []int) *image.NRGBA {
	w := 0
	for _, n := range runs {
		w += n
	}
	h := len(runs) + 2
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	x := 0
	for i, n := range runs {
		for ; n > 0; n-- {
			for y := i; y < h; y++ {
				img.SetNRGBA(x, y, testColors['K'])
			}
			x++
		}
	}
	return img
}

func TestJaggies(t *testing.T) {
	for _, tc := range []struct {
		runs   []int
		jaggy  bool
		reason string
	}{
		{[]int{2, 2, 2, 2, 2, 2}, false, "an even line"},
		{[]int{1, 2, 1, 2, 1, 2}, false, "a line alternating by one"},
		{[]int{2, 2, 1, 2, 2, 1, 2, 2, 1, 2}, false, "a digital line of slope 2:5"},
		{[]int{5, 4, 3, 2, 2, 1, 1}, false, "a curve"},
		{[]int{2, 1, 2, 1, 3, 1, 2}, true, "1-2-1-3"},
		{[]int{2, 2, 2, 1, 3, 2, 2}, true, "a short step before a long one"},
		{[]int{3, 1, 3, 3, 3}, true, "3-1-3"},
		{[]int{2, 1, 2, 2, 2, 2, 1, 2, 1, 2}, true, "streaks of 4 and 1 between the lone steps"},
	} {
		img := staircase(tc.runs)
		res := lint(img, Options{}, RuleJaggies)
		if got := len(res.Issues) > 0; got != tc.jaggy {
			t.Errorf("%s %v: jaggies %+v, want any: %v", tc.reason, tc.runs, res.Issues, tc.jaggy)
		}
		// The same staircase turned on its side is a steep line: the transposed views find it.
		side := image.NewNRGBA(image.Rect(0, 0, img.Rect.Dy(), img.Rect.Dx()))
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				side.SetNRGBA(y, x, img.NRGBAAt(x, y))
			}
		}
		if got := len(lint(side, Options{}, RuleJaggies).Issues) > 0; got != tc.jaggy {
			t.Errorf("%s %v on its side: jaggy %v, want %v", tc.reason, tc.runs, got, tc.jaggy)
		}
	}
	// A faint anti-aliased pixel on an even line is not part of its outline.
	faint := staircase([]int{2, 2, 2, 2, 2, 2})
	faint.SetNRGBA(3, 0, color.NRGBA{20, 20, 30, 100})
	if res := lint(faint, Options{}, RuleJaggies); len(res.Issues) != 0 {
		t.Errorf("a faint pixel makes jaggies %+v", res.Issues)
	}
	res := lint(staircase([]int{2, 2, 2, 1, 3, 2, 2}), Options{}, RuleJaggies)
	if len(res.Issues) == 0 || !strings.Contains(res.Issues[0].Message, "2-2-2-1-3-2-2") {
		t.Errorf("jaggy message lacks the steps: %+v", res.Issues)
	}
}

// noise is 1x art that changes colour at every column and row.
func noise(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	cols := []color.NRGBA{testColors['a'], testColors['b'], testColors['c']}
	for y := range n {
		for x := range n {
			img.SetNRGBA(x, y, cols[(x*2+y)%3])
		}
	}
	return img
}

func TestScaleAndMixels(t *testing.T) {
	for _, s := range []int{1, 2, 3} {
		res := lint(upscale(noise(12), float64(s)), Options{}, RuleMixels)
		if res.Scale != s || len(res.Issues) != 0 || res.Upscale != 0 {
			t.Errorf("%dx: scale %d, upscale %g, mixels %+v", s, res.Scale, res.Upscale, res.Issues)
		}
	}
	// A 2x sprite with one pixel drawn at 1x keeps its 2x scale and flags that pixel.
	img := upscale(sprite(t, box...), 2)
	img.SetNRGBA(5, 5, testColors['r'])
	res := lint(img, Options{}, RuleMixels)
	if res.Scale != 2 || len(res.Issues) != 1 || res.Issues[0].Severity != Error || res.Issues[0].Count != 1 || res.Issues[0].Pixels[0] != (Point{5, 5}) {
		t.Fatalf("mixed scale: scale %d, mixels %+v", res.Scale, res.Issues)
	}
	// A region drawn at 1x inside 3x art.
	img = upscale(noise(8), 3)
	for y := 9; y < 12; y++ {
		for x := 9; x < 12; x++ {
			img.SetNRGBA(x, y, testColors[".ar"[(x+y)%3]])
		}
	}
	res = lint(img, Options{}, RuleMixels)
	if res.Scale != 3 || len(res.Issues) == 0 {
		t.Fatalf("1x region in 3x art: scale %d, mixels %+v", res.Scale, res.Issues)
	}
	for _, is := range res.Issues {
		for _, m := range is.Marks {
			if !m.In(image.Rect(6, 6, 15, 15)) {
				t.Errorf("mixel mark %v far from the 1x region", m)
			}
		}
	}
	// A given scale is not detected, and the grid follows art that does not start at the corner.
	shifted := image.NewNRGBA(image.Rect(0, 0, 25, 25))
	big := upscale(noise(12), 2)
	for y := range 24 {
		for x := range 24 {
			shifted.SetNRGBA(x+1, y+1, big.NRGBAAt(x, y))
		}
	}
	res = lint(shifted, Options{Scale: 2}, RuleMixels)
	if res.ScaleDetected || res.Scale != 2 || len(res.Issues) != 0 {
		t.Errorf("-scale 2 on shifted 2x art: detected %v, mixels %+v", res.ScaleDetected, res.Issues)
	}
	// Upscaled by 1.5, art pixels are 1 or 2 image pixels wide.
	res = lint(upscale(noise(16), 1.5), Options{}, RuleMixels)
	if res.Scale != 1 || res.Upscale != 1.5 || len(res.Issues) != 1 || !strings.Contains(res.Issues[0].Message, "1.5x") {
		t.Errorf("1.5x: scale %d, upscale %g, mixels %+v", res.Scale, res.Upscale, res.Issues)
	}
	if res := lint(upscale(noise(16), 2.5), Options{}, RuleMixels); res.Upscale != 2.5 {
		t.Errorf("2.5x: upscale %g", res.Upscale)
	}
}

func TestAAEdges(t *testing.T) {
	semi := slices.Clone(box)
	semi[0] = "...h...."
	res := lint(sprite(t, semi...), Options{}, RuleAAEdges)
	if len(res.Issues) != 1 || res.Issues[0].X != 3 || res.Issues[0].Y != 0 || res.Issues[0].Severity != Warning {
		t.Fatalf("semi-transparent edge: %+v", res.Issues)
	}
	blended := slices.Clone(box)
	blended[1] = ".KKxxKK."
	res = lint(sprite(t, blended...), Options{}, RuleAAEdges)
	if len(res.Issues) != 1 || res.Issues[0].Count != 2 || !strings.Contains(res.Issues[0].Message, "#14141e") {
		t.Fatalf("outline blend: %+v", res.Issues)
	}
	// An outline pixel of a colour unrelated to the outline and the fill is a choice, not anti-aliasing.
	other := slices.Clone(box)
	other[1] = ".KKrrKK."
	if res := lint(sprite(t, other...), Options{}, RuleAAEdges); len(res.Issues) != 0 {
		t.Errorf("red outline pixels are anti-aliasing: %+v", res.Issues)
	}
	if res := lint(sprite(t, box...), Options{}, RuleAAEdges); len(res.Issues) != 0 {
		t.Errorf("hard box: %+v", res.Issues)
	}
}

// bands draws three shades with a band of width bw of the middle one, stepping one pixel right on each row.
func bands(t *testing.T, a, b, c byte, bw int, step bool) *image.NRGBA {
	rows := make([]string, 8)
	for y := range rows {
		start := 2
		if step {
			start += y
		}
		row := []byte(strings.Repeat(string(c), 16))
		for x := range start {
			row[x] = a
		}
		for x := start; x < start+bw; x++ {
			row[x] = b
		}
		rows[y] = string(row)
	}
	return sprite(t, rows...)
}

func TestBanding(t *testing.T) {
	// Every run inside these sprites is two pixels long, which also reads as 2x art, so the scale is given.
	one := Options{Scale: 1}
	res := lint(bands(t, 'a', 'b', 'c', 2, true), one, RuleBanding)
	if len(res.Issues) != 1 || res.Issues[0].Count != 16 || !strings.Contains(res.Issues[0].Message, "#6e50b4") {
		t.Fatalf("banding %+v, want one band of 16 pixels", res.Issues)
	}
	if res := lint(bands(t, 'a', 'b', 'c', 2, false), one, RuleBanding); len(res.Issues) != 0 {
		t.Errorf("a straight stripe is no stair-step: %+v", res.Issues)
	}
	if res := lint(bands(t, 'a', 'c', 'b', 2, true), one, RuleBanding); len(res.Issues) != 0 {
		t.Errorf("a band brighter than both sides is no ramp: %+v", res.Issues)
	}
	if res := lint(bands(t, 'a', 'b', 'c', 6, true), one, RuleBanding); len(res.Issues) != 0 {
		t.Errorf("a wide shade is no band: %+v", res.Issues)
	}
}

func TestPalette(t *testing.T) {
	flawed := slices.Clone(box)
	flawed[3] = ".KbrbbK."
	img := sprite(t, flawed...)
	pal := []color.RGBA{{20, 20, 30, 255}, {110, 80, 180, 255}}
	res := lint(img, Options{Palette: pal}, RulePalette)
	if len(res.Issues) != 1 || res.Issues[0].Severity != Error || !strings.Contains(res.Issues[0].Message, "#c82828 is not in the palette") || !strings.Contains(res.Issues[0].Message, "nearest palette colour is #6e50b4") {
		t.Fatalf("palette %+v", res.Issues)
	}
	if res := lint(img, Options{Palette: append(pal, color.RGBA{200, 40, 40, 255})}, RulePalette); len(res.Issues) != 0 {
		t.Errorf("full palette: %+v", res.Issues)
	}
	res = lint(img, Options{MaxColors: 2}, RulePalette)
	if len(res.Issues) != 1 || res.Issues[0].Count != 1 || res.Issues[0].X != 3 || res.Issues[0].Y != 3 {
		t.Fatalf("3 colours over a limit of 2 should mark the red pixel: %+v", res.Issues)
	}
	if res := lint(img, Options{MaxColors: 3}, RulePalette); len(res.Issues) != 0 {
		t.Errorf("3 colours within 3: %+v", res.Issues)
	}
	if res := lint(img, Options{}, RulePalette); len(res.Issues) != 0 {
		t.Errorf("no limit: %+v", res.Issues)
	}
}

func TestRulesAndDeterminism(t *testing.T) {
	if _, err := ParseRules("orphans,bogus"); err == nil {
		t.Error("an unknown rule was accepted")
	}
	got, err := ParseRules(" banding , palette ")
	if err != nil || !slices.Equal(got, []string{RulePalette, RuleBanding}) {
		t.Errorf("ParseRules = %v, %v", got, err)
	}
	if all, _ := ParseRules("all"); !slices.Equal(all, Rules) {
		t.Errorf("all = %v", all)
	}
	flawed := slices.Clone(box)
	flawed[3] = ".KbrbbK."
	flawed[0] = "...h...."
	a := lint(sprite(t, flawed...), Options{MaxColors: 2})
	b := lint(sprite(t, flawed...), Options{MaxColors: 2})
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs differ")
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("JSON differs")
	}
	for _, r := range Rules {
		if Describe(r) == "" {
			t.Errorf("rule %s has no description", r)
		}
		if _, ok := RuleColors[r]; !ok {
			t.Errorf("rule %s has no overlay colour", r)
		}
	}
	// Issues past the cap are counted, not listed.
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y += 2 {
		for x := 0; x < 40; x += 2 {
			img.SetNRGBA(x, y, testColors['r'])
		}
	}
	res := lint(img, Options{}, RuleOrphans)
	if len(res.Issues) != MaxIssuesPerRule || res.Omitted[RuleOrphans] != 400-MaxIssuesPerRule {
		t.Errorf("%d orphans listed, %d omitted", len(res.Issues), res.Omitted[RuleOrphans])
	}
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	b := sprite(t, box...)
	writePNG(t, filepath.Join(dir, "set", "b.png"), b)
	writePNG(t, filepath.Join(dir, "set", "sub", "a.png"), b)
	writePNG(t, filepath.Join(dir, "set", ".hidden", "c.png"), b)
	ims, err := Load(filepath.Join(dir, "set"), image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, im := range ims {
		files = append(files, filepath.ToSlash(strings.TrimPrefix(im.File, filepath.Join(dir, "set"))))
	}
	if !slices.Equal(files, []string{"/b.png", "/sub/a.png"}) {
		t.Errorf("directory gave %v", files)
	}

	// A 3x1 sheet of 8x7 cells with the middle one clear.
	sheet := image.NewNRGBA(image.Rect(0, 0, 24, 7))
	for y := range 7 {
		for x := range 8 {
			sheet.SetNRGBA(x, y, b.NRGBAAt(x, y))
			sheet.SetNRGBA(16+x, y, b.NRGBAAt(x, y))
		}
	}
	sheetPath := filepath.Join(dir, "sheet.png")
	writePNG(t, sheetPath, sheet)
	ims, err = Load(sheetPath, image.Pt(8, 7))
	if err != nil {
		t.Fatal(err)
	}
	if len(ims) != 1 || len(ims[0].Sprites) != 2 || ims[0].Sprites[1].Name != "cell 2,0" || ims[0].Sprites[1].Rect != image.Rect(16, 0, 24, 7) {
		t.Fatalf("cells %+v", ims[0].Sprites)
	}
	if _, err := Load(sheetPath, image.Pt(5, 7)); err == nil {
		t.Error("a sheet that is not whole cells was accepted")
	}

	atlasPath := filepath.Join(dir, "sheet.json")
	if err := os.WriteFile(atlasPath, []byte(`{"image":"sheet.png","frames":[{"name":"idle_0","x":0,"y":0,"w":8,"h":7},{"name":"idle_m","x":0,"y":0,"w":8,"h":7,"flipX":true},{"x":16,"y":0,"w":8,"h":7}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ims, err = Load(atlasPath, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if len(ims[0].Sprites) != 2 || ims[0].Sprites[0].Name != "idle_0" || ims[0].Sprites[1].Name != "frame 2" || ims[0].File != sheetPath {
		t.Fatalf("atlas frames %+v from %s", ims[0].Sprites, ims[0].File)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"image":"sheet.png","frames":[{"x":20,"y":0,"w":8,"h":7}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(bad, image.Point{}); err == nil {
		t.Error("a frame outside the image was accepted")
	}
}

func TestOverlay(t *testing.T) {
	flawed := slices.Clone(box)
	flawed[3] = ".KbrbbK."
	img := sprite(t, flawed...)
	res := lint(img, Options{}, RuleOrphans)
	out := Overlay(img, res.Issues, 4)
	if out.Rect != image.Rect(0, 0, 32, 28) {
		t.Fatalf("overlay %v", out.Rect)
	}
	red := RuleColors[RuleOrphans]
	if out.NRGBAAt(12, 12) != red || out.NRGBAAt(15, 15) != red {
		t.Error("the orphan's outline is not in the orphans colour")
	}
	if c := out.NRGBAAt(13, 13); c != (color.NRGBA{200, 40, 40, 255}) {
		t.Errorf("the orphan itself is %v inside its outline", c)
	}
	if c := out.NRGBAAt(0, 0); c != overlayChecker[0] {
		t.Errorf("clear pixel shows %v, not the checkerboard", c)
	}
}
