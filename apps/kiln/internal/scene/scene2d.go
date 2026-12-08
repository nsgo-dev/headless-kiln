package scene

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/sceneformat"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// Has3D reports whether doc holds 3D content: an environment, or an object with a camera, light, mesh, model, grid map, terrain, CSG shape, 3D path, Z position, 3D rotation or Z scale. It is the rule NSGo Game's sceneformat uses to tell a 3D scene from a 2D one (sceneDocHas3D in pkg/sceneformat/vcam.go), which it does not export, so kiln keeps a copy (https://github.com/nsgo-dev/nsgo-game/issues/3655); scenes older than version 4 are always 2D.
func Has3D(doc *sceneformat.SceneDoc) bool {
	if doc == nil || doc.Version < 4 {
		return false
	}
	if doc.Environment != nil {
		return true
	}
	found := false
	walkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		if o.Camera != nil || o.Light != nil || o.Mesh != "" || o.Model != "" ||
			o.GridMap != "" || o.Terrain != "" || o.CSG != nil || o.Path3D != nil ||
			o.PosZ != 0 || o.RotX != 0 || o.RotY != 0 || o.RotZ != 0 || o.ScaleZ != nil {
			found = true
		}
	})
	return found
}

// Is2D reports whether doc is a 2D scene: one with no 3D content (Has3D) that draws something 2D, a sprite, particle emitter or tilemap, or sets a virtual viewport. A document with neither stays on the 3D path, which reports what it lacks.
func Is2D(doc *sceneformat.SceneDoc) bool {
	if doc == nil || Has3D(doc) {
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
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: path})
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
		b, err := sceneformat.Build(built, resolver)
		if err == nil {
			s.Built2D = b
			break
		}
		f := splitBuildErrorWith(buildPrefix2D, built, err)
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

var (
	// buildPrefix2D matches the prefix sceneformat.Build puts on an object's error (sceneformat build.go: "sceneformat: layer %q object %q: %w").
	buildPrefix2D = regexp.MustCompile(`^sceneformat: layer ` + quoted + ` object ` + quoted + `: `)
	// atlasFailed and frameMissing match sceneformat.Build's errors for an atlas the resolver does not load and a frame the atlas lacks (sceneformat build.go).
	atlasFailed  = regexp.MustCompile(`^sceneformat: resolve atlas ` + quoted + `: `)
	frameMissing = regexp.MustCompile(`^atlas ` + quoted + ` has no frame ` + quoted)
)

// buildDiag2D reports a failed 2D build, placed on the object and, for an atlas or frame it cannot find, on the sprite field naming it.
func (s *Scene) buildDiag2D(f buildFailure, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: s.Path, Object: f.object, Message: strings.TrimPrefix(f.detail, "sceneformat: ")}
	if errors.Is(err, fs.ErrNotExist) {
		d.Code = diag.CodeMissingAsset
		d.Fix = fmt.Sprintf("create the file, or correct the path: it is relative to the project root %q", s.Root2D)
	}
	if m := atlasFailed.FindStringSubmatch(f.detail); m != nil {
		name, _ := strconv.Unquote(m[1])
		inner := strings.TrimPrefix(f.detail[len(m[0]):], "project: ")
		f.field = "sprite.atlas"
		d.Message = inner
		if strings.HasPrefix(inner, fmt.Sprintf("atlas %q not found", name)) {
			d.Code = diag.CodeMissingAsset
			d.Fix = fmt.Sprintf("add %s.json, a TexturePacker (JSON hash or array) or Aseprite atlas whose meta.image names its PNG, under the project root %q, or name the atlas by its path from there without .json; kiln sprite -atlas-format texturepacker writes one", path.Base(name), s.Root2D)
		}
	} else if m := frameMissing.FindStringSubmatch(f.detail); m != nil {
		f.field = "sprite.frame"
		d.Fix = "name a frame the atlas JSON lists under frames"
	}
	if f.object == "" {
		d.Locate(s.Data)
		return d
	}
	d.Field, d.Line, d.Column = s.Locate(f.object, f.field)
	if f.field != "" && !s.spells(f.object, f.field) {
		d.Field, d.Line, d.Column = s.Locate(f.object, "")
	}
	return d
}
