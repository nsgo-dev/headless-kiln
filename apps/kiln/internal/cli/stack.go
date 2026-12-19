package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var stackCommand = &command{
	name:    "stack",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Run a Blender-style ordered YAML modifier stack with procedural vertex-group masks and export to .glb, .obj, .stl, .3mf, .step, .fbx or USD",
	define:  defineStack,
}

type stackResult struct {
	result
	Input    string   `json:"input"`
	Stack    string   `json:"stack"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	scene.ModifierStackReport
}

func defineStack(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		stackPath string
		out       string
		asJSON    bool
	)
	fs.StringVar(&stackPath, "stack", "", "modifier stack YAML `file` (*.modifiers.yaml) defining vertexGroups and ordered modifiers")
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+meshFormatExts+" (default out/<name>-stacked.glb)")
	fbxSmoothing := defineFBXSmoothing(fs)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("stack takes one input mesh or scene file, got %d arguments", len(args))
		}
		if strings.TrimSpace(stackPath) == "" {
			return usagef("stack requires -stack <file.modifiers.yaml>")
		}
		inPath := args[0]

		spec, err := scene.LoadModifierStackFile(stackPath)
		if err != nil {
			return fmt.Errorf("-stack %s: %w", stackPath, err)
		}

		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-stacked.glb")
		}
		format, ok := meshFormat(out)
		if !ok {
			return usagef("-o %q must end with %s", out, meshFormatExts)
		}

		doc := stackResult{
			result: result{Version: jsonVersion, Command: "stack"},
			Input:  inPath,
			Stack:  stackPath,
			Format: format,
		}

		inScene, ids, err := loadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ids...)
		if diag.HasErrors(ids) || inScene == nil || inScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := scene.ApplyModifierStackCtx(context.Background(), inScene.Built, spec, filepath.Dir(stackPath))
		if err != nil {
			return err
		}
		doc.ModifierStackReport = rep

		var outBytes []byte
		var sidecars []scene.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scene.ModelClips(inScene.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = scene.ExportGLB(inScene.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = encodeMeshFile(inScene.Built, format, inPath, out, scene.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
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
			fmt.Fprintf(a.stdout, "%s (%d -> %d vertices, %d -> %d triangles, %d steps, %d bytes)\n",
				out, rep.BeforeVertices, rep.AfterVertices, rep.BeforeTriangles, rep.AfterTriangles, len(rep.Steps), doc.Bytes)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
