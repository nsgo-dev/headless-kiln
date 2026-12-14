package cli

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var texinvertCommand = &command{
	name:    "texinvert",
	args:    "<input-image>",
	summary: "Invert selected RGBA channels, flip OpenGL/DirectX normal map Y, or swizzle PBR texture channels",
	define:  tinvDefine,
}

type tinvResult struct {
	result
	media.TexInvertReport
}

func tinvDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		preset            string
		channels          string
		swizzle           string
		linear            bool
		renormalizeNormal bool
		out               string
		asJSON            bool
	)
	fs.StringVar(&preset, "preset", media.TexInvertPresetCustom, "inversion `preset`: custom, normal-y (OpenGL<->DirectX Y-flip), rough-to-gloss, gloss-to-rough, alpha, rgb, or rgba")
	fs.StringVar(&channels, "channels", "", "channels to invert as a subset of r,g,b,a (e.g. g, rgb, a, rgba; defaults to rgb when -preset is custom and -swizzle is empty)")
	fs.StringVar(&swizzle, "swizzle", "", "4-character output channel `mapping` from r,g,b,a,R,G,B,A,0,1 (uppercase inverts, e.g. rGb1, bgra, rrr1)")
	fs.BoolVar(&linear, "linear", false, "invert RGB channels in linear space using sRGB transfer curves")
	fs.BoolVar(&renormalizeNormal, "renormalize-normal", false, "renormalize RGB as a unit tangent-space normal with nz >= 0 after channel operations")
	fs.StringVar(&out, "o", "", "output 8-bit RGBA PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("texinvert takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("texinvert needs -o for the output file")
		}

		normPreset, err := media.ParseTexInvertPreset(preset)
		if err != nil {
			return usagef("-preset must be custom, normal-y, rough-to-gloss, gloss-to-rough, alpha, rgb, or rgba, got %q", preset)
		}
		if normPreset != media.TexInvertPresetCustom && strings.TrimSpace(channels) != "" {
			return usagef("-channels cannot be combined with -preset %q (use -preset custom)", normPreset)
		}
		normChannels, err := media.ParseTexInvertChannels(channels)
		if err != nil {
			return usagef("-channels %v", strings.TrimPrefix(err.Error(), "media: "))
		}
		normSwizzle, err := media.ParseTexInvertSwizzle(swizzle)
		if err != nil {
			return usagef("-swizzle %v", strings.TrimPrefix(err.Error(), "media: "))
		}

		opts := media.DefaultTexInvertOptions()
		opts.Preset = normPreset
		opts.Channels = normChannels
		opts.Swizzle = normSwizzle
		opts.Linear = linear
		opts.RenormalizeNormal = renormalizeNormal

		report, err := media.InvertTexFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tinvResult{
			result:          result{Version: jsonVersion, Command: "texinvert"},
			TexInvertReport: report,
		}
		if !asJSON {
			swizPart := ""
			if report.Swizzle != "" {
				swizPart = ", swizzle=" + report.Swizzle
			}
			fmt.Fprintf(a.stdout, "%s (%dx%d, preset=%s, inverted=%s%s, linear=%t, renormalize=%t)\n",
				report.Output, report.Width, report.Height,
				report.Preset, report.InvertedChannels, swizPart,
				report.Linear, report.RenormalizeNormal)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
