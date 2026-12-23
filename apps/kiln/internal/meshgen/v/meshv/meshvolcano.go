package meshv

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshvolcanoCommand = &clikit.Command{
	Name:    "meshvolcano",
	Summary: "Generate procedural volcano terrain GLBs (stratovolcano, active, shield, island, obsidian)",
	Define:  mvlcDefine,
}

type mvlcResult struct {
	clikit.Result
	authormeshweld.MeshVolcanoReport
}

func mvlcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshVolcanoOptions()
	var (
		outPath      string
		preset       string
		baseRadius   float64
		height       float64
		craterRadius float64
		craterDepth  float64
		lavaFlows    int
		rings        int
		segments     int
		roughnessAmp float64
		seed         int64
		rockColor    string
		ashColor     string
		lavaColor    string
		waterColor   string
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "volcano `preset`: stratovolcano, active, shield, island, or obsidian")
	fs.Float64Var(&baseRadius, "base-radius", defaults.BaseRadius, "outer base `radius` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "summit peak `height` in meters (> 0)")
	fs.Float64Var(&craterRadius, "crater-radius", defaults.CraterRadius, "summit crater `radius` in meters (> 0 and < base-radius)")
	fs.Float64Var(&craterDepth, "crater-depth", defaults.CraterDepth, "summit crater `depth` in meters (>= 0 and < height)")
	fs.IntVar(&lavaFlows, "lava-flows", defaults.LavaFlows, "number of radial lava `flows` or fissures (0..16)")
	fs.IntVar(&rings, "rings", defaults.Rings, "radial terrain `rings` (6..128)")
	fs.IntVar(&segments, "segments", defaults.Segments, "angular `segments` around the cone (12..128)")
	fs.Float64Var(&roughnessAmp, "roughness-amp", defaults.RoughnessAmp, "procedural terrain roughness `amplitude` in meters (>= 0)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed`")
	fs.StringVar(&rockColor, "rock-color", defaults.RockColor, "dark basalt rock `color` in #RRGGBB hex")
	fs.StringVar(&ashColor, "ash-color", defaults.AshColor, "volcanic ash and scree `color` in #RRGGBB hex")
	fs.StringVar(&lavaColor, "lava-color", defaults.LavaColor, "emissive molten lava `color` in #RRGGBB hex")
	fs.StringVar(&waterColor, "water-color", defaults.WaterColor, "ocean water ring `color` in #RRGGBB hex (island preset)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh volcano takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh volcano needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "stratovolcano", "active", "shield", "island", "obsidian":
		default:
			return clikit.Usagef("-preset must be stratovolcano, active, shield, island, or obsidian, got %q", preset)
		}

		if math.IsNaN(baseRadius) || math.IsInf(baseRadius, 0) || baseRadius <= 0 {
			return clikit.Usagef("-base-radius must be finite and > 0, got %v", baseRadius)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(craterRadius) || math.IsInf(craterRadius, 0) || craterRadius <= 0 || craterRadius >= baseRadius {
			return clikit.Usagef("-crater-radius must be finite and in (0, base-radius), got %v", craterRadius)
		}
		if math.IsNaN(craterDepth) || math.IsInf(craterDepth, 0) || craterDepth < 0 || craterDepth >= height {
			return clikit.Usagef("-crater-depth must be finite and in [0, height), got %v", craterDepth)
		}
		if lavaFlows < 0 || lavaFlows > 16 {
			return clikit.Usagef("-lava-flows must be in [0, 16], got %d", lavaFlows)
		}
		if rings < 6 || rings > 128 {
			return clikit.Usagef("-rings must be in [6, 128], got %d", rings)
		}
		if segments < 12 || segments > 128 {
			return clikit.Usagef("-segments must be in [12, 128], got %d", segments)
		}
		if math.IsNaN(roughnessAmp) || math.IsInf(roughnessAmp, 0) || roughnessAmp < 0 {
			return clikit.Usagef("-roughness-amp must be finite and >= 0, got %v", roughnessAmp)
		}

		opts := authormeshweld.MeshVolcanoOptions{
			Preset:       preset,
			BaseRadius:   baseRadius,
			Height:       height,
			CraterRadius: craterRadius,
			CraterDepth:  craterDepth,
			LavaFlows:    lavaFlows,
			Rings:        rings,
			Segments:     segments,
			RoughnessAmp: roughnessAmp,
			Seed:         seed,
			RockColor:    rockColor,
			AshColor:     ashColor,
			LavaColor:    lavaColor,
			WaterColor:   waterColor,
		}

		rep, err := authormeshweld.WriteMeshVolcanoGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mvlcResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshvolcano"},
			MeshVolcanoReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, base=%.2f, height=%.2f, flows=%d, rings=%d, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.BaseRadius, rep.Height, rep.LavaFlows, rep.Rings, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
