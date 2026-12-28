package meshge

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgeneratorCommand = &clikit.Command{
	Name:    "meshgenerator",
	Summary: "Generate a procedural diesel, portable, transformer, steam dynamo, or sci-fi fusion power generator GLB, or a skid-diesel, outrigger-fusion or roll-cage generator pod",
	Define:  mgnrDefine,
}

type mgnrResult struct {
	clikit.Result
	authormeshglobe.MeshGeneratorReport
}

func mgnrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGeneratorOptions()
	var (
		outPath    string
		style      string
		scale      float64
		lit        bool
		bodyColor  string
		frameColor string
		glowColor  string
		asJSON     bool
		pod        mgnpdFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "generator style: diesel, portable, transformer, steam, or fusion, or skid-diesel, outrigger-fusion or roll-cage for the skid-mounted military diesel, armored fusion pod on hydraulic outriggers and roll-cage construction generator pods, which take -material, -width, -depth, -height and -seed and default to 1.6 x 0.95 x 1.25 m; kiln gen mesh powercore is the full version of fusion")
	fs.Float64Var(&scale, "scale", defaults.Scale, "overall uniform scale multiplier in [0.5, 2.0]")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate status LEDs, floodlights, firebox, or fusion energy core")
	fs.StringVar(&bodyColor, "body-color", "", "optional sRGB `#RRGGBB` override for the painted housing/engine/armor material")
	fs.StringVar(&frameColor, "frame-color", "", "optional sRGB `#RRGGBB` override for the structural frame/skid/muffler material")
	fs.StringVar(&glowColor, "glow-color", "", "optional sRGB `#RRGGBB` override for the emissive indicator/worklight/core material")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	pod.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh generator takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh generator needs -o <output.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		podStyle := strings.ToLower(strings.TrimSpace(style))
		if _, ok := mgnpdStyles[podStyle]; ok {
			return mgnpdRun(a, set, mgnpdArgs{style: podStyle, lit: lit, out: outPath, asJSON: asJSON, flags: pod})
		}
		for _, name := range mgnpdOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style skid-diesel, outrigger-fusion or roll-cage only", name)
			}
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0.5 || scale > 2.0 {
			return clikit.Usagef("-scale must be finite and in [0.5, 2.0], got %v", scale)
		}

		if podStyle != "" {
			if err := clikit.CheckValue("style", podStyle, slices.Concat(authormeshglobe.MeshGeneratorStyleNames(), []string{"skid-diesel", "outrigger-fusion", "roll-cage"})...); err != nil {
				return err
			}
		}

		opts := authormeshglobe.MeshGeneratorOptions{
			Style:      authormeshglobe.MeshGeneratorStyle(strings.ToLower(strings.TrimSpace(style))),
			Scale:      scale,
			Lit:        lit,
			BodyColor:  strings.TrimSpace(bodyColor),
			FrameColor: strings.TrimSpace(frameColor),
			GlowColor:  strings.TrimSpace(glowColor),
		}

		rep, err := authormeshglobe.WriteMeshGeneratorGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgnrResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshgenerator"},
			MeshGeneratorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, scale=%.3g, lit=%v, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Scale, rep.Lit,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
