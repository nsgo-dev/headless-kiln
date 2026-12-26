package cmdc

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

// causticCommand bakes seamless tileable, time-looping underwater caustics and matching water surface normal-map flipbooks.
var CausticCommand = &clikit.Command{
	Name:    "caustic",
	Summary: "Bake seamless tileable, time-looping caustics and water normal-map flipbook sheets",
	Define:  defineCaustic,
	Out:     clikit.OutFolder,
}

type causticResult struct {
	clikit.Result
	Style               mediatrimsheet.CausticStyle `json:"style"`
	Cols                int                         `json:"cols"`
	Rows                int                         `json:"rows"`
	Frames              int                         `json:"frames"`
	FrameSize           int                         `json:"frameSize"`
	Width               int                         `json:"width"`
	Height              int                         `json:"height"`
	FPS                 int                         `json:"fps"`
	Scale               int                         `json:"scale"`
	Seed                int64                       `json:"seed"`
	NormalStrength      float64                     `json:"normalStrength"`
	Tileable            bool                        `json:"tileable"`
	Loopable            bool                        `json:"loopable"`
	ChromaticDispersion float64                     `json:"chromaticDispersion"`
	OutDir              string                      `json:"outDir"`
	Caustics            string                      `json:"caustics"`
	WaterNormal         string                      `json:"waterNormal"`
	WaterHeight         string                      `json:"waterHeight,omitempty"`
	Manifest            string                      `json:"manifest"`
}

func defineCaustic(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		styleRaw       string
		cols           int
		rows           int
		frameSize      int
		fps            int
		scale          int
		dispersion     float64
		normalStrength float64
		seed           int64
		withHeight     bool
		outDir         string
		asJSON         bool
	)

	fs.StringVar(&styleRaw, "style", string(mediatrimsheet.DefaultCausticStyle),
		fmt.Sprintf("caustic and wave `style`: %s", strings.Join(mediatrimsheet.CausticStyles(), ", ")))
	fs.IntVar(&cols, "cols", mediatrimsheet.DefaultCausticCols,
		fmt.Sprintf("flipbook grid `columns` (%d-%d)", mediatrimsheet.MinCausticGrid, mediatrimsheet.MaxCausticGrid))
	fs.IntVar(&rows, "rows", mediatrimsheet.DefaultCausticRows,
		fmt.Sprintf("flipbook grid `rows` (%d-%d)", mediatrimsheet.MinCausticGrid, mediatrimsheet.MaxCausticGrid))
	fs.IntVar(&frameSize, "frame-size", mediatrimsheet.DefaultCausticFrameSize,
		fmt.Sprintf("square frame resolution in `pixels` (%d-%d)", mediatrimsheet.MinCausticFrameSize, mediatrimsheet.MaxCausticFrameSize))
	fs.IntVar(&fps, "fps", mediatrimsheet.DefaultCausticFPS, "playback frame rate `N` recorded in caustics.json (1-240)")
	fs.IntVar(&scale, "scale", mediatrimsheet.DefaultCausticScale,
		fmt.Sprintf("integer spatial tiling frequency `multiplier` (%d-%d)", mediatrimsheet.MinCausticScale, mediatrimsheet.MaxCausticScale))
	fs.Float64Var(&dispersion, "dispersion", mediatrimsheet.DefaultCausticDispersion,
		"RGB chromatic dispersion `strength` for underwater prism edges (0-1)")
	fs.Float64Var(&normalStrength, "normal-strength", mediatrimsheet.DefaultCausticNormalStrength,
		"tangent-space normal slope `multiplier` for water_normal.png (> 0)")
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultCausticSeed, "deterministic integer `seed`")
	fs.BoolVar(&withHeight, "with-height", false, "also write grayscale wave height/foam flipbook water_height.png")
	fs.StringVar(&outDir, "o", "", "output `folder` for caustics.png, water_normal.png, caustics.json and optional water_height.png (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("caustic takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("gen tex causticloop requires -o <folder>")
		}
		if cols < mediatrimsheet.MinCausticGrid || cols > mediatrimsheet.MaxCausticGrid {
			return clikit.Usagef("-cols must be between %d and %d, got %d", mediatrimsheet.MinCausticGrid, mediatrimsheet.MaxCausticGrid, cols)
		}
		if rows < mediatrimsheet.MinCausticGrid || rows > mediatrimsheet.MaxCausticGrid {
			return clikit.Usagef("-rows must be between %d and %d, got %d", mediatrimsheet.MinCausticGrid, mediatrimsheet.MaxCausticGrid, rows)
		}
		if frameSize < mediatrimsheet.MinCausticFrameSize || frameSize > mediatrimsheet.MaxCausticFrameSize {
			return clikit.Usagef("-frame-size must be between %d and %d, got %d", mediatrimsheet.MinCausticFrameSize, mediatrimsheet.MaxCausticFrameSize, frameSize)
		}
		if fps < 1 || fps > 240 {
			return clikit.Usagef("-fps must be between 1 and 240, got %d", fps)
		}
		if scale < mediatrimsheet.MinCausticScale || scale > mediatrimsheet.MaxCausticScale {
			return clikit.Usagef("-scale must be between %d and %d, got %d", mediatrimsheet.MinCausticScale, mediatrimsheet.MaxCausticScale, scale)
		}
		if math.IsNaN(dispersion) || math.IsInf(dispersion, 0) || dispersion < 0 || dispersion > 1 {
			return clikit.Usagef("-dispersion must be between 0 and 1, got %v", dispersion)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return clikit.Usagef("-normal-strength must be > 0, got %v", normalStrength)
		}

		style, err := mediatrimsheet.ParseCausticStyle(styleRaw)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}

		res, err := mediatrimsheet.BakeCaustics(mediatrimsheet.CausticOptions{
			Style:          style,
			Cols:           cols,
			Rows:           rows,
			FrameSize:      frameSize,
			Scale:          scale,
			Dispersion:     dispersion,
			NormalStrength: normalStrength,
			Seed:           seed,
			WithHeight:     withHeight,
		})
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		causticsPath := filepath.Join(outDir, "caustics.png")
		normalPath := filepath.Join(outDir, "water_normal.png")
		manifestPath := filepath.Join(outDir, "caustics.json")

		if err := mediaexr.WritePNG(causticsPath, res.Caustics); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(normalPath, res.WaterNormal); err != nil {
			return err
		}

		var heightPath, heightName string
		if withHeight && res.WaterHeight != nil {
			heightName = "water_height.png"
			heightPath = filepath.Join(outDir, heightName)
			if err := mediaexr.WritePNG(heightPath, res.WaterHeight); err != nil {
				return err
			}
		}

		manifest := mediatrimsheet.CausticManifest{
			Style:               res.Style,
			Cols:                res.Cols,
			Rows:                res.Rows,
			Frames:              res.Frames,
			FrameSize:           res.FrameSize,
			Width:               res.Width,
			Height:              res.Height,
			FPS:                 fps,
			Scale:               res.Scale,
			Seed:                res.Seed,
			NormalStrength:      res.NormalStrength,
			Tileable:            true,
			Loopable:            true,
			ChromaticDispersion: res.Dispersion,
			Caustics:            "caustics.png",
			WaterNormal:         "water_normal.png",
			WaterHeight:         heightName,
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return fmt.Errorf("encode caustics.json: %w", err)
		}
		if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		doc := causticResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "caustic",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:               res.Style,
			Cols:                res.Cols,
			Rows:                res.Rows,
			Frames:              res.Frames,
			FrameSize:           res.FrameSize,
			Width:               res.Width,
			Height:              res.Height,
			FPS:                 fps,
			Scale:               res.Scale,
			Seed:                res.Seed,
			NormalStrength:      res.NormalStrength,
			Tileable:            true,
			Loopable:            true,
			ChromaticDispersion: res.Dispersion,
			OutDir:              outDir,
			Caustics:            causticsPath,
			WaterNormal:         normalPath,
			WaterHeight:         heightPath,
			Manifest:            manifestPath,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			files := "caustics.png, water_normal.png, caustics.json"
			if heightName != "" {
				files = "caustics.png, water_normal.png, water_height.png, caustics.json"
			}
			fmt.Fprintf(w, "baked %s caustic flipbook %dx%d (%d frames, %dx%d px, %d fps, dispersion=%.2f, seed=%d) -> %s (%s)\n",
				res.Style, res.Cols, res.Rows, res.Frames, res.Width, res.Height, fps, res.Dispersion, res.Seed, outDir, files)
		})
	}
}
