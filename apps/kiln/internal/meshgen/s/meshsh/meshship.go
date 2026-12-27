package meshsh

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// meshshipCommand generates procedural wooden galleon, caravel, cargo freighter,
// harbor patrol boat, and sci-fi starfighter GLB ship assets.
var MeshshipCommand = &clikit.Command{
	Name:    "meshship",
	Summary: "Generate procedural pirate galleon, caravel, freighter, patrol boat or sci-fi starfighter GLB",
	Define:  mshpDefine,
}

type mshpResult struct {
	clikit.Result
	authormeshshrinkwrap.MeshShipReport
}

func mshpDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		styleStr  string
		length    float64
		sails     bool
		glow      bool
		hullColor string
		sailColor string
		trimColor string
		seed      int64
		outPath   string
		asJSON    bool
	)

	fs.StringVar(&styleStr, "style", string(authormeshshrinkwrap.DefaultShipStyle),
		fmt.Sprintf("ship `style`: %s; kiln gen mesh galleon is the full version of galleon and makes pirate ships, kiln gen mesh starfighter is the full version of starfighter, kiln gen mesh cargoship of freighter and kiln gen mesh patrolboat of patrol, and kiln gen kit ship makes vessels that sit on a waterline, with furled or full sails and an open-sea scene", strings.Join(authormeshshrinkwrap.ShipStyleNames(), ", ")))
	fs.Float64Var(&length, "length", 0, "overall ship length in `metres` (0 uses style default: 18m galleon/freighter, 12m caravel/patrol, 10m starfighter)")
	fs.BoolVar(&sails, "sails", true, "include billowing canvas sails on masts (defaults true for galleon/caravel)")
	fs.BoolVar(&glow, "lit", false, "illuminate cabin lanterns, bridge windows or ion thrusters (defaults true for starfighter)")
	fs.StringVar(&hullColor, "hull-color", "", "hull sRGB `#RRGGBB` colour (empty uses style default)")
	fs.StringVar(&sailColor, "sail-color", "", "sail or wing accent sRGB `#RRGGBB` colour (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "trim, mast or thruster sRGB `#RRGGBB` colour (empty uses style default)")
	fs.Int64Var(&seed, "seed", authormeshshrinkwrap.DefaultShipSeed, "deterministic variation `seed`")
	fs.StringVar(&outPath, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh ship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ship needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", outPath)
		}

		style, err := authormeshshrinkwrap.ParseShipStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["length"] {
			if math.IsNaN(length) || math.IsInf(length, 0) || length < authormeshshrinkwrap.MinShipLength || length > authormeshshrinkwrap.MaxShipLength {
				return clikit.Usagef("-length must be in [%.1f, %.1f], got %v", authormeshshrinkwrap.MinShipLength, authormeshshrinkwrap.MaxShipLength, length)
			}
		}

		opts := authormeshshrinkwrap.MeshShipOptions{
			Style:     style,
			Length:    length,
			HullColor: hullColor,
			SailColor: sailColor,
			TrimColor: trimColor,
			Seed:      seed,
		}
		if visited["sails"] {
			v := sails
			opts.Sails = &v
		}
		if visited["lit"] {
			v := glow
			opts.Glow = &v
		}

		report, err := authormeshshrinkwrap.WriteMeshShipGLB(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "must be #RRGGBB") || strings.Contains(err.Error(), "invalid hex") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mshpResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "meshship",
				Diagnostics: []diag.Diagnostic{},
			},
			MeshShipReport: report,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s ship (length %.2fm, sails=%t, glow=%t, %d verts, %d tris) -> %s (%d bytes)\n",
				report.Style, report.Length, report.Sails, report.Glow,
				report.Vertices, report.Triangles, report.File, report.Bytes)
		})
	}
}
