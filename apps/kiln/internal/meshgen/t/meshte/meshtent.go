package meshte

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtentCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshtent",
	Summary: "Generate procedural camp tents, tournament pavilions, yurts, market stalls, and survival tarp shelters, and field tents: a military command tent, a field hospital and a war-camp pavilion",
	Define:  mtntDefine,
	OutExts: []string{".glb", ".json"},
}, clikit.Builder{
	Styles:  [][2]string{{"military", "military"}, {"medical", "medical"}, {"war-pavilion", "pavilion"}},
	Command: mfldtCommand,
})

type mtntResult struct {
	clikit.Result
	authormeshuvcopy.MeshTentReport
}

func mtntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTentOptions()
	var (
		style       string
		width       float64
		depth       float64
		height      float64
		sag         float64
		segments    int
		openFront   bool
		ropes       bool
		seed        int64
		fabricColor string
		woodColor   string
		stripeColor string
		outPath     string
		asJSON      bool
	)

	fs.StringVar(&style, "style", defaults.Style,
		fmt.Sprintf("shelter `style`: %s; kiln gen mesh yurt is the full version of yurt", strings.Join(authormeshuvcopy.MeshTentStyles(), ", ")))
	fs.Float64Var(&width, "width", defaults.Width, "footprint width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "footprint depth along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "peak height along +Y in `metres` (> 0)")
	fs.Float64Var(&sag, "sag", defaults.Sag, "catenary fabric sag between poles and ridges in `0..0.4`")
	fs.IntVar(&segments, "segments", defaults.Segments, "cloth panel tessellation `count` (2..64)")
	fs.BoolVar(&openFront, "open-front", defaults.OpenFront, "leave front entry opening or folded-back flaps")
	fs.BoolVar(&ropes, "ropes", defaults.Ropes, "generate angled guy-ropes and ground stakes")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic RNG `seed` for organic cloth ripple and stake variation")
	fs.StringVar(&fabricColor, "fabric-color", defaults.FabricColor, "canvas cloth `#RRGGBB` hex color")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "wooden poles and frame `#RRGGBB` hex color")
	fs.StringVar(&stripeColor, "stripe-color", defaults.StripeColor, "accent stripe and trim `#RRGGBB` hex color")
	fs.StringVar(&outPath, "o", "", "output .glb or .json scene `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh tent takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh tent needs -o <output.glb|output.json>")
		}
		ext := strings.ToLower(filepath.Ext(outPath))
		if ext != ".glb" && ext != ".json" {
			return clikit.Usagef("-o must end in .glb or .json, got %q", outPath)
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "aframe", "pavilion", "yurt", "stall", "tarp":
		default:
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(authormeshuvcopy.MeshTentStyles(), ", "), style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(sag) || math.IsInf(sag, 0) || sag < 0 || sag > 0.4 {
			return clikit.Usagef("-sag must be finite and in [0, 0.4], got %v", sag)
		}
		if segments < 2 || segments > 64 {
			return clikit.Usagef("-segments must be in [2, 64], got %d", segments)
		}

		opts := authormeshuvcopy.MeshTentOptions{
			Style:       styleNorm,
			Width:       width,
			Depth:       depth,
			Height:      height,
			Sag:         sag,
			Segments:    segments,
			OpenFront:   openFront,
			Ropes:       ropes,
			Seed:        seed,
			FabricColor: fabricColor,
			WoodColor:   woodColor,
			StripeColor: stripeColor,
		}

		rep, err := authormeshuvcopy.BuildMeshTentFile(outPath, opts)
		if err != nil {
			if strings.Contains(err.Error(), "color") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mtntResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshtent"},
			MeshTentReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %d verts, %d tris, %d materials, size=%.2fx%.2fx%.2fm)\n",
				rep.Output, rep.Style, rep.Vertices, rep.Triangles, len(rep.Materials),
				rep.Bounds.Size[0], rep.Bounds.Size[1], rep.Bounds.Size[2])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
