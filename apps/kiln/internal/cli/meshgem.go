package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshgemCommand = &command{
	name:    "meshgem",
	summary: "Generate procedural gemstone and RPG crystal pickup GLBs (brilliant, emerald, rupee, bipyramid, cabochon)",
	define:  mgemDefine,
}

type mgemResult struct {
	result
	author.MeshGemReport
}

func mgemDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshGemOptions()
	var (
		outPath    string
		cut        string
		radius     float64
		facets     int
		glow       bool
		setting    bool
		gemColor   string
		metalColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&cut, "cut", defaults.Cut, "gemstone `cut`: brilliant, emerald, rupee, bipyramid, or cabochon")
	fs.Float64Var(&radius, "radius", defaults.Radius, "gemstone outer `radius` in meters (> 0)")
	fs.IntVar(&facets, "facets", defaults.Facets, "radial `facets` count for brilliant, bipyramid, or cabochon (6..32)")
	fs.BoolVar(&glow, "glow", defaults.Glow, "add subtle emissive inner glow for RPG pickup visibility")
	fs.BoolVar(&setting, "setting", defaults.Setting, "add a metallic bezel and claw-prong setting around the girdle")
	fs.StringVar(&gemColor, "gem-color", "", "optional gemstone `color` override in #RRGGBB hex")
	fs.StringVar(&metalColor, "metal-color", "", "optional metallic setting `color` override in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshgem takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshgem needs -o <output.glb>")
		}

		cut = strings.ToLower(strings.TrimSpace(cut))
		switch cut {
		case "brilliant", "emerald", "rupee", "bipyramid", "cabochon":
		default:
			return usagef("-cut must be brilliant, emerald, rupee, bipyramid, or cabochon, got %q", cut)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return usagef("-radius must be finite and > 0, got %v", radius)
		}
		if facets < 6 || facets > 32 {
			return usagef("-facets must be in [6, 32], got %d", facets)
		}

		opts := author.MeshGemOptions{
			Cut:        cut,
			Radius:     radius,
			Facets:     facets,
			Glow:       glow,
			Setting:    setting,
			GemColor:   gemColor,
			MetalColor: metalColor,
		}

		rep, err := author.WriteMeshGemGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgemResult{
			result:        result{Version: jsonVersion, Command: "meshgem"},
			MeshGemReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (cut=%s, r=%.3fm, facets=%d, glow=%t, setting=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Cut, rep.Radius, rep.Facets, rep.Glow, rep.Setting, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
