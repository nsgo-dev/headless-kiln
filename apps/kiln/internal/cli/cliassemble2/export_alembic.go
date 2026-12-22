package cliassemble2

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
)

// RunExportAlembic writes the scene or model file to an Alembic geometry cache: the one -anim cutscene sampled at -fps, else the embedded clip -clip names (the first by default), else, with -model-clips drop or no clips, the scene as it stands.
func RunExportAlembic(a *App, o clibakemaps.ExportAlembicOptions) error {
	for name := range o.Set {
		if name != "o" && name != "json" && !slices.Contains(clibakemaps.ExportAlembicFlags, name) {
			return clicore.Usagef("-%s does not apply to an .abc output", name)
		}
	}
	if len(o.Anims) > 1 {
		return clicore.Usagef("an .abc output samples one clip; give one -anim")
	}
	if len(o.Anims) == 1 && o.Set["clip"] {
		return clicore.Usagef("-clip picks a model's embedded clip and cannot be combined with -anim for an .abc output")
	}
	if o.Set["clip"] && o.ClipMode == "drop" {
		return clicore.Usagef("-clip cannot be combined with -model-clips drop")
	}
	if o.Space != "object" && o.Space != "world" {
		return clicore.Usagef("-space must be object or world, got %q", o.Space)
	}
	if o.Fps < cutscene.MinGLTFExportFPS || o.Fps > cutscene.MaxGLTFExportFPS {
		return clicore.Usagef("-fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, o.Fps)
	}

	sc, ds, err := climesh.LoadMeshInput(o.ScenePath)
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := clibakemaps.ExportResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "export", Diagnostics: ds}, Scene: o.ScenePath, Format: "abc", Only: o.Only}
	if len(o.Anims) == 1 {
		doc.Anim = o.Anims[0].File
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, o.Only, nil)
	if err != nil {
		return clicore.Usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
	}
	defer restoreVis()

	opts := authorbuild.AlembicExportOptions{Clip: strings.TrimSpace(o.Clip), FPS: o.Fps, Space: o.Space, Static: o.ClipMode == "drop"}
	name := ""
	if len(o.Anims) == 1 {
		spec := o.Anims[0]
		clip, ads, err := animimport.Load(spec.File, sc, animimport.Options{FPS: o.Fps})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ads...)
		diag.Sort(doc.Diagnostics)
		if diag.HasErrors(ads) || clip == nil {
			return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
		}
		name = spec.Name
		if name == "" {
			name = clibakemaps.CutsceneClipBase(spec.File)
		}
		opts.Static = false
		opts.Duration = clip.Length().Seconds()
		opts.Pose = func(t float64) { clip.Pose(min(time.Duration(t*float64(time.Second)+0.5), clip.Length())) }
	}
	data, rep, err := authorbuild.ExportAlembic(sc.Built, opts)
	if err != nil {
		return fmt.Errorf("export: %w", err)
	}
	if name != "" {
		rep.Clip = name
	}
	if err := os.MkdirAll(filepath.Dir(o.Out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(o.Out, data); err != nil {
		return err
	}
	doc.File, doc.Bytes, doc.Triangles, doc.Alembic = o.Out, len(data), rep.Triangles, &rep
	if rep.Frames > 1 {
		doc.FPS, doc.Animations, doc.AnimationNames = o.Fps, 1, []string{rep.Clip}
	}
	if !o.AsJSON {
		fmt.Fprintf(a.Stdout, "%s (%d bytes, %d meshes x %d frames", o.Out, len(data), rep.Meshes, rep.Frames)
		if rep.Clip != "" {
			fmt.Fprintf(a.Stdout, ", clip %s", rep.Clip)
		}
		fmt.Fprintln(a.Stdout, ")")
	}
	return a.Finish(o.AsJSON, &doc, &doc.JSONResult)
}
