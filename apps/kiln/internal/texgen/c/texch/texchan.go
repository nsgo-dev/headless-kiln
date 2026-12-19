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

var TexchanCommand = &clikit.Command{
	Name:    "texchan",
	Args:    "<input-image>",
	Summary: "Swizzle, invert, extract or combine RGBA texture channels and convert normal map Y polarity",
	Define:  tchnDefine,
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
		out         string
		asJSON      bool
	)

	fs.StringVar(&swizzle, "swizzle", "rgba", "4-token output RGBA channel `spec` using r, g, b, a, l (luminance), 0, 1, or uppercase R, G, B, A, L to invert")
	fs.BoolVar(&flipNormalY, "flip-normal-y", false, "invert green channel (255 - g) to convert between OpenGL (+Y) and DirectX (-Y) normal maps")
	fs.BoolVar(&renormalize, "renormalize", false, "renormalize RGB channels as a unit tangent-space normal vector")
	fs.StringVar(&alphaPath, "alpha", "", "grayscale/luminance mask `file` to inject into the output alpha channel (bilinearly resized if needed)")
	fs.BoolVar(&premul, "premul", false, "premultiply output RGB channels by output alpha (excludes -unpremul)")
	fs.BoolVar(&unpremul, "unpremul", false, "unpremultiply output RGB channels by output alpha (excludes -premul)")
	fs.StringVar(&out, "o", "", "output PNG `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texchan takes one input image, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texchan requires -o <out.png>")
		}
		if premul && unpremul {
			return clikit.Usagef("-premul and -unpremul are mutually exclusive")
		}
		canonicalSwizzle, err := mediaexr.ParseTexChannelSwizzle(swizzle)
		if err != nil {
			return clikit.Usagef("-swizzle: %v", err)
		}

		opts := mediaexr.TexChannelOptions{
			Swizzle:       canonicalSwizzle,
			FlipNormalY:   flipNormalY,
			Renormalize:   renormalize,
			AlphaMaskPath: alphaPath,
			Premultiply:   premul,
			Unpremultiply: unpremul,
		}
		rep, err := mediaexr.TransformTextureChannelsFile(args[0], out, opts)
		if err != nil {
			return err
		}

		doc := tchnResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "texchan",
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
