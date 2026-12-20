package cliuv

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
)

// localizeCommand bakes localized variants of a sign or texture from string tables.
var LocalizeCommand = &cliassemble2.Command{
	Name:    "localize",
	Summary: "Bake localized variants of a sign or text-bearing texture from CSV, gettext or XLIFF string tables",
	Args:    "<file.localize.yaml>",
	Define:  defineLocalize,
}

type LocalizeResult struct {
	clicore.JSONResult
	Dir      string                  `json:"dir"`
	Manifest string                  `json:"manifest"`
	GOARCH   string                  `json:"goarch"`
	Fonts    []string                `json:"fonts"`
	Locales  []localize.LocaleReport `json:"locales"`
	// AssetManifest is how -manifest left NSGo Game's localized asset manifest.
	AssetManifest *localize.AssetManifestReport `json:"assetManifest,omitempty"`
	FontSidecars  []FontSidecarReport           `json:"fontSidecars,omitempty"` // the fonts -font-sidecar pointed at the characters their strings use
}

// Limits of -a11y-scale and -a11y-min-px.
const (
	maxA11yScale = 64
	maxA11yMinPx = 1024
)

// localeName is what a locale may be called, since it names a directory.
var localeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_@.-]*$`)

func defineLocalize(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		out, fontArg, locales, overflow  string
		pseudo, pseudoLocale, pseudoFrom string
		pseudoExpand                     float64
		tables, fallbacks                clicore.MultiFlag
		spec, asJSON                     bool
		a11yOn, a11yHeatmap              bool
		a11yScale, a11yMinPx             float64
		manifest                         manifestFlag
		manifestDirs                     clicore.MultiFlag
		manifestRoot, manifestBase       string
		fontSidecars                     clicore.MultiFlag
		fontChars                        string
		fontSize, fontPadding            int
	)
	fs.StringVar(&out, "o", "", "output `directory`: <locale>/<name>.png (and .glb for a sign) and localize.json (required)")
	fs.Var(&tables, "strings", "string table `file` (.csv, .po, .xlf or .xliff) merged after the recipe's; repeatable")
	fs.StringVar(&fontArg, "font", "", "primary font `file`, or an embedded Go font ("+strings.Join(cadcore.TextFontNames(), ", ")+"), replacing the recipe's")
	fs.Var(&fallbacks, "font-fallback", "fallback font `file` for runes the fonts before it lack, after the recipe's; repeatable")
	fs.StringVar(&locales, "locales", "", "comma-separated `locales` to bake, replacing the recipe's (default every locale of the tables)")
	fs.StringVar(&overflow, "overflow", "", "`rule` for every box whose text does not fit: fail or warn, replacing the recipe's")
	fs.StringVar(&pseudo, "pseudo", "", "pseudo-localize the source strings into one more locale, written as a string table beside the manifest and baked to check overflow and glyphs before translation: `mode` "+strings.Join(localize.PseudoModes, " or ")+" (accented letters, padding and brackets; rtl also overrides every word right to left)")
	fs.Float64Var(&pseudoExpand, "pseudo-expand", localize.DefaultPseudoExpand, "`ratio` a long -pseudo string grows by before its brackets; strings of 70 runes or fewer grow more, up to 3 times it at 10 or fewer; 0 adds only the brackets")
	fs.StringVar(&pseudoLocale, "pseudo-locale", "", "`locale` of the -pseudo strings (default qps-ploc, or qps-plocm for rtl)")
	fs.StringVar(&pseudoFrom, "pseudo-from", "", "source `locale` -pseudo rewrites (default the first locale of the string tables)")
	fs.BoolVar(&a11yOn, "a11y", false, fmt.Sprintf("check each baked variant's text for readability: WCAG 1.4.3 contrast against the pixels under the glyphs (%g:1, or %g:1 for large text), the same contrast under simulated protanopia, deuteranopia and tritanopia, and the x-height (cap height without lowercase) against -a11y-min-px; findings are errors", localize.MinContrast, float64(localize.MinContrastLarge)))
	fs.Float64Var(&a11yScale, "a11y-scale", 1, "with -a11y, display `pixels` one texture pixel covers where the text is seen, for the size and large-text measures")
	fs.Float64Var(&a11yMinPx, "a11y-min-px", localize.DefaultMinTextPx, "with -a11y, smallest x-height or cap height in display `pixels`; the default is half of Xbox Accessibility Guideline 101's 18 px text body height at 1080p on PC")
	fs.BoolVar(&a11yHeatmap, "a11y-heatmap", false, "with -a11y, also write <locale>/<name>.a11y.png: the texture in grey with each run red for low contrast, orange for low contrast under a colour vision deficiency, purple when too small and green when readable")
	fs.Var(&manifest, "manifest", "also write NSGo Game's localized asset manifest, <dir>/"+localize.DefaultAssetManifest+" or the file -manifest=<file> names: each baked texture and model under its logical name, its path without the locale folder, mapped to its file per locale, plus a reload group named after the recipe; an existing file is merged, keeping what Kiln did not write")
	fs.Var(&manifestDirs, "manifest-dir", "with -manifest, also list the files under `directory` that sit in a folder named after a locale, such as vo/<locale>/intro.wav as vo/intro.wav, in a reload group named after the directory; repeatable")
	fs.StringVar(&manifestRoot, "manifest-root", "", "with -manifest, `directory` the manifest's names and paths are relative to, the root of the files the game reads (default the manifest's directory)")
	fs.StringVar(&manifestBase, "manifest-base", "", "with -manifest, base `locale` the others fall back to (default the manifest's base_locale, else the first locale baked)")
	fs.Var(&fontSidecars, "font-sidecar", "point the NSGo Game import sidecar of the game's .ttf or .otf `font` (<font>.import.yaml) at <font>"+CharsFileSuffix+", written beside it with every character the string tables use in the locales baked, or in the comma-separated locales after <font>=, so the game's build bakes only those glyphs; the sidecar keeps its other keys; repeatable")
	fs.StringVar(&fontChars, "font-chars", defaultFontChars, "with -font-sidecar, `characters` added to the strings' own, such as digits a game formats into placeholders")
	fs.IntVar(&fontSize, "font-size", 0, "with -font-sidecar, glyph size in `pixels` to write into the sidecar, 1 to 2048 (default keep the sidecar's or the font target's)")
	fs.IntVar(&fontPadding, "font-padding", 0, "with -font-sidecar, transparent gap in `pixels` around each glyph to write into the sidecar (default keep the sidecar's or the font target's)")
	report := clireport.Define(fs)
	fs.BoolVar(&spec, "spec", false, "print the *.localize.yaml language reference and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if spec {
			f, err := localize.Format()
			if err != nil {
				return err
			}
			_, err = io.WriteString(a.Stdout, formspec.Spec(f))
			return err
		}
		if err := report.Validate(asJSON); err != nil {
			return clicore.Usagef("%v", err)
		}
		switch {
		case len(args) != 1:
			return clicore.Usagef("localize takes one <file.localize.yaml>, got %d arguments", len(args))
		case out == "":
			return clicore.Usagef("localize needs -o <dir>")
		case overflow != "" && overflow != localize.OverflowFail && overflow != localize.OverflowWarn:
			return clicore.Usagef("-overflow must be fail or warn, got %q", overflow)
		case pseudo != "" && !slices.Contains(localize.PseudoModes, pseudo):
			return clicore.Usagef("-pseudo must be %s, got %q", strings.Join(localize.PseudoModes, " or "), pseudo)
		case !(pseudoExpand >= 0 && pseudoExpand <= localize.MaxPseudoExpand):
			return clicore.Usagef("-pseudo-expand must be within 0 to %d, got %g", localize.MaxPseudoExpand, pseudoExpand)
		case !(a11yScale > 0 && a11yScale <= maxA11yScale):
			return clicore.Usagef("-a11y-scale must lie in (0, %d], got %g", maxA11yScale, a11yScale)
		case !(a11yMinPx >= 0 && a11yMinPx <= maxA11yMinPx):
			return clicore.Usagef("-a11y-min-px must lie in [0, %d], got %g", maxA11yMinPx, a11yMinPx)
		}
		if !a11yOn {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if strings.HasPrefix(f.Name, "a11y-") {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return clicore.Usagef("%s need -a11y", strings.Join(stray, ", "))
			}
		}
		if !manifest.on {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if strings.HasPrefix(f.Name, "manifest-") {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return clicore.Usagef("%s need -manifest", strings.Join(stray, ", "))
			}
		}
		var fontPlans []fontSidecarPlan
		var fontPad *int
		if len(fontSidecars) == 0 {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "font-chars" || f.Name == "font-size" || f.Name == "font-padding" {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return clicore.Usagef("%s need -font-sidecar", strings.Join(stray, ", "))
			}
		} else {
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "font-padding" {
					fontPad = &fontPadding
				}
			})
			switch {
			case !(fontSize >= 0 && fontSize <= 2048):
				return clicore.Usagef("-font-size must lie in [0, 2048], got %d", fontSize)
			case !(fontPadding >= 0 && fontPadding <= maxFontPadding):
				return clicore.Usagef("-font-padding must lie in [0, %d], got %d", maxFontPadding, fontPadding)
			}
			if err := checkFontChars(fontChars); err != nil {
				return err
			}
			var err error
			if fontPlans, err = parseFontSidecars(fontSidecars); err != nil {
				return err
			}
		}
		if pseudo == "" {
			var stray []string
			fs.Visit(func(f *flag.Flag) {
				if strings.HasPrefix(f.Name, "pseudo-") {
					stray = append(stray, "-"+f.Name)
				}
			})
			if len(stray) > 0 {
				return clicore.Usagef("%s need -pseudo", strings.Join(stray, ", "))
			}
		} else {
			if pseudoLocale == "" {
				pseudoLocale = localize.PseudoLocale(pseudo)
			}
			if !localeName.MatchString(pseudoLocale) {
				return clicore.Usagef("-pseudo-locale %q must be letters, digits, '_', '-', '@' or '.'", pseudoLocale)
			}
		}
		recipePath := args[0]
		src, err := os.ReadFile(recipePath)
		if err != nil {
			return err
		}
		rec, err := localize.ParseRecipe(src)
		if err != nil {
			return clicore.Usagef("%s: %v", recipePath, err)
		}
		dir := filepath.Dir(recipePath)
		rel := func(p string) string {
			if filepath.IsAbs(p) {
				return p
			}
			return filepath.Join(dir, p)
		}
		if overflow != "" {
			rec.Overflow = overflow
			if rec.Sign != nil {
				rec.Sign.Text.Overflow = overflow
			} else {
				for i := range rec.Texture.Boxes {
					rec.Texture.Boxes[i].Overflow = overflow
				}
			}
		}

		table := localize.NewTable()
		var tablePaths []string
		for _, p := range rec.Strings {
			tablePaths = append(tablePaths, rel(p))
		}
		tablePaths = append(tablePaths, tables...)
		if len(tablePaths) == 0 {
			return clicore.Usagef("localize needs a string table: the recipe's strings or -strings")
		}
		for _, p := range tablePaths {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			t, err := localize.ParseTable(p, data)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			table.Merge(t)
		}
		var pseudoTable []byte
		if pseudo != "" {
			if pseudoFrom == "" {
				pseudoFrom = table.Locales[0]
			}
			switch {
			case !slices.Contains(table.Locales, pseudoFrom):
				return clicore.Usagef("-pseudo-from %q is in no string table (have %s)", pseudoFrom, strings.Join(table.Locales, ", "))
			case pseudoFrom == pseudoLocale:
				return clicore.Usagef("-pseudo-locale %q is the source locale", pseudoLocale)
			}
			// A pseudo locale already in the tables, such as one an earlier run wrote, is derived again from the source.
			pt := localize.Pseudo{Mode: pseudo, Expand: pseudoExpand}.Table(table, pseudoFrom, pseudoLocale)
			delete(table.Strings, pseudoLocale)
			table.Locales = slices.DeleteFunc(table.Locales, func(l string) bool { return l == pseudoLocale })
			table.Merge(pt)
			if pseudoTable, err = localize.MarshalTable(tablePaths[0], table, pseudoFrom, pseudoLocale); err != nil {
				return err
			}
		}

		primary := rec.Font
		if fontArg != "" {
			primary = fontArg
		} else if primary != "" && !slices.Contains(cadcore.TextFontNames(), primary) {
			primary = rel(primary)
		}
		if primary == "" {
			primary = "regular"
		}
		fontPaths := []string{primary}
		for _, p := range rec.Fallback {
			fontPaths = append(fontPaths, rel(p))
		}
		fontPaths = append(fontPaths, fallbacks...)
		var fonts []*localize.Font
		var fontNames []string
		for _, p := range fontPaths {
			data, ok := cadcore.TextFont(p)
			name := "go:" + p
			if !ok {
				if data, err = os.ReadFile(p); err != nil {
					return clicore.Usagef("font: %v", err)
				}
				name = filepath.Base(p)
			}
			f, err := localize.ParseFont(name, data)
			if err != nil {
				return clicore.Usagef("font: %v", err)
			}
			fonts = append(fonts, f)
			fontNames = append(fontNames, name)
		}
		chain, err := localize.NewChain(fonts...)
		if err != nil {
			return err
		}

		want := rec.Locales
		if pseudo != "" {
			want = nil
		}
		if locales != "" {
			want = nil
			for _, l := range strings.Split(locales, ",") {
				if l = strings.TrimSpace(l); l != "" {
					want = append(want, l)
				}
			}
		}
		if pseudo != "" && !slices.Contains(want, pseudoLocale) {
			want = append(want, pseudoLocale)
		}
		if len(want) == 0 {
			want = table.Locales
		}
		for _, l := range want {
			if !localeName.MatchString(l) {
				return clicore.Usagef("locale %q must be letters, digits, '_', '-', '@' or '.'", l)
			}
			if !slices.Contains(table.Locales, l) {
				return clicore.Usagef("locale %q is in no string table (have %s)", l, strings.Join(table.Locales, ", "))
			}
		}

		// The pseudo locale checks layout and glyphs; it is not a locale the game ships.
		var shipped []string
		for _, l := range want {
			if pseudo == "" || l != pseudoLocale {
				shipped = append(shipped, l)
			}
		}
		if len(shipped) == 0 {
			for _, l := range table.Locales {
				if pseudo == "" || l != pseudoLocale {
					shipped = append(shipped, l)
				}
			}
		}
		var assets *assetManifestPlan
		if manifest.on {
			if assets, err = planAssetManifest(manifest, out, manifestRoot, manifestBase, manifestDirs, shipped); err != nil {
				return err
			}
		}

		var baseImg image.Image
		if rec.Texture != nil && rec.Texture.Image != "" {
			f, err := os.Open(rel(rec.Texture.Image))
			if err != nil {
				return err
			}
			baseImg, _, err = image.Decode(f)
			f.Close()
			if err != nil {
				return clicore.Usagef("texture image: %v", err)
			}
		}

		name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(recipePath), filepath.Ext(recipePath)), ".localize")
		manifestPath := filepath.Join(out, "localize.json")
		doc := LocalizeResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "localize", Diagnostics: []diag.Diagnostic{}},
			Dir:        out,
			Manifest:   manifestPath,
			GOARCH:     runtime.GOARCH,
			Fonts:      fontNames,
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		for _, loc := range want {
			lr := localize.LocaleReport{Locale: loc, Texture: filepath.ToSlash(filepath.Join(loc, name+".png"))}
			if loc == pseudoLocale && pseudo != "" {
				lr.Pseudo, lr.PseudoFrom = pseudo, pseudoFrom
				lr.Strings = pseudoLocale + strings.ToLower(filepath.Ext(tablePaths[0]))
				if err := mediaexr.WriteFile(filepath.Join(out, lr.Strings), pseudoTable); err != nil {
					return err
				}
			}
			locDir := filepath.Join(out, loc)
			if err := os.MkdirAll(locDir, 0o755); err != nil {
				return err
			}
			var tex *image.NRGBA
			var runs []localize.Run
			if rec.Texture != nil {
				img, reps, rs, err := localize.BakeTexture(chain, table, loc, rec.Texture, baseImg)
				if err != nil {
					return clicore.Usagef("%s: %v", loc, err)
				}
				tex, lr.Boxes, runs = img, reps, rs
			} else {
				var rep localize.BoxReport
				var run *localize.Run
				var paintErr error
				painter := localize.SignPainter(chain, table, loc, rec.Sign.Text, &rep, &run, &paintErr)
				var base *image.NRGBA
				s := rec.Sign
				text, _ := table.Lookup(loc, s.Text.Key)
				spec := sceneprop.SignSpec{Type: s.Type, Text: text, Icon: s.Icon, BgColor: s.BgColor, FgColor: s.FgColor, Width: s.Width, Height: s.Height, Seed: s.Seed}
				if spec.Type == "" {
					spec.Type = sceneprop.SignTypeRoadSign
				}
				if spec.Seed == 0 {
					spec.Seed = sceneprop.DefaultSignSeed
				}
				if s.Emissive != nil {
					spec.Emissive, spec.EmissiveExplicit = *s.Emissive, true
				}
				spec.DrawText = func(b, e *image.NRGBA, rect image.Rectangle, fg, shadow color.NRGBA) {
					base = b
					painter(b, e, rect, fg, shadow)
				}
				built, _, err := sceneprop.BuildSign(spec)
				if err != nil {
					return clicore.Usagef("%v", err)
				}
				if paintErr != nil {
					return clicore.Usagef("%s: %v", loc, paintErr)
				}
				glb, _, err := sceneexportglb.ExportGLB(built.Built, nil)
				if err != nil {
					return err
				}
				lr.Model = filepath.ToSlash(filepath.Join(loc, name+".glb"))
				if err := mediaexr.WriteFile(filepath.Join(out, lr.Model), glb); err != nil {
					return err
				}
				if assets != nil {
					assets.bake(loc, lr.Model)
				}
				tex, lr.Boxes = base, []localize.BoxReport{rep}
				if run != nil {
					runs = []localize.Run{*run}
				}
			}
			if err := mediaexr.WritePNG(filepath.Join(out, lr.Texture), tex); err != nil {
				return err
			}
			if assets != nil {
				assets.bake(loc, lr.Texture)
			}
			lr.OK = true
			for _, r := range lr.Boxes {
				if r.Status == localize.StatusOK {
					continue
				}
				sev := diag.Warning
				if r.Failed() {
					sev, lr.OK = diag.Error, false
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: sev, Code: r.Code(), Stage: diag.StageBuild, File: recipePath, Field: r.Name, Message: r.Message(loc)})
			}
			if a11yOn {
				lr.A11y = localize.CheckRuns(runs, localize.A11yOptions{Scale: a11yScale, MinPx: a11yMinPx})
				for _, c := range lr.A11y {
					for _, d := range c.Diagnostics(loc, lr.Texture, a11yScale) {
						d.File = recipePath
						doc.Diagnostics = append(doc.Diagnostics, d)
						lr.OK = false
					}
				}
				if a11yHeatmap {
					lr.A11yHeatmap = filepath.ToSlash(filepath.Join(loc, name+".a11y.png"))
					if err := mediaexr.WritePNG(filepath.Join(out, lr.A11yHeatmap), localize.Heatmap(tex, runs, lr.A11y)); err != nil {
						return err
					}
				}
			}
			doc.Locales = append(doc.Locales, lr)
		}
		if assets != nil {
			rep, err := assets.write(name)
			if err != nil {
				return err
			}
			doc.AssetManifest = &rep
			doc.Diagnostics = append(doc.Diagnostics, rep.Diagnostics()...)
		}
		if len(fontPlans) > 0 {
			reps, diags, err := writeFontSidecars(fontPlans, table, shipped, fontChars, fontSize, fontPad)
			if err != nil {
				return err
			}
			doc.FontSidecars = reps
			doc.Diagnostics = append(doc.Diagnostics, diags...)
		}
		m := localize.Manifest{Version: 1, Recipe: filepath.Base(recipePath), GOARCH: doc.GOARCH, Fonts: doc.Fonts, Locales: doc.Locales}
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(manifestPath, append(data, '\n')); err != nil {
			return err
		}
		run := &clireport.Run{Command: "localize", Inputs: []string{recipePath}, Findings: clireport.Diagnostics(doc.Diagnostics)}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			for _, l := range doc.Locales {
				fmt.Fprintf(w, "%s: %s", l.Locale, l.Texture)
				if l.Model != "" {
					fmt.Fprintf(w, ", %s", l.Model)
				}
				if l.Strings != "" {
					fmt.Fprintf(w, ", %s", l.Strings)
				}
				for _, b := range l.Boxes {
					fmt.Fprintf(w, "; %s %s %gpx", b.Name, b.Status, b.Size)
				}
				fmt.Fprintln(w)
				for _, c := range l.A11y {
					fmt.Fprintf(w, "  a11y %s: contrast %g:1 (min %g:1)", c.Box, c.Contrast, c.MinContrast)
					for _, v := range c.CVD {
						fmt.Fprintf(w, ", %s %g:1", v.Vision, v.Contrast)
					}
					fmt.Fprintf(w, ", %s %gpx (min %gpx)\n", c.Height, c.Checked(), c.MinPx)
				}
				if l.A11yHeatmap != "" {
					fmt.Fprintf(w, "  a11y heatmap -> %s\n", filepath.Join(out, l.A11yHeatmap))
				}
			}
			fmt.Fprintf(w, "manifest -> %s\n", manifestPath)
			if r := doc.AssetManifest; r != nil {
				fmt.Fprintf(w, "asset manifest -> %s: %d assets, %d written, %d kept", r.Path, r.Assets, len(r.Updated), r.Kept)
				if len(r.Dropped) > 0 {
					fmt.Fprintf(w, ", %d dropped", len(r.Dropped))
				}
				fmt.Fprintln(w)
			}
			for _, r := range doc.FontSidecars {
				fmt.Fprintf(w, "font sidecar -> %s: %d characters of %s in %s", r.Sidecar, r.Chars, strings.Join(r.Locales, ", "), r.CharsFile)
				if len(r.MissingGlyphs) > 0 {
					fmt.Fprintf(w, ", %d without a glyph", len(r.MissingGlyphs))
				}
				fmt.Fprintln(w)
			}
		})
	}
}
