package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"image"
	"image/png"
	"os"
)

// diffCommand compares two PNG images pixel-by-pixel and optionally writes a 3-panel visual diff image.
var diffCommand = &command{
	name:    "diff",
	args:    "<a.png> <b.png>",
	summary: "Compare two PNG renders pixel-by-pixel (metrics, diff bounding box and optional visual diff)",
	define:  defineDiff,
}

type diffResult struct {
	result
	A         string                 `json:"a"`
	B         string                 `json:"b"`
	Threshold int                    `json:"threshold"`
	File      string                 `json:"file,omitempty"`
	Metrics   *mediacore.DiffMetrics `json:"metrics,omitempty"`
}

func defineDiff(a *app, fs *flag.FlagSet) func(args []string) error {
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
			return usagef("diff takes two PNG files <a.png> <b.png>, got %d arguments", len(args))
		}
		if threshold < 0 || threshold > 255 {
			return usagef("-threshold must be between 0 and 255, got %d", threshold)
		}
		pathA, pathB := args[0], args[1]
		imgA, err := readPNGImage(pathA)
		if err != nil {
			return err
		}
		imgB, err := readPNGImage(pathB)
		if err != nil {
			return err
		}
		metrics, vis, err := mediacore.CompareImages(imgA, imgB, threshold, out != "")
		if err != nil {
			return err
		}
		doc := diffResult{
			result:    result{Version: jsonVersion, Command: "diff"},
			A:         pathA,
			B:         pathB,
			Threshold: threshold,
			Metrics:   metrics,
		}
		if out != "" {
			if err := writePNGFile(out, vis); err != nil {
				return err
			}
			doc.File = out
		}
		if failOnDiff && !metrics.Same {
			doc.Error = fmt.Sprintf("%d of %d pixels differ (%.2f%%, max channel diff %d, PSNR %.2f dB)", metrics.DiffPixels, metrics.TotalPixels, metrics.DiffPercent, metrics.MaxChannelDiff, metrics.PSNR)
		}
		if !asJSON {
			if metrics.Same {
				fmt.Fprintf(a.stdout, "same (%dx%d, max diff %d, PSNR %.2f dB)\n", metrics.Width, metrics.Height, metrics.MaxChannelDiff, metrics.PSNR)
			} else {
				fmt.Fprintf(a.stdout, "different: %d/%d pixels (%.2f%%), max diff %d, MAE %.4f, PSNR %.2f dB, bbox %v\n",
					metrics.DiffPixels, metrics.TotalPixels, metrics.DiffPercent, metrics.MaxChannelDiff, metrics.MAE, metrics.PSNR, metrics.DiffBBox)
			}
			if out != "" {
				fmt.Fprintln(a.stdout, out)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func readPNGImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return img, nil
}
