package cmdp

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg" // -image reads JPEG as well as PNG
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clireport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/palettecheck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// PalettecheckCommand checks a game's gameplay colour sets for colour-blind players.
var PalettecheckCommand = &clikit.Command{
	Name:    "palettecheck",
	Args:    "[file.palette.yaml]",
	Summary: "Check a game's gameplay colour sets for colour-blind players, as Xbox Accessibility Guidelines 102 and 103, Color Oracle and Coblis do: every pair of a distinct set (team colours, rarity tiers, gem colours, a map legend) stays a CIEDE2000 difference apart, and every foreground of a contrast set keeps its WCAG ratio on its background, under normal vision and NSGo Game's simulated protanopia, deuteranopia and tritanopia (and achromatopsia), suggesting the nearest colours that pass, with a swatch sheet, a fixed palette file and JUnit or SARIF reports for CI",
	Define:  palettecheckDefine,
}

// palettecheckDefaultK is how many colours -image takes by default.
const palettecheckDefaultK = 8

// PalettecheckResult is kiln palettecheck -json's document.
type PalettecheckResult struct {
	clikit.Result
	// Input is the palette file, the -image file, or -colors.
	Input string `json:"input"`
	*palettecheck.Report
	Swatch string `json:"swatch,omitempty"`
	Fix    string `json:"fix,omitempty"`
}

func palettecheckDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		colors, imagePath, visions, swatch, fixOut string
		k                                          int
		minDE, severity                            float64
		asJSON                                     bool
	)
	fs.StringVar(&colors, "colors", "", "check one distinct set of comma-separated `colours`, #rrggbb or name=#rrggbb, in place of a file")
	fs.StringVar(&imagePath, "image", "", "check the most frequent colours of a PNG or JPEG `file` as one distinct set, in place of a file")
	fs.IntVar(&k, "k", palettecheckDefaultK, fmt.Sprintf("with -image, how many `colours` to take, 2 to %d: pixels at least half opaque grouped by the top 5 bits of each channel", palettecheck.MaxExtract))
	fs.Float64Var(&minDE, "min-delta-e", palettecheck.DefaultMinDeltaE, "smallest CIEDE2000 `difference` two colours of a distinct set may have under any vision, for sets that set no minDeltaE; about 1 is the smallest difference noticed side by side")
	fs.StringVar(&visions, "visions", "", "comma-separated `visions` to check: normal, protanopia, deuteranopia, tritanopia, achromatopsia, or all (default all but achromatopsia)")
	fs.Float64Var(&severity, "severity", 1, "`strength` of each simulated deficiency, in (0, 1]: 1 is dichromacy, less an anomalous trichromacy")
	fs.StringVar(&swatch, "swatch", "", "write a PNG `file` of each set's swatches under each vision, failing ones outlined in red, the suggested fixes beside them")
	fs.StringVar(&fixOut, "fix", "", "write the palette with every suggested colour in place to this .palette.yaml `file`, which may be the input")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	report := clireport.Define(fs)

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if err := report.Validate(asJSON); err != nil {
			return clikit.Usagef("%v", err)
		}
		sources := len(args)
		if colors != "" {
			sources++
		}
		if imagePath != "" {
			sources++
		}
		switch {
		case len(args) > 1:
			return clikit.Usagef("palettecheck checks one palette file, got %d arguments", len(args))
		case sources != 1:
			return clikit.Usagef("palettecheck takes one of a .palette.yaml file, -colors or -image")
		case set["k"] && imagePath == "":
			return clikit.Usagef("-k applies to -image only")
		case k < 2 || k > palettecheck.MaxExtract:
			return clikit.Usagef("-k must be 2 to %d, got %d", palettecheck.MaxExtract, k)
		case !(minDE > 0 && minDE <= 100):
			return clikit.Usagef("-min-delta-e must be above 0 and at most 100, got %g", minDE)
		case !(severity > 0 && severity <= 1):
			return clikit.Usagef("-severity must lie in (0, 1], got %g", severity)
		case swatch != "" && !strings.EqualFold(filepath.Ext(swatch), ".png"):
			return clikit.Usagef("-swatch must end in .png, got %q", swatch)
		case fixOut != "" && !strings.HasSuffix(strings.ToLower(fixOut), ".yaml"):
			return clikit.Usagef("-fix must end in .yaml, got %q", fixOut)
		}
		vs, err := parseVisions(visions)
		if err != nil {
			return clikit.Usagef("-visions: %v", err)
		}

		doc := PalettecheckResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "palettecheck", Diagnostics: []diag.Diagnostic{}}}
		var (
			file *palettecheck.File
			path string
			data []byte
		)
		switch {
		case len(args) == 1:
			path, doc.Input = args[0], args[0]
			if data, err = os.ReadFile(path); err != nil {
				return err
			}
			if file, err = palettecheck.Parse(path, data); err != nil {
				d, ok := diag.FromLoadErr(err, diag.StageParse)
				if !ok {
					d = diag.Diagnostic{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: path, Message: err.Error()}
				}
				doc.Diagnostics = append(doc.Diagnostics, d)
				return finishPalettecheck(a, report, asJSON, &doc)
			}
		case colors != "":
			doc.Input = "-colors"
			list := strings.Split(colors, ",")
			if file, err = oneSet("colors", list); err != nil {
				return clikit.Usagef("-colors: %v", err)
			}
		default:
			doc.Input = imagePath
			f, err := os.Open(imagePath)
			if err != nil {
				return err
			}
			img, _, err := image.Decode(f)
			f.Close()
			if err != nil {
				return clikit.Usagef("-image %s: %v", imagePath, err)
			}
			var list []string
			for _, e := range palettecheck.Extract(img, k) {
				list = append(list, e.Name)
			}
			if len(list) < 2 {
				return clikit.Usagef("-image %s has %d colour at least half opaque, and a set needs 2", imagePath, len(list))
			}
			if file, err = oneSet("image", list); err != nil {
				return err
			}
		}

		rep := palettecheck.Check(file, palettecheck.Options{Visions: vs, Severity: severity, MinDeltaE: minDE})
		doc.Report = rep
		doc.Diagnostics = append(doc.Diagnostics, palettecheck.Diagnostics(rep, path, data)...)
		if swatch != "" {
			if err := mkParent(swatch); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(swatch, palettecheck.Swatch(rep, palettecheck.DefaultSwatch)); err != nil {
				return err
			}
			doc.Swatch = swatch
		}
		if fixOut != "" {
			out, err := palettecheck.Marshal(palettecheck.Fixed(file, rep))
			if err != nil {
				return err
			}
			if err := mkParent(fixOut); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(fixOut, out); err != nil {
				return err
			}
			doc.Fix = fixOut
		}
		return finishPalettecheck(a, report, asJSON, &doc)
	}
}

// oneSet makes a palette of one distinct set of the colours listed.
func oneSet(name string, list []string) (*palettecheck.File, error) {
	for i := range list {
		list[i] = strings.TrimSpace(list[i])
	}
	f := &palettecheck.File{Version: palettecheck.FormatVersion, Sets: []palettecheck.Set{{Name: name, Kind: palettecheck.KindDistinct, Colors: list}}}
	data, err := palettecheck.Marshal(f)
	if err != nil {
		return nil, err
	}
	if _, bad, err := palettecheck.Entries(list); err != nil {
		return nil, fmt.Errorf("entry %d: %v", bad+1, err)
	}
	return palettecheck.Parse("", data)
}

func parseVisions(s string) ([]colora11y.Vision, error) {
	switch strings.TrimSpace(s) {
	case "":
		return colora11y.DefaultVisions, nil
	case "all":
		return colora11y.Visions, nil
	}
	var out []colora11y.Vision
	seen := map[colora11y.Vision]bool{}
	for f := range strings.SplitSeq(s, ",") {
		v, ok := colora11y.ParseVision(f)
		if !ok {
			return nil, fmt.Errorf("unknown vision %q; use normal, protanopia, deuteranopia, tritanopia, achromatopsia or all", strings.TrimSpace(f))
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, nil
}

func mkParent(path string) error {
	if dir := filepath.Dir(path); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

func finishPalettecheck(a *clikit.IO, report *clireport.Flags, asJSON bool, doc *PalettecheckResult) error {
	diag.Sort(doc.Diagnostics)
	run := &clireport.Run{Command: "palettecheck", Inputs: []string{doc.Input}, Findings: clireport.Diagnostics(doc.Diagnostics)}
	stdout := a.Stdout
	if err := report.Write(stdout, run); err != nil {
		return err
	}
	a.Stdout = report.Stdout(stdout, a.Stderr)
	return a.FinishReport(asJSON, doc, &doc.Result, func(w io.Writer) { palettecheckText(w, doc) })
}

// palettecheckText writes each set as a table: a distinct set's closest pair under each vision, a contrast set's ratio of each pair under each, then the fixes.
func palettecheckText(w io.Writer, doc *PalettecheckResult) {
	r := doc.Report
	if r == nil {
		return
	}
	for _, s := range r.Sets {
		state := "passes"
		if s.Failed() {
			state = "FAILS"
		}
		if s.Kind == palettecheck.KindDistinct {
			fmt.Fprintf(w, "%s: distinct, %d colours, CIEDE2000 at least %g: %s\n", s.Name, len(s.Colors), s.MinDeltaE, state)
			fmt.Fprintf(w, "  %-14s %-28s %8s\n", "vision", "closest pair", "dE00")
			for _, c := range s.Closest {
				mark := ""
				if c.DeltaE < s.MinDeltaE {
					mark = "  too close"
				}
				fmt.Fprintf(w, "  %-14s %-28s %8.2f%s\n", c.Vision, c.A+" / "+c.B, c.DeltaE, mark)
			}
		} else {
			fmt.Fprintf(w, "%s: contrast, %d pairs: %s\n", s.Name, len(s.Pairs), state)
			fmt.Fprintf(w, "  %-14s %-9s %-9s %6s", "pair", "fg", "bg", "min")
			for _, v := range r.Visions {
				fmt.Fprintf(w, " %13s", v)
			}
			fmt.Fprintln(w)
			for _, p := range s.Pairs {
				fmt.Fprintf(w, "  %-14s %-9s %-9s %6g", clipName(p.Name, 14), p.FG, p.BG, p.Target)
				for _, rt := range p.Ratios {
					mark := " "
					if rt.Ratio < p.Target {
						mark = "!"
					}
					fmt.Fprintf(w, " %12.2f%s", rt.Ratio, mark)
				}
				fmt.Fprintln(w)
			}
		}
		for _, f := range s.Fixes {
			fmt.Fprintf(w, "  fix %s: %s -> %s (dE00 %g)\n", f.Name, f.From, f.To, f.DeltaE)
		}
		if s.Failed() && !s.Fixed {
			fmt.Fprintf(w, "  no fix clears every finding of %s\n", s.Name)
		}
	}
	if doc.Swatch != "" {
		fmt.Fprintf(w, "swatch: %s\n", doc.Swatch)
	}
	if doc.Fix != "" {
		fmt.Fprintf(w, "fixed palette: %s\n", doc.Fix)
	}
}

func clipName(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
