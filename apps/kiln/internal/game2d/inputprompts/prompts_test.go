package inputprompts

import (
	"bytes"
	"image"
	"image/draw"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gamepad"
	"golang.org/x/image/font/gofont/gomono"
)

func options(style string, size int) Options {
	return Options{Style: style, Size: size, FG: DefaultFG, BG: DefaultBG}
}

func mustBuild(t *testing.T, opts Options) *Atlas {
	t.Helper()
	a, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func spriteByName(a *Atlas, name string) (Sprite, bool) {
	i, ok := slices.BinarySearchFunc(a.Sprites, name, func(s Sprite, n string) int { return strings.Compare(s.Name, n) })
	if !ok {
		return Sprite{}, false
	}
	return a.Sprites[i], true
}

func TestAtlasRectsHoldTheirSpritesWithoutOverlap(t *testing.T) {
	opts := options(Style3D, 20)
	opts.Pressed = true
	a := mustBuild(t, opts)
	jobs, _, _, err := drawAll(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Sprites) != len(jobs) {
		t.Fatalf("%d sprites in the atlas, %d drawn", len(a.Sprites), len(jobs))
	}
	bounds := a.Image.Rect
	owned := make([]bool, bounds.Dx()*bounds.Dy())
	aliases := 0
	for _, j := range jobs {
		s, ok := spriteByName(a, j.name)
		if !ok {
			t.Fatalf("no sprite %s", j.name)
		}
		r := image.Rect(s.X, s.Y, s.X+s.W, s.Y+s.H)
		if !r.In(bounds) || s.W != j.img.Rect.Dx() || s.H != j.img.Rect.Dy() {
			t.Fatalf("%s: rect %v on a %v atlas for a %v sprite", s.Name, r, bounds, j.img.Rect)
		}
		if !bytes.Equal(a.Crop(s).Pix, j.img.Pix) {
			t.Fatalf("%s: the atlas pixels under its rect differ from the sprite drawn on its own", s.Name)
		}
		if s.Pressed != j.pressed || s.Glyph != j.g.label || s.Device != j.g.device {
			t.Fatalf("%s: sidecar %+v for a glyph %q of %s, pressed %v", s.Name, s, j.g.label, j.g.device, j.pressed)
		}
		if s.AliasOf != "" {
			p, ok := spriteByName(a, s.AliasOf)
			if !ok || p.AliasOf != "" || p.X != s.X || p.Y != s.Y {
				t.Fatalf("%s: alias of %s at %+v", s.Name, s.AliasOf, p)
			}
			aliases++
			continue
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if owned[y*bounds.Dx()+x] {
					t.Fatalf("%s overlaps another sprite at %d,%d", s.Name, x, y)
				}
				owned[y*bounds.Dx()+x] = true
			}
		}
	}
	if aliases == 0 {
		t.Fatal("no sprite shares another's pixels, though families draw the same shoulders and sticks")
	}
	for i, o := range owned {
		if !o && a.Image.Pix[4*i+3] != 0 {
			t.Fatalf("pixel %d,%d lies outside every sprite but is not transparent", i%bounds.Dx(), i/bounds.Dx())
		}
	}
}

// families are the glyph-set device families each device group fills.
var families = map[string][]input.DeviceKind{
	Keyboard: {input.DeviceKeyboard},
	Mouse:    {input.DeviceMouse},
	Gamepad:  {input.DeviceGamepadGeneric, input.DeviceGamepadXbox, input.DeviceGamepadPlayStation, input.DeviceGamepadNintendo},
}

// defaultActions are the actions input.DefaultPromptTable has prompts for.
var defaultActions = []string{"jump", "confirm", "cancel", "attack", "interact", "dash", "pause"}

func TestGlyphSetParsesAndCoversTheDefaultPromptTable(t *testing.T) {
	table := input.DefaultPromptTable()
	for _, devices := range [][]string{nil, {Keyboard}, {Mouse}, {Gamepad}, {Keyboard, Gamepad}} {
		opts := options(StyleFlat, 16)
		opts.Devices = devices
		a := mustBuild(t, opts)
		data, err := input.EncodeGlyphSet(a.Glyphs)
		if err != nil {
			t.Fatal(err)
		}
		set, err := input.ParseGlyphSet(data)
		if err != nil {
			t.Fatalf("%v: ParseGlyphSet: %v\n%s", devices, err, data)
		}
		if !reflect.DeepEqual(set, a.Glyphs) {
			t.Fatalf("%v: the parsed glyph set differs from the built one", devices)
		}
		if len(devices) == 0 {
			devices = Devices
		}
		var want []string
		for _, d := range devices {
			for _, kind := range families[d] {
				want = append(want, kind.String())
				icons := map[string]bool{}
				for _, p := range set.Devices[kind.String()] {
					if _, ok := spriteByName(a, p.Icon); !ok {
						t.Fatalf("%s entry names sprite %s, which the atlas lacks", kind, p.Icon)
					}
					icons[p.Icon] = true
				}
				for _, action := range defaultActions {
					p, ok := table.Lookup(action, kind)
					if !ok {
						t.Fatalf("DefaultPromptTable has no %s prompt for %s", action, kind)
					}
					if !icons[p.Icon] {
						t.Errorf("%v: no %s entry shows %s, the DefaultPromptTable icon for %s", devices, kind, p.Icon, action)
					}
				}
			}
		}
		var got []string
		for f := range set.Devices {
			got = append(got, f)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("%v: device families %v, want %v", devices, got, want)
		}
	}
}

// promptFor resolves the prompt NSGo Game shows for one binding on a device.
func promptFor(set *input.GlyphSet, device input.DeviceKind, in input.Input) input.Prompt {
	table := input.NewPromptTable()
	table.SetGlyphSet(set)
	actions := input.NewActions()
	actions.Bind("act", in)
	tracker := input.NewDeviceTracker(nil, device)
	return table.PromptForBindings("act", actions, tracker)
}

func TestBindingsResolveThroughTheGlyphSet(t *testing.T) {
	a := mustBuild(t, options(StyleFlat, 16))
	keys := []string{"space", "enter", "shift", "ctrl", "alt", "tab", "escape", "backspace", "up", "down", "left", "right", "f1", "f10", "f12"}
	for r := 'a'; r <= 'z'; r++ {
		keys = append(keys, string(r))
	}
	for r := '0'; r <= '9'; r++ {
		keys = append(keys, string(r))
	}
	for _, k := range keys {
		if p := promptFor(a.Glyphs, input.DeviceKeyboard, input.Key(k)); p.Icon != "key_"+k {
			t.Errorf("key %q shows %+v", k, p)
		}
	}
	codes := map[string]string{"KeyW": "key_w", "Digit7": "key_7", "F5": "key_f5", "ArrowLeft": "key_left", "Space": "key_space", "ShiftRight": "key_shift", "ControlLeft": "key_ctrl", "AltRight": "key_alt", "Escape": "key_escape", "Backspace": "key_backspace"}
	for code, icon := range codes {
		if p := promptFor(a.Glyphs, input.DeviceKeyboard, input.KeyCode(code)); p.Icon != icon {
			t.Errorf("key code %q shows %+v, want %s", code, p, icon)
		}
	}
	for b, icon := range map[core.MouseButton]string{core.MouseButtonLeft: "mouse_left", core.MouseButtonRight: "mouse_right", core.MouseButtonMiddle: "mouse_middle"} {
		if p := promptFor(a.Glyphs, input.DeviceMouse, input.MouseButton(b)); p.Icon != icon {
			t.Errorf("mouse button %d shows %+v, want %s", b, p, icon)
		}
	}
	south := map[input.DeviceKind]string{
		input.DeviceGamepadGeneric: "gamepad_south", input.DeviceGamepadXbox: "gamepad_xbox_a", input.DeviceGamepadPlayStation: "gamepad_ps_cross",
		input.DeviceGamepadNintendo: "gamepad_nintendo_b", input.DeviceGamepadSteamDeck: "gamepad_xbox_a",
	}
	for kind, icon := range south {
		for b := range gamepad.Button(gamepad.ButtonCount) {
			p := promptFor(a.Glyphs, kind, input.GamepadButton(b))
			if !strings.HasPrefix(p.Icon, "gamepad_") || p.Label != "["+p.Glyph+"]" {
				t.Errorf("%s button %d shows %+v", kind, b, p)
			}
		}
		if p := promptFor(a.Glyphs, kind, input.GamepadButton(gamepad.ButtonSouth)); p.Icon != icon {
			t.Errorf("%s south shows %+v, want %s", kind, p, icon)
		}
	}
}

func TestTokensKeepOnlyTheirEntries(t *testing.T) {
	opts := options(StyleFlat, 16)
	opts.Tokens = []string{"space", "south", "gamepad_xbox_menu"}
	a := mustBuild(t, opts)
	var entries []string
	for f, m := range a.Glyphs.Devices {
		for tok, p := range m {
			entries = append(entries, f+"/"+tok+"="+p.Icon)
		}
	}
	slices.Sort(entries)
	want := []string{"gamepad/south=gamepad_south", "keyboard/space=key_space", "nintendo/south=gamepad_nintendo_b", "playstation/south=gamepad_ps_cross", "xbox/south=gamepad_xbox_a", "xbox/start=gamepad_xbox_menu"}
	if !slices.Equal(entries, want) {
		t.Fatalf("entries %v, want %v", entries, want)
	}
	if len(a.Sprites) != len(want) {
		t.Fatalf("%d sprites for %d entries", len(a.Sprites), len(want))
	}
	opts.Tokens = []string{"space", "nosuchkey"}
	if _, err := Build(opts); err == nil || !strings.Contains(err.Error(), `"nosuchkey"`) {
		t.Fatalf("unknown token: %v", err)
	}
	opts.Devices, opts.Tokens = []string{Mouse}, []string{"space"}
	if _, err := Build(opts); err == nil {
		t.Fatal("a keyboard token with only the mouse drew something")
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	opts := options(Style3D, 24)
	opts.Pressed = true
	a, b := mustBuild(t, opts), mustBuild(t, opts)
	if !bytes.Equal(a.Image.Pix, b.Image.Pix) || !reflect.DeepEqual(a.Sprites, b.Sprites) || !reflect.DeepEqual(a.Glyphs, b.Glyphs) {
		t.Fatal("two builds of the same options differ")
	}
}

func TestStylesPressedAndFontsDiffer(t *testing.T) {
	crops := map[string][]byte{}
	for _, style := range Styles {
		opts := options(style, 32)
		opts.Pressed = true
		opts.Tokens = []string{"a", "south"}
		a := mustBuild(t, opts)
		for _, name := range []string{"key_a", "gamepad_ps_cross"} {
			s, _ := spriteByName(a, name)
			p, _ := spriteByName(a, name+PressedSuffix)
			if bytes.Equal(a.Crop(s).Pix, a.Crop(p).Pix) {
				t.Errorf("%s: %s pressed looks the same as released", style, name)
			}
			crops[style+"/"+name] = a.Crop(s).Pix
		}
	}
	for _, name := range []string{"key_a", "gamepad_ps_cross"} {
		for i, x := range Styles {
			for _, y := range Styles[i+1:] {
				if bytes.Equal(crops[x+"/"+name], crops[y+"/"+name]) {
					t.Errorf("%s: %s and %s look the same", name, x, y)
				}
			}
		}
	}
	opts := options(StyleFlat, 32)
	opts.Tokens = []string{"a"}
	bold := mustBuild(t, opts)
	opts.Font = gomono.TTF
	mono := mustBuild(t, opts)
	if bytes.Equal(bold.Image.Pix, mono.Image.Pix) || bold.Family == mono.Family {
		t.Fatalf("-font changed nothing: %s and %s", bold.Family, mono.Family)
	}
}

func TestWideKeysFitTheirLabels(t *testing.T) {
	a := mustBuild(t, options(StyleFlat, 32))
	a1, _ := spriteByName(a, "key_a")
	for _, name := range []string{"key_space", "key_backspace", "key_shift", "key_escape"} {
		s, _ := spriteByName(a, name)
		if s.W <= a1.W || s.H != a1.H {
			t.Errorf("%s is %dx%d beside key_a's %dx%d", name, s.W, s.H, a1.W, a1.H)
		}
	}
	sp, _ := spriteByName(a, "key_space")
	bs, _ := spriteByName(a, "key_backspace")
	if bs.W <= sp.W*2/3 {
		t.Errorf("key_backspace (%d) is narrower than its label", bs.W)
	}
}

func TestGolden(t *testing.T) {
	opts := options(Style3D, 16)
	opts.Devices = []string{Keyboard, Mouse}
	opts.Tokens = []string{"a", "left"}
	opts.Pressed = true
	a := mustBuild(t, opts)
	// The sprites side by side, as the packer may stack them taller than a golden may be.
	var crops []*image.NRGBA
	w, h := 0, 0
	for _, name := range []string{"key_a", "key_a" + PressedSuffix, "mouse_left"} {
		s, ok := spriteByName(a, name)
		if !ok {
			t.Fatalf("no sprite %s", name)
		}
		crops = append(crops, a.Crop(s))
		w, h = w+s.W, max(h, s.H)
	}
	if w > 64 || h > 36 {
		t.Fatalf("golden is %dx%d, over 64x36", w, h)
	}
	strip := image.NewNRGBA(image.Rect(0, 0, w, h))
	x := 0
	for _, c := range crops {
		draw.Draw(strip, c.Rect.Add(image.Pt(x, 0)), c, image.Point{}, draw.Src)
		x += c.Rect.Dx()
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "a-left-3d.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}
