package meshhe

import (
	"flag"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshhelmCommand = &clikit.Command{
	Name:    "meshhelm",
	Summary: "Generate procedural RPG, historical, and sci-fi helmets (greathelm, viking, spartan, kabuto, scifi) centered for head-bone sockets",
	Define:  mhlmDefine,
}

type mhlmResult struct {
	clikit.Result
	authormeshbook.MeshHelmReport
}

func mhlmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshbook.DefaultMeshHelmOptions()
	var (
		outPath     string
		style       string
		radius      float64
		crest       bool
		shellColor  string
		trimColor   string
		accentColor string
		seed        int64
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "helmet `style`: greathelm, viking, spartan, kabuto, or scifi")
	fs.Float64Var(&radius, "radius", defaults.Radius, "skull/bowl outer `radius` in metres in [0.03, 2.0]")
	fs.BoolVar(&crest, "crest", defaults.Crest, "add style crest attachment (crown ridge, viking horns, spartan plume, kabuto kuwagata, or scifi fin/antenna)")
	fs.StringVar(&shellColor, "shell-color", defaults.ShellColor, "primary armor shell sRGB `#RRGGBB` base color")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "reinforcing bands and metallic trim sRGB `#RRGGBB` base color")
	fs.StringVar(&accentColor, "accent-color", defaults.AccentColor, "plume, horn, crest, or visor accent sRGB `#RRGGBB` base color")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh helm takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh helm needs -o <output.glb>")
		}

		opts := authormeshbook.MeshHelmOptions{
			Style:       style,
			Radius:      radius,
			Crest:       crest,
			ShellColor:  shellColor,
			TrimColor:   trimColor,
			AccentColor: accentColor,
			Seed:        seed,
		}

		rep, err := authormeshbook.WriteMeshHelmGLB(outPath, opts)
		if err != nil {
			if strings.HasPrefix(err.Error(), "gen mesh helm: ") &&
				!strings.Contains(err.Error(), "export glb") &&
				!strings.Contains(err.Error(), "mkdir") &&
				!strings.Contains(err.Error(), "write ") {
				return clikit.Usagef("%v", err)
			}
			return err
		}

		doc := mhlmResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshhelm"},
			MeshHelmReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, r=%.3gm, crest=%t, %d mats, %d verts, %d tris)\n",
				rep.Output, rep.Style, rep.Radius, rep.Crest, rep.Materials, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
