package cliassemble3

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var CastCommand = &cliassemble2.Command{
	Name:    "cast",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Project or morph meshes toward a sphere, cylinder, or cuboid with Blender-style factor, radius, limit-radius, and axis controls",
	Define:  defineCast,
}

type CastResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.CastReport
	// GroundOffsetY is how far -keep-grounded moved the result along Y, in metres.
	GroundOffsetY float64 `json:"groundOffsetY,omitempty"`
}

func defineCast(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		shapeStr      string
		factor        float64
		radius        float64
		limitRadius   float64
		axisStr       string
		axesStr       string
		centerStr     string
		recalcNormals bool
		hardAngle     float64
		limitsStr     string
		limitAxisStr  string
		keepGrounded  bool
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-cast.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&shapeStr, "shape", string(authorseamrepair.CastSphere), "target cast `shape`: sphere, cylinder, or cuboid")
	fs.Float64Var(&factor, "factor", authorseamrepair.DefaultCastFactor, "blend `factor` toward target shape (supports negative and >1 overshoot values)")
	fs.Float64Var(&radius, "radius", 0, "target shape `radius` or cuboid half-extent in metres (0 = auto mean vertex distance from center)")
	fs.Float64Var(&limitRadius, "limit-radius", 0, "maximum distance from center in `metres` for vertices to be affected (0 = unlimited)")
	fs.StringVar(&axisStr, "axis", string(authorseamrepair.CastAxisY), "cylinder `axis` for -shape cylinder: x, y, or z")
	fs.StringVar(&axesStr, "axes", "xyz", "subset of `xyz` axes to allow vertex deformation along")
	fs.StringVar(&centerStr, "center", "bounds", "cast `center`: bounds (the mesh bounding-box centre), centroid (the mean of its distinct vertex positions), origin, or an x,y,z point in metres")
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute smooth/hard-angle unit normals and glTF tangents after deformation")
	fs.Float64Var(&hardAngle, "hard-angle", authorseamrepair.DefaultCastHardAngleDeg, "crease angle threshold in `degrees` (0-180) when recalculating normals")
	fs.StringVar(&limitsStr, "limits", "0,1", "normalized `min,max` span in [0, 1] along -limit-axis of the vertices to cast; the others stay put")
	fs.StringVar(&limitAxisStr, "limit-axis", "y", "`axis` of -limits: x, y or z")
	fs.BoolVar(&keepGrounded, "keep-grounded", false, "move the result along Y so its lowest vertex is back at the height the lowest vertex had")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("cast takes one model or scene file, got %d arguments", len(args))
		}
		shape, err := authorseamrepair.ParseCastShape(shapeStr)
		if err != nil {
			return clicore.Usagef("-shape: %v", err)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) {
			return clicore.Usagef("-factor must be a finite number, got %v", factor)
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < 0 {
			return clicore.Usagef("-radius must be >= 0, got %v", radius)
		}
		if math.IsNaN(limitRadius) || math.IsInf(limitRadius, 0) || limitRadius < 0 {
			return clicore.Usagef("-limit-radius must be >= 0, got %v", limitRadius)
		}
		axis, err := authorseamrepair.ParseCastAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		if _, _, err := authorseamrepair.ParseCastAxes(axesStr); err != nil {
			return clicore.Usagef("-axes: %v", err)
		}
		center, centerSet, centroid, err := authorseamrepair.ParseCastCenter(centerStr)
		if err != nil {
			return clicore.Usagef("-center: %v", err)
		}
		if math.IsNaN(hardAngle) || math.IsInf(hardAngle, 0) || hardAngle < 0 || hardAngle > 180 {
			return clicore.Usagef("-hard-angle must be in [0, 180], got %v", hardAngle)
		}
		span, err := authorcore.ParseAxisSpan(limitAxisStr, limitsStr)
		if err != nil {
			return clicore.Usagef("-limits and -limit-axis: %v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-cast.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := CastResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cast"},
			Input:      inPath,
			Format:     format,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		floorY, grounded := authorseamrepair.BuiltMinY(sc.Built)
		rep, err := authorseamrepair.CastBuilt(sc.Built, authorseamrepair.CastOptions{
			Shape:         shape,
			Factor:        factor,
			FactorSet:     true,
			Radius:        radius,
			LimitRadius:   limitRadius,
			Axis:          axis,
			Axes:          axesStr,
			Center:        center,
			CenterSet:     centerSet,
			Centroid:      centroid,
			RecalcNormals: recalcNormals,
			HardAngleDeg:  hardAngle,
			HardAngleSet:  true,
			Span:          span,
		})
		if err != nil {
			return err
		}
		doc.CastReport = rep
		if keepGrounded && grounded {
			doc.GroundOffsetY = authorseamrepair.GroundBuilt(sc.Built, floorY)
			doc.Bounds.Min[1] += doc.GroundOffsetY
			doc.Bounds.Max[1] += doc.GroundOffsetY
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (shape=%s factor=%.2f radius=%.4fm verts=%d moved=%d max-disp=%.4fm mean-disp=%.4fm, %d bytes)\n",
				out, rep.Shape, rep.Factor, rep.TargetRadius, rep.VerticesTotal, rep.VerticesMoved, rep.MaxDisplacement, rep.MeanDisplacement, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
