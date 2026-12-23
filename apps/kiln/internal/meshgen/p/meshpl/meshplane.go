package meshpl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshplaneCommand = &clikit.Command{
	Name:    "meshplane",
	Summary: "Generate a procedural WWI biplane, WWII prop fighter, supersonic jet, bush seaplane, or commercial airliner GLB",
	Define:  mplnDefine,
}

type mplnResult struct {
	clikit.Result
	authormeshpotion.MeshPlaneReport
}

func mplnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshpotion.DefaultMeshPlaneOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "aircraft style: biplane, fighter, jet, seaplane, or airliner; kiln gen mesh biplane and kiln gen mesh hydroplane are the full versions of biplane and seaplane")
	fs.Float64Var(&wingspan, "wingspan", defaults.Wingspan, "wing tip-to-tip span in `metres` (0 uses style default: 9.5m biplane/fighter, 12.5m jet/seaplane, 24m airliner)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate wingtip navigation lights and jet afterburner exhaust glow")
	fs.StringVar(&hullColor, "hull-color", "", "optional sRGB `#RRGGBB` override for fuselage and wing paint")
	fs.StringVar(&trimColor, "trim-color", "", "optional sRGB `#RRGGBB` override for stripes, struts, and trim accents")
	fs.StringVar(&glassColor, "glass-color", "", "optional sRGB `#RRGGBB` override for cockpit canopy and windows")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh plane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh plane needs -o <output.glb>")
		}
		if math.IsNaN(wingspan) || math.IsInf(wingspan, 0) || wingspan < 0 {
			return clikit.Usagef("-wingspan must be finite and >= 0, got %v", wingspan)
		}

		opts := authormeshpotion.MeshPlaneOptions{
			Style:      strings.ToLower(strings.TrimSpace(style)),
			Wingspan:   wingspan,
			Lit:        lit,
			HullColor:  strings.TrimSpace(hullColor),
			TrimColor:  strings.TrimSpace(trimColor),
			GlassColor: strings.TrimSpace(glassColor),
		}

		rep, err := authormeshpotion.WriteMeshPlaneGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshplane"},
			MeshPlaneReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, wingspan=%.4gm, lit=%t, %d verts, %d tris, mats=%s)\n",
				rep.Output, rep.Style, rep.Wingspan, rep.Lit,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
