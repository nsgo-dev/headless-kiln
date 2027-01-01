package cliassetgraph

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorsolidify"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var bevelCommand = &cliassemble2.Command{
	Name:    "bevel",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Apply Blender-style hard-surface edge or vertex bevel by angle or edge-mark bevel weight, shell solidify and face-weighted normals",
	Define:  defineBevel,
}

type BevelResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authorsolidify.BevelReport
}

// materialIDs is the Part.MaterialIDs of sc's visible materials called name.
func materialIDs(sc *sceneclothedit1.Scene, name string) ([]uint32, error) {
	var ids []uint32
	var names []string
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := sceneexportmesh.MaterialName(p, sc.MaterialNames)
			if n == name {
				ids = append(ids, p.MaterialID)
			} else if n != "" && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	if len(ids) > 0 {
		return ids, nil
	}
	if len(names) == 0 {
		return nil, clicore.Usagef("-material %q: the model's materials have no names", name)
	}
	slices.Sort(names)
	return nil, clicore.Usagef("-material: no material is called %q; the model has %s", name, strings.Join(names, ", "))
}

func defineBevel(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out             string
		width           float64
		segments        int
		angleDeg        float64
		clampOverlap    bool
		weightedNormals bool
		flatNormals     bool
		solidify        float64
		offset          float64
		fillRim         bool
		affectStr       string
		weights         bool
		profileStr      string
		selectStr       string
		material        string
		asJSON          bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-beveled.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.Float64Var(&width, "width", authorsolidify.DefaultBevelWidth, "bevel offset width in `metres` (0 disables edge beveling)")
	fs.IntVar(&segments, "segments", authorsolidify.DefaultBevelSegments, fmt.Sprintf("bevel profile segments `N` (1-%d: 1 flat chamfer, 2-%d follow -profile)", authorsolidify.MaxBevelSegments, authorsolidify.MaxBevelSegments))
	fs.Float64Var(&angleDeg, "angle", authorsolidify.DefaultBevelAngleDeg, "dihedral angle threshold in `degrees` (0-180) above which sharp manifold edges are beveled")
	fs.StringVar(&profileStr, "profile", string(authorsolidify.BevelProfileCircle), "edge bevel cross-section `shape`: circle, superellipse[:shape] (Blender's Superellipse: shape 0-1, 0.25 a straight chamfer, 0.5 the default quarter ellipse, 1 a square corner, below 0.25 a concave cove) or custom:<file> (u v points from (1, 0) on one face to (0, 1) on the other, the edge at (1, 1), as JSON or text lines)")
	fs.StringVar(&selectStr, "select", "angle", "comma-separated edge `sources` to bevel, any of them selecting an edge: angle (sharper than -angle), material (where an object's materials meet), vgroup:<name> (both ends in a vertex group: a joint, color:r|g|b|a or a _CUSTOM attribute) and edges:<file> (listed edges, the format kiln uv -seams edges:<file> reads)")
	fs.StringVar(&material, "material", "", "the material `name` the new faces take where it meets another one (default the one of the two that covers more of the surface)")
	fs.BoolVar(&clampOverlap, "clamp-overlap", true, "clamp the width of beveled edges that hang together so they never self-intersect on short edges or cross other bevels")
	fs.BoolVar(&weightedNormals, "weighted-normals", true, "apply Blender-style face-weighted vertex normals so large flat faces stay exact while bevels shade smoothly")
	fs.BoolVar(&flatNormals, "flat-normals", false, "shade every face flat, splitting normals at every edge that is not flat, so bevels read as crisp facets (overrides -weighted-normals)")
	fs.Float64Var(&solidify, "thickness", 0, "solidify shell thickness in `metres` (0 disables; > 0 thickens open sheets into closed solid volumes before beveling)")
	fs.Float64Var(&offset, "offset", authorsolidify.DefaultSolidifyOffset, "solidify offset bias `f` in [-1, 1] (-1 inward, 0 centered, 1 outward)")
	fs.BoolVar(&fillRim, "rim", true, "with -thickness, stitch open boundary loops with UV-mapped rim quads")
	fs.StringVar(&affectStr, "affect", string(authorsolidify.BevelAffectEdges), "bevel `target`: edges, or vertices to cut corners back by -width along their edges (Blender's Vertices affect; rounds flat panel corners with -segments > 1)")
	fs.BoolVar(&weights, "weights", false, "bevel only the edges with a bevel weight in the edge marks, each -width times its weight wide, whatever -angle says (Blender's Weight limit method)")
	edgeMarks := climesh.DefineEdgeMarks(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("bevel takes one model or scene file, got %d arguments", len(args))
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clicore.Usagef("-width must be >= 0, got %v", width)
		}
		if segments < 1 || segments > authorsolidify.MaxBevelSegments {
			return clicore.Usagef("-segments must be between 1 and %d, got %d", authorsolidify.MaxBevelSegments, segments)
		}
		if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg < 0 || angleDeg > 180 {
			return clicore.Usagef("-angle must be in [0, 180], got %v", angleDeg)
		}
		if math.IsNaN(solidify) || math.IsInf(solidify, 0) || solidify < 0 {
			return clicore.Usagef("-thickness must be >= 0, got %v", solidify)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < -1 || offset > 1 {
			return clicore.Usagef("-offset must be in [-1, 1], got %v", offset)
		}
		affect, err := authorsolidify.ParseBevelAffect(affectStr)
		if err != nil {
			return clicore.Usagef("-affect: %v", err)
		}
		if weights && affect != authorsolidify.BevelAffectEdges {
			return clicore.Usagef("-weights selects edges, so it needs -affect edges")
		}
		profile, err := authorsolidify.ParseBevelProfile(profileStr, os.ReadFile)
		if err != nil {
			return clicore.Usagef("-profile: %v", err)
		}
		sel, err := authorsolidify.ParseBevelSelect(selectStr, os.ReadFile)
		if err != nil {
			return clicore.Usagef("-select: %v", err)
		}
		if affect == authorsolidify.BevelAffectVertices && profile.Kind != authorsolidify.BevelProfileCircle {
			return clicore.Usagef("-profile %s shapes edge bevels; -affect vertices rounds corners with circular arcs", profile.Kind)
		}
		if affect == authorsolidify.BevelAffectVertices && sel.Explicit() {
			return clicore.Usagef("-select material, vgroup and edges pick edges; -affect vertices cuts every corner")
		}
		if weights && sel.Explicit() {
			return clicore.Usagef("-weights picks the edges by their bevel weights; drop -select material, vgroup and edges")
		}
		if width == 0 && solidify == 0 && !weightedNormals && !flatNormals {
			return clicore.Usagef("bevel needs at least one active operation (-width > 0, -thickness > 0, -weighted-normals or -flat-normals)")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-beveled.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := BevelResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "bevel"},
			Input:      inPath,
			Format:     format,
		}

		marks, hasMarks, err := climesh.LoadEdgeMarks(*edgeMarks, inPath)
		if err != nil {
			return err
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		if weights && !hasMarks {
			return clicore.Usagef("-weights needs edge marks: write them with kiln edgemark -bevel-weight, or name a sidecar with -edge-marks")
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var materials []uint32
		if material != "" {
			if materials, err = materialIDs(sc, material); err != nil {
				return err
			}
		}

		rep, outMarks, err := authorsolidify.BevelBuiltMarks(sc.Built, authorsolidify.BevelOptions{
			Width:           width,
			Segments:        segments,
			AngleDeg:        angleDeg,
			ClampOverlap:    clampOverlap,
			WeightedNormals: weightedNormals,
			FlatNormals:     flatNormals,
			Solidify:        solidify,
			Offset:          offset,
			FillRim:         fillRim,
			Affect:          affect,
			Weights:         weights,
			Marks:           marks,
			Profile:         profile,
			Select:          sel,
			Materials:       materials,
		})
		if err != nil {
			return err
		}
		doc.BevelReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "bevel")...)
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
		if hasMarks {
			p, err := climesh.WriteEdgeMarks(out, outMarks)
			if err != nil {
				return err
			}
			doc.Sidecars = append(doc.Sidecars, p)
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON && affect == authorsolidify.BevelAffectVertices {
			fmt.Fprintf(a.Stdout,
				"%s (verts %d->%d, tris %d->%d, beveled-vertices %d, rim-quads %d, %d bytes)\n",
				out,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles,
				rep.BeveledVertices, rep.RimQuads, doc.Bytes)
		} else if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (verts %d->%d, tris %d->%d, beveled-edges %d, corners %d, rim-quads %d, %d bytes)\n",
				out,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles,
				rep.BeveledEdges, rep.BeveledCorners, rep.RimQuads, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
