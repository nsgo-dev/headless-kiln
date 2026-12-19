package inputprompts

import (
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/input"
)

// Device families of the glyph set, named as NSGo Game's input.DeviceKind names them.
var (
	famKeyboard = input.DeviceKeyboard.String()
	famMouse    = input.DeviceMouse.String()
	famGamepad  = input.DeviceGamepadGeneric.String()
	famXbox     = input.DeviceGamepadXbox.String()
	famPS       = input.DeviceGamepadPlayStation.String()
	famNintendo = input.DeviceGamepadNintendo.String()
)

// binding is a glyph-set entry: a device family and an input token, as NSGo Game's PromptForBindings looks a binding up.
type binding struct{ family, token string }

// glyph is one sprite of the catalog and the glyph-set entries that show it.
type glyph struct {
	device string // Keyboard, Mouse or Gamepad
	icon   string // sprite name and the entries' icon
	label  string // the entries' glyph; their label is it in brackets
	art    *art
	binds  []binding
}

// measure is the advance of text at em units high, in units.
type measure func(text string, em float64) float64

// Label sizes, in units.
const (
	keyEmChar  = 0.5
	keyEmWord  = 0.3
	roundEm    = 0.48
	roundEmTwo = 0.3
)

func catalog(m measure) []glyph {
	var out []glyph
	out = append(out, keyboard(m)...)
	out = append(out, mouse()...)
	out = append(out, gamepads()...)
	return out
}

// keyArt is a key cap sized to its label; an arrow key draws its arrow instead.
func keyArt(m measure, label string, minW float64, dir int) *art {
	em := keyEmWord
	if len(label) == 1 {
		em = keyEmChar
	}
	w := 1.0
	if dir < 0 {
		w = max(minW, m(label, em)+0.45)
	}
	a := &art{w: w, h: 1, cap: box(w/2, 0.5, w/2-0.04, 0.46, rounded(0.14))}
	if dir >= 0 {
		a.marks = []mark{{sd: arrow(0.5, 0.5, 0.22, dir)}}
	} else {
		a.texts = []textMark{{text: label, em: em, cx: w / 2, cy: 0.5}}
	}
	return a
}

func keyboard(m measure) []glyph {
	var out []glyph
	key := func(name, label string, minW float64, dir int, codes ...string) {
		g := glyph{device: Keyboard, icon: "key_" + name, label: label, art: keyArt(m, label, minW, dir), binds: []binding{{famKeyboard, name}}}
		for _, c := range codes {
			g.binds = append(g.binds, binding{famKeyboard, c})
		}
		out = append(out, g)
	}
	for r := 'a'; r <= 'z'; r++ {
		upper := strings.ToUpper(string(r))
		key(string(r), upper, 1, -1, "Key"+upper)
	}
	for r := '0'; r <= '9'; r++ {
		key(string(r), string(r), 1, -1, "Digit"+string(r))
	}
	for i := 1; i <= 12; i++ {
		n := string(rune('0' + i%10))
		if i >= 10 {
			n = "1" + n
		}
		key("f"+n, "F"+n, 1, -1, "F"+n)
	}
	key("up", "Up", 1, up, "ArrowUp")
	key("down", "Down", 1, down, "ArrowDown")
	key("left", "Left", 1, left, "ArrowLeft")
	key("right", "Right", 1, right, "ArrowRight")
	key("space", "Space", 2.4, -1, "Space")
	key("enter", "Enter", 1.5, -1, "Enter")
	key("shift", "Shift", 1.5, -1, "ShiftLeft", "ShiftRight")
	key("ctrl", "Ctrl", 1.25, -1, "ControlLeft", "ControlRight")
	key("alt", "Alt", 1.25, -1, "AltLeft", "AltRight")
	key("tab", "Tab", 1.25, -1, "Tab")
	key("escape", "Esc", 1.25, -1, "Escape")
	key("backspace", "Backspace", 1.5, -1, "Backspace")
	return out
}

func mouse() []glyph {
	body := box(0.5, 0.5, 0.27, 0.42, rounded(0.26))
	const split = 0.44
	lines := []mark{{sd: seg(0.5, 0.08, 0.5, split, 0.012), dim: true}, {sd: seg(0.23, split, 0.77, split, 0.012), dim: true}}
	half := func(side float64) sdf {
		return func(x, y float64) float64 {
			return max(body(x, y)+0.045, side*(x-0.5)+0.03, y-split+0.03)
		}
	}
	wheel := seg(0.5, 0.2, 0.5, 0.32, 0.045)
	mk := func(token, label string, marks ...mark) glyph {
		a := &art{w: 1, h: 1, cap: body, marks: append(append([]mark{}, lines...), marks...)}
		return glyph{device: Mouse, icon: "mouse_" + token, label: label, art: a, binds: []binding{{famMouse, token}}}
	}
	dimWheel := mark{sd: wheel, dim: true}
	return []glyph{
		mk("left", "LMB", mark{sd: half(1)}, dimWheel),
		mk("right", "RMB", mark{sd: half(-1)}, dimWheel),
		mk("middle", "MMB", mark{sd: wheel}),
		mk("wheel_up", "Wheel Up", mark{sd: wheel}, mark{sd: tri(0.5, 0.66, 0.1, up)}),
		mk("wheel_down", "Wheel Down", mark{sd: wheel}, mark{sd: tri(0.5, 0.68, 0.1, down)}),
		mk("move", "Move", dimWheel, mark{sd: tri(0.5, 0.55, 0.055, up)}, mark{sd: tri(0.5, 0.79, 0.055, down)}, mark{sd: tri(0.38, 0.67, 0.055, left)}, mark{sd: tri(0.62, 0.67, 0.055, right)}),
	}
}

var roundCap = circle(0.5, 0.5, 0.44)

func roundText(label string) *art {
	em := roundEm
	if len(label) > 1 {
		em = roundEmTwo
	}
	return &art{w: 1, h: 1, cap: roundCap, texts: []textMark{{text: label, em: em, cx: 0.5, cy: 0.5}}}
}

func roundMarks(marks ...mark) *art { return &art{w: 1, h: 1, cap: roundCap, marks: marks} }

// faceButtons are the face button tokens south, east, west and north.
var faceButtons = [4]string{"south", "east", "west", "north"}

// positional draws the four face buttons as a diamond of dots with button i filled.
func positional(i int) *art {
	pos := [4][2]float64{{0.5, 0.69}, {0.69, 0.5}, {0.31, 0.5}, {0.5, 0.31}}
	var marks []mark
	for k, p := range pos {
		if k == i {
			marks = append(marks, mark{sd: circle(p[0], p[1], 0.085)})
		} else {
			marks = append(marks, mark{sd: ring(p[0], p[1], 0.07, 0.018), dim: true})
		}
	}
	return roundMarks(marks...)
}

// shapeArt draws the shapes family's face buttons: cross, circle, square and triangle.
func shapeArt(i int) *art {
	switch i {
	case 0:
		return roundMarks(mark{sd: union(seg(0.36, 0.36, 0.64, 0.64, 0.04), seg(0.64, 0.36, 0.36, 0.64, 0.04))})
	case 1:
		return roundMarks(mark{sd: ring(0.5, 0.5, 0.155, 0.04)})
	case 2:
		return roundMarks(mark{sd: stroke(box(0.5, 0.5, 0.14, 0.14, rounded(0.02)), 0.038)})
	default:
		return roundMarks(mark{sd: stroke(poly([2]float64{0.5, 0.31}, [2]float64{0.675, 0.615}, [2]float64{0.325, 0.615}), 0.036)})
	}
}

// shoulder draws a bumper (trigger false) or trigger on the left or right with its label.
func shoulder(label string, rightSide, trigger bool) *art {
	if trigger {
		return &art{w: 0.9, h: 1, cap: box(0.45, 0.5, 0.38, 0.44, [4]float64{0.3, 0.3, 0.1, 0.1}), texts: []textMark{{text: label, em: 0.32, cx: 0.45, cy: 0.56}}}
	}
	r := [4]float64{0.34, 0.16, 0.08, 0.08}
	if rightSide {
		r = [4]float64{0.16, 0.34, 0.08, 0.08}
	}
	return &art{w: 1.25, h: 0.8, cap: box(0.625, 0.4, 0.58, 0.34, r), texts: []textMark{{text: label, em: 0.32, cx: 0.625, cy: 0.42}}}
}

func dpadArt(active int) *art {
	cross := union(box(0.5, 0.5, 0.42, 0.15, rounded(0.05)), box(0.5, 0.5, 0.15, 0.42, rounded(0.05)))
	pos := [4][2]float64{{0.5, 0.24}, {0.76, 0.5}, {0.5, 0.76}, {0.24, 0.5}}
	var marks []mark
	for dir, p := range pos {
		marks = append(marks, mark{sd: tri(p[0], p[1], 0.08, dir), dim: active >= 0 && dir != active})
	}
	return &art{w: 1, h: 1, cap: cross, marks: marks}
}

// stickArt draws a stick with its letter; dirs are the arrows drawn around it, and click marks the stick pressed in.
func stickArt(label string, click bool, dirs ...int) *art {
	a := roundText(label)
	if len(label) == 1 {
		a.texts[0].em = 0.3
	} else {
		a.texts[0].em = 0.26
	}
	a.marks = []mark{{sd: ring(0.5, 0.5, 0.25, 0.02), dim: !click}}
	for _, d := range dirs {
		pos := [4][2]float64{{0.5, 0.155}, {0.845, 0.5}, {0.5, 0.845}, {0.155, 0.5}}[d]
		a.marks = append(a.marks, mark{sd: tri(pos[0], pos[1], 0.055, d)})
	}
	return a
}

// Icons for the menu buttons.
var (
	iconMenu  = []mark{{sd: union(seg(0.37, 0.4, 0.63, 0.4, 0.025), seg(0.37, 0.5, 0.63, 0.5, 0.025), seg(0.37, 0.6, 0.63, 0.6, 0.025))}}
	iconView  = []mark{{sd: stroke(box(0.45, 0.45, 0.12, 0.09, rounded(0.02)), 0.022)}, {sd: box(0.56, 0.57, 0.12, 0.09, rounded(0.02))}}
	iconShare = []mark{{sd: union(seg(0.5, 0.42, 0.5, 0.58, 0.024), tri(0.5, 0.38, 0.075, up), seg(0.37, 0.5, 0.37, 0.65, 0.022), seg(0.37, 0.65, 0.63, 0.65, 0.022), seg(0.63, 0.65, 0.63, 0.5, 0.022))}}
	iconStart = []mark{{sd: tri(0.52, 0.5, 0.15, right)}}
	iconPlus  = []mark{{sd: union(seg(0.35, 0.5, 0.65, 0.5, 0.04), seg(0.5, 0.35, 0.5, 0.65, 0.04))}}
	iconMinus = []mark{{sd: seg(0.35, 0.5, 0.65, 0.5, 0.04)}}
	iconHome  = []mark{{sd: poly([2]float64{0.5, 0.3}, [2]float64{0.69, 0.48}, [2]float64{0.63, 0.48}, [2]float64{0.63, 0.67}, [2]float64{0.37, 0.67}, [2]float64{0.37, 0.48}, [2]float64{0.31, 0.48})}}
)

// padFamily is one gamepad device family: how it names and draws the buttons that differ between families.
type padFamily struct {
	family, prefix string
	face           [4]string // icon suffixes south, east, west and north, "" for the generic diamond
	faceLabels     [4]string
	shapes         bool
	shoulders      [4]string // left and right bumper, left and right trigger
	sticks         [2]string // left and right stick pressed in
	start, back    string
	startLabel     string
	backLabel      string
	startIcon      []mark
	backIcon       []mark
}

var padFamilies = []padFamily{
	{family: famGamepad, faceLabels: [4]string{"South", "East", "West", "North"}, shoulders: [4]string{"L1", "R1", "L2", "R2"}, sticks: [2]string{"L3", "R3"}, start: "start", back: "back", startLabel: "Start", backLabel: "Select", startIcon: iconStart, backIcon: iconView},
	{family: famXbox, prefix: "xbox", face: [4]string{"a", "b", "x", "y"}, faceLabels: [4]string{"A", "B", "X", "Y"}, shoulders: [4]string{"LB", "RB", "LT", "RT"}, sticks: [2]string{"LS", "RS"}, start: "menu", back: "view", startLabel: "Menu", backLabel: "View", startIcon: iconMenu, backIcon: iconView},
	{family: famPS, prefix: "ps", face: [4]string{"cross", "circle", "square", "triangle"}, faceLabels: [4]string{"Cross", "Circle", "Square", "Triangle"}, shapes: true, shoulders: [4]string{"L1", "R1", "L2", "R2"}, sticks: [2]string{"L3", "R3"}, start: "options", back: "share", startLabel: "Options", backLabel: "Share", startIcon: iconMenu, backIcon: iconShare},
	{family: famNintendo, prefix: "nintendo", face: [4]string{"b", "a", "y", "x"}, faceLabels: [4]string{"B", "A", "Y", "X"}, shoulders: [4]string{"L", "R", "ZL", "ZR"}, sticks: [2]string{"LS", "RS"}, start: "plus", back: "minus", startLabel: "+", backLabel: "-", startIcon: iconPlus, backIcon: iconMinus},
}

func gamepads() []glyph {
	var out []glyph
	byIcon := map[string]int{}
	add := func(fam, token, icon, label string, a func() *art) {
		if i, ok := byIcon[icon]; ok {
			out[i].binds = append(out[i].binds, binding{fam, token})
			return
		}
		byIcon[icon] = len(out)
		out = append(out, glyph{device: Gamepad, icon: icon, label: label, art: a(), binds: []binding{{fam, token}}})
	}
	shoulderTokens := [4]string{"left_shoulder", "right_shoulder", "left_trigger", "right_trigger"}
	stickTokens := [2]string{"left_stick", "right_stick"}
	for _, f := range padFamilies {
		name := func(s string) string {
			if f.prefix == "" {
				return "gamepad_" + s
			}
			return "gamepad_" + f.prefix + "_" + s
		}
		for i, token := range faceButtons {
			switch {
			case f.prefix == "":
				add(f.family, token, name(token), f.faceLabels[i], func() *art { return positional(i) })
			case f.shapes:
				add(f.family, token, name(f.face[i]), f.faceLabels[i], func() *art { return shapeArt(i) })
			default:
				add(f.family, token, name(f.face[i]), f.faceLabels[i], func() *art { return roundText(f.faceLabels[i]) })
			}
		}
		for i, token := range shoulderTokens {
			label := f.shoulders[i]
			add(f.family, token, name(strings.ToLower(label)), label, func() *art { return shoulder(label, i%2 == 1, i >= 2) })
		}
		for i, token := range stickTokens {
			label := f.sticks[i]
			add(f.family, token, name(strings.ToLower(label)), label, func() *art { return stickArt(label, true) })
		}
		add(f.family, "start", name(f.start), f.startLabel, func() *art { return roundMarks(f.startIcon...) })
		add(f.family, "back", name(f.back), f.backLabel, func() *art { return roundMarks(f.backIcon...) })
	}
	// What looks the same on every family.
	dirNames := [4]string{"up", "right", "down", "left"}
	dirLabels := [4]string{"Up", "Right", "Down", "Left"}
	for _, f := range padFamilies {
		for dir, d := range dirNames {
			add(f.family, "dpad_"+d, "gamepad_dpad_"+d, "D-pad "+dirLabels[dir], func() *art { return dpadArt(dir) })
		}
		add(f.family, "dpad", "gamepad_dpad", "D-pad", func() *art { return dpadArt(-1) })
		for s, side := range [2]string{"left", "right"} {
			letter := [2]string{"L", "R"}[s]
			for dir, d := range dirNames {
				add(f.family, side+"_stick_"+d, "gamepad_"+side+"_stick_"+d, letter+" Stick "+dirLabels[dir], func() *art { return stickArt(letter, false, dir) })
			}
			add(f.family, side+"_stick_move", "gamepad_"+side+"_stick_move", letter+" Stick", func() *art { return stickArt(letter, false, up, right, down, left) })
		}
		add(f.family, "home", "gamepad_home", "Home", func() *art { return roundMarks(iconHome...) })
	}
	return out
}
