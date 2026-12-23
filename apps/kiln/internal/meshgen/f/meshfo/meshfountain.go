package meshfo

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// meshfountainCommand generates procedural architectural fountain GLB props.
var MeshfountainCommand = &clikit.Command{
	Name:    "meshfountain",
	Summary: "Generate procedural architectural fountain GLB props (tiered, plaza, wall, zen, modern)",
	Define:  mfntDefine,
}

type mfntResult struct {
	clikit.Result
	authormeshglobe.MeshFountainReport
}

func mfntDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out         string
		style       string
		radius      float64
		height      float64
		tiers       int
		segments    int
		water       bool
		stoneColor  string
		waterColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", string(authormeshglobe.DefaultMeshFountainStyle),
		fmt.Sprintf("fountain `style`: %s", strings.Join(authormeshglobe.MeshFountainStyleNames(), ", ")))
	fs.Float64Var(&radius, "radius", authormeshglobe.DefaultMeshFountainRadius, "outer basin radius in `metres`")
	fs.Float64Var(&height, "height", authormeshglobe.DefaultMeshFountainHeight, "total fountain height in `metres`")
	fs.IntVar(&tiers, "tiers", authormeshglobe.DefaultMeshFountainTiers, "number of stacked water bowls for tiered/modern styles (`1..4`)")
	fs.IntVar(&segments, "segments", authormeshglobe.DefaultMeshFountainSegments, "radial `segments` for lathed basins and bowls (6..128)")
	fs.BoolVar(&water, "water", true, "include glossy translucent water pool and cascade stream submesh")
	fs.StringVar(&stoneColor, "stone-color", authormeshglobe.DefaultMeshFountainStoneColor, "stone or concrete PBR base color as `#RRGGBB`")
	fs.StringVar(&waterColor, "water-color", authormeshglobe.DefaultMeshFountainWaterColor, "water PBR base color as `#RRGGBB`")
	fs.StringVar(&accentColor, "accent-color", authormeshglobe.DefaultMeshFountainAccentColor, "bronze, trim or bamboo accent PBR base color as `#RRGGBB`")
	fs.Int64Var(&seed, "seed", authormeshglobe.DefaultMeshFountainSeed, "deterministic RNG `seed` for subtle architectural variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh fountain takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen mesh fountain needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be positive, got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}
		if tiers < 1 || tiers > 4 {
			return clikit.Usagef("-tiers must be in [1, 4], got %d", tiers)
		}
		if segments < 6 || segments > 128 {
			return clikit.Usagef("-segments must be in [6, 128], got %d", segments)
		}

		opts := authormeshglobe.MeshFountainOptions{
			Style:       authormeshglobe.MeshFountainStyle(style),
			Radius:      radius,
			Height:      height,
			Tiers:       tiers,
			Segments:    segments,
			Water:       &water,
			StoneColor:  stoneColor,
			WaterColor:  waterColor,
			AccentColor: accentColor,
			Seed:        seed,
		}
		report, err := authormeshglobe.WriteMeshFountainGLB(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "unsupported fountain style") ||
				strings.Contains(err.Error(), "invalid hex color") ||
				strings.Contains(err.Error(), "must be") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mfntResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshfountain",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshFountainReport: report,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s fountain (r=%.2fm, h=%.2fm, tiers=%d, water=%v, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Radius, report.Height, report.Tiers, report.Water,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
