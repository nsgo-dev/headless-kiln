package localize

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Readability thresholds of kiln localize -a11y.
const (
	// MinContrast and MinContrastLarge are WCAG 2.x success criterion 1.4.3's minimum contrast ratios for normal and large text.
	MinContrast      = 4.5
	MinContrastLarge = 3
	// LargePx and LargeBoldPx are WCAG's large text, 18 points or 14 points bold, in CSS pixels of 1/96 inch.
	LargePx     = 24
	LargeBoldPx = 56.0 / 3
	// DefaultMinTextPx is the default smallest x-height (cap height for text without lowercase letters) in display pixels: half of Xbox Accessibility Guideline 101's 18 px minimum text body height, ascender to descender, at 1080p on PC, since a text face's x-height is about half its body height.
	DefaultMinTextPx = 9
)

// Run is the text one box drew into a baked texture: where its glyphs are and what was under them before they were painted.
type Run struct {
	Box   string
	Text  string
	Size  float64 // em size in texture pixels
	Color color.NRGBA
	Rect  image.Rectangle // the box in texture pixels
	// Mask is the glyphs' coverage over Rect.
	Mask *image.Alpha
	// Under holds the distinct colours under the glyphs' pixels that are at least half covered (or, for glyphs that cover no pixel that much, under their most covered pixels), composited over black and sorted.
	Under []core.Color
	// XHeight and CapHeight are in ems of the font most of the glyphs come from; Bold is whether every glyph's font is bold.
	XHeight, CapHeight float64
	Bold               bool
	// Lower is whether the text has a lowercase letter, so its x-height is what readers see.
	Lower bool
}

// newRun records the run fit draws in col through mask over dst, before it is painted.
func newRun(c *Chain, fit Fit, box, text string, rect image.Rectangle, col color.NRGBA, mask *image.Alpha, dst *image.NRGBA) Run {
	r := Run{Box: box, Text: text, Size: fit.Size, Color: col, Rect: rect, Mask: mask}
	peak := uint8(0)
	for _, m := range mask.Pix {
		peak = max(peak, m)
	}
	if peak > 0 {
		cut := min(128, peak)
		seen := map[core.Color]bool{}
		b := mask.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if mask.Pix[(y-b.Min.Y)*mask.Stride+(x-b.Min.X)] < cut {
					continue
				}
				p := image.Pt(x+rect.Min.X, y+rect.Min.Y)
				if !p.In(dst.Rect) {
					continue
				}
				seen[overBlack(dst.NRGBAAt(p.X, p.Y))] = true
			}
		}
		for u := range seen {
			r.Under = append(r.Under, u)
		}
		slices.Sort(r.Under)
	}
	counts := make([]int, len(c.Fonts))
	for _, g := range fit.Glyphs {
		counts[g.Font]++
	}
	most := 0
	for i, n := range counts {
		if n > counts[most] {
			most = i
		}
	}
	r.XHeight, r.CapHeight = c.Fonts[most].xHeight, c.Fonts[most].capHeight
	r.Bold = len(fit.Glyphs) > 0
	for _, g := range fit.Glyphs {
		r.Bold = r.Bold && c.Fonts[g.Font].bold
	}
	r.Lower = strings.IndexFunc(text, unicode.IsLower) >= 0
	return r
}

func toCore(c color.NRGBA) core.Color {
	return core.Color(uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A))
}

func overBlack(c color.NRGBA) core.Color { return toCore(c).Over(core.Color(0x000000ff)) }

func hexColor(c core.Color) string {
	if c&0xff == 0xff {
		return fmt.Sprintf("#%06x", uint32(c)>>8)
	}
	return fmt.Sprintf("#%08x", uint32(c))
}

// A11yOptions are kiln localize -a11y's settings.
type A11yOptions struct {
	// Scale is how many display pixels one texture pixel covers where the text is seen.
	Scale float64
	// MinPx is the smallest x-height, or cap height, in display pixels.
	MinPx float64
}

// Simulated colour vision deficiencies, in report order.
var cvdModes = []a11y.ColorVision{a11y.VisionProtanopia, a11y.VisionDeuteranopia, a11y.VisionTritanopia}

// CVDContrast is a run's worst contrast as one colour vision deficiency sees it.
type CVDContrast struct {
	Vision     string  `json:"vision"` // protanopia, deuteranopia or tritanopia
	Contrast   float64 `json:"contrast"`
	Background string  `json:"background"`
}

// RunCheck is how readable one run of one baked variant is.
type RunCheck struct {
	Box string `json:"box"`
	// Size is the em size in display pixels, and Large whether WCAG counts it as large text.
	Size        float64 `json:"size"`
	Large       bool    `json:"large"`
	Color       string  `json:"color"`
	MinContrast float64 `json:"minContrast"`
	// Contrast is the lowest WCAG contrast ratio between the text colour and a colour under its glyphs, Background; both are absent when the run covers no pixel.
	Contrast   float64       `json:"contrast,omitempty"`
	Background string        `json:"background,omitempty"`
	CVD        []CVDContrast `json:"cvd,omitempty"`
	// XHeight and CapHeight are in display pixels; Height names the one held to MinPx.
	XHeight   float64 `json:"xHeight"`
	CapHeight float64 `json:"capHeight"`
	Height    string  `json:"height"` // x-height or cap-height
	MinPx     float64 `json:"minPx"`
	// LowContrast, LowContrastCVD and TooSmall are its findings.
	LowContrast    bool `json:"lowContrast"`
	LowContrastCVD bool `json:"lowContrastCvd"`
	TooSmall       bool `json:"tooSmall"`
}

// Checked is the height held to MinPx, in display pixels: XHeight or CapHeight.
func (r RunCheck) Checked() float64 {
	if r.Height == "x-height" {
		return r.XHeight
	}
	return r.CapHeight
}

// ContrastUnder returns the lowest WCAG contrast ratio of fg over the colours under, after simulating vision (a11y.VisionNormal for none), and the colour it is against; fg's alpha is composited over each.
func ContrastUnder(fg core.Color, under []core.Color, vision a11y.ColorVision) (float64, core.Color) {
	worst, at := math.Inf(1), core.Color(0)
	for _, bg := range under {
		f := fg
		if f&0xff < 0xff {
			f = f.Over(bg)
		}
		b := bg
		if vision != a11y.VisionNormal {
			f, b = a11y.Simulate(f, vision), a11y.Simulate(b, vision)
		}
		if r := a11y.ContrastRatio(f, b); r < worst {
			worst, at = r, bg
		}
	}
	return worst, at
}

// CheckRun measures run's contrast, its contrast under each colour vision deficiency and its x-height or cap height.
func CheckRun(run Run, o A11yOptions) RunCheck {
	size := run.Size * o.Scale
	large := size >= LargePx || run.Bold && size >= LargeBoldPx
	rc := RunCheck{Box: run.Box, Size: round2(size), Large: large, Color: hexColor(toCore(run.Color)), MinContrast: MinContrast, MinPx: o.MinPx}
	if large {
		rc.MinContrast = MinContrastLarge
	}
	fg := toCore(run.Color)
	if len(run.Under) > 0 {
		c, at := ContrastUnder(fg, run.Under, a11y.VisionNormal)
		rc.Contrast, rc.Background = floor2(c), hexColor(at)
		rc.LowContrast = c < rc.MinContrast
		for _, m := range cvdModes {
			cc, cat := ContrastUnder(fg, run.Under, m)
			rc.CVD = append(rc.CVD, CVDContrast{Vision: m.String(), Contrast: floor2(cc), Background: hexColor(cat)})
			// A run that fails without simulation is reported once, as low contrast.
			rc.LowContrastCVD = rc.LowContrastCVD || !rc.LowContrast && cc < rc.MinContrast
		}
	}
	rc.XHeight, rc.CapHeight = round2(run.XHeight*size), round2(run.CapHeight*size)
	h := run.CapHeight * size
	rc.Height = "cap-height"
	if run.Lower {
		h, rc.Height = run.XHeight*size, "x-height"
	}
	rc.TooSmall = h < o.MinPx
	return rc
}

// CheckRuns checks every run of one variant.
func CheckRuns(runs []Run, o A11yOptions) []RunCheck {
	out := make([]RunCheck, 0, len(runs))
	for _, r := range runs {
		out = append(out, CheckRun(r, o))
	}
	return out
}

// floor2 truncates a ratio to two decimals, so a ratio just under a threshold never prints as meeting it.
func floor2(v float64) float64 { return math.Floor(v*100) / 100 }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Diagnostics returns the run's findings in variant (the texture's path) of locale, located at the box's field.
func (r RunCheck) Diagnostics(locale, variant string, scale float64) []diag.Diagnostic {
	kind := "normal"
	if r.Large {
		kind = "large"
	}
	at := fmt.Sprintf("%s: %s: run %s", locale, variant, r.Box)
	var ds []diag.Diagnostic
	add := func(code, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageBuild, Field: r.Box, Message: at + ": " + msg, Fix: fix})
	}
	if r.LowContrast {
		add(diag.CodeLocalizeLowContrast, fmt.Sprintf("contrast %.2f:1 of %s on %s is below %g:1 for %s text (WCAG 1.4.3)", r.Contrast, r.Color, r.Background, r.MinContrast, kind),
			"darken or lighten the text colour or the background under it")
	}
	if r.LowContrastCVD {
		var parts []string
		for _, c := range r.CVD {
			if c.Contrast < r.MinContrast {
				parts = append(parts, fmt.Sprintf("%.2f:1 under %s on %s", c.Contrast, c.Vision, c.Background))
			}
		}
		add(diag.CodeLocalizeLowContrastCVD, fmt.Sprintf("contrast %.2f:1 drops to %s, below %g:1 for %s text", r.Contrast, strings.Join(parts, " and "), r.MinContrast, kind),
			"separate the text from its background by lightness, not only by hue")
	}
	if r.TooSmall {
		add(diag.CodeLocalizeTextTooSmall, fmt.Sprintf("%s %gpx at display scale %g is below %gpx", r.Height, r.Checked(), scale, r.MinPx),
			"raise the box's minimum size, make the box larger or shorten the text")
	}
	return ds
}

// Heatmap colours: a run with low contrast, low contrast for a colour vision deficiency only, too small only, and readable.
var (
	HeatLowContrast = color.NRGBA{0xff, 0x3b, 0x30, 0xff}
	HeatCVD         = color.NRGBA{0xff, 0x9f, 0x0a, 0xff}
	HeatTooSmall    = color.NRGBA{0xbf, 0x5a, 0xf2, 0xff}
	HeatOK          = color.NRGBA{0x30, 0xd1, 0x58, 0xff}
)

// Heatmap returns tex dimmed to grey with each run's glyphs and box outline in the colour of its worst finding.
func Heatmap(tex *image.NRGBA, runs []Run, checks []RunCheck) *image.NRGBA {
	out := image.NewNRGBA(tex.Rect)
	for y := tex.Rect.Min.Y; y < tex.Rect.Max.Y; y++ {
		for x := tex.Rect.Min.X; x < tex.Rect.Max.X; x++ {
			r, g, b, _ := overBlack(tex.NRGBAAt(x, y)).Components()
			v := uint8(math.Round((0.2126*r + 0.7152*g + 0.0722*b) * 0.35 * 255))
			out.SetNRGBA(x, y, color.NRGBA{v, v, v, 0xff})
		}
	}
	for i, run := range runs {
		col := HeatOK
		switch c := checks[i]; {
		case c.LowContrast:
			col = HeatLowContrast
		case c.LowContrastCVD:
			col = HeatCVD
		case c.TooSmall:
			col = HeatTooSmall
		}
		Paint(out, run.Mask, run.Rect.Min, col)
		rect := run.Rect.Intersect(out.Rect)
		if rect.Empty() {
			continue
		}
		for x := rect.Min.X; x < rect.Max.X; x++ {
			out.SetNRGBA(x, rect.Min.Y, col)
			out.SetNRGBA(x, rect.Max.Y-1, col)
		}
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			out.SetNRGBA(rect.Min.X, y, col)
			out.SetNRGBA(rect.Max.X-1, y, col)
		}
	}
	return out
}
