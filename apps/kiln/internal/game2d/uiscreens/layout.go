package uiscreens

import (
	"math"

	gw "github.com/nsgo-dev/nsgo-game/pkg/gameui/gamewidget"
)

// Sizes in points on the 360-point short side, scaled with the design.
const (
	margin   = 12 // from the safe area's edges
	gap      = 6  // between controls
	padding  = 8  // inside plate bodies
	control  = 44 // button, slider and toggle height, the touch target minimum
	caption  = 16 // section label height
	textSize = 13
	headSize = 18
	logoSize = 28
)

type builder struct {
	portrait bool
	w, h     float32
	s        float32
	theme    *Theme
	look     Look
	strings  map[string]string

	// per screen
	spec  ScreenSpec
	focus int
}

func newBuilder(orientation string, w, h float32, t *Theme) *builder {
	return &builder{portrait: orientation == "portrait", w: w, h: h, s: min(w, h) / 360, theme: t, look: t.Look, strings: map[string]string{}}
}

// u scales a size in points on the 360-point short side to the design.
func (b *builder) u(v float32) float32 { return float32(math.Round(float64(v * b.s))) }

// hit is the height of a control, never under the touch minimum.
func (b *builder) hit() float32 { return max(gw.MinTouchTargetSize, b.u(control)) }

func (b *builder) text(key, value string) string {
	b.strings[key] = value
	return key
}

func ptr[T any](v T) *T { return &v }

func (b *builder) screen(name string) (*gw.ScreenDoc, ScreenSpec) {
	b.spec = ScreenSpec{Screen: name, File: name + ".screen.yaml", Size: [2]float32{b.w, b.h}}
	b.focus = 0
	var nodes []gw.ScreenNodeDoc
	switch name {
	case "title":
		nodes = b.title()
	case "pause":
		nodes = b.pause()
	case "settings":
		nodes = b.settings()
	case "hud":
		nodes = b.hud()
	}
	orientation := gw.ScreenOrientationLandscape
	if b.portrait {
		orientation = gw.ScreenOrientationPortrait
	}
	doc := &gw.ScreenDoc{Version: gw.ScreenMinVersion, Name: name, DesignWidth: b.w, DesignHeight: b.h, ScaleMode: gw.ScreenScaleFit, Orientation: orientation, Theme: b.theme.Path, Nodes: nodes}
	return doc, b.spec
}

// ---- nodes ----

func (b *builder) nextFocus() int {
	b.focus++
	return b.focus
}

func (b *builder) button(id, key, label, action string, width float32) gw.ScreenNodeDoc {
	b.spec.Buttons = append(b.spec.Buttons, Control{ID: id, Action: action})
	b.spec.Focus = append(b.spec.Focus, id)
	return gw.ScreenNodeDoc{ID: id, Type: gw.NodeButton, TextKey: b.text(key, label), Width: width, Height: b.hit(), FontSize: b.u(textSize), FocusOrder: b.nextFocus(), TouchHitSize: b.hit()}
}

func (b *builder) slider(id, key, label, setting string, value, width float32) gw.ScreenNodeDoc {
	b.spec.Sliders = append(b.spec.Sliders, Control{ID: id, Setting: setting})
	b.spec.Bindings = append(b.spec.Bindings, Binding{ID: id, Property: "value", Path: setting})
	b.spec.Focus = append(b.spec.Focus, id)
	return gw.ScreenNodeDoc{ID: id, Type: gw.NodeSlider, TextKey: b.text(key, label), Width: width, Height: b.hit(), FontSize: b.u(textSize), Min: 0, Max: 1, Step: 0.1, Value: value, Bind: map[string]string{"value": setting}, FocusOrder: b.nextFocus(), TouchHitSize: b.hit()}
}

// toggle is a switch for a boolean setting, or with value a radio button in the group of setting's values.
func (b *builder) toggle(id, key, label, setting, value string, checked bool, width float32) gw.ScreenNodeDoc {
	n := gw.ScreenNodeDoc{ID: id, Type: gw.NodeToggle, TextKey: b.text(key, label), Width: width, Height: b.hit(), FontSize: b.u(textSize), Checked: checked, FocusOrder: b.nextFocus(), TouchHitSize: b.hit()}
	c := Control{ID: id, Setting: setting, Value: value}
	if value != "" {
		n.Group = setting
	} else {
		n.Style = "switch"
		// A theme's switch variation of toggle, as kiln uikit writes, pictures switches; the toggle type pictures radio buttons.
		if v, ok := b.theme.File.Variations["switch"]; ok && v.Base == "toggle" {
			n.Variation = "switch"
		}
		n.Bind = map[string]string{"state": setting}
		b.spec.Bindings = append(b.spec.Bindings, Binding{ID: id, Property: "state", Path: setting})
	}
	b.spec.Toggles = append(b.spec.Toggles, c)
	b.spec.Focus = append(b.spec.Focus, id)
	return n
}

func (b *builder) label(id, key, value string, width, height, size float32) gw.ScreenNodeDoc {
	n := gw.ScreenNodeDoc{ID: id, Type: gw.NodeLabel, Width: width, Height: height, FontSize: b.u(size)}
	if key != "" {
		n.TextKey = b.text(key, value)
	}
	return n
}

func (b *builder) vbox(id string, width, height float32, children ...gw.ScreenNodeDoc) gw.ScreenNodeDoc {
	return gw.ScreenNodeDoc{ID: id, Type: gw.NodeVBox, Width: width, Height: height, Spacing: b.u(gap), Children: children}
}

func (b *builder) hbox(id string, width, height float32, children ...gw.ScreenNodeDoc) gw.ScreenNodeDoc {
	return gw.ScreenNodeDoc{ID: id, Type: gw.NodeHBox, Width: width, Height: height, Spacing: b.u(gap), Children: children}
}

// backdrop fills the whole display behind a menu, notch and all.
func (b *builder) backdrop(color string) gw.ScreenNodeDoc {
	return gw.ScreenNodeDoc{ID: "backdrop", Type: gw.NodeColorRect, Anchor: gw.AnchorFill, SafeArea: ptr(false), Background: color, AccessibleHidden: true}
}

// plateSize is the outer size of a plate whose body holds w x h of content inside its padding.
func (b *builder) plateSize(w, h float32) (float32, float32) {
	in := b.look.Insets
	p := 2 * b.u(padding)
	return w + p + in[0] + in[2], h + p + in[1] + in[3]
}

// plate is a container at anchor holding the theme's panel picture and, inset by its nine-slice border, a body filled with the picture's middle colour, which holds content (w x h, inside the body's padding) anchored to fill it.
func (b *builder) plate(id string, anchor gw.ScreenAnchor, x, y, w, h float32, content gw.ScreenNodeDoc) gw.ScreenNodeDoc {
	in := b.look.Insets
	pw, ph := b.plateSize(w, h)
	p := b.u(padding)
	body := gw.ScreenNodeDoc{ID: id + "_body", Type: gw.NodeContainer, Anchor: gw.AnchorTopLeft, Offset: &gw.ScreenOffsetDoc{X: in[0], Y: in[1]}, Width: pw - in[0] - in[2], Height: ph - in[1] - in[3], Background: b.look.Fill}
	content.Anchor = gw.AnchorTopLeft
	content.Offset = &gw.ScreenOffsetDoc{X: p, Y: p}
	body.Children = []gw.ScreenNodeDoc{content}
	n := gw.ScreenNodeDoc{ID: id, Type: gw.NodeContainer, Anchor: anchor, Width: pw, Height: ph}
	if x != 0 || y != 0 {
		n.Offset = &gw.ScreenOffsetDoc{X: x, Y: y}
	}
	if b.look.Panel != "" {
		n.Children = append(n.Children, gw.ScreenNodeDoc{ID: id + "_frame", Type: gw.NodeImage, Anchor: gw.AnchorFill, Sprite: b.look.Panel, Scale: gw.ImageScaleNineSlice, AccessibleHidden: true})
	} else {
		body.CornerRadius = b.u(8)
	}
	n.Children = append(n.Children, body)
	return n
}

// ---- screens ----

func (b *builder) title() []gw.ScreenNodeDoc {
	m := b.u(margin)
	bw := b.u(200)
	logoW, logoH := b.u(320), b.u(64)
	if b.portrait {
		bw, logoW, logoH = b.w-2*m-b.plateExtra(), b.w-2*m, b.u(120)
	}
	items := b.vbox("menu_items", bw, 0,
		b.button("start", "title.start", "Start", "start", bw),
		b.button("continue", "title.continue", "Continue", "continue", bw),
		b.button("settings", "title.settings", "Settings", "open:settings", bw),
		b.button("quit", "title.quit", "Quit", "quit", bw),
	)
	items.Children[1].Bind = map[string]string{"enabled": "save.available"}
	b.spec.Bindings = append(b.spec.Bindings, Binding{ID: "continue", Property: "enabled", Path: "save.available"})
	items.Height = 4*b.hit() + 3*b.u(gap)
	logo := gw.ScreenNodeDoc{ID: "logo", Type: gw.NodeContainer, Anchor: gw.AnchorTopCenter, Offset: &gw.ScreenOffsetDoc{Y: m}, Width: logoW, Height: logoH, Background: b.look.Backdrop, Children: []gw.ScreenNodeDoc{
		{ID: "logo_text", Type: gw.NodeLabel, Anchor: gw.AnchorCenter, TextKey: b.text("title.name", "Game Title"), FontSize: b.u(logoSize), TextColor: b.look.Title, SizeMode: gw.SizeFitText},
	}}
	b.spec.Slots = append(b.spec.Slots, Slot{ID: "logo", Size: [2]float32{logoW, logoH}, Detail: "the game's logo; logo_text holds its name until one is mounted"})
	menuY := m
	if b.portrait {
		menuY = b.u(48)
	}
	return []gw.ScreenNodeDoc{
		b.backdrop(b.look.Backdrop),
		logo,
		b.plate("menu", gw.AnchorBottomCenter, 0, menuY, bw, items.Height, items),
	}
}

// plateExtra is how much wider a plate is than its content.
func (b *builder) plateExtra() float32 {
	w, _ := b.plateSize(0, 0)
	return w
}

func (b *builder) pause() []gw.ScreenNodeDoc {
	bw := b.u(200)
	if b.portrait {
		bw = b.u(240)
	}
	head := b.label("pause_title", "pause.title", "Paused", bw, b.u(24), headSize)
	items := b.vbox("pause_items", bw, 0,
		head,
		b.button("resume", "pause.resume", "Resume", "resume", bw),
		b.button("settings", "pause.settings", "Settings", "open:settings", bw),
		b.button("quit_to_title", "pause.quit", "Quit to Title", "open:title", bw),
	)
	items.Height = b.u(24) + 3*b.hit() + 3*b.u(gap)
	return []gw.ScreenNodeDoc{
		b.backdrop("#000000a0"),
		b.plate("pause_menu", gw.AnchorCenter, 0, 0, bw, items.Height, items),
	}
}

func (b *builder) settings() []gw.ScreenNodeDoc {
	g := b.u(gap)
	colW := b.u(270)
	if b.portrait {
		colW = b.w - 2*b.u(margin) - b.plateExtra()
	}
	backW := b.u(88)
	header := b.hbox("header", colW, b.hit(),
		b.button("back", "settings.back", "Back", "back", backW),
		b.label("settings_title", "settings.title", "Settings", colW-backW-g, b.hit(), headSize),
	)
	section := func(id, key, value string) gw.ScreenNodeDoc {
		return b.label(id, key, value, colW, b.u(caption), textSize)
	}
	audio := []gw.ScreenNodeDoc{
		section("audio_label", "settings.audio", "Audio"),
		b.slider("master_volume", "settings.master", "Master", "settings.audio.master", 0.8, colW),
		b.slider("music_volume", "settings.music", "Music", "settings.audio.music", 0.7, colW),
		b.slider("effects_volume", "settings.effects", "Effects", "settings.audio.effects", 0.7, colW),
	}
	langW := (colW - 2*g) / 3
	langW = float32(math.Floor(float64(langW)))
	display := []gw.ScreenNodeDoc{
		section("display_label", "settings.display", "Display"),
		b.toggle("fullscreen", "settings.fullscreen", "Fullscreen", "settings.display.fullscreen", "", true, colW),
		b.toggle("vsync", "settings.vsync", "VSync", "settings.display.vsync", "", true, colW),
		section("language_label", "settings.language", "Language"),
		b.hbox("languages", colW, b.hit(),
			b.toggle("language_en", "settings.language.en", "English", "settings.language", "en", true, langW),
			b.toggle("language_de", "settings.language.de", "Deutsch", "settings.language", "de", false, langW),
			b.toggle("language_es", "settings.language.es", "Español", "settings.language", "es", false, langW),
		),
	}
	colH := func(nodes []gw.ScreenNodeDoc) float32 {
		var h float32
		for _, n := range nodes {
			h += n.Height
		}
		return h + float32(len(nodes)-1)*g
	}
	var body gw.ScreenNodeDoc
	var bw, bh float32
	if b.portrait {
		all := append(append([]gw.ScreenNodeDoc{header}, audio...), display...)
		bw, bh = colW, colH(all)
		body = b.vbox("settings_items", bw, bh, all...)
	} else {
		cols := b.u(16)
		left := b.vbox("audio", colW, colH(audio), audio...)
		right := b.vbox("display", colW, colH(display), display...)
		rowH := max(left.Height, right.Height)
		left.Height, right.Height = rowH, rowH
		bw, bh = 2*colW+cols, header.Height+g+rowH
		row := b.hbox("columns", bw, rowH, left, right)
		row.Spacing = cols
		header.Width = bw
		header.Children[1].Width = bw - backW - g
		body = b.vbox("settings_items", bw, bh, header, row)
	}
	return []gw.ScreenNodeDoc{
		b.backdrop(b.look.Backdrop),
		b.plate("settings_menu", gw.AnchorCenter, 0, 0, bw, bh, body),
	}
}

func (b *builder) hud() []gw.ScreenNodeDoc {
	m, g := b.u(margin), b.u(gap)
	barW, barH, tagW, mapSide := b.u(120), b.u(16), b.u(24), b.u(96)
	if b.portrait {
		barW, mapSide = b.u(100), b.u(84)
	}
	bar := func(id, key, value, path string) gw.ScreenNodeDoc {
		tag := b.label(id+"_label", key, value, tagW, barH, textSize)
		p := gw.ScreenNodeDoc{ID: id, Type: gw.NodeProgressBar, Width: barW, Height: barH, Min: 0, Max: 100, Value: 100, Bind: map[string]string{"value": path}, AccessibleName: value}
		b.spec.Bindings = append(b.spec.Bindings, Binding{ID: id, Property: "value", Path: path})
		return b.hbox(id+"_row", tagW+g+barW, barH, tag, p)
	}
	health := bar("health", "hud.health", "HP", "player.health")
	// A colour of the bar's own is a plain rectangle over the whole bar, so it only stands in where the theme pictures no fill.
	if v, ok := b.theme.File.Variations["danger_bar"]; ok && v.Base == "progress_bar" {
		health.Children[1].Variation = "danger_bar"
	} else if b.theme.File.Types["progress_bar"].Parts["fill"].Normal == "" {
		health.Children[1].FillColor = b.look.Danger
	}
	statusW, statusH := tagW+g+barW, 2*barH+g
	status := b.vbox("status_rows", statusW, statusH, health, bar("energy", "hud.energy", "EN", "player.energy"))
	scoreW, scoreH := b.u(120), b.u(20)
	value := gw.ScreenNodeDoc{ID: "score_value", Type: gw.NodeLabel, Width: scoreW - b.u(48) - g, Height: scoreH, FontSize: b.u(headSize), Bind: map[string]string{"text": "player.score"}}
	b.spec.Bindings = append(b.spec.Bindings, Binding{ID: "score_value", Property: "text", Path: "player.score"})
	score := b.hbox("score_row", scoreW, scoreH, b.label("score_label", "hud.score", "Score", b.u(48), scoreH, textSize), value)
	pause := b.button("pause", "hud.pause", "II", "open:pause", b.hit())
	pause.Anchor = gw.AnchorTopRight
	pause.Offset = &gw.ScreenOffsetDoc{X: m, Y: m}
	minimap := gw.ScreenNodeDoc{ID: "minimap", Type: gw.NodeContainer, Width: mapSide, Height: mapSide, AccessibleName: "Minimap"}
	b.spec.Slots = append(b.spec.Slots, Slot{ID: "minimap", Size: [2]float32{mapSide, mapSide}, Detail: "the game's minimap"})
	_, statusPlateH := b.plateSize(statusW, statusH)
	scoreAnchor, scoreX, scoreY := gw.AnchorTopCenter, float32(0), m
	if b.portrait {
		scoreAnchor, scoreX, scoreY = gw.AnchorTopLeft, m, m+statusPlateH+g
	}
	return []gw.ScreenNodeDoc{
		b.plate("status", gw.AnchorTopLeft, m, m, statusW, statusH, status),
		b.plate("score", scoreAnchor, scoreX, scoreY, scoreW, scoreH, score),
		pause,
		b.plate("map", gw.AnchorTopRight, m, m+b.hit()+g, mapSide, mapSide, minimap),
	}
}
