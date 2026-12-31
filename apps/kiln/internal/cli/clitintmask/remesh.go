package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var RemeshCommand = &cliassemble2.Command{
	Name:    "remesh",
	Args:    "<input" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Rebuild a triangle mesh as a clean watertight uniform-density surface via voxel or sharp SDF remeshing, or as Blender's octree remesh does",
	Define:  defineRemesh,
}

type RemeshResult struct {
	clicore.JSONResult
	Input            string         `json:"input"`
	File             string         `json:"file,omitempty"`
	Sidecars         []string       `json:"sidecars,omitempty"`
	Format           string         `json:"format,omitempty"`
	Bytes            int            `json:"bytes,omitempty"`
	BeforeVertices   int            `json:"beforeVertices"`
	BeforeTriangles  int            `json:"beforeTriangles"`
	Vertices         int            `json:"vertices"`
	Triangles        int            `json:"triangles"`
	Quads            int            `json:"quads,omitempty"`
	Resolution       int            `json:"resolution"`
	VoxelSize        float64        `json:"voxelSize"`
	Sharp            bool           `json:"sharp"`
	FeatureVertices  int            `json:"featureVertices,omitempty"`
	Smooth           int            `json:"smooth,omitempty"`
	TargetTriangles  int            `json:"targetTriangles,omitempty"`
	Watertight       bool           `json:"watertight"`
	BoundaryEdges    int            `json:"boundaryEdges,omitempty"`
	NonManifoldEdges int            `json:"nonManifoldEdges,omitempty"`
	ProjectedAttrs   []string       `json:"projectedAttrs,omitempty"`
	UVCharts         int            `json:"uvCharts,omitempty"`
	Bounds           scenecore4.Box `json:"bounds"`
	// Isotropic reports the edge splits, collapses, flips and edge lengths of -mode isotropic.
	Isotropic *authormeshchair.MeshRemeshReport `json:"isotropic,omitempty"`
	// Mode is the remesh mode; OctreeDepth and OctreeScale are the octree's for -mode blocks, smooth and sharp, whose Resolution is the octree's cells along each axis and VoxelSize their width.
	Mode        string  `json:"mode"`
	OctreeDepth int     `json:"octreeDepth,omitempty"`
	OctreeScale float64 `json:"octreeScale,omitempty"`
}

// remeshIsotropicFlags are the flags only -mode isotropic reads, remeshVoxelFlags those only -mode voxel reads and remeshOctreeFlags those only -mode blocks, smooth and sharp read.
var (
	remeshIsotropicFlags = []string{"target-edge", "iterations", "relax", "pin-boundaries", "max-tris", "recalc-normals"}
	remeshVoxelFlags     = []string{"resolution", "voxel-size", "sharp", "smooth", "target-tris", "project-details", "unwrap-uv"}
	remeshOctreeFlags    = []string{"octree-depth", "octree-scale", "remove-disconnected"}
)

func defineRemesh(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		resolution     int
		voxelSize      float64
		sharp          bool
		smooth         int
		targetTris     int
		projectDetails bool
		unwrapUV       bool
		quads          bool
		mode           string
		iso            = authormeshchair.DefaultMeshRemeshOptions()
		oct            = remeshOctreeOptions{Depth: remeshOctreeDefaultDepth, Scale: remeshOctreeDefaultScale}
		out            string
		asJSON         bool
	)
	fs.StringVar(&mode, "mode", "voxel", "remesh `mode`: voxel rebuilds a watertight surface from a voxel grid; isotropic keeps the original surface and its open borders and evens out its edge lengths by splitting, collapsing, flipping and relaxing edges; blocks, smooth and sharp rebuild it of quads on an octree as Blender's Remesh modifier does in those modes, with Z up, blocks as cubes, smooth at the mean of where the surface crosses each cell and sharp keeping edges and corners")
	fs.IntVar(&resolution, "resolution", scenemesh.RemeshDefaultResolution, fmt.Sprintf("voxel grid resolution `cells` along the longest axis (%d-%d); excludes -voxel-size", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution))
	fs.Float64Var(&voxelSize, "voxel-size", 0, "voxel cell size in `metres`, instead of -resolution")
	fs.BoolVar(&sharp, "sharp", false, "preserve sharp creases and corners via dual-contouring QEF placement and split normals")
	fs.IntVar(&smooth, "smooth", 2, fmt.Sprintf("Taubin volume-preserving smoothing iterations `N` (0-%d)", scenemesh.RemeshMaxSmooth))
	fs.IntVar(&targetTris, "target-tris", 0, "optional post-remesh QEM decimation target triangle budget `N` (0 disables)")
	fs.BoolVar(&projectDetails, "project-details", false, "re-project vertex normals and vertex colours (when present) from the original mesh onto the remeshed topology")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate clean non-overlapping UV charts after remeshing")
	fs.BoolVar(&quads, "quads", false, "write the surface's faces as quads instead of triangle pairs, to an .obj, .fbx, .usda, .usdc or .usdz file; not with -mode isotropic, -target-tris or -unwrap-uv")
	fs.Float64Var(&iso.TargetEdge, "target-edge", iso.TargetEdge, "-mode isotropic: target edge `length` in metres (0 uses half the input's mean edge length)")
	fs.IntVar(&iso.Iterations, "iterations", iso.Iterations, "-mode isotropic: split, collapse, flip and relax `passes` (1-12)")
	fs.Float64Var(&iso.Smooth, "relax", iso.Smooth, "-mode isotropic: tangential relaxation `weight` per pass (0-0.8)")
	fs.BoolVar(&iso.PreserveBorders, "pin-boundaries", iso.PreserveBorders, "-mode isotropic: keep open boundary vertices fixed during collapses and relaxation")
	fs.IntVar(&iso.MaxTriangles, "max-tris", iso.MaxTriangles, "-mode isotropic: triangle `cap` while splitting edges (100-250000)")
	fs.BoolVar(&iso.RecomputeNormals, "recalc-normals", iso.RecomputeNormals, "-mode isotropic: recompute smooth normals after remeshing")
	fs.IntVar(&oct.Depth, "octree-depth", oct.Depth, fmt.Sprintf("-mode blocks, smooth or sharp: octree `depth`, 2^depth cells along each axis (1-%d)", remeshOctreeMaxDepth))
	fs.Float64Var(&oct.Scale, "octree-scale", oct.Scale, fmt.Sprintf("-mode blocks, smooth or sharp: the input's largest extent over the octree's `fraction` (above 0, at most %g)", remeshOctreeMaxScale))
	fs.Float64Var(&oct.RemoveDisconnected, "remove-disconnected", 0, "-mode blocks, smooth or sharp: drop each piece whose face count plus one is below this `fraction` of the largest piece's (0-1, 0 keeps every piece, 1 only the largest as Blender's default)")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-remeshed.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("remesh takes one input mesh or scene file, got %d arguments", len(args))
		}
		inputPath := args[0]

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		resSet := set["resolution"]
		mode = strings.ToLower(strings.TrimSpace(mode))
		isotropic := mode == "isotropic"
		_, octree := remeshOctreeModes[mode]
		for _, group := range []struct {
			flags []string
			on    bool
			need  string
		}{
			{remeshIsotropicFlags, isotropic, "-mode isotropic"},
			{remeshVoxelFlags, mode == "voxel", "-mode voxel"},
			{remeshOctreeFlags, octree, "-mode blocks, smooth or sharp"},
		} {
			for _, name := range group.flags {
				if set[name] && !group.on {
					return clicore.Usagef("-%s needs %s", name, group.need)
				}
			}
		}
		switch {
		case mode == "voxel":
		case octree:
			oct.Mode = mode
			if err := oct.validate(func(f string) string { return "-" + f }); err != nil {
				return clicore.Usagef("%v", err)
			}
		case isotropic:
			if math.IsNaN(iso.TargetEdge) || math.IsInf(iso.TargetEdge, 0) || iso.TargetEdge < 0 {
				return clicore.Usagef("-target-edge must be finite and >= 0, got %v", iso.TargetEdge)
			}
			if iso.Iterations < 1 || iso.Iterations > 12 {
				return clicore.Usagef("-iterations must be between 1 and 12, got %d", iso.Iterations)
			}
			if math.IsNaN(iso.Smooth) || math.IsInf(iso.Smooth, 0) || iso.Smooth < 0 || iso.Smooth > 0.8 {
				return clicore.Usagef("-relax must be between 0 and 0.8, got %v", iso.Smooth)
			}
			if iso.MaxTriangles < 100 || iso.MaxTriangles > 250000 {
				return clicore.Usagef("-max-tris must be between 100 and 250000, got %d", iso.MaxTriangles)
			}
		default:
			return clicore.Usagef("-mode must be voxel, isotropic, blocks, smooth or sharp, got %q", mode)
		}
		if math.IsNaN(voxelSize) || math.IsInf(voxelSize, 0) || voxelSize < 0 {
			return clicore.Usagef("-voxel-size must be non-negative, got %v", voxelSize)
		}
		if resSet && voxelSize > 0 {
			return clicore.Usagef("-resolution and -voxel-size are mutually exclusive")
		}
		if voxelSize == 0 && (resolution < scenesculpt.SculptMinResolution || resolution > scenesculpt.SculptMaxResolution) {
			return clicore.Usagef("-resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, resolution)
		}
		if smooth < 0 || smooth > scenemesh.RemeshMaxSmooth {
			return clicore.Usagef("-smooth must be between 0 and %d, got %d", scenemesh.RemeshMaxSmooth, smooth)
		}
		if targetTris < 0 {
			return clicore.Usagef("-target-tris must be non-negative, got %d", targetTris)
		}

		stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
		if !clicore.IsMeshModel(inputPath) {
			stem = clicore.SceneBase(inputPath)
		}
		stem = clicore.SanitizeFilePart(stem)
		if out == "" {
			out = filepath.Join("out", stem+"-remeshed.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}
		if quads {
			switch {
			case isotropic || targetTris > 0 || unwrapUV:
				return clicore.Usagef("-quads keeps the faces of the voxel grid or octree and excludes -mode isotropic, -target-tris and -unwrap-uv")
			case !slices.Contains([]string{"obj", "fbx", "usda", "usdc", "usdz"}, format):
				return clicore.Usagef("-quads needs an -o ending in .obj, .fbx, .usda, .usdc or .usdz, got %q", out)
			}
		}

		doc := RemeshResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "remesh"},
			Input:      inputPath,
			Format:     format,
			Mode:       mode,
		}

		srcScene, ds, err := climesh.LoadMeshInput(inputPath)
		if err != nil && srcScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || srcScene == nil || srcScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if isotropic {
			return remeshIsotropic(a, asJSON, &doc, srcScene, iso, inputPath, out, format, stem, *fbxSmoothing)
		}

		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ModelRig(srcScene.Built).Dropped(inputPath, "remesh -mode "+mode, "-mode isotropic keeps skins and clips")...)
		doc.Diagnostics = append(doc.Diagnostics, clibakemaps.HiddenDropped(srcScene, inputPath, "remesh -mode "+mode)...)
		opts := scenemesh.RemeshOptions{
			Name:            stem,
			Resolution:      resolution,
			VoxelSize:       voxelSize,
			Sharp:           sharp,
			Smooth:          smooth,
			TargetTriangles: targetTris,
			ProjectDetails:  projectDetails,
			UnwrapUV:        unwrapUV,
		}
		if voxelSize > 0 {
			opts.Resolution = 0
		}

		var remeshed *sceneclothedit1.Scene
		var rep scenemesh.RemeshReport
		if octree {
			oct.Name = stem
			remeshed, rep, err = remeshOctreeBuilt(srcScene.Built, oct)
			doc.OctreeDepth, doc.OctreeScale = oct.Depth, oct.Scale
		} else {
			remeshed, rep, err = sceneperf.RemeshBuilt(srcScene.Built, opts)
		}
		if err != nil {
			return err
		}

		solid := sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem}
		if quads {
			solid.Quads = map[*scenemodel.Part]int{&remeshed.Built.Drawables[0].Parts[0]: rep.Quads}
			doc.Quads = rep.Quads
		}
		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			outBytes, err = sceneexportglb.EncodeGLBFull(remeshed.Built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(remeshed.Built, format, inputPath, out, solid)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.BeforeVertices = rep.BeforeVertices
		doc.BeforeTriangles = rep.BeforeTriangles
		doc.Vertices = rep.Vertices
		doc.Triangles = rep.Triangles
		doc.Resolution = rep.Resolution
		doc.VoxelSize = clispatial.Sig6(rep.VoxelSize)
		doc.Sharp = rep.Sharp
		doc.FeatureVertices = rep.FeatureVertices
		doc.Smooth = rep.Smooth
		doc.TargetTriangles = rep.TargetTriangles
		doc.Watertight = rep.Watertight
		doc.BoundaryEdges = rep.BoundaryEdges
		doc.NonManifoldEdges = rep.NonManifoldEdges
		doc.ProjectedAttrs = rep.ProjectedAttrs
		doc.UVCharts = rep.UVCharts
		doc.Bounds = scenecore4.Box{
			Min: scenecore2.Vec{clispatial.R6(rep.Bounds.Min[0]), clispatial.R6(rep.Bounds.Min[1]), clispatial.R6(rep.Bounds.Min[2])},
			Max: scenecore2.Vec{clispatial.R6(rep.Bounds.Max[0]), clispatial.R6(rep.Bounds.Max[1]), clispatial.R6(rep.Bounds.Max[2])},
		}

		if !asJSON {
			cell := "voxel"
			if octree {
				cell = "octree cell"
			}
			fmt.Fprintf(a.Stdout, "%s (%d -> %d triangles, %d vertices, %s %.4g m, watertight=%v, %d bytes)\n",
				out, doc.BeforeTriangles, doc.Triangles, doc.Vertices, cell, doc.VoxelSize, doc.Watertight, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// remeshIsotropic runs -mode isotropic: it evens out the edge lengths of src's visible parts in place, keeping their materials, skins and animations, writes them to out and fills doc.
func remeshIsotropic(a *cliassemble2.App, asJSON bool, doc *RemeshResult, src *sceneclothedit1.Scene, opts authormeshchair.MeshRemeshOptions, inputPath, out, format, stem string, fbxSmoothing scenefbx.FBXSmoothing) error {
	rep, err := authormeshchair.RemeshMeshBuilt(src.Built, opts)
	if err != nil {
		return err
	}

	var outBytes []byte
	var sidecars []sceneexportmesh.MeshFile
	switch format {
	case "glb":
		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(src.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}
		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(src.Built, modelAnims, inputPath, "remesh")...)
		outBytes, _, err = sceneexportglb.ExportGLB(src.Built, modelAnims)
		if err != nil {
			return err
		}
	default:
		var eds []diag.Diagnostic
		outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(src.Built, format, inputPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: fbxSmoothing, Name: stem})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, eds...)
		diag.Sort(doc.Diagnostics)
		if diag.HasErrors(eds) {
			return a.Finish(asJSON, doc, &doc.JSONResult)
		}
	}

	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return err
	}
	if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
		return err
	}

	for _, d := range src.Built.Drawables {
		for _, p := range d.Parts {
			boundary, nonManifold := scenemesh.CountWeldedOpenEdges(p.Mesh)
			doc.BoundaryEdges += boundary
			doc.NonManifoldEdges += nonManifold
		}
	}
	doc.File = out
	doc.Bytes = len(outBytes)
	doc.BeforeVertices = rep.VerticesBefore
	doc.BeforeTriangles = rep.TrianglesBefore
	doc.Vertices = rep.VerticesAfter
	doc.Triangles = rep.TrianglesAfter
	doc.Watertight = doc.BoundaryEdges == 0 && doc.NonManifoldEdges == 0
	doc.Bounds = scenecore4.Box{
		Min: scenecore2.Vec{clispatial.R6(rep.BoundsMin[0]), clispatial.R6(rep.BoundsMin[1]), clispatial.R6(rep.BoundsMin[2])},
		Max: scenecore2.Vec{clispatial.R6(rep.BoundsMax[0]), clispatial.R6(rep.BoundsMax[1]), clispatial.R6(rep.BoundsMax[2])},
	}
	doc.Isotropic = &rep

	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%d -> %d triangles, %d vertices, target edge %.4g m, mean edge %.4g -> %.4g m, %d split, %d collapsed, %d flipped, %d bytes)\n",
			out, doc.BeforeTriangles, doc.Triangles, doc.Vertices, rep.TargetEdge, rep.MeanEdgeBefore, rep.MeanEdgeAfter, rep.EdgesSplit, rep.EdgesCollapsed, rep.EdgesFlipped, doc.Bytes)
	}
	return a.Finish(asJSON, doc, &doc.JSONResult)
}
