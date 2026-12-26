package texl

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexlutCommand = &clikit.Command{
	Name:    "texlut",
	Args:    "[input-image]",
	Summary: "Generate or apply 3D color grading LUTs, as game-engine horizontal strips, square Hald CLUTs or .cube files",
	Note:    "A LUT carries one look to an engine or to many images. To grade a single texture by numbers, use kiln texcolorgrade, which has no LUT between the numbers and the pixels.",
	Define:  clikit.OneInput(tlutDefine),
}

type tlutResult struct {
	clikit.Result
	mediatexmagic.TexLUTReport
}

type tlutListResult struct {
	clikit.Result
	Presets []mediatrimsheet.ColorLUTPresetInfo `json:"presets"`
}

func tlutDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr           string
		size              int
		formatStr         string
		lutPath           string
		strength          float64
		preserveAlpha     bool
		list              bool
		out               string
		asJSON            bool
		lift, gamma, gain string
	)
	grade := mediatrimsheet.DefaultColorGradeOptions()
	fs.StringVar(&modeStr, "mode", "apply", "operation `mode` (gen or apply)")
	fs.StringVar((*string)(&grade.Preset), "preset", "", "look `preset`, identity unless given: "+strings.Join(mediatrimsheet.ColorLUTPresetNames(), ", ")+" (-list describes them)")
	fs.StringVar(&formatStr, "format", mediatrimsheet.LUTFormatStrip, "`format` of the LUT -mode gen writes: strip, the N*N x N PNG row of slices game engines read, hald, the square Hald CLUT PNG photo tools read, or cube, the .cube text file grading tools read")
	fs.IntVar(&size, "size", 0, "`N` colours along each axis of the cube: 2..65 for a strip (default 16) or a .cube file (default 32), a square number from 4 to 256 for hald (default 64, a 512x512 image), and 2..65 for the cube -mode apply grades through (default 32)")
	fs.StringVar(&grade.Title, "title", "", "`title` in the header of a .cube file (default \"Kiln <preset>\")")
	fs.Float64Var(&grade.Exposure, "exposure", 0, "exposure after the preset in `stops` (-10..10)")
	fs.Float64Var(&grade.Temperature, "temperature", 0, "white-balance temperature `shift` after the preset (-1 cool .. +1 warm)")
	fs.Float64Var(&grade.Tint, "tint", 0, "white-balance tint `shift` after the preset (-1 green .. +1 magenta)")
	fs.StringVar(&lift, "lift", "0,0,0", "shadow lift `r,g,b` after the preset (-1..1 per channel)")
	fs.StringVar(&gamma, "gamma", "1,1,1", "midtone gamma `r,g,b` after the preset (>0 per channel; >1 brightens)")
	fs.StringVar(&gain, "gain", "1,1,1", "highlight gain `r,g,b` after the preset (>=0 per channel)")
	fs.Float64Var(&grade.Contrast, "contrast", 1, "contrast `multiplier` around 0.5 after the preset (>=0)")
	fs.Float64Var(&grade.Saturation, "saturation", 1, "saturation `multiplier` after the preset (>=0, 0 is monochrome)")
	fs.StringVar(&lutPath, "lut", "", "3D LUT image `file` for -mode apply, a strip or a Hald CLUT, in place of -preset and the grading flags")
	fs.Float64Var(&strength, "mix", 1.0, "LUT blend `strength` for -mode apply (0..1)")
	fs.BoolVar(&preserveAlpha, "preserve-alpha", true, "keep the original alpha channel unmodified in -mode apply")
	fs.BoolVar(&list, "list", false, "list the look presets and exit")
	fs.StringVar(&out, "o", "", "output `file` (required; .png or .cube for gen, .png/.jpg/.jpeg for apply)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if list {
			doc := tlutListResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "texlut"}, Presets: mediatrimsheet.ColorLUTPresets()}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				for _, p := range doc.Presets {
					fmt.Fprintf(tw, "%s\t%s\n", p.Name, p.Description)
				}
				_ = tw.Flush()
			})
		}
		mode := strings.ToLower(strings.TrimSpace(modeStr))
		if mode != "gen" && mode != "apply" {
			return clikit.Usagef("-mode must be gen or apply, got %q", modeStr)
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texlut needs -o <output-file>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		graded := ""
		for _, name := range []string{"exposure", "temperature", "tint", "lift", "gamma", "gain", "contrast", "saturation"} {
			if set[name] {
				graded = name
			}
		}

		preset, err := mediatrimsheet.ParseColorLUTPreset(string(grade.Preset))
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		grade.Preset = preset
		for _, c := range []struct {
			name, raw string
			to        *[3]float64
		}{{"lift", lift, &grade.Lift}, {"gamma", gamma, &grade.Gamma}, {"gain", gain, &grade.Gain}} {
			if *c.to, err = tlutParseRGB(c.raw); err != nil {
				return clikit.Usagef("-%s wants r,g,b (3 comma-separated numbers), got %q", c.name, c.raw)
			}
		}
		if _, err := grade.Normalized(); err != nil {
			return clikit.Usagef("-%v", err)
		}

		var report mediatexmagic.TexLUTReport
		switch mode {
		case "gen":
			if len(args) != 0 {
				return clikit.Usagef("texlut -mode gen takes no positional arguments, got %d", len(args))
			}
			if strings.TrimSpace(lutPath) != "" {
				return clikit.Usagef("-lut is only valid with -mode apply")
			}
			format := strings.ToLower(strings.TrimSpace(formatStr))
			if _, err := mediatexmagic.ResolveTexLUTSize(format, size); err != nil {
				return clikit.Usagef("-%v", err)
			}
			if set["title"] && format != mediatrimsheet.LUTFormatCube {
				return clikit.Usagef("-title is written to a .cube file only; add -format cube")
			}
			report, err = mediatexmagic.GenerateLUTFile(out, mediatexmagic.TexLUTGenOptions{Grade: grade, Format: format, Size: size})

		case "apply":
			if len(args) != 1 {
				return clikit.Usagef("texlut -mode apply takes one input image, got %d arguments", len(args))
			}
			if math.IsNaN(strength) || strength < 0 || strength > 1 {
				return clikit.Usagef("-mix must be between 0 and 1, got %v", strength)
			}
			for _, name := range []string{"format", "title"} {
				if set[name] {
					return clikit.Usagef("-%s is about the LUT file -mode gen writes; -mode apply writes an image", name)
				}
			}
			lutClean := strings.TrimSpace(lutPath)
			switch {
			case lutClean == "" && !set["preset"] && graded == "":
				return clikit.Usagef("texlut -mode apply needs -lut <lut.png>, -preset <name> or a grading flag such as -contrast")
			case lutClean == "":
			case set["preset"]:
				return clikit.Usagef("-lut and -preset are mutually exclusive")
			case graded != "":
				return clikit.Usagef("-%s grades a -preset, not a -lut file: grade the image with kiln texcolorgrade as well", graded)
			case size != 0:
				return clikit.Usagef("-size is about a -preset: a -lut file has its own size")
			case strings.EqualFold(filepath.Ext(lutClean), ".cube"):
				return clikit.Usagef("-lut reads a strip or a Hald CLUT image, not a .cube file: write the look with -format strip or hald")
			}
			if size != 0 {
				if size < mediatrimsheet.MinColorLUTSize || size > mediatrimsheet.MaxColorLUTSize {
					return clikit.Usagef("-size must be %d..%d in -mode apply, got %d", mediatrimsheet.MinColorLUTSize, mediatrimsheet.MaxColorLUTSize, size)
				}
				grade.Size = size
			}
			report, err = mediatexmagic.ApplyLUTFile(args[0], out, mediatexmagic.TexLUTApplyOptions{LUTPath: lutClean, Grade: grade, Strength: strength, PreserveAlpha: preserveAlpha})
		}
		if err != nil {
			return err
		}

		doc := tlutResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texlut"},
			TexLUTReport: report,
		}
		if !asJSON {
			switch {
			case report.Mode == "gen" && report.Width == 0:
				fmt.Fprintf(a.Stdout, "%s (lut=%d^3, preset=%s)\n", report.Output, report.LUTSize, report.Preset)
			case report.Mode == "gen":
				fmt.Fprintf(a.Stdout, "%s (%dx%d, lut=%d^3, preset=%s)\n",
					report.Output, report.Width, report.Height, report.LUTSize, report.Preset)
			default:
				source := report.Preset
				if report.LUT != "" {
					source = report.LUT
				}
				fmt.Fprintf(a.Stdout, "%s (%dx%d, lut=%d^3, source=%s, strength=%.2f)\n",
					report.Output, report.Width, report.Height, report.LUTSize, source, report.Strength)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlutParseRGB(raw string) (out [3]float64, err error) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 3 {
		return out, fmt.Errorf("got %d numbers", len(parts))
	}
	for i, p := range parts {
		if out[i], err = strconv.ParseFloat(strings.TrimSpace(p), 64); err != nil {
			return out, err
		}
	}
	return out, nil
}
