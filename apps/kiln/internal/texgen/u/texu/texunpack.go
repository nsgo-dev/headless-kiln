package texu

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexwear"
)

var TexunpackCommand = &clikit.Command{
	Name:    "texunpack",
	Summary: "Unpack a packed ORM, Unity MaskMap, MRA, or RGBA texture into individual grayscale PNG channel maps",
	Define:  tunpDefine,
}

type tunpResult struct {
	clikit.Result
	mediatexwear.TexUnpackReport
}

func tunpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		inPath          string
		outDir          string
		preset          string
		prefix          string
		channels        string
		invert          string
		skipOpaqueAlpha bool
		asJSON          bool
	)

	fs.StringVar(&inPath, "in", "", "input packed RGBA PNG or JPEG `file` (required)")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for unpacked grayscale PNG files (required)")
	fs.StringVar(&preset, "preset", mediatexwear.TexUnpackPresetRGBA, "channel naming `preset`: rgba, orm (ao/roughness/metallic), maskmap (metallic/ao/detail/smoothness), or mra (metallic/roughness/ao)")
	fs.StringVar(&prefix, "prefix", "", "output filename `prefix` (defaults to input filename stem)")
	fs.StringVar(&channels, "channels", "", "optional channel subset `filter` from r, g, b, a (e.g. rgb or rg)")
	fs.StringVar(&invert, "invert-channels", "", "optional channels to `invert` as 255-v (e.g. a for Unity smoothness to roughness)")
	fs.BoolVar(&skipOpaqueAlpha, "skip-opaque-alpha", true, "skip writing alpha PNG when all pixels have A=255 (unless a is in -channels or -preset is maskmap)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texunpack takes flags only, got unexpected positional argument %q", args[0])
		}
		if strings.TrimSpace(inPath) == "" {
			return clikit.Usagef("texunpack requires -in <file>")
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("texunpack requires -out-dir <dir>")
		}

		p := strings.ToLower(strings.TrimSpace(preset))
		switch p {
		case mediatexwear.TexUnpackPresetRGBA, mediatexwear.TexUnpackPresetORM, mediatexwear.TexUnpackPresetMaskMap, mediatexwear.TexUnpackPresetMRA:
		default:
			return clikit.Usagef("-preset must be rgba, orm, maskmap, or mra, got %q", preset)
		}
		if err := tunpCheckChannelSpec("channels", channels); err != nil {
			return err
		}
		if err := tunpCheckChannelSpec("invert-channels", invert); err != nil {
			return err
		}
		if strings.ContainsAny(prefix, `/\`) || strings.Contains(prefix, "..") {
			return clikit.Usagef("-prefix must not contain path separators or '..', got %q", prefix)
		}

		opts := mediatexwear.DefaultTexUnpackOptions()
		opts.Preset = p
		opts.Prefix = prefix
		opts.Channels = channels
		opts.Invert = invert
		opts.SkipOpaqueAlpha = skipOpaqueAlpha

		report, err := mediatexwear.TexUnpackFile(inPath, outDir, opts)
		if err != nil {
			return err
		}

		doc := tunpResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texunpack"},
			TexUnpackReport: report,
		}
		if !asJSON {
			names := make([]string, len(report.Channels))
			for i, ch := range report.Channels {
				names[i] = ch.Filename
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, wrote=%d: %s)\n",
				report.OutDir, report.Width, report.Height, report.Preset,
				report.WrittenCount, strings.Join(names, ", "))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tunpCheckChannelSpec(flagName, spec string) error {
	s := strings.ToLower(strings.TrimSpace(spec))
	for i := range len(s) {
		switch s[i] {
		case 'r', 'g', 'b', 'a':
		default:
			return clikit.Usagef("-%s contains invalid channel %q (want subset of r, g, b, a)", flagName, s[i])
		}
	}
	return nil
}
