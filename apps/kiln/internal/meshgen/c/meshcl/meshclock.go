package meshcl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdam"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshclockCommand = &clikit.Command{
	Name:    "meshclock",
	Summary: "Generate procedural grandfather, street, wall, mantel, and alarm clock GLBs with poseable 3D hands",
	Define:  mclkDefine,
}

type mclkResult struct {
	clikit.Result
	authormeshdam.MeshClockReport
}

func mclkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdam.DefaultMeshClockOptions()
	var (
		outPath   string
		style     string
		hour      float64
		minute    float64
		height    float64
		lit       bool
		caseColor string
		dialColor string
		handColor string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "clock `style`: grandfather, street, wall, mantel, or alarm; kiln gen mesh grandfatherclock is the full version of grandfather")
	fs.Float64Var(&hour, "hour", defaults.Hour, "clock hour hand `value` in 0..12")
	fs.Float64Var(&minute, "minute", defaults.Minute, "clock minute hand `value` in 0..60")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` in meters (0 uses style default: 2.15 grandfather, 3.2 street, 0.42 wall, 0.28 mantel, 0.16 alarm)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate dial face (defaults to true for street)")
	fs.StringVar(&caseColor, "case-color", defaults.CaseColor, "case material `color` in #RRGGBB hex (default depends on style)")
	fs.StringVar(&dialColor, "dial-color", defaults.DialColor, "dial face `color` in #RRGGBB hex")
	fs.StringVar(&handColor, "hand-color", defaults.HandColor, "hands and brass hardware `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh clock takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh clock needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "grandfather", "street", "wall", "mantel", "alarm":
		default:
			return clikit.Usagef("-style must be grandfather, street, wall, mantel, or alarm, got %q", style)
		}

		if math.IsNaN(hour) || math.IsInf(hour, 0) || hour < 0 || hour > 12 {
			return clikit.Usagef("-hour must be finite and in [0, 12], got %v", hour)
		}
		if math.IsNaN(minute) || math.IsInf(minute, 0) || minute < 0 || minute > 60 {
			return clikit.Usagef("-minute must be finite and in [0, 60], got %v", minute)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		litSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lit" {
				litSet = true
			}
		})

		opts := authormeshdam.MeshClockOptions{
			Style:     style,
			Hour:      hour,
			Minute:    minute,
			Height:    height,
			Lit:       lit,
			LitSet:    litSet,
			CaseColor: caseColor,
			DialColor: dialColor,
			HandColor: handColor,
		}
		rep, err := authormeshdam.WriteMeshClockGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mclkResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshclock"},
			MeshClockReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, time=%02.0f:%02.0f, height=%.2fm, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Hour, rep.Minute, rep.Height, rep.Lit,
				rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
