package meshbi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshbirdhouseCommand = &clikit.Command{
	Name:    "meshbirdhouse",
	Summary: "Generate procedural cottage birdhouse, dovecote, feeder, birdbath, and gourd nestbox GLBs",
	Define:  mbrdDefine,
}

type mbrdResult struct {
	clikit.Result
	authorseamrepair.MeshBirdhouseReport
}

func mbrdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorseamrepair.DefaultMeshBirdhouseOptions()
	var (
		outPath   string
		style     string
		height    float64
		post      bool
		bodyColor string
		roofColor string
		postColor string
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "birdhouse `style`: cottage, dovecote, feeder, birdbath, or gourd; kiln gen mesh birdbath is the full version of birdbath; kiln gen mesh dovecote is the full version of dovecote")
	fs.Float64Var(&height, "height", defaults.Height, "overall `height` in meters (0 uses style default; else 0.15..10.0)")
	fs.BoolVar(&post, "post", true, "mount cottage, feeder, or gourd atop a tall grounded wooden garden post")
	fs.StringVar(&bodyColor, "body-color", "", "body/basin base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&roofColor, "roof-color", "", "roof/cap/trim base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&postColor, "post-color", "", "post/pedestal/perch base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle organic variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh birdhouse takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh birdhouse needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "cottage", "dovecote", "feeder", "birdbath", "gourd":
		default:
			return clikit.Usagef("-style must be cottage, dovecote, feeder, birdbath, or gourd, got %q", style)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 || (height > 0 && (height < 0.15 || height > 10.0)) {
			return clikit.Usagef("-height must be 0 or in [0.15, 10.0], got %v", height)
		}

		postVal := post
		opts := authorseamrepair.MeshBirdhouseOptions{
			Style:     style,
			Height:    height,
			Post:      &postVal,
			BodyColor: bodyColor,
			RoofColor: roofColor,
			PostColor: postColor,
			Seed:      seed,
		}

		rep, err := authorseamrepair.WriteMeshBirdhouseGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbrdResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshbirdhouse"},
			MeshBirdhouseReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, post=%t, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Post, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
