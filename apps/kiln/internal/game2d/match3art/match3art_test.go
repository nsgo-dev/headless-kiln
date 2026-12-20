package match3art

import (
	"bytes"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/match3"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

func defaultColors(t *testing.T, n int) []Color {
	t.Helper()
	c, err := DefaultColors(n)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func build(t *testing.T, o Options) *Set {
	t.Helper()
	s, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestSilhouettesDistinct holds every pair of silhouettes to overlap less than 90% (intersection over union) at 48 pixels, so the shape alone tells pieces apart.
func TestSilhouettesDistinct(t *testing.T) {
	const n = 48
	shapes := Shapes()
	if len(shapes) != MaxColors {
		t.Fatalf("%d shapes for %d colours", len(shapes), MaxColors)
	}
	masks := make([][]bool, len(shapes))
	for i, s := range shapes {
		masks[i] = make([]bool, n*n)
		area := 0
		for y := range n {
			for x := range n {
				if sdf(s, (float64(x)+0.5)/n*2-1, (float64(y)+0.5)/n*2-1) < 0 {
					masks[i][y*n+x] = true
					area++
				}
			}
		}
		if f := float64(area) / (n * n); f < 0.25 || f > 0.75 {
			t.Errorf("%s fills %.2f of its cell", s, f)
		}
		for k, in := range masks[i] {
			if in && (k%n == 0 || k%n == n-1 || k/n == 0 || k/n == n-1) {
				t.Errorf("%s touches the cell's edge", s)
				break
			}
		}
	}
	for i := range shapes {
		for j := i + 1; j < len(shapes); j++ {
			inter, union := 0, 0
			for k := range masks[i] {
				if masks[i][k] && masks[j][k] {
					inter++
				}
				if masks[i][k] || masks[j][k] {
					union++
				}
			}
			if iou := float64(inter) / float64(union); iou >= 0.9 {
				t.Errorf("%s and %s overlap %.3f", shapes[i], shapes[j], iou)
			}
		}
	}
}

// TestNamesAreMatch3Tokens holds the kinds to match3's constants and every still piece's frame name to the layout token match3 reads as that very piece.
func TestNamesAreMatch3Tokens(t *testing.T) {
	if !reflect.DeepEqual(BlockerKinds, []match3.BlockerKind{"jelly", "ice", "chain", "crate"}) {
		t.Errorf("blocker kinds %v", BlockerKinds)
	}
	if !reflect.DeepEqual(SpecialKinds, []match3.SpecialKind{"line_h", "line_v", "area", "color"}) {
		t.Errorf("special kinds %v", SpecialKinds)
	}
	colors := defaultColors(t, 6)
	s := build(t, Options{Colors: colors, Style: StyleFlat, Size: 8})
	var pieces []Frame
	for _, f := range s.Frames {
		if f.Piece != nil && f.Animation == "" {
			pieces = append(pieces, f)
		}
	}
	if len(pieces) != 6*4+2 {
		t.Fatalf("%d still pieces", len(pieces))
	}
	names := make([]string, len(pieces))
	for i, f := range pieces {
		names[i] = f.Name
	}
	level := match3.Level{
		Version: 1, Width: len(pieces), Height: 3, Moves: 1, Goals: []match3.GoalDoc{{Kind: match3.GoalScore, Target: 1}},
		Layout: []string{strings.Join(names, " "), strings.Repeat("? ", len(pieces)), strings.Repeat("? ", len(pieces))},
	}
	for _, c := range colors {
		level.Colors = append(level.Colors, c.Name)
	}
	b, err := match3.NewBoard(level, random.New(1))
	if err != nil {
		t.Fatalf("match3 refuses the frame names as layout tokens: %v", err)
	}
	for x, f := range pieces {
		if got := b.PieceAt(match3.Point{X: x}); got != *f.Piece {
			t.Errorf("%s: match3 reads %+v, the frame draws %+v", f.Name, got, *f.Piece)
		}
		if s.PieceName(*f.Piece) != f.Name {
			t.Errorf("PieceName(%+v) = %q, want %q", *f.Piece, s.PieceName(*f.Piece), f.Name)
		}
	}
	for _, k := range BlockerKinds {
		for hp := 1; hp <= DefaultStages; hp++ {
			name := s.BlockerName(k, hp)
			if _, ok := s.Image(name); !ok || name != string(k)+":"+string(rune('0'+hp)) {
				t.Errorf("no frame %s", name)
			}
		}
		if s.BlockerName(k, 7) != string(k)+":3" {
			t.Errorf("hit points beyond the stages draw %s", s.BlockerName(k, 7))
		}
	}
}

func TestDistinguish(t *testing.T) {
	reports, confused := Distinguish(defaultColors(t, 6), 40)
	if len(confused) != 0 || len(reports) != 4 {
		t.Errorf("the default colours: %+v %+v", reports, confused)
	}
	for _, r := range reports {
		if r.Distance < 55 {
			t.Errorf("default colours closest under %s: %+v", r.Vision, r)
		}
	}
	all := defaultColors(t, MaxColors)
	if _, c := Distinguish(all, 46); len(c) != 0 {
		t.Errorf("all the colours: %+v", c)
	}

	// Brick red and olive green differ to the eye but are nearly one colour to a deuteranope.
	entries, err := colora11y.ParsePalette("brick=#b5452f,olive=6f8a2a,#3366cc")
	if err != nil {
		t.Fatal(err)
	}
	bad, err := WithPalette(defaultColors(t, 3), entries)
	if err != nil {
		t.Fatal(err)
	}
	_, confused = Distinguish(bad, 40)
	if len(confused) != 1 {
		t.Fatalf("confusions %+v", confused)
	}
	c := confused[0]
	if c.Vision != a11y.VisionDeuteranopia.String() || c.A != "brick" || c.B != "olive" || !c.ShapesDiffer || c.Distance >= 40 || c.ShapeA != ShapeCircle {
		t.Errorf("confusion %+v", c)
	}
	if bad[2].Name != "yellow" || bad[2].Hex != "#3366cc" {
		t.Errorf("an unnamed entry keeps its colour's name: %+v", bad[2])
	}
}

func TestNamedColors(t *testing.T) {
	c, err := NamedColors([]string{"ruby", "blue", "red", "x"})
	if err != nil {
		t.Fatal(err)
	}
	got := []Shape{c[0].Shape, c[1].Shape, c[2].Shape, c[3].Shape}
	if want := []Shape{ShapeSquare, ShapeDiamond, ShapeCircle, ShapeStar}; !reflect.DeepEqual(got, want) || c[2].Hex != "#d72d2d" || c[3].ID != 4 {
		t.Errorf("named colours %+v", c)
	}
	if _, err := WithPalette(c, []colora11y.PaletteEntry{{Name: "a:b"}, {}, {}, {}}); err == nil {
		t.Error("a colour name with ':' was accepted")
	}
}

func TestAtlasLoads(t *testing.T) {
	s := build(t, Options{Colors: defaultColors(t, 3), Style: StylePixel, Size: 16, PopFrames: 3, HintFrames: 4, PopMS: 40, HintMS: 80})
	sheet, meta, err := s.Sheet("matchset.png", 0)
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{URI: "asset:matchset.png"}, meta)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the atlas: %v", err)
	}
	pieces := 3*4 + 2
	if want := pieces + 4*DefaultStages + pieces*(3+4); len(atlas.Frames) != want || len(s.Frames) != want {
		t.Errorf("%d frames, want %d", len(atlas.Frames), want)
	}
	if len(atlas.Animations) != 2*pieces {
		t.Errorf("%d animations", len(atlas.Animations))
	}
	pop, hint := atlas.Animations["red:line_v:pop"], atlas.Animations["special:color:hint"]
	if pop.Loop || len(pop.Frames) != 3 || pop.Frames[0].Frame.Name != "red:line_v:pop:1" || pop.Frames[0].Duration.Milliseconds() != 40 {
		t.Errorf("pop %+v", pop)
	}
	if !hint.Loop || len(hint.Frames) != 4 || hint.Frames[3].Duration.Milliseconds() != 80 {
		t.Errorf("hint %+v", hint)
	}
	f := atlas.Frames["crate:2"]
	if f.W != 16 || f.H != 16 || f.PivotX != 8 || int(f.X)+16 > sheet.Rect.Dx() {
		t.Errorf("crate:2 %+v", f)
	}
	again, _, _ := build(t, Options{Colors: defaultColors(t, 3), Style: StylePixel, Size: 16, PopFrames: 3, HintFrames: 4, PopMS: 40, HintMS: 80}).Sheet("matchset.png", 0)
	if !bytes.Equal(sheet.Pix, again.Pix) {
		t.Error("two builds differ")
	}
}

// TestAnimationsChange holds that a pop ends cleared and a hint pulses back to the still piece.
func TestAnimationsChange(t *testing.T) {
	s := build(t, Options{Colors: defaultColors(t, 3), Style: StyleFlat, Size: 24, PopFrames: 6, HintFrames: 8, PopMS: 40, HintMS: 80})
	alpha := func(img *image.NRGBA) (sum int) {
		for i := 3; i < len(img.Pix); i += 4 {
			sum += int(img.Pix[i])
		}
		return sum
	}
	still, _ := s.Image("yellow")
	first, _ := s.Image("yellow:pop:1")
	last, _ := s.Image("yellow:pop:6")
	if alpha(last) >= alpha(still)/4 || bytes.Equal(first.Pix, last.Pix) {
		t.Errorf("pop alpha %d of %d at the end", alpha(last), alpha(still))
	}
	h1, _ := s.Image("yellow:hint:1")
	h5, _ := s.Image("yellow:hint:5")
	if !bytes.Equal(h1.Pix, still.Pix) || alpha(h5) <= alpha(still) {
		t.Errorf("hint pulse: start equal %v, peak alpha %d vs %d", bytes.Equal(h1.Pix, still.Pix), alpha(h5), alpha(still))
	}
}

func TestBuildRefuses(t *testing.T) {
	c := defaultColors(t, 3)
	for _, o := range []Options{
		{Colors: c[:2], Style: StyleFlat, Size: 16},
		{Colors: c, Style: "vector", Size: 16},
		{Colors: c, Style: StyleFlat, Size: 4},
		{Colors: c, Style: StyleFlat, Size: 16, PopFrames: 1, PopMS: 40},
		{Colors: c, Style: StyleFlat, Size: 16, HintFrames: 4},
		{Colors: c, Style: StyleFlat, Size: 16, Stages: map[match3.BlockerKind]int{match3.BlockerIce: MaxStages + 1}},
	} {
		if _, err := Build(o); err == nil {
			t.Errorf("Build(%+v) succeeded", o)
		}
	}
	dup, _ := WithPalette(c, []colora11y.PaletteEntry{{Name: "ice"}, {Name: "ice"}, {}})
	if dup != nil {
		t.Error("two colours of one name were accepted")
	}
}

func readLevel(t *testing.T) match3.Level {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "cavern.level.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := match3.ParseLevel(data)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestPlaytestDeterministic(t *testing.T) {
	level := readLevel(t)
	o := PlayOptions{Trials: 12, Seed: 7, Policy: "goal"}
	a, err := Playtest(level, o)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Playtest(level, o)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("same seed, two reports:\n%+v\n%+v", a, b)
	}
	if a.Trials != 12 || a.Moves != 18 || a.WinRate != float64(a.Wins)/12 || a.MeanGoalProgress <= 0 || a.MeanGoalProgress > 1 || a.MeanMovesUsed <= 0 {
		t.Errorf("report %+v", a)
	}
	if a.Wins > 0 && (a.MeanMovesLeft < 0 || a.MeanMovesLeft >= 18) {
		t.Errorf("moves left %v", a.MeanMovesLeft)
	}
	r, _ := Playtest(level, PlayOptions{Trials: 12, Seed: 7, Policy: "random"})
	if reflect.DeepEqual(a, r) {
		t.Error("the random policy played as the goal policy")
	}
	if _, err := Playtest(level, PlayOptions{Trials: 1, Policy: "greedy"}); err == nil {
		t.Error("an unknown policy was accepted")
	}
}

func TestPreview(t *testing.T) {
	colors := defaultColors(t, 5)
	s := build(t, Options{Colors: colors, Style: StyleFlat, Size: 16, HintFrames: 4, HintMS: 80})
	level := SampleLevel(colors, 3)
	b, err := match3.NewBoard(level, random.New(3))
	if err != nil {
		t.Fatalf("the sample level: %v", err)
	}
	img, missing, err := Preview(b, s, 16, true)
	if err != nil || len(missing) != 0 {
		t.Fatalf("preview: %v, missing %v", err, missing)
	}
	if img.Rect.Dx() != 8*16+16 || img.Rect.Dy() != 8*16+16 {
		t.Errorf("preview %v", img.Rect)
	}
	again, _, _ := Preview(b, s, 16, true)
	if !bytes.Equal(img.Pix, again.Pix) {
		t.Error("two previews differ")
	}
	small, _, err := Preview(b, s, 8, false)
	if err != nil || small.Rect.Dx() != 8*8+8 {
		t.Errorf("scaled preview %v %v", err, small.Rect)
	}

	// A level of another rule set may name a special the set has no frame for.
	odd := readLevel(t)
	odd.Layout = []string{". ? ? ? ? .", "? red:rocket ? ? ? ?", "? ? ? ? ? ?", "? ? ? ? ? ?", "? ? ? ? ? ?", ". ? ? ? ? ."}
	ob, err := match3.NewBoard(odd, random.New(1))
	if err != nil {
		t.Fatal(err)
	}
	named, _ := NamedColors(odd.Colors)
	oddSet := build(t, Options{Colors: named, Style: StyleFlat, Size: 8})
	if _, missing, _ := Preview(ob, oddSet, 8, false); !slices.Equal(missing, []string{"red:rocket"}) {
		t.Errorf("missing %v", missing)
	}
}

// TestGolden holds a strip of a piece, a striped special, the colour bomb and a two-hit ice block in each style.
func TestGolden(t *testing.T) {
	colors := defaultColors(t, 6)
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for row, style := range Styles {
		s := build(t, Options{Colors: colors, Style: style, Size: 16})
		for i, name := range []string{"red", "blue:line_h", "special:color", "ice:2"} {
			src, _ := s.Image(name)
			draw.Draw(img, image.Rect(i*16, row*16, i*16+16, row*16+16), src, image.Point{}, draw.Src)
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "pieces.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}
