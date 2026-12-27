package meshbe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbenchCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbench",
	Summary: "Generate procedural park, tavern, stone, picnic, and modern bench GLBs, and street benches for a park, a plaza and a transit stop",
	Define:  mbncDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"park-street", "park"}, {"plaza", "plaza"}, {"transit", "transit"}},
	Command: mstrbCommand,
})

type mbncResult struct {
	clikit.Result
	authorseamrepair.MeshBenchReport
}

func mbncDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBenchOptions()
	var (
		outPath    string
		style      string
		length     float64
		seatHeight float64
		backrest   bool
		armrests   bool
		slats      int
		woodColor  string
		frameColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bench `style`: park, tavern, stone, picnic, or modern; kiln gen mesh picnic is the full version of picnic")
	fs.Float64Var(&length, "length", defaults.Length, "overall bench `length` in meters (0.6..6.0)")
	fs.Float64Var(&seatHeight, "seat-height", defaults.SeatHeight, "seat `height` in meters (0.25..0.85)")
	fs.BoolVar(&backrest, "backrest", true, "include backrest (defaults to true for park, false for other styles unless set)")
	fs.BoolVar(&armrests, "armrests", true, "include armrests or carved side volutes (defaults to true for park, false for other styles unless set)")
	fs.IntVar(&slats, "slats", defaults.Slats, "number of wooden `slats` on seat and backrest (1..12)")
	fs.StringVar(&woodColor, "wood-color", "", "seat/plank base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&frameColor, "frame-color", "", "frame/pedestal base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for organic plank and stone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bench takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bench needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "park", "tavern", "stone", "picnic", "modern":
		default:
			return clikit.Usagef("-style must be park, tavern, stone, picnic, or modern, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.6 || length > 6.0 {
			return clikit.Usagef("-length must be in [0.6, 6.0], got %v", length)
		}
		if math.IsNaN(seatHeight) || math.IsInf(seatHeight, 0) || seatHeight < 0.25 || seatHeight > 0.85 {
			return clikit.Usagef("-seat-height must be in [0.25, 0.85], got %v", seatHeight)
		}
		if slats < 1 || slats > 12 {
			return clikit.Usagef("-slats must be in [1, 12], got %d", slats)
		}

		var backrestSet, armrestsSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "backrest":
				backrestSet = true
			case "armrests":
				armrestsSet = true
			}
		})

		opts := authorseamrepair.MeshBenchOptions{
			Style:      style,
			Length:     length,
			SeatHeight: seatHeight,
			Slats:      slats,
			WoodColor:  woodColor,
			FrameColor: frameColor,
			Seed:       seed,
		}
		if backrestSet {
			b := backrest
			opts.Backrest = &b
		}
		if armrestsSet {
			ar := armrests
			opts.Armrests = &ar
		}

		rep, err := authorseamrepair.WriteMeshBenchGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbncResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshbench"},
			MeshBenchReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2fm, seat=%.2fm, backrest=%t, armrests=%t, slats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.SeatHeight, rep.Backrest, rep.Armrests, rep.Slats, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
