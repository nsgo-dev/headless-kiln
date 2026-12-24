package touchkit

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

var phoneSafe = Insets{Left: 47, Right: 47, Bottom: 21}

func defaultLayoutOptions() LayoutOptions {
	return LayoutOptions{Reference: input.TouchSize{Width: DefaultReferenceWidth, Height: DefaultReferenceHeight}, MaxScale: DefaultMaxScale, IdleAfter: DefaultIdleAfter, IdleAlpha: DefaultIdleAlpha}
}

func presetLayout(t *testing.T, preset string, mirrored bool) input.TouchLayout {
	t.Helper()
	list, ok := PresetControls(preset)
	if !ok {
		t.Fatalf("no preset %q", preset)
	}
	items, err := ParseControls(list)
	if err != nil {
		t.Fatal(err)
	}
	o := defaultLayoutOptions()
	o.Mirrored = mirrored
	l, err := Layout(items, o)
	if err != nil {
		t.Fatalf("%s: %v", preset, err)
	}
	return l
}

func drawOptions(scales ...int) DrawOptions {
	return DrawOptions{Style: StyleGlass, FG: DefaultFG, BG: DefaultBG, Accent: DefaultAccent, Scales: scales}
}

// TestPresetLayoutsRoundTripThroughNSGoGame encodes every preset, plain and mirrored, with NSGo Game's EncodeTouchLayout, parses it back with ParseTouchLayout to the same layout and the same bytes, builds it with NewTouchControls, and holds the fields the runtime reads: version, reference, maxScale, idleAfter, idleAlpha, mirrored, anchors and the 44-point minimum.
func TestPresetLayoutsRoundTripThroughNSGoGame(t *testing.T) {
	for _, preset := range Presets {
		for _, mirrored := range []bool{false, true} {
			l := presetLayout(t, preset, mirrored)
			data, err := input.EncodeTouchLayout(l)
			if err != nil {
				t.Fatalf("%s: EncodeTouchLayout: %v", preset, err)
			}
			if !bytes.HasPrefix(data, []byte(input.TouchLayoutSchemaComment+"\n")) {
				t.Errorf("%s: layout does not start with the schema comment", preset)
			}
			back, err := input.ParseTouchLayout(data)
			if err != nil {
				t.Fatalf("%s: ParseTouchLayout: %v\n%s", preset, err, data)
			}
			if !reflect.DeepEqual(back, l) {
				t.Errorf("%s: parsed layout differs\n got %+v\nwant %+v", preset, back, l)
			}
			again, err := input.EncodeTouchLayout(back)
			if err != nil || !bytes.Equal(again, data) {
				t.Errorf("%s: the layout does not re-encode byte for byte (%v)", preset, err)
			}
			tc, err := input.NewTouchControls(nil, back)
			if err != nil {
				t.Fatalf("%s: NewTouchControls: %v", preset, err)
			}
			if got := tc.Layout(); got.Mirrored != mirrored || got.IdleAlpha != DefaultIdleAlpha || got.IdleAfter != DefaultIdleAfter || got.MaxScale != DefaultMaxScale || got.Reference.Width != DefaultReferenceWidth {
				t.Errorf("%s: TouchControls reads %+v", preset, got)
			}
			for _, c := range back.Controls {
				if target(c) < MinTarget {
					t.Errorf("%s: %s is %g points across", preset, c.ID, target(c))
				}
			}
		}
	}
}

// TestPresetsPlaceCleanly checks that no preset draws a diagnostic on the reference screen inside a notched phone's insets, and that mirroring swaps every control between left and right.
func TestPresetsPlaceCleanly(t *testing.T) {
	for _, preset := range Presets {
		p, ds, err := Check(presetLayout(t, preset, false), phoneSafe)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range ds {
			t.Errorf("%s: %s", preset, d)
		}
		m, ds, err := Check(presetLayout(t, preset, true), phoneSafe)
		if err != nil || len(ds) != 0 {
			t.Fatalf("%s mirrored: %v %v", preset, err, ds)
		}
		_, _, sw, _ := safeArea(p.Screen, phoneSafe)
		for i, c := range p.Controls {
			mc := m.Controls[i]
			// Mirrored, a control's left edge in the safe area is where its right edge was.
			want := 2*phoneSafe.Left + float64(sw) - (c.Frame.X + c.Frame.W)
			if math.Abs(mc.Frame.X-want) > 0.01 || mc.Frame.Y != c.Frame.Y {
				t.Errorf("%s: mirrored %s at %+v, want x %g", preset, c.ID, mc.Frame, want)
			}
		}
	}
}

// TestUnpinnedMatchesTouchControls holds the copy of TouchControls' placement that finds pinned controls to the frames TouchControls gives controls inside the safe area.
func TestUnpinnedMatchesTouchControls(t *testing.T) {
	for _, preset := range Presets {
		for _, mirrored := range []bool{false, true} {
			l := presetLayout(t, preset, mirrored)
			for _, screen := range []input.TouchSize{l.Reference, {Width: 667, Height: 375}, {Width: 1366, Height: 1024}} {
				p, err := Place(l, screen, phoneSafe)
				if err != nil {
					t.Fatal(err)
				}
				for _, pc := range p.Controls {
					r := unpinned(l, l.Controls[pc.index], screen, phoneSafe)
					if math.Abs(r.X-pc.Frame.X) > 1e-3 || math.Abs(r.Y-pc.Frame.Y) > 1e-3 || r.W != pc.Frame.W || r.H != pc.Frame.H {
						t.Errorf("%s on %v: %s unpinned %+v, TouchControls %+v", preset, screen, pc.ID, r, pc.Frame)
					}
				}
			}
		}
	}
}

// TestAtlasResolvesEveryRegion loads every scale's atlas with NSGo Game's sprite.LoadAtlas and resolves every region meta.controls names for every control of the layout, at its size in points, packed without overlap with the sprite's own pixels.
func TestAtlasResolvesEveryRegion(t *testing.T) {
	for _, preset := range Presets {
		l := presetLayout(t, preset, false)
		k, err := Generate(l, drawOptions(1, 2, 3))
		if err != nil {
			t.Fatal(err)
		}
		if len(k.Regions) != len(l.Controls) {
			t.Fatalf("%s: regions for %d of %d controls", preset, len(k.Regions), len(l.Controls))
		}
		for i := range k.Atlases {
			a := &k.Atlases[i]
			data, err := k.AtlasJSON(a, "atlas.png", preset+".touch.yaml")
			if err != nil {
				t.Fatal(err)
			}
			png, err := EncodePNG(a.Image)
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
			if err != nil {
				t.Fatalf("%s@%d: sprite.LoadAtlas: %v", preset, a.Scale, err)
			}
			var meta struct {
				Meta AtlasMeta `json:"meta"`
			}
			if err := json.Unmarshal(data, &meta); err != nil {
				t.Fatal(err)
			}
			if meta.Meta.Layout != preset+".touch.yaml" || len(meta.Meta.Controls) != len(l.Controls) {
				t.Fatalf("%s: meta %+v", preset, meta.Meta)
			}
			var rects []image.Rectangle
			for ci, cr := range meta.Meta.Controls {
				c := l.Controls[ci]
				if cr.ID != c.ID || cr.Kind != c.Kind {
					t.Fatalf("%s: meta.controls[%d] is %s %s, the layout's %s %s", preset, ci, cr.Kind, cr.ID, c.Kind, c.ID)
				}
				roles := []string{"idle", "pressed"}
				switch c.Kind {
				case input.TouchKindStick:
					roles = append(roles, "knobIdle", "knobPressed")
				case input.TouchKindDPad:
					roles = []string{"idle", "up", "down", "left", "right"}
				}
				if len(cr.Regions) != len(roles) {
					t.Errorf("%s: %s regions %v, want %v", preset, c.ID, cr.Regions, roles)
				}
				for _, role := range roles {
					name := cr.Regions[role]
					s, ok := k.Sprite(name)
					fr, loadedOK := loaded.Frames[name]
					if !ok || !loadedOK || fr.W != float32(s.Width) || fr.H != float32(s.Height) {
						t.Fatalf("%s@%d: %s %s region %q: sprite %v, loaded %+v", preset, a.Scale, c.ID, role, name, ok, fr)
					}
					f := a.Frames[name]
					r := image.Rect(f.X, f.Y, f.X+f.W, f.Y+f.H)
					if !r.In(a.Image.Bounds()) || f.W != s.Width*a.Scale || f.H != s.Height*a.Scale {
						t.Fatalf("%s@%d: %s frame %v", preset, a.Scale, name, r)
					}
					for _, o := range rects {
						if o.Overlaps(r) {
							t.Fatalf("%s@%d: %s overlaps another frame", preset, a.Scale, name)
						}
					}
					rects = append(rects, r)
					want := k.look.paint(s.p, float64(s.Width), float64(s.Height), float64(a.Scale))
					for y := range f.H {
						if !bytes.Equal(a.Image.Pix[a.Image.PixOffset(f.X, f.Y+y):a.Image.PixOffset(f.X+f.W, f.Y+y)], want.Pix[want.PixOffset(0, y):want.PixOffset(f.W, y)]) {
							t.Fatalf("%s@%d: %s row %d differs from the sprite", preset, a.Scale, name, y)
						}
					}
				}
			}
		}
	}
}

// TestSpriteSizesFollowTheRuntime sizes a stick's base to its knob travel, as TouchControls draws it, its knob by DefaultVirtualStyle's ratio, a round button and a d-pad to their size's smaller side, and adds diagonals to an 8-way d-pad.
func TestSpriteSizesFollowTheRuntime(t *testing.T) {
	l := input.TouchLayout{Version: 1, Reference: input.TouchSize{Width: 844, Height: 390}, Controls: []input.TouchControlSpec{
		{ID: "move", Kind: "stick", Anchor: "bottomLeft", Size: input.TouchSize{Width: 300, Height: 300}, AxisX: "x", Floating: true, Radius: 56},
		{ID: "pad", Kind: "dpad", Anchor: "left", Size: input.TouchSize{Width: 120, Height: 130}, Ways: 8, Up: "up"},
		{ID: "fire", Kind: "button", Anchor: "bottomRight", Size: input.TouchSize{Width: 96, Height: 80}, Action: "fire", Text: "GO"},
		{ID: "menu", Kind: "button", Anchor: "topRight", Size: input.TouchSize{Width: 90, Height: 48}, Action: "menu", Shape: "rect", Text: "II"},
	}}
	k, err := Generate(l, drawOptions())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"move_idle": {112, 112}, "move_knob_pressed": {45, 45}, "pad_idle": {120, 120}, "pad_up_left_pressed": {120, 120}, "fire_pressed": {80, 80}, "menu_idle": {90, 48}}
	for name, wh := range want {
		s, ok := k.Sprite(name)
		if !ok || s.Width != wh[0] || s.Height != wh[1] {
			t.Errorf("%s: %+v, want %dx%d", name, s, wh[0], wh[1])
		}
	}
	if got := len(k.Regions[1].Regions); got != 9 {
		t.Errorf("an 8-way d-pad has %d regions, want 9", got)
	}
	if k.Regions[3].Glyph != IconPause || k.Regions[2].Glyph != "GO" {
		t.Errorf("glyphs %q and %q", k.Regions[3].Glyph, k.Regions[2].Glyph)
	}
}

// TestDeterministic draws the same kit and preview twice, byte for byte: the sprites are pure CPU arithmetic in a fixed order.
func TestDeterministic(t *testing.T) {
	render := func() [][]byte {
		var out [][]byte
		for _, preset := range Presets {
			l := presetLayout(t, preset, false)
			k, err := Generate(l, drawOptions(1, 2))
			if err != nil {
				t.Fatal(err)
			}
			for i := range k.Atlases {
				png, err := EncodePNG(k.Atlases[i].Image)
				if err != nil {
					t.Fatal(err)
				}
				meta, err := k.AtlasJSON(&k.Atlases[i], "a.png", "a.touch.yaml")
				if err != nil {
					t.Fatal(err)
				}
				out = append(out, png, meta)
			}
			p, err := Place(l, input.TouchSize{Width: 667, Height: 375}, Insets{})
			if err != nil {
				t.Fatal(err)
			}
			png, err := EncodePNG(k.Preview(p, 1))
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, png)
		}
		return out
	}
	a, b := render(), render()
	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			t.Fatalf("output %d differs between runs", i)
		}
	}
}

// TestPressedDiffersFromIdle checks that every pressed sprite draws other pixels than its idle one, and every style other pixels than the others.
func TestPressedDiffersFromIdle(t *testing.T) {
	firsts := map[string][]byte{}
	for _, style := range Styles {
		for _, preset := range Presets {
			o := drawOptions()
			o.Style = style
			k, err := Generate(presetLayout(t, preset, false), o)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range k.Sprites {
				if s.State == "idle" {
					continue
				}
				idle := strings.Replace(s.Name, "_"+s.State, "_idle", 1)
				a, _ := k.Render(s.Name, float64(s.Width), float64(s.Height), 1)
				b, err := k.Render(idle, float64(s.Width), float64(s.Height), 1)
				if err != nil || bytes.Equal(a.Pix, b.Pix) {
					t.Errorf("%s: %s draws as %s (%v)", style, s.Name, idle, err)
				}
			}
			for other, pix := range firsts {
				if other != style && preset == PresetAction && bytes.Equal(pix, k.Atlases[0].Image.Pix) {
					t.Errorf("%s draws as %s", style, other)
				}
			}
			if preset == PresetAction {
				firsts[style] = k.Atlases[0].Image.Pix
			}
		}
	}
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Severity+" "+d.Code+" "+d.Object+" "+d.Field)
	}
	return out
}

// TestDiagnostics covers every touchkit code: targets under 44 points at the reference size and as placed (errors) and shrunk by the safe area (a warning), overlapping hit areas, controls pinned inside the safe area, and kinds and icons NSGo Game does not register.
func TestDiagnostics(t *testing.T) {
	ref := input.TouchSize{Width: 844, Height: 390}
	btn := func(id, anchor string, x, y, size float64) input.TouchControlSpec {
		return input.TouchControlSpec{ID: id, Kind: "button", Anchor: anchor, Offset: input.TouchOffset{X: x, Y: y}, Size: input.TouchSize{Width: size, Height: size}, Action: id}
	}
	cases := []struct {
		name     string
		controls []input.TouchControlSpec
		safe     Insets
		want     []string
	}{
		{"clean", []input.TouchControlSpec{btn("a", "bottomRight", 20, 20, 80), btn("b", "bottomRight", 120, 20, 80)}, Insets{}, nil},
		{"small at the reference", []input.TouchControlSpec{btn("a", "bottomRight", 20, 20, 40)}, Insets{}, []string{"error touchkit-small-target a controls[0].size"}},
		{"small stick radius", []input.TouchControlSpec{{ID: "s", Kind: "stick", Anchor: "bottomLeft", Size: input.TouchSize{Width: 100, Height: 100}, AxisX: "x", Radius: 20}}, Insets{}, []string{"error touchkit-small-target s controls[0].radius"}},
		{"small stick inside the safe area", []input.TouchControlSpec{{ID: "s", Kind: "stick", Anchor: "bottomLeft", Size: input.TouchSize{Width: 100, Height: 100}, AxisX: "x", Radius: 23}}, phoneSafe, []string{"error touchkit-small-target s controls[0].radius"}},
		{"shrunk by the safe area", []input.TouchControlSpec{btn("a", "bottomRight", 20, 20, 48)}, phoneSafe, []string{"warning touchkit-small-target a controls[0].size"}},
		{"overlap", []input.TouchControlSpec{btn("a", "bottomRight", 20, 20, 80), btn("b", "bottomRight", 70, 20, 80)}, Insets{}, []string{"warning touchkit-overlap b controls[1]"}},
		{"rect and circle overlap", []input.TouchControlSpec{btn("a", "topRight", 10, 10, 80), {ID: "p", Kind: "button", Anchor: "topRight", Offset: input.TouchOffset{X: 60, Y: 10}, Size: input.TouchSize{Width: 60, Height: 60}, Action: "p", Shape: "rect"}}, Insets{}, []string{"warning touchkit-overlap p controls[1]"}},
		{"outside the safe area", []input.TouchControlSpec{btn("a", "bottomRight", -30, 20, 80)}, Insets{}, []string{"warning touchkit-outside-safe a controls[0].offset"}},
		{"larger than the safe area", []input.TouchControlSpec{btn("a", "center", 0, 0, 400)}, Insets{Top: 10, Bottom: 10}, []string{"warning touchkit-outside-safe a controls[0].offset"}},
		{"unregistered icon", []input.TouchControlSpec{func() input.TouchControlSpec { c := btn("a", "bottomRight", 20, 20, 80); c.Icon = "pause"; return c }()}, Insets{}, []string{"warning touchkit-unregistered a controls[0]"}},
		{"unregistered kind", []input.TouchControlSpec{btn("a", "bottomRight", 20, 20, 80), {ID: "w", Kind: "wheel", Anchor: "left", Size: input.TouchSize{Width: 90, Height: 90}}}, Insets{}, []string{"warning touchkit-unregistered w controls[1]"}},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		l := input.TouchLayout{Version: 1, Reference: ref, Controls: tc.controls}
		if err := input.ValidateTouchLayout(l); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		_, ds, err := Check(l, tc.safe)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := codes(ds)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		for _, d := range ds {
			seen[d.Code] = true
			if d.Stage != diag.StageInspect || d.Message == "" || d.Fix == "" {
				t.Errorf("%s: %+v", tc.name, d)
			}
		}
	}
	for _, c := range []string{diag.CodeTouchkitSmallTarget, diag.CodeTouchkitOverlap, diag.CodeTouchkitOutsideSafe, diag.CodeTouchkitUnregistered} {
		if !seen[c] {
			t.Errorf("no case reports %s", c)
		}
	}
}

func TestParseControlsAndLayoutErrors(t *testing.T) {
	for _, raw := range []string{"", "wheel", "button", "button:Jump", "button:jump=ABCD", "stick=A", "button:jump=rocket"} {
		if _, err := ParseControls(raw); err == nil {
			t.Errorf("ParseControls(%q) accepted", raw)
		}
	}
	for _, raw := range []string{"stick,stick,dpad", "stick,stick,button:a", "button:a,button:b,button:c,button:d,button:e", "pause,pause:menu", "button:a,button:a"} {
		items, err := ParseControls(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if _, err := Layout(items, defaultLayoutOptions()); err == nil {
			t.Errorf("Layout(%q) accepted", raw)
		}
	}
	items, err := ParseControls("stick,stick,pause")
	if err != nil || items[0].ID != "move" || items[1].ID != "aim" || items[2].Glyph != IconPause {
		t.Fatalf("default ids %+v %v", items, err)
	}
	l, err := Layout(items, defaultLayoutOptions())
	if err != nil {
		t.Fatal(err)
	}
	// Kiln's own icons fall back to text NSGo Game draws; its registered arrows stay icons.
	if p := l.Controls[2]; p.Text != "II" || p.Icon != "" || p.Mode != input.TouchModeTap || p.Shape != input.TouchShapeRect {
		t.Errorf("pause %+v", p)
	}
	pl := presetLayout(t, PresetPlatformer, false)
	if pl.Controls[1].Icon != IconArrowUp || pl.Controls[2].Text != "ATK" {
		t.Errorf("platformer buttons %+v %+v", pl.Controls[1], pl.Controls[2])
	}
}

// TestPreviewSize stacks the idle and pressed screens at ppu pixels a point.
func TestPreviewSize(t *testing.T) {
	l := presetLayout(t, PresetTwinStick, false)
	k, err := Generate(l, drawOptions())
	if err != nil {
		t.Fatal(err)
	}
	p, err := Place(l, input.TouchSize{Width: 667, Height: 375}, Insets{})
	if err != nil {
		t.Fatal(err)
	}
	img := k.Preview(p, 2)
	if got, want := img.Bounds().Size(), image.Pt(1334, 2*750+2*previewGap); got != want {
		t.Errorf("preview %v, want %v", got, want)
	}
}

// TestGolden holds the action preset's jump button, A on a disc, idle and pressed at 32 points and 1x, in each style's look.
func TestGolden(t *testing.T) {
	l := presetLayout(t, PresetAction, false)
	k, err := Generate(l, drawOptions())
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 36))
	for i, name := range []string{"jump_idle", "jump_pressed"} {
		s, err := k.Render(name, 32, 32, 1)
		if err != nil {
			t.Fatal(err)
		}
		draw.Draw(img, s.Bounds().Add(image.Pt(32*i, 2)), s, image.Point{}, draw.Src)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "jump-button.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestSkinLayoutDrawsTheAtlas skins every preset's layout with its kit, round trips it through NSGo Game's touch layout format, and hands TouchControls.SetSkinRegions the regions of the atlas sprite.LoadAtlas reads, which a layout's skins name since NSGo Game 4161: every control gets a skin, and every region it names resolves.
func TestSkinLayoutDrawsTheAtlas(t *testing.T) {
	for _, preset := range Presets {
		k, err := Generate(presetLayout(t, preset, false), drawOptions(2))
		if err != nil {
			t.Fatal(err)
		}
		l := k.SkinLayout(preset + "@2x.json")
		data, err := input.EncodeTouchLayout(l)
		if err != nil {
			t.Fatalf("%s: EncodeTouchLayout: %v", preset, err)
		}
		back, err := input.ParseTouchLayout(data)
		if err != nil {
			t.Fatalf("%s: ParseTouchLayout: %v\n%s", preset, err, data)
		}
		if back.Atlas != preset+"@2x.json" {
			t.Errorf("%s: atlas %q", preset, back.Atlas)
		}
		for _, c := range back.Controls {
			if c.Skin == nil || c.Skin.Idle == "" || (c.Kind == input.TouchKindStick && c.Skin.KnobIdle == "") || (c.Kind == input.TouchKindDPad && c.Ways != 8 && c.Skin.Up == "") {
				t.Errorf("%s: %s skin %+v", preset, c.ID, c.Skin)
			}
		}
		a := &k.Atlases[0]
		meta, err := k.AtlasJSON(a, "atlas.png", preset+".touch.yaml")
		if err != nil {
			t.Fatal(err)
		}
		png, err := EncodePNG(a.Image)
		if err != nil {
			t.Fatal(err)
		}
		atlas, err := sprite.LoadAtlas(core.ImageSource{Data: png}, meta)
		if err != nil {
			t.Fatal(err)
		}
		tc, err := input.NewTouchControls(nil, back)
		if err != nil {
			t.Fatalf("%s: NewTouchControls: %v", preset, err)
		}
		err = tc.SetSkinRegions(func(name string) (input.TouchSkinRegion, bool) {
			f, ok := atlas.Frames[name]
			return input.TouchSkinRegion{Image: atlas.Image, X: f.X, Y: f.Y, W: f.W, H: f.H}, ok
		})
		if err != nil {
			t.Errorf("%s: SetSkinRegions: %v", preset, err)
		}
	}
}
