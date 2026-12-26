package clitintmask

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

var ScopesCommand = &cliassemble2.Command{
	Name:    "scopes",
	Args:    "<image.png|.exr|.hdr>",
	Summary: "Measure image exposure, luminance distribution, highlight/black clipping, saturation and dynamic range, optionally writing a visual scope chart PNG (histogram, waveform, parade, vectorscope or all)",
	Define:  defineScopes,
}

type ScopesResult struct {
	clicore.JSONResult
	File  string `json:"file"`
	Chart string `json:"chart,omitempty"`
	Mode  string `json:"mode,omitempty"`
	mediacore.ScopesReport
}

func defineScopes(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		mode   string
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "optional visual scope chart PNG `file`")
	fs.StringVar(&mode, "mode", mediacore.ScopeModeHistogram, "visual scope chart `mode`: histogram, waveform, parade, vectorscope or all")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("scopes takes one image file (.png, .exr or .hdr), got %d arguments", len(args))
		}
		if out != "" && !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o %q must end in .png", out)
		}
		scopeMode, err := mediacore.ValidateScopeMode(mode)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		imgPath := args[0]
		f, err := os.Open(imgPath)
		if err != nil {
			return err
		}
		defer f.Close()

		ext := strings.ToLower(filepath.Ext(imgPath))
		var (
			rep                        mediacore.ScopesReport
			lHist, rHist, gHist, bHist [256]int
			linImg                     *mediaexr.LinearImage
			ldrImg                     image.Image
		)
		switch ext {
		case ".exr", ".hdr", ".pic":
			decode := render3d.DecodeHDR
			if ext == ".exr" {
				decode = render3d.DecodeEXR
			}
			hdrImg, derr := decode(f)
			if derr != nil {
				return fmt.Errorf("decode %s: %w", imgPath, derr)
			}
			lin := mediaexr.NewLinearImage(hdrImg.Width, hdrImg.Height)
			for i, rgb := range hdrImg.RGB {
				lin.Pix[i*4+0], lin.Pix[i*4+1], lin.Pix[i*4+2], lin.Pix[i*4+3] = rgb[0], rgb[1], rgb[2], 1
			}
			linImg = lin
			rep, lHist, rHist, gHist, bHist = mediacore.AnalyzeLinearScopes(lin)
		default:
			img, _, derr := image.Decode(f)
			if derr != nil {
				return fmt.Errorf("decode %s: %w", imgPath, derr)
			}
			ldrImg = img
			rep, lHist, rHist, gHist, bHist = mediacore.AnalyzeImageScopes(img)
		}

		doc := ScopesResult{
			JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "scopes"},
			File:         imgPath,
			ScopesReport: rep,
		}
		if out != "" {
			var chart *image.RGBA
			if scopeMode == mediacore.ScopeModeHistogram {
				chart = mediacore.RenderScopesChart(lHist, rHist, gHist, bHist)
			} else if linImg != nil {
				chart, err = mediacore.RenderLinearScopeChart(linImg, scopeMode)
			} else {
				chart, err = mediacore.RenderScopeChart(ldrImg, scopeMode)
			}
			if err != nil {
				return err
			}
			if err := climesh.WritePNGFile(out, chart); err != nil {
				return err
			}
			doc.Chart = out
			doc.Mode = scopeMode
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s: %dx%d mean=%.4f median=%.4f p05=%.4f p95=%.4f max=%.4f clipped=%.2f%% crushed=%.2f%% DR=%.2f stops\n",
				imgPath, rep.Width, rep.Height, rep.MeanLuma, rep.MedianLuma, rep.P05Luma, rep.P95Luma, rep.MaxRadiance, rep.ClippedHighPct, rep.CrushedBlackPct, rep.DynamicRangeStops)
			if doc.Chart != "" {
				fmt.Fprintln(a.Stdout, doc.Chart)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
