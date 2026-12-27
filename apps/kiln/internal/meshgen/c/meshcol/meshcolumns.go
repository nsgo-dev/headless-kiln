package meshcol

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcolumnsCommand = &clikit.Command{
	Name:    "meshcolumns",
	Summary: "Generate procedural classical colonnade, ruined colonnade, gothic cloister, Egyptian hypostyle, and sci-fi pillar array GLBs",
	Define:  mclmDefine,
}

type mclmResult struct {
	clikit.Result
	authormeshdam.MeshColumnsReport
}

func mclmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshColumnsOptions()
	var (
		outPath      string
		preset       string
		count        int
		spacing      float64
		columnHeight float64
		columnRadius float64
		flutes       int
		damage       float64
		segments     int
		seed         int64
		stoneColor   string
		trimColor    string
		accentColor  string
		floorColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", defaults.Preset, "architectural `style`: colonnade, ruined, cloister, hypostyle, or scifi; kiln gen mesh portico makes temple fronts and kiln gen mesh cathedralarch cathedral and cloister bays")
	fs.IntVar(&count, "count", defaults.Count, "number of columns in the row `N` (2..16)")
	fs.Float64Var(&spacing, "spacing", defaults.Spacing, "center-to-center column `spacing` in meters (> 0)")
	fs.Float64Var(&columnHeight, "column-height", defaults.ColumnHeight, "column order `height` in meters (> 0)")
	fs.Float64Var(&columnRadius, "column-radius", defaults.ColumnRadius, "column shaft base `radius` in meters (> 0)")
	fs.IntVar(&flutes, "flutes", defaults.Flutes, "vertical shaft `flutes` (0 to disable, or 6..32)")
	fs.Float64Var(&damage, "damage", defaults.Damage, "weathering and fracture `damage` intensity (0..1)")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&stoneColor, "stone-color", defaults.StoneColor, "main shaft stone, marble, or alloy `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "plinth, capital, entablature, and arch trim `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent band, rubble, or emissive light strip `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&floorColor, "floor-color", defaults.FloorColor, "stylobate, paving, or deck plating `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh columns takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh columns needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "colonnade", "ruined", "cloister", "hypostyle", "scifi":
		default:
			return clikit.Usagef("-style must be colonnade, ruined, cloister, hypostyle, or scifi, got %q", preset)
		}

		if count < 2 || count > 16 {
			return clikit.Usagef("-count must be in [2, 16], got %d", count)
		}
		if math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing <= 0 {
			return clikit.Usagef("-spacing must be finite and > 0, got %v", spacing)
		}
		if math.IsNaN(columnHeight) || math.IsInf(columnHeight, 0) || columnHeight <= 0 {
			return clikit.Usagef("-column-height must be finite and > 0, got %v", columnHeight)
		}
		if math.IsNaN(columnRadius) || math.IsInf(columnRadius, 0) || columnRadius <= 0 {
			return clikit.Usagef("-column-radius must be finite and > 0, got %v", columnRadius)
		}
		if flutes != 0 && (flutes < 6 || flutes > 32) {
			return clikit.Usagef("-flutes must be 0 or in [6, 32], got %d", flutes)
		}
		if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
			return clikit.Usagef("-damage must be finite and in [0, 1], got %v", damage)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshdam.MeshColumnsOptions{
			Preset:       preset,
			Count:        count,
			Spacing:      spacing,
			ColumnHeight: columnHeight,
			ColumnRadius: columnRadius,
			Flutes:       flutes,
			Damage:       damage,
			Segments:     segments,
			Seed:         seed,
			StoneColor:   stoneColor,
			TrimColor:    trimColor,
			AccentColor:  accentColor,
			FloorColor:   floorColor,
		}

		rep, err := authormeshdam.WriteMeshColumnsGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclmResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshcolumns"},
			MeshColumnsReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, count=%d, spacing=%.2f, height=%.2f, radius=%.2f, flutes=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Count, rep.Spacing, rep.ColumnHeight, rep.ColumnRadius, rep.Flutes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
