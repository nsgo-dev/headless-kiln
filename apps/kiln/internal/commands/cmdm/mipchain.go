package cmdm

import (
	"flag"
	"fmt"
	"io"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

var MipchainCommand = &clikit.Command{
	Name:    "mipchain",
	Args:    "<input-image>",
	Summary: "Generate a mipmap chain with linear-light sRGB, normal-map renormalization and alpha-coverage preservation",
	Define:  mipcDefine,
}

type mipcResult struct {
	clikit.Result
	mediatexdelight.MipChainReport
}

func mipcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir      string
		filter      string
		colorSpace  string
		minSize     int
		maxLevels   int
		alphaCutoff float64
		stripPath   string
		asJSON      bool
	)

	fs.StringVar(&outDir, "out-dir", "", "output `directory` for mip_00.png, ..., mipchain.json (required)")
	fs.StringVar(&filter, "filter", "box", "downsampling `filter`: box, bilinear or lanczos")
	fs.StringVar(&colorSpace, "colorspace", "srgb", "color `space`: srgb (linear-light), linear (data maps) or normal (renormalized XYZ)")
	fs.IntVar(&minSize, "min-size", 1, "minimum mip dimension in `pixels` (>= 1)")
	fs.IntVar(&maxLevels, "max-levels", 0, "maximum mip `levels` to generate (0 generates full chain down to -min-size)")
	fs.Float64Var(&alphaCutoff, "alpha-cutoff", 0, "alpha-test `cutoff` in [0, 1] (> 0 scales lower-mip alpha to preserve mip-0 coverage)")
	fs.StringVar(&stripPath, "strip", "", "optional PNG `file` for a horizontal contact sheet of all mip levels")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("mipchain takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("mipchain requires -out-dir <directory>")
		}
		switch strings.ToLower(strings.TrimSpace(filter)) {
		case "box", "bilinear", "lanczos":
		default:
			return clikit.Usagef("-filter must be box, bilinear or lanczos, got %q", filter)
		}
		switch strings.ToLower(strings.TrimSpace(colorSpace)) {
		case "srgb", "linear", "normal":
		default:
			return clikit.Usagef("-colorspace must be srgb, linear or normal, got %q", colorSpace)
		}
		if minSize < 1 {
			return clikit.Usagef("-min-size must be >= 1, got %d", minSize)
		}
		if maxLevels < 0 {
			return clikit.Usagef("-max-levels must be >= 0, got %d", maxLevels)
		}
		if math.IsNaN(alphaCutoff) || math.IsInf(alphaCutoff, 0) || alphaCutoff < 0 || alphaCutoff > 1 {
			return clikit.Usagef("-alpha-cutoff must be in [0, 1], got %v", alphaCutoff)
		}

		opts := mediatexdelight.MipChainOptions{
			Filter:      filter,
			ColorSpace:  colorSpace,
			MinSize:     minSize,
			MaxLevels:   maxLevels,
			AlphaCutoff: alphaCutoff,
			StripPath:   stripPath,
		}
		rep, err := mediatexdelight.GenerateMipChainFile(args[0], outDir, opts)
		if err != nil {
			return err
		}

		doc := mipcResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "mipchain",
				Diagnostics: []diag.Diagnostic{},
			},
			MipChainReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			mipcPrintSummary(w, rep)
		})
	}
}

func mipcPrintSummary(w io.Writer, rep mediatexdelight.MipChainReport) {
	fmt.Fprintf(w, "wrote %d mip levels to %s (%s/%s, %d bytes)\n",
		len(rep.Levels), rep.OutDir, rep.Filter, rep.ColorSpace, rep.TotalBytes)
	if rep.StripPath != "" {
		fmt.Fprintf(w, "strip: %s\n", rep.StripPath)
	}
	if len(rep.Levels) == 0 {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "LEVEL\tSIZE\tFILE\tALPHA_SCALE\tCOVERAGE")
	for _, lvl := range rep.Levels {
		fmt.Fprintf(tw, "%d\t%dx%d\t%s\t%.4f\t%.4f\n",
			lvl.Level, lvl.Width, lvl.Height, lvl.File, lvl.AlphaScale, lvl.Coverage)
	}
	_ = tw.Flush()
}
