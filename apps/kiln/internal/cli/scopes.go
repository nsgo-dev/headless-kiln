package cli

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var scopesCommand = &command{
	name:    "scopes",
	args:    "<image.png|.exr|.hdr>",
	summary: "Measure image exposure, luminance distribution, highlight/black clipping, saturation and dynamic range, optionally writing a visual RGB/luminance histogram PNG",
	define:  defineScopes,
}

type scopesResult struct {
	result
	File  string `json:"file"`
	Chart string `json:"chart,omitempty"`
	media.ScopesReport
}

func defineScopes(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "optional visual RGB/luminance histogram PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("scopes takes one image file (.png, .exr or .hdr), got %d arguments", len(args))
		}
		imgPath := args[0]
		f, err := os.Open(imgPath)
		if err != nil {
			return err
		}
		defer f.Close()

		ext := strings.ToLower(filepath.Ext(imgPath))
		var (
			rep                        media.ScopesReport
			lHist, rHist, gHist, bHist [256]int
		)
		switch ext {
		case ".exr":
			lin, derr := media.DecodeEXR(f)
			if derr != nil {
				return fmt.Errorf("decode %s: %w", imgPath, derr)
			}
			rep, lHist, rHist, gHist, bHist = media.AnalyzeLinearScopes(lin)
		case ".hdr", ".pic":
			hdrImg, derr := render3d.DecodeHDR(f)
			if derr != nil {
				return fmt.Errorf("decode %s: %w", imgPath, derr)
			}
			lin := media.NewLinearImage(hdrImg.Width, hdrImg.Height)
			for i, rgb := range hdrImg.RGB {
				lin.Pix[i*4+0], lin.Pix[i*4+1], lin.Pix[i*4+2], lin.Pix[i*4+3] = rgb[0], rgb[1], rgb[2], 1
			}
			rep, lHist, rHist, gHist, bHist = media.AnalyzeLinearScopes(lin)
		default:
			img, _, derr := image.Decode(f)
			if derr != nil {
				return fmt.Errorf("decode %s: %w", imgPath, derr)
			}
			rep, lHist, rHist, gHist, bHist = media.AnalyzeImageScopes(img)
		}

		doc := scopesResult{
			result:       result{Version: jsonVersion, Command: "scopes"},
			File:         imgPath,
			ScopesReport: rep,
		}
		if out != "" {
			chart := media.RenderScopesChart(lHist, rHist, gHist, bHist)
			if err := writePNGFile(out, chart); err != nil {
				return err
			}
			doc.Chart = out
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s: %dx%d mean=%.4f median=%.4f p05=%.4f p95=%.4f max=%.4f clipped=%.2f%% crushed=%.2f%% DR=%.2f stops\n",
				imgPath, rep.Width, rep.Height, rep.MeanLuma, rep.MedianLuma, rep.P05Luma, rep.P95Luma, rep.MaxRadiance, rep.ClippedHighPct, rep.CrushedBlackPct, rep.DynamicRangeStops)
			if doc.Chart != "" {
				fmt.Fprintln(a.stdout, doc.Chart)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
