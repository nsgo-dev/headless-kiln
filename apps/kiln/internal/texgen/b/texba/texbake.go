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

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// texbakeCommand synthesizes seamless tileable procedural PBR material sets (albedo, normal, ORM, height and material.json).
var TexbakeCommand = &clikit.Command{
	Name:    "texbake",
	Summary: "Bake seamless tileable procedural PBR material maps (albedo, normal, ORM, height) from the built-in library",
	Define:  defineTexBake,
}

type texbakeListResult struct {
	clikit.Result
	Materials []media.PBRMaterialInfo `json:"materials"`
}

type texbakeResult struct {
	clikit.Result
	Material         media.PBRMaterial     `json:"material"`
	Description      string                `json:"description"`
	Size             int                   `json:"size"`
	Scale            int                   `json:"scale"`
	Wear             float64               `json:"wear"`
	NormalStrength   float64               `json:"normalStrength"`
	Seed             int64                 `json:"seed"`
	OutDir           string                `json:"outDir"`
	Albedo           string                `json:"albedo"`
	Normal           string                `json:"normal"`
	ORM              string                `json:"orm"`
	Height           string                `json:"height"`
	Manifest         string                `json:"manifest"`
	TileabilityError float64               `json:"tileabilityError"`
	AO               media.PBRChannelStats `json:"ao"`
	Roughness        media.PBRChannelStats `json:"roughness"`
	Metallic         media.PBRChannelStats `json:"metallic"`
}

func defineTexBake(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		materialRaw    string
		size           int
		scale          int
		wear           float64
		normalStrength float64
		seed           int64
		list           bool
		outDir         string
		asJSON         bool
	)

	fs.StringVar(&materialRaw, "material", string(media.DefaultPBRMaterial),
		fmt.Sprintf("PBR material `preset`: %s", strings.Join(media.PBRMaterials(), ", ")))
	fs.IntVar(&size, "size", media.DefaultPBRSize,
		fmt.Sprintf("square texture resolution in `pixels` (%d-%d)", media.MinPBRSize, media.MaxPBRSize))
	fs.IntVar(&scale, "scale", media.DefaultPBRScale,
		fmt.Sprintf("integer tiling repeat `count` (%d-%d)", media.MinPBRScale, media.MaxPBRScale))
	fs.Float64Var(&wear, "wear", media.DefaultPBRWear, "weathering, grime and roughness boost `amount` (0-1)")
	fs.Float64Var(&normalStrength, "normal-strength", media.DefaultPBRNormalStrength, "tangent-space normal slope `multiplier` (> 0)")
	fs.Int64Var(&seed, "seed", media.DefaultPBRSeed, "deterministic integer `seed`")
	fs.BoolVar(&list, "list", false, "list all built-in procedural PBR materials and exit")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for albedo.png, normal.png, orm.png, height.png and material.json (required unless -list)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("texbake takes no positional arguments, got %d", len(args))
		}

		if list {
			catalog := media.PBRMaterialCatalog()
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
			return clikit.Usagef("texbake needs -out-dir <dir> (or -list)")
		}
		if size < media.MinPBRSize || size > media.MaxPBRSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", media.MinPBRSize, media.MaxPBRSize, size)
		}
		if scale < media.MinPBRScale || scale > media.MaxPBRScale {
			return clikit.Usagef("-scale must be between %d and %d, got %d", media.MinPBRScale, media.MaxPBRScale, scale)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}
		if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
			return clikit.Usagef("-normal-strength must be > 0, got %v", normalStrength)
		}

		mat, err := media.ParsePBRMaterial(materialRaw)
		if err != nil {
			return clikit.Usagef("-material: %v", err)
		}

		res, err := media.BakePBRMaterial(media.PBRBakeOptions{
			Material:       mat,
			Size:           size,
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

		if err := media.WritePNG(albedoPath, res.Albedo); err != nil {
			return err
		}
		if err := media.WritePNG(normalPath, res.Normal); err != nil {
			return err
		}
		if err := media.WritePNG(ormPath, res.ORM); err != nil {
			return err
		}
		if err := media.WritePNG(heightPath, res.Height); err != nil {
			return err
		}

		manifest := media.PBRMaterialManifest{
			Material:         res.Material,
			Description:      res.Description,
			Size:             res.Size,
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
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return fmt.Errorf("encode material.json: %w", err)
		}
		if err := media.WriteFile(manifestPath, buf.Bytes()); err != nil {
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
			Size:             res.Size,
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
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "baked %s PBR material (%dx%d px, scale=%d, wear=%.2f, seed=%d, seamErr=%.4f, rough=%.2f, metal=%.2f) -> %s (albedo.png, normal.png, orm.png, height.png, material.json)\n",
				res.Material, res.Size, res.Size, res.Scale, res.Wear, res.Seed, res.TileabilityError, res.Roughness.Mean, res.Metallic.Mean, outDir)
		})
	}
}
