package cmdc

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// caveCommand generates a volumetric SDF + Marching Cubes 3D cave, cavern, mineshaft,
// lava tube, or ice grotto with walkable floor clearance and portal/socket metadata.
var CaveCommand = &clikit.Command{
	Name:    "cave",
	Summary: "Generate a volumetric SDF Marching Cubes 3D cave, cavern, mineshaft, lava tube or ice grotto",
	Define:  defineCave,
}

type caveResult struct {
	clikit.Result
	File              string               `json:"file"`
	Bytes             int                  `json:"bytes"`
	Meshes            int                  `json:"meshes"`
	Style             string               `json:"style"`
	Seed              int64                `json:"seed"`
	Length            float64              `json:"length"`
	Width             float64              `json:"width"`
	Height            float64              `json:"height"`
	VoxelSize         float64              `json:"voxelSize"`
	Roughness         float64              `json:"roughness"`
	Stalactites       int                  `json:"stalactites"`
	Branches          int                  `json:"branches"`
	VoxelDims         [3]int               `json:"voxelDims"`
	Entrance          scene.CavePortal     `json:"entrance"`
	Exit              scene.CavePortal     `json:"exit"`
	Waypoints         []scene.CaveWaypoint `json:"waypoints"`
	Sockets           []scene.CaveSocket   `json:"sockets"`
	Materials         []string             `json:"materials"`
	Vertices          int                  `json:"vertices"`
	Triangles         int                  `json:"triangles"`
	Bounds            scene.Box            `json:"bounds"`
	HasUVs            bool                 `json:"hasUVs"`
	HasNormals        bool                 `json:"hasNormals"`
	HasTangents       bool                 `json:"hasTangents"`
	MinWalkableHeight float64              `json:"minWalkableHeight"`
	MinWalkableWidth  float64              `json:"minWalkableWidth"`
}

func defineCave(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style       string
		length      float64
		width       float64
		height      float64
		voxelSize   float64
		roughness   float64
		stalactites int
		branches    int
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&style, "style", scene.DefaultCaveStyle,
		fmt.Sprintf("cave `style`: %s", strings.Join(scene.CaveStyles(), ", ")))
	fs.Float64Var(&length, "length", scene.DefaultCaveLength,
		fmt.Sprintf("cave spine length in `metres` (%.0f-%.0f)", scene.MinCaveLength, scene.MaxCaveLength))
	fs.Float64Var(&width, "width", scene.DefaultCaveWidth,
		fmt.Sprintf("nominal passage width in `metres` (%.0f-%.0f)", scene.MinCaveWidth, scene.MaxCaveWidth))
	fs.Float64Var(&height, "height", scene.DefaultCaveHeight,
		fmt.Sprintf("nominal passage height in `metres` (%.1f-%.0f)", scene.MinCaveHeight, scene.MaxCaveHeight))
	fs.Float64Var(&voxelSize, "voxel-size", scene.DefaultCaveVoxelSize,
		fmt.Sprintf("Marching Cubes voxel resolution in `metres` (%.1f-%.1f)", scene.MinCaveVoxelSize, scene.MaxCaveVoxelSize))
	fs.Float64Var(&roughness, "roughness", scene.DefaultCaveRoughness,
		fmt.Sprintf("3D fBM rock wall displacement `strength` (0-%.1f; omit for style default)", scene.MaxCaveRoughness))
	fs.IntVar(&stalactites, "stalactites", scene.DefaultCaveStalactites,
		fmt.Sprintf("count of ceiling stalactites and floor stalagmites `N` (0-%d)", scene.MaxCaveStalactites))
	fs.IntVar(&branches, "branches", scene.DefaultCaveBranches,
		fmt.Sprintf("number of side branch tunnels `N` (0-%d)", scene.MaxCaveBranches))
	fs.Int64Var(&seed, "seed", scene.DefaultCaveSeed, "deterministic RNG `seed`")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("cave takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("cave needs -o <cave.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		spec := scene.CaveSpec{
			Style:     style,
			Length:    length,
			Width:     width,
			Height:    height,
			VoxelSize: voxelSize,
			Seed:      seed,
		}
		if set["roughness"] {
			v := roughness
			spec.Roughness = &v
		}
		if set["stalactites"] {
			v := stalactites
			spec.Stalactites = &v
		}
		if set["branches"] {
			v := branches
			spec.Branches = &v
		}

		builtScene, meta, err := scene.BuildCave(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := caveResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "cave",
				Diagnostics: []diag.Diagnostic{},
			},
			File:              out,
			Bytes:             len(glbBytes),
			Meshes:            report.Meshes,
			Style:             meta.Style,
			Seed:              meta.Seed,
			Length:            meta.Length,
			Width:             meta.Width,
			Height:            meta.Height,
			VoxelSize:         meta.VoxelSize,
			Roughness:         meta.Roughness,
			Stalactites:       meta.Stalactites,
			Branches:          meta.Branches,
			VoxelDims:         meta.VoxelDims,
			Entrance:          meta.Entrance,
			Exit:              meta.Exit,
			Waypoints:         meta.Waypoints,
			Sockets:           meta.Sockets,
			Materials:         meta.Materials,
			Vertices:          meta.Vertices,
			Triangles:         meta.Triangles,
			Bounds:            meta.Bounds,
			HasUVs:            meta.HasUVs,
			HasNormals:        meta.HasNormals,
			HasTangents:       meta.HasTangents,
			MinWalkableHeight: meta.MinWalkableHeight,
			MinWalkableWidth:  meta.MinWalkableWidth,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s cave (%.1fx%.1fx%.1fm, voxel %.2fm, %d branches, %d waypoints, %d sockets, %d verts, %d tris) -> %s (%d bytes)\n",
				meta.Style, meta.Length, meta.Width, meta.Height, meta.VoxelSize,
				meta.Branches, len(meta.Waypoints), len(meta.Sockets),
				meta.Vertices, meta.Triangles, out, len(glbBytes))
		})
	}
}
