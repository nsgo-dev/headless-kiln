package clitintmask

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var SubdivCommand = &cliassemble2.Command{
	Name:    "subdiv",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Subdivide meshes with Loop, Catmull-Clark or Simple subdivision or poke every face around its centre, with crease-angle and edge-mark creases and optional Taubin volume-preserving smoothing",
	Define:  defineSubdiv,
}

type SubdivResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshdecimate.SubdivReport
}

func defineSubdiv(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out              string
		schemeStr        string
		levels           int
		creaseAngle      float64
		smoothIters      int
		pinBoundaries    bool
		limit            bool
		recomputeNormals bool
		pokeOffset       float64
		asJSON           bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-subdiv.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&schemeStr, "scheme", string(authormeshdecimate.SubdivLoop), "subdivision `scheme`: loop (smooth triangles with crease rules), catmull (Catmull-Clark on the polygons of an .obj or .ply, or on quads found in the triangles), simple (exact 1-to-4 midpoint split) or poke (1-to-3 split around each face's centre)")
	fs.IntVar(&levels, "levels", authormeshdecimate.DefaultSubdivLevels, fmt.Sprintf("subdivision `levels` (1-%d)", authormeshdecimate.MaxSubdivLevels))
	fs.Float64Var(&creaseAngle, "crease-angle", authormeshdecimate.DefaultSubdivCreaseAngleDeg, "dihedral angle threshold in `degrees` (0-180) above which edges are marked as sharp creases; 180 smooths all edges")
	fs.IntVar(&smoothIters, "smooth", 0, "optional post-subdivision Taubin volume-preserving smoothing `iterations` (>= 0)")
	fs.BoolVar(&pinBoundaries, "pin-boundaries", false, "keep vertices on open boundaries where they are in loop and catmull subdivision, so open shells and terrain patches stay flush along their borders")
	fs.BoolVar(&limit, "limit", true, "place the vertices of -scheme catmull on the limit surface, the one endless subdivision reaches, so the shape and size are the same at every level; false leaves them where the last level puts them, a little outside it")
	fs.BoolVar(&recomputeNormals, "recalc-normals", true, "recompute smooth normals split at -crease-angle; false interpolates the input normals onto the new vertices")
	fs.Float64Var(&pokeOffset, "poke-offset", 0, "move each centre -scheme poke adds along its face normal by `metres` (negative pushes it in)")
	edgeMarks := climesh.DefineEdgeMarks(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("subdiv takes one model or scene file, got %d arguments", len(args))
		}
		scheme, err := authormeshdecimate.ParseSubdivScheme(schemeStr)
		if err != nil {
			return clicore.Usagef("-scheme: %v", err)
		}
		if levels < 1 || levels > authormeshdecimate.MaxSubdivLevels {
			return clicore.Usagef("-levels must be between 1 and %d, got %d", authormeshdecimate.MaxSubdivLevels, levels)
		}
		if math.IsNaN(creaseAngle) || math.IsInf(creaseAngle, 0) || creaseAngle < 0 || creaseAngle > 180 {
			return clicore.Usagef("-crease-angle must be in [0, 180], got %v", creaseAngle)
		}
		if smoothIters < 0 {
			return clicore.Usagef("-smooth must be >= 0, got %d", smoothIters)
		}
		if math.IsNaN(pokeOffset) || math.IsInf(pokeOffset, 0) {
			return clicore.Usagef("-poke-offset must be finite, got %v", pokeOffset)
		}
		limitSet := false
		fs.Visit(func(f *flag.Flag) { limitSet = limitSet || f.Name == "limit" })
		if limitSet && limit && scheme != authormeshdecimate.SubdivCatmull {
			return clicore.Usagef("-limit needs -scheme catmull")
		}
		if pokeOffset != 0 && scheme != authormeshdecimate.SubdivPoke {
			return clicore.Usagef("-poke-offset needs -scheme poke")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-subdiv.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := SubdivResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "subdiv"},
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
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		var polygons *authormeshdecimate.PolygonEdges
		if scheme == authormeshdecimate.SubdivCatmull {
			polygons = filePolygons(inPath)
		}
		rep, outMarks, err := authormeshdecimate.SubdivBuiltMarks(sc.Built, authormeshdecimate.SubdivOptions{
			Scheme:           scheme,
			Levels:           levels,
			CreaseAngleDeg:   creaseAngle,
			SmoothIterations: smoothIters,
			Marks:            marks,
			PinBoundaries:    pinBoundaries,
			Limit:            limit && scheme == authormeshdecimate.SubdivCatmull,
			Polygons:         polygons,
			KeepNormals:      !recomputeNormals,
			PokeOffset:       pokeOffset,
		})
		if err != nil {
			return err
		}
		doc.SubdivReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "subdiv")...)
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

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (scheme=%s, levels=%d, creases=%d, smooth=%d, verts %d->%d, tris %d->%d, %d bytes)\n",
				out, rep.Scheme, rep.Levels, rep.CreaseEdgeCount, rep.SmoothIterations,
				rep.Before.Vertices, rep.After.Vertices,
				rep.Before.Triangles, rep.After.Triangles, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// filePolygons is the edges of the polygons of the .obj or .ply file at path, which loading it splits into triangles; nil for any other file.
func filePolygons(path string) *authormeshdecimate.PolygonEdges {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".obj", ".ply":
	default:
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	f, ok := polymesh.ReadFaces(path, data)
	if !ok {
		return nil
	}
	return authormeshdecimate.NewPolygonEdges(f.Positions, f.Offsets, f.Corners)
}
