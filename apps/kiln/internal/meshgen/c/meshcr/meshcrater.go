package meshcr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcraterCommand = &clikit.Command{
	Name:    "meshcrater",
	Summary: "Generate procedural impact crater and caldera terrain-feature GLBs (lunar, meteor, bomb, caldera, alien)",
	Define:  mcrtrDefine,
}

type mcrtrResult struct {
	clikit.Result
	authormeshdam.MeshCraterReport
}

func mcrtrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshCraterOptions()
	var (
		outPath     string
		preset      string
		radius      float64
		depth       float64
		rimHeight   float64
		centralPeak float64
		ejectaCount int
		rings       int
		segments    int
		noiseAmp    float64
		seed        int64
		groundColor string
		rimColor    string
		floorColor  string
		accentColor string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "crater `preset`: lunar, meteor, bomb, caldera, or alien")
	fs.Float64Var(&radius, "radius", defaults.Radius, "crater rim `radius` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "crater basin `depth` in meters (> 0)")
	fs.Float64Var(&rimHeight, "rim-height", defaults.RimHeight, "raised rim `height` in meters (>= 0)")
	fs.Float64Var(&centralPeak, "central-peak", defaults.CentralPeak, "central rebound peak `factor` in [0, 1]")
	fs.IntVar(&ejectaCount, "ejecta", defaults.EjectaCount, "number of scattered ejecta `boulders` or shards (0..200)")
	fs.IntVar(&rings, "rings", defaults.Rings, "radial terrain `rings` (8..96)")
	fs.IntVar(&segments, "segments", defaults.Segments, "angular terrain `segments` (12..128)")
	fs.Float64Var(&noiseAmp, "noise", defaults.NoiseAmp, "procedural terrain `roughness` amplitude in [0, 1]")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&groundColor, "ground-color", "", "outer terrain/regolith `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&rimColor, "rim-color", "", "fractured inner rock/rim `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&floorColor, "floor-color", "", "crater floor/puddle/glow `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&accentColor, "accent-color", "", "ejecta boulder/meteorite/crystal `color` in #RRGGBB hex (empty = preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crater takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crater needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "lunar", "meteor", "bomb", "caldera", "alien":
		default:
			return clikit.Usagef("-preset must be lunar, meteor, bomb, caldera, or alien, got %q", preset)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(rimHeight) || math.IsInf(rimHeight, 0) || rimHeight < 0 {
			return clikit.Usagef("-rim-height must be finite and >= 0, got %v", rimHeight)
		}
		if math.IsNaN(centralPeak) || math.IsInf(centralPeak, 0) || centralPeak < 0 || centralPeak > 1 {
			return clikit.Usagef("-central-peak must be in [0, 1], got %v", centralPeak)
		}
		if ejectaCount < 0 || ejectaCount > 200 {
			return clikit.Usagef("-ejecta must be in [0, 200], got %d", ejectaCount)
		}
		if rings < 8 || rings > 96 {
			return clikit.Usagef("-rings must be in [8, 96], got %d", rings)
		}
		if segments < 12 || segments > 128 {
			return clikit.Usagef("-segments must be in [12, 128], got %d", segments)
		}
		if math.IsNaN(noiseAmp) || math.IsInf(noiseAmp, 0) || noiseAmp < 0 || noiseAmp > 1 {
			return clikit.Usagef("-noise must be in [0, 1], got %v", noiseAmp)
		}

		opts := authormeshdam.MeshCraterOptions{
			Preset:      preset,
			Radius:      radius,
			Depth:       depth,
			RimHeight:   rimHeight,
			CentralPeak: centralPeak,
			EjectaCount: ejectaCount,
			Rings:       rings,
			Segments:    segments,
			NoiseAmp:    noiseAmp,
			Seed:        seed,
			GroundColor: groundColor,
			RimColor:    rimColor,
			FloorColor:  floorColor,
			AccentColor: accentColor,
		}

		rep, err := authormeshdam.WriteMeshCraterGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrtrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "meshcrater"},
			MeshCraterReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, radius=%.2f, depth=%.2f, rim=%.2f, ejecta=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Radius, rep.Depth, rep.RimHeight, rep.EjectaCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
