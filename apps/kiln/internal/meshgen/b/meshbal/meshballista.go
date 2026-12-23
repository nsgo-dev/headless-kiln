package meshbal

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshballistaCommand = &clikit.Command{
	Name:    "meshballista",
	Summary: "Generate a procedural medieval siege ballista, Roman scorpion, rampart turret, harpoon launcher, or elven repeating ballista GLB",
	Define:  mblsDefine,
}

type mblsResult struct {
	clikit.Result
	authorcrowd.MeshBallistaReport
}

func mblsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshBallistaOptions()
	var (
		outPath    string
		style      string
		length     float64
		span       float64
		elevation  float64
		loaded     bool
		woodColor  string
		metalColor string
		ropeColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "ballista `style`: siege, scorpion, rampart, harpoon, or elven")
	fs.Float64Var(&length, "length", defaults.Length, "firing rail `length` in metres (in [0.4, 20])")
	fs.Float64Var(&span, "span", defaults.Span, "bow-arm tip-to-tip `wingspan` in metres (in [0.4, 20])")
	fs.Float64Var(&elevation, "elevation", defaults.Elevation, "aim pitch `angle` in degrees (in [-15, 45])")
	fs.BoolVar(&loaded, "loaded", defaults.Loaded, "draw the bowstring back and place a bolt or harpoon on the rail")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "sRGB `#RRGGBB` colour for timber frame components")
	fs.StringVar(&metalColor, "metal-color", defaults.MetalColor, "sRGB `#RRGGBB` colour for iron/brass fittings and bolt heads")
	fs.StringVar(&ropeColor, "rope-color", defaults.RopeColor, "sRGB `#RRGGBB` colour for torsion skeins, bowstring, and rope coils")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh ballista takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh ballista needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0.4 || length > 20.0 {
			return clikit.Usagef("-length must be finite in [0.4, 20], got %v", length)
		}
		if math.IsNaN(span) || math.IsInf(span, 0) || span < 0.4 || span > 20.0 {
			return clikit.Usagef("-span must be finite in [0.4, 20], got %v", span)
		}
		if math.IsNaN(elevation) || math.IsInf(elevation, 0) || elevation < -15.0 || elevation > 45.0 {
			return clikit.Usagef("-elevation must be finite in [-15, 45], got %v", elevation)
		}

		opts := authorcrowd.MeshBallistaOptions{
			Style:      strings.TrimSpace(style),
			Length:     length,
			Span:       span,
			Elevation:  elevation,
			Loaded:     loaded,
			WoodColor:  woodColor,
			MetalColor: metalColor,
			RopeColor:  ropeColor,
			Seed:       seed,
		}

		rep, err := authorcrowd.WriteMeshBallistaGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mblsResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshballista"},
			MeshBallistaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.4gm, span=%.4gm, elev=%.4gdeg, loaded=%v, %d mats, %d verts, %d tris, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Length, rep.Span, rep.Elevation, rep.Loaded,
				rep.Materials, rep.Vertices, rep.Triangles, rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
