package meshcr

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshcraneCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshcrane",
	Summary: "Generate procedural structural cranes (tower, harbor, gantry, jib, derrick) with multi-material PBR and slewable hoist, construction tower cranes (hammerhead, luffing, portal, skyscraper), a shipyard rail gantry and a factory gantry crane",
	Define:  mcrnDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"hammerhead", "hammerhead"}, {"luffing", "luffing"}, {"portal-tower", "gantry"}, {"skyscraper", "skyscraper"}, {"rail-gantry", "rail-gantry"}},
	Command: mcrntwCommand,
}, clikit.Builder{
	Styles:  [][2]string{{"factory-gantry", "factory"}},
	Command: mgntcCommand,
})

type mcrnResult struct {
	clikit.Result
	authormeshbook.MeshCraneReport
}

func mcrnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshCraneOptions()
	var (
		outPath     string
		style       string
		height      float64
		reach       float64
		yaw         float64
		hookDrop    float64
		frameColor  string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "crane `style`: tower, harbor, gantry, jib, or derrick; kiln gen mesh harborcrane is the full version of harbor; kiln gen mesh bridgecrane makes overhead beam cranes")
	fs.Float64Var(&height, "height", defaults.Height, "mast `height` in metres (0 = style default: 12.0 tower, 5.5 harbor/gantry/derrick, 3.5 jib)")
	fs.Float64Var(&reach, "reach", defaults.Reach, "boom/jib horizontal `reach` in metres (0 = style default: 10.0 tower, 4.0 harbor, 6.0 gantry, 3.5 jib, 6.5 derrick)")
	fs.Float64Var(&yaw, "yaw", defaults.Yaw, "upper jib/spreader slew rotation `degrees` around +Y")
	fs.Float64Var(&hookDrop, "hook-drop", defaults.HookDrop, "hanging hoist cable `drop` in metres (>= 0)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "primary frame material sRGB `#RRGGBB` base color (empty = style default)")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "accent/counterweight material sRGB `#RRGGBB` base color (empty = style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crane needs -o <output.glb>")
		}

		heightSet, reachSet := false, false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "height":
				heightSet = true
			case "reach":
				reachSet = true
			}
		})
		if heightSet && height <= 0 {
			return clikit.Usagef("gen mesh crane: -height must be > 0, got %v", height)
		}
		if reachSet && reach <= 0 {
			return clikit.Usagef("gen mesh crane: -reach must be > 0, got %v", reach)
		}

		opts := authormeshbook.MeshCraneOptions{
			Style:       style,
			Height:      height,
			Reach:       reach,
			Yaw:         yaw,
			HookDrop:    hookDrop,
			FrameColor:  frameColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshbook.WriteMeshCraneGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh crane: ") &&
				!strings.Contains(err.Error(), "export glb") &&
				!strings.Contains(err.Error(), "mkdir") &&
				!strings.Contains(err.Error(), "write ") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mcrnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshcrane"},
			MeshCraneReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, h=%.2gm, reach=%.2gm, yaw=%.1fdeg, drop=%.2gm, %d verts, %d tris, %d mats)\n",
				rep.Output, rep.Style, rep.Height, rep.Reach, rep.Yaw, rep.HookDrop,
				rep.Vertices, rep.Triangles, rep.Materials)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
