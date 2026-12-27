package texch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexchainmailCommand = &clikit.Command{
	Name:    "texchainmail",
	Summary: "Synthesize seamless procedural chainmail, Japanese kusari, brigandine, and scale-mail PBR textures",
	Define:  tchmDefine,
}

type tchmResult struct {
	clikit.Result
	mediaexr.TexChainmailReport
}

func tchmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		width        int
		height       int
		patternStr   string
		modeStr      string
		rows         int
		cols         int
		wire         float64
		rust         float64
		transparent  bool
		metalColor   string
		bgColor      string
		rustColor    string
		seed         int64
		out          string
		outHeight    string
		outMetallic  string
		outRoughness string
		outMask      string
		asJSON       bool
	)

	fs.IntVar(&width, "width", mediaexr.DefaultTexChainmailWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", mediaexr.MinTexChainmailDim, mediaexr.MaxTexChainmailDim))
	fs.IntVar(&height, "height", mediaexr.DefaultTexChainmailHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", mediaexr.MinTexChainmailDim, mediaexr.MaxTexChainmailDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, mediaexr.MinTexChainmailDim, mediaexr.MaxTexChainmailDim)
	fs.StringVar(&patternStr, "pattern", string(mediaexr.DefaultTexChainmailPattern), "armor weave `pattern` ("+strings.Join(mediaexr.ListTexChainmailPatterns(), ", ")+"); kiln gen tex scale is the full version of scale")
	fs.StringVar(&modeStr, "mode", string(mediaexr.DefaultTexChainmailMode), "primary output PBR `mode` ("+strings.Join(mediaexr.ListTexChainmailModes(), ", ")+")")
	fs.IntVar(&rows, "rows", mediaexr.DefaultTexChainmailRows, fmt.Sprintf("ring or scale repeat `rows` (%d..%d)", mediaexr.MinTexChainmailGrid, mediaexr.MaxTexChainmailGrid))
	fs.IntVar(&cols, "cols", mediaexr.DefaultTexChainmailCols, fmt.Sprintf("ring or scale repeat `columns` (%d..%d)", mediaexr.MinTexChainmailGrid, mediaexr.MaxTexChainmailGrid))
	fs.Float64Var(&wire, "wire", mediaexr.DefaultTexChainmailWire, fmt.Sprintf("wire or ring thickness `ratio` (%g..%g)", mediaexr.MinTexChainmailWire, mediaexr.MaxTexChainmailWire))
	fs.Float64Var(&rust, "rust", mediaexr.DefaultTexChainmailRust, fmt.Sprintf("rust and tarnish weathering `amount` (%g..%g)", mediaexr.MinTexChainmailRust, mediaexr.MaxTexChainmailRust))
	fs.BoolVar(&transparent, "transparent", false, "emit transparent alpha (A=0) in open gaps between rings for alpha-cutout armor")
	fs.StringVar(&metalColor, "metal-color", mediaexr.DefaultTexChainmailMetalColor, "base metal hex RGB `color` (e.g. #B8C0C8)")
	fs.StringVar(&bgColor, "bg-color", mediaexr.DefaultTexChainmailBgColor, "backing leather or cloth hex RGB `color` (e.g. #221D1A)")
	fs.StringVar(&rustColor, "rust-color", mediaexr.DefaultTexChainmailRustColor, "rust and oxidation hex RGB `color` (e.g. #8B421E)")
	fs.Int64Var(&seed, "seed", mediaexr.DefaultTexChainmailSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output chainmail texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional auxiliary seamless heightmap PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional auxiliary metallic map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional auxiliary roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional auxiliary opacity/cutout mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex chainmail takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex chainmail requires -o <output.png>")
		}

		pattern, err := mediaexr.ParseTexChainmailPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := mediaexr.ParseTexChainmailMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tchmCheckIntRange("width", width, mediaexr.MinTexChainmailDim, mediaexr.MaxTexChainmailDim); err != nil {
			return err
		}
		if err := tchmCheckIntRange("height", height, mediaexr.MinTexChainmailDim, mediaexr.MaxTexChainmailDim); err != nil {
			return err
		}
		if err := tchmCheckIntRange("rows", rows, mediaexr.MinTexChainmailGrid, mediaexr.MaxTexChainmailGrid); err != nil {
			return err
		}
		if err := tchmCheckIntRange("cols", cols, mediaexr.MinTexChainmailGrid, mediaexr.MaxTexChainmailGrid); err != nil {
			return err
		}
		if err := tchmCheckFloatRange("wire", wire, mediaexr.MinTexChainmailWire, mediaexr.MaxTexChainmailWire); err != nil {
			return err
		}
		if err := tchmCheckFloatRange("rust", rust, mediaexr.MinTexChainmailRust, mediaexr.MaxTexChainmailRust); err != nil {
			return err
		}

		opts := mediaexr.TexChainmailOptions{
			Width:       width,
			Height:      height,
			Pattern:     pattern,
			Mode:        mode,
			Rows:        rows,
			Cols:        cols,
			Wire:        wire,
			Rust:        rust,
			Transparent: transparent,
			MetalColor:  metalColor,
			BgColor:     bgColor,
			RustColor:   rustColor,
			Seed:        seed,
		}
		paths := mediaexr.TexChainmailOutputPaths{
			Primary:   out,
			Height:    outHeight,
			Metallic:  outMetallic,
			Roughness: outRoughness,
			Mask:      outMask,
		}

		report, err := mediaexr.GenerateTexChainmailFiles(paths, opts)
		if err != nil {
			return err
		}

		doc := tchmResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "texchainmail"},
			TexChainmailReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, mode=%s, coverage=%.3f, luma=%.4f, contrast=%.4f)\n",
				report.Output, report.Width, report.Height, report.Pattern, report.Mode,
				report.Coverage, report.MeanLuminance, report.ContrastStdDev)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tchmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tchmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}
