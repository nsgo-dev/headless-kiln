package palettecheck

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// noFixHint is what a finding suggests when no nearby colour clears it.
const noFixHint = "no nearby colour clears it under every vision: tell them apart by shape, icon, pattern or text as well, as Xbox Accessibility Guideline 103 asks, or pick another colour"

// Diagnostics returns an error for each too-close pair and each pair below its ratio, at the line of the colour to change in data when file is set.
func Diagnostics(r *Report, file string, data []byte) []diag.Diagnostic {
	var out []diag.Diagnostic
	add := func(field, msg, fix, code string) {
		d := diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageInspect, File: file, Message: msg, Fix: fix}
		if file != "" {
			d.Field = field
			d.Locate(data)
		}
		out = append(out, d)
	}
	for _, s := range r.Sets {
		fixes := map[int]Fix{}
		for _, f := range s.Fixes {
			fixes[f.Index] = f
		}
		for _, c := range s.Confusable {
			var under []string
			for _, d := range c.Visions {
				under = append(under, fmt.Sprintf("%g under %s", d.DeltaE, d.Vision))
			}
			msg := fmt.Sprintf("%s: %s %s and %s %s are CIEDE2000 %s, below %g", s.Name, c.A, s.Colors[c.AIndex].Hex, c.B, s.Colors[c.BIndex].Hex, strings.Join(under, ", "), s.MinDeltaE)
			at := c.BIndex
			fix := noFixHint
			if f, ok := fixes[c.BIndex]; ok {
				fix = fmt.Sprintf("use %s for %s (CIEDE2000 %g from it)", f.To, f.Name, f.DeltaE)
			} else if f, ok := fixes[c.AIndex]; ok {
				at, fix = c.AIndex, fmt.Sprintf("use %s for %s (CIEDE2000 %g from it)", f.To, f.Name, f.DeltaE)
			}
			if fix != noFixHint && !s.Fixed {
				fix += "; that alone does not clear the whole set"
			}
			add(loaderr.Join("sets", s.Index, "colors", at), msg, fix, diag.CodePaletteConfusable)
		}
		for _, p := range s.Pairs {
			if len(p.Low) == 0 {
				continue
			}
			var low []string
			for _, r := range p.Ratios {
				if slices.Contains(p.Low, r.Vision) {
					low = append(low, fmt.Sprintf("%g:1 under %s", r.Ratio, r.Vision))
				}
			}
			kind := "text"
			if p.Large {
				kind = "large text and icons"
			}
			msg := fmt.Sprintf("%s: %s %s on %s is %s, below %g:1 for %s (WCAG 1.4.3)", s.Name, p.Name, p.FG, p.BG, strings.Join(low, ", "), p.Target, kind)
			fix := "no foreground of its hue reaches the ratio on this background under every vision; change the background"
			if p.Fix != "" {
				fix = fmt.Sprintf("use fg %s, which keeps its hue and meets %g:1 under every vision", p.Fix, p.Target)
			}
			add(loaderr.Join("sets", s.Index, "pairs", p.Index, "fg"), msg, fix, diag.CodePaletteLowContrast)
		}
	}
	return out
}

// Fixed returns f with each suggested colour in place, names kept, for -fix.
func Fixed(f *File, r *Report) *File {
	out := &File{Version: f.Version}
	for i, s := range f.Sets {
		c := s
		c.Colors = append([]string(nil), s.Colors...)
		c.Pairs = append([]Pair(nil), s.Pairs...)
		for _, fx := range r.Sets[i].Fixes {
			if s.Kind == KindContrast {
				c.Pairs[fx.Index].FG = fx.To
				continue
			}
			if name, _, ok := strings.Cut(s.Colors[fx.Index], "="); ok {
				c.Colors[fx.Index] = strings.TrimSpace(name) + "=" + fx.To
			} else {
				c.Colors[fx.Index] = fx.To
			}
		}
		out.Sets = append(out.Sets, c)
	}
	return out
}
