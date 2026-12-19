package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var smoothCommand = &command{
	name:    "smooth",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Smooth meshes with Blender-style Taubin, Laplacian, or HC volume-preserving filters, or sharpen their detail, without shrinking silhouettes or cracking UV seams",
	define:  defineSmooth,
}

type smoothResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.SmoothReport
}

func defineSmooth(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		modeStr        string
		iterations     int
		factor         float64
		alpha          float64
		beta           float64
		pinBoundaries  bool
		preserveVolume bool
		axesStr        string
		recalcNormals  bool
		hardAngle      float64
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-smooth.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.StringVar(&modeStr, "mode", string(authorseamrepair.SmoothTaubin), "smoothing `algorithm`: taubin (volume-preserving lambda/mu), laplacian (cotangent-weighted), hc (Vollmer-Mencl-Muller corrective smooth), or sharpen (the inverse: exaggerate detail away from a Taubin low-pass by -factor)")
	fs.IntVar(&iterations, "iterations", authorseamrepair.DefaultSmoothIterations, fmt.Sprintf("smoothing `iterations` (1-%d)", authorseamrepair.MaxSmoothIterations))
	fs.Float64Var(&factor, "factor", authorseamrepair.DefaultSmoothFactor, "smoothing strength `factor` in [0, 1]")
	fs.Float64Var(&alpha, "alpha", authorseamrepair.DefaultSmoothAlpha, "original-position anchor `weight` in [0, 1] for -mode hc")
	fs.Float64Var(&beta, "beta", authorseamrepair.DefaultSmoothBeta, "volume push-back `weight` in [0, 1] for -mode hc")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", true, "lock open mesh boundary vertices so tile borders and hems stay exact")
	fs.BoolVar(&preserveVolume, "preserve-volume", false, "apply global post-pass volume restoration scaling around centroid for closed shells")
	fs.StringVar(&axesStr, "axes", "xyz", "subset of `xyz` axes to allow vertex movement along (e.g. y for terrain height smoothing)")
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute smooth/hard-angle unit normals and glTF tangents after smoothing")
	fs.Float64Var(&hardAngle, "hard-angle", authorseamrepair.DefaultSmoothHardAngleDeg, "crease angle threshold in `degrees` (0-180) when recalculating normals")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("smooth takes one model or scene file, got %d arguments", len(args))
		}
		mode, err := authorseamrepair.ParseSmoothMode(modeStr)
		if err != nil {
			return usagef("-mode: %v", err)
		}
		if iterations < 1 || iterations > authorseamrepair.MaxSmoothIterations {
			return usagef("-iterations must be between 1 and %d, got %d", authorseamrepair.MaxSmoothIterations, iterations)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
			return usagef("-factor must be in [0, 1], got %v", factor)
		}
		if math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha < 0 || alpha > 1 {
			return usagef("-alpha must be in [0, 1], got %v", alpha)
		}
		if math.IsNaN(beta) || math.IsInf(beta, 0) || beta < 0 || beta > 1 {
			return usagef("-beta must be in [0, 1], got %v", beta)
		}
		if _, _, err := authorseamrepair.ParseSmoothAxes(axesStr); err != nil {
			return usagef("-axes: %v", err)
		}
		if math.IsNaN(hardAngle) || math.IsInf(hardAngle, 0) || hardAngle < 0 || hardAngle > 180 {
			return usagef("-hard-angle must be in [0, 180], got %v", hardAngle)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-smooth.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := smoothResult{
			result: result{Version: jsonVersion, Command: "smooth"},
			Input:  inPath,
			Format: format,
		}

		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := authorseamrepair.SmoothBuilt(sc.Built, authorseamrepair.SmoothOptions{
			Mode:           mode,
			Iterations:     iterations,
			Factor:         factor,
			FactorSet:      true,
			Alpha:          alpha,
			AlphaSet:       true,
			Beta:           beta,
			BetaSet:        true,
			PinBoundaries:  pinBoundaries,
			PreserveVolume: preserveVolume,
			Axes:           axesStr,
			RecalcNormals:  recalcNormals,
			HardAngleDeg:   hardAngle,
			HardAngleSet:   true,
		})
		if err != nil {
			return err
		}
		doc.SmoothReport = rep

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
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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

		if !asJSON {
			fmt.Fprintf(a.stdout,
				"%s (mode=%s iters=%d factor=%.2f verts=%d moved=%d pinned=%d max-disp=%.4fm mean-disp=%.4fm, %d bytes)\n",
				out, rep.Mode, rep.Iterations, rep.Factor, rep.VerticesTotal, rep.VerticesMoved, rep.BoundaryVerticesPinned, rep.MaxDisplacement, rep.MeanDisplacement, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
