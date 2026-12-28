package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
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

var UnsubdivCommand = &cliassemble2.Command{
	Name:    "unsubdiv",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Reverse grid-like subdivision by dissolving checkerboard quad-grid vertices (Blender Un-Subdivide Decimate)",
	Define:  defineUnsubdiv,
}

type UnsubdivResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormorph.UnsubdivReport
}

func defineUnsubdiv(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		iterations int
		asJSON     bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-unsubdiv.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.IntVar(&iterations, "iterations", authormorph.DefaultUnsubdivIterations, fmt.Sprintf("subdivision levels `n` to reverse (1-%d); one equals two of Blender's Un-Subdivide iterations", authormorph.MaxUnsubdivIterations))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("unsubdiv takes one model or scene file, got %d arguments", len(args))
		}
		if iterations < 1 || iterations > authormorph.MaxUnsubdivIterations {
			return clicore.Usagef("-iterations must be in [1, %d], got %d", authormorph.MaxUnsubdivIterations, iterations)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-unsubdiv.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := UnsubdivResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "unsubdiv"},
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

		rep, err := authormorph.UnsubdivBuilt(sc.Built, authormorph.UnsubdivOptions{Iterations: iterations})
		if err != nil {
			return err
		}
		doc.UnsubdivReport = rep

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
				"%s (verts %d->%d, faces %d->%d, tris %d->%d, %d/%d iterations, %d vertices dissolved, %d bytes)\n",
				out,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.FacesBefore, rep.FacesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.IterationsApplied, rep.Iterations,
				rep.DissolvedVertices, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
