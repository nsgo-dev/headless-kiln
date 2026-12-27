package meshfl

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshglobe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshflagCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshflag",
	Summary: "Generate fluttering flags, hanging banners, pennants, tapestries, and guild standards, and heraldic, tribal and samurai war banners",
	Define:  mflgDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"heraldic", "heraldic"}, {"tribal", "tribal"}, {"samurai", "samurai"}},
	Command: mwbnCommand,
})

type mflgResult struct {
	clikit.Result
	authormeshglobe.MeshFlagReport
	NSGo *authormeshglobe.MeshFlagNSGoReport `json:"nsgo,omitempty"`
}

func mflgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshglobe.DefaultMeshFlagOptions()
	var (
		outPath    string
		style      string
		height     float64
		flagWidth  float64
		flagHeight float64
		waveAmp    float64
		windColors bool
		poleColor  string
		clothColor string
		engine     string
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "flag `style`: flagpole, banner, pennant, tapestry, or stand")
	fs.Float64Var(&height, "height", defaults.Height, "total pole or prop `height` in meters (> 0)")
	fs.Float64Var(&flagWidth, "flag-width", defaults.FlagWidth, "cloth `width` in meters (0 uses style default: 1.4 flagpole/pennant, 0.8 banner/tapestry/stand)")
	fs.Float64Var(&flagHeight, "flag-height", defaults.FlagHeight, "cloth `height` in meters (0 uses style default: 0.9 flagpole/pennant, 1.8 banner/tapestry/stand)")
	fs.Float64Var(&waveAmp, "wave", defaults.WaveAmp, "sinusoidal cloth ripple `amplitude` (0..1)")
	fs.BoolVar(&windColors, "wind-colors", defaults.WindColors, "write COLOR_0 cloth flutter weights (0 at pinned edge to 1 at free edge), which viewers multiply into the base color")
	fs.StringVar(&poleColor, "pole-color", defaults.PoleColor, "pole/hardware material `color` in #RRGGBB hex")
	fs.StringVar(&clothColor, "cloth-color", defaults.ClothColor, "cloth material `color` in #RRGGBB hex")
	fs.StringVar(&engine, "engine", "", "also write the flag for an `engine`: nsgo writes <name>.cloth.scene.yaml beside -o, an NSGo Game scene drawing the .glb and simulating its cloth mesh as a cloth3d cloth pinned along its hoist or rod edge by a _MAX_DISTANCE vertex attribute it adds to the .glb, fluttering in a gusty wind taken from -wave")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh flag takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh flag needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "flagpole", "banner", "pennant", "tapestry", "stand":
		default:
			return clikit.Usagef("-style must be flagpole, banner, pennant, tapestry, or stand, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if math.IsNaN(flagWidth) || math.IsInf(flagWidth, 0) || flagWidth < 0 {
			return clikit.Usagef("-flag-width must be finite and >= 0, got %v", flagWidth)
		}
		if math.IsNaN(flagHeight) || math.IsInf(flagHeight, 0) || flagHeight < 0 {
			return clikit.Usagef("-flag-height must be finite and >= 0, got %v", flagHeight)
		}
		if math.IsNaN(waveAmp) || math.IsInf(waveAmp, 0) || waveAmp < 0 || waveAmp > 1 {
			return clikit.Usagef("-wave must be in [0, 1], got %v", waveAmp)
		}
		if engine != "" && engine != "nsgo" {
			return clikit.Usagef("-engine must be nsgo, got %q", engine)
		}

		opts := authormeshglobe.MeshFlagOptions{
			Style:            style,
			Height:           height,
			FlagWidth:        flagWidth,
			FlagHeight:       flagHeight,
			WaveAmp:          waveAmp,
			WindColors:       windColors,
			PoleColor:        poleColor,
			ClothColor:       clothColor,
			ClothMaxDistance: engine == "nsgo",
		}

		rep, err := authormeshglobe.WriteMeshFlagGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflgResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshflag"},
			MeshFlagReport: rep,
		}
		if engine == "nsgo" {
			if doc.NSGo, err = authormeshglobe.WriteMeshFlagNSGo(outPath, opts); err != nil {
				return err
			}
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2f, flag=%.2fx%.2f, wave=%.2f, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.FlagWidth, rep.FlagHeight, rep.WaveAmp, rep.Submeshes, rep.Vertices, rep.Triangles)
			if n := doc.NSGo; n != nil {
				fmt.Fprintf(a.Stdout, "nsgo: %s (cloth3d mesh %s, %d vertices pinned along %s, mass %g kg, wind %g,%g,%g m/s, turbulence %g m/s, damping %g/s)\n", n.Scene, n.Mesh, n.PinnedVertices, n.Pin, n.Mass, n.Wind[0], n.Wind[1], n.Wind[2], n.Turbulence, n.Damping)
				for _, note := range n.Notes {
					fmt.Fprintf(a.Stdout, "  %s %s: %s\n", note.Handling, note.Value, note.Detail)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
