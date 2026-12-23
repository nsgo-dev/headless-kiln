package meshsu

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshsubmarineCommand = &clikit.Command{
	Name:    "meshsubmarine",
	Summary: "Generate procedural research, naval, nautilus, bathyscaphe, and sci-fi submarine GLBs",
	Define:  msubDefine,
}

type msubResult struct {
	clikit.Result
	authormeshtelevision.MeshSubmarineReport
}

func msubDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshSubmarineOptions()
	var (
		outPath    string
		style      string
		length     float64
		lit        bool
		hullColor  string
		trimColor  string
		glassColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "submarine `style`: research, naval, nautilus, bathyscaphe, or scifi")
	fs.Float64Var(&length, "length", defaults.Length, "overall hull `length` in meters (0 uses style default: 5.5 for research/scifi, 18 for naval/nautilus, 4 for bathyscaphe)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate front floodlights and viewport glow")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "hull material `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "trim and hardware `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "viewport glass `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh submarine takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh submarine needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "research", "naval", "nautilus", "bathyscaphe", "scifi":
		default:
			return clikit.Usagef("-style must be research, naval, nautilus, bathyscaphe, or scifi, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}

		opts := authormeshtelevision.MeshSubmarineOptions{
			Style:      style,
			Length:     length,
			Lit:        lit,
			HullColor:  hullColor,
			TrimColor:  trimColor,
			GlassColor: glassColor,
		}

		rep, err := authormeshtelevision.WriteMeshSubmarineGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := msubResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshsubmarine"},
			MeshSubmarineReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%g, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
