package clitexpack

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// diffCommand compares two PNG images pixel-by-pixel and optionally writes a 3-panel visual diff image.
var DiffCommand = &cliassemble2.Command{
	Name:    "diff",
	Args:    "<a.png> <b.png>",
	Summary: "Compare two PNG renders pixel-by-pixel (metrics, diff bounding box and optional visual diff)",
	Define:  defineDiff,
}

type DiffResult struct {
	clicore.JSONResult
	A         string                 `json:"a"`
	B         string                 `json:"b"`
	Threshold int                    `json:"threshold"`
	File      string                 `json:"file,omitempty"`
	Metrics   *mediacore.DiffMetrics `json:"metrics,omitempty"`
}

func defineDiff(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		threshold  int
		failOnDiff bool
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "optional output PNG `file` for a labelled A | B | DIFF visual comparison image")
	fs.IntVar(&threshold, "threshold", 0, "per-channel tolerance `N` (0-255): pixels within N on every channel count as identical")
	fs.BoolVar(&failOnDiff, "fail-on-diff", false, "exit 1 when any pixel differs beyond -threshold")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("diff takes two PNG files <a.png> <b.png>, got %d arguments", len(args))
		}
		if threshold < 0 || threshold > 255 {
			return clicore.Usagef("-threshold must be between 0 and 255, got %d", threshold)
		}
		pathA, pathB := args[0], args[1]
		imgA, err := ReadPNGImage(pathA)
		if err != nil {
			return err
		}
		imgB, err := ReadPNGImage(pathB)
		if err != nil {
			return err
		}
		metrics, vis, err := mediacore.CompareImages(imgA, imgB, threshold, out != "")
		if err != nil {
			return err
		}
		doc := DiffResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "diff"},
			A:          pathA,
			B:          pathB,
			Threshold:  threshold,
			Metrics:    metrics,
		}
		if out != "" {
			if err := climesh.WritePNGFile(out, vis); err != nil {
				return err
			}
			doc.File = out
		}
		if failOnDiff && !metrics.Same {
			doc.Error = fmt.Sprintf("%d of %d pixels differ (%.2f%%, max channel diff %d, PSNR %.2f dB)", metrics.DiffPixels, metrics.TotalPixels, metrics.DiffPercent, metrics.MaxChannelDiff, metrics.PSNR)
		}
		if !asJSON {
			if metrics.Same {
				fmt.Fprintf(a.Stdout, "same (%dx%d, max diff %d, PSNR %.2f dB)\n", metrics.Width, metrics.Height, metrics.MaxChannelDiff, metrics.PSNR)
			} else {
				fmt.Fprintf(a.Stdout, "different: %d/%d pixels (%.2f%%), max diff %d, MAE %.4f, PSNR %.2f dB, bbox %v\n",
					metrics.DiffPixels, metrics.TotalPixels, metrics.DiffPercent, metrics.MaxChannelDiff, metrics.MAE, metrics.PSNR, metrics.DiffBBox)
			}
			if out != "" {
				fmt.Fprintln(a.Stdout, out)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func ReadPNGImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, lfsguard.Explain(path, fmt.Errorf("%s: %w", path, err))
	}
	return img, nil
}
