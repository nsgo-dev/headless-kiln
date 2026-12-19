package scenefbx

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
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
	WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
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

// projectRootFS finds the nearest ancestor directory of clean inside fsys holding game.yaml, else path.Dir(clean).
func ProjectRootFS(fsys fs.FS, clean string) (string, string) {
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
func ProjectRoot(scenePath string) (string, string) {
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

// fieldPath writes a sceneformat.FieldError path the way loaderr.Path does, such as "layers[0].tilemap.tileLayers[0].rows[0]".
func FieldPath(steps []string) string {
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
