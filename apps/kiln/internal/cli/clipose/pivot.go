package clipose

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

var PivotCommand = &cliassemble2.Command{
	Name:    "pivot",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Set a model's origin, size in metres, units and axes, always baking node transforms into the vertices except in a skinned or animated model written as .glb, .fbx, .dae, .usda or .usdz, which keeps its nodes, bones and clips",
	Define:  definePivot,
}

type PivotResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorsolidify.PivotReport
	OldBounds     *scenecore4.Box `json:"oldBounds,omitempty"`
	NewBounds     *scenecore4.Box `json:"newBounds,omitempty"`
	PivotShift    scenecore2.Vec  `json:"pivotShift"`
	TotalVertices int             `json:"totalVertices,omitempty"`
	// RigKept says the input's skins and clips were kept by transforming its nodes, keys and bind matrices instead of baking node transforms into vertices.
	RigKept bool `json:"rigKept,omitempty"`
}

func definePivot(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		originStr  string
		originYStr string
		scale      float64
		fitHeight  float64
		fitSize    float64
		fitAxisStr string
		fitBoxStr  string
		stretch    bool
		unitsStr   string
		rotateY    float64
		axisStr    string
		offsetStr  string
		cursorStr  string
		snapGrid   float64
		out        string
		asJSON     bool
	)
	fs.StringVar(&originStr, "origin", string(authorsolidify.PivotOriginBottomCenter), "origin `mode` moved to world (0, 0, 0): bottom-center, center, centroid, top-center, front-bottom, back-bottom, min-corner, max-corner, keep or cursor")
	fs.StringVar(&originYStr, "origin-y", "", "replace the height of the -origin point with the `level` bottom, center or top of the bounds, or keep to leave Y where it is")
	fs.Float64Var(&scale, "scale", 1.0, "uniform scale multiplier `factor` (> 0); cannot be combined with a -fit flag, which sets the scale")
	fs.Float64Var(&fitHeight, "fit-height", 0, "scale uniformly so total Y height equals target `metres` (> 0)")
	fs.Float64Var(&fitSize, "fit-size", 0, "scale uniformly so the -fit-axis extent equals target `metres` (> 0); cannot be combined with -fit-height")
	fs.StringVar(&fitAxisStr, "fit-axis", string(authorsolidify.PivotFitAxisMax), "extent `axis` -fit-size matches: max (the longest), x, y or z")
	fs.StringVar(&fitBoxStr, "fit-box", "", "scale uniformly to the largest size that fits inside a box of `x,y,z` metres (> 0); cannot be combined with -fit-height or -fit-size")
	fs.BoolVar(&stretch, "stretch", false, "scale each axis on its own so the model fills the -fit-box; a skinned or animated model cannot be stretched into a .glb, .fbx, .dae, .usda or .usdz")
	fs.StringVar(&unitsStr, "units", string(authorsolidify.PivotUnitsNone), "unit conversion `preset`, as kiln meshtransform takes: "+authorcore.UnitPresetNames())
	fs.Float64Var(&rotateY, "rotate-y", 0, "rotate mesh around the Y axis by `degrees` (e.g. 180 to flip -Z/+Z forward)")
	fs.StringVar(&axisStr, "axis-convert", "none", "coordinate-system or cardinal-turn `preset` applied before -rotate-y, as kiln meshtransform takes: "+authorcore.AxisConvertNames()+"; z-up-to-y-up turns raw Z-up Blender or CAD coordinates (x, y, z) to glTF Y-up (x, z, -y)")
	fs.StringVar(&offsetStr, "offset", "", "explicit translation `x,y,z` applied after -origin")
	fs.StringVar(&cursorStr, "cursor", "", "world-space point `x,y,z` moved to (0, 0, 0) when -origin cursor is set")
	fs.Float64Var(&snapGrid, "snap-grid", 0, "quantize vertex coordinates to the nearest multiple of `step` (metres, > 0) and recompute normals; kiln meshquantize -grid also picks the axes and rounding, sets texel steps and keeps rigs")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-pivot.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("pivot takes one model or scene file, got %d arguments", len(args))
		}
		inPath := args[0]

		origin, err := authorsolidify.ParsePivotOrigin(originStr)
		if err != nil {
			return clicore.Usagef("-origin: %v", err)
		}
		originY, err := authorsolidify.ParsePivotOriginY(originYStr)
		if err != nil {
			return clicore.Usagef("-origin-y: %v", err)
		}
		fitAxis, err := authorsolidify.ParsePivotFitAxis(fitAxisStr)
		if err != nil {
			return clicore.Usagef("-fit-axis: %v", err)
		}

		units, _, err := authorsolidify.ParsePivotUnits(unitsStr)
		if err != nil {
			return clicore.Usagef("-units: %v", err)
		}
		axisName, axisMatrix, err := authorcore.ParseAxisConvert(axisStr)
		if err != nil {
			return clicore.Usagef("-axis-convert: %v", err)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clicore.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if math.IsNaN(fitHeight) || math.IsInf(fitHeight, 0) || fitHeight < 0 {
			return clicore.Usagef("-fit-height must be finite and >= 0, got %v", fitHeight)
		}
		if math.IsNaN(fitSize) || math.IsInf(fitSize, 0) || fitSize < 0 {
			return clicore.Usagef("-fit-size must be finite and >= 0, got %v", fitSize)
		}
		if fitSize > 0 && fitHeight > 0 {
			return clicore.Usagef("-fit-size and -fit-height cannot be combined; -fit-height H is -fit-size H -fit-axis y")
		}
		var fitBox [3]float64
		if trimmed := strings.TrimSpace(fitBoxStr); trimmed != "" {
			if fitBox, err = parsePivotVec3(trimmed); err != nil {
				return clicore.Usagef("-fit-box: %v", err)
			}
			if fitBox[0] <= 0 || fitBox[1] <= 0 || fitBox[2] <= 0 {
				return clicore.Usagef("-fit-box sizes must be > 0, got %q", trimmed)
			}
			if fitSize > 0 || fitHeight > 0 {
				return clicore.Usagef("-fit-box cannot be combined with -fit-height or -fit-size")
			}
		} else if stretch {
			return clicore.Usagef("-stretch requires -fit-box")
		}
		if scale != 1 && (fitSize > 0 || fitHeight > 0 || fitBox != [3]float64{}) {
			return clicore.Usagef("-scale cannot be combined with -fit-height, -fit-size or -fit-box, which set the scale")
		}
		if fitSize == 0 && clicore.FlagSet(fs, "fit-axis") {
			return clicore.Usagef("-fit-axis requires -fit-size")
		}
		if math.IsNaN(rotateY) || math.IsInf(rotateY, 0) {
			return clicore.Usagef("-rotate-y must be finite, got %v", rotateY)
		}

		var offset [3]float64
		if offsetTrim := strings.TrimSpace(offsetStr); offsetTrim != "" {
			offset, err = parsePivotVec3(offsetTrim)
			if err != nil {
				return clicore.Usagef("-offset: %v", err)
			}
		}

		var cursor [3]float64
		cursorTrim := strings.TrimSpace(cursorStr)
		if origin == authorsolidify.PivotOriginCursor {
			if cursorTrim == "" {
				return clicore.Usagef("-origin cursor requires -cursor x,y,z")
			}
			cursor, err = parsePivotVec3(cursorTrim)
			if err != nil {
				return clicore.Usagef("-cursor: %v", err)
			}
		} else if cursorTrim != "" {
			return clicore.Usagef("-cursor requires -origin cursor")
		}

		if math.IsNaN(snapGrid) || math.IsInf(snapGrid, 0) || snapGrid < 0 {
			return clicore.Usagef("-snap-grid must be finite and non-negative, got %v", snapGrid)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-pivot.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := PivotResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "pivot"},
			Input:      inPath,
			Format:     format,
		}

		rig, err := pivotRig(inPath)
		if err != nil {
			return err
		}
		// A rig cannot be snapped or mirrored: a .glb made from a .glb refuses that, and any other pair of formats writes a static model with a warning.
		glbToGLB := format == "glb" && strings.EqualFold(filepath.Ext(inPath), ".glb")
		keepRig := rig != nil && (glbToGLB || sceneexportmesh.FormatKeepsSkins(format) && snapGrid == 0 && axisName != "flip-z")
		if keepRig && snapGrid > 0 {
			return clicore.Usagef("-snap-grid cannot snap %s without breaking it; snap a static copy, or drop -snap-grid", rig.Describe())
		}

		if rig != nil && stretch && sceneexportmesh.FormatKeepsSkins(format) {
			return clicore.Usagef("-stretch would break %s; fit it uniformly without -stretch, or rescale the rig with kiln pose rescale", rig.Describe())
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		lost := scenefbx.ModelRig(sc.Built)
		rep, err := authorsolidify.PivotBuilt(sc.Built, authorsolidify.PivotOptions{
			Origin:      origin,
			OriginY:     originY,
			Scale:       scale,
			FitHeight:   fitHeight,
			FitSize:     fitSize,
			FitAxis:     fitAxis,
			FitBox:      fitBox,
			Stretch:     stretch,
			Units:       units,
			RotateYDeg:  rotateY,
			AxisConvert: axisName,
			Offset:      offset,
			Cursor:      cursor,
			SnapGrid:    snapGrid,
		})
		if err != nil {
			return err
		}
		doc.PivotReport = rep
		doc.PivotShift = scenecore2.Vec(rep.Shift)
		doc.TotalVertices = rep.Vertices
		if rep.Vertices > 0 {
			doc.OldBounds = &scenecore4.Box{Min: scenecore2.Vec(rep.BoundsBefore.Min), Max: scenecore2.Vec(rep.BoundsBefore.Max)}
			doc.NewBounds = &scenecore4.Box{Min: scenecore2.Vec(rep.BoundsAfter.Min), Max: scenecore2.Vec(rep.BoundsAfter.Max)}
		}

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		if !keepRig {
			// The nodes' transforms are baked into the vertices, which a skin's joints and a clip's keys no longer fit.
			for _, d := range sc.Built.Drawables {
				if d != nil {
					d.Skin = nil
				}
			}
			sc.Built.Skins = nil
			doc.Diagnostics = append(doc.Diagnostics, lost.Dropped(inPath, "pivot, which bakes the transforms into the vertices here,", "write a .glb, .fbx, .dae or .usdz without -snap-grid and -axis-convert flip-z to keep them")...)
			diag.Sort(doc.Diagnostics)
		}
		switch {
		case keepRig:
			if outBytes, err = rig.TransformAxis(rep.ScaleApplied, axisMatrix, rotateY, rep.Shift); err != nil {
				return err
			}
			doc.RigKept = true
			if format == "glb" {
				break
			}
			// The other formats that hold a rig are written from the turned .glb.
			turned, err := clibakemaps.LoadGLBBytes(outBytes, stem)
			if err != nil {
				return err
			}
			var eds []diag.Diagnostic
			if outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(turned.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem}); err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
		case format == "glb":
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeStillMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			scaled := fmt.Sprintf("%.4g", rep.ScaleApplied)
			if f := rep.ScaleFactor; f != nil {
				scaled = fmt.Sprintf("[%.4g, %.4g, %.4g]", f[0], f[1], f[2])
			}
			fmt.Fprintf(a.Stdout, "%s (origin=%s, scale=%s, rotate-y=%.4g, shift=[%g, %g, %g], verts=%d, tris=%d, %d bytes)\n",
				out, rep.Origin, scaled, rep.RotateYDeg,
				rep.Shift[0], rep.Shift[1], rep.Shift[2],
				rep.Vertices, rep.Triangles, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func parsePivotVec3(s string) ([3]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("want x,y,z with three numbers, got %q", s)
	}
	var vals [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("want finite number for component %d, got %q", i+1, part)
		}
		vals[i] = v
	}
	return vals, nil
}

// pivotRig is the rig of the model file path to keep, a .gltf, an .fbx or another format converted to .glb first, or nil when it has none or is a scene.
func pivotRig(path string) (*authornormal.RigInput, error) {
	if !clicore.IsMeshModel(path) || strings.EqualFold(filepath.Ext(path), ".glb") {
		return authornormal.LoadRigInput(path)
	}
	glb, ok, err := climesh.ImportModelGLB(path)
	if err != nil || !ok {
		// The loader reports what is wrong with the file with its own context.
		return nil, nil
	}
	return authornormal.RigFromGLB(glb), nil
}
