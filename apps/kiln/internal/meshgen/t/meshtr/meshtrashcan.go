package meshtr

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshtrashcanCommand = &clikit.Command{
	Name:    "meshtrashcan",
	Summary: "Generate procedural urban trash can and dumpster prop GLBs (metal, dumpster, wheelie, park, office)",
	Define:  mtrsDefine,
}

type mtrsResult struct {
	clikit.Result
	authormeshuvcopy.MeshTrashcanReport
}

func mtrsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshuvcopy.DefaultMeshTrashcanOptions()
	var (
		outPath   string
		style     string
		height    float64
		openAngle float64
		lid       bool
		bodyColor string
		lidColor  string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "container `style`: metal, dumpster, wheelie, park, or office; kiln gen mesh dumpsterbin is the full version of dumpster")
	fs.Float64Var(&height, "height", defaults.Height, "optional overall `height` override in meters (0 uses style default)")
	fs.Float64Var(&openAngle, "open-angle", defaults.OpenAngle, "lid hinge opening `angle` in degrees (0..120)")
	fs.BoolVar(&lid, "lid", defaults.Lid, "include lid on metal, dumpster, and wheelie styles")
	fs.StringVar(&bodyColor, "body-color", "", "optional body `color` override in #RRGGBB hex")
	fs.StringVar(&lidColor, "lid-color", "", "optional lid or accent `color` override in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh trashcan takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh trashcan needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "metal", "dumpster", "wheelie", "park", "office":
		default:
			return clikit.Usagef("-style must be metal, dumpster, wheelie, park, or office, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > 120 {
			return clikit.Usagef("-open-angle must be finite and in [0, 120], got %v", openAngle)
		}

		opts := authormeshuvcopy.MeshTrashcanOptions{
			Style:     style,
			Height:    height,
			OpenAngle: openAngle,
			Lid:       lid,
			BodyColor: bodyColor,
			LidColor:  lidColor,
			Seed:      seed,
		}

		rep, err := authormeshuvcopy.WriteMeshTrashcanGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrsResult{
			Result:             clikit.Result{Version: clikit.JSONVersion, Command: "meshtrashcan"},
			MeshTrashcanReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, open=%.0fdeg, lid=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.OpenAngle, rep.Lid, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
