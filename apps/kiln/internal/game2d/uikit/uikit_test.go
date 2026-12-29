package uikit

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

var update = flag.Bool("update", false, "rewrite the text goldens")

func testKit(t *testing.T, style string, scales ...int) *Kit {
	t.Helper()
	k, err := Generate(Options{Style: style, Scales: scales})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func testGUID(file string, data []byte) (string, error) {
	return "0123456789abcdef0123456789abcdef", nil
}

// TestStretchMatchesDrawnBox holds the 9-slice borders: every effect must fade out inside them, so stretching a sprite by its borders, as engines do, gives the box drawn directly at the larger size, and the corners stay the sprite's own pixels.
func TestStretchMatchesDrawnBox(t *testing.T) {
	for _, style := range Styles {
		k := testKit(t, style, 1, 2)
		for _, a := range k.Atlases {
			for _, s := range k.Sprites {
				if s.Icon {
					continue
				}
				t.Run(fmt.Sprintf("%s/%s@%d", style, s.Name, a.Scale), func(t *testing.T) {
					w, h := s.Width+37, s.Height+23
					src := a.Sprites[s.Name]
					bd := s.scaledBorder(a.Scale)
					opts := mediatexpack.DefaultTex9SliceOptions()
					opts.Width, opts.Height = w*a.Scale, h*a.Scale
					opts.Left, opts.Top, opts.Right, opts.Bottom = bd[0], bd[1], bd[2], bd[3]
					opts.LeftSet, opts.TopSet, opts.RightSet, opts.BottomSet = true, true, true, true
					stretched, _, err := mediatexpack.Tex9Slice(src, opts)
					if err != nil {
						t.Fatal(err)
					}
					drawn, err := k.RenderStretched(s.Name, w, h, a.Scale)
					if err != nil {
						t.Fatal(err)
					}
					worst, at := 0, image.Point{}
					for y := range drawn.Rect.Dy() {
						for x := range drawn.Rect.Dx() {
							o := drawn.PixOffset(x, y)
							for c := range 4 {
								if d := absInt(int(drawn.Pix[o+c]) - int(stretched.Pix[o+c])); d > worst {
									worst, at = d, image.Pt(x, y)
								}
							}
						}
					}
					if worst > 1 {
						t.Errorf("stretched sprite differs from the drawn box by %d at %v: an effect reaches past the borders %v", worst, at, s.Border)
					}
					// The four corners are the sprite's own pixels.
					sw, sh := src.Rect.Dx(), src.Rect.Dy()
					for _, c := range []struct{ sx, sy, dx, dy, cw, ch int }{
						{0, 0, 0, 0, bd[0], bd[1]},
						{sw - bd[2], 0, opts.Width - bd[2], 0, bd[2], bd[1]},
						{0, sh - bd[3], 0, opts.Height - bd[3], bd[0], bd[3]},
						{sw - bd[2], sh - bd[3], opts.Width - bd[2], opts.Height - bd[3], bd[2], bd[3]},
					} {
						for y := range c.ch {
							for x := range c.cw {
								if src.NRGBAAt(c.sx+x, c.sy+y) != stretched.NRGBAAt(c.dx+x, c.dy+y) || src.NRGBAAt(c.sx+x, c.sy+y) != drawn.NRGBAAt(c.dx+x, c.dy+y) {
									t.Fatalf("corner pixel (%d, %d) of the sprite changed when stretched", c.sx+x, c.sy+y)
								}
							}
						}
					}
				})
			}
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TestEveryWidgetStateInAtlas checks that every widget part has a sprite in each of its states, packed without overlap inside the atlas with the sprite's own pixels, and that NSGo Game's sprite.LoadAtlas reads the atlas JSON with every 9-slice sprite's insets.
func TestEveryWidgetStateInAtlas(t *testing.T) {
	for _, style := range Styles {
		k := testKit(t, style, 1, 2)
		var want []string
		for _, w := range Widgets {
			for _, p := range widgetParts[w] {
				for _, st := range p.states {
					want = append(want, SpriteName(w, p.part, st))
				}
			}
			if slices.Contains(ringWidgets, w) {
				want = append(want, SpriteName(w, ringPart, ""))
			}
		}
		var got []string
		for _, s := range k.Sprites {
			got = append(got, s.Name)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s sprites\n got %v\nwant %v", style, got, want)
		}
		for i := range k.Atlases {
			a := &k.Atlases[i]
			bounds := a.Image.Bounds()
			var rects []image.Rectangle
			for _, s := range k.Sprites {
				f, ok := a.Frames[s.Name]
				if !ok {
					t.Fatalf("%s@%d: %s is not in the atlas", style, a.Scale, s.Name)
				}
				r := image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)
				if !r.In(bounds) || f.W != s.Width*a.Scale || f.H != s.Height*a.Scale {
					t.Fatalf("%s@%d: %s frame %v in atlas %v, sprite %dx%d", style, a.Scale, s.Name, r, bounds, s.Width, s.Height)
				}
				for _, o := range rects {
					if o.Overlaps(r) {
						t.Fatalf("%s@%d: %s overlaps another frame", style, a.Scale, s.Name)
					}
				}
				rects = append(rects, r)
				img := a.Sprites[s.Name]
				for y := range f.H {
					if !bytes.Equal(a.Image.Pix[a.Image.PixOffset(f.X, f.Y+y):a.Image.PixOffset(f.X+f.W, f.Y+y)], img.Pix[img.PixOffset(0, y):img.PixOffset(f.W, y)]) {
						t.Fatalf("%s@%d: %s row %d differs from the sprite", style, a.Scale, s.Name, y)
					}
				}
			}
			data, err := k.AtlasJSON(a, "atlas.png")
			if err != nil {
				t.Fatal(err)
			}
			png, err := encodePNG(a.Image)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
			if err != nil {
				t.Fatalf("%s@%d: sprite.LoadAtlas: %v", style, a.Scale, err)
			}
			for _, s := range k.Sprites {
				fr, ok := loaded.Frames[s.Name]
				if !ok || fr.W != float32(s.Width) || fr.H != float32(s.Height) {
					t.Fatalf("%s@%d: loaded frame %s = %+v, want %dx%d points", style, a.Scale, s.Name, fr, s.Width, s.Height)
				}
				in, ok := loaded.Slices[s.Name]
				if s.Icon {
					if ok {
						t.Errorf("%s: icon %s has nine-slice insets", style, s.Name)
					}
					continue
				}
				if want := (sprite.Insets{Left: float32(s.Border[0]), Top: float32(s.Border[1]), Right: float32(s.Border[2]), Bottom: float32(s.Border[3])}); in != want {
					t.Errorf("%s@%d: %s insets %+v, want %+v", style, a.Scale, s.Name, in, want)
				}
			}
		}
	}
}

// TestPreviewBarsHoldTheirFill checks that the preview draws every progress fill inside its bar's background, since a 9-slice sprite never shrinks below its borders.
func TestPreviewBarsHoldTheirFill(t *testing.T) {
	for _, style := range Styles {
		k := testKit(t, style, 1, 2)
		for i := range k.Atlases {
			p := &previewer{k: k, a: &k.Atlases[i], s: float64(k.Atlases[i].Scale)}
			rect := func(name string, w float64) image.Rectangle {
				s, ok := k.Sprite(name)
				if !ok {
					t.Fatalf("%s: no sprite %s", style, name)
				}
				return p.rect(s, 100, 318, w, previewBarH)
			}
			bg := rect("progress_bg_normal", 200)
			for _, name := range []string{"progress_fill_normal", "progress_fill_danger_normal"} {
				if fill := rect(name, 140); !fill.In(bg) {
					t.Errorf("%s@%d: %s is drawn at %v, outside its background's %v", style, p.a.Scale, name, fill, bg)
				}
			}
		}
	}
}

// TestFilterWidgetsAndStates keeps a part's states that -states asks for, static parts always, and the focus ring only with the focused state.
func TestFilterWidgetsAndStates(t *testing.T) {
	k, err := Generate(Options{Style: "flat", Widgets: []string{"button", "panel", "scrollbar"}, States: []string{"normal", "hover"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range k.Sprites {
		got = append(got, s.Name)
	}
	want := []string{"button_normal", "button_hover", "panel_normal", "scrollbar_track_normal", "scrollbar_thumb_normal", "scrollbar_thumb_hover"}
	if !slices.Equal(got, want) {
		t.Errorf("sprites %v, want %v", got, want)
	}
}

var godotSub = regexp.MustCompile(`(?m)^\[sub_resource type="(\w+)" id="(\w+)"\]$`)
var godotRef = regexp.MustCompile(`SubResource\("(\w+)"\)`)
var godotRegion = regexp.MustCompile(`(?:region_rect|region) = Rect2\((\d+), (\d+), (\d+), (\d+)\)`)

// TestGodotTheme parses the Theme .tres: every SubResource it assigns is defined, load_steps counts the resources, each style box's region and texture margins are its sprite's frame and borders at the atlas's scale, and a small theme matches its golden.
func TestGodotTheme(t *testing.T) {
	for _, style := range Styles {
		k := testKit(t, style, 2)
		a := &k.Atlases[0]
		tres := string(k.godotTheme(a, "atlas@2x.png"))
		if !strings.HasPrefix(tres, "[gd_resource type=\"Theme\" load_steps=") || !strings.Contains(tres, "[ext_resource type=\"Texture2D\" path=\"atlas@2x.png\" id=\"1_atlas\"]") {
			t.Fatalf("%s: header:\n%s", style, tres[:200])
		}
		subs := godotSub.FindAllStringSubmatch(tres, -1)
		defined := map[string]string{}
		for _, m := range subs {
			defined[m[2]] = m[1]
		}
		if want := fmt.Sprintf("load_steps=%d ", len(subs)+2); !strings.Contains(tres, want) {
			t.Errorf("%s: want %s for %d sub-resources", style, want, len(subs))
		}
		_, res, ok := strings.Cut(tres, "[resource]\n")
		if !ok {
			t.Fatalf("%s: no [resource] section", style)
		}
		for _, m := range godotRef.FindAllStringSubmatch(res, -1) {
			if _, ok := defined[m[1]]; !ok {
				t.Errorf("%s: %s is not defined", style, m[1])
			}
		}
		for _, item := range []string{"Button/styles/normal", "Button/styles/focus", "HSlider/icons/grabber", "CheckBox/icons/checked", "CheckButton/icons/unchecked", "ProgressBar/styles/fill", "VScrollBar/styles/grabber_pressed", "TabBar/styles/tab_selected", "TooltipPanel/styles/panel", "LineEdit/styles/read_only", "Button/colors/font_color"} {
			if !strings.Contains(res, item+" = ") {
				t.Errorf("%s: theme sets no %s", style, item)
			}
		}
		blocks := strings.Split(tres, "[sub_resource ")
		for _, blk := range blocks[1:] {
			id := strings.Split(strings.Split(blk, "id=\"")[1], "\"")[0]
			_, name, _ := strings.Cut(id, "_")
			s, ok := k.Sprite(name)
			if !ok {
				t.Fatalf("%s: %s names no sprite", style, id)
			}
			m := godotRegion.FindStringSubmatch(blk)
			f := a.Frames[name]
			if m == nil || m[1] != strconv.Itoa(f.X) || m[2] != strconv.Itoa(f.Y) || m[3] != strconv.Itoa(f.W) || m[4] != strconv.Itoa(f.H) {
				t.Errorf("%s: %s region %v, frame %+v", style, id, m, f)
			}
			if s.Icon {
				continue
			}
			for i, side := range []string{"left", "top", "right", "bottom"} {
				if want := fmt.Sprintf("texture_margin_%s = %s\n", side, godotFloat(float64(s.Border[i]*2))); !strings.Contains(blk, want) {
					t.Errorf("%s: %s lacks %q", style, id, want)
				}
			}
		}
	}
	k, err := Generate(Options{Style: "flat", Widgets: []string{"button", "checkbox"}, States: []string{"normal", "pressed", "focused"}})
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, filepath.Join("testdata", "flat-button.theme.tres"), k.godotTheme(&k.Atlases[0], "flat.png"))
}

func checkGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden; run with -update after checking it:\n%s", path, got)
	}
}

var unitySprite = regexp.MustCompile(`(?m)^      name: (\w+)\n      rect:\n        serializedVersion: 2\n        x: (\d+)\n        y: (\d+)\n        width: (\d+)\n        height: (\d+)\n      alignment: 0\n      pivot: \{x: 0.5, y: 0.5\}\n      border: \{x: (\d+), y: (\d+), z: (\d+), w: (\d+)\}\n`)

// TestUnityMeta checks each sprite's rect, measured from the texture's bottom left, and its border in Unity's order: left, bottom, right, top.
func TestUnityMeta(t *testing.T) {
	k := testKit(t, "fantasy", 2)
	a := &k.Atlases[0]
	meta := string(k.UnityMeta(a, "0123456789abcdef0123456789abcdef"))
	for _, want := range []string{"guid: 0123456789abcdef0123456789abcdef\n", "  spriteMode: 2\n", "  textureType: 8\n", "  spritePixelsToUnits: 200\n", "    enableMipMap: 0\n"} {
		if !strings.Contains(meta, want) {
			t.Errorf("meta lacks %q", want)
		}
	}
	ms := unitySprite.FindAllStringSubmatch(meta, -1)
	if len(ms) != len(k.Sprites) {
		t.Fatalf("%d sprite entries, want %d", len(ms), len(k.Sprites))
	}
	texH := a.Image.Bounds().Dy()
	asymmetric := false
	for _, m := range ms {
		s, ok := k.Sprite(m[1])
		if !ok {
			t.Fatalf("entry %s names no sprite", m[1])
		}
		f := a.Frames[s.Name]
		n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
		if n(2) != f.X || n(3) != texH-f.Y-f.H || n(4) != f.W || n(5) != f.H {
			t.Errorf("%s rect %v, frame %+v in a %d-high texture", s.Name, m[2:6], f, texH)
		}
		bd := s.scaledBorder(2)
		if n(6) != bd[0] || n(7) != bd[3] || n(8) != bd[2] || n(9) != bd[1] {
			t.Errorf("%s border {x: %s, y: %s, z: %s, w: %s}, want left %d, bottom %d, right %d, top %d", s.Name, m[6], m[7], m[8], m[9], bd[0], bd[3], bd[2], bd[1])
		}
		asymmetric = asymmetric || bd[1] != bd[3]
		if !strings.Contains(meta, fmt.Sprintf("      %s: %d\n", s.Name, unityInternalID(s.Name))) {
			t.Errorf("nameFileIdTable lacks %s", s.Name)
		}
	}
	if !asymmetric {
		t.Error("no sprite has different top and bottom borders, so the order is untested")
	}
}

// TestNSGoTheme parses the theme with NSGo Game's own parser and checks that every image box names a written sprite whose sidecar holds its insets.
func TestNSGoTheme(t *testing.T) {
	k := testKit(t, "scifi", 1, 2)
	files, err := k.Files("scifi", Engines, "ui/kit", testGUID)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]byte{}
	for _, f := range files {
		byName[f.Name] = f.Data
	}
	theme, err := resource.ParseAs[*resource.Theme](byName["scifi.theme.yaml"])
	if err != nil {
		t.Fatalf("parse theme: %v\n%s", err, byName["scifi.theme.yaml"])
	}
	for _, typ := range []string{"button", "panel", "text_field", "progress_bar", "label"} {
		if _, ok := theme.Types[typ]; !ok {
			t.Errorf("theme does not style %s", typ)
		}
	}
	if theme.Types["button"].Focus == nil || theme.Types["button"].Focus.Box != "button_focusring" {
		t.Errorf("button focus %+v", theme.Types["button"].Focus)
	}
	if _, ok := theme.Variations["tab"]; !ok {
		t.Error("no tab variation")
	}
	// Sliders, toggles, progress fills and scrollbars draw their sprites as theme parts, which resource.Theme reads since NSGo Game 4105.
	wantParts := map[string]map[string]string{
		"slider":       {"track": "slider_track_normal", "fill": "slider_fill_normal", "thumb": "slider_thumb_normal"},
		"progress_bar": {"fill": "progress_fill_normal"},
		"scrollbar":    {"track": "scrollbar_track_normal", "thumb": "scrollbar_thumb_normal"},
		"toggle":       {"track": "checkbox_off_normal", "check": "checkbox_on_normal"},
	}
	for typ, want := range wantParts {
		for part, box := range want {
			if got := theme.Types[typ].Parts[part].Normal; got != box {
				t.Errorf("%s %s part %q, want %q", typ, part, got, box)
			}
		}
	}
	if db := theme.Variations["danger_bar"]; db.Base != "progress_bar" || db.Parts["fill"].Normal != "progress_fill_danger_normal" {
		t.Errorf("danger_bar variation %+v", db)
	}
	sw := theme.Variations["switch"]
	if sw.Base != "toggle" || sw.Parts["track"].Pressed != "toggle_off_pressed" || sw.Parts["check"].Normal != "toggle_on_normal" || theme.StyleBoxes[sw.Parts["knob"].Normal].Kind != "flat" {
		t.Errorf("switch variation %+v", sw)
	}
	for name, box := range theme.StyleBoxes {
		if name == noKnob {
			continue
		}
		file, ok := strings.CutPrefix(box.Image, "ui/kit/")
		if !ok || byName[file] == nil {
			t.Errorf("box %s names %s, which is not written", name, box.Image)
			continue
		}
		side, err := importsettings.Parse(byName[file+importsettings.Suffix])
		if err != nil {
			t.Fatalf("%s sidecar: %v", file, err)
		}
		s, _ := k.Sprite(name)
		if s.Icon {
			if side.Image.NineSlice != nil {
				t.Errorf("icon %s has insets %+v", name, side.Image.NineSlice)
			}
			continue
		}
		if ns := side.Image.NineSlice; ns == nil || ns.Left != s.Border[0] || ns.Top != s.Border[1] || ns.Right != s.Border[2] || ns.Bottom != s.Border[3] {
			t.Errorf("%s sidecar insets %+v, borders %v", name, side.Image.NineSlice, s.Border)
		}
	}
	var slate slateDoc
	if err := json.Unmarshal(byName["scifi.slate.json"], &slate); err != nil {
		t.Fatal(err)
	}
	if slate.Scale != 2 || len(slate.Brushes) != len(k.Sprites) {
		t.Fatalf("slate scale %d with %d brushes", slate.Scale, len(slate.Brushes))
	}
	for _, br := range slate.Brushes {
		s, _ := k.Sprite(br.Name)
		if byName[br.Texture] == nil || br.ImageSize != [2]int{s.Width, s.Height} {
			t.Errorf("brush %+v", br)
		}
		if !s.Icon && (br.DrawAs != "Box" || br.Margin[3] != frac(s.Border[3], s.Height)) {
			t.Errorf("brush %s margin %v, borders %v", br.Name, br.Margin, s.Border)
		}
		if !strings.Contains(string(byName["scifi_slate.py"]), fmt.Sprintf("(%q, %q,", br.Name, br.Texture)) {
			t.Errorf("script lacks %s", br.Name)
		}
	}
}

// TestDeterministic generates a kit twice and expects every file byte for byte.
func TestDeterministic(t *testing.T) {
	gen := func() []File {
		k, err := Generate(Options{Style: "bevel", Scales: []int{1, 2}})
		if err != nil {
			t.Fatal(err)
		}
		files, err := k.Files("kit", Engines, "", testGUID)
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	a, b := gen(), gen()
	if len(a) != len(b) {
		t.Fatalf("%d files, then %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Name != b[i].Name || !bytes.Equal(a[i].Data, b[i].Data) {
			t.Errorf("%s differs between runs", a[i].Name)
		}
	}
}

// TestPalette fills the roles a palette leaves out with the style's and picks readable text on the accent.
func TestPalette(t *testing.T) {
	pal, err := ParsePaletteColors("#ffd400, 101820")
	if err != nil {
		t.Fatal(err)
	}
	k, err := Generate(Options{Style: "flat", Palette: pal, Widgets: []string{"button"}})
	if err != nil {
		t.Fatal(err)
	}
	def := newColors("flat", nil)
	if k.Colors.Accent != "#ffd400" || k.Colors.Surface != "#101820" || k.Colors.Text != def.text.Hex() || k.Colors.Trim != def.trim.Hex() {
		t.Errorf("colours %+v", k.Colors)
	}
	if on := parseHex(k.Colors.OnAccent); on.luminance() > 0.2 {
		t.Errorf("text on a yellow accent is %s, want dark", k.Colors.OnAccent)
	}
	for _, bad := range []string{"#12345", "red", "#000000,#111111,#222222,#333333,#444444"} {
		if _, err := ParsePaletteColors(bad); err == nil {
			t.Errorf("ParsePaletteColors(%q) succeeded", bad)
		}
	}
	if _, err := ParseScales("1,9"); err == nil {
		t.Error("scale 9 accepted")
	}
	if s, err := ParseScales("2x, 1"); err != nil || !slices.Equal(s, []int{1, 2}) {
		t.Errorf("ParseScales = %v, %v", s, err)
	}
}

// TestButtonGolden holds each style's normal button, stretched to 64x36, to a tolerant pixel golden.
func TestButtonGolden(t *testing.T) {
	for _, style := range Styles {
		k := testKit(t, style, 1)
		img, err := k.RenderStretched("button_normal", 64, 36, 1)
		if err != nil {
			t.Fatal(err)
		}
		gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "button-"+style+".png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
	}
}
