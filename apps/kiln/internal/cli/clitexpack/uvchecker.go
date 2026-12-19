package clitexpack

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// uvcheckerCommand synthesizes Blender-style UV diagnostic test grid and color grid textures.
var UvcheckerCommand = &cliassemble2.Command{
	Name:    "uvchecker",
	Summary: "Generate Blender-style UV test grid, color grid, radial and coordinate gradient textures",
	Define:  defineUVChecker,
}

type UvcheckerResult struct {
	clicore.JSONResult
	Type     mediacore.UVCheckerType `json:"type"`
	Size     int                     `json:"size"`
	Tiles    int                     `json:"tiles"`
	Subtiles int                     `json:"subtiles"`
	Labels   bool                    `json:"labels"`
	Output   string                  `json:"output"`
}

func defineUVChecker(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		gridType string
		size     int
		tiles    int
		subtiles int
		labels   bool
		out      string
		asJSON   bool
	)

	fs.StringVar(&gridType, "type", string(mediacore.DefaultUVCheckerType),
		fmt.Sprintf("UV diagnostic grid `style`: %s", strings.Join(mediacore.UVCheckerTypes(), ", ")))
	fs.IntVar(&size, "size", mediacore.DefaultUVCheckerSize,
		fmt.Sprintf("square PNG width and height in `pixels` (%d-%d)", mediacore.MinUVCheckerSize, mediacore.MaxUVCheckerSize))
	fs.IntVar(&tiles, "tiles", mediacore.DefaultUVCheckerTiles,
		fmt.Sprintf("macro grid tiles per axis `N` (%d-%d)", mediacore.MinUVCheckerTiles, mediacore.MaxUVCheckerTiles))
	fs.IntVar(&subtiles, "subtiles", mediacore.DefaultUVCheckerSubtiles,
		fmt.Sprintf("fine sub-checker divisions per macro tile `N` (%d-%d)", mediacore.MinUVCheckerSubtiles, mediacore.MaxUVCheckerSubtiles))
	fs.BoolVar(&labels, "labels", true, "draw crisp alphanumeric tile coordinate labels (A1, B1, ...) in color-grid and uv-grid")
	fs.StringVar(&out, "o", "", "output `.png` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("uvchecker takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("uvchecker needs -o <uvchecker.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clicore.Usagef("-o must end in .png, got %q", out)
		}
		if size < mediacore.MinUVCheckerSize || size > mediacore.MaxUVCheckerSize {
			return clicore.Usagef("-size must be between %d and %d, got %d", mediacore.MinUVCheckerSize, mediacore.MaxUVCheckerSize, size)
		}
		if tiles < mediacore.MinUVCheckerTiles || tiles > mediacore.MaxUVCheckerTiles {
			return clicore.Usagef("-tiles must be between %d and %d, got %d", mediacore.MinUVCheckerTiles, mediacore.MaxUVCheckerTiles, tiles)
		}
		if subtiles < mediacore.MinUVCheckerSubtiles || subtiles > mediacore.MaxUVCheckerSubtiles {
			return clicore.Usagef("-subtiles must be between %d and %d, got %d", mediacore.MinUVCheckerSubtiles, mediacore.MaxUVCheckerSubtiles, subtiles)
		}

		parsedType, err := mediacore.ParseUVCheckerType(gridType)
		if err != nil {
			return clicore.Usagef("-type: %v", err)
		}

		res, err := mediacore.GenerateUVChecker(mediacore.UVCheckerOptions{
			Type:     parsedType,
			Size:     size,
			Tiles:    tiles,
			Subtiles: subtiles,
			Labels:   labels,
		})
		if err != nil {
			return clicore.Usagef("%v", err)
		}

		if err := climesh.WritePNGFile(out, res.Image); err != nil {
			return err
		}

		doc := UvcheckerResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "uvchecker",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:     res.Type,
			Size:     res.Size,
			Tiles:    res.Tiles,
			Subtiles: res.Subtiles,
			Labels:   res.Labels,
			Output:   out,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s UV checker (%dx%d px, %dx%d tiles, %d subtiles, labels=%v) -> %s\n",
				res.Type, res.Size, res.Size, res.Tiles, res.Tiles, res.Subtiles, res.Labels, out)
		})
	}
}
