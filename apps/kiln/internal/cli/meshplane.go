package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshplaneCommand = &command{
	name:    "meshplane",
	summary: "Generate a procedural WWI biplane, WWII prop fighter, supersonic jet, bush seaplane, or commercial airliner GLB",
	define:  mplnDefine,
}

type mplnResult struct {
	result
	author.MeshPlaneReport
}

func mplnDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshPlaneOptions()
	var (
		outPath    string
		style      string
		wingspan   float64
		lit        bool
		hullColor  string
		trimColor  string
		glassColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "aircraft style: biplane, fighter, jet, seaplane, or airliner")
	fs.Float64Var(&wingspan, "wingspan", defaults.Wingspan, "wing tip-to-tip span in `metres` (0 uses style default: 9.5m biplane/fighter, 12.5m jet/seaplane, 24m airliner)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate wingtip navigation lights and jet afterburner exhaust glow")
	fs.StringVar(&hullColor, "hull-color", "", "optional sRGB `#RRGGBB` override for fuselage and wing paint")
	fs.StringVar(&trimColor, "trim-color", "", "optional sRGB `#RRGGBB` override for stripes, struts, and trim accents")
	fs.StringVar(&glassColor, "glass-color", "", "optional sRGB `#RRGGBB` override for cockpit canopy and windows")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshplane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshplane needs -o <output.glb>")
		}
		if math.IsNaN(wingspan) || math.IsInf(wingspan, 0) || wingspan < 0 {
			return usagef("-wingspan must be finite and >= 0, got %v", wingspan)
		}

		opts := author.MeshPlaneOptions{
			Style:      strings.ToLower(strings.TrimSpace(style)),
			Wingspan:   wingspan,
			Lit:        lit,
			HullColor:  strings.TrimSpace(hullColor),
			TrimColor:  strings.TrimSpace(trimColor),
			GlassColor: strings.TrimSpace(glassColor),
		}

		rep, err := author.WriteMeshPlaneGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplnResult{
			result:          result{Version: jsonVersion, Command: "meshplane"},
			MeshPlaneReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, wingspan=%.4gm, lit=%t, %d verts, %d tris, mats=%s)\n",
				rep.Output, rep.Style, rep.Wingspan, rep.Lit,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
