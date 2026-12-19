package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
)

// exportAlembicFlags are the export flags an .abc output takes besides -o and -json.
var exportAlembicFlags = []string{"anim", "fps", "clip", "only", "model-clips"}

// exportAlembicOptions are the export flags an .abc output reads.
type exportAlembicOptions struct {
	set       map[string]bool
	scenePath string
	out       string
	anims     []exportAnimSpec
	only      []string
	fps       int
	clip      string
	clipMode  string
	asJSON    bool
}

// runExportAlembic writes the scene to an Alembic geometry cache: the one -anim cutscene sampled at -fps, else the embedded clip -clip names (the first by default), else, with -model-clips drop or no clips, the scene as it stands.
func runExportAlembic(a *app, o exportAlembicOptions) error {
	for name := range o.set {
		if name != "o" && name != "json" && !slices.Contains(exportAlembicFlags, name) {
			return usagef("-%s does not apply to an .abc output", name)
		}
	}
	if len(o.anims) > 1 {
		return usagef("an .abc output samples one clip; give one -anim")
	}
	if len(o.anims) == 1 && o.set["clip"] {
		return usagef("-clip picks a model's embedded clip and cannot be combined with -anim for an .abc output")
	}
	if o.set["clip"] && o.clipMode == "drop" {
		return usagef("-clip cannot be combined with -model-clips drop")
	}
	if o.fps < cutscene.MinGLTFExportFPS || o.fps > cutscene.MaxGLTFExportFPS {
		return usagef("-fps must be between %d and %d, got %d", cutscene.MinGLTFExportFPS, cutscene.MaxGLTFExportFPS, o.fps)
	}

	sc, ds, err := sceneclothedit1.Load(o.scenePath, scenecore2.LoadOptions{})
	if err != nil && !errors.Is(err, scenecore2.ErrNotBuilt) {
		return err
	}
	if err != nil && !diag.HasErrors(ds) {
		return err
	}
	doc := exportResult{result: result{Version: jsonVersion, Command: "export", Diagnostics: ds}, Scene: o.scenePath, Format: "abc", Only: o.only}
	if len(o.anims) == 1 {
		doc.Anim = o.anims[0].file
	}
	if diag.HasErrors(ds) || sc.Built == nil {
		return a.finish(o.asJSON, &doc, &doc.result)
	}
	restoreVis, err := scenecore6.ApplyVisibility(sc.Built, o.only, nil)
	if err != nil {
		return usagef("-only: %v", strings.TrimPrefix(err.Error(), "-isolate: "))
	}
	defer restoreVis()

	opts := authorbuild.AlembicExportOptions{Clip: strings.TrimSpace(o.clip), FPS: o.fps, Space: "object", Static: o.clipMode == "drop"}
	name := ""
	if len(o.anims) == 1 {
		spec := o.anims[0]
		clip, ads, err := animimport.Load(spec.file, sc, animimport.Options{FPS: o.fps})
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ads...)
		diag.Sort(doc.Diagnostics)
		if diag.HasErrors(ads) || clip == nil {
			return a.finish(o.asJSON, &doc, &doc.result)
		}
		name = spec.name
		if name == "" {
			name = cutsceneClipBase(spec.file)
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
	if err := os.MkdirAll(filepath.Dir(o.out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(o.out, data); err != nil {
		return err
	}
	doc.File, doc.Bytes, doc.Triangles, doc.Alembic = o.out, len(data), rep.Triangles, &rep
	if rep.Frames > 1 {
		doc.FPS, doc.Animations, doc.AnimationNames = o.fps, 1, []string{rep.Clip}
	}
	if !o.asJSON {
		fmt.Fprintf(a.stdout, "%s (%d bytes, %d meshes x %d frames", o.out, len(data), rep.Meshes, rep.Frames)
		if rep.Clip != "" {
			fmt.Fprintf(a.stdout, ", clip %s", rep.Clip)
		}
		fmt.Fprintln(a.stdout, ")")
	}
	return a.finish(o.asJSON, &doc, &doc.result)
}
