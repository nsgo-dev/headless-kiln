package meshal

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshalignCommand = &clikit.Command{
	Name:    "meshalign",
	Args:    "<input.glb>",
	Summary: "Snap GLB mesh vertices to a spatial grid and optionally quantize UVs to texel steps",
	Define:  malnDefine,
}

type malnResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authorcore.MeshAlignReport
}

func malnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultMeshAlignOptions()
	var (
		grid             float64
		axesStr          string
		modeStr          string
		uvGrid           float64
		texelSize        float64
		ground           bool
		recomputeNormals bool
		outPath          string
		asJSON           bool
	)

	fs.Float64Var(&grid, "grid", defaults.Grid, "spatial vertex snap step in `metres` (0 disables position snapping when -uv-grid or -texel-size is set)")
	fs.StringVar(&axesStr, "axes", defaults.Axes, "spatial `axes` to snap: combination of x, y, z (case-insensitive)")
	fs.StringVar(&modeStr, "mode", defaults.Mode, "rounding `mode`: nearest, floor or ceil")
	fs.Float64Var(&uvGrid, "uv-grid", 0, "UV coordinate snap `step` (0 disables UV snapping)")
	fs.Float64Var(&texelSize, "texel-size", 0, "texture pixel `resolution` for UV snapping (sets UV step to 1/N; mutually exclusive with -uv-grid)")
	fs.BoolVar(&ground, "ground", false, "shift the snapped mesh vertically so its minimum Y rests on y=0")
	fs.BoolVar(&recomputeNormals, "recalc-normals", false, "recompute smooth vertex normals after quantization")
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshalign takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshalign needs -o <output.glb>")
		}
		if math.IsNaN(grid) || math.IsInf(grid, 0) || grid < 0 {
			return clikit.Usagef("-grid must be non-negative and finite, got %v", grid)
		}
		if math.IsNaN(uvGrid) || math.IsInf(uvGrid, 0) || uvGrid < 0 {
			return clikit.Usagef("-uv-grid must be non-negative and finite, got %v", uvGrid)
		}
		if math.IsNaN(texelSize) || math.IsInf(texelSize, 0) || texelSize < 0 {
			return clikit.Usagef("-texel-size must be non-negative and finite, got %v", texelSize)
		}
		if uvGrid > 0 && texelSize > 0 {
			return clikit.Usagef("-uv-grid and -texel-size are mutually exclusive")
		}
		effectiveUVGrid := uvGrid
		if texelSize > 0 {
			effectiveUVGrid = 1.0 / texelSize
		}
		if grid == 0 && effectiveUVGrid == 0 {
			return clikit.Usagef("-grid must be positive unless -uv-grid or -texel-size is set")
		}

		axes, err := authorcore.ParseMeshAlignAxes(axesStr)
		if err != nil {
			return clikit.Usagef("-axes: %v", err)
		}
		mode, err := authorcore.ParseMeshAlignMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		opts := authorcore.MeshAlignOptions{
			Grid:             grid,
			Axes:             axes,
			Mode:             mode,
			UVGrid:           effectiveUVGrid,
			Ground:           ground,
			RecomputeNormals: recomputeNormals,
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, err := authorcore.AlignMeshGLB(args[0], model.GLB, opts)
		if err != nil {
			return err
		}
		rep.Output = model.Path

		doc := malnResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshalign"},
			MeshAlignReport: rep,
		}
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d prims, %d verts snapped, %d uvs snapped, grid=%.4g, axes=%s, mode=%s, maxDisp=%.4g)\n",
				rep.Output, rep.PrimitivesProcessed, rep.VerticesSnapped, rep.UVsSnapped,
				rep.Grid, rep.Axes, rep.Mode, rep.MaxDisplacement)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
