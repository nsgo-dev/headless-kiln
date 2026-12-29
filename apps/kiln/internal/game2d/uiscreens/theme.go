package uiscreens

import (
	"fmt"
	"image"
	"image/draw"
	_ "image/png" // theme images are PNGs
	"io/fs"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/nsgo-game/pkg/gameui/gamewidget"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/uikit"
)

// Theme is an NSGo Game theme file loaded from its project, with what the screens take from it.
type Theme struct {
	// Path is the theme's project-relative path, which the screens name.
	Path string
	File *resource.Theme
	// UI is the theme applied over gameui's screen default, its image style boxes loaded, as BuildScreen draws with it.
	UI   gamewidget.Theme
	Look Look

	fsys   fs.FS
	images map[string]image.Image
}

// Look is what the screens' own nodes take from the theme: plates carry the theme's panel picture behind a body filled with the picture's middle colour, so text on them is checked against the colour it is drawn on.
type Look struct {
	// Panel is the project-relative path of the panel type's nine-slice image, empty when the theme pictures no panel.
	Panel string `json:"panel,omitempty"`
	// Insets are the panel image's nine-slice insets, left, top, right and bottom, in points.
	Insets [4]float32 `json:"insets"`
	// Fill is the colour plate bodies are filled with: the panel image's middle, else the theme's panel background.
	Fill string `json:"fill"`
	// Backdrop fills the screen behind the title and settings menus: the theme's panel background darkened.
	Backdrop string `json:"backdrop"`
	// Text is the colour of text on plates; Title the colour of the logo slot's text on the backdrop.
	Text  string `json:"text"`
	Title string `json:"title"`
	// Danger fills the health bar where the theme has no picture for a progress bar's fill.
	Danger string `json:"danger"`
}

// LoadTheme reads the theme at path, project-relative in fsys, with its images and their import sidecars.
func LoadTheme(fsys fs.FS, path string) (*Theme, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, fmt.Errorf("uiscreens: read theme: %w", err)
	}
	file, err := resource.ParseAs[*resource.Theme](data)
	if err != nil {
		return nil, fmt.Errorf("uiscreens: theme %s: %w", path, err)
	}
	t := &Theme{Path: path, File: file, fsys: fsys, images: map[string]image.Image{}}
	base := gamewidget.DefaultTheme()
	base.Font.Size = core.Points(gamewidget.DefaultScreenFontSize)
	base.TextMeasurer = func(text string, font core.Font) (float32, float32) {
		return gamewidget.MeasureScreenText(text, float32(font.Size))
	}
	t.UI = file.ApplyWithImages(base, t.nineSlice)
	look, err := t.look()
	if err != nil {
		return nil, err
	}
	t.Look = look
	return t, nil
}

// image decodes the project image at path once.
func (t *Theme) image(path string) (image.Image, bool) {
	if img, ok := t.images[path]; ok {
		return img, img != nil
	}
	var img image.Image
	if f, err := t.fsys.Open(path); err == nil {
		img, _, _ = image.Decode(f)
		f.Close()
	}
	t.images[path] = img
	return img, img != nil
}

// insets reads the nine-slice insets from the import sidecar beside the image at path.
func (t *Theme) insets(path string) (gamewidget.NineSliceInsets, bool) {
	data, err := fs.ReadFile(t.fsys, path+importsettings.Suffix)
	if err != nil {
		return gamewidget.NineSliceInsets{}, false
	}
	side, err := importsettings.Parse(data)
	if err != nil || side.Image == nil || side.Image.NineSlice == nil {
		return gamewidget.NineSliceInsets{}, false
	}
	ns := side.Image.NineSlice
	return gamewidget.NineSliceInsets{Left: float32(ns.Left), Top: float32(ns.Top), Right: float32(ns.Right), Bottom: float32(ns.Bottom)}, true
}

func (t *Theme) source(path string) (core.ImageSource, core.Bounds, bool) {
	img, ok := t.image(path)
	if !ok {
		return core.ImageSource{}, core.Bounds{}, false
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return core.ImageSource{Pixels: rgba}, core.Bounds{Size: core.Size{Width: core.Points(b.Dx()), Height: core.Points(b.Dy())}}, true
}

// nineSlice loads an image style box for ApplyWithImages.
func (t *Theme) nineSlice(path string) (gamewidget.NineSlice, bool) {
	src, rect, ok := t.source(path)
	if !ok {
		return gamewidget.NineSlice{}, false
	}
	in, _ := t.insets(path)
	return gamewidget.NineSlice{Image: src, Src: rect, Left: in.Left, Top: in.Top, Right: in.Right, Bottom: in.Bottom}, true
}

// Sprites resolves the screens' image nodes for ScreenBuildOptions.Sprites.
func (t *Theme) Sprites(path, _ string) (core.ImageSource, core.Bounds, bool) {
	return t.source(path)
}

// SpriteInsets resolves the screens' nine-slice image nodes for ScreenBuildOptions.SpriteInsets.
func (t *Theme) SpriteInsets(path, _ string) (gamewidget.NineSliceInsets, bool) {
	return t.insets(path)
}

// Themes loads the theme for ScreenBuildOptions.Themes.
func (t *Theme) Themes(path string) (*gamewidget.Theme, error) {
	if path != t.Path {
		return nil, fmt.Errorf("uiscreens: screen names theme %s, not %s", path, t.Path)
	}
	th := t.UI
	return &th, nil
}

func (t *Theme) look() (Look, error) {
	c := t.File.Colors
	fill, err := parseColor(c.PanelBackground, t.UI.PanelBackground)
	if err != nil {
		return Look{}, fmt.Errorf("uiscreens: theme %s panelBackground: %w", t.Path, err)
	}
	text, err := parseColor(c.Text, t.UI.Text)
	if err != nil {
		return Look{}, fmt.Errorf("uiscreens: theme %s text: %w", t.Path, err)
	}
	// The backdrop is the theme's panel background darkened, and a translucent panel picture shows it through.
	backdrop := darken(fill, backdropDarken)
	var l Look
	if st := t.File.Types["panel"].Normal; st != nil {
		if box, ok := t.File.StyleBoxes[st.Box]; ok && box.Kind == "image" {
			img, ok := t.image(box.Image)
			in, hasInsets := t.insets(box.Image)
			if ok && hasInsets {
				b := img.Bounds()
				mid := toRGBA(img.At(b.Min.X+int(in.Left)+(b.Dx()-int(in.Left+in.Right))/2, b.Min.Y+int(in.Top)+(b.Dy()-int(in.Top+in.Bottom))/2))
				l.Panel = box.Image
				l.Insets = [4]float32{in.Left, in.Top, in.Right, in.Bottom}
				fill = over(mid, backdrop)
			}
		}
	}
	if st := t.File.Types["label"].Normal; st != nil && st.TextColor != "" {
		if lc, err := parseColor(st.TextColor, 0); err == nil {
			text = lc
		}
	}
	l.Fill, l.Backdrop, l.Text = hex(fill), hex(backdrop), hex(text)
	l.Title = hex(readable(text, backdrop))
	l.Danger = uikit.DangerColor
	return l, nil
}

// backdropDarken is how far the menu backdrop darkens the plates' fill.
const backdropDarken = 0.3

type rgba struct{ r, g, b, a float64 }

func parseColor(css string, fallback core.Color) (rgba, error) {
	c := fallback
	if css != "" {
		var err error
		if c, err = colora11y.ParseCSS(css); err != nil {
			return rgba{}, err
		}
	}
	r, g, b, a := c.Components()
	return rgba{r, g, b, a}, nil
}

func toRGBA(c interface{ RGBA() (r, g, b, a uint32) }) rgba {
	r, g, b, a := c.RGBA()
	if a == 0 {
		return rgba{}
	}
	// Unpremultiply.
	return rgba{float64(r) / float64(a), float64(g) / float64(a), float64(b) / float64(a), float64(a) / 0xffff}
}

func over(top, under rgba) rgba {
	return rgba{top.r*top.a + under.r*(1-top.a), top.g*top.a + under.g*(1-top.a), top.b*top.a + under.b*(1-top.a), 1}
}

func darken(c rgba, f float64) rgba {
	return rgba{c.r * (1 - f), c.g * (1 - f), c.b * (1 - f), 1}
}

func hex(c rgba) string {
	b := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", b(c.r), b(c.g), b(c.b))
}

func luminance(c rgba) float64 {
	lin := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.r) + 0.7152*lin(c.g) + 0.0722*lin(c.b)
}

func contrast(a, b rgba) float64 {
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// readable is text when it reads on bg at 4.5:1, else whichever of white and near-black reads better.
func readable(text, bg rgba) rgba {
	if contrast(text, bg) >= gamewidget.MinTextContrastRatio {
		return text
	}
	white, ink := rgba{1, 1, 1, 1}, rgba{0.07, 0.08, 0.1, 1}
	if contrast(white, bg) >= contrast(ink, bg) {
		return white
	}
	return ink
}
