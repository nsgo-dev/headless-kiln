package climatops

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var MaskextractCommand = &cliassemble2.Command{
	Name:    "maskextract",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Extract a masked region of a sculpt as a new mesh, smoothing its border and solidifying it into a closed shell (Blender Mask Extract)",
	Define:  defineMaskExtract,
}

type MaskextractResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	Mask     string   `json:"mask"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authornormal.MaskExtractReport
}

func defineMaskExtract(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := authornormal.MaskExtractOptions{}
	var (
		mask   string
		out    string
		asJSON bool
	)
	fs.StringVar(&mask, "mask", "", "mask `channel`: joint:<name> (that joint's skin weights), color:r|g|b|a (a COLOR_0 channel, such as one kiln vcolor baked from curvature or AO), box:x0,y0,z0,x1,y1,z1 or sphere:x,y,z,r in world units (required)")
	fs.Float64Var(&opts.Threshold, "threshold", authornormal.DefaultMaskExtractThreshold, "mask `value` in [0, 1] every vertex of a face must reach for the face to be extracted")
	fs.BoolVar(&opts.Invert, "invert", false, "extract the unmasked region instead (1 - w)")
	fs.IntVar(&opts.Smooth, "smooth", authornormal.DefaultMaskExtractSmooth, "relaxation `passes` (0-100) along the extracted border, removing the staircase the mesh edges leave")
	fs.Float64Var(&opts.Thickness, "thickness", authornormal.DefaultMaskExtractThickness, "shell thickness in `metres`; 0 keeps the region as an open surface")
	fs.Float64Var(&opts.Offset, "offset", authornormal.DefaultMaskExtractOffset, "shell placement `f` in [-1, 1]: +1 over the source surface, -1 under it, 0 centred")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-maskextract.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("maskextract takes one model or scene file, got %d arguments", len(args))
		}
		mask = strings.TrimSpace(mask)
		if mask == "" {
			return clicore.Usagef("-mask is required")
		}
		var region *scenecore5.MaskSpec
		switch kind, _, _ := strings.Cut(mask, ":"); strings.ToLower(kind) {
		case "joint", "color":
			if err := authormeshchair.ParseMeshDeformVGroup(mask); err != nil {
				return clicore.Usagef("-mask %q must be joint:<name> or color:r|g|b|a", mask)
			}
		case "box", "sphere":
			m, err := parseLaplacianRegion(mask, nil)
			if err != nil {
				return clicore.Usagef("-mask %q: %v", mask, err)
			}
			region = &m
		default:
			return clicore.Usagef("-mask %q must be joint:<name>, color:r|g|b|a, box:... or sphere:...", mask)
		}
		if math.IsNaN(opts.Threshold) || opts.Threshold < 0 || opts.Threshold > 1 {
			return clicore.Usagef("-threshold must be in [0, 1], got %v", opts.Threshold)
		}
		if opts.Smooth < 0 || opts.Smooth > 100 {
			return clicore.Usagef("-smooth must be in [0, 100], got %d", opts.Smooth)
		}
		if math.IsNaN(opts.Thickness) || math.IsInf(opts.Thickness, 0) || opts.Thickness < 0 {
			return clicore.Usagef("-thickness must be >= 0, got %v", opts.Thickness)
		}
		if math.IsNaN(opts.Offset) || opts.Offset < -1 || opts.Offset > 1 {
			return clicore.Usagef("-offset must be in [-1, 1], got %v", opts.Offset)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-maskextract.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := MaskextractResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "maskextract"},
			Input:      inPath,
			Mask:       mask,
			Format:     format,
		}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if region != nil {
			if opts.Weights, err = maskextractRegionWeights(sc.Built, *region); err != nil {
				return fail(fmt.Errorf("-mask: %w", err))
			}
		} else if opts.Weights, err = sceneclothproxy.VertexChannelWeights(sc.Built, mask); err != nil {
			return fail(fmt.Errorf("-mask: %w", err))
		}

		rep, err := authornormal.MaskExtractBuilt(sc.Built, opts)
		if err != nil {
			return fail(err)
		}
		doc.MaskExtractReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "maskextract")...)
			if outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims); err != nil {
				return fail(err)
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return fail(err)
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return fail(err)
		}
		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (extracted %d/%d tris, %d border edges, %d rim quads, tris %d, thickness %.4g m, %d bytes)\n",
				out, rep.TrianglesExtracted, rep.TrianglesBefore, rep.BorderEdges, rep.RimQuads, rep.TrianglesAfter, rep.Thickness, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// maskextractRegionWeights evaluates a box or sphere region on the world-space vertices of every visible part of b.
func maskextractRegionWeights(b *scenemodel.Built, spec scenecore5.MaskSpec) (map[*scenemodel.Part][]float64, error) {
	out := map[*scenemodel.Part][]float64{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			world := make([]math3d.Vec3, len(p.Mesh.Positions))
			for i, v := range p.Mesh.Positions {
				world[i] = wm.TransformPoint(v)
			}
			w, err := sceneclothproxy.EvaluateVertexMask(render3d.Mesh{Positions: world, Indices: p.Mesh.Indices}, math3d.AABB{}, spec)
			if err != nil {
				return nil, err
			}
			out[p] = w
		}
	}
	return out, nil
}
