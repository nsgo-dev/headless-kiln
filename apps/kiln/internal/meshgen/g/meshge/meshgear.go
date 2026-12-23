package meshge

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshgearCommand = &clikit.Command{
	Name:    "meshgear",
	Summary: "Generate procedural spur, spoked, helical, bevel, and sprocket mechanical gear GLBs",
	Define:  mgerDefine,
}

type mgerResult struct {
	clikit.Result
	authormeshglobe.MeshGearReport
}

func mgerDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshGearOptions()
	var (
		outPath   string
		style     string
		teeth     int
		radius    float64
		thickness float64
		bore      float64
		spokes    int
		skew      float64
		gearColor string
		hubColor  string
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "gear `style`: spur, spoked, helical, bevel, or sprocket")
	fs.IntVar(&teeth, "teeth", defaults.Teeth, "number of gear `teeth` (6..64)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "pitch `radius` in meters (> 0)")
	fs.Float64Var(&thickness, "thickness", defaults.Thickness, "face width `thickness` in meters (> 0)")
	fs.Float64Var(&bore, "bore", defaults.Bore, "central axle bore `ratio` of pitch radius (0.05..0.5)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "number of radial `spokes` for spoked and sprocket styles (3..8)")
	fs.Float64Var(&skew, "skew", defaults.Skew, "helical tooth twist `angle` in degrees for helical style (-45..45)")
	fs.StringVar(&gearColor, "gear-color", defaults.GearColor, "gear body PBR base `color` in #RRGGBB hex")
	fs.StringVar(&hubColor, "hub-color", defaults.HubColor, "axle hub PBR base `color` in #RRGGBB hex")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh gear takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh gear needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "spur", "spoked", "helical", "bevel", "sprocket":
		default:
			return clikit.Usagef("-style must be spur, spoked, helical, bevel, or sprocket, got %q", style)
		}

		if teeth < 6 || teeth > 64 {
			return clikit.Usagef("-teeth must be in [6, 64], got %d", teeth)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be finite and > 0, got %v", radius)
		}
		if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness <= 0 {
			return clikit.Usagef("-thickness must be finite and > 0, got %v", thickness)
		}
		if math.IsNaN(bore) || math.IsInf(bore, 0) || bore < 0.05 || bore > 0.5 {
			return clikit.Usagef("-bore must be in [0.05, 0.5], got %v", bore)
		}
		if spokes < 3 || spokes > 8 {
			return clikit.Usagef("-spokes must be in [3, 8], got %d", spokes)
		}
		if math.IsNaN(skew) || math.IsInf(skew, 0) || skew < -45 || skew > 45 {
			return clikit.Usagef("-skew must be in [-45, 45], got %v", skew)
		}

		opts := authormeshglobe.MeshGearOptions{
			Style:     style,
			Teeth:     teeth,
			Radius:    radius,
			Thickness: thickness,
			Bore:      bore,
			Spokes:    spokes,
			Skew:      skew,
			GearColor: gearColor,
			HubColor:  hubColor,
		}

		rep, err := authormeshglobe.WriteMeshGearGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgerResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshgear"},
			MeshGearReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, teeth=%d, radius=%.3g, thickness=%.3g, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Teeth, rep.Radius, rep.Thickness, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
