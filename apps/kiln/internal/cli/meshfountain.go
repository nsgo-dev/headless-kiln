package cli

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// meshfountainCommand generates procedural architectural fountain GLB props.
var meshfountainCommand = &command{
	name:    "meshfountain",
	summary: "Generate procedural architectural fountain GLB props (tiered, plaza, wall, zen, modern)",
	define:  mfntDefine,
}

type mfntResult struct {
	result
	author.MeshFountainReport
}

func mfntDefine(a *app, fs *flag.FlagSet) func([]string) error {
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
	fs.StringVar(&style, "style", string(author.DefaultMeshFountainStyle),
		fmt.Sprintf("fountain `style`: %s", strings.Join(author.MeshFountainStyleNames(), ", ")))
	fs.Float64Var(&radius, "radius", author.DefaultMeshFountainRadius, "outer basin radius in `metres`")
	fs.Float64Var(&height, "height", author.DefaultMeshFountainHeight, "total fountain height in `metres`")
	fs.IntVar(&tiers, "tiers", author.DefaultMeshFountainTiers, "number of stacked water bowls for tiered/modern styles (`1..4`)")
	fs.IntVar(&segments, "segments", author.DefaultMeshFountainSegments, "radial `segments` for lathed basins and bowls (6..128)")
	fs.BoolVar(&water, "water", true, "include glossy translucent water pool and cascade stream submesh")
	fs.StringVar(&stoneColor, "stone-color", author.DefaultMeshFountainStoneColor, "stone or concrete PBR base color as `#RRGGBB`")
	fs.StringVar(&waterColor, "water-color", author.DefaultMeshFountainWaterColor, "water PBR base color as `#RRGGBB`")
	fs.StringVar(&accentColor, "accent-color", author.DefaultMeshFountainAccentColor, "bronze, trim or bamboo accent PBR base color as `#RRGGBB`")
	fs.Int64Var(&seed, "seed", author.DefaultMeshFountainSeed, "deterministic RNG `seed` for subtle architectural variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("meshfountain takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return usagef("meshfountain needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return usagef("-radius must be positive, got %v", radius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return usagef("-height must be positive, got %v", height)
		}
		if tiers < 1 || tiers > 4 {
			return usagef("-tiers must be in [1, 4], got %d", tiers)
		}
		if segments < 6 || segments > 128 {
			return usagef("-segments must be in [6, 128], got %d", segments)
		}

		opts := author.MeshFountainOptions{
			Style:       author.MeshFountainStyle(style),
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
		report, err := author.WriteMeshFountainGLB(out, opts)
		if err != nil {
			if strings.Contains(err.Error(), "unsupported fountain style") ||
				strings.Contains(err.Error(), "invalid hex color") ||
				strings.Contains(err.Error(), "must be") {
				return usagef("%v", err)
			}
			return err
		}

		doc := mfntResult{
			result: result{
				Version:     jsonVersion,
				Command:     "meshfountain",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshFountainReport: report,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s fountain (r=%.2fm, h=%.2fm, tiers=%d, water=%v, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Radius, report.Height, report.Tiers, report.Water,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
