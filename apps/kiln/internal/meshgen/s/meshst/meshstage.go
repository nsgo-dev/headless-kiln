package meshst

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshstageCommand = &clikit.Command{
	Name:    "meshstage",
	Summary: "Generate procedural concert stage, boxing ring, medieval dais, theater podium, and DJ booth GLBs",
	Define:  mstgDefine,
}

type mstgResult struct {
	clikit.Result
	authormeshtelevision.MeshStageReport
}

func mstgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshtelevision.DefaultMeshStageOptions()
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		lit        bool
		deckColor  string
		trussColor string
		glowColor  string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "stage `style`: concert, ring, medieval, podium, or dj; kiln gen mesh boxing is the full version of ring, kiln gen mesh podium of podium and kiln gen mesh djbooth of dj; kiln gen mesh dais makes throne, ritual and sci-fi command daises")
	fs.Float64Var(&width, "width", defaults.Width, "stage footprint `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "stage footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", defaults.Height, "truss or canopy `height` in meters (0 uses style default)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate stage spotlights, neon arches, and LED strips")
	fs.StringVar(&deckColor, "deck-color", defaults.DeckColor, "stage deck/mat `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trussColor, "truss-color", defaults.TrussColor, "truss/frame/post `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", defaults.GlowColor, "emissive spotlight/neon/accent `color` in #RRGGBB hex (empty uses style default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh stage takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh stage needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "concert", "ring", "medieval", "podium", "dj":
		default:
			return clikit.Usagef("-style must be concert, ring, medieval, podium, or dj, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := authormeshtelevision.MeshStageOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Lit:        lit,
			DeckColor:  deckColor,
			TrussColor: trussColor,
			GlowColor:  glowColor,
		}

		rep, err := authormeshtelevision.WriteMeshStageGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mstgResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshstage"},
			MeshStageReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, lit=%t, mats=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Lit, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
