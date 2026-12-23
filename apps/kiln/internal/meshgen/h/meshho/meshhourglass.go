package meshho

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshhydrant"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhourglassCommand = &clikit.Command{
	Name:    "meshhourglass",
	Summary: "Generate grounded hourglass and sand-clock prop GLBs with translucent glass and progress-posed sand",
	Define:  mhrgDefine,
}

type mhrgResult struct {
	clikit.Result
	authormeshhydrant.MeshHourglassReport
}

func mhrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshhydrant.DefaultMeshHourglassOptions()
	var (
		outPath    string
		style      string
		height     float64
		progress   float64
		pillars    int
		glow       bool
		frameColor string
		sandColor  string
		glassColor string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "hourglass `style`: brass, wood, gothic, giant, or modern")
	fs.Float64Var(&height, "height", defaults.Height, "overall hourglass `height` in meters (0 uses style default: 2.2 giant, 0.28 others)")
	fs.Float64Var(&progress, "progress", defaults.Progress, "sand elapsed `fraction` from 0 (upper bulb full) to 1 (lower bulb full)")
	fs.IntVar(&pillars, "pillars", defaults.Pillars, "number of vertical frame `pillars` (3 to 6)")
	fs.BoolVar(&glow, "glow", defaults.Glow, "illuminate sand with emissive arcane glow (defaults to true for gothic)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "frame material base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&sandColor, "sand-color", defaults.SandColor, "sand material base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&glassColor, "glass-color", defaults.GlassColor, "glass tint `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh hourglass takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh hourglass needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "brass", "wood", "gothic", "giant", "modern":
		default:
			return clikit.Usagef("-style must be brass, wood, gothic, giant, or modern, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(progress) || math.IsInf(progress, 0) || progress < 0 || progress > 1 {
			return clikit.Usagef("-progress must be between 0 and 1, got %v", progress)
		}
		if pillars < 3 || pillars > 6 {
			return clikit.Usagef("-pillars must be between 3 and 6, got %d", pillars)
		}

		glowSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "glow" {
				glowSet = true
			}
		})

		opts := authormeshhydrant.MeshHourglassOptions{
			Style:      style,
			Height:     height,
			Progress:   progress,
			Pillars:    pillars,
			Glow:       glow,
			GlowSet:    glowSet,
			FrameColor: frameColor,
			SandColor:  sandColor,
			GlassColor: glassColor,
		}
		rep, err := authormeshhydrant.WriteMeshHourglassGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mhrgResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshhourglass"},
			MeshHourglassReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, progress=%.2f, pillars=%d, glow=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Progress, rep.Pillars, rep.Glow,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
