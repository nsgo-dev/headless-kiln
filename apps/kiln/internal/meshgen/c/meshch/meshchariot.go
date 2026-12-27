package meshch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchariotCommand = &clikit.Command{
	Name:    "meshchariot",
	Summary: "Generate procedural Roman war chariot, Victorian carriage, stagecoach, snow sled, and rickshaw GLBs",
	Define:  mchtDefine,
}

type mchtResult struct {
	clikit.Result
	authormeshchest.MeshChariotReport
}

func mchtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshChariotOptions()
	var (
		outPath    string
		style      string
		length     float64
		spokes     int
		scythes    bool
		bodyColor  string
		trimColor  string
		wheelColor string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "vehicle `style`: roman, carriage, stagecoach, sled, or rickshaw; kiln gen mesh carriage is the full version of carriage; kiln gen mesh stagecoach is the full version of stagecoach and kiln gen mesh sled of sled")
	fs.Float64Var(&length, "length", defaults.Length, "overall body `length` in meters (0 uses realistic default per style, otherwise 0.8..12.0)")
	fs.IntVar(&spokes, "spokes", defaults.Spokes, "wheel spoke `count` (6..16)")
	fs.BoolVar(&scythes, "scythes", defaults.Scythes, "add bronze hub scythe blades to roman chariot wheels")
	fs.StringVar(&bodyColor, "body-color", "", "body wood/lacquer base `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&trimColor, "trim-color", "", "bronze/gilded/iron trim `color` in #RRGGBB hex (empty uses style default)")
	fs.StringVar(&wheelColor, "wheel-color", "", "spoked wheel/runner base `color` in #RRGGBB hex (empty uses style default)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle vehicle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chariot takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chariot needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case authormeshchest.MeshChariotStyleRoman,
			authormeshchest.MeshChariotStyleCarriage,
			authormeshchest.MeshChariotStyleStagecoach,
			authormeshchest.MeshChariotStyleSled,
			authormeshchest.MeshChariotStyleRickshaw:
		default:
			return clikit.Usagef("-style must be roman, carriage, stagecoach, sled, or rickshaw, got %q", style)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || (length != 0 && (length < 0.8 || length > 12.0)) {
			return clikit.Usagef("-length must be 0 or finite in [0.8, 12.0], got %v", length)
		}
		if spokes < 6 || spokes > 16 {
			return clikit.Usagef("-spokes must be in [6, 16], got %d", spokes)
		}

		opts := authormeshchest.MeshChariotOptions{
			Style:      style,
			Length:     length,
			Spokes:     spokes,
			Scythes:    scythes,
			BodyColor:  bodyColor,
			TrimColor:  trimColor,
			WheelColor: wheelColor,
			Seed:       seed,
		}

		rep, err := authormeshchest.WriteMeshChariotGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchtResult{
			Result:            clikit.Result{Version: clikit.JSONVersion, Command: "meshchariot"},
			MeshChariotReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, length=%.2f, spokes=%d, scythes=%v, verts=%d, tris=%d, mats=%d)\n",
				rep.Output, rep.Style, rep.Length, rep.Spokes, rep.Scythes, rep.Vertices, rep.Triangles, len(rep.Materials))
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
