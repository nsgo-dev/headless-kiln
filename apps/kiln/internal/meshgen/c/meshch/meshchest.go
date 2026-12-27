package meshch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchestCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshchest",
	Summary: "Generate procedural hinged treasure, pirate, coffer, footlocker, and sci-fi chest GLBs, and pirate, royal and boss treasure chests overflowing with gold, chalices and gems",
	Define:  mchsDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"pirate-hoard", "pirate"}, {"royal", "royal"}, {"boss", "boss"}},
	Command: mtrchCommand,
})

type mchsResult struct {
	clikit.Result
	authormeshchest.MeshChestReport
}

func mchsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshChestOptions()
	var (
		outPath   string
		style     string
		width     float64
		depth     float64
		height    float64
		openAngle float64
		hollow    bool
		bodyColor string
		trimColor string
		lockColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "chest `style`: treasure, pirate, coffer, footlocker, or scifi; kiln gen mesh mimicchest makes chests that are monsters")
	fs.Float64Var(&width, "width", defaults.Width, "overall chest `width` in meters (0.05..50)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "overall chest `depth` in meters (0.05..50)")
	fs.Float64Var(&height, "height", defaults.Height, "overall closed chest `height` in meters (0.05..50)")
	fs.Float64Var(&openAngle, "open-angle", defaults.OpenAngle, "hinged lid opening `angle` in degrees (0..120)")
	fs.BoolVar(&hollow, "hollow", defaults.Hollow, "build hollow interior cavity inside the base and lid")
	fs.StringVar(&bodyColor, "body-color", "", "override body wood/hull `color` in #RRGGBB hex")
	fs.StringVar(&trimColor, "trim-color", "", "override metal straps/trim `color` in #RRGGBB hex")
	fs.StringVar(&lockColor, "lock-color", "", "override lock/clasp or emissive accent `color` in #RRGGBB hex")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle geometry variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chest takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chest needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "treasure", "pirate", "coffer", "footlocker", "scifi":
		default:
			return clikit.Usagef("-style must be treasure, pirate, coffer, footlocker, or scifi, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0.05 || width > 50 {
			return clikit.Usagef("-width must be in [0.05, 50], got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0.05 || depth > 50 {
			return clikit.Usagef("-depth must be in [0.05, 50], got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0.05 || height > 50 {
			return clikit.Usagef("-height must be in [0.05, 50], got %v", height)
		}
		if math.IsNaN(openAngle) || math.IsInf(openAngle, 0) || openAngle < 0 || openAngle > 120 {
			return clikit.Usagef("-open-angle must be in [0, 120], got %v", openAngle)
		}

		opts := authormeshchest.MeshChestOptions{
			Style:     style,
			Width:     width,
			Depth:     depth,
			Height:    height,
			OpenAngle: openAngle,
			Hollow:    hollow,
			BodyColor: bodyColor,
			TrimColor: trimColor,
			LockColor: lockColor,
			Seed:      seed,
		}

		rep, err := authormeshchest.WriteMeshChestGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchsResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshchest"},
			MeshChestReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, open=%.1fdeg, hollow=%t, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.OpenAngle, rep.Hollow, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
