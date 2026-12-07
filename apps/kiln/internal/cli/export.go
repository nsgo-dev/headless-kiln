package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// exportCommand exports a built 3D scene (and optional timeline cutscene) to a binary glTF 2.0 (.glb) file.
var exportCommand = &command{
	name:    "export",
	args:    "<scene.yaml>",
	summary: "Export a 3D scene and optional timeline cutscene to a binary glTF (.glb) file",
	define:  defineExport,
}

type exportResult struct {
	result
	Scene      string `json:"scene"`
	Anim       string `json:"anim,omitempty"`
	File       string `json:"file,omitempty"`
	Bytes      int    `json:"bytes,omitempty"`
	Animations int    `json:"animations,omitempty"`
	FPS        int    `json:"fps,omitempty"`
}

func defineExport(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		animFile string
		fps      int
		asJSON   bool
	)
	fs.StringVar(&out, "o", "", "output .glb `file` (default out/<scene name>.glb)")
	fs.StringVar(&animFile, "anim", "", "optional timeline cutscene `file` (*.cutscene.yaml) to sample into glTF animation channels")
	fs.IntVar(&fps, "fps", 30, fmt.Sprintf("cutscene sampling rate `N` in frames per second (%d-%d; needs -anim)", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("export takes one scene file, got %d arguments", len(args))
		}
		fpsSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "fps" {
				fpsSet = true
			}
		})
		if fpsSet && animFile == "" {
			return usagef("-fps needs -anim, the cutscene it samples")
		}
		if fps < cutscene.MinGLTFExportFPS || fps > cutscene.MaxGLTFExportFPS {
			return usagef("-fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, fps)
		}
		scenePath := args[0]
		if out == "" {
			out = filepath.Join("out", sceneBase(scenePath)+".glb")
		}
		if !strings.HasSuffix(strings.ToLower(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		sc, ds, err := scene.Load(scenePath, scene.LoadOptions{})
		if err != nil && !errors.Is(err, scene.ErrNotBuilt) {
			return err
		}
		if err != nil && !diag.HasErrors(ds) {
			return err
		}
		doc := exportResult{
			result: result{Version: jsonVersion, Command: "export", Diagnostics: ds},
			Scene:  scenePath,
			Anim:   animFile,
		}
		if diag.HasErrors(ds) || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}
		var exportOpts scenemodel.GLBExportOptions
		if animFile != "" {
			clip, ads, err := anim.Load(animFile, sc, anim.Options{FPS: fps})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ads...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(ads) || clip == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			gltfAnim, err := clip.SampleGLTFAnimation(fps)
			if err != nil {
				return fmt.Errorf("export: %w", err)
			}
			exportOpts.Animations = []scenemodel.GLBAnimation{gltfAnim}
			doc.Animations = 1
			doc.FPS = fps
		}
		glbBytes, err := scenemodel.EncodeGLB(sc.Built, exportOpts)
		if err != nil {
			return fmt.Errorf("export: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, glbBytes, 0o644); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(glbBytes)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d bytes)\n", out, len(glbBytes))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
