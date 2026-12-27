package meshi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshinstCommand = &clikit.Command{
	Name:    "meshinst",
	Args:    "<input.glb>",
	Summary: "Create a zero-duplication multi-node instanced GLB scene from a JSON/CSV transform list or procedural layout",
	Define:  minstDefine,
}

type minstResult struct {
	clikit.Result
	authormeshlightmap.MeshInstReport
}

func minstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshlightmap.DefaultMeshInstOptions()
	var (
		transformsPath string
		layoutStr      string
		cols           int
		rows           int
		count          int
		spacing        float64
		spacingZ       float64
		radius         float64
		randomYaw      bool
		scaleJitter    float64
		seed           int64
		outPath        string
		asJSON         bool
	)

	fs.StringVar(&transformsPath, "transforms", "", "explicit JSON array or CSV transform `file`")
	fs.StringVar(&layoutStr, "layout", defaults.Layout, "procedural layout `mode`: grid, circle or line")
	fs.IntVar(&cols, "cols", defaults.Cols, "grid column `count` along +X")
	fs.IntVar(&rows, "rows", defaults.Rows, "grid row `count` along +Z")
	fs.IntVar(&count, "count", 0, "instance `count` for circle (default 8) or line (default 5)")
	fs.Float64Var(&spacing, "spacing", defaults.Spacing, "instance spacing along +X in `meters`")
	fs.Float64Var(&spacingZ, "spacing-z", 0, "grid spacing along +Z in `meters` (defaults to -spacing)")
	fs.Float64Var(&radius, "radius", defaults.Radius, "circle layout radius in `meters`")
	fs.BoolVar(&randomYaw, "random-yaw", defaults.RandomYaw, "add deterministic random Y rotation in [0, 360) degrees")
	fs.Float64Var(&scaleJitter, "scale-jitter", defaults.ScaleJitter, "deterministic uniform scale jitter in `[0, 0.9]`")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic random `seed` for -random-yaw and -scale-jitter")
	fs.StringVar(&outPath, "o", "", "output .glb `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshinst takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshinst needs -o <output.glb>")
		}
		if err := clikit.NeedGLB(outPath, "only a .glb holds GPU instances"); err != nil {
			return err
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if set["cols"] && cols <= 0 {
			return clikit.Usagef("-cols must be > 0, got %d", cols)
		}
		if set["rows"] && rows <= 0 {
			return clikit.Usagef("-rows must be > 0, got %d", rows)
		}
		if set["count"] && count <= 0 {
			return clikit.Usagef("-count must be > 0, got %d", count)
		}
		if set["spacing"] && (math.IsNaN(spacing) || math.IsInf(spacing, 0) || spacing < 0) {
			return clikit.Usagef("-spacing must be >= 0 and finite, got %v", spacing)
		}
		if set["spacing-z"] && (math.IsNaN(spacingZ) || math.IsInf(spacingZ, 0) || spacingZ < 0) {
			return clikit.Usagef("-spacing-z must be >= 0 and finite, got %v", spacingZ)
		}
		if set["radius"] && (math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0) {
			return clikit.Usagef("-radius must be >= 0 and finite, got %v", radius)
		}
		if math.IsNaN(scaleJitter) || math.IsInf(scaleJitter, 0) || scaleJitter < 0 || scaleJitter > 0.9 {
			return clikit.Usagef("-scale-jitter must be in [0, 0.9], got %v", scaleJitter)
		}

		layout := ""
		if strings.TrimSpace(transformsPath) == "" {
			var err error
			layout, err = authormeshlightmap.ParseMeshInstLayout(layoutStr)
			if err != nil {
				return clikit.Usagef("-layout: %v", err)
			}
		}

		opts := authormeshlightmap.MeshInstOptions{
			TransformsPath: strings.TrimSpace(transformsPath),
			Layout:         layout,
			Cols:           cols,
			Rows:           rows,
			Count:          count,
			Spacing:        spacing,
			SpacingZ:       spacingZ,
			Radius:         radius,
			Seed:           seed,
			RandomYaw:      randomYaw,
			ScaleJitter:    scaleJitter,
		}

		rep, err := authormeshlightmap.InstanceMeshGLB(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := minstResult{
			Result:         clikit.Result{Version: clikit.JSONVersion, Command: "meshinst"},
			MeshInstReport: rep,
		}
		doc.Diagnostics = append(doc.Diagnostics, rep.Lost.Dropped(args[0], "meshinst", "place the animated .glb several times in a scene to repeat it")...)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d instances, %d meshes, %d nodes, %d -> %d bytes, %.1f B/inst, layout=%s)\n",
				rep.Output, rep.InstanceCount, rep.MeshCount, rep.NodeCount,
				rep.InputBytes, rep.OutputBytes, rep.BytesPerInstance, rep.Layout)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
