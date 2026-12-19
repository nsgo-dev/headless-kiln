package meshlo

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

const mlodDefaultRatiosSpec = "1.0,0.5,0.25,0.12"

var MeshlodCommand = &clikit.Command{
	Name:    "meshlod",
	Args:    "<input.glb>",
	Summary: "Generate a multi-level LOD GLB chain (LOD0..LODn) via QEM edge-collapse decimation and write a screen-height manifest",
	Define:  mlodDefine,
}

type mlodResult struct {
	clikit.Result
	OutDir   string `json:"outDir"`
	Manifest string `json:"manifest,omitempty"`
	authormeshdecimate.MeshLODReport
}

func mlodDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshdecimate.DefaultMeshLODOptions()
	var (
		outDir           string
		ratiosSpec       string
		prefix           string
		preserveBorders  bool
		recomputeNormals bool
		minTris          int
		manifestPath     string
		asJSON           bool
	)

	fs.StringVar(&outDir, "out-dir", "", "output `directory` for generated <prefix>_LOD<n>.glb files (required)")
	fs.StringVar(&ratiosSpec, "ratios", mlodDefaultRatiosSpec, "comma-separated non-increasing target triangle `ratios` in (0, 1]")
	fs.StringVar(&prefix, "prefix", "", "output filename `prefix` (default derived from input filename stem)")
	fs.BoolVar(&preserveBorders, "preserve-borders", defaults.PreserveBorders, "lock open boundary vertices so modular and terrain tiles never crack at lower LODs")
	fs.BoolVar(&recomputeNormals, "recompute-normals", defaults.RecomputeNormals, "recompute smooth weighted vertex normals on decimated LODs")
	fs.IntVar(&minTris, "min-tris", defaults.MinTris, "minimum triangle count floor per LOD level (>= 1)")
	fs.StringVar(&manifestPath, "manifest", "", "optional JSON manifest output `file` path")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshlod takes one input GLB file, got %d arguments", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("meshlod needs -out-dir <directory>")
		}
		if minTris < 1 {
			return clikit.Usagef("-min-tris must be >= 1, got %d", minTris)
		}
		ratios, err := mlodParseRatios(ratiosSpec)
		if err != nil {
			return err
		}

		opts := authormeshdecimate.MeshLODOptions{
			Ratios:           ratios,
			Prefix:           strings.TrimSpace(prefix),
			PreserveBorders:  preserveBorders,
			RecomputeNormals: recomputeNormals,
			MinTris:          minTris,
			ManifestPath:     strings.TrimSpace(manifestPath),
		}

		rep, err := authormeshdecimate.BuildMeshLODs(args[0], outDir, opts)
		if err != nil {
			return err
		}

		doc := mlodResult{
			Result:        clikit.Result{Version: clikit.JSONVersion, Command: "meshlod"},
			OutDir:        outDir,
			Manifest:      opts.ManifestPath,
			MeshLODReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d levels, input=%d tris/%d verts, preserveBorders=%t)\n",
				outDir, rep.LevelCount, rep.InputTriangles, rep.InputVertices, rep.PreserveBorders)
			for _, lvl := range rep.Levels {
				fmt.Fprintf(a.Stdout, "  %s: %s (%d tris, %d verts, ratio=%.2f, screenHeight=%.3f, maxErr=%.5f, %d bytes)\n",
					lvl.Name, lvl.Filename, lvl.Triangles, lvl.Vertices, lvl.ActualRatio, lvl.ScreenHeight, lvl.MaxError, lvl.FileBytes)
			}
			if opts.ManifestPath != "" {
				fmt.Fprintf(a.Stdout, "manifest: %s\n", opts.ManifestPath)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mlodParseRatios(spec string) ([]float64, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, clikit.Usagef("-ratios must not be empty")
	}
	parts := strings.Split(spec, ",")
	ratios := make([]float64, 0, len(parts))
	for i, raw := range parts {
		s := strings.TrimSpace(raw)
		if s == "" {
			return nil, clikit.Usagef("-ratios has an empty entry at index %d", i)
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			return nil, clikit.Usagef("-ratios[%d] must be a number in (0, 1], got %q", i, s)
		}
		if i > 0 && v > ratios[i-1] {
			return nil, clikit.Usagef("-ratios must be non-increasing (%v > %v)", v, ratios[i-1])
		}
		ratios = append(ratios, v)
	}
	return ratios, nil
}
