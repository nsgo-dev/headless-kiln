package localize

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Statuses of a baked box, worst first.
const (
	StatusMissingString = "missing-string"
	StatusMissingGlyphs = "missing-glyphs"
	StatusOverflow      = "overflow"
	StatusOK            = "ok"
)

// BoxReport is how one box of one locale came out.
type BoxReport struct {
	Name          string   `json:"name"`
	Key           string   `json:"key"`
	Text          string   `json:"text,omitempty"`
	Status        string   `json:"status"`
	Size          float64  `json:"size,omitempty"` // fitted em size in pixels
	MinSize       float64  `json:"minSize"`
	MaxSize       float64  `json:"maxSize"`
	Lines         int      `json:"lines,omitempty"`
	Direction     string   `json:"direction,omitempty"`
	Overflow      bool     `json:"overflow"`
	OverflowRule  string   `json:"overflowRule"` // fail or warn
	Reason        string   `json:"reason,omitempty"`
	MissingGlyphs []string `json:"missingGlyphs,omitempty"` // "U+4E2D Han"
}

// Failed reports whether the box fails its locale: a missing string or glyph always does, an overflow when its rule is fail.
func (r BoxReport) Failed() bool {
	switch r.Status {
	case StatusMissingString, StatusMissingGlyphs:
		return true
	case StatusOverflow:
		return r.OverflowRule == OverflowFail
	}
	return false
}

// Code is the diagnostic code of a box that is not ok.
func (r BoxReport) Code() string {
	switch r.Status {
	case StatusMissingString:
		return diag.CodeLocalizeMissingString
	case StatusMissingGlyphs:
		return diag.CodeLocalizeMissingGlyph
	}
	return diag.CodeLocalizeOverflow
}

// Message describes a box that is not ok, for diagnostics.
func (r BoxReport) Message(locale string) string {
	switch r.Status {
	case StatusMissingString:
		return fmt.Sprintf("%s: box %s: no string for key %q", locale, r.Name, r.Key)
	case StatusMissingGlyphs:
		return fmt.Sprintf("%s: box %s: no font has %s; pass a -font-fallback that covers them", locale, r.Name, strings.Join(r.MissingGlyphs, ", "))
	case StatusOverflow:
		return fmt.Sprintf("%s: box %s: text overflows at the minimum size %gpx: %s", locale, r.Name, r.MinSize, r.Reason)
	}
	return ""
}

// FitBox lays out box b's string for locale in a w by h area.
func FitBox(c *Chain, t *Table, locale string, b Box, w, h int) (Fit, BoxReport, error) {
	rep := BoxReport{Name: b.Name, Key: b.Key, MinSize: b.Size[0], MaxSize: b.Size[1], OverflowRule: b.Overflow}
	text, ok := t.Lookup(locale, b.Key)
	if !ok {
		rep.Status = StatusMissingString
		return Fit{}, rep, nil
	}
	fit, err := Layout(c, text, b.Style(float64(w), float64(h)))
	if err != nil {
		return Fit{}, rep, fmt.Errorf("box %s: %w", b.Name, err)
	}
	rep.Text, rep.Size, rep.Lines, rep.Direction, rep.Overflow, rep.Reason = text, fit.Size, len(fit.Lines), fit.Direction, fit.Overflow, fit.Reason
	for _, r := range fit.Missing {
		rep.MissingGlyphs = append(rep.MissingGlyphs, quoteRune(r)+" "+Script(r))
	}
	switch {
	case len(fit.Missing) > 0:
		rep.Status = StatusMissingGlyphs
	case fit.Overflow:
		rep.Status = StatusOverflow
	default:
		rep.Status = StatusOK
	}
	return fit, rep, nil
}

// BakeTexture draws every box of tex for locale over base (or over tex's background when base is nil), and returns the text run each drawn box left for CheckRuns.
func BakeTexture(c *Chain, t *Table, locale string, tex *TextureRecipe, base image.Image) (*image.NRGBA, []BoxReport, []Run, error) {
	w, h := tex.Width, tex.Height
	if base != nil {
		bw, bh := base.Bounds().Dx(), base.Bounds().Dy()
		if w == 0 && h == 0 {
			w, h = bw, bh
		} else if w != bw || h != bh {
			return nil, nil, nil, fmt.Errorf("texture is %dx%d but its image is %dx%d", w, h, bw, bh)
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if base != nil {
		draw.Draw(img, img.Rect, base, base.Bounds().Min, draw.Src)
	} else if tex.Background != "" {
		bg, err := ParseColor(tex.Background)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("background: %w", err)
		}
		draw.Draw(img, img.Rect, image.NewUniform(bg), image.Point{}, draw.Src)
	}
	var reps []BoxReport
	var runs []Run
	for _, b := range tex.Boxes {
		col := color.NRGBA{255, 255, 255, 255}
		if b.Color != "" {
			var err error
			if col, err = ParseColor(b.Color); err != nil {
				return nil, nil, nil, fmt.Errorf("box %s: color: %w", b.Name, err)
			}
		}
		rect := image.Rect(b.Rect[0], b.Rect[1], b.Rect[0]+b.Rect[2], b.Rect[1]+b.Rect[3])
		fit, rep, err := FitBox(c, t, locale, b, rect.Dx(), rect.Dy())
		if err != nil {
			return nil, nil, nil, err
		}
		if rep.Status != StatusMissingString {
			mask := Coverage(c, fit, rect.Dx(), rect.Dy(), 0, 0)
			runs = append(runs, newRun(c, fit, b.Name, rep.Text, rect, col, mask, img))
			Paint(img, mask, rect.Min, col)
		}
		reps = append(reps, rep)
	}
	return img, reps, runs, nil
}

// SignPainter returns a sign text painter (scene.SignSpec.DrawText) that lays out box b's string for locale in the sign's text area, with the sign's drop shadow, and records its report in *rep and the run it drew, over the shadow, in *run.
func SignPainter(c *Chain, t *Table, locale string, b Box, rep *BoxReport, run **Run, errOut *error) func(base, emis *image.NRGBA, rect image.Rectangle, fg, shadow color.NRGBA) {
	return func(base, emis *image.NRGBA, rect image.Rectangle, fg, shadow color.NRGBA) {
		fit, r, err := FitBox(c, t, locale, b, rect.Dx(), rect.Dy())
		*rep = r
		if err != nil {
			*errOut = err
			return
		}
		if r.Status == StatusMissingString {
			return
		}
		col := fg
		if b.Color != "" {
			if col, err = ParseColor(b.Color); err != nil {
				*errOut = fmt.Errorf("color: %w", err)
				return
			}
		}
		off := max(1, math.Round(fit.Size/16))
		Paint(base, Coverage(c, fit, rect.Dx(), rect.Dy(), off, off), rect.Min, shadow)
		mask := Coverage(c, fit, rect.Dx(), rect.Dy(), 0, 0)
		r2 := newRun(c, fit, b.Name, r.Text, rect, col, mask, base)
		*run = &r2
		Paint(base, mask, rect.Min, col)
		if emis != nil {
			Paint(emis, mask, rect.Min, col)
		}
	}
}

// ParseColor parses '#rrggbb' or '#rrggbbaa'.
func ParseColor(s string) (color.NRGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) != 6 && len(h) != 8 {
		return color.NRGBA{}, fmt.Errorf("want '#rrggbb' or '#rrggbbaa', got %q", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("want '#rrggbb' or '#rrggbbaa', got %q", s)
	}
	if len(h) == 6 {
		v = v<<8 | 0xff
	}
	return color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

// Manifest is the localize.json written beside the baked locales.
type Manifest struct {
	Version int            `json:"version"`
	Recipe  string         `json:"recipe"`
	GOARCH  string         `json:"goarch"`
	Fonts   []string       `json:"fonts"`
	Locales []LocaleReport `json:"locales"`
}

// LocaleReport is what one locale baked to, with paths relative to the manifest.
type LocaleReport struct {
	Locale  string      `json:"locale"`
	OK      bool        `json:"ok"`
	Texture string      `json:"texture"`
	Model   string      `json:"model,omitempty"`
	Boxes   []BoxReport `json:"boxes"`
	// With -a11y, A11y is each drawn box's readability, and A11yHeatmap the overlay -a11y-heatmap wrote.
	A11y        []RunCheck `json:"a11y,omitempty"`
	A11yHeatmap string     `json:"a11yHeatmap,omitempty"`
	// A pseudo locale also names its mode, the locale it was made from and the string table it was written to.
	Pseudo     string `json:"pseudo,omitempty"`
	PseudoFrom string `json:"pseudoFrom,omitempty"`
	Strings    string `json:"strings,omitempty"`
}
