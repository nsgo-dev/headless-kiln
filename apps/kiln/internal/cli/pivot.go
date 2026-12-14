package cli

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var pivotCommand = &command{
	name:    "pivot",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Set model origin/pivot, bake node transforms into vertices and snap vertices to a modular grid",
	define:  definePivot,
}

type pivotResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scene.PivotReport
}

func definePivot(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		originStr       string
		cursorStr       string
		applyTransforms bool
		snapGrid        float64
		out             string
		asJSON          bool
	)
	fs.StringVar(&originStr, "origin", "", "origin `mode` moved to world (0, 0, 0): bounds-center, bottom-center, top-center, mass-center or cursor")
	fs.StringVar(&cursorStr, "cursor", "", "world-space point `x,y,z` moved to (0, 0, 0) when -origin cursor is set")
	fs.BoolVar(&applyTransforms, "apply-transforms", false, "bake every drawable node's world translation, rotation and scale into its mesh vertices (with inverse-transpose normals and winding flip on negative determinant) and reset node transforms to identity")
	fs.Float64Var(&snapGrid, "snap-grid", 0, "quantize vertex coordinates to the nearest multiple of `step` (metres, > 0) and recompute normals")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-pivot.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("pivot takes one model or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		origin, err := scene.ParsePivotOrigin(originStr)
		if err != nil {
			return usagef("-origin: %v", err)
		}

		var cursor math3d.Vec3
		cursorTrim := strings.TrimSpace(cursorStr)
		if origin == scene.PivotOriginCursor {
			if cursorTrim == "" {
				return usagef("-origin cursor requires -cursor x,y,z")
			}
			cursor, err = parsePivotVec3(cursorTrim)
			if err != nil {
				return usagef("-cursor: %v", err)
			}
		} else if cursorTrim != "" {
			return usagef("-cursor requires -origin cursor")
		}

		if math.IsNaN(snapGrid) || math.IsInf(snapGrid, 0) || snapGrid < 0 {
			return usagef("-snap-grid must be finite and non-negative, got %v", snapGrid)
		}

		if origin == scene.PivotOriginNone && !applyTransforms && snapGrid == 0 {
			return usagef("pivot requires at least one of -origin, -apply-transforms or -snap-grid")
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-pivot.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := pivotResult{
			result: result{Version: jsonVersion, Command: "pivot"},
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

		rep, err := scene.ApplyPivot(sc.Built, scene.PivotOptions{
			Origin:          origin,
			Cursor:          cursor,
			ApplyTransforms: applyTransforms,
			SnapGrid:        snapGrid,
		})
		if err != nil {
			if me, ok := errors.AsType[*scene.MeshModifierError](err); ok {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeMeshModifierUnsupported,
					Stage:    diag.StageMesh,
					File:     inPath,
					Object:   me.Object,
					Message:  me.Error(),
				})
				return a.finish(asJSON, &doc, &doc.result)
			}
			return err
		}
		doc.PivotReport = rep

		var outBytes []byte
		var sidecars []scene.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			if !rep.TransformsBaked {
				clips, _ := scene.ModelClips(sc.Built, 30)
				for _, mc := range clips {
					modelAnims = append(modelAnims, mc.Animation)
				}
			}
			outBytes, _, err = scene.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(sc.Built, format, inPath, out, scene.SolidOptions{Name: stem})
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
		if err := media.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = writeMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (shift=[%g, %g, %g], baked=%v, snapped=%d/%d, %d bytes)\n",
				out, rep.PivotShift[0], rep.PivotShift[1], rep.PivotShift[2],
				rep.TransformsBaked, rep.SnappedVertices, rep.TotalVertices, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

func parsePivotVec3(s string) (math3d.Vec3, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return math3d.Vec3{}, fmt.Errorf("want x,y,z with three numbers, got %q", s)
	}
	var vals [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return math3d.Vec3{}, fmt.Errorf("want finite number for component %d, got %q", i+1, part)
		}
		vals[i] = v
	}
	return math3d.Vec3{X: float32(vals[0]), Y: float32(vals[1]), Z: float32(vals[2])}, nil
}
