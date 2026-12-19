package scene

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// Is2D reports whether doc is a 2D scene: one with no 3D content (sceneformat.SceneDoc.Has3D, the rule NSGo Game uses to choose its 3D path) that draws something 2D, a sprite, particle emitter or tilemap, or sets a virtual viewport. A document with neither stays on the 3D path, which reports what it lacks.
func Is2D(doc *sceneformat.SceneDoc) bool {
	if doc == nil || doc.Has3D() {
		return false
	}
	if doc.VirtualWidth > 0 || doc.VirtualHeight > 0 || len(doc.Tilemaps) > 0 {
		return true
	}
	for _, l := range doc.Layers {
		if l.Tilemap != nil {
			return true
		}
	}
	found := false
	walkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Sprite != nil || o.Particles != nil {
			found = true
		}
	})
	return found
}

// IsScene2DFile reports whether the scene file at path parses and is a 2D scene (Is2D). A file that cannot be read or parsed reports false, so the 3D path reports why.
func IsScene2DFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return IsScene2DBytes(path, data)
}

// IsScene2DBytes reports whether raw scene YAML parses and is a 2D scene (Is2D).
func IsScene2DBytes(file string, data []byte) bool {
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: file})
	return err == nil && Is2D(doc)
}

// Load2D reads the 2D scene file at path and builds it with NSGo Game's sceneformat.Build, reporting the schema, parse and build problems as diagnostics placed on their lines, as Load does for 3D scenes. Assets resolve through NSGo Game's project.Resolver from the project root: the nearest directory above the scene holding a game.yaml, else the scene's own directory. A sprite's atlas is the path of a TexturePacker or Aseprite JSON file without .json, from the project root or by its base name. On success the Scene's Built2D is set and Built stays nil.
func Load2D(path string) (*Scene, []diag.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	root, rel := projectRoot(path)
	fsys := os.DirFS(root)
	s := &Scene{Path: path, Dir: filepath.Dir(path), Data: data, fsys: fsys, Root2D: filepath.ToSlash(root)}
	ds, err := s.load2D(project.NewResolver(fsys).ForScene(rel))
	diag.Sort(ds)
	return s, ds, err
}

// Load2DFS reads the 2D scene at scenePath from fsys and builds it with NSGo Game's sceneformat.Build, confined strictly to fsys.
// The project root is the nearest ancestor directory within fsys containing game.yaml, or the scene's directory.
func Load2DFS(fsys fs.FS, scenePath string) (*Scene, []diag.Diagnostic, error) {
	if fsys == nil {
		return nil, nil, errors.New("scene: nil filesystem")
	}
	clean := path.Clean(filepath.ToSlash(scenePath))
	if !fs.ValidPath(clean) || clean == "." {
		return nil, nil, fmt.Errorf("scene: invalid scene path %q", scenePath)
	}
	data, err := fs.ReadFile(fsys, clean)
	if err != nil {
		return nil, nil, err
	}
	rootDir, rel := projectRootFS(fsys, clean)
	rootFS := fsys
	if rootDir != "." {
		rootFS, err = fs.Sub(fsys, rootDir)
		if err != nil {
			return nil, nil, err
		}
	}
	s := &Scene{Path: clean, Dir: path.Dir(clean), Data: data, fsys: rootFS, Root2D: rootDir}
	ds, err := s.load2D(project.NewResolver(rootFS).ForScene(rel))
	diag.Sort(ds)
	return s, ds, err
}

// projectRootFS finds the nearest ancestor directory of clean inside fsys holding game.yaml, else path.Dir(clean).
func projectRootFS(fsys fs.FS, clean string) (string, string) {
	dir := path.Dir(clean)
	for d := dir; ; {
		cand := project.FileName
		if d != "." {
			cand = path.Join(d, project.FileName)
		}
		if _, err := fs.Stat(fsys, cand); err == nil {
			rel := clean
			if d != "." {
				rel = strings.TrimPrefix(clean, d+"/")
			}
			return d, rel
		}
		if d == "." {
			break
		}
		d = path.Dir(d)
	}
	return dir, path.Base(clean)
}

// projectRoot returns the directory a 2D scene's assets resolve from, the nearest one at or above the scene holding a game.yaml or else the scene's directory, and the scene's slash-separated path from it.
func projectRoot(scenePath string) (string, string) {
	dir := filepath.Dir(scenePath)
	abs, err := filepath.Abs(dir)
	if err == nil {
		for d := abs; ; {
			if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
				if r, err := filepath.Rel(d, filepath.Join(abs, filepath.Base(scenePath))); err == nil {
					return d, filepath.ToSlash(r)
				}
				break
			}
			up := filepath.Dir(d)
			if up == d {
				break
			}
			d = up
		}
	}
	return dir, filepath.Base(scenePath)
}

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

func (s *Scene) load2D(resolver *project.Resolver) ([]diag.Diagnostic, error) {
	schemaDs := s.checkSchema()
	doc, perr := sceneformat.ParseWith(s.Data, sceneformat.ParseOptions{File: s.Path})
	if perr != nil {
		pd := s.parseDiag(perr)
		ds := schemaDs
		if pd.Field == "" || !slices.ContainsFunc(schemaDs, func(d diag.Diagnostic) bool { return d.Field == pd.Field }) {
			ds = append(ds, pd)
		}
		return ds, ErrNotBuilt
	}
	for i := range schemaDs {
		schemaDs[i].Severity = diag.Warning
	}
	ds := schemaDs
	s.src = doc
	_, s.paths = objectPaths(doc)

	built := doc.Clone()
	for attempt := 1; ; attempt++ {
		b, err := sceneformat.Build(built, imageResolver2D{resolver})
		if err == nil {
			s.Built2D = b
			break
		}
		f := splitBuildError2D(built, err)
		ds = append(ds, s.buildDiag2D(f, err))
		if f.object == "" || attempt == maxBuildAttempts || !removeObject(built, f.object) {
			break
		}
		s.Skipped = append(s.Skipped, f.object)
		ds = append(ds, s.skippedDiag(f.object))
	}
	s.Doc = built
	s.Order, _ = objectPaths(built)
	if s.Built2D == nil {
		return ds, ErrNotBuilt
	}
	return ds, nil
}

// buildDiag2D reports a failed 2D build, placed on the object and, for an atlas or frame it cannot find, on the sprite field naming it.
func (s *Scene) buildDiag2D(f buildFailure, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: s.Path, Object: f.object, Message: strings.TrimPrefix(f.detail, "sceneformat: ")}
	if errors.Is(err, fs.ErrNotExist) {
		d.Code = diag.CodeMissingAsset
		d.Fix = fmt.Sprintf("create the file, or correct the path: it is relative to the project root %q", s.Root2D)
	}
	switch f.field {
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
			d.Fix = fmt.Sprintf("add %s.json, a TexturePacker (JSON hash or array) or Aseprite atlas whose meta.image names its PNG, under the project root %q, or name the atlas by its path from there without .json; kiln sprite -atlas-format texturepacker writes one", path.Base(f.asset), s.Root2D)
		}
	case "sprite.frame":
		if errors.Is(err, sceneformat.ErrMissingFrame) {
			d.Fix = "name a frame the atlas JSON lists under frames"
		}
	}
	// A failure inside another file the scene names, such as a YAML tileset that does not parse, carries that file's line; the scene's own field would only say which reference led there.
	if le, ok := loaderr.As(err); ok && le.File != "" && le.Line > 0 {
		if ld, ok := diag.FromLoadErr(err, diag.StageBuild); ok {
			ld.Code, ld.Object = d.Code, f.object
			if !filepath.IsAbs(ld.File) {
				ld.File = filepath.Join(s.Root2D, filepath.FromSlash(ld.File))
			}
			return ld
		}
	}
	if f.object == "" {
		// Tilemap failures belong to a layer, not an object, so they come as a bare *sceneformat.FieldError.
		var fe *sceneformat.FieldError
		if errors.As(err, &fe) && len(fe.Path) > 0 {
			d.Field = fieldPath(fe.Path)
		}
		d.Locate(s.Data)
		return d
	}
	d.Field, d.Line, d.Column = s.Locate(f.object, f.field)
	if f.field != "" && !s.spells(f.object, f.field) {
		d.Field, d.Line, d.Column = s.Locate(f.object, "")
	}
	return d
}

// fieldPath writes a sceneformat.FieldError path the way loaderr.Path does, such as "layers[0].tilemap.tileLayers[0].rows[0]".
func fieldPath(steps []string) string {
	parts := make([]any, len(steps))
	for i, s := range steps {
		if n, err := strconv.Atoi(s); err == nil {
			parts[i] = n
		} else {
			parts[i] = s
		}
	}
	return loaderr.Path(parts...)
}
