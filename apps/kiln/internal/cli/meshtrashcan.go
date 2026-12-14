package cli

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
)

var meshtrashcanCommand = &command{
	name:    "meshtrashcan",
	summary: "Generate procedural urban trash can and dumpster prop GLBs (metal, dumpster, wheelie, park, office)",
	define:  mtrsDefine,
}

type mtrsResult struct {
	result
	author.MeshTrashcanReport
}

func mtrsDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	defaults := author.DefaultMeshTrashcanOptions()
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
	fs.StringVar(&style, "style", defaults.Style, "container `style`: metal, dumpster, wheelie, park, or office")
	fs.Float64Var(&height, "height", defaults.Height, "optional overall `height` override in meters (0 uses style default)")
	fs.Float64Var(&openAngle, "open-angle", defaults.OpenAngle, "lid hinge opening `angle` in degrees (0..120)")
	fs.BoolVar(&lid, "lid", defaults.Lid, "include lid on metal, dumpster, and wheelie styles")
	fs.StringVar(&bodyColor, "body-color", "", "optional body `color` override in #RRGGBB hex")
	fs.StringVar(&lidColor, "lid-color", "", "optional lid or accent `color` override in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for subtle prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("meshtrashcan takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return usagef("meshtrashcan needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "metal", "dumpster", "wheelie", "park", "office":
		default:
			return usagef("-style must be metal, dumpster, wheelie, park, or office, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > 120 {
			return usagef("-open-angle must be finite and in [0, 120], got %v", openAngle)
		}

		opts := author.MeshTrashcanOptions{
			Style:     style,
			Height:    height,
			OpenAngle: openAngle,
			Lid:       lid,
			BodyColor: bodyColor,
			LidColor:  lidColor,
			Seed:      seed,
		}

		rep, err := author.WriteMeshTrashcanGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mtrsResult{
			result:             result{Version: jsonVersion, Command: "meshtrashcan"},
			MeshTrashcanReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (style=%s, height=%.2fm, open=%.0fdeg, lid=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.OpenAngle, rep.Lid, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
