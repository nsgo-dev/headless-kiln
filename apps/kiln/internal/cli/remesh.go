package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenesculpt"
)

var remeshCommand = &command{
	name:    "remesh",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Rebuild a triangle mesh as a clean watertight uniform-density surface via voxel or sharp SDF remeshing",
	define:  defineRemesh,
}

type remeshResult struct {
	result
	Input            string         `json:"input"`
	File             string         `json:"file,omitempty"`
	Sidecars         []string       `json:"sidecars,omitempty"`
	Format           string         `json:"format,omitempty"`
	Bytes            int            `json:"bytes,omitempty"`
	BeforeVertices   int            `json:"beforeVertices"`
	BeforeTriangles  int            `json:"beforeTriangles"`
	Vertices         int            `json:"vertices"`
	Triangles        int            `json:"triangles"`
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
}

func defineRemesh(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		resolution     int
		voxelSize      float64
		sharp          bool
		smooth         int
		targetTris     int
		projectDetails bool
		unwrapUV       bool
		out            string
		asJSON         bool
	)
	fs.IntVar(&resolution, "resolution", scenemesh.RemeshDefaultResolution, fmt.Sprintf("voxel grid resolution `cells` along the longest axis (%d-%d); excludes -voxel-size", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution))
	fs.Float64Var(&voxelSize, "voxel-size", 0, "target voxel cell size in `metres` (overrides -resolution when > 0)")
	fs.BoolVar(&sharp, "sharp", false, "preserve sharp creases and corners via dual-contouring QEF placement and split normals")
	fs.IntVar(&smooth, "smooth", 2, fmt.Sprintf("Taubin volume-preserving smoothing iterations `N` (0-%d)", scenemesh.RemeshMaxSmooth))
	fs.IntVar(&targetTris, "target-tris", 0, "optional post-remesh QEM decimation target triangle budget `N` (0 disables)")
	fs.BoolVar(&projectDetails, "project-details", false, "re-project vertex normals and vertex colours (when present) from the original mesh onto the remeshed topology")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate clean non-overlapping UV charts after remeshing")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-remeshed.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("remesh takes one input mesh or scene file, got %d arguments", len(args))
		}
		inputPath := args[0]

		resSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "resolution" {
				resSet = true
			}
		})
		if math.IsNaN(voxelSize) || math.IsInf(voxelSize, 0) || voxelSize < 0 {
			return usagef("-voxel-size must be non-negative, got %v", voxelSize)
		}
		if resSet && voxelSize > 0 {
			return usagef("-resolution and -voxel-size are mutually exclusive")
		}
		if voxelSize == 0 && (resolution < scenesculpt.SculptMinResolution || resolution > scenesculpt.SculptMaxResolution) {
			return usagef("-resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, resolution)
		}
		if smooth < 0 || smooth > scenemesh.RemeshMaxSmooth {
			return usagef("-smooth must be between 0 and %d, got %d", scenemesh.RemeshMaxSmooth, smooth)
		}
		if targetTris < 0 {
			return usagef("-target-tris must be non-negative, got %d", targetTris)
		}

		stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
		if !isMeshModel(inputPath) {
			stem = sceneBase(inputPath)
		}
		stem = sanitizeFilePart(stem)
		if out == "" {
			out = filepath.Join("out", stem+"-remeshed.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := remeshResult{
			result: result{Version: jsonVersion, Command: "remesh"},
			Input:  inputPath,
			Format: format,
		}

		srcScene, ds, err := loadMeshInput(inputPath)
		if err != nil && srcScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || srcScene == nil || srcScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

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

		remeshed, rep, err := sceneperf.RemeshBuilt(srcScene.Built, opts)
		if err != nil {
			return err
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
			outBytes, _, sidecars, eds, err = encodeMeshFile(remeshed.Built, format, inputPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)
		doc.BeforeVertices = rep.BeforeVertices
		doc.BeforeTriangles = rep.BeforeTriangles
		doc.Vertices = rep.Vertices
		doc.Triangles = rep.Triangles
		doc.Resolution = rep.Resolution
		doc.VoxelSize = sig6(rep.VoxelSize)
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
			Min: scenecore2.Vec{r6(rep.Bounds.Min[0]), r6(rep.Bounds.Min[1]), r6(rep.Bounds.Min[2])},
			Max: scenecore2.Vec{r6(rep.Bounds.Max[0]), r6(rep.Bounds.Max[1]), r6(rep.Bounds.Max[2])},
		}

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d -> %d triangles, %d vertices, voxel %.4g m, watertight=%v, %d bytes)\n",
				out, doc.BeforeTriangles, doc.Triangles, doc.Vertices, doc.VoxelSize, doc.Watertight, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
