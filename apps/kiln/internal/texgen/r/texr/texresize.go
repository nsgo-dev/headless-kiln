package texr

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var TexresizeCommand = &clikit.Command{
	Name:    "texresize",
	Args:    "<input.glb>",
	Summary: "Downscale and optimize embedded PNG/JPEG textures in a GLB and repack its binary buffer",
	Define:  defineTexResize,
}

type texresizeResult struct {
	clikit.Result
	Input string `json:"input"`
	File  string `json:"file"`
	authorglb.TexResizeReport
}

func defineTexResize(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		maxSize     int
		pow2        bool
		formatStr   string
		jpegQuality int
		out         string
		asJSON      bool
	)

	fs.IntVar(&maxSize, "max-size", authorglb.DefaultTexResizeMaxSize, "maximum texture width or height in `pixels` (>= 1)")
	fs.BoolVar(&pow2, "pow2", false, "snap resized texture dimensions down to powers of two")
	fs.StringVar(&formatStr, "format", string(authorglb.TexResizeFormatKeep), "output image `format`: keep, auto, png or jpeg")
	fs.IntVar(&jpegQuality, "jpeg-quality", authorglb.DefaultTexResizeJPEGQuality, "JPEG encoding `quality` in [1, 100]")
	fs.StringVar(&out, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("texresize takes one input GLB file, got %d arguments", len(args))
		}
		inPath := args[0]

		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("texresize requires -o <output.glb>")
		}
		if strings.ToLower(filepath.Ext(out)) != ".glb" {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if maxSize < 1 {
			return clikit.Usagef("-max-size must be >= 1, got %d", maxSize)
		}
		format, err := authorglb.ParseTexResizeFormat(formatStr)
		if err != nil {
			return clikit.Usagef("-format: %v", err)
		}
		if jpegQuality < 1 || jpegQuality > 100 {
			return clikit.Usagef("-jpeg-quality must be in [1, 100], got %d", jpegQuality)
		}

		inBytes, err := os.ReadFile(inPath)
		if err != nil {
			return fmt.Errorf("read %s: %w", inPath, err)
		}

		opts := authorglb.TexResizeOptions{
			MaxSize:     maxSize,
			Pow2:        pow2,
			Format:      format,
			JPEGQuality: jpegQuality,
		}
		outBytes, rep, err := authorglb.ResizeGLBTextures(inBytes, opts)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}

		doc := texresizeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "texresize",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:           inPath,
			File:            out,
			TexResizeReport: rep,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			printTexResizeSummary(w, out, rep)
		})
	}
}

func printTexResizeSummary(w io.Writer, out string, rep authorglb.TexResizeReport) {
	fmt.Fprintf(w, "wrote %s (%d -> %d bytes, %.2f%% savings; VRAM %.3f -> %.3f MB; resized %d/%d, converted %d)\n",
		out, rep.FileBytesBefore, rep.FileBytesAfter, rep.SavingsPct,
		rep.VRAMMBBefore, rep.VRAMMBAfter, rep.ImagesResized, rep.ImagesTotal, rep.ImagesConverted)
	if len(rep.Images) == 0 {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tROLE\tBEFORE\tAFTER\tMIME\tBYTES")
	for _, img := range rep.Images {
		fmt.Fprintf(tw, "%d\t%s\t%dx%d\t%dx%d\t%s -> %s\t%d -> %d\n",
			img.Index, img.Role,
			img.WidthBefore, img.HeightBefore,
			img.WidthAfter, img.HeightAfter,
			img.MimeBefore, img.MimeAfter,
			img.BytesBefore, img.BytesAfter)
	}
	_ = tw.Flush()
}
