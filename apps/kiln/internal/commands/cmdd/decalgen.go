package cmdd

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

// decalgenCommand synthesizes procedural PBR game decals and packed multi-decal atlases.
var DecalgenCommand = &clikit.Command{
	Name:    "decalgen",
	Summary: "Generate procedural PBR game decals and packed decal sheets (albedo, normal, ORM); kiln gen tex decal makes one colour image, in more types",
	Define:  defineDecalGen,
	Out:     clikit.OutMaps,
}

type decalgenResult struct {
	clikit.Result
	Type      string                           `json:"type"`
	Sheet     bool                             `json:"sheet"`
	Cols      int                              `json:"cols"`
	Rows      int                              `json:"rows"`
	CellSize  int                              `json:"cellSize"`
	Width     int                              `json:"width"`
	Height    int                              `json:"height"`
	Seed      int64                            `json:"seed"`
	OutDir    string                           `json:"outDir"`
	Albedo    string                           `json:"albedo"`
	Normal    string                           `json:"normal"`
	ORM       string                           `json:"orm"`
	AtlasFile string                           `json:"atlasFile,omitempty"`
	Decals    []mediatrimsheet.DecalAtlasEntry `json:"decals"`
}

type decalAtlasManifest struct {
	Cols     int                              `json:"cols"`
	Rows     int                              `json:"rows"`
	CellSize int                              `json:"cellSize"`
	Width    int                              `json:"width"`
	Height   int                              `json:"height"`
	Seed     int64                            `json:"seed"`
	Albedo   string                           `json:"albedo"`
	Normal   string                           `json:"normal"`
	ORM      string                           `json:"orm"`
	Decals   []mediatrimsheet.DecalAtlasEntry `json:"decals"`
}

func defineDecalGen(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		typeSpec       string
		out            string
		cellSize       int
		seed           int64
		colorHex       string
		normalStrength float64
		asJSON         bool
	)

	fs.StringVar(&typeSpec, "type", "sheet",
		fmt.Sprintf("decal `type`: sheet (4x2 atlas of all 8), a single type (%s), or a comma-separated list", strings.Join(mediatrimsheet.DecalTypes(), ", ")))
	fs.StringVar(&out, "o", "", clikit.MapsUsage("albedo", "normal", "orm")+"; a sheet adds atlas.json (required)")
	fs.IntVar(&cellSize, "size", mediatrimsheet.DefaultDecalCellSize,
		fmt.Sprintf("per-decal square resolution in `pixels` (%d-%d)", mediatrimsheet.MinDecalCellSize, mediatrimsheet.MaxDecalCellSize))
	fs.Int64Var(&seed, "seed", mediatrimsheet.DefaultDecalSeed, "deterministic integer `seed`")
	fs.StringVar(&colorHex, "color", "", "optional sRGB hex tint `#rrggbb` or #rgb (defaults to each decal's palette)")
	fs.Float64Var(&normalStrength, "normal-strength", mediatrimsheet.DefaultDecalNormalStrength, "tangent-space normal slope `multiplier` (> 0)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("decalgen takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex decalgen requires -o <folder or albedo.png>")
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return clikit.Usagef("-normal-strength must be > 0, got %v", normalStrength)
		}

		types, _, err := mediatrimsheet.ParseDecalTypes(typeSpec)
		if err != nil {
			return clikit.Usagef("-type: %v", err)
		}

		res, err := mediatrimsheet.GenerateDecal(mediatrimsheet.DecalOptions{
			Types:          types,
			CellSize:       cellSize,
			Seed:           seed,
			Color:          colorHex,
			NormalStrength: normalStrength,
		})
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		outDir := clikit.MapDir(out)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := clikit.MapPath(out, "albedo")
		normalPath := clikit.MapPath(out, "normal")
		ormPath := clikit.MapPath(out, "orm")

		if err := mediaexr.WritePNG(albedoPath, res.Albedo); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(normalPath, res.Normal); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(ormPath, res.ORM); err != nil {
			return err
		}

		atlasPath := ""
		if res.IsSheet {
			atlasPath = clikit.MapFile(out, "atlas.json")
			manifest := decalAtlasManifest{
				Cols:     res.Cols,
				Rows:     res.Rows,
				CellSize: res.CellSize,
				Width:    res.Width,
				Height:   res.Height,
				Seed:     res.Seed,
				Albedo:   filepath.Base(albedoPath),
				Normal:   filepath.Base(normalPath),
				ORM:      filepath.Base(ormPath),
				Decals:   res.Entries,
			}
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			if err := enc.Encode(manifest); err != nil {
				return fmt.Errorf("encode decal atlas json: %w", err)
			}
			if err := mediaexr.WriteFile(atlasPath, buf.Bytes()); err != nil {
				return err
			}
		}

		resolvedType := strings.ToLower(strings.TrimSpace(typeSpec))
		if resolvedType == "" {
			resolvedType = "sheet"
		}

		doc := decalgenResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "decalgen",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:      resolvedType,
			Sheet:     res.IsSheet,
			Cols:      res.Cols,
			Rows:      res.Rows,
			CellSize:  res.CellSize,
			Width:     res.Width,
			Height:    res.Height,
			Seed:      res.Seed,
			OutDir:    outDir,
			Albedo:    albedoPath,
			Normal:    normalPath,
			ORM:       ormPath,
			AtlasFile: atlasPath,
			Decals:    res.Entries,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if res.IsSheet {
				fmt.Fprintf(w, "generated %dx%d decal atlas (%d decals, %dx%d px, seed=%d) -> %s (%s, %s, %s, %s)\n",
					res.Cols, res.Rows, len(res.Entries), res.Width, res.Height, res.Seed, outDir, filepath.Base(albedoPath), filepath.Base(normalPath), filepath.Base(ormPath), filepath.Base(atlasPath))
				return
			}
			fmt.Fprintf(w, "generated %s decal (%dx%d px, seed=%d) -> %s (%s, %s, %s)\n",
				res.Types[0], res.Width, res.Height, res.Seed, outDir, filepath.Base(albedoPath), filepath.Base(normalPath), filepath.Base(ormPath))
		})
	}
}
