package touchkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
)

// MaxScale is the largest atlas scale.
const MaxScale = 4

// DrawOptions configure Generate.
type DrawOptions struct {
	Style          string
	FG, BG, Accent color.NRGBA
	Scales         []int // empty means 1
}

// Sprite is one sprite of the kit, its size in points. Part is what it draws, body (a button, a d-pad or a stick's base) or knob (a stick's), and State is idle, pressed or, for a d-pad, the direction drawn pressed, such as up_pressed.
type Sprite struct {
	Name    string `json:"name"`
	Control string `json:"control"`
	Part    string `json:"part"`
	State   string `json:"state"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	p       part
}

// Atlas is the kit packed at one scale.
type Atlas struct {
	Scale  int
	Image  *image.NRGBA
	Frames map[string]mediasprite.SpriteRect // by sprite name, in pixels from the top left
}

// Kit is a set of drawn touch controls; Regions name each control's sprites by role, in layout order, for meta.controls.
type Kit struct {
	Layout  input.TouchLayout
	Sprites []Sprite
	Atlases []Atlas
	Regions []ControlRegions
	look    look
}

// ControlRegions are the atlas regions of one control, keyed by role: idle and pressed for every control, knobIdle and knobPressed for a stick's knob, and a d-pad's direction pressed, such as up or upLeft.
type ControlRegions struct {
	ID      string            `json:"id"`
	Kind    string            `json:"kind"`
	Glyph   string            `json:"glyph,omitempty"`
	Regions map[string]string `json:"regions"`
}

// dpadDirs are the d-pad's pressed sprites: name suffix, region role and the arms lit (up, down, left, right).
var dpadDirs = []struct {
	name, role string
	arms       [4]bool
	diagonal   bool
}{
	{"up", "up", [4]bool{true, false, false, false}, false},
	{"down", "down", [4]bool{false, true, false, false}, false},
	{"left", "left", [4]bool{false, false, true, false}, false},
	{"right", "right", [4]bool{false, false, false, true}, false},
	{"up_left", "upLeft", [4]bool{true, false, true, false}, true},
	{"up_right", "upRight", [4]bool{true, false, false, true}, true},
	{"down_left", "downLeft", [4]bool{false, true, true, false}, true},
	{"down_right", "downRight", [4]bool{false, true, false, true}, true},
}

// KnobRadiusRatio is a stick knob's radius over its base's, as NSGo Game's DefaultVirtualStyle draws it.
var KnobRadiusRatio = float64(input.DefaultVirtualStyle().KnobRadiusRatio)

// stickRadius is a stick's base radius and knob travel at the reference size, as TouchControls places it: its radius, or half its size's smaller side.
func stickRadius(c input.TouchControlSpec) float64 {
	if c.Radius > 0 {
		return c.Radius
	}
	return min(c.Size.Width, c.Size.Height) / 2
}

func ptSize(v float64) int { return max(1, int(math.Round(v))) }

// sprites lists every sprite of the layout's controls of kinds NSGo Game registers, in layout order.
func sprites(l input.TouchLayout) ([]Sprite, []ControlRegions) {
	var out []Sprite
	var regions []ControlRegions
	for _, c := range l.Controls {
		cr := ControlRegions{ID: c.ID, Kind: c.Kind, Regions: map[string]string{}}
		add := func(name, partName, state, role string, w, h float64, p part) {
			out = append(out, Sprite{Name: name, Control: c.ID, Part: partName, State: state, Width: ptSize(w), Height: ptSize(h), p: p})
			cr.Regions[role] = name
		}
		switch c.Kind {
		case input.TouchKindButton:
			icon, letters := glyphOf(c.Icon, c.Text)
			cr.Glyph = icon
			if icon == "" {
				cr.Glyph = letters
			}
			shape := shapeDisc
			w, h := min(c.Size.Width, c.Size.Height), min(c.Size.Width, c.Size.Height)
			if c.Shape == input.TouchShapeRect {
				shape, w, h = shapeRect, c.Size.Width, c.Size.Height
			}
			add(c.ID+"_idle", "body", "idle", "idle", w, h, part{shape: shape, icon: icon, letters: letters})
			add(c.ID+"_pressed", "body", "pressed", "pressed", w, h, part{shape: shape, icon: icon, letters: letters, pressed: true})
		case input.TouchKindDPad:
			s := min(c.Size.Width, c.Size.Height)
			add(c.ID+"_idle", "body", "idle", "idle", s, s, part{shape: shapeDPad})
			for _, d := range dpadDirs {
				if d.diagonal && c.Ways != 8 {
					continue
				}
				add(c.ID+"_"+d.name+"_pressed", "body", d.name+"_pressed", d.role, s, s, part{shape: shapeDPad, dirs: d.arms})
			}
		case input.TouchKindStick:
			d := 2 * stickRadius(c)
			k := d * KnobRadiusRatio
			add(c.ID+"_idle", "body", "idle", "idle", d, d, part{shape: shapeStickBase})
			add(c.ID+"_pressed", "body", "pressed", "pressed", d, d, part{shape: shapeStickBase, pressed: true})
			add(c.ID+"_knob_idle", "knob", "idle", "knobIdle", k, k, part{shape: shapeKnob})
			add(c.ID+"_knob_pressed", "knob", "pressed", "knobPressed", k, k, part{shape: shapeKnob, pressed: true})
		default:
			continue
		}
		regions = append(regions, cr)
	}
	return out, regions
}

// SkinLayout returns the kit's layout with its controls skinned by the kit's sprites: Atlas names atlas, the atlas JSON's path relative to the layout file, and each control's skin its regions by role, which input.TouchControls.SetSkinRegions draws. An 8-way d-pad's skin holds no directions: TouchControls draws both of a diagonal's over the base, and each of kiln's direction sprites is the whole pad with one arm pressed, so the second would cover the first.
func (k *Kit) SkinLayout(atlas string) input.TouchLayout {
	l := k.Layout
	l.Atlas = atlas
	l.Controls = slices.Clone(l.Controls)
	for _, cr := range k.Regions {
		i := slices.IndexFunc(l.Controls, func(c input.TouchControlSpec) bool { return c.ID == cr.ID })
		r := cr.Regions
		skin := &input.TouchSkin{Idle: r["idle"], Pressed: r["pressed"], KnobIdle: r["knobIdle"], KnobPressed: r["knobPressed"]}
		if l.Controls[i].Kind == input.TouchKindDPad && l.Controls[i].Ways != 8 {
			skin.Up, skin.Down, skin.Left, skin.Right = r["up"], r["down"], r["left"], r["right"]
		}
		l.Controls[i].Skin = skin
	}
	return l
}

// atlasPad and atlasExtrude keep bilinear sampling of one sprite from reading its neighbours, as kiln uikit packs.
const (
	atlasPad     = 2
	atlasExtrude = 1
)

// Generate draws the sprites of the layout's controls and packs them at each scale.
func Generate(l input.TouchLayout, o DrawOptions) (*Kit, error) {
	if !slices.Contains(Styles, o.Style) {
		return nil, fmt.Errorf("touchkit: unknown style %q", o.Style)
	}
	scales := o.Scales
	if len(scales) == 0 {
		scales = []int{1}
	}
	k := &Kit{Layout: l, look: newLook(o.Style, o.FG, o.BG, o.Accent)}
	k.Sprites, k.Regions = sprites(l)
	if len(k.Sprites) == 0 {
		return nil, fmt.Errorf("touchkit: the layout has no button, d-pad or stick to draw")
	}
	for _, sc := range scales {
		if sc < 1 || sc > MaxScale {
			return nil, fmt.Errorf("touchkit: scale %d is not from 1 to %d", sc, MaxScale)
		}
		inputs := make([]mediasprite.SpriteAtlasInput, 0, len(k.Sprites))
		for _, s := range k.Sprites {
			inputs = append(inputs, mediasprite.SpriteAtlasInput{Name: s.Name, Image: k.look.paint(s.p, float64(s.Width), float64(s.Height), float64(sc))})
		}
		packed, err := mediasprite.PackSpriteAtlas(inputs, mediasprite.SpriteAtlasOptions{MaxSize: mediasprite.MaxSpriteAtlasMaxSize, Pad: atlasPad, Extrude: atlasExtrude, Pow2: true})
		if err != nil {
			return nil, fmt.Errorf("touchkit: pack the %dx atlas: %w", sc, err)
		}
		a := Atlas{Scale: sc, Image: packed.Image, Frames: map[string]mediasprite.SpriteRect{}}
		for _, e := range packed.Entries {
			a.Frames[e.Name] = e.Frame
		}
		k.Atlases = append(k.Atlases, a)
	}
	return k, nil
}

// Sprite returns the sprite named name.
func (k *Kit) Sprite(name string) (Sprite, bool) {
	i := slices.IndexFunc(k.Sprites, func(s Sprite) bool { return s.Name == name })
	if i < 0 {
		return Sprite{}, false
	}
	return k.Sprites[i], true
}

// Render draws the sprite named name at w x h points and ppu pixels a point, as the atlas holds it at its own size.
func (k *Kit) Render(name string, w, h, ppu float64) (*image.NRGBA, error) {
	s, ok := k.Sprite(name)
	if !ok {
		return nil, fmt.Errorf("touchkit: no sprite %q", name)
	}
	return k.look.paint(s.p, w, h, ppu), nil
}

// Stem names the files of the atlas at scale: name at 1x, name@<scale>x otherwise.
func Stem(name string, scale int) string {
	if scale == 1 {
		return name
	}
	return fmt.Sprintf("%s@%dx", name, scale)
}

// ---- Atlas JSON ----
//
// The atlas JSON is TexturePacker's JSON (Array), which NSGo Game's sprite.LoadAtlas reads, dividing frames by meta.scale so every scale measures them in points. meta.layout names the touch layout and meta.controls each control's regions by role, including the diagonals of an 8-way d-pad that a layout's skins have no place for.

type tpRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type tpSize struct {
	W int `json:"w"`
	H int `json:"h"`
}

type tpPoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type tpFrame struct {
	Filename         string  `json:"filename"`
	Frame            tpRect  `json:"frame"`
	Rotated          bool    `json:"rotated"`
	Trimmed          bool    `json:"trimmed"`
	SpriteSourceSize tpRect  `json:"spriteSourceSize"`
	SourceSize       tpSize  `json:"sourceSize"`
	Pivot            tpPoint `json:"pivot"`
}

// AtlasMeta is the meta object of the atlas JSON.
type AtlasMeta struct {
	App      string           `json:"app"`
	Version  string           `json:"version"`
	Image    string           `json:"image"`
	Format   string           `json:"format"`
	Size     tpSize           `json:"size"`
	Scale    string           `json:"scale"`
	Layout   string           `json:"layout"`
	Controls []ControlRegions `json:"controls"`
	Sprites  []Sprite         `json:"sprites"`
}

type tpAtlas struct {
	Frames []tpFrame `json:"frames"`
	Meta   AtlasMeta `json:"meta"`
}

// AtlasJSON writes the metadata of a, whose image is imageFile, for the touch layout layoutFile.
func (k *Kit) AtlasJSON(a *Atlas, imageFile, layoutFile string) ([]byte, error) {
	var doc tpAtlas
	for _, s := range k.Sprites {
		r := a.Frames[s.Name]
		doc.Frames = append(doc.Frames, tpFrame{Filename: s.Name, Frame: tpRect{r.X, r.Y, r.W, r.H}, SpriteSourceSize: tpRect{0, 0, r.W, r.H}, SourceSize: tpSize{r.W, r.H}, Pivot: tpPoint{0.5, 0.5}})
	}
	doc.Meta = AtlasMeta{App: "kiln touchkit", Version: "1", Image: imageFile, Format: "RGBA8888", Size: tpSize{a.Image.Bounds().Dx(), a.Image.Bounds().Dy()}, Scale: strconv.Itoa(a.Scale), Layout: layoutFile, Controls: k.Regions, Sprites: k.Sprites}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EncodePNG encodes img as kiln writes PNGs.
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
