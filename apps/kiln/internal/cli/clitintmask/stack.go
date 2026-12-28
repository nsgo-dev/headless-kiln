package clitintmask

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var StackCommand = &cliassemble2.Command{
	Name:    "stack",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Run a Blender-style ordered YAML modifier stack, with boolean, bevel, remesh, wireframe, Catmull-Clark, scatter and UV warp steps and vertex-group or captured-attribute masks, and export to .glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae or USD",
	Define:  defineStack,
}

type StackResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	Stack    string   `json:"stack"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	sceneclothproxy.ModifierStackReport
}

func defineStack(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		stackPath string
		out       string
		asJSON    bool
	)
	fs.StringVar(&stackPath, "stack", "", "modifier stack YAML `file` (*.modifiers.yaml) defining vertexGroups and ordered modifiers")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-stacked.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("stack takes one input mesh or scene file, got %d arguments", len(args))
		}
		if strings.TrimSpace(stackPath) == "" {
			return clicore.Usagef("stack requires -stack <file.modifiers.yaml>")
		}
		inPath := args[0]

		spec, err := sceneclothproxy.LoadModifierStackFile(stackPath)
		if err != nil {
			return fmt.Errorf("-stack %s: %w", stackPath, err)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-stacked.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := StackResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "stack"},
			Input:      inPath,
			Stack:      stackPath,
			Format:     format,
		}

		inScene, ids, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		engine := &stackEngine{scene: inScene, inPath: inPath}
		if err := sceneclothproxy.ValidateModifierStackWith(spec, engine); err != nil {
			return fmt.Errorf("-stack %s: %w", stackPath, err)
		}
		rep, err := sceneclothproxy.ApplyModifierStackOpts(context.Background(), inScene.Built, spec, sceneclothproxy.ModifierStackOptions{BaseDir: filepath.Dir(stackPath), Engine: engine})
		doc.Diagnostics = append(doc.Diagnostics, engine.diags...)
		diag.Sort(doc.Diagnostics)
		if err != nil {
			return err
		}
		doc.ModifierStackReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(inScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(inScene.Built, modelAnims, inPath, "stack")...)
			outBytes, _, err = sceneexportglb.ExportGLB(inScene.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(inScene.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.Stdout, "%s (%d -> %d vertices, %d -> %d triangles, %d steps, %d bytes)\n",
				out, rep.BeforeVertices, rep.AfterVertices, rep.BeforeTriangles, rep.AfterTriangles, len(rep.Steps), doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
