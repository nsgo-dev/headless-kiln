package cli

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var topoCommand = &command{
	name:    "topo",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Apply Blender Edit Mode mesh topology and shading operations (subdivide, poke, flat, smooth, flip)",
	define:  defineTopo,
}

type topoResult struct {
	result
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshcolorbake.TopoReport
}

func defineTopo(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		opStr          string
		levels         int
		pokeOffset     float64
		recalcTangents bool
		out            string
		asJSON         bool
	)
	fs.StringVar(&opStr, "op", string(authormeshcolorbake.TopoOpSubdivide), "topology or shading `op`: subdivide, poke, flat, smooth or flip")
	fs.IntVar(&levels, "levels", authormeshcolorbake.DefaultTopoLevels, "subdivision level `count` (1-4, used by subdivide)")
	fs.Float64Var(&pokeOffset, "poke-offset", 0, "outward centroid offset in `metres` along each face normal (used by poke)")
	fs.BoolVar(&recalcTangents, "recalc-tangents", true, "recompute glTF tangents after topology or normal updates")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-topo.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("topo takes one model or scene file, got %d arguments", len(args))
		}
		op, err := authormeshcolorbake.ParseTopoOp(opStr)
		if err != nil {
			return usagef("-op: %v", err)
		}
		if levels < 1 || levels > authormeshcolorbake.MaxTopoLevels {
			return usagef("-levels must be in [1, %d], got %d", authormeshcolorbake.MaxTopoLevels, levels)
		}
		if math.IsNaN(pokeOffset) || math.IsInf(pokeOffset, 0) {
			return usagef("-poke-offset must be finite, got %v", pokeOffset)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-topo.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := topoResult{
			result: result{Version: jsonVersion, Command: "topo"},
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

		rep, err := authormeshcolorbake.TopoBuilt(sc.Built, authormeshcolorbake.TopoOptions{
			Op:                op,
			Levels:            levels,
			LevelsSet:         true,
			PokeOffset:        pokeOffset,
			RecalcTangents:    recalcTangents,
			RecalcTangentsSet: true,
		})
		if err != nil {
			return err
		}
		doc.TopoReport = rep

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
				"%s (op=%s levels=%d pokeOffset=%.4f verts=%d->%d tris=%d->%d, %d bytes)\n",
				out, rep.Op, rep.Levels, rep.PokeOffset, rep.VerticesBefore, rep.VerticesAfter, rep.TrianglesBefore, rep.TrianglesAfter, doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
