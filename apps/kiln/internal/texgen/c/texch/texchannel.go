package texch

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexchannelCommand = &clikit.Command{
	Name:    "texchannel",
	Args:    "<input-image>",
	Summary: "Swizzle, invert, extract or combine RGBA texture channels and convert normal map Y polarity",
	Note:    "-flip-y inverts the green channel and nothing else; to strengthen, renormalize or repair a normal map as well, use kiln texnormalfix. To pack several images into one, use kiln texpack.",
	Define:  clikit.OneInput(tchnDefine),
}

type tchnResult struct {
	clikit.Result
	mediaexr.TexChannelReport
}

func tchnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		swizzle     string
		flipNormalY bool
		renormalize bool
		alphaPath   string
		premul      bool
		unpremul    bool
		exprs       [4]string
		invert      string
		linear      bool
		out         string
		asJSON      bool
	)

	fs.StringVar(&swizzle, "swizzle", "rgba", "4-token output RGBA channel `spec` using r, g, b, a, l (luminance), 0, 1, or uppercase R, G, B, A, L to invert")
	fs.BoolVar(&flipNormalY, "flip-y", false, "invert green channel (255 - g) to convert between OpenGL (+Y) and DirectX (-Y) normal maps")
	fs.BoolVar(&renormalize, "renormalize", false, "renormalize RGB channels as a unit tangent-space normal vector")
	fs.StringVar(&alphaPath, "alpha", "", "grayscale/luminance mask `file` to inject into the output alpha channel (bilinearly resized if needed)")
	fs.BoolVar(&premul, "premul", false, "premultiply output RGB channels by output alpha (excludes -unpremul)")
	fs.BoolVar(&unpremul, "unpremul", false, "unpremultiply output RGB channels by output alpha (excludes -premul)")
	fs.StringVar(&exprs[0], "r", "", "output R channel `expr` replacing its -swizzle token: a token, luma, avg, min or max of RGB, or a constant in [0,1], each optionally after a 1- or ! prefix that inverts it")
	fs.StringVar(&exprs[1], "g", "", "output G channel `expr` replacing its -swizzle token (see -r)")
	fs.StringVar(&exprs[2], "b", "", "output B channel `expr` replacing its -swizzle token (see -r)")
	fs.StringVar(&exprs[3], "a", "", "output A channel `expr` replacing its -swizzle token (see -r)")
	fs.StringVar(&invert, "invert-channels", "", "output `channels` from r, g, b, a to invert after -swizzle and the channel expressions (e.g. g, rgb, rgba)")
	fs.BoolVar(&linear, "linear", false, "invert values derived from RGB in linear space through the sRGB transfer curves, keeping perceived midtones; alpha and constants invert as stored")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texchannel takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texchannel requires -o <out.png>")
		}
		if err := clikit.NeedEdit(fs, "swizzle", "flip-y", "renormalize", "alpha", "premul", "unpremul", "r", "g", "b", "a", "invert-channels"); err != nil {
			return err
		}
		if premul && unpremul {
			return clikit.Usagef("-premul and -unpremul are mutually exclusive")
		}
		canonicalSwizzle, err := mediaexr.ParseTexChannelSwizzle(swizzle)
		if err != nil {
			return clikit.Usagef("-swizzle: %v", err)
		}

		for i, e := range exprs {
			if strings.TrimSpace(e) == "" {
				continue
			}
			if _, err := mediaexr.ParseTexChannelExpr(e); err != nil {
				return clikit.Usagef("-%s: %v", "rgba"[i:i+1], err)
			}
		}
		if _, err := mediaexr.ParseTexChannelInvert(invert); err != nil {
			return clikit.Usagef("-invert-channels: %v", err)
		}
		opts := mediaexr.TexChannelOptions{
			Swizzle:       canonicalSwizzle,
			FlipNormalY:   flipNormalY,
			Renormalize:   renormalize,
			AlphaMaskPath: alphaPath,
			Premultiply:   premul,
			Unpremultiply: unpremul,
			Exprs:         exprs,
			Invert:        invert,
			Linear:        linear,
		}
		rep, err := mediaexr.TransformTextureChannelsFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tchnResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "texchannel",
				Diagnostics: []diag.Diagnostic{},
			},
			TexChannelReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			tchnPrintSummary(w, rep)
		})
	}
}

func tchnPrintSummary(w io.Writer, rep mediaexr.TexChannelReport) {
	var extras []string
	if rep.Channels != nil {
		extras = append(extras, "channels="+strings.Join(rep.Channels, ","))
	}
	if rep.Linear {
		extras = append(extras, "linear")
	}
	if rep.FlipNormalY {
		extras = append(extras, "flip-normal-y")
	}
	if rep.Renormalized {
		extras = append(extras, "renormalized")
	}
	if rep.AlphaInjected {
		extras = append(extras, "alpha-injected")
	}
	suffix := ""
	if len(extras) > 0 {
		suffix = ", " + strings.Join(extras, ", ")
	}
	fmt.Fprintf(w, "%s (%dx%d, swizzle=%s%s)\n", rep.Output, rep.Width, rep.Height, rep.Swizzle, suffix)
}
