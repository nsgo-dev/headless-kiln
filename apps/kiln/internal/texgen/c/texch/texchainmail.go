package texch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var TexchainmailCommand = &clikit.Command{
	Name:    "texchainmail",
	Summary: "Synthesize seamless procedural chainmail, Japanese kusari, brigandine, and scale-mail PBR textures",
	Define:  tchmDefine,
}

type tchmResult struct {
	clikit.Result
	media.TexChainmailReport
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

	fs.IntVar(&width, "width", media.DefaultTexChainmailWidth, fmt.Sprintf("output texture `width` in pixels (%d..%d)", media.MinTexChainmailDim, media.MaxTexChainmailDim))
	fs.IntVar(&height, "height", media.DefaultTexChainmailHeight, fmt.Sprintf("output texture `height` in pixels (%d..%d)", media.MinTexChainmailDim, media.MaxTexChainmailDim))
	fs.StringVar(&patternStr, "pattern", string(media.DefaultTexChainmailPattern), "armor weave `pattern` ("+strings.Join(media.ListTexChainmailPatterns(), ", ")+")")
	fs.StringVar(&modeStr, "mode", string(media.DefaultTexChainmailMode), "primary output PBR `mode` ("+strings.Join(media.ListTexChainmailModes(), ", ")+")")
	fs.IntVar(&rows, "rows", media.DefaultTexChainmailRows, fmt.Sprintf("ring or scale repeat `rows` (%d..%d)", media.MinTexChainmailGrid, media.MaxTexChainmailGrid))
	fs.IntVar(&cols, "cols", media.DefaultTexChainmailCols, fmt.Sprintf("ring or scale repeat `columns` (%d..%d)", media.MinTexChainmailGrid, media.MaxTexChainmailGrid))
	fs.Float64Var(&wire, "wire", media.DefaultTexChainmailWire, fmt.Sprintf("wire or ring thickness `ratio` (%g..%g)", media.MinTexChainmailWire, media.MaxTexChainmailWire))
	fs.Float64Var(&rust, "rust", media.DefaultTexChainmailRust, fmt.Sprintf("rust and tarnish weathering `amount` (%g..%g)", media.MinTexChainmailRust, media.MaxTexChainmailRust))
	fs.BoolVar(&transparent, "transparent", false, "emit transparent alpha (A=0) in open gaps between rings for alpha-cutout armor")
	fs.StringVar(&metalColor, "metal-color", media.DefaultTexChainmailMetalColor, "base metal hex RGB `color` (e.g. #B8C0C8)")
	fs.StringVar(&bgColor, "bg-color", media.DefaultTexChainmailBgColor, "backing leather or cloth hex RGB `color` (e.g. #221D1A)")
	fs.StringVar(&rustColor, "rust-color", media.DefaultTexChainmailRustColor, "rust and oxidation hex RGB `color` (e.g. #8B421E)")
	fs.Int64Var(&seed, "seed", media.DefaultTexChainmailSeed, "deterministic integer `seed`")
	fs.StringVar(&out, "o", "", "primary output chainmail texture PNG `file` (required)")
	fs.StringVar(&outHeight, "out-height", "", "optional auxiliary seamless heightmap PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional auxiliary metallic map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional auxiliary roughness map PNG `file`")
	fs.StringVar(&outMask, "out-mask", "", "optional auxiliary opacity/cutout mask PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texchainmail takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texchainmail requires -o <output.png>")
		}

		pattern, err := media.ParseTexChainmailPattern(patternStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		mode, err := media.ParseTexChainmailMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := tchmCheckIntRange("width", width, media.MinTexChainmailDim, media.MaxTexChainmailDim); err != nil {
			return err
		}
		if err := tchmCheckIntRange("height", height, media.MinTexChainmailDim, media.MaxTexChainmailDim); err != nil {
			return err
		}
		if err := tchmCheckIntRange("rows", rows, media.MinTexChainmailGrid, media.MaxTexChainmailGrid); err != nil {
			return err
		}
		if err := tchmCheckIntRange("cols", cols, media.MinTexChainmailGrid, media.MaxTexChainmailGrid); err != nil {
			return err
		}
		if err := tchmCheckFloatRange("wire", wire, media.MinTexChainmailWire, media.MaxTexChainmailWire); err != nil {
			return err
		}
		if err := tchmCheckFloatRange("rust", rust, media.MinTexChainmailRust, media.MaxTexChainmailRust); err != nil {
			return err
		}

		opts := media.TexChainmailOptions{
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
		paths := media.TexChainmailOutputPaths{
			Primary:   out,
			Height:    outHeight,
			Metallic:  outMetallic,
			Roughness: outRoughness,
			Mask:      outMask,
		}

		report, err := media.GenerateTexChainmailFiles(paths, opts)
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
