package clirestored

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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

var bisectCommand = &cliassemble2.Command{
	Name:    "bisect",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Slice a mesh along an axis or arbitrary 3D plane, keeping inner, outer, or both halves with optional watertight cross-section capping",
	Define:  defineBisect,
}

type BisectResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorseamrepair.BisectReport
}

func defineBisect(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		planeStr       string
		offset         float64
		ratio          float64
		pointStr       string
		normalStr      string
		keepStr        string
		gap            float64
		fill           bool
		recalcTangents bool
		recompute      bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&planeStr, "plane", string(authorseamrepair.BisectPlaneY), "shorthand cutting plane normal `axis`: x, y, or z")
	fs.Float64Var(&offset, "offset", 0, "cut at this `offset` from the origin along the plane normal, in metres, instead of -ratio")
	fs.Float64Var(&ratio, "ratio", 0.5, "cut at this position in `[0..1]` along the mesh's bounds on the plane normal, the middle by default (< 0 uses -offset, as giving -offset alone does)")
	fs.StringVar(&pointStr, "point", "", "arbitrary 3D `x,y,z` point on the cutting plane in metres")
	fs.StringVar(&normalStr, "normal", "", "arbitrary 3D `nx,ny,nz` cutting plane normal vector (normalized automatically)")
	fs.StringVar(&keepStr, "keep", string(authorseamrepair.BisectKeepInner), "kept `side` of the plane: inner (d <= 0), outer (d >= 0), or both")
	fs.Float64Var(&gap, "gap", 0, "separation `distance` in metres along the plane normal between halves when -keep both")
	fs.BoolVar(&fill, "fill", true, "close the cut with flat caps on the cutting plane, each in the part whose outline it closes, or in the one with most of it when it runs along several parts")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after slicing and capping")
	fs.BoolVar(&recompute, "recalc-normals", false, "recompute smooth area-weighted vertex normals after slicing and capping, keeping hard edges, UV seams and the caps split")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-bisected.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("bisect takes one model or scene file, got %d arguments", len(args))
		}
		plane, err := authorseamrepair.ParseBisectPlane(planeStr)
		if err != nil {
			return clicore.Usagef("-plane: %v", err)
		}
		keep, err := authorseamrepair.ParseBisectKeep(keepStr)
		if err != nil {
			return clicore.Usagef("-keep: %v", err)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clicore.Usagef("-offset must be a finite number, got %v", offset)
		}
		if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio > 1 {
			return clicore.Usagef("-ratio must be < 0 (disabled) or in [0, 1], got %v", ratio)
		}
		if math.IsNaN(gap) || math.IsInf(gap, 0) || gap < 0 {
			return clicore.Usagef("-gap must be >= 0, got %v", gap)
		}
		if clicore.FlagSet(fs, "offset") && !clicore.FlagSet(fs, "ratio") {
			ratio = -1
		}
		point, pointSet, err := authorseamrepair.ParseBisectVec3(pointStr)
		if err != nil {
			return clicore.Usagef("-point: %v", err)
		}
		normal, normalSet, err := authorseamrepair.ParseBisectVec3(normalStr)
		if err != nil {
			return clicore.Usagef("-normal: %v", err)
		}
		if normalSet {
			nl := math.Sqrt(normal[0]*normal[0] + normal[1]*normal[1] + normal[2]*normal[2])
			if nl <= 1e-12 {
				return clicore.Usagef("-normal must be non-zero")
			}
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-bisected.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := BisectResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "bisect"},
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

		rep, err := authorseamrepair.BisectBuilt(sc.Built, authorseamrepair.BisectOptions{
			Plane:            plane,
			Offset:           offset,
			Ratio:            ratio,
			Point:            point,
			PointSet:         pointSet,
			Normal:           normal,
			NormalSet:        normalSet,
			Keep:             keep,
			Gap:              gap,
			Fill:             fill,
			RecalcTangents:   recalcTangents,
			RecomputeNormals: recompute,
		})
		if err != nil {
			return err
		}
		doc.BisectReport = rep
		if rep.TrianglesBefore > 0 && rep.TrianglesAfter == 0 {
			return fmt.Errorf("nothing of %s is left: the plane through %v with the normal %v misses its bounds, %v to %v, so all of it is on the side -keep %s drops; move the plane with -ratio or -offset, or keep the other side", inPath, rep.PlanePoint, rep.PlaneNormal, rep.BoundsBefore.Min, rep.BoundsBefore.Max, rep.Keep)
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
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "bisect")...)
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
				"%s (keep=%s fill=%v tris=%d->%d clipped=%d cap=%d, %d bytes)\n",
				out, rep.Keep, rep.Fill, rep.TrianglesBefore, rep.TrianglesAfter, rep.TrianglesClipped, rep.CapTrianglesAdded, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
