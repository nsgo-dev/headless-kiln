package meshax

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshaxeCommand = &clikit.Command{
	Name:    "meshaxe",
	Summary: "Generate a grip-centered procedural 3D axe, greataxe, hatchet, halberd, or sci-fi plasma axe GLB",
	Define:  maxeDefine,
}

type maxeResult struct {
	clikit.Result
	authorcrowd.MeshAxeReport
}

func maxeDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshAxeOptions()
	var (
		outPath    string
		style      string
		length     float64
		headSize   float64
		bladeColor string
		haftColor  string
		gripColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "axe `style`: battleaxe, greataxe, hatchet, halberd, or scifi; kiln gen mesh halberd is the full version of halberd")
	fs.Float64Var(&length, "length", defaults.Length, "total weapon `length` in metres (0 = style default: 0.95m battleaxe/scifi, 1.55m greataxe, 2.10m halberd, 0.45m hatchet)")
	fs.Float64Var(&headSize, "head-size", defaults.HeadSize, "blade head `scale` multiplier in [0.5, 2.0]")
	fs.StringVar(&bladeColor, "blade-color", "", "optional `#RRGGBB` blade steel or sci-fi emissive energy colour")
	fs.StringVar(&haftColor, "haft-color", "", "optional `#RRGGBB` shaft/haft colour")
	fs.StringVar(&gripColor, "grip-color", "", "optional `#RRGGBB` leather/tactical grip colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh axe takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh axe needs -o <output.glb>")
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if length > 0 && (length < 0.2 || length > 4.0) {
			return clikit.Usagef("-length must be in [0.2, 4.0] or 0 for style default, got %v", length)
		}
		if math.IsNaN(headSize) || math.IsInf(headSize, 0) || headSize < 0.5 || headSize > 2.0 {
			return clikit.Usagef("-head-size must be in [0.5, 2.0], got %v", headSize)
		}

		opts := authorcrowd.MeshAxeOptions{
			Style:      authorcrowd.MeshAxeStyle(strings.ToLower(strings.TrimSpace(style))),
			Length:     length,
			HeadSize:   headSize,
			BladeColor: bladeColor,
			HaftColor:  haftColor,
			GripColor:  gripColor,
			Seed:       seed,
		}

		rep, err := authorcrowd.WriteMeshAxeGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := maxeResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshaxe"},
			MeshAxeReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.3gm, head-size=%.2g, %d verts, %d tris, y=[%.3g..%.3g])\n",
				rep.Output, rep.Style, rep.Length, rep.HeadSize,
				rep.Vertices, rep.Triangles, rep.Bounds.Min[1], rep.Bounds.Max[1])
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
