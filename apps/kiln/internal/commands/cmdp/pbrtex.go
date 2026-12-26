package cmdp

import (
	"flag"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var PbrtexCommand = &clikit.Command{
	Name:    "pbrtex",
	Summary: "Generate strictly 2D-seamless procedural PBR texture sets (albedo, normal, roughness, metallic, ao, height, orm)",
	Define:  definePBRTex,
	Out:     clikit.OutMaps,
}

type pbrtexResult struct {
	clikit.Result
	mediasprite.PBRTileTexReport
}

func definePBRTex(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr string
		size      int
		scale     int
		wear      float64
		tint      string
		directX   bool
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&presetStr, "style", string(mediasprite.DefaultPBRTilePreset), "material `style`: brick, cobblestone, wood-planks, metal-plate, tiles, concrete, bark, sand-ripples, fabric-weave or hex-scifi")
	fs.IntVar(&size, "size", mediasprite.DefaultPBRTileSize, fmt.Sprintf("square texture `pixels` (%d-%d)", mediasprite.MinPBRTileSize, mediasprite.MaxPBRTileSize))
	fs.IntVar(&scale, "scale", mediasprite.DefaultPBRTileScale, fmt.Sprintf("integer pattern repeat `count` (%d-%d) preserving exact 2D periodicity", mediasprite.MinPBRTileScale, mediasprite.MaxPBRTileScale))
	fs.Float64Var(&wear, "wear", mediasprite.DefaultPBRTileWear, "weathering, grime and edge-wear `amount` (0..1)")
	fs.StringVar(&tint, "tint", "", "optional hex RGB albedo tint multiplier (`#RRGGBB` or #RGB)")
	fs.BoolVar(&directX, "directx", false, "use DirectX (-Y-up) normal map convention instead of OpenGL (+Y-up)")
	fs.Int64Var(&seed, "seed", mediasprite.DefaultPBRTileSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", clikit.MapsUsage("albedo", "normal", "roughness", "metallic", "ao", "height", "orm"))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("pbrtex takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex pbrtex requires -o <folder or albedo.png>")
		}
		preset, err := mediasprite.ParsePBRTilePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if size < mediasprite.MinPBRTileSize || size > mediasprite.MaxPBRTileSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", mediasprite.MinPBRTileSize, mediasprite.MaxPBRTileSize, size)
		}
		if scale < mediasprite.MinPBRTileScale || scale > mediasprite.MaxPBRTileScale {
			return clikit.Usagef("-scale must be between %d and %d, got %d", mediasprite.MinPBRTileScale, mediasprite.MaxPBRTileScale, scale)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}
		if strings.TrimSpace(tint) != "" {
			if _, _, err := mediasprite.ParsePBRTileHexRGB(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		set, err := mediasprite.GeneratePBRTileTex(mediasprite.PBRTileTexOptions{
			Preset:  preset,
			Size:    size,
			Scale:   scale,
			Wear:    wear,
			WearSet: true,
			Tint:    tint,
			DirectX: directX,
			Seed:    seed,
			SeedSet: true,
		})
		if err != nil {
			return err
		}
		files, err := mediasprite.WritePBRTileTex(func(name string) string { return clikit.MapPath(out, name) }, set)
		if err != nil {
			return err
		}

		doc := pbrtexResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "pbrtex",
				Diagnostics: []diag.Diagnostic{},
			},
			PBRTileTexReport: mediasprite.PBRTileTexReport{
				Preset:  string(set.Preset),
				Size:    set.Size,
				Scale:   set.Scale,
				Wear:    set.Wear,
				Tint:    set.Tint,
				DirectX: set.DirectX,
				Seed:    set.Seed,
				OutDir:  clikit.MapDir(out),
				Files:   files,
			},
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s (%dx%d, scale %d, %d maps) -> %s\n",
				set.Preset, set.Size, set.Size, set.Scale, len(files), clikit.MapDir(out))
		})
	}
}
