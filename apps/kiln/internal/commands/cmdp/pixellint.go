package cmdp

import (
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/pixellint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// PixellintCommand lints pixel-art sprites.
var PixellintCommand = &clikit.Command{
	Name:    "pixellint",
	Args:    "<sprite.png|atlas.json|dir>...",
	Summary: "Lint pixel-art sprites for off-palette colours, orphan pixels, jaggies, doubles, mixels, anti-aliased edges and banding, with an overlay marking each and JUnit or SARIF reports for CI",
	Define:  pixellintDefine,
}

// pixellintHelpURI is where the rules are documented.
const pixellintHelpURI = "https://nsgo.dev/kiln/docs/authoring/#pixel-art-lint"

// maxPixellintScale bounds -scale.
const maxPixellintScale = 64

// PixellintSprite is what pixellint found in one sprite.
type PixellintSprite struct {
	File string `json:"file"`
	// Name is the frame's name on a sheet, "" for a whole image.
	Name string `json:"name,omitempty"`
	X    int    `json:"x"`
	Y    int    `json:"y"`
	W    int    `json:"w"`
	H    int    `json:"h"`
	pixellint.Result
}

// PixellintResult is pixellint's -json document.
type PixellintResult struct {
	clikit.Result
	Rules    []string          `json:"rules"`
	Sprites  []PixellintSprite `json:"sprites"`
	Errors   int               `json:"errors"`
	Warnings int               `json:"warnings"`
	Overlay  string            `json:"overlay,omitempty"`
}

// parseCell reads -cell: WxH, or N for a square.
func parseCell(s string) (image.Point, error) {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		hs = ws
	}
	w, errW := strconv.Atoi(ws)
	h, errH := strconv.Atoi(hs)
	if errW != nil || errH != nil || w < 1 || h < 1 {
		return image.Point{}, fmt.Errorf("-cell must be WxH or N pixels, such as 32x32, got %q", s)
	}
	return image.Pt(w, h), nil
}

// parseScale reads -scale: auto, or the art pixel size in image pixels.
func parseScale(s string) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "auto" || s == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(strings.TrimSuffix(s, "x"))
	if err != nil || n < 1 || n > maxPixellintScale {
		return 0, fmt.Errorf("-scale must be auto or a whole number of pixels from 1 to %d, got %q", maxPixellintScale, s)
	}
	return n, nil
}

func pixellintDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		paletteArg, scaleArg, rulesArg, cellArg, overlay string
		maxColors, zoom                                  int
		strict, asJSON                                   bool
	)
	fs.StringVar(&paletteArg, "palette", "", "allowed colours: a palette `file`, .hex (one RRGGBB per line, as Lospec exports), GIMP .gpl, JASC .pal, or a .png of its colours")
	fs.IntVar(&maxColors, "max-colors", pixellint.DefaultMaxColors, "without -palette, the most distinct colours a sprite may have; 0 for no limit")
	fs.StringVar(&scaleArg, "scale", "auto", "size `N` of one art pixel in image pixels, or auto to detect it from the run lengths")
	fs.StringVar(&rulesArg, "rules", "all", "comma-separated `rules` to run: palette, orphans, jaggies, doubles, mixels, aa-edges, banding, or all")
	fs.StringVar(&cellArg, "cell", "", "split each PNG into a grid of `WxH` pixel frames, leaving out clear ones (an atlas .json lists its frames itself)")
	fs.StringVar(&overlay, "overlay", "", "write a PNG `file` of the one input enlarged, each flagged pixel outlined in its rule's colour")
	fs.IntVar(&zoom, "zoom", 0, "-overlay enlargement `factor` (default the largest of 2 to 16 that keeps it within 512 pixels)")
	fs.BoolVar(&strict, "strict", false, "exit non-zero on warnings too, not only on errors")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) == 0 {
			return clikit.Usagef("pixellint takes at least one .png, sprite sheet .json or directory")
		}
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		rules, err := pixellint.ParseRules(rulesArg)
		if err != nil {
			return clikit.Usagef("-rules: %v", err)
		}
		scale, err := parseScale(scaleArg)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		if maxColors < 0 {
			return clikit.Usagef("-max-colors must not be negative, got %d", maxColors)
		}
		if set["max-colors"] && paletteArg != "" {
			return clikit.Usagef("give -palette or -max-colors, not both")
		}
		var cell image.Point
		if cellArg != "" {
			if cell, err = parseCell(cellArg); err != nil {
				return clikit.Usagef("%v", err)
			}
		}
		if overlay != "" && !strings.EqualFold(filepath.Ext(overlay), ".png") {
			return clikit.Usagef("-overlay must end in .png, got %q", overlay)
		}
		if set["zoom"] && overlay == "" {
			return clikit.Usagef("-zoom needs -overlay")
		}
		if set["zoom"] && (zoom < 1 || zoom > 64) {
			return clikit.Usagef("-zoom must lie in 1..64, got %d", zoom)
		}
		opt := pixellint.Options{MaxColors: maxColors, Scale: scale, Rules: rules}
		if paletteArg != "" {
			pal, err := mediacore.ReadPalette(paletteArg)
			if err != nil {
				return clikit.Usagef("-palette: %v", err)
			}
			opt.Palette = pal
		}

		var images []pixellint.Image
		for _, in := range args {
			ims, err := pixellint.Load(in, cell)
			if err != nil {
				return clikit.Usagef("%v", err)
			}
			images = append(images, ims...)
		}
		if overlay != "" && len(images) != 1 {
			return clikit.Usagef("-overlay draws one image; the inputs hold %d", len(images))
		}

		doc := PixellintResult{
			Result:  clikit.Result{Version: clikit.JSONVersion, Command: "pixellint", Diagnostics: []diag.Diagnostic{}},
			Rules:   rules,
			Sprites: []PixellintSprite{},
		}
		run := &clireport.Run{Command: "pixellint", Describe: describePixellint}
		var overlayIssues []pixellint.Issue
		for _, im := range images {
			run.Inputs = append(run.Inputs, im.File)
			for _, sp := range im.Sprites {
				res := pixellint.Lint(im.Image, sp.Rect, opt)
				doc.Sprites = append(doc.Sprites, PixellintSprite{File: im.File, Name: sp.Name, X: sp.Rect.Min.X, Y: sp.Rect.Min.Y, W: sp.Rect.Dx(), H: sp.Rect.Dy(), Result: res})
				// The SARIF logical location: the image, or the frame on it.
				logical := clireport.Logical{Name: filepath.Base(im.File), Kind: "object"}
				if sp.Name != "" {
					logical = clireport.Logical{Name: sp.Name, FullyQualifiedName: filepath.Base(im.File) + "/" + sp.Name, Kind: "object"}
				}
				for _, is := range res.Issues {
					if is.Severity == pixellint.Error {
						doc.Errors++
					} else {
						doc.Warnings++
					}
					run.Findings = append(run.Findings, clireport.Finding{
						Rule: is.Rule, Severity: is.Severity, Message: is.Message, File: im.File,
						Line: is.Y + 1, Column: is.X + 1, Category: "pixel-art",
						Logical: []clireport.Logical{logical},
					})
				}
				overlayIssues = append(overlayIssues, res.Issues...)
			}
		}
		if overlay != "" {
			img := images[0].Image
			z := zoom
			if z == 0 {
				z = min(16, max(2, 512/max(img.Rect.Dx(), img.Rect.Dy(), 1)))
			}
			if err := os.MkdirAll(filepath.Dir(overlay), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(overlay, pixellint.Overlay(img, overlayIssues, z)); err != nil {
				return err
			}
			doc.Overlay = overlay
		}
		switch {
		case doc.Errors > 0:
			doc.Error = fmt.Sprintf("%s and %s", plural(doc.Errors, "error"), plural(doc.Warnings, "warning"))
		case strict && doc.Warnings > 0:
			doc.Error = fmt.Sprintf("%s (-strict)", plural(doc.Warnings, "warning"))
		}
		stdout := a.Stdout
		if err := report.Write(stdout, run); err != nil {
			return err
		}
		a.Stdout = report.Stdout(stdout, a.Stderr)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { pixellintText(w, &doc) })
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// pixellintText writes the findings, one line per issue under a line per sprite.
func pixellintText(w io.Writer, doc *PixellintResult) {
	for _, sp := range doc.Sprites {
		label := sp.File
		if sp.Name != "" {
			label += " [" + sp.Name + "]"
		}
		scale := fmt.Sprintf("%dx", sp.Scale)
		if sp.ScaleDetected {
			scale += " detected"
		}
		fmt.Fprintf(w, "%s: %dx%d, art pixels %s, %d colours, %s\n", label, sp.W, sp.H, scale, sp.Colors, plural(len(sp.Issues), "issue"))
		for _, is := range sp.Issues {
			fmt.Fprintf(w, "  %d,%d: %s %s: %s\n", is.X, is.Y, is.Severity, is.Rule, is.Message)
		}
		for _, r := range pixellint.Rules {
			if n := sp.Omitted[r]; n > 0 {
				fmt.Fprintf(w, "  ... %d more %s issues not listed\n", n, r)
			}
		}
	}
	fmt.Fprintf(w, "pixellint: %s, %s, %s\n", plural(len(doc.Sprites), "sprite"), plural(doc.Errors, "error"), plural(doc.Warnings, "warning"))
	if doc.Overlay != "" {
		fmt.Fprintf(w, "overlay -> %s\n", doc.Overlay)
	}
}

func describePixellint(rule string) clireport.Rule {
	return clireport.Rule{Short: "Pixel art: " + rule, Full: "kiln pixellint rule " + rule + ": " + pixellint.Describe(rule), HelpURI: pixellintHelpURI}
}
