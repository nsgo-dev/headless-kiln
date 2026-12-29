package climatops

import (
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/fontatlas"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpixelscale"
)

// fontatlasCommand bakes a game UI font atlas from a TrueType or OpenType font, or from a hand-drawn glyph sheet with -image.
var FontatlasCommand = &cliassemble2.Command{
	Name:    "fontatlas",
	Args:    "<font.ttf|.otf> | -image <sheet.png>",
	Summary: "Bake a font into an alpha, SDF, MSDF or MTSDF glyph atlas, or a pixel font sheet into a bitmap font, with BMFont and msdf-atlas-gen layouts",
	Define:  defineFontAtlas,
}

type FontatlasResult struct {
	clicore.JSONResult
	Font         string   `json:"font,omitempty"`
	Sheet        string   `json:"sheet,omitempty"`
	Family       string   `json:"family"`
	Type         string   `json:"type"`
	Image        string   `json:"image"`
	BMFont       string   `json:"bmfont"`
	Layout       string   `json:"layout"`
	Preview      string   `json:"preview,omitempty"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	EmSize       float64  `json:"emSize"`
	PxRange      float64  `json:"pxRange,omitempty"`
	Glyphs       int      `json:"glyphs"`
	Missing      []string `json:"missing"`
	KerningPairs int      `json:"kerningPairs"`
	KerningNote  string   `json:"kerningNote,omitempty"`
	Efficiency   float64  `json:"efficiency"`
	// Slicing says how -image read the sheet.
	Slicing *fontatlas.SheetInfo `json:"slicing,omitempty"`
	// LabelStyle is the NSGo Game label style -label-style wrote.
	LabelStyle *fontatlas.LabelStyleReport `json:"labelStyle,omitempty"`
}

// checkLabelStyleFlags rejects a -label-style path or -label-color before anything is baked.
func checkLabelStyleFlags(set map[string]bool, path, color string) error {
	if path == "" {
		if set["label-color"] {
			return clicore.Usagef("-label-color needs -label-style <name.labelstyle.yaml>")
		}
		return nil
	}
	if _, ok := fontatlas.LabelStyleName(path); !ok {
		return clicore.Usagef("-label-style %q must be named <name>.labelstyle.yaml", path)
	}
	if _, err := colora11y.ParseCSS(color); err != nil {
		return clicore.Usagef("-label-color %q is not a CSS colour: %v", color, err)
	}
	return nil
}

// writeLabelStyle writes -label-style after the atlas files, loading the font back from them through NSGo Game.
func writeLabelStyle(doc *FontatlasResult, atlas *fontatlas.Atlas, path, color, sample string) error {
	if path == "" {
		return nil
	}
	page, err := os.ReadFile(doc.Image)
	if err != nil {
		return err
	}
	fnt, err := os.ReadFile(doc.BMFont)
	if err != nil {
		return err
	}
	rep, err := fontatlas.WriteLabelStyle(path, atlas, page, fnt, color, sample)
	if err != nil {
		return fmt.Errorf("-label-style: %w", err)
	}
	doc.LabelStyle = &rep
	return nil
}

// printLabelStyle reports the written label style in the text output.
func printLabelStyle(w io.Writer, r *fontatlas.LabelStyleReport) {
	if r != nil {
		fmt.Fprintf(w, "label style -> %s (font %q at %g, line height %g; NSGo Game lays out %q %g wide)\n", r.File, r.Font, r.Size, r.LineHeight, r.SampleText, r.SampleWidth)
	}
}

// sheetFlags are the flags only -image takes.
var sheetFlags = []string{"grid", "cell", "spacing", "margin", "separator", "baseline", "letter-spacing", "space-width", "monospace"}

// parseCount reads "AxB" as two positive integers.
func parseCount(flagName, raw string) (int, int, error) {
	a, b, ok := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), "x")
	x, errX := strconv.Atoi(a)
	y, errY := strconv.Atoi(b)
	if !ok || errX != nil || errY != nil || x <= 0 || y <= 0 {
		return 0, 0, clicore.Usagef("-%s must be two positive whole numbers such as 16x6, got %q", flagName, raw)
	}
	return x, y, nil
}

func defineFontAtlas(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		outDir      string
		name        string
		typ         string
		charset     string
		charsetFile string
		emSize      float64
		pxRange     float64
		padding     int
		maxSize     int
		pow2        bool
		preview     string
		asJSON      bool
		imagePath   string
		grid        string
		cellSize    string
		spacing     int
		margin      int
		separator   string
		baseline    int
		letterSpace int
		spaceWidth  int
		monospace   bool
		labelStyle  string
		labelColor  string
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for <name>.png, <name>.fnt and <name>.json (required)")
	fs.StringVar(&name, "name", "", "base `name` of the output files (default: the font file's name)")
	fs.StringVar(&typ, "type", fontatlas.ModeMSDF, "atlas `type`: alpha (coverage bitmap), sdf, msdf or mtsdf (msdf with the true SDF in alpha); with -image, pixel (hard-edged, the default) or alpha (soft edges kept)")
	fs.StringVar(&charset, "charset", "", "characters: comma-separated presets ("+strings.Join(fontatlas.PresetNames(), ", ")+"), code points and ranges such as 32-126 or U+3000-U+303F (default ascii unless -charset-file is set); with -image, in the order of the sheet's cells")
	fs.StringVar(&charsetFile, "charset-file", "", "UTF-8 text `file` whose characters join the charset, with -image in the order they appear, line breaks left out")
	fs.Float64Var(&emSize, "em-size", fontatlas.DefaultEmSize, "glyph scale in `pixels` per em")
	fs.Float64Var(&pxRange, "px-range", fontatlas.DefaultPxRange, "distance field range in `pixels`, across both sides of the outline; the shader needs it")
	fs.IntVar(&padding, "padding", fontatlas.DefaultPadding, "empty `pixels` between packed glyphs")
	fs.IntVar(&maxSize, "max-size", fontatlas.DefaultMaxSize, fmt.Sprintf("maximum atlas width and height in `pixels` (%d-%d)", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize))
	fs.BoolVar(&pow2, "pow2", false, "round the atlas up to power-of-two sides")
	fs.StringVar(&preview, "preview", "", "also write <name>_preview.png, this `text` drawn from the atlas at four times the em size")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&imagePath, "image", "", "build a bitmap font from this hand-drawn glyph sheet `PNG` instead of a font file, copying its pixels")
	fs.StringVar(&grid, "grid", "", "with -image, split the sheet into `CxR` columns and rows of cells")
	fs.StringVar(&cellSize, "cell", "", "with -image, cut the sheet into cells of `WxH` pixels")
	fs.IntVar(&spacing, "spacing", 0, "with -grid or -cell, `pixels` between cells")
	fs.IntVar(&margin, "margin", 0, "with -grid or -cell, `pixels` around the cells")
	fs.StringVar(&separator, "separator", "", "with -image, the guide `#rrggbb` colour: without -grid or -cell the cells lie between its full rows and columns (default the top-left pixel's colour, or transparent gaps when that pixel is transparent); with them, background cleared from the cells")
	fs.IntVar(&baseline, "baseline", -1, "with -image, the `row` glyphs stand on, from 0 at the top of their cell (default the row most glyphs end on)")
	fs.IntVar(&letterSpace, "letter-spacing", 1, "with -image, `pixels` added to each glyph's width for its advance")
	fs.IntVar(&spaceWidth, "space-width", -1, "with -image, the space's advance in `pixels` (default half the widest glyph, rounded up, plus -letter-spacing; the common advance with -monospace)")
	fs.BoolVar(&monospace, "monospace", false, "with -image, advance every glyph as far as the widest, narrower ones centred")
	fs.StringVar(&labelStyle, "label-style", "", "also write an NSGo Game label style `file` <name>.labelstyle.yaml naming the atlas's font family at its baked size, checked by loading the font back through NSGo Game")
	fs.StringVar(&labelColor, "label-color", fontatlas.DefaultLabelColor, "with -label-style, the text `colour` (CSS)")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := checkLabelStyleFlags(set, labelStyle, labelColor); err != nil {
			return err
		}
		if imagePath != "" {
			return fontAtlasFromImage(a, set, args, imageFontOptions{
				path: imagePath, outDir: outDir, name: name, typ: typ, charset: charset, charsetFile: charsetFile, padding: padding, maxSize: maxSize, pow2: pow2, preview: preview, asJSON: asJSON,
				grid: grid, cell: cellSize, spacing: spacing, margin: margin, separator: separator, baseline: baseline, letterSpacing: letterSpace, spaceWidth: spaceWidth, monospace: monospace,
				labelStyle: labelStyle, labelColor: labelColor,
			})
		}
		for _, f := range sheetFlags {
			if set[f] {
				return clicore.Usagef("-%s needs -image <sheet.png>", f)
			}
		}
		if strings.EqualFold(strings.TrimSpace(typ), fontatlas.ModePixel) {
			return clicore.Usagef("-type pixel needs -image <sheet.png>")
		}
		if len(args) != 1 {
			return clicore.Usagef("fontatlas needs one font file")
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("fontatlas needs -out-dir <dir>")
		}
		mode, err := fontatlas.ParseMode(typ)
		if err != nil {
			return clicore.Usagef("-type: %v", err)
		}
		if emSize <= 0 || emSize > 1024 {
			return clicore.Usagef("-em-size must be in (0, 1024], got %g", emSize)
		}
		if mode != fontatlas.ModeAlpha && (pxRange <= 0 || pxRange > 64) {
			return clicore.Usagef("-px-range must be in (0, 64], got %g", pxRange)
		}
		if padding < 0 {
			return clicore.Usagef("-padding must be >= 0, got %d", padding)
		}
		if maxSize < mediasprite.MinSpriteAtlasMaxSize || maxSize > mediasprite.MaxSpriteAtlasMaxSize {
			return clicore.Usagef("-max-size must be between %d and %d, got %d", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize, maxSize)
		}
		fontPath := args[0]
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(fontPath), filepath.Ext(fontPath))
		}
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, `/\`) {
			return clicore.Usagef("-name must be a non-empty base file name without path separators, got %q", name)
		}
		if charset == "" && charsetFile == "" {
			charset = "ascii"
		}
		chars, err := fontatlas.ParseCharset(charset)
		if err != nil {
			return clicore.Usagef("-charset: %v", err)
		}
		if charsetFile != "" {
			text, err := os.ReadFile(charsetFile)
			if err != nil {
				return fmt.Errorf("read -charset-file: %w", err)
			}
			chars = append(chars, fontatlas.CharsetFromText(string(text))...)
		}
		data, err := os.ReadFile(fontPath)
		if err != nil {
			return fmt.Errorf("read font: %w", err)
		}
		atlas, err := fontatlas.Build(data, chars, fontatlas.Options{Mode: mode, EmSize: emSize, PxRange: pxRange, Padding: padding, MaxSize: maxSize, Pow2: pow2})
		if err != nil {
			return fmt.Errorf("%s: %w", fontPath, err)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}
		imageBase := name + ".png"
		doc := FontatlasResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "fontatlas", Diagnostics: []diag.Diagnostic{}},
			Font:         fontPath,
			Family:       atlas.Family,
			Type:         mode,
			Image:        filepath.Join(outDir, imageBase),
			BMFont:       filepath.Join(outDir, name+".fnt"),
			Layout:       filepath.Join(outDir, name+".json"),
			Width:        atlas.Width(),
			Height:       atlas.Height(),
			EmSize:       emSize,
			PxRange:      atlas.PxRange,
			Glyphs:       len(atlas.Glyphs),
			Missing:      []string{},
			KerningPairs: len(atlas.Kerning),
			KerningNote:  atlas.KerningNote,
			Efficiency:   atlas.Efficiency,
		}
		for _, r := range atlas.Missing {
			doc.Missing = append(doc.Missing, fmt.Sprintf("U+%04X", r))
		}
		if err := mediaexr.WritePNG(doc.Image, atlas.Image); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.BMFont, atlas.BMFont(imageBase)); err != nil {
			return err
		}
		layout, err := atlas.JSON()
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.Layout, layout); err != nil {
			return err
		}
		if preview != "" {
			doc.Preview = filepath.Join(outDir, name+"_preview.png")
			if err := mediaexr.WritePNG(doc.Preview, atlas.RenderText(preview, 4*emSize)); err != nil {
				return err
			}
		}
		if err := writeLabelStyle(&doc, atlas, labelStyle, labelColor, preview); err != nil {
			return err
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "baked %d glyphs of %s into a %dx%d %s atlas -> %s, %s, %s\n", doc.Glyphs, fontPath, doc.Width, doc.Height, mode, doc.Image, doc.BMFont, doc.Layout)
			if len(doc.Missing) > 0 {
				fmt.Fprintf(w, "the font has no glyph for %d characters: %s\n", len(doc.Missing), strings.Join(doc.Missing, " "))
			}
			if doc.KerningNote != "" {
				fmt.Fprintf(w, "no kerning: %s\n", doc.KerningNote)
			} else {
				fmt.Fprintf(w, "%d kerning pairs\n", doc.KerningPairs)
			}
			if doc.Preview != "" {
				fmt.Fprintf(w, "preview -> %s\n", doc.Preview)
			}
			printLabelStyle(w, doc.LabelStyle)
		})
	}
}

type imageFontOptions struct {
	path, outDir, name, typ, charset, charsetFile string
	padding, maxSize                              int
	pow2                                          bool
	preview                                       string
	asJSON                                        bool
	grid, cell                                    string
	spacing, margin                               int
	separator                                     string
	baseline, letterSpacing, spaceWidth           int
	monospace                                     bool
	labelStyle, labelColor                        string
}

// fontAtlasFromImage is kiln fontatlas -image: a bitmap font from a hand-drawn glyph sheet.
func fontAtlasFromImage(a *cliassemble2.App, set map[string]bool, args []string, o imageFontOptions) error {
	if len(args) != 0 {
		return clicore.Usagef("fontatlas -image takes no font file, got %q", args[0])
	}
	for _, f := range []string{"em-size", "px-range"} {
		if set[f] {
			return clicore.Usagef("-%s is for font files; an image font keeps the sheet's pixel size", f)
		}
	}
	if strings.TrimSpace(o.outDir) == "" {
		return clicore.Usagef("fontatlas needs -out-dir <dir>")
	}
	mode := fontatlas.ModePixel
	if set["type"] {
		m, err := fontatlas.ParseSheetMode(o.typ)
		if err != nil {
			return clicore.Usagef("-type: %v; distance fields need a font file", err)
		}
		mode = m
	}
	opts := fontatlas.SheetOptions{File: o.path, Mode: mode, Spacing: o.spacing, Margin: o.margin, Baseline: o.baseline, LetterSpacing: o.letterSpacing, SpaceWidth: o.spaceWidth, Monospace: o.monospace, Padding: o.padding, MaxSize: o.maxSize, Pow2: o.pow2}
	if o.grid != "" && o.cell != "" {
		return clicore.Usagef("-grid and -cell both lay out the cells; give one")
	}
	if o.grid != "" {
		c, r, err := parseCount("grid", o.grid)
		if err != nil {
			return err
		}
		opts.Columns, opts.Rows = c, r
	}
	if o.cell != "" {
		w, h, err := parseCount("cell", o.cell)
		if err != nil {
			return err
		}
		opts.CellW, opts.CellH = w, h
	}
	if (set["spacing"] || set["margin"]) && o.grid == "" && o.cell == "" {
		return clicore.Usagef("-spacing and -margin lay out fixed cells, so they need -grid or -cell")
	}
	if o.spacing < 0 || o.margin < 0 || o.letterSpacing < 0 || o.padding < 0 {
		return clicore.Usagef("-spacing, -margin, -letter-spacing and -padding must be >= 0")
	}
	if o.separator != "" {
		c, err := mediatexpixelscale.ParseTexOutlineColor(o.separator)
		if err != nil {
			return clicore.Usagef("-separator: %v", err)
		}
		opts.Separator = &c
	}
	if o.maxSize < mediasprite.MinSpriteAtlasMaxSize || o.maxSize > mediasprite.MaxSpriteAtlasMaxSize {
		return clicore.Usagef("-max-size must be between %d and %d, got %d", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize, o.maxSize)
	}
	name := o.name
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(o.path), filepath.Ext(o.path))
	}
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, `/\`) {
		return clicore.Usagef("-name must be a non-empty base file name without path separators, got %q", name)
	}
	opts.Name = name
	charset := o.charset
	if charset == "" && o.charsetFile == "" {
		charset = "ascii"
	}
	chars, err := fontatlas.ParseCharsetOrder(charset)
	if err != nil {
		return clicore.Usagef("-charset: %v", err)
	}
	if o.charsetFile != "" {
		text, err := os.ReadFile(o.charsetFile)
		if err != nil {
			return fmt.Errorf("read -charset-file: %w", err)
		}
		chars = append(chars, fontatlas.CharsetOrderFromText(string(text))...)
	}
	f, err := os.Open(o.path)
	if err != nil {
		return fmt.Errorf("read -image: %w", err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("decode -image %s: %w", o.path, err)
	}
	atlas, info, ds, err := fontatlas.BuildFromImage(img, chars, opts)
	if err != nil {
		return fmt.Errorf("%s: %w", o.path, err)
	}

	if err := os.MkdirAll(o.outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", o.outDir, err)
	}
	imageBase := name + ".png"
	doc := FontatlasResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "fontatlas", Diagnostics: append([]diag.Diagnostic{}, ds...)},
		Sheet:      o.path,
		Family:     atlas.Family,
		Type:       mode,
		Image:      filepath.Join(o.outDir, imageBase),
		BMFont:     filepath.Join(o.outDir, name+".fnt"),
		Layout:     filepath.Join(o.outDir, name+".json"),
		Width:      atlas.Width(),
		Height:     atlas.Height(),
		EmSize:     atlas.EmSize,
		Glyphs:     len(atlas.Glyphs),
		Missing:    []string{},
		Efficiency: atlas.Efficiency,
		Slicing:    info,
	}
	for _, r := range atlas.Missing {
		doc.Missing = append(doc.Missing, fmt.Sprintf("U+%04X", r))
	}
	if err := mediaexr.WritePNG(doc.Image, atlas.Image); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(doc.BMFont, atlas.BMFont(imageBase)); err != nil {
		return err
	}
	layout, err := atlas.JSON()
	if err != nil {
		return err
	}
	if err := mediaexr.WriteFile(doc.Layout, layout); err != nil {
		return err
	}
	if o.preview != "" {
		doc.Preview = filepath.Join(o.outDir, name+"_preview.png")
		if err := mediaexr.WritePNG(doc.Preview, atlas.RenderPixels(o.preview, 4)); err != nil {
			return err
		}
	}
	if err := writeLabelStyle(&doc, atlas, o.labelStyle, o.labelColor, o.preview); err != nil {
		return err
	}
	return a.FinishReport(o.asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
		fmt.Fprintf(w, "built %d glyphs from %s (%d cells by %s) into a %dx%d %s atlas with line height %d and base %d -> %s, %s, %s\n", doc.Glyphs, o.path, info.Cells, info.Slicing, doc.Width, doc.Height, mode, info.LineHeight, info.Base, doc.Image, doc.BMFont, doc.Layout)
		if len(doc.Missing) > 0 {
			fmt.Fprintf(w, "no glyph for %d characters: %s\n", len(doc.Missing), strings.Join(doc.Missing, " "))
		}
		if doc.Preview != "" {
			fmt.Fprintf(w, "preview -> %s\n", doc.Preview)
		}
		printLabelStyle(w, doc.LabelStyle)
	})
}
