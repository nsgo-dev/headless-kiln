// Package pixellint checks 2D game sprites for the mistakes pixel artists look for by eye: colours off the palette, orphan pixels, jaggies, doubles, mixels, anti-aliased edges and banding. It is the engine of kiln pixellint, imports only the standard library, and gives the same issues for the same pixels.
package pixellint

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
)

// The rules, by id.
const (
	RulePalette = "palette"
	RuleOrphans = "orphans"
	RuleJaggies = "jaggies"
	RuleDoubles = "doubles"
	RuleMixels  = "mixels"
	RuleAAEdges = "aa-edges"
	RuleBanding = "banding"
)

// Severities, the strings of Kiln's diagnostics.
const (
	Error   = "error"
	Warning = "warning"
)

// Rules are every rule in the order they run and issues are listed.
var Rules = []string{RulePalette, RuleOrphans, RuleJaggies, RuleDoubles, RuleMixels, RuleAAEdges, RuleBanding}

// Severity is the severity of a rule's issues: palette and mixel mistakes are errors, the others warnings, since some art breaks them on purpose.
func Severity(rule string) string {
	if rule == RulePalette || rule == RuleMixels {
		return Error
	}
	return Warning
}

// Describe is one line about what a rule flags.
func Describe(rule string) string {
	switch rule {
	case RulePalette:
		return "Colours outside the palette, or more colours than the limit when no palette is given."
	case RuleOrphans:
		return "Single opaque pixels whose colour matches none of their 8 neighbours."
	case RuleJaggies:
		return "Irregular steps in the outline, such as runs of 1-2-1-3 pixels where a line or curve wants an even or steadily changing rhythm."
	case RuleDoubles:
		return "L-shaped corners in a 1-pixel line, where a pixel joins two neighbours that already touch diagonally."
	case RuleMixels:
		return "Pixels drawn at another scale than the sprite's, and sprites upscaled by a factor that is not a whole number."
	case RuleAAEdges:
		return "Semi-transparent edge pixels, and outline pixels blending the outline colour into the fill, on a sprite meant to be hard-edged."
	case RuleBanding:
		return "A band of one shade between a darker and a lighter one that keeps its width along a stair-step, so the shading reads as parallel stripes."
	}
	return ""
}

// MaxIssuesPerRule bounds the issues one rule reports for one sprite; the rest are counted in Result.Omitted.
const MaxIssuesPerRule = 100

// MaxListedPixels bounds Issue.Pixels; Issue.Count is the full number.
const MaxListedPixels = 64

// DefaultMaxColors is the colour limit without a palette.
const DefaultMaxColors = 32

// Options choose what Lint checks.
type Options struct {
	// Palette is the allowed colours; nil checks the colour count against MaxColors instead.
	Palette []color.RGBA
	// MaxColors is the most distinct colours a sprite may have without a palette; 0 means no limit.
	MaxColors int
	// Scale is the size of one art pixel in image pixels; 0 detects it.
	Scale int
	// Rules are the rules to run; nil runs them all.
	Rules []string
}

// Point is a pixel of the image, from its top left corner.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Issue is one mistake a rule found.
type Issue struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	// X and Y are the issue's first pixel in the image, in reading order.
	X int `json:"x"`
	Y int `json:"y"`
	// Count is how many art pixels the issue covers.
	Count int `json:"count"`
	// Pixels are the top left image pixels of up to MaxListedPixels of those art pixels, in reading order.
	Pixels []Point `json:"pixels"`
	// Marks are the image rectangles of all of them, for the overlay.
	Marks []image.Rectangle `json:"-"`
}

// Result is what Lint found in one sprite.
type Result struct {
	// Scale is the size of one art pixel in image pixels, and ScaleDetected whether Lint detected it.
	Scale         int  `json:"scale"`
	ScaleDetected bool `json:"scaleDetected"`
	// Upscale is the factor of a non-whole-number upscale the mixels rule found, 0 when none.
	Upscale float64 `json:"upscale,omitempty"`
	// Colors is how many distinct colours the visible art pixels have.
	Colors int     `json:"colors"`
	Issues []Issue `json:"issues"`
	// Omitted counts the issues past MaxIssuesPerRule, by rule.
	Omitted map[string]int `json:"omitted,omitempty"`
}

// ParseRules reads a comma-separated rule list; "all" or "" is every rule.
func ParseRules(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "all" {
		return slices.Clone(Rules), nil
	}
	set := map[string]bool{}
	for _, r := range strings.Split(s, ",") {
		r = strings.ToLower(strings.TrimSpace(r))
		if !slices.Contains(Rules, r) {
			return nil, fmt.Errorf("unknown rule %q; the rules are %s", r, strings.Join(Rules, ", "))
		}
		set[r] = true
	}
	var out []string
	for _, r := range Rules {
		if set[r] {
			out = append(out, r)
		}
	}
	return out, nil
}

// Lint checks the sprite in rect r of img.
func Lint(img *image.NRGBA, r image.Rectangle, opt Options) Result {
	r = r.Intersect(img.Rect)
	rules := opt.Rules
	if rules == nil {
		rules = Rules
	}
	on := func(rule string) bool { return slices.Contains(rules, rule) }
	res := Result{Scale: opt.Scale, Issues: []Issue{}}
	if r.Empty() {
		res.Scale = max(res.Scale, 1)
		return res
	}
	sc := scaleInfo{s: opt.Scale}
	if sc.s <= 0 {
		sc = detectScale(img, r)
		res.ScaleDetected = true
	} else {
		sc.px, sc.py = gridPhase(img, r, sc.s)
	}
	res.Scale = sc.s
	g := newGrid(img, r, sc)
	res.Colors = g.colorCount()

	var all []Issue
	add := func(rule string, issues []Issue) {
		slices.SortStableFunc(issues, func(a, b Issue) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })
		if len(issues) > MaxIssuesPerRule {
			if res.Omitted == nil {
				res.Omitted = map[string]int{}
			}
			res.Omitted[rule] = len(issues) - MaxIssuesPerRule
			issues = issues[:MaxIssuesPerRule]
		}
		all = append(all, issues...)
	}
	for _, rule := range Rules {
		if !on(rule) {
			continue
		}
		switch rule {
		case RulePalette:
			add(rule, g.palette(opt))
		case RuleOrphans:
			add(rule, g.orphans())
		case RuleJaggies:
			add(rule, g.jaggies())
		case RuleDoubles:
			add(rule, g.doubles())
		case RuleMixels:
			issues, up := mixels(img, r, sc, opt.Scale <= 0)
			res.Upscale = up
			add(rule, issues)
		case RuleAAEdges:
			add(rule, g.aaEdges())
		case RuleBanding:
			add(rule, g.banding())
		}
	}
	res.Issues = append(res.Issues, all...)
	return res
}

// newIssue makes an issue of rule from its rectangles, which it sorts into reading order.
func newIssue(rule, msg string, marks []image.Rectangle) Issue {
	slices.SortFunc(marks, func(a, b image.Rectangle) int {
		return cmp.Or(cmp.Compare(a.Min.Y, b.Min.Y), cmp.Compare(a.Min.X, b.Min.X))
	})
	is := Issue{Rule: rule, Severity: Severity(rule), Message: msg, Count: len(marks), Marks: marks, Pixels: []Point{}}
	if len(marks) > 0 {
		is.X, is.Y = marks[0].Min.X, marks[0].Min.Y
	}
	for _, m := range marks[:min(len(marks), MaxListedPixels)] {
		is.Pixels = append(is.Pixels, Point{m.Min.X, m.Min.Y})
	}
	return is
}

// hexColor writes c as #rrggbb, with the alpha when it is not opaque.
func hexColor(c color.NRGBA) string {
	if c.A != 255 {
		return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// plural is n with noun, adding s unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
