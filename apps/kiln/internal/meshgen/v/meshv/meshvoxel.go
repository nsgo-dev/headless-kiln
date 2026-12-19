package meshv

import (
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshvoxelCommand = &clikit.Command{
	Name:    "meshvoxel",
	Args:    "<input.glb>",
	Summary: "Voxelize GLB meshes into cubic block hulls with exposed-face extraction, or into a MagicaVoxel .vox",
	Define:  mvxlDefine,
}

type mvxlResult struct {
	clikit.Result
	authormeshweld.MeshVoxelReport
}

func mvxlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshweld.DefaultMeshVoxelOptions()
	var (
		resolution    int
		voxelSize     float64
		solid         bool
		bevel         float64
		keepMaterials bool
		outPath       string
		asJSON        bool
	)

	fs.IntVar(&resolution, "resolution", defaults.Resolution, "voxel grid `divisions` along the longest bounding axis (2..96)")
	fs.Float64Var(&voxelSize, "voxel-size", defaults.VoxelSize, "explicit cubic voxel edge `length` in meters (> 0 overrides -resolution, max 128 cells per axis)")
	fs.BoolVar(&solid, "solid", defaults.Solid, "fill enclosed interior volume via Z-column parity for a solid block hull")
	fs.Float64Var(&bevel, "bevel", defaults.Bevel, "micro-gap face inset `factor` in [0.0, 0.2] for stylized block seams")
	fs.BoolVar(&keepMaterials, "keep-materials", defaults.KeepMaterials, "assign each voxel the material of the nearest intersecting source triangle")
	fs.StringVar(&outPath, "o", "", "output `file` (required): a .glb of the exposed block faces, or a MagicaVoxel .vox of the voxels when it ends in .vox")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshvoxel takes one input GLB file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshvoxel needs -o <output.glb|.vox>")
		}
		if math.IsNaN(voxelSize) || math.IsInf(voxelSize, 0) || voxelSize < 0 {
			return clikit.Usagef("-voxel-size must be finite and >= 0, got %v", voxelSize)
		}
		if voxelSize == 0 && (resolution < 2 || resolution > 96) {
			return clikit.Usagef("-resolution must be in [2, 96], got %d", resolution)
		}
		if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0 || bevel > 0.2 {
			return clikit.Usagef("-bevel must be finite and in [0.0, 0.2], got %v", bevel)
		}
		if bevel > 0 && strings.EqualFold(filepath.Ext(outPath), ".vox") {
			return clikit.Usagef("-bevel insets the .glb's block faces; a .vox holds whole voxels")
		}

		opts := authormeshweld.MeshVoxelOptions{
			Resolution:    resolution,
			VoxelSize:     voxelSize,
			Solid:         solid,
			Bevel:         bevel,
			KeepMaterials: keepMaterials,
		}

		rep, err := authormeshweld.VoxelMeshFile(args[0], outPath, opts)
		if err != nil {
			return err
		}

		doc := mvxlResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshvoxel"},
			MeshVoxelReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%dx%d grid, voxel=%.4g, %d voxels, %d faces, %d culled, tris %d->%d)\n",
				rep.Output, rep.GridX, rep.GridY, rep.GridZ, rep.VoxelSize,
				rep.VoxelsOccupied, rep.FacesEmitted, rep.InternalFacesCulled,
				rep.TrianglesBefore, rep.TrianglesAfter)
			if v := rep.Vox; v != nil {
				fmt.Fprintf(a.Stdout, "  .vox: %d models, %d palette entries, %d materials\n", v.Models, v.Palette, v.Materials)
			}
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
