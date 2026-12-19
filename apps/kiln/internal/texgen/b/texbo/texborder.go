package texbo

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

var TexborderCommand = &clikit.Command{
	Name:    "texborder",
	Summary: "Add RPG rarity frames, beveled borders, rounded corners, and vignette backing to 2D icons and sprites",
	Define:  tbrdDefine,
}

type tbrdResult struct {
	clikit.Result
	mediatexpack.TexBorderReport
}

func tbrdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath    string
		outPath   string
		styleStr  string
		rarityStr string
		colorStr  string
		thickness int
		radius    int
		inset     bool
		bgColor   string
		asJSON    bool
	)

	fs.StringVar(&inPath, "in", "", "input PNG or JPEG `file` (required)")
	fs.StringVar(&outPath, "out", "", "output 8-bit RGBA PNG `file` (required)")
	fs.StringVar(&styleStr, "style", mediatexpack.TexBorderStyleBevel, "border `style`: solid, bevel, double, or glow")
	fs.StringVar(&rarityStr, "rarity", mediatexpack.TexBorderRarityCustom, "rarity color `preset`: custom, common, uncommon, rare, epic, legendary, or mythic")
	fs.StringVar(&colorStr, "color", "#d4af37", "border `#RRGGBB` color (overrides -rarity when explicitly set)")
	fs.IntVar(&thickness, "thickness", 4, "frame width in `pixels` (>=1)")
	fs.IntVar(&radius, "radius", 0, "rounded corner radius in `pixels` (>=0)")
	fs.BoolVar(&inset, "inset", true, "draw border inside original bounds (false expands canvas by 2*thickness)")
	fs.StringVar(&bgColor, "bg-color", "", "optional radial-vignette backing `#RRGGBB` color behind transparent pixels")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texborder takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texborder requires -in <input-image>")
		}
		if strings.TrimSpace(outPath) == "" {
			return clikit.Usagef("texborder requires -out <output.png>")
		}
		style, err := mediatexpack.ParseTexBorderStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		rarity, err := mediatexpack.ParseTexBorderRarity(rarityStr)
		if err != nil {
			return clikit.Usagef("-rarity: %v", err)
		}
		if thickness < 1 {
			return clikit.Usagef("-thickness must be >= 1, got %d", thickness)
		}
		if radius < 0 {
			return clikit.Usagef("-radius must be >= 0, got %d", radius)
		}

		colorExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "color" {
				colorExplicit = true
			}
		})

		opts := mediatexpack.DefaultTexBorderOptions()
		opts.Style = style
		opts.Rarity = rarity
		if colorExplicit {
			if err := tbrdCheckHexFlag("color", colorStr); err != nil {
				return err
			}
			opts.Color = colorStr
		}
		opts.Thickness = thickness
		opts.Radius = radius
		opts.Inset = inset
		if strings.TrimSpace(bgColor) != "" {
			if err := tbrdCheckHexFlag("bg-color", bgColor); err != nil {
				return err
			}
			opts.BgColor = bgColor
		}

		report, err := mediatexpack.TexBorderFile(inPath, outPath, opts)
		if err != nil {
			return err
		}

		doc := tbrdResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texborder"},
			TexBorderReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d -> %dx%d, style=%s, rarity=%s, color=%s, thickness=%d, radius=%d, inset=%t, borderPixels=%d)\n",
				report.Output, report.SrcWidth, report.SrcHeight, report.OutWidth, report.OutHeight,
				report.Style, report.Rarity, report.Color, report.Thickness, report.Radius, report.Inset, report.BorderPixels)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrdCheckHexFlag(name, raw string) error {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return clikit.Usagef("-%s must be #RRGGBB, got %q", name, raw)
		}
	}
	return nil
}
