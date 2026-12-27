package meshbe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbellCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbell",
	Summary: "Generate procedural acoustic bell, belfry, bonsho, ship, handbell, and desk call bell GLBs, and bells on a stand: a bonsho pavilion, a timber belfry and a ship bell stanchion",
	Define:  mbelDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"bonsho-pavilion", "bonsho"}, {"belfry", "belfry"}, {"ship-stand", "nautical"}},
	Command: mblstCommand,
})

type mbelResult struct {
	clikit.Result
	authorseamrepair.MeshBellReport
}

func mbelDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBellOptions()
	var (
		outPath   string
		style     string
		radius    float64
		swing     float64
		frame     bool
		bellColor string
		woodColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "bell prop `style`: church, temple, ship, handbell, or desk")
	fs.Float64Var(&radius, "radius", defaults.Radius, "bell mouth outer `radius` in meters (0 uses style default: 0.45 church/temple, 0.16 ship, 0.06 handbell/desk)")
	fs.Float64Var(&swing, "swing", defaults.Swing, "bell swing tilt `angle` in degrees (-45 to 45)")
	fs.BoolVar(&frame, "frame", defaults.Frame, "include timber belfry/pavilion support frame for church and temple styles")
	fs.StringVar(&bellColor, "bell-color", defaults.BellColor, "bell bronze/brass base `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&woodColor, "wood-color", defaults.WoodColor, "timber yoke, frame, and handle base `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bell needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "church", "temple", "ship", "handbell", "desk":
		default:
			return clikit.Usagef("-style must be church, temple, ship, handbell, or desk, got %q", style)
		}

		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clikit.Usagef("-radius must be finite and >= 0, got %v", radius)
		}
		if math.IsNaN(swing) || math.IsInf(swing, 0) || swing < -45 || swing > 45 {
			return clikit.Usagef("-swing must be between -45 and 45 degrees, got %v", swing)
		}

		opts := authorseamrepair.MeshBellOptions{
			Style:     style,
			Radius:    radius,
			Swing:     swing,
			Frame:     frame,
			BellColor: bellColor,
			WoodColor: woodColor,
		}
		rep, err := authorseamrepair.WriteMeshBellGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbelResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshbell"},
			MeshBellReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, radius=%.2fm, swing=%.1fdeg, frame=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Radius, rep.Swing, rep.Frame,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
