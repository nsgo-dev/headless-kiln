package meshcau

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// meshcauldronCommand generates procedural RPG alchemy cauldrons, witch brewing pots,
// tripod kettles, ritual basins, and tavern stew pots as multi-material GLB assets.
var MeshcauldronCommand = &clikit.Command{
	Name:    "meshcauldron",
	Summary: "Generate procedural RPG alchemy cauldrons, witch pots, tripod kettles and ritual vessels as GLB",
	Define:  mcldDefine,
}

type mcldResult struct {
	clikit.Result
	Style       string         `json:"style"`
	Radius      float64        `json:"radius"`
	Height      float64        `json:"height"`
	Segments    int            `json:"segments"`
	Liquid      bool           `json:"liquid"`
	Glow        bool           `json:"glow"`
	Bubbles     int            `json:"bubbles"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

func mcldDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out         string
		style       string
		radius      float64
		height      float64
		segments    int
		liquid      bool
		glow        bool
		bodyColor   string
		liquidColor string
		trimColor   string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&style, "style", string(authorcore.DefaultCauldronStyle),
		fmt.Sprintf("cauldron `style`: %s", strings.Join(authorcore.CauldronStyleNames(), ", ")))
	fs.Float64Var(&radius, "radius", authorcore.DefaultCauldronRadius,
		"belly radius in `metres`")
	fs.Float64Var(&height, "height", 0,
		"vessel or tripod assembly height in `metres` (0 uses style default: 0.55 for witch, 1.45 for tripod)")
	fs.IntVar(&segments, "segments", authorcore.DefaultCauldronSegments,
		fmt.Sprintf("radial lathe `segments` (%d..%d)", authorcore.MinCauldronSegments, authorcore.MaxCauldronSegments))
	fs.BoolVar(&liquid, "liquid", true,
		"generate interior liquid surface disc and bubbling spheres submesh")
	fs.BoolVar(&glow, "glow", true,
		"enable emissive glow on the liquid potion material")
	fs.StringVar(&bodyColor, "body-color", "",
		"optional `#RRGGBB` sRGB override for the vessel body material")
	fs.StringVar(&liquidColor, "liquid-color", "",
		"optional `#RRGGBB` sRGB override for the interior liquid material")
	fs.StringVar(&trimColor, "trim-color", "",
		"optional `#RRGGBB` sRGB override for handles, rings, bands and tripod hardware")
	fs.Int64Var(&seed, "seed", authorcore.DefaultCauldronSeed,
		"deterministic RNG `seed` for bubble placement")
	fs.BoolVar(&asJSON, "json", false,
		"write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh cauldron takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh cauldron needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		heightExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "height" {
				heightExplicit = true
			}
		})
		if heightExplicit && height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		opts := authorcore.CauldronOptions{
			Style:       authorcore.CauldronStyle(style),
			Radius:      radius,
			Height:      height,
			Segments:    segments,
			Liquid:      liquid,
			Glow:        glow,
			BodyColor:   bodyColor,
			LiquidColor: liquidColor,
			TrimColor:   trimColor,
			Seed:        seed,
		}

		rep, err := authorcore.WriteMeshCauldronGLB(out, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh cauldron:") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mcldResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshcauldron",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       string(rep.Style),
			Radius:      rep.Radius,
			Height:      rep.Height,
			Segments:    rep.Segments,
			Liquid:      rep.Liquid,
			Glow:        rep.Glow,
			Bubbles:     rep.Bubbles,
			Seed:        rep.Seed,
			File:        rep.File,
			Bytes:       rep.Bytes,
			Meshes:      rep.Meshes,
			Vertices:    rep.Vertices,
			Triangles:   rep.Triangles,
			Materials:   rep.Materials,
			Bounds:      rep.Bounds,
			HasUVs:      rep.HasUVs,
			HasTangents: rep.HasTangents,
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s cauldron (radius %.2fm, height %.2fm, %d verts, %d tris, liquid=%v, glow=%v) -> %s (%d bytes)\n",
				rep.Style, rep.Radius, rep.Height, rep.Vertices, rep.Triangles, rep.Liquid, rep.Glow, rep.File, rep.Bytes)
		})
	}
}
