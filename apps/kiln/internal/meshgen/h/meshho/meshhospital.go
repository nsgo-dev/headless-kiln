package meshho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhospitalCommand = &clikit.Command{
	Name:    "meshhospital",
	Summary: "Generate procedural hospital and medical facility civic building GLBs (modern, historic, field, asylum, scifi)",
	Define:  mhspDefine,
}

type mhspResult struct {
	clikit.Result
	authormeshhydrant.MeshHospitalReport
}

func mhspDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHospitalOptions()
	var (
		outPath    string
		preset     string
		width      float64
		depth      float64
		height     float64
		stories    int
		helipad    bool
		canopy     bool
		segments   int
		seed       int64
		wallColor  string
		glassColor string
		crossColor string
		roofColor  string
		lightColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "hospital `preset`: modern, historic, field, asylum, or scifi")
	fs.Float64Var(&width, "width", defaults.Width, "building `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "building `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "main building `height` in meters (> 0)")
	fs.IntVar(&stories, "stories", defaults.Stories, "number of building `stories` (1..12)")
	fs.BoolVar(&helipad, "helipad", defaults.Helipad, "include rooftop helipad or med-drone landing pad")
	fs.BoolVar(&canopy, "canopy", defaults.Canopy, "include ER ambulance canopy, entrance portico, or triage awning")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial and curve `segments` (8..48)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for roof and facade variation")
	fs.StringVar(&wallColor, "wall-color", defaults.WallColor, "wall facade `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "window and atrium glass `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&crossColor, "cross-color", defaults.CrossColor, "medical cross emblem `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&roofColor, "roof-color", defaults.RoofColor, "roof, trim, and HVAC steel `color` in #RRGGBB hex (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", defaults.LightColor, "emissive canopy light and beacon `color` in #RRGGBB hex (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hospital takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hospital needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "modern", "historic", "field", "asylum", "scifi":
		default:
			return clikit.Usagef("-preset must be modern, historic, field, asylum, or scifi, got %q", preset)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if stories < 1 || stories > 12 {
			return clikit.Usagef("-stories must be in [1, 12], got %d", stories)
		}
		if segments < 8 || segments > 48 {
			return clikit.Usagef("-segments must be in [8, 48], got %d", segments)
		}

		opts := authormeshhydrant.MeshHospitalOptions{
			Preset:     preset,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Stories:    stories,
			Helipad:    helipad,
			Canopy:     canopy,
			Segments:   segments,
			Seed:       seed,
			WallColor:  wallColor,
			GlassColor: glassColor,
			CrossColor: crossColor,
			RoofColor:  roofColor,
			LightColor: lightColor,
		}

		rep, err := authormeshhydrant.WriteMeshHospitalGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhspResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshhospital"},
			MeshHospitalReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, size=%.1fx%.1fx%.1f, stories=%d, helipad=%t, canopy=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Stories, rep.Helipad, rep.Canopy, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
