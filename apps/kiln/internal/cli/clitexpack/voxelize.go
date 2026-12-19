package clitexpack

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var VoxelizeCommand = &cliassemble2.Command{
	Name:    "voxelize",
	Args:    "<model.glb|.gltf|.obj|.stl>",
	Summary: "Convert a 3D mesh into greedy-meshed voxel art with sampled colors, palette quantization and optional corner AO",
	Define:  defineVoxelize,
}

type VoxelizeCommandResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	authormeshcolorbake.VoxelizeReport
}

func defineVoxelize(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		res     int
		solid   bool
		greedy  bool
		palette int
		bakedAO bool
		outPath string
		jsonOut bool
	)
	fs.IntVar(&res, "res", authormeshcolorbake.DefaultVoxelResolution, fmt.Sprintf("voxel grid resolution `N` along the longest bounding axis (%d-%d)", authormeshcolorbake.MinVoxelResolution, authormeshcolorbake.MaxVoxelResolution))
	fs.BoolVar(&solid, "solid", true, "flood-fill enclosed interior voxels so solid models have zero hollow backfaces")
	fs.BoolVar(&greedy, "greedy", true, "merge coplanar adjacent visible voxel faces of matching color into maximal rectangular quads")
	fs.IntVar(&palette, "palette", 0, fmt.Sprintf("quantize voxel colors into at most `N` palette entries via median-cut + k-means (0 preserves exact colors, max %d)", authormeshcolorbake.MaxVoxelPalette))
	fs.BoolVar(&bakedAO, "baked-ao", false, "bake 4-neighbor corner ambient occlusion into COLOR_0 to darken concave voxel creases")
	fs.StringVar(&outPath, "o", "", "output voxel art `.glb` `file` (default out/<name>-voxel.glb)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("voxelize takes one model file, got %d arguments", len(args))
		}
		if res < authormeshcolorbake.MinVoxelResolution || res > authormeshcolorbake.MaxVoxelResolution {
			return clicore.Usagef("-res must be between %d and %d, got %d", authormeshcolorbake.MinVoxelResolution, authormeshcolorbake.MaxVoxelResolution, res)
		}
		if palette < 0 || palette > authormeshcolorbake.MaxVoxelPalette {
			return clicore.Usagef("-palette must be between 0 and %d, got %d", authormeshcolorbake.MaxVoxelPalette, palette)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if outPath == "" {
			outPath = filepath.Join("out", stem+"-voxel.glb")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o expects a .glb output path, got %q", outPath)
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}
		rep := VoxelizeCommandResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "voxelize", Diagnostics: ds},
			Input:      inPath,
			Output:     outPath,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}

		vres, err := authormeshcolorbake.VoxelizeScene(sc, authormeshcolorbake.VoxelizeOptions{
			Resolution: res,
			Solid:      solid,
			Greedy:     greedy,
			Palette:    palette,
			BakedAO:    bakedAO,
			Name:       stem + "_voxels",
		})
		if err != nil {
			return err
		}

		glb, err := authormeshcolorbake.EncodeVoxelGLB(vres.Built)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, glb); err != nil {
			return err
		}

		rep.Bytes = len(glb)
		rep.VoxelizeReport = vres.Report
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			r := vres.Report
			fmt.Fprintf(w, "voxelize %s: %d voxels (%dx%dx%d, cell %.4g m), %d palette colors, %d quads / %d tris (naive %d tris, %.1f%% reduction)\n",
				outPath, r.VoxelCount, r.GridDims[0], r.GridDims[1], r.GridDims[2], r.VoxelSize,
				r.PaletteSize, r.OutputQuads, r.OutputTriangles, r.NaiveTriangles, r.TriReductionPercent)
		})
	}
}
