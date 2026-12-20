package clitexpack

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxworld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/voxel"
)

var VoxelizeCommand = &cliassemble2.Command{
	Name:    "voxelize",
	Args:    "<model.glb|.gltf|.obj|.stl|.vox>",
	Summary: "Convert a 3D mesh into greedy-meshed voxel art, a MagicaVoxel .vox or an NSGo Game voxel world with sampled colors, palette quantization and optional corner AO",
	Define:  defineVoxelize,
}

type VoxelizeCommandResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	// VoxelizeReport describes the voxelized mesh; a .vox input written as a world is not voxelized and leaves it out.
	*authormeshcolorbake.VoxelizeReport
	// Vox describes a MagicaVoxel .vox output: its models, palette and palette error.
	Vox *voxwrite.Report `json:"vox,omitempty"`
	// SourceVox describes a .vox input read as a world's voxels.
	SourceVox *sceneboids.VoxReport `json:"sourceVox,omitempty"`
	// World describes an NSGo Game voxel world output: its size, chunks, runs and block types.
	World *voxworld.Report `json:"world,omitempty"`
	// Materials is the directory of the world's material files, one <materialId>.material.yaml per MaterialID.
	Materials string `json:"materials,omitempty"`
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

		chunkSize  int
		voxelSize  float64
		materialBy string
		nonSolid   string
		matDir     string
	)
	fs.IntVar(&res, "res", authormeshcolorbake.DefaultVoxelResolution, fmt.Sprintf("voxel grid resolution `N` along the longest bounding axis (%d-%d)", authormeshcolorbake.MinVoxelResolution, authormeshcolorbake.MaxVoxelResolution))
	fs.BoolVar(&solid, "solid", true, "flood-fill enclosed interior voxels so solid models have zero hollow backfaces")
	fs.BoolVar(&greedy, "greedy", true, "merge coplanar adjacent visible voxel faces of matching color into maximal rectangular quads")
	fs.IntVar(&palette, "palette", 0, fmt.Sprintf("quantize voxel colors into at most `N` palette entries via median-cut + k-means (0 preserves exact colors, max %d)", authormeshcolorbake.MaxVoxelPalette))
	fs.BoolVar(&bakedAO, "baked-ao", false, "bake 4-neighbor corner ambient occlusion into COLOR_0 to darken concave voxel creases")
	fs.StringVar(&outPath, "o", "", "output `file`: voxel art .glb, a MagicaVoxel .vox of the voxels and a palette of at most 255 colours, or an NSGo Game voxel world .voxel.yaml with one block type per colour (default out/<name>-voxel.glb)")
	fs.IntVar(&chunkSize, "chunk-size", voxel.DefaultChunkSize, fmt.Sprintf("a .voxel.yaml world's chunk edge in blocks `N`, a power of two from %d to %d", voxel.MinChunkSize, voxel.MaxChunkSize))
	fs.Float64Var(&voxelSize, "voxel-size", 0, "a .voxel.yaml world's block edge in world `units` (default a mesh's voxel cell in metres, 1 for a .vox)")
	fs.StringVar(&materialBy, "material-by", string(voxworld.ByColor), "how a .voxel.yaml world's blocks share a materialId: `color` gives each block its own, kind one per MagicaVoxel material type (diffuse 1, metal 2, glass 3, emit 4)")
	fs.StringVar(&nonSolid, "nonsolid", "", "comma-separated `#rrggbb` colours whose .voxel.yaml blocks are nonSolid, out of collision and default raycasts")
	fs.StringVar(&matDir, "materials", "", "`dir` for a .voxel.yaml world's NSGo material files, <materialId>.material.yaml each (default <world>.materials beside the world)")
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

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if outPath == "" {
			outPath = filepath.Join("out", stem+"-voxel.glb")
		}
		isVox := strings.EqualFold(filepath.Ext(outPath), ".vox")
		isWorld := strings.HasSuffix(strings.ToLower(outPath), worldExt)
		if !isVox && !isWorld && !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o expects a .glb, .vox or .voxel.yaml output path, got %q", outPath)
		}
		if isVox && bakedAO {
			return clicore.Usagef("-baked-ao shades the .glb's vertex colours; a .vox keeps each voxel's own colour")
		}
		if isWorld {
			return voxelizeWorld(a, set, inPath, outPath, jsonOut, worldFlags{
				chunkSize: chunkSize, voxelSize: voxelSize, materialBy: materialBy, nonSolid: nonSolid, matDir: matDir,
				mesh: authormeshcolorbake.VoxelizeOptions{Resolution: res, Solid: solid, Greedy: greedy, Palette: palette, Name: stem + "_voxels"},
			})
		}
		for _, f := range worldOnlyFlags {
			if set[f] {
				return clicore.Usagef("-%s applies to a .voxel.yaml world; -o %s is not one", f, outPath)
			}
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

		var data []byte
		if isVox {
			var vrep voxwrite.Report
			if data, vrep, err = voxwrite.Encode(vres.VoxGrid()); err != nil {
				return err
			}
			rep.Vox = &vrep
		} else if data, err = authormeshcolorbake.EncodeVoxelGLB(vres.Built); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, data); err != nil {
			return err
		}

		rep.Bytes = len(data)
		rep.VoxelizeReport = &vres.Report
		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			r := vres.Report
			fmt.Fprintf(w, "voxelize %s: %d voxels (%dx%dx%d, cell %.4g m), %d palette colors, %d quads / %d tris (naive %d tris, %.1f%% reduction)\n",
				outPath, r.VoxelCount, r.GridDims[0], r.GridDims[1], r.GridDims[2], r.VoxelSize,
				r.PaletteSize, r.OutputQuads, r.OutputTriangles, r.NaiveTriangles, r.TriReductionPercent)
			if v := rep.Vox; v != nil {
				fmt.Fprintf(w, "  .vox: %d models, %d palette entries for %d colours (error mean %.3g, max %.3g)\n", v.Models, v.Palette, v.Colors, v.PaletteError.Mean, v.PaletteError.Max)
			}
		})
	}
}

// worldExt is the suffix of an NSGo Game voxel world file.
const worldExt = ".voxel.yaml"

var worldOnlyFlags = []string{"chunk-size", "voxel-size", "material-by", "nonsolid", "materials"}

type worldFlags struct {
	chunkSize  int
	voxelSize  float64
	materialBy string
	nonSolid   string
	matDir     string
	mesh       authormeshcolorbake.VoxelizeOptions
}

// voxelizeWorld writes the voxels of a mesh, or of a .vox file cell for cell, as an NSGo Game voxel world and its material files.
func voxelizeWorld(a *cliassemble2.App, set map[string]bool, inPath, outPath string, jsonOut bool, f worldFlags) error {
	isVoxIn := strings.EqualFold(filepath.Ext(inPath), ".vox")
	switch {
	case isVoxIn && (set["res"] || set["solid"] || set["greedy"] || set["palette"] || set["baked-ao"]):
		return clicore.Usagef("a .vox file becomes a world voxel for voxel; -res, -solid, -greedy, -palette and -baked-ao voxelize a mesh")
	case set["baked-ao"]:
		return clicore.Usagef("-baked-ao shades the .glb's vertex colours; a world's blocks keep their own colour and the game lights them")
	case !voxel.ValidChunkSize(f.chunkSize):
		return clicore.Usagef("-chunk-size must be a power of two from %d to %d, got %d", voxel.MinChunkSize, voxel.MaxChunkSize, f.chunkSize)
	case !(f.voxelSize >= 0) || math.IsInf(f.voxelSize, 0) || float32(f.voxelSize) == 0 && f.voxelSize != 0:
		return clicore.Usagef("-voxel-size must be a positive number of world units, got %v", f.voxelSize)
	case f.materialBy != string(voxworld.ByColor) && f.materialBy != string(voxworld.ByKind):
		return clicore.Usagef("-material-by must be color or kind, got %q", f.materialBy)
	}
	var nonSolid [][3]uint8
	for v := range strings.SplitSeq(f.nonSolid, ",") {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		c, ok := parseHexRGB(v)
		if !ok {
			return clicore.Usagef("-nonsolid takes #rrggbb colours, got %q", v)
		}
		nonSolid = append(nonSolid, c)
	}
	name := filepath.Base(outPath)
	name = name[:len(name)-len(worldExt)]
	matDir := f.matDir
	if matDir == "" {
		matDir = filepath.Join(filepath.Dir(outPath), name+".materials")
	}

	rep := VoxelizeCommandResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "voxelize", Diagnostics: []diag.Diagnostic{}},
		Input:      inPath,
		Output:     outPath,
	}
	var (
		grid      *voxwrite.Grid
		names     []string
		voxelSize = float32(f.voxelSize)
	)
	if isVoxIn {
		data, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		g, err := sceneboids.ReadVoxGrid(data)
		if err != nil {
			return err
		}
		grid, names, _ = g.Grid()
		rep.SourceVox = &g.Report
	} else {
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if ds != nil {
			rep.Diagnostics = ds
		}
		if diag.HasErrors(rep.Diagnostics) || sc == nil || sc.Built == nil {
			return a.FinishReport(jsonOut, &rep, &rep.JSONResult, nil)
		}
		vres, err := authormeshcolorbake.VoxelizeScene(sc, f.mesh)
		if err != nil {
			return err
		}
		rep.VoxelizeReport = &vres.Report
		grid = vres.VoxGrid()
		if voxelSize == 0 {
			voxelSize = float32(vres.Report.VoxelSize)
		}
	}

	res, err := voxworld.Build(grid, voxworld.Options{
		Name: name, ChunkSize: f.chunkSize, VoxelSize: voxelSize, MaterialBy: voxworld.MaterialBy(f.materialBy), Names: names, NonSolid: nonSolid,
	})
	if err != nil {
		if errors.Is(err, voxworld.ErrNonSolidUnused) {
			return clicore.Usagef("-nonsolid: %v", err)
		}
		return err
	}
	world, mats, err := res.Encode()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		return err
	}
	for _, m := range res.Materials {
		if err := mediaexr.WriteFile(filepath.Join(matDir, voxworld.FileName(m.ID)), mats[voxworld.FileName(m.ID)]); err != nil {
			return err
		}
	}
	if err := mediaexr.WriteFile(outPath, world); err != nil {
		return err
	}
	rep.Bytes = len(world)
	rep.World = &res.Report
	rep.Materials = matDir
	return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
		r := res.Report
		fmt.Fprintf(w, "voxelize %s: %d blocks in %dx%dx%d, %d chunks of %d, %d runs, %d block types, %d bytes\n",
			outPath, r.Voxels, r.Size[0], r.Size[1], r.Size[2], r.Chunks, r.ChunkSize, r.Runs, len(r.Blocks), len(world))
		fmt.Fprintf(w, "  materials: %d in %s, by %s\n", r.Materials, matDir, r.MaterialBy)
	})
}

// parseHexRGB parses #rrggbb, the # optional.
func parseHexRGB(s string) ([3]uint8, bool) {
	s = strings.TrimPrefix(s, "#")
	var c [3]uint8
	if len(s) != 6 {
		return c, false
	}
	for i := range 3 {
		v, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return c, false
		}
		c[i] = uint8(v)
	}
	return c, true
}
