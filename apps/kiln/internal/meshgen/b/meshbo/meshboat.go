package meshbo

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshboatCommand = &clikit.Command{
	Name:    "meshboat",
	Summary: "Generate a procedural wooden rowboat, canoe, Viking longboat, survival raft, fishing skiff, clinker dinghy, river skiff, or swan-prow shallop GLB",
	Define:  mbatDefine,
}

type mbatResult struct {
	clikit.Result
	authorcrowd.MeshBoatReport
}

func mbatDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcrowd.DefaultMeshBoatOptions()
	var (
		outPath   string
		style     string
		length    float64
		beam      float64
		oars      bool
		sail      bool
		hullColor string
		trimColor string
		sailColor string
		seed      int64
		asJSON    bool
		own       mrwbtFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "watercraft style: rowboat, canoe, longboat, raft, skiff, or one of "+strings.Join(mrwbtStyleNames, ", ")+", the clinker harbor dinghy, the flat-bottomed river skiff and the swan-prow fantasy shallop with paired oars, where -beam and -length take "+fmt.Sprintf("%v..%v", mrwbtMinDim, mrwbtMaxDim)+" and default to the style's size; kiln gen mesh canoe is the full version of canoe and kiln gen mesh raft of raft; kiln gen mesh longship is the full version of longboat")
	fs.Float64Var(&length, "length", defaults.Length, "overall boat length along Z in `metres` (> 0)")
	fs.Float64Var(&beam, "beam", defaults.Beam, "maximum hull width along X in `metres` (> 0)")
	fs.BoolVar(&oars, "oars", defaults.Oars, "add a pair of resting wooden oars or paddles")
	fs.BoolVar(&sail, "sail", defaults.Sail, "add mast, yardarm, and curved double-sided billowing sail (defaults true for longboat)")
	fs.StringVar(&hullColor, "hull-color", defaults.HullColor, "sRGB `#RRGGBB` hull timber colour")
	fs.StringVar(&trimColor, "trim-color", defaults.TrimColor, "sRGB `#RRGGBB` gunwale, rib, and trim colour")
	fs.StringVar(&sailColor, "sail-color", defaults.SailColor, "sRGB `#RRGGBB` sail cloth and rope lashing colour")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic `seed` for organic plank and log variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	own.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh boat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh boat needs -o <output.glb>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if name := strings.ToLower(strings.TrimSpace(style)); mrwbtStyles[name] != "" {
			return mrwbtRun(a, set, mrwbtArgs{style: name, beam: beam, length: length, oars: oars, seed: seed, out: outPath, asJSON: asJSON, own: own})
		}
		for _, name := range mrwbtOnly {
			if set[name] {
				return clikit.Usagef("-%s applies to -style %s only", name, strings.Join(mrwbtStyleNames, ", "))
			}
		}
		if math.IsNaN(length) || math.IsInf(length, 0) || length <= 0 {
			return clikit.Usagef("-length must be finite and > 0, got %v", length)
		}
		if math.IsNaN(beam) || math.IsInf(beam, 0) || beam <= 0 {
			return clikit.Usagef("-beam must be finite and > 0, got %v", beam)
		}

		sailExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "sail" {
				sailExplicit = true
			}
		})
		normStyle := strings.ToLower(strings.TrimSpace(style))
		if normStyle == "" {
			normStyle = defaults.Style
		}
		if err := clikit.CheckValue("style", normStyle, slices.Concat(authorcrowd.MeshBoatStyles, mrwbtStyleNames)...); err != nil {
			return err
		}
		resolvedSail := sail
		if !sailExplicit && normStyle == "longboat" {
			resolvedSail = true
		}

		opts := authorcrowd.MeshBoatOptions{
			Style:     normStyle,
			Length:    length,
			Beam:      beam,
			Oars:      oars,
			Sail:      resolvedSail,
			HullColor: hullColor,
			TrimColor: trimColor,
			SailColor: sailColor,
			Seed:      seed,
		}

		rep, err := authorcrowd.WriteMeshBoatGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mbatResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshboat"},
			MeshBoatReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s %.4gx%.4gm, oars=%t, sail=%t, %d verts, %d tris, mats=%s, y=[%.4g..%.4g])\n",
				rep.Output, rep.Style, rep.Length, rep.Beam, rep.Oars, rep.Sail,
				rep.Vertices, rep.Triangles, strings.Join(rep.Materials, ","), rep.MinY, rep.MaxY)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
