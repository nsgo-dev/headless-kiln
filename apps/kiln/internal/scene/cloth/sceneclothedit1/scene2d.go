package sceneclothedit1

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
)

// imageResolver2D gives sceneformat.Build the images of tilesets and Tiled and LDtk maps as file bytes. Without an Image method Build leaves them bare URIs, which softraster.RenderOps, the rasterizer render.Frame2D draws with, cannot load, so their tiles drew nothing (https://github.com/nsgo-dev/nsgo-game/issues/4109).
type imageResolver2D struct{ *project.Resolver }

// Image reads the image at the project path p.
func (r imageResolver2D) Image(p string) (core.ImageSource, error) {
	data, err := r.ReadFile(p)
	if err != nil {
		return core.ImageSource{}, err
	}
	return core.ImageSource{URI: p, Data: data}, nil
}

func (s *Scene) Load2D(resolver *project.Resolver) ([]diag.Diagnostic, error) {
	schemaDs := s.checkSchema()
	doc, perr := sceneformat.ParseWith(s.Data, sceneformat.ParseOptions{File: s.Path})
	if perr != nil {
		pd := s.parseDiag(perr)
		ds := schemaDs
		if pd.Field == "" || !slices.ContainsFunc(schemaDs, func(d diag.Diagnostic) bool { return d.Field == pd.Field }) {
			ds = append(ds, pd)
		}
		return ds, scenecore2.ErrNotBuilt
	}
	for i := range schemaDs {
		schemaDs[i].Severity = diag.Warning
	}
	ds := schemaDs
	s.Src = doc
	_, s.paths = scenefbx.ObjectPaths(doc)

	built := doc.Clone()
	for attempt := 1; ; attempt++ {
		b, err := sceneformat.Build(built, imageResolver2D{resolver})
		if err == nil {
			s.Built2D = b
			break
		}
		f := scenemarina.SplitBuildError2D(built, err)
		ds = append(ds, s.buildDiag2D(f, err))
		if f.Object == "" || attempt == scenemarina.MaxBuildAttempts || !scenemarina.RemoveObject(built, f.Object) {
			break
		}
		s.Skipped = append(s.Skipped, f.Object)
		ds = append(ds, s.skippedDiag(f.Object))
	}
	s.Doc = built
	s.Order, _ = scenefbx.ObjectPaths(built)
	if s.Built2D == nil {
		return ds, scenecore2.ErrNotBuilt
	}
	return ds, nil
}

// buildDiag2D reports a failed 2D build, placed on the object and, for an atlas or frame it cannot find, on the sprite field naming it.
func (s *Scene) buildDiag2D(f scenemarina.BuildFailure, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: s.Path, Object: f.Object, Message: strings.TrimPrefix(f.Detail, "sceneformat: ")}
	if errors.Is(err, fs.ErrNotExist) {
		d.Code = diag.CodeMissingAsset
		d.Fix = fmt.Sprintf("create the file, or correct the path: it is relative to the project root %q", s.Root2D)
	}
	switch f.Field {
	case "sprite.atlas":
		// sceneformat wraps the resolver's error in "resolve atlas %q: "; the resolver's own error says what is wrong.
		var fe *sceneformat.FieldError
		if errors.As(err, &fe) {
			if inner := errors.Unwrap(fe.Err); inner != nil {
				d.Message = strings.TrimPrefix(inner.Error(), "project: ")
			}
		}
		if errors.Is(err, project.ErrAtlasNotFound) {
			d.Code = diag.CodeMissingAsset
			d.Fix = fmt.Sprintf("add %s.json, a TexturePacker (JSON hash or array) or Aseprite atlas whose meta.image names its PNG, under the project root %q, or name the atlas by its path from there without .json; kiln sprite -atlas-format texturepacker writes one", path.Base(f.Asset), s.Root2D)
		}
	case "sprite.frame":
		if errors.Is(err, sceneformat.ErrMissingFrame) {
			d.Fix = "name a frame the atlas JSON lists under frames"
		}
	}
	// A failure inside another file the scene names, such as a YAML tileset that does not parse, carries that file's line; the scene's own field would only say which reference led there.
	if le, ok := loaderr.As(err); ok && le.File != "" && le.Line > 0 {
		if ld, ok := diag.FromLoadErr(err, diag.StageBuild); ok {
			ld.Code, ld.Object = d.Code, f.Object
			if !filepath.IsAbs(ld.File) {
				ld.File = filepath.Join(s.Root2D, filepath.FromSlash(ld.File))
			}
			return ld
		}
	}
	if f.Object == "" {
		// Tilemap failures belong to a layer, not an object, so they come as a bare *sceneformat.FieldError.
		var fe *sceneformat.FieldError
		if errors.As(err, &fe) && len(fe.Path) > 0 {
			d.Field = scenefbx.FieldPath(fe.Path)
		}
		d.Locate(s.Data)
		return d
	}
	d.Field, d.Line, d.Column = s.Locate(f.Object, f.Field)
	if f.Field != "" && !s.spells(f.Object, f.Field) {
		d.Field, d.Line, d.Column = s.Locate(f.Object, "")
	}
	return d
}
