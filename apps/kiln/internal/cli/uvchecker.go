package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// uvcheckerCommand synthesizes Blender-style UV diagnostic test grid and color grid textures.
var uvcheckerCommand = &command{
	name:    "uvchecker",
	summary: "Generate Blender-style UV test grid, color grid, radial and coordinate gradient textures",
	define:  defineUVChecker,
}

type uvcheckerResult struct {
	result
	Type     media.UVCheckerType `json:"type"`
	Size     int                 `json:"size"`
	Tiles    int                 `json:"tiles"`
	Subtiles int                 `json:"subtiles"`
	Labels   bool                `json:"labels"`
	Output   string              `json:"output"`
}

func defineUVChecker(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		gridType string
		size     int
		tiles    int
		subtiles int
		labels   bool
		out      string
		asJSON   bool
	)

	fs.StringVar(&gridType, "type", string(media.DefaultUVCheckerType),
		fmt.Sprintf("UV diagnostic grid `style`: %s", strings.Join(media.UVCheckerTypes(), ", ")))
	fs.IntVar(&size, "size", media.DefaultUVCheckerSize,
		fmt.Sprintf("square PNG width and height in `pixels` (%d-%d)", media.MinUVCheckerSize, media.MaxUVCheckerSize))
	fs.IntVar(&tiles, "tiles", media.DefaultUVCheckerTiles,
		fmt.Sprintf("macro grid tiles per axis `N` (%d-%d)", media.MinUVCheckerTiles, media.MaxUVCheckerTiles))
	fs.IntVar(&subtiles, "subtiles", media.DefaultUVCheckerSubtiles,
		fmt.Sprintf("fine sub-checker divisions per macro tile `N` (%d-%d)", media.MinUVCheckerSubtiles, media.MaxUVCheckerSubtiles))
	fs.BoolVar(&labels, "labels", true, "draw crisp alphanumeric tile coordinate labels (A1, B1, ...) in color-grid and uv-grid")
	fs.StringVar(&out, "o", "", "output `.png` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("uvchecker takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("uvchecker needs -o <uvchecker.png>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return usagef("-o must end in .png, got %q", out)
		}
		if size < media.MinUVCheckerSize || size > media.MaxUVCheckerSize {
			return usagef("-size must be between %d and %d, got %d", media.MinUVCheckerSize, media.MaxUVCheckerSize, size)
		}
		if tiles < media.MinUVCheckerTiles || tiles > media.MaxUVCheckerTiles {
			return usagef("-tiles must be between %d and %d, got %d", media.MinUVCheckerTiles, media.MaxUVCheckerTiles, tiles)
		}
		if subtiles < media.MinUVCheckerSubtiles || subtiles > media.MaxUVCheckerSubtiles {
			return usagef("-subtiles must be between %d and %d, got %d", media.MinUVCheckerSubtiles, media.MaxUVCheckerSubtiles, subtiles)
		}

		parsedType, err := media.ParseUVCheckerType(gridType)
		if err != nil {
			return usagef("-type: %v", err)
		}

		res, err := media.GenerateUVChecker(media.UVCheckerOptions{
			Type:     parsedType,
			Size:     size,
			Tiles:    tiles,
			Subtiles: subtiles,
			Labels:   labels,
		})
		if err != nil {
			return usagef("%v", err)
		}

		if err := writePNGFile(out, res.Image); err != nil {
			return err
		}

		doc := uvcheckerResult{
			result: result{
				Version:     jsonVersion,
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s UV checker (%dx%d px, %dx%d tiles, %d subtiles, labels=%v) -> %s\n",
				res.Type, res.Size, res.Size, res.Tiles, res.Tiles, res.Subtiles, res.Labels, out)
		})
	}
}
