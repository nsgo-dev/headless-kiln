package cliuv

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/project"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/importsidecar"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// CharsFileSuffix names the characters file -font-sidecar writes beside a font: NotoSansSC.otf.chars.txt beside NotoSansSC.otf.
const CharsFileSuffix = ".chars.txt"

// defaultFontChars are the characters -font-sidecar adds to the strings' own by default: the space and the digits, which a game formats into {placeholders} that the string tables do not spell out.
const defaultFontChars = " 0123456789"

// maxFontPadding bounds -font-padding.
const maxFontPadding = 256

// FontSidecarReport is one font whose NSGo Game import sidecar -font-sidecar pointed at the characters its strings use.
type FontSidecarReport struct {
	Font          string   `json:"font"`
	Sidecar       string   `json:"sidecar"`
	CharsFile     string   `json:"charsFile"` // the characters file, as the sidecar names it from the project root
	Locales       []string `json:"locales"`
	Chars         int      `json:"chars"`
	MissingGlyphs []string `json:"missingGlyphs,omitempty"` // "U+4E2D Han"
}

// fontSidecarPlan is one -font-sidecar value: a .ttf or .otf font and, after '=', the locales whose strings it draws.
type fontSidecarPlan struct {
	font    string
	locales []string
}

// parseFontSidecars checks the -font-sidecar values before anything is baked.
func parseFontSidecars(values []string) ([]fontSidecarPlan, error) {
	var plans []fontSidecarPlan
	for _, v := range values {
		var p fontSidecarPlan
		p.font = v
		if i := strings.LastIndex(v, "="); i >= 0 {
			p.font = v[:i]
			for _, l := range strings.Split(v[i+1:], ",") {
				if l = strings.TrimSpace(l); l != "" && !slices.Contains(p.locales, l) {
					p.locales = append(p.locales, l)
				}
			}
			if len(p.locales) == 0 {
				return nil, clicore.Usagef("-font-sidecar %q names no locale after '='", v)
			}
		}
		// NSGo Game bakes a font target from a TrueType or OpenType file only when In ends in .ttf or .otf; any other path is a folder of glyph images, which refuses charsFile (project.FontTarget.GlyphFolder).
		if ext := strings.ToLower(filepath.Ext(p.font)); ext != ".ttf" && ext != ".otf" {
			return nil, clicore.Usagef("-font-sidecar %q must be a .ttf or .otf font", p.font)
		}
		if st, err := os.Stat(p.font); err != nil {
			return nil, clicore.Usagef("-font-sidecar: %v", err)
		} else if !st.Mode().IsRegular() {
			return nil, clicore.Usagef("-font-sidecar %q is not a file", p.font)
		}
		for _, q := range plans {
			if a, b := filepath.Clean(q.font), filepath.Clean(p.font); a == b {
				return nil, clicore.Usagef("-font-sidecar names %s twice", p.font)
			}
		}
		plans = append(plans, p)
	}
	return plans, nil
}

// checkFontChars checks -font-chars: characters NSGo Game can bake, as its own charsFile reading keeps them.
func checkFontChars(chars string) error {
	for _, r := range chars {
		if r == '\uFFFD' || unicode.IsControl(r) {
			return clicore.Usagef("-font-chars may not hold control characters or invalid UTF-8, got %q", chars)
		}
	}
	return nil
}

// writeFontSidecars writes each font's characters file beside it and points the font block of its import sidecar at it, keeping every other key; size and padding replace the sidecar's when set. shipped are the locales a font without its own draws.
func writeFontSidecars(plans []fontSidecarPlan, table *localize.Table, shipped []string, extra string, size int, padding *int) ([]FontSidecarReport, []diag.Diagnostic, error) {
	var reports []FontSidecarReport
	var diags []diag.Diagnostic
	for _, p := range plans {
		locales := p.locales
		if len(locales) == 0 {
			locales = shipped
		}
		for _, l := range locales {
			if !slices.Contains(table.Locales, l) {
				return nil, nil, clicore.Usagef("-font-sidecar %s: locale %q is in no string table (have %s)", p.font, l, strings.Join(table.Locales, ", "))
			}
		}
		chars := table.FontChars(locales, extra)
		data, err := os.ReadFile(p.font)
		if err != nil {
			return nil, nil, err
		}
		f, err := localize.ParseFont(filepath.Base(p.font), data)
		if err != nil {
			return nil, nil, clicore.Usagef("-font-sidecar: %v", err)
		}
		missing, err := localize.MissingGlyphs(f, chars)
		if err != nil {
			return nil, nil, err
		}
		root, err := climesh.NSGoProjectRoot(filepath.Dir(p.font))
		if err != nil {
			return nil, nil, err
		}
		charsPath := p.font + CharsFileSuffix
		abs, err := filepath.Abs(charsPath)
		if err != nil {
			return nil, nil, err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, nil, err
		}
		rel = filepath.ToSlash(rel)
		if err := project.ValidateFontCharsFile(rel); err != nil {
			return nil, nil, fmt.Errorf("-font-sidecar %s: %w", p.font, err)
		}
		if err := mediaexr.WriteFile(charsPath, []byte(chars+"\n")); err != nil {
			return nil, nil, err
		}
		sidecar, err := importsidecar.Update(p.font, func(sf *importsettings.File) {
			if sf.Font == nil {
				sf.Font = &importsettings.Font{}
			}
			sf.Font.CharsFile = rel
			if size > 0 {
				sf.Font.Size = size
			}
			if padding != nil {
				pad := *padding
				sf.Font.Padding = &pad
			}
		})
		if err != nil {
			return nil, nil, clicore.Usagef("-font-sidecar: %v", err)
		}
		r := FontSidecarReport{Font: p.font, Sidecar: sidecar, CharsFile: rel, Locales: locales, Chars: len([]rune(chars)), MissingGlyphs: missing}
		if len(missing) > 0 {
			list := missing
			if len(list) > 10 {
				list = append(slices.Clone(list[:10]), "...")
			}
			diags = append(diags, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLocalizeMissingGlyph, Stage: diag.StageBuild, File: p.font, Field: "font-sidecar", Message: fmt.Sprintf("%s has no glyph for %d of the %d characters its strings use, which NSGo Game leaves out of the baked font: %s", filepath.Base(p.font), len(missing), r.Chars, strings.Join(list, ", "))})
		}
		reports = append(reports, r)
	}
	return reports, diags, nil
}
