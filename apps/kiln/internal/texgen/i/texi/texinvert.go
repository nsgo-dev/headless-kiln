package texi

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
)

var TexinvertCommand = &clikit.Command{
	Name:    "texinvert",
	Args:    "<input-image>",
	Summary: "Invert selected RGBA channels, flip OpenGL/DirectX normal map Y, or swizzle PBR texture channels",
	Define:  tinvDefine,
}

type tinvResult struct {
	clikit.Result
	mediatexmagic.TexInvertReport
}

func tinvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		preset            string
		channels          string
		swizzle           string
		linear            bool
		renormalizeNormal bool
		out               string
		asJSON            bool
	)
	fs.StringVar(&preset, "preset", mediatexmagic.TexInvertPresetCustom, "inversion `preset`: custom, normal-y (OpenGL<->DirectX Y-flip), rough-to-gloss, gloss-to-rough, alpha, rgb, or rgba")
	fs.StringVar(&channels, "channels", "", "channels to invert as a subset of r,g,b,a (e.g. g, rgb, a, rgba; defaults to rgb when -preset is custom and -swizzle is empty)")
	fs.StringVar(&swizzle, "swizzle", "", "4-character output channel `mapping` from r,g,b,a,R,G,B,A,0,1 (uppercase inverts, e.g. rGb1, bgra, rrr1)")
	fs.BoolVar(&linear, "linear", false, "invert RGB channels in linear space using sRGB transfer curves")
	fs.BoolVar(&renormalizeNormal, "renormalize-normal", false, "renormalize RGB as a unit tangent-space normal with nz >= 0 after channel operations")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texinvert takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texinvert needs -o for the output file")
		}

		normPreset, err := mediatexmagic.ParseTexInvertPreset(preset)
		if err != nil {
			return clikit.Usagef("-preset must be custom, normal-y, rough-to-gloss, gloss-to-rough, alpha, rgb, or rgba, got %q", preset)
		}
		if normPreset != mediatexmagic.TexInvertPresetCustom && strings.TrimSpace(channels) != "" {
			return clikit.Usagef("-channels cannot be combined with -preset %q (use -preset custom)", normPreset)
		}
		normChannels, err := mediatexmagic.ParseTexInvertChannels(channels)
		if err != nil {
			return clikit.Usagef("-channels %v", strings.TrimPrefix(err.Error(), "media: "))
		}
		normSwizzle, err := mediatexmagic.ParseTexInvertSwizzle(swizzle)
		if err != nil {
			return clikit.Usagef("-swizzle %v", strings.TrimPrefix(err.Error(), "media: "))
		}

		opts := mediatexmagic.DefaultTexInvertOptions()
		opts.Preset = normPreset
		opts.Channels = normChannels
		opts.Swizzle = normSwizzle
		opts.Linear = linear
		opts.RenormalizeNormal = renormalizeNormal

		report, err := mediatexmagic.InvertTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tinvResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "texinvert"},
			TexInvertReport: report,
		}
		if !asJSON {
			swizPart := ""
			if report.Swizzle != "" {
				swizPart = ", swizzle=" + report.Swizzle
			}
			fmt.Fprintf(a.Stdout, "%s (%dx%d, preset=%s, inverted=%s%s, linear=%t, renormalize=%t)\n",
				report.Output, report.Width, report.Height,
				report.Preset, report.InvertedChannels, swizPart,
				report.Linear, report.RenormalizeNormal)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
