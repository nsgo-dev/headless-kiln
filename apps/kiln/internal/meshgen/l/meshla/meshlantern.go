package meshla

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshlanternCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshlantern",
	Summary: "Generate a procedural handheld, paper, stone, hurricane, or wall-mounted lantern GLB with emissive core, and a plain hexagonal one",
	Define:  mlntDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"hexagonal", "lantern"}},
	Command: LampCommand,
})

type mlntResult struct {
	clikit.Result
	authormeshlightmap.MeshLanternReport
}

func mlntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshLanternOptions()
	var (
		outPath    string
		style      string
		height     float64
		lit        bool
		handle     bool
		frameColor string
		glowColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", string(defaults.Style), "lantern style: medieval, paper, stone, hurricane, or wall; kiln gen mesh pagodalantern is the full version of stone")
	fs.Float64Var(&height, "height", defaults.Height, "overall lantern height in `metres` (0 uses style default: 0.42m, or 1.4m for stone)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "illuminate the emissive glass/paper core material")
	fs.BoolVar(&handle, "handle", defaults.Handle, "include top carrying bail ring, hanging chain hook, or roof finial ring")
	fs.StringVar(&frameColor, "frame-color", "", "optional sRGB `#RRGGBB` override for the frame material")
	fs.StringVar(&glowColor, "glow-color", "", "optional sRGB `#RRGGBB` override for the glowing glass/paper core material")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh lantern takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh lantern needs -o <output.glb>")
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}

		opts := authormeshlightmap.MeshLanternOptions{
			Style:      authormeshlightmap.MeshLanternStyle(strings.ToLower(strings.TrimSpace(style))),
			Height:     height,
			Lit:        lit,
			Handle:     handle,
			FrameColor: strings.TrimSpace(frameColor),
			GlowColor:  strings.TrimSpace(glowColor),
			Seed:       seed,
		}

		rep, err := authormeshlightmap.WriteMeshLanternGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mlntResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshlantern"},
			MeshLanternReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.4gm, lit=%v, handle=%v, %d verts, %d tris, mats=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Lit, rep.Handle,
				rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
