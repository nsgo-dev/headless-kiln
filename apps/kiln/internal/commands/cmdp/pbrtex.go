package cmdp

import (
	"flag"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

var PbrtexCommand = &clikit.Command{
	Name:    "pbrtex",
	Summary: "Generate strictly 2D-seamless procedural PBR texture sets (albedo, normal, roughness, metallic, ao, height, orm)",
	Define:  definePBRTex,
}

type pbrtexResult struct {
	clikit.Result
	media.PBRTileTexReport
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
		outDir    string
		asJSON    bool
	)

	fs.StringVar(&presetStr, "preset", string(media.DefaultPBRTilePreset), "material `preset`: brick, cobblestone, wood-planks, metal-plate, tiles, concrete, bark, sand-ripples, fabric-weave or hex-scifi")
	fs.IntVar(&size, "size", media.DefaultPBRTileSize, fmt.Sprintf("square texture `pixels` (%d-%d)", media.MinPBRTileSize, media.MaxPBRTileSize))
	fs.IntVar(&scale, "scale", media.DefaultPBRTileScale, fmt.Sprintf("integer pattern repeat `count` (%d-%d) preserving exact 2D periodicity", media.MinPBRTileScale, media.MaxPBRTileScale))
	fs.Float64Var(&wear, "wear", media.DefaultPBRTileWear, "weathering, grime and edge-wear `amount` (0..1)")
	fs.StringVar(&tint, "tint", "", "optional hex RGB albedo tint multiplier (`#RRGGBB` or `#RGB`)")
	fs.BoolVar(&directX, "directx", false, "use DirectX (-Y-up) normal map convention instead of OpenGL (+Y-up)")
	fs.Int64Var(&seed, "seed", media.DefaultPBRTileSeed, "deterministic RNG `seed`")
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for the 7 PNG maps (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("pbrtex takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("pbrtex requires -out-dir <dir>")
		}
		preset, err := media.ParsePBRTilePreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}
		if size < media.MinPBRTileSize || size > media.MaxPBRTileSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", media.MinPBRTileSize, media.MaxPBRTileSize, size)
		}
		if scale < media.MinPBRTileScale || scale > media.MaxPBRTileScale {
			return clikit.Usagef("-scale must be between %d and %d, got %d", media.MinPBRTileScale, media.MaxPBRTileScale, scale)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}
		if strings.TrimSpace(tint) != "" {
			if _, _, err := media.ParsePBRTileHexRGB(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		set, err := media.GeneratePBRTileTex(media.PBRTileTexOptions{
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
		files, err := media.WritePBRTileTex(outDir, set)
		if err != nil {
			return err
		}

		doc := pbrtexResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "pbrtex",
				Diagnostics: []diag.Diagnostic{},
			},
			PBRTileTexReport: media.PBRTileTexReport{
				Preset:  string(set.Preset),
				Size:    set.Size,
				Scale:   set.Scale,
				Wear:    set.Wear,
				Tint:    set.Tint,
				DirectX: set.DirectX,
				Seed:    set.Seed,
				OutDir:  outDir,
				Files:   files,
			},
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s (%dx%d, scale %d, %d maps) -> %s\n",
				set.Preset, set.Size, set.Size, set.Scale, len(files), outDir)
		})
	}
}
