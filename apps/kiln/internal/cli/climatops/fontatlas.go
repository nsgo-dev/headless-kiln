package climatops

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/fontatlas"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// fontatlasCommand bakes a game UI font atlas from a TrueType or OpenType font.
var FontatlasCommand = &cliassemble2.Command{
	Name:    "fontatlas",
	Args:    "<font.ttf|.otf>",
	Summary: "Bake a font into an alpha, SDF, MSDF or MTSDF glyph atlas with BMFont and msdf-atlas-gen layouts",
	Define:  defineFontAtlas,
}

type FontatlasResult struct {
	clicore.JSONResult
	Font         string   `json:"font"`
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
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for <name>.png, <name>.fnt and <name>.json (required)")
	fs.StringVar(&name, "name", "", "base `name` of the output files (default: the font file's name)")
	fs.StringVar(&typ, "type", fontatlas.ModeMSDF, "atlas `type`: alpha (coverage bitmap), sdf, msdf or mtsdf (msdf with the true SDF in alpha)")
	fs.StringVar(&charset, "charset", "", "characters: comma-separated presets ("+strings.Join(fontatlas.PresetNames(), ", ")+"), code points and ranges such as 32-126 or U+3000-U+303F (default ascii unless -charset-file is set)")
	fs.StringVar(&charsetFile, "charset-file", "", "UTF-8 text `file` whose characters join the charset")
	fs.Float64Var(&emSize, "em-size", fontatlas.DefaultEmSize, "glyph scale in `pixels` per em")
	fs.Float64Var(&pxRange, "px-range", fontatlas.DefaultPxRange, "distance field range in `pixels`, across both sides of the outline; the shader needs it")
	fs.IntVar(&padding, "padding", fontatlas.DefaultPadding, "empty `pixels` between packed glyphs")
	fs.IntVar(&maxSize, "max-size", fontatlas.DefaultMaxSize, fmt.Sprintf("maximum atlas width and height in `pixels` (%d-%d)", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize))
	fs.BoolVar(&pow2, "pow2", false, "round the atlas up to power-of-two sides")
	fs.StringVar(&preview, "preview", "", "also write <name>_preview.png, this `text` drawn from the atlas at four times the em size")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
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
		})
	}
}
