package texw

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

var TexwrapCommand = &clikit.Command{
	Name:    "texwrap",
	Args:    "<input-image>",
	Summary: "Tile a texture seamlessly via toroidal offset, raised-cosine cross-seam blend, or 2x2 mirroring",
	Define:  twrpDefine,
}

type twrpResult struct {
	clikit.Result
	mediatrimsheet.TexWrapReport
}

func twrpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		mode    string
		shiftX  float64
		shiftY  float64
		pxX     int
		pxY     int
		feather float64
		unroll  bool
		expand  bool
		out     string
		asJSON  bool
	)
	fs.StringVar(&mode, "mode", mediatrimsheet.TexWrapModeBlend, "wrap `mode`: blend (cross-seam feather heal), offset (toroidal roll), or mirror (2x2 mirrored tile)")
	fs.Float64Var(&shiftX, "shift-x", 0.5, "horizontal toroidal offset `fraction` in [0..1) for offset mode")
	fs.Float64Var(&shiftY, "shift-y", 0.5, "vertical toroidal offset `fraction` in [0..1) for offset mode")
	fs.IntVar(&pxX, "px-x", 0, "horizontal toroidal offset in `pixels` for offset mode (overrides -shift-x when set)")
	fs.IntVar(&pxY, "px-y", 0, "vertical toroidal offset in `pixels` for offset mode (overrides -shift-y when set)")
	fs.Float64Var(&feather, "feather", 0.25, "raised-cosine cross-seam feather `width` fraction in (0..0.5] for blend mode")
	fs.BoolVar(&unroll, "unroll", true, "roll blended output back so the original composition stays centered")
	fs.BoolVar(&expand, "expand", false, "double output dimensions (2x2) in mirror mode instead of preserving input size")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texwrap takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texwrap needs -o for the output file")
		}

		normMode, err := mediatrimsheet.ParseTexWrapMode(mode)
		if err != nil {
			return clikit.Usagef("-mode must be blend, offset, or mirror, got %q", mode)
		}
		if math.IsNaN(shiftX) || math.IsInf(shiftX, 0) || shiftX < 0 || shiftX >= 1.0 {
			return clikit.Usagef("-shift-x must be in [0, 1), got %v", shiftX)
		}
		if math.IsNaN(shiftY) || math.IsInf(shiftY, 0) || shiftY < 0 || shiftY >= 1.0 {
			return clikit.Usagef("-shift-y must be in [0, 1), got %v", shiftY)
		}
		if math.IsNaN(feather) || math.IsInf(feather, 0) || feather <= 0 || feather > 0.5 {
			return clikit.Usagef("-feather must be in (0, 0.5], got %v", feather)
		}

		pxXSet := false
		pxYSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "px-x":
				pxXSet = true
			case "px-y":
				pxYSet = true
			}
		})

		opts := mediatrimsheet.DefaultTexWrapOptions()
		opts.Mode = normMode
		opts.ShiftX = shiftX
		opts.ShiftY = shiftY
		opts.PxX = pxX
		opts.PxXSet = pxXSet
		opts.PxY = pxY
		opts.PxYSet = pxYSet
		opts.Feather = feather
		opts.Unroll = unroll
		opts.Expand = expand

		report, err := mediatrimsheet.WrapTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := twrpResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "texwrap"},
			TexWrapReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, mode=%s, seamMAE=%.6f->%.6f)\n",
				report.Output, report.Width, report.Height,
				report.Mode, report.SeamMAEBefore, report.SeamMAEAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
