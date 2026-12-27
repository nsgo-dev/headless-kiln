package meshch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchairCommand = &clikit.Command{
	Name:    "meshchair",
	Summary: "Generate procedural tavern chairs, pub stools, royal thrones, armchairs, and sci-fi command seats",
	Define:  mchrDefine,
}

type mchrResult struct {
	clikit.Result
	authormeshchair.MeshChairReport
}

func mchrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchair.DefaultMeshChairOptions()
	var (
		outPath      string
		style        string
		width        float64
		depth        float64
		seatHeight   float64
		backHeight   float64
		armrests     bool
		cushion      bool
		frameColor   string
		cushionColor string
		accentColor  string
		seed         int64
		asJSON       bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "chair `style`: tavern, stool, throne, armchair, or scifi; kiln gen mesh throne is the full version of throne and kiln gen mesh commandchair of scifi; kiln gen mesh armchair is the full version of armchair")
	fs.Float64Var(&width, "width", defaults.Width, "seat footprint `width` in meters (0.15..4)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "seat footprint `depth` in meters (0.15..4)")
	fs.Float64Var(&seatHeight, "seat-height", defaults.SeatHeight, "seat `height` above floor in meters (0.15..4)")
	fs.Float64Var(&backHeight, "back-height", defaults.BackHeight, "total chair `height` including backrest in meters (0.15..4)")
	fs.BoolVar(&armrests, "armrests", false, "include armrests (default: false for tavern/stool, true for throne/armchair/scifi)")
	fs.BoolVar(&cushion, "cushion", false, "include upholstered cushion submesh (default: false for tavern/stool, true for throne/armchair/scifi)")
	fs.StringVar(&frameColor, "frame-color", "", "primary frame `color` in #RRGGBB hex (default: style preset)")
	fs.StringVar(&cushionColor, "cushion-color", "", "upholstery cushion `color` in #RRGGBB hex (default: style preset)")
	fs.StringVar(&accentColor, "accent-color", "", "trim/metal/emissive accent `color` in #RRGGBB hex (default: style preset)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle variations")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chair takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chair needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "tavern", "stool", "throne", "armchair", "scifi":
		default:
			return clikit.Usagef("-style must be tavern, stool, throne, armchair, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.15 || width > 4.0 {
			return clikit.Usagef("-width must be in [0.15, 4], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.15 || depth > 4.0 {
			return clikit.Usagef("-depth must be in [0.15, 4], got %v", depth)
		}
		if math.IsNaN(seatHeight) || math.IsInf(seatHeight, 0) || seatHeight < 0.15 || seatHeight > 4.0 {
			return clikit.Usagef("-seat-height must be in [0.15, 4], got %v", seatHeight)
		}
		if math.IsNaN(backHeight) || math.IsInf(backHeight, 0) || backHeight < 0.15 || backHeight > 4.0 {
			return clikit.Usagef("-back-height must be in [0.15, 4], got %v", backHeight)
		}
		if style != "stool" && backHeight <= seatHeight+0.05 {
			return clikit.Usagef("-back-height (%g) must exceed -seat-height (%g) by at least 0.05m for style %q", backHeight, seatHeight, style)
		}

		var setArmrests, setCushion bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "armrests":
				setArmrests = true
			case "cushion":
				setCushion = true
			}
		})

		opts := authormeshchair.MeshChairOptions{
			Style:        style,
			Width:        width,
			Depth:        depth,
			SeatHeight:   seatHeight,
			BackHeight:   backHeight,
			FrameColor:   frameColor,
			CushionColor: cushionColor,
			AccentColor:  accentColor,
			Seed:         seed,
		}
		if setArmrests {
			v := armrests
			opts.Armrests = &v
		}
		if setCushion {
			v := cushion
			opts.Cushion = &v
		}

		rep, err := authormeshchair.WriteMeshChairGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchrResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshchair"},
			MeshChairReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, size=%.2fx%.2f, seatH=%.2f, backH=%.2f, armrests=%t, cushion=%t, verts=%d, tris=%d, mats=%s)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.SeatHeight, rep.BackHeight,
				rep.Armrests, rep.Cushion, rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
