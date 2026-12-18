package cli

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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/localize"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// localizeCommand bakes localized variants of a sign or texture from string tables.
var localizeCommand = &command{
	name:    "localize",
	summary: "Bake localized variants of a sign or text-bearing texture from CSV, gettext or XLIFF string tables",
	args:    "<file.localize.yaml>",
	define:  defineLocalize,
}

type localizeResult struct {
	result
	Dir      string                  `json:"dir"`
	Manifest string                  `json:"manifest"`
	GOARCH   string                  `json:"goarch"`
	Fonts    []string                `json:"fonts"`
	Locales  []localize.LocaleReport `json:"locales"`
}

// localeName is what a locale may be called, since it names a directory.
var localeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_@.-]*$`)

func defineLocalize(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		out, fontArg, locales, overflow string
		tables, fallbacks               multiFlag
		spec, asJSON                    bool
	)
	fs.StringVar(&out, "o", "", "output `directory`: <locale>/<name>.png (and .glb for a sign) and localize.json (required)")
	fs.Var(&tables, "strings", "string table `file` (.csv, .po, .xlf or .xliff) merged after the recipe's; repeatable")
	fs.StringVar(&fontArg, "font", "", "primary font `file`, or an embedded Go font ("+strings.Join(cad.TextFontNames(), ", ")+"), replacing the recipe's")
	fs.Var(&fallbacks, "font-fallback", "fallback font `file` for runes the fonts before it lack, after the recipe's; repeatable")
	fs.StringVar(&locales, "locales", "", "comma-separated `locales` to bake, replacing the recipe's (default every locale of the tables)")
	fs.StringVar(&overflow, "overflow", "", "`rule` for every box whose text does not fit: fail or warn, replacing the recipe's")
	fs.BoolVar(&spec, "spec", false, "print the *.localize.yaml language reference and exit")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if spec {
			f, err := localize.Format()
			if err != nil {
				return err
			}
			_, err = io.WriteString(a.stdout, formspec.Spec(f))
			return err
		}
		switch {
		case len(args) != 1:
			return usagef("localize takes one <file.localize.yaml>, got %d arguments", len(args))
		case out == "":
			return usagef("localize needs -o <dir>")
		case overflow != "" && overflow != localize.OverflowFail && overflow != localize.OverflowWarn:
			return usagef("-overflow must be fail or warn, got %q", overflow)
		}
		recipePath := args[0]
		src, err := os.ReadFile(recipePath)
		if err != nil {
			return err
		}
		rec, err := localize.ParseRecipe(src)
		if err != nil {
			return usagef("%s: %v", recipePath, err)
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
			return usagef("localize needs a string table: the recipe's strings or -strings")
		}
		for _, p := range tablePaths {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			t, err := localize.ParseTable(p, data)
			if err != nil {
				return usagef("%v", err)
			}
			table.Merge(t)
		}

		primary := rec.Font
		if fontArg != "" {
			primary = fontArg
		} else if primary != "" && !slices.Contains(cad.TextFontNames(), primary) {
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
			data, ok := cad.TextFont(p)
			name := "go:" + p
			if !ok {
				if data, err = os.ReadFile(p); err != nil {
					return usagef("font: %v", err)
				}
				name = filepath.Base(p)
			}
			f, err := localize.ParseFont(name, data)
			if err != nil {
				return usagef("font: %v", err)
			}
			fonts = append(fonts, f)
			fontNames = append(fontNames, name)
		}
		chain, err := localize.NewChain(fonts...)
		if err != nil {
			return err
		}

		want := rec.Locales
		if locales != "" {
			want = nil
			for _, l := range strings.Split(locales, ",") {
				if l = strings.TrimSpace(l); l != "" {
					want = append(want, l)
				}
			}
		}
		if len(want) == 0 {
			want = table.Locales
		}
		for _, l := range want {
			if !localeName.MatchString(l) {
				return usagef("locale %q must be letters, digits, '_', '-', '@' or '.'", l)
			}
			if !slices.Contains(table.Locales, l) {
				return usagef("locale %q is in no string table (have %s)", l, strings.Join(table.Locales, ", "))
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
				return usagef("texture image: %v", err)
			}
		}

		name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(recipePath), filepath.Ext(recipePath)), ".localize")
		manifestPath := filepath.Join(out, "localize.json")
		doc := localizeResult{
			result:   result{Version: jsonVersion, Command: "localize", Diagnostics: []diag.Diagnostic{}},
			Dir:      out,
			Manifest: manifestPath,
			GOARCH:   runtime.GOARCH,
			Fonts:    fontNames,
		}
		for _, loc := range want {
			lr := localize.LocaleReport{Locale: loc, Texture: filepath.ToSlash(filepath.Join(loc, name+".png"))}
			locDir := filepath.Join(out, loc)
			if err := os.MkdirAll(locDir, 0o755); err != nil {
				return err
			}
			var tex *image.NRGBA
			if rec.Texture != nil {
				img, reps, err := localize.BakeTexture(chain, table, loc, rec.Texture, baseImg)
				if err != nil {
					return usagef("%s: %v", loc, err)
				}
				tex, lr.Boxes = img, reps
			} else {
				var rep localize.BoxReport
				var paintErr error
				painter := localize.SignPainter(chain, table, loc, rec.Sign.Text, &rep, &paintErr)
				var base *image.NRGBA
				s := rec.Sign
				text, _ := table.Lookup(loc, s.Text.Key)
				spec := scene.SignSpec{Type: s.Type, Text: text, Icon: s.Icon, BgColor: s.BgColor, FgColor: s.FgColor, Width: s.Width, Height: s.Height, Seed: s.Seed}
				if spec.Type == "" {
					spec.Type = scene.SignTypeRoadSign
				}
				if spec.Seed == 0 {
					spec.Seed = scene.DefaultSignSeed
				}
				if s.Emissive != nil {
					spec.Emissive, spec.EmissiveExplicit = *s.Emissive, true
				}
				spec.DrawText = func(b, e *image.NRGBA, rect image.Rectangle, fg, shadow color.NRGBA) {
					base = b
					painter(b, e, rect, fg, shadow)
				}
				built, _, err := scene.BuildSign(spec)
				if err != nil {
					return usagef("%v", err)
				}
				if paintErr != nil {
					return usagef("%s: %v", loc, paintErr)
				}
				glb, _, err := scene.ExportGLB(built.Built, nil)
				if err != nil {
					return err
				}
				lr.Model = filepath.ToSlash(filepath.Join(loc, name+".glb"))
				if err := media.WriteFile(filepath.Join(out, lr.Model), glb); err != nil {
					return err
				}
				tex, lr.Boxes = base, []localize.BoxReport{rep}
			}
			if err := media.WritePNG(filepath.Join(out, lr.Texture), tex); err != nil {
				return err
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
			doc.Locales = append(doc.Locales, lr)
		}
		m := localize.Manifest{Version: 1, Recipe: filepath.Base(recipePath), GOARCH: doc.GOARCH, Fonts: doc.Fonts, Locales: doc.Locales}
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		if err := media.WriteFile(manifestPath, append(data, '\n')); err != nil {
			return err
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			for _, l := range doc.Locales {
				fmt.Fprintf(w, "%s: %s", l.Locale, l.Texture)
				if l.Model != "" {
					fmt.Fprintf(w, ", %s", l.Model)
				}
				for _, b := range l.Boxes {
					fmt.Fprintf(w, "; %s %s %gpx", b.Name, b.Status, b.Size)
				}
				fmt.Fprintln(w)
			}
			fmt.Fprintf(w, "manifest -> %s\n", manifestPath)
		})
	}
}
