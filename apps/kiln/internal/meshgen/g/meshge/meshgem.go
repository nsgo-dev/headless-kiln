package meshge

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgemCommand = &clikit.Command{
	Name:    "meshgem",
	Summary: "Generate procedural gemstone and RPG crystal pickup GLBs (brilliant, emerald, rupee, bipyramid, cabochon)",
	Define:  mgemDefine,
}

type mgemResult struct {
	clikit.Result
	authormeshglobe.MeshGemReport
}

func mgemDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGemOptions()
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
			return clikit.Usagef("gen mesh gem takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gem needs -o <output.glb>")
		}

		cut = strings.ToLower(strings.TrimSpace(cut))
		switch cut {
		case "brilliant", "emerald", "rupee", "bipyramid", "cabochon":
		default:
			return clikit.Usagef("-cut must be brilliant, emerald, rupee, bipyramid, or cabochon, got %q", cut)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if facets < 6 || facets > 32 {
			return clikit.Usagef("-facets must be in [6, 32], got %d", facets)
		}

		opts := authormeshglobe.MeshGemOptions{
			Cut:        cut,
			Radius:     radius,
			Facets:     facets,
			Glow:       glow,
			Setting:    setting,
			GemColor:   gemColor,
			MetalColor: metalColor,
		}

		rep, err := authormeshglobe.WriteMeshGemGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgemResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshgem"},
			MeshGemReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (cut=%s, r=%.3fm, facets=%d, glow=%t, setting=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Cut, rep.Radius, rep.Facets, rep.Glow, rep.Setting, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
