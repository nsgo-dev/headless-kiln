// Package uiscreens writes starter NSGo Game gameui screens for kiln uiscreens: a title menu, a pause menu, a settings menu and a HUD, as *.screen.yaml files that draw with a kiln uikit theme, with their English string table and a list of the callbacks a game binds.
//
// Every screen is laid out in design points scaled from a 640x360 landscape or 360x640 portrait canvas, keeps its controls inside the display safe area through root-level anchors, gives every button, slider and toggle a touch target of at least 44 points and an explicit focus order, and sits its text on plates whose fill is the colour the text is drawn on, so gamewidget.CheckScreen measures contrast against what the player sees.
package uiscreens

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gameui/gamewidget"
	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo/core"
)

// Screens are the screens a set can hold, in the order they are written.
var Screens = []string{"title", "pause", "settings", "hud"}

// Orientations are the layouts a set can be written for.
var Orientations = []string{"landscape", "portrait"}

// Default design widths, and the range -design-width takes.
const (
	DefaultLandscapeWidth = 640
	DefaultPortraitWidth  = 360
	MinDesignWidth        = 240
	MaxDesignWidth        = 3840
)

// StringsFile is the English string table every screen's text keys are in.
const StringsFile = "uiscreens.en.strings.yaml"

// ManifestFile lists each screen's callbacks, bindings and slots.
const ManifestFile = "uiscreens.json"

// Options configure a set.
type Options struct {
	Screens     []string // from Screens; empty means all
	Orientation string   // from Orientations; empty means landscape
	DesignWidth float32  // 0 means the orientation's default
	Theme       *Theme
}

// Screen is one written screen.
type Screen struct {
	Name string
	File string // <name>.screen.yaml
	Doc  *gamewidget.ScreenDoc
	Data []byte
	Spec ScreenSpec
}

// ScreenSpec is what a game binds on a screen: every button's action, every slider's and toggle's setting, the game values its nodes bind and the empty slots it fills.
type ScreenSpec struct {
	Screen   string     `json:"screen"`
	File     string     `json:"file"`
	Buttons  []Control  `json:"buttons,omitempty"`
	Sliders  []Control  `json:"sliders,omitempty"`
	Toggles  []Control  `json:"toggles,omitempty"`
	Bindings []Binding  `json:"bindings,omitempty"`
	Slots    []Slot     `json:"slots,omitempty"`
	Focus    []string   `json:"focus"`
	Size     [2]float32 `json:"designSize"`
}

// Control is a button, slider or toggle by node ID with the action it triggers or the setting it changes. An action open:<screen> shows that screen, back returns to the one before, and the rest are the game's own. A toggle with a value is a radio button that sets the setting to it, in the radio group named after the setting.
type Control struct {
	ID      string `json:"id"`
	Action  string `json:"action,omitempty"`
	Setting string `json:"setting,omitempty"`
	Value   string `json:"value,omitempty"`
}

// Binding is a node property bound to a game value path through gamewidget.Bindings.
type Binding struct {
	ID       string `json:"id"`
	Property string `json:"property"`
	Path     string `json:"path"`
}

// Slot is an empty container a game fills, such as the title's logo or the HUD's minimap, by its node ID in BuiltScreen.Nodes.
type Slot struct {
	ID     string     `json:"id"`
	Size   [2]float32 `json:"size"`
	Detail string     `json:"detail"`
}

// Set is a generated set of screens.
type Set struct {
	Orientation string
	Width       float32
	Height      float32
	Screens     []Screen
	// Text is the English string table, which Strings encodes.
	Text     map[string]string
	Strings  []byte
	Manifest []byte
}

// Issue is a problem gamewidget.CheckScreen finds in a screen.
type Issue struct {
	Screen   string   `json:"screen"`
	Code     string   `json:"code"`
	Severity string   `json:"severity"`
	Node     string   `json:"node,omitempty"`
	Devices  []string `json:"devices,omitempty"`
	Message  string   `json:"message"`
}

// Check runs NSGo Game's gamewidget.CheckScreen over every screen with the theme and the English strings, as go tool game check does, on the reference devices of the set's orientation, measuring contrast against the backdrop where no ancestor fills the text's box.
func (set *Set) Check(t *Theme) []Issue {
	backdrop, _ := core.ParseColor(t.Look.Backdrop)
	var out []Issue
	for _, sc := range set.Screens {
		for _, is := range gamewidget.CheckScreen(sc.Doc, gamewidget.ScreenCheckOptions{Theme: &t.UI, Locales: map[string]map[string]string{"en": set.Text}, FallbackBackdrop: backdrop}) {
			sev := "error"
			if is.Severity == gamewidget.SeverityWarning {
				sev = "warning"
			}
			out = append(out, Issue{Screen: sc.Name, Code: string(is.Code), Severity: sev, Node: is.NodeID, Devices: is.Devices, Message: is.Message})
		}
	}
	return out
}

// DesignSize returns the design canvas for an orientation and width: 16:9 landscape or 9:16 portrait, the height rounded to a whole point.
func DesignSize(orientation string, width float32) (float32, float32) {
	if orientation == "portrait" {
		return width, float32(math.Round(float64(width) * 16 / 9))
	}
	return width, float32(math.Round(float64(width) * 9 / 16))
}

// Generate writes the screens.
func Generate(opts Options) (*Set, error) {
	if opts.Theme == nil {
		return nil, fmt.Errorf("uiscreens: no theme")
	}
	orientation := opts.Orientation
	if orientation == "" {
		orientation = "landscape"
	}
	if !slices.Contains(Orientations, orientation) {
		return nil, fmt.Errorf("uiscreens: unknown orientation %q", orientation)
	}
	names := opts.Screens
	if len(names) == 0 {
		names = Screens
	}
	w := opts.DesignWidth
	if w == 0 {
		w = DefaultLandscapeWidth
		if orientation == "portrait" {
			w = DefaultPortraitWidth
		}
	}
	if w < MinDesignWidth || w > MaxDesignWidth || w != float32(math.Round(float64(w))) {
		return nil, fmt.Errorf("uiscreens: design width %v is not a whole number from %d to %d", w, MinDesignWidth, MaxDesignWidth)
	}
	width, height := DesignSize(orientation, w)
	b := newBuilder(orientation, width, height, opts.Theme)
	set := &Set{Orientation: orientation, Width: width, Height: height}
	var specs []ScreenSpec
	for _, name := range Screens {
		if !slices.Contains(names, name) {
			continue
		}
		doc, spec := b.screen(name)
		data, err := gamewidget.EncodeScreen(doc)
		if err != nil {
			return nil, fmt.Errorf("uiscreens: encode %s: %w", name, err)
		}
		parsed, err := gamewidget.ParseScreen(data)
		if err != nil {
			return nil, fmt.Errorf("uiscreens: %s does not parse back: %w", name, err)
		}
		set.Screens = append(set.Screens, Screen{Name: name, File: spec.File, Doc: parsed, Data: data, Spec: spec})
		specs = append(specs, spec)
	}
	if len(set.Screens) == 0 {
		return nil, fmt.Errorf("uiscreens: no screens among %v", names)
	}
	table := &l10n.StringTable{Version: l10n.StringTableVersion, Locale: "en", Strings: b.strings}
	strs, err := l10n.EncodeYAML(table)
	if err != nil {
		return nil, fmt.Errorf("uiscreens: string table: %w", err)
	}
	set.Strings, set.Text = strs, b.strings
	manifest, err := json.MarshalIndent(struct {
		Theme       string       `json:"theme"`
		Strings     string       `json:"strings"`
		Orientation string       `json:"orientation"`
		Screens     []ScreenSpec `json:"screens"`
	}{opts.Theme.Path, StringsFile, orientation, specs}, "", "  ")
	if err != nil {
		return nil, err
	}
	set.Manifest = append(manifest, '\n')
	return set, nil
}
