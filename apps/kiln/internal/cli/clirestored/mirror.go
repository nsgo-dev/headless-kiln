package clirestored

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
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

var MirrorCommand = &cliassemble2.Command{
	Name:    "mirror",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Mirror and bisect-symmetrize a mesh across an axis plane with centerline seam welding, or audit bilateral vertex symmetry",
	Define:  defineMirror,
}

type MirrorOpResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	Mode     string   `json:"mode"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	*authormeshchair.MirrorReport
	Snap *authormeshchair.SymmetrySnapReport `json:"snap,omitempty"`
}

type MirrorAuditResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	Mode  string `json:"mode"`
	authormeshchair.SymmetryAuditReport
}

func defineMirror(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		axisStr     string
		sideStr     string
		planeOffset float64
		bisect      bool
		weldEps     float64
		flipU       bool
		flipV       bool
		uvOffsetU   float64
		recompute   bool
		tangents    bool
		world       bool
		groups      bool
		snap        bool
		audit       bool
		tol         float64
		out         string
		asJSON      bool
	)
	fs.StringVar(&axisStr, "axis", string(authormeshchair.MirrorAxisX), "symmetry plane normal `axis`: x, y or z, or several such as xz to mirror across each in turn, every pass copying the copies before it")
	fs.StringVar(&sideStr, "side", string(authormeshchair.MirrorSidePositive), "kept `side` of the symmetry plane when bisecting: + or -")
	fs.Float64Var(&planeOffset, "plane-offset", 0, "symmetry plane `offset` along -axis in metres")
	fs.BoolVar(&bisect, "bisect", false, "clip the mesh along the symmetry plane before mirroring, discarding the opposite half and splitting crossing triangles")
	fs.Float64Var(&weldEps, "weld-tol", authormeshchair.DefaultMirrorWeldEpsilon, "weld centerline seam vertices within `eps` metres (negative disables centerline welding)")
	fs.BoolVar(&flipU, "flip-u", false, "flip mirrored UV.u coordinate as 1 - u")
	fs.BoolVar(&flipV, "flip-v", false, "flip mirrored UV.v coordinate as 1 - v")
	fs.Float64Var(&uvOffsetU, "uv-offset-u", 0, "add `offset` to mirrored UV.u (e.g. 1.0 for UDIM/offset layouts)")
	fs.BoolVar(&recompute, "recalc-normals", false, "recompute smooth area-weighted normals after mirroring, shared by every vertex at one position so they stay smooth across the centre seam")
	fs.BoolVar(&tangents, "recalc-tangents", false, "recompute glTF tangents after mirroring")
	fs.BoolVar(&world, "world", false, "mirror across the plane in world space, through each part's node transform, instead of in the part's own space")
	mirrorBonesFlag(fs, &groups)
	fs.BoolVar(&snap, "snap", false, "Snap to Symmetry instead of mirroring: move each vertex on the far side of -side onto the exact mirror of the nearest kept-side vertex within -tolerance, and vertices within -tolerance of the plane onto it, keeping topology and every other attribute")
	fs.BoolVar(&audit, "audit", false, "audit bilateral vertex symmetry across the plane without writing an output mesh; exits 1 when symmetry fails -tolerance")
	fs.Float64Var(&tol, "tolerance", authormeshchair.DefaultMirrorAuditTolerance, "maximum vertex pairing asymmetry `tolerance` in metres for -audit and -snap")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-mirrored.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("mirror takes one model or scene file, got %d arguments", len(args))
		}
		axes, err := authormeshchair.ParseMirrorAxes(axisStr)
		if err != nil {
			return clicore.Usagef("-axis: %v", err)
		}
		axis := axes[0]
		if len(axes) > 1 && (audit || snap) {
			return clicore.Usagef("-audit and -snap take one -axis, got %q", axisStr)
		}
		side, err := authormeshchair.ParseMirrorSide(sideStr)
		if err != nil {
			return clicore.Usagef("-side: %v", err)
		}
		if math.IsNaN(planeOffset) || math.IsInf(planeOffset, 0) {
			return clicore.Usagef("-plane-offset must be a finite number, got %v", planeOffset)
		}
		if math.IsNaN(weldEps) || math.IsInf(weldEps, 0) {
			return clicore.Usagef("-weld-tol must be a finite number, got %v", weldEps)
		}
		if math.IsNaN(uvOffsetU) || math.IsInf(uvOffsetU, 0) {
			return clicore.Usagef("-uv-offset-u must be a finite number, got %v", uvOffsetU)
		}
		if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
			return clicore.Usagef("-tolerance must be >= 0, got %v", tol)
		}
		if audit && snap {
			return clicore.Usagef("-snap cannot be combined with -audit")
		}
		bones, bonesSet := mirrorBonesMode(fs, groups)
		if audit && bonesSet {
			return clicore.Usagef("-mirror-groups cannot be combined with -audit")
		}
		if snap && (bisect || bonesSet || flipU || flipV || uvOffsetU != 0 || recompute || tangents || world) {
			return clicore.Usagef("-snap moves vertices without mirroring; drop -bisect, -mirror-groups, -flip-u, -flip-v, -uv-offset-u, -recalc-normals, -recalc-tangents and -world")
		}
		if audit && out != "" {
			return clicore.Usagef("-o cannot be combined with -audit")
		}

		inPath := args[0]

		if audit {
			doc := MirrorAuditResult{
				JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "mirror"},
				Input:      inPath,
				Mode:       "audit",
			}
			sc, ds, err := climesh.LoadMeshInput(inPath)
			if err != nil && sc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}

			rep, err := authormeshchair.AuditBuiltSymmetry(sc.Built, authormeshchair.SymmetryAuditOptions{
				Axis:        axis,
				PlaneOffset: planeOffset,
				Tolerance:   tol,
			})
			if err != nil {
				return err
			}
			doc.SymmetryAuditReport = rep
			if !rep.Passed {
				doc.Error = fmt.Sprintf(
					"symmetry audit failed across %s=%.6g: %.2f%% symmetric (%d/%d unmatched), max %.6f m exceeds -tolerance %.6f m",
					rep.Axis, rep.PlaneOffset, rep.SymmetricVertexPercent, rep.UnmatchedVertices, rep.TotalVertices, rep.MaxAsymmetry, rep.Tolerance,
				)
			}

			if !asJSON {
				status := "PASS"
				if !rep.Passed {
					status = "FAIL"
				}
				fmt.Fprintf(a.Stdout,
					"%s [%s] axis=%s offset=%.6g symmetric=%.2f%% (%d/%d matched, %d unmatched) max=%.6f m mean=%.6f m tol=%.6f m\n",
					inPath, status, rep.Axis, rep.PlaneOffset,
					rep.SymmetricVertexPercent, rep.MatchedVertices, rep.TotalVertices, rep.UnmatchedVertices,
					rep.MaxAsymmetry, rep.MeanAsymmetry, rep.Tolerance,
				)
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		mode, suffix := "mirror", "-mirrored.glb"
		if snap {
			mode, suffix = "snap", "-snapped.glb"
		}
		if out == "" {
			out = filepath.Join("out", stem+suffix)
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := MirrorOpResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "mirror"},
			Input:      inPath,
			Mode:       mode,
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

		if snap {
			srep, err := authormeshchair.SnapBuiltSymmetry(sc.Built, authormeshchair.SymmetrySnapOptions{
				Axis:        axis,
				Side:        side,
				PlaneOffset: planeOffset,
				Tolerance:   tol,
			})
			if err != nil {
				return err
			}
			doc.Snap = &srep
		} else {
			opts := authormeshchair.MirrorOptions{
				Axis:             axis,
				Side:             side,
				PlaneOffset:      planeOffset,
				Bisect:           bisect,
				WeldEpsilon:      weldEps,
				FlipU:            flipU,
				UVOffsetU:        uvOffsetU,
				Bones:            bones,
				FlipV:            flipV,
				RecomputeNormals: recompute,
				RecalcTangents:   tangents,
				World:            world,
			}
			if len(axes) > 1 {
				opts.Axes = axes
			}
			rep, err := authorseamrepair.MirrorBuilt(sc.Built, opts)
			if err != nil {
				return err
			}
			doc.MirrorReport = &rep
			if rep.Before.Triangles > 0 && rep.After.Triangles == 0 {
				return fmt.Errorf("nothing of %s is left: -bisect keeps the %s side of the %s plane at %g, and none of the model is on it; keep the other side with -side, or move the plane with -plane-offset", inPath, rep.Side, rep.Axis, rep.PlaneOffset)
			}
			doc.Diagnostics = append(doc.Diagnostics, mirrorBonesDiagnostics(inPath, rep.MirrorBonesReport)...)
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
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "mirror")...)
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

		if !asJSON && doc.Snap != nil {
			sr := doc.Snap
			fmt.Fprintf(a.Stdout,
				"%s (axis=%s side=%s tol=%.6g, verts %d, snapped %d, centered %d, unmatched %d, max move %.6f m, %d bytes)\n",
				out, sr.Axis, sr.Side, sr.Tolerance, sr.Vertices, sr.Snapped, sr.Centered, sr.Unmatched, sr.MaxMove, doc.Bytes)
		} else if !asJSON {
			rep := doc.MirrorReport
			groupsNote := mirrorBonesNote(rep.MirrorBonesReport)
			fmt.Fprintf(a.Stdout,
				"%s (axis=%s side=%s bisect=%t, verts %d->%d, tris %d->%d, boundary %d->%d, clipped %d, discarded %d, mirrored %d, welded %d%s, %d bytes)\n",
				out, rep.Axis, rep.Side, rep.Bisect,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles,
				rep.Before.BoundaryEdges, rep.After.BoundaryEdges,
				rep.ClippedTriangles, rep.DiscardedTriangles, rep.MirroredTriangles, rep.WeldedVertices, groupsNote, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// mirrorBonesFlag registers -mirror-groups.
func mirrorBonesFlag(fs *flag.FlagSet, groups *bool) {
	fs.BoolVar(groups, "mirror-groups", true, "bind the mirrored copy of skinned parts to the opposite-side bones (humanoid roles, .L/.R, _L/_R, Left/Right), as the Mirror modifier's Vertex Groups option; unset, copies mirrored across X are rebound, true rebinds on every axis and false keeps the original side's bones")
}

// mirrorBonesMode turns -mirror-groups into an author.MirrorBones and reports whether the flag was given.
func mirrorBonesMode(fs *flag.FlagSet, groups bool) (authormeshchair.MirrorBones, bool) {
	set := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "mirror-groups" {
			set = true
		}
	})
	switch {
	case !set:
		return authormeshchair.MirrorBonesAuto, false
	case groups:
		return authormeshchair.MirrorBonesOn, true
	default:
		return authormeshchair.MirrorBonesOff, true
	}
}

// mirrorBonesDiagnostics warns about each skin whose mirrored copies stay on the original side's bones because no left/right joint pair was found in it.
func mirrorBonesDiagnostics(file string, rep authormeshchair.MirrorBonesReport) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, name := range rep.UnpairedSkins {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeMirrorBonesUnpaired,
			Stage:    diag.StageMesh,
			File:     file,
			Object:   name,
			Message:  fmt.Sprintf("skin %q has no left/right joint pair, so the mirrored half stays bound to the original side's bones", name),
			Fix:      "name the side joints with .L/.R, _L/_R or Left/Right, or use humanoid bone names, then mirror again; or pass -mirror-groups=false if the binding is intended",
		})
	}
	return ds
}

// mirrorBonesNote is the text summary of the rebinding, empty when no skinned part was rebound.
func mirrorBonesNote(rep authormeshchair.MirrorBonesReport) string {
	if !rep.MirrorGroups {
		return ""
	}
	return fmt.Sprintf(", bone pairs %d, remapped %d", rep.BonePairs, rep.RemappedVertices)
}
