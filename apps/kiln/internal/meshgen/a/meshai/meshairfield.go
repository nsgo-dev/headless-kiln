package meshai

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbathtub"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshairfieldCommand = &clikit.Command{
	Name:    "meshairfield",
	Summary: "Generate procedural airfield runway, ATC tower, and airstrip environment GLBs (modern, ww2, desert, carrier, bush)",
	Define:  mafdDefine,
}

type mafdResult struct {
	clikit.Result
	authormeshbathtub.MeshAirfieldReport
}

func mafdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbathtub.DefaultMeshAirfieldOptions()
	var (
		outPath      string
		preset       string
		runwayLength float64
		runwayWidth  float64
		towerHeight  float64
		lightPairs   int
		windsock     bool
		segments     int
		seed         int64
		asphaltColor string
		markingColor string
		towerColor   string
		glassColor   string
		lightColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "airfield `preset`: modern, ww2, desert, carrier, or bush")
	fs.Float64Var(&runwayLength, "runway-length", defaults.RunwayLength, "runway strip `length` in meters (> 0)")
	fs.Float64Var(&runwayWidth, "runway-width", defaults.RunwayWidth, "runway strip `width` in meters (> 0)")
	fs.Float64Var(&towerHeight, "tower-height", defaults.TowerHeight, "control tower or main mast `height` in meters (> 0)")
	fs.IntVar(&lightPairs, "light-pairs", defaults.LightPairs, "number of runway edge light `pairs` (0..24)")
	fs.BoolVar(&windsock, "windsock", defaults.Windsock, "include windsock mast and segmented fabric cone")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial `segments` for cylindrical and domed geometry (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle environment variation")
	fs.StringVar(&asphaltColor, "asphalt-color", defaults.AsphaltColor, "runway deck `color` in #RRGGBB hex")
	fs.StringVar(&markingColor, "marking-color", defaults.MarkingColor, "painted runway markings `color` in #RRGGBB hex")
	fs.StringVar(&towerColor, "tower-color", defaults.TowerColor, "ATC tower and structure `color` in #RRGGBB hex")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "tinted control-cab glass `color` in #RRGGBB hex")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive runway edge and strobe light `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh airfield takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh airfield needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "modern", "ww2", "desert", "carrier", "bush":
		default:
			return clikit.Usagef("-preset must be modern, ww2, desert, carrier, or bush, got %q", preset)
		}

		if math.IsNaN(runwayLength) || math.IsInf(runwayLength, 0) || runwayLength <= 0 {
			return clikit.Usagef("-runway-length must be finite and > 0, got %v", runwayLength)
		}
		if math.IsNaN(runwayWidth) || math.IsInf(runwayWidth, 0) || runwayWidth <= 0 {
			return clikit.Usagef("-runway-width must be finite and > 0, got %v", runwayWidth)
		}
		if math.IsNaN(towerHeight) || math.IsInf(towerHeight, 0) || towerHeight <= 0 {
			return clikit.Usagef("-tower-height must be finite and > 0, got %v", towerHeight)
		}
		if lightPairs < 0 || lightPairs > 24 {
			return clikit.Usagef("-light-pairs must be in [0, 24], got %d", lightPairs)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshbathtub.MeshAirfieldOptions{
			Preset:       preset,
			RunwayLength: runwayLength,
			RunwayWidth:  runwayWidth,
			TowerHeight:  towerHeight,
			LightPairs:   lightPairs,
			Windsock:     windsock,
			Segments:     segments,
			Seed:         seed,
			AsphaltColor: asphaltColor,
			MarkingColor: markingColor,
			TowerColor:   towerColor,
			GlassColor:   glassColor,
			LightColor:   lightColor,
		}

		rep, err := authormeshbathtub.WriteMeshAirfieldGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mafdResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshairfield"},
			MeshAirfieldReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, runway=%.1fx%.1f, tower=%.1f, lights=%d, windsock=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.RunwayLength, rep.RunwayWidth, rep.TowerHeight, rep.LightPairs, rep.Windsock, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
