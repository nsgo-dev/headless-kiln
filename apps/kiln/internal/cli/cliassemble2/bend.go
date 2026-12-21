package cliassemble2

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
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

var BendCommand = &Command{
	Name:    "bend",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Deform meshes with a Blender Simple Deform modifier (bend, twist, taper, or stretch) with axis limits, axis locks, progression curves, and normal recomputation",
	Define:  defineBend,
}

type BendResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.BendReport
}

func defineBend(a *App, fs *flag.FlagSet) func(args []string) error {
	var (
		modeStr       string
		axisStr       string
		bendAxisStr   string
		curveStr      string
		pivotStr      string
		angleDeg      float64
		factor        float64
		limitsStr     string
		lockX         bool
		lockY         bool
		lockZ         bool
		recalcNormals bool
		hardAngleDeg  float64
		out           string
		asJSON        bool
	)
	fs.StringVar(&modeStr, "mode", string(authorseamrepair.BendModeBend), "Simple Deform `mode`: bend, twist, taper or stretch")
	fs.StringVar(&axisStr, "axis", string(authorseamrepair.BendAxisY), "primary deformation `axis`: y, x or z")
	fs.StringVar(&bendAxisStr, "bend-axis", "", "transverse `axis` the mesh curves toward in -mode bend: x, y or z, other than -axis (default x, or y for -axis x)")
	fs.StringVar(&curveStr, "curve", string(authorseamrepair.BendCurveLinear), "progression `curve` of -mode twist and taper along the span: linear, smooth, quadratic or bulge")
	fs.StringVar(&pivotStr, "pivot", string(authorseamrepair.BendPivotCenter), "transverse `centre` to bend, twist and scale around: center (bounding box) or origin (world)")
	fs.Float64Var(&angleDeg, "angle", authorseamrepair.DefaultBendAngleDeg, "total bend or twist `angle` in degrees (used by bend and twist)")
	fs.Float64Var(&factor, "factor", authorseamrepair.DefaultBendFactor, "deformation `factor` (used by taper and stretch)")
	fs.StringVar(&limitsStr, "limits", "0,1", "normalized `min,max` span in [0, 1] along -axis to clamp deformation")
	fs.BoolVar(&lockX, "lock-x", false, "lock X-axis scaling during taper and stretch")
	fs.BoolVar(&lockY, "lock-y", false, "lock Y-axis scaling during taper and stretch")
	fs.BoolVar(&lockZ, "lock-z", false, "lock Z-axis scaling during taper and stretch")
	fs.BoolVar(&recalcNormals, "recalc-normals", true, "recompute unit normals and glTF tangents after deformation")
	fs.Float64Var(&hardAngleDeg, "hard-angle", authorseamrepair.DefaultBendHardAngleDeg, "dihedral crease angle threshold in `degrees` (0-180) for -recalc-normals")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-bend.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("bend takes one model or scene file, got %d arguments", len(args))
		}

		mode, err := authorseamrepair.ParseBendMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		axis, err := authorseamrepair.ParseBendAxis(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		var bendAxis authorseamrepair.BendAxis
		if strings.TrimSpace(bendAxisStr) != "" {
			if bendAxis, err = authorseamrepair.ParseBendAxis(bendAxisStr); err != nil {
				return clicore.Usagef("-bend-axis: %v", err)
			}
			if mode != authorseamrepair.BendModeBend {
				return clicore.Usagef("-bend-axis applies to -mode bend, not %s", mode)
			}
			if bendAxis == axis {
				return clicore.Usagef("-bend-axis %s must differ from -axis %s", bendAxis, axis)
			}
		}
		curve, err := authorseamrepair.ParseBendCurve(curveStr)
		if err != nil {
			return clicore.Usagef("-curve: %v", err)
		}
		if curve != authorseamrepair.BendCurveLinear && mode != authorseamrepair.BendModeTwist && mode != authorseamrepair.BendModeTaper {
			return clicore.Usagef("-curve %s applies to -mode twist and taper, not %s", curve, mode)
		}
		pivot, err := authorseamrepair.ParseBendPivot(pivotStr)
		if err != nil {
			return clicore.Usagef("-pivot: %v", err)
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) {
			return clicore.Usagef("-angle must be finite, got %v", angleDeg)
		}
		if math.IsNaN(factor) || math.IsInf(factor, 0) {
			return clicore.Usagef("-factor must be finite, got %v", factor)
		}
		limits, err := authorseamrepair.ParseBendLimits(limitsStr)
		if err != nil {
			return clicore.Usagef("-limits: %v", err)
		}
		if math.IsNaN(hardAngleDeg) || math.IsInf(hardAngleDeg, 0) || hardAngleDeg < 0 || hardAngleDeg > 180 {
			return clicore.Usagef("-hard-angle must be in [0, 180], got %v", hardAngleDeg)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-bend.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := BendResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "bend"},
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

		rep, err := authorseamrepair.BendBuilt(sc.Built, authorseamrepair.BendOptions{
			Mode:             mode,
			Axis:             axis,
			BendAxis:         bendAxis,
			Curve:            curve,
			Pivot:            pivot,
			AngleDeg:         angleDeg,
			AngleSet:         true,
			Factor:           factor,
			FactorSet:        true,
			LimitMin:         limits[0],
			LimitMax:         limits[1],
			LimitsSet:        true,
			LockX:            lockX,
			LockY:            lockY,
			LockZ:            lockZ,
			RecalcNormals:    recalcNormals,
			RecalcNormalsSet: true,
			HardAngleDeg:     hardAngleDeg,
			HardAngleSet:     true,
		})
		if err != nil {
			return err
		}
		doc.BendReport = rep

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
				"%s (mode=%s axis=%s angle=%.2fdeg factor=%.3f limits=[%.2f,%.2f] moved=%d/%d, %d bytes)\n",
				out, rep.Mode, rep.Axis, rep.AngleDeg, rep.Factor, rep.LimitMin, rep.LimitMax, rep.VerticesMoved, rep.VerticesTotal, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
