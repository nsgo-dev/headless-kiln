package cmdt

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// trimpackCommand synthesizes horizontally tileable procedural PBR trim-sheet texture packs and UV band manifests.
var TrimpackCommand = &clikit.Command{
	Name:    "trimpack",
	Summary: "Generate horizontally tileable procedural PBR trim-sheet maps and UV band manifest for kiln trim",
	Define:  defineTrimPack,
}

type trimpackResult struct {
	clikit.Result
	Style    mediatrimsheet.TrimStyle       `json:"style"`
	Size     int                            `json:"size"`
	Width    float64                        `json:"width"`
	Seed     int64                          `json:"seed"`
	BitDepth int                            `json:"bitDepth"`
	OutDir   string                         `json:"outDir"`
	Albedo   string                         `json:"albedo"`
	Normal   string                         `json:"normal"`
	ORM      string                         `json:"orm"`
	Height   string                         `json:"height"`
	Manifest string                         `json:"manifest"`
	Strips   []mediatrimsheet.TrimStripInfo `json:"strips"`
}

func defineTrimPack(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		styleRaw       string
		outDir         string
		sz             int
		seed           int64
		worldWidth     float64
		normalStrength float64
		bitDepth       int
		asJSON         bool
	)

	fs.StringVar(&styleRaw, "style", string(mediatrimsheet.DefaultTrimPackStyle),
		fmt.Sprintf("trim-sheet preset `style`: %s", strings.Join(mediatrimsheet.TrimStyles(), ", ")))
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for albedo.png, normal.png, orm.png, height.png and trimsheet.json (required)")
	fs.IntVar(&sz, "size", mediatrimsheet.DefaultTrimPackSize,
		fmt.Sprintf("square texture resolution in `pixels` (%d-%d)", mediatrimsheet.MinTrimPackSize, mediatrimsheet.MaxTrimPackSize))
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultTrimPackSeed, "deterministic integer `seed`")
	fs.Float64Var(&worldWidth, "width", mediatrimsheet.DefaultTrimPackWorldWidth, "world-space U=1 width in `meters` recorded in trimsheet.json for kiln trim (> 0)")
	fs.Float64Var(&normalStrength, "normal-strength", mediatrimsheet.DefaultTrimPackNormalStrength, "tangent-space normal slope `multiplier` (> 0)")
	fs.IntVar(&bitDepth, "bit-depth", mediatrimsheet.DefaultTrimPackBitDepth, "height.png bit depth `N`: 8 or 16")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("trimpack takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("trimpack needs -out-dir <dir>")
		}
		if math.IsNaN(worldWidth) || math.IsInf(worldWidth, 0) || worldWidth <= 0 {
			return clikit.Usagef("-width must be > 0, got %v", worldWidth)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return clikit.Usagef("-normal-strength must be > 0, got %v", normalStrength)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return clikit.Usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}

		style, err := mediatrimsheet.ParseTrimStyle(styleRaw)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}

		res, err := mediatrimsheet.GenerateTrimSheet(mediatrimsheet.TrimSheetOptions{
			Style:          style,
			Size:           sz,
			Seed:           seed,
			WorldWidth:     worldWidth,
			NormalStrength: normalStrength,
			BitDepth:       bitDepth,
		})
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		ormPath := filepath.Join(outDir, "orm.png")
		heightPath := filepath.Join(outDir, "height.png")
		manifestPath := filepath.Join(outDir, "trimsheet.json")

		if err := mediaexr.WritePNG(albedoPath, res.Albedo); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(normalPath, res.Normal); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(ormPath, res.ORM); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(heightPath, res.Height); err != nil {
			return err
		}

		manifest := mediatrimsheet.TrimSheetManifest{
			Style:    res.Style,
			Size:     res.Size,
			Width:    res.WorldWidth,
			Seed:     res.Seed,
			BitDepth: res.BitDepth,
			Albedo:   "albedo.png",
			Normal:   "normal.png",
			ORM:      "orm.png",
			Height:   "height.png",
			Strips:   res.Strips,
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return fmt.Errorf("encode trimsheet.json: %w", err)
		}
		if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		doc := trimpackResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "trimpack",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:    res.Style,
			Size:     res.Size,
			Width:    res.WorldWidth,
			Seed:     res.Seed,
			BitDepth: res.BitDepth,
			OutDir:   outDir,
			Albedo:   albedoPath,
			Normal:   normalPath,
			ORM:      ormPath,
			Height:   heightPath,
			Manifest: manifestPath,
			Strips:   res.Strips,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s trim sheet (%dx%d px, %d strips, %d-bit height, seed=%d) -> %s (albedo.png, normal.png, orm.png, height.png, trimsheet.json)\n",
				res.Style, res.Size, res.Size, len(res.Strips), res.BitDepth, res.Seed, outDir)
		})
	}
}
