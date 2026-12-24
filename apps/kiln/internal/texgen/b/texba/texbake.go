package texba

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
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// texbakeCommand synthesizes seamless tileable procedural PBR material sets (albedo, normal, ORM, height and material.json).
var TexbakeCommand = &clikit.Command{
	Name:    "texbake",
	Summary: "Bake seamless tileable procedural PBR material maps (albedo, normal, ORM, height) from the built-in library",
	Define:  defineTexBake,
}

type texbakeListResult struct {
	clikit.Result
	Materials []mediasprite.PBRMaterialInfo `json:"materials"`
}

type texbakeResult struct {
	clikit.Result
	Material         mediasprite.PBRMaterial     `json:"material"`
	Description      string                      `json:"description"`
	Size             int                         `json:"size,omitempty"`
	Resolution       [2]int                      `json:"resolution"`
	Scale            int                         `json:"scale"`
	Wear             float64                     `json:"wear"`
	NormalStrength   float64                     `json:"normalStrength"`
	Seed             int64                       `json:"seed"`
	OutDir           string                      `json:"outDir"`
	Albedo           string                      `json:"albedo"`
	Normal           string                      `json:"normal"`
	ORM              string                      `json:"orm"`
	Height           string                      `json:"height"`
	Manifest         string                      `json:"manifest"`
	TileabilityError float64                     `json:"tileabilityError"`
	AO               mediasprite.PBRChannelStats `json:"ao"`
	Roughness        mediasprite.PBRChannelStats `json:"roughness"`
	Metallic         mediasprite.PBRChannelStats `json:"metallic"`
}

func defineTexBake(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		materialRaw    string
		scale          int
		wear           float64
		normalStrength float64
		seed           int64
		list           bool
		outDir         string
		asJSON         bool
	)

	fs.StringVar(&materialRaw, "material", string(mediasprite.DefaultPBRMaterial),
		fmt.Sprintf("PBR material `preset`: %s", strings.Join(mediasprite.PBRMaterials(), ", ")))
	size := clikit.SizeVar(fs, mediasprite.DefaultPBRSize, mediasprite.MinPBRSize, mediasprite.MaxPBRSize)
	fs.IntVar(&scale, "scale", mediasprite.DefaultPBRScale,
		fmt.Sprintf("integer tiling repeat `count` (%d-%d)", mediasprite.MinPBRScale, mediasprite.MaxPBRScale))
	fs.Float64Var(&wear, "wear", mediasprite.DefaultPBRWear, "weathering, grime and roughness boost `amount` (0-1)")
	fs.Float64Var(&normalStrength, "normal-strength", mediasprite.DefaultPBRNormalStrength, "tangent-space normal slope `multiplier` (> 0)")
	fs.Int64Var(&seed, "seed", mediasprite.DefaultPBRSeed, "deterministic integer `seed`")
	fs.BoolVar(&list, "list", false, "list all built-in procedural PBR materials and exit")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for albedo.png, normal.png, orm.png, height.png and material.json (required unless -list)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex bake takes no positional arguments, got %d", len(args))
		}

		if list {
			catalog := mediasprite.PBRMaterialCatalog()
			doc := texbakeListResult{
				Result: clikit.Result{
					Version:     clikit.JSONVersion,
					Command:     "texbake",
					Diagnostics: []diag.Diagnostic{},
				},
				Materials: catalog,
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
				tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
				for _, info := range catalog {
					fmt.Fprintf(tw, "%s\t[%s]\t%s\n", info.Name, info.Category, info.Description)
				}
				_ = tw.Flush()
			})
		}

		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("gen tex bake needs -out-dir <dir> (or -list)")
		}
		if err := size.Check(); err != nil {
			return err
		}
		if scale < mediasprite.MinPBRScale || scale > mediasprite.MaxPBRScale {
			return clikit.Usagef("-scale must be between %d and %d, got %d", mediasprite.MinPBRScale, mediasprite.MaxPBRScale, scale)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return clikit.Usagef("-normal-strength must be > 0, got %v", normalStrength)
		}

		mat, err := mediasprite.ParsePBRMaterial(materialRaw)
		if err != nil {
			return clikit.Usagef("-material: %v", err)
		}

		res, err := mediasprite.BakePBRMaterial(mediasprite.PBRBakeOptions{
			Material:       mat,
			Width:          size.W,
			Height:         size.H,
			Scale:          scale,
			Wear:           wear,
			NormalStrength: normalStrength,
			Seed:           seed,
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
		manifestPath := filepath.Join(outDir, "material.json")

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

		manifest := mediasprite.PBRMaterialManifest{
			Material:         res.Material,
			Description:      res.Description,
			Scale:            res.Scale,
			Wear:             res.Wear,
			NormalStrength:   res.NormalStrength,
			Seed:             res.Seed,
			Albedo:           "albedo.png",
			Normal:           "normal.png",
			ORM:              "orm.png",
			Height:           "height.png",
			TileabilityError: res.TileabilityError,
			AO:               res.AO,
			Roughness:        res.Roughness,
			Metallic:         res.Metallic,
		}
		// A square bake keeps the material.json it always wrote; a non-square one records both sides instead of size.
		if res.Resolution[0] == res.Resolution[1] {
			manifest.Size = res.Resolution[0]
		} else {
			manifest.Resolution = res.Resolution[:]
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return fmt.Errorf("encode material.json: %w", err)
		}
		if err := mediaexr.WriteFile(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		doc := texbakeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "texbake",
				Diagnostics: []diag.Diagnostic{},
			},
			Material:         res.Material,
			Description:      res.Description,
			Resolution:       res.Resolution,
			Scale:            res.Scale,
			Wear:             res.Wear,
			NormalStrength:   res.NormalStrength,
			Seed:             res.Seed,
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			ORM:              ormPath,
			Height:           heightPath,
			Manifest:         manifestPath,
			TileabilityError: res.TileabilityError,
			AO:               res.AO,
			Roughness:        res.Roughness,
			Metallic:         res.Metallic,
		}
		if res.Resolution[0] == res.Resolution[1] {
			doc.Size = res.Resolution[0]
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "baked %s PBR material (%dx%d px, scale=%d, wear=%.2f, seed=%d, seamErr=%.4f, rough=%.2f, metal=%.2f) -> %s (albedo.png, normal.png, orm.png, height.png, material.json)\n",
				res.Material, res.Resolution[0], res.Resolution[1], res.Scale, res.Wear, res.Seed, res.TileabilityError, res.Roughness.Mean, res.Metallic.Mean, outDir)
		})
	}
}
