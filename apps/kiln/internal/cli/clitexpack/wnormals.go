package clitexpack

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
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

var WnormalsCommand = &cliassemble2.Command{
	Name:    "wnormals",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Compute vertex normals: Blender-style face-weighted ones for hard-surface mid-poly shading, flat or smooth",
	Define:  defineWNormals,
}

type WnormalsResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorsolidify.WeightedNormalsReport
}

func defineWNormals(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		modeStr        string
		weight         int
		keepSharp      bool
		sharpAngle     float64
		coplanarAngle  float64
		threshold      float64
		recalcTangents bool
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-wnormals.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&modeStr, "mode", string(authorsolidify.WeightedNormalsFaceArea), "weighting `mode`: face-area, corner-angle or area-angle, or flat, which gives every face its own normal, or smooth, which averages the triangles around a point over every edge")
	fs.IntVar(&weight, "weight", authorsolidify.DefaultWeightedNormalsWeight, fmt.Sprintf("face-area dominance `weight` (%d-%d: 50 strong bias, 100 near-exclusive dominant face)", authorsolidify.MinWeightedNormalsWeight, authorsolidify.MaxWeightedNormalsWeight))
	fs.BoolVar(&keepSharp, "keep-sharp", true, "split smooth normal fans across sharp edges exceeding -sharp-angle")
	fs.Float64Var(&sharpAngle, "sharp-angle", authorsolidify.DefaultWeightedNormalsSharpAngleDeg, "dihedral angle threshold in `degrees` (0-180) preserved as sharp when -keep-sharp is set")
	fs.Float64Var(&coplanarAngle, "coplanar-angle", authorsolidify.DefaultWeightedNormalsCoplanarAngleDeg, "angle threshold in `degrees` (0-90) for grouping coplanar triangles into logical planar faces")
	fs.Float64Var(&threshold, "threshold", authorsolidify.DefaultWeightedNormalsThreshold, "relative weight `threshold` in [0, 1] below which two face weights are treated as equal")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after updating vertex normals")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("wnormals takes one model or scene file, got %d arguments", len(args))
		}
		mode, err := authorsolidify.ParseWeightedNormalsMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		if weight < authorsolidify.MinWeightedNormalsWeight || weight > authorsolidify.MaxWeightedNormalsWeight {
			return clicore.Usagef("-weight must be between %d and %d, got %d", authorsolidify.MinWeightedNormalsWeight, authorsolidify.MaxWeightedNormalsWeight, weight)
		}
		if mode == authorsolidify.WeightedNormalsFlat || mode == authorsolidify.WeightedNormalsSmooth {
			var set []string
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "weight", "keep-sharp", "sharp-angle", "coplanar-angle", "threshold":
					set = append(set, "-"+f.Name)
				}
			})
			if len(set) > 0 {
				return clicore.Usagef("-mode %s has no weights or sharp edges to set: drop %s, or use -mode corner-angle", mode, strings.Join(set, ", "))
			}
		}
		if math.IsNaN(sharpAngle) || math.IsInf(sharpAngle, 0) || sharpAngle < 0 || sharpAngle > 180 {
			return clicore.Usagef("-sharp-angle must be in [0, 180], got %v", sharpAngle)
		}
		if math.IsNaN(coplanarAngle) || math.IsInf(coplanarAngle, 0) || coplanarAngle < 0 || coplanarAngle > 90 {
			return clicore.Usagef("-coplanar-angle must be in [0, 90], got %v", coplanarAngle)
		}
		if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
			return clicore.Usagef("-threshold must be in [0, 1], got %v", threshold)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-wnormals.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := WnormalsResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "wnormals"},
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

		rep, err := authorsolidify.ApplyWeightedNormalsBuilt(sc.Built, authorsolidify.WeightedNormalsOptions{
			Mode:             mode,
			Weight:           weight,
			WeightSet:        true,
			KeepSharp:        keepSharp,
			SharpAngleDeg:    sharpAngle,
			SharpAngleSet:    true,
			CoplanarAngleDeg: coplanarAngle,
			CoplanarAngleSet: true,
			Threshold:        threshold,
			ThresholdSet:     true,
			RecalcTangents:   recalcTangents,
		})
		if err != nil {
			return err
		}
		doc.WeightedNormalsReport = rep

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
				"%s (mode %s, weight %d, verts %d, updated %d, planar-faces %d, sharp-splits %d, mean-delta %.2fdeg, max-delta %.2fdeg, %d bytes)\n",
				out,
				rep.Mode, rep.Weight, rep.VerticesTotal, rep.VerticesUpdated,
				rep.PlanarFaces, rep.SharpSplits, rep.MeanAngleDeltaDeg, rep.MaxAngleDeltaDeg, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
