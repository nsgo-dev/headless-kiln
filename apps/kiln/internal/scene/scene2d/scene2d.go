package scene2d

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
)

// Load2D reads the 2D scene file at path and builds it with NSGo Game's sceneformat.Build, reporting the schema, parse and build problems as diagnostics placed on their lines, as Load does for 3D scenes. Assets resolve through NSGo Game's project.Resolver from the project root: the nearest directory above the scene holding a game.yaml, else the scene's own directory. A sprite's atlas is the path of a TexturePacker or Aseprite JSON file without .json, from the project root or by its base name. On success the Scene's Built2D is set and Built stays nil.
func Load2D(path string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	root, rel := scenefbx.ProjectRoot(path)
	fsys := os.DirFS(root)
	s := &sceneclothedit1.Scene{Path: path, Dir: filepath.Dir(path), Data: data, Fsys: fsys, Root2D: filepath.ToSlash(root)}
	ds, err := s.Load2D(project.NewResolver(fsys).ForScene(rel))
	diag.Sort(ds)
	return s, ds, err
}

// Load2DFS reads the 2D scene at scenePath from fsys and builds it with NSGo Game's sceneformat.Build, confined strictly to fsys.
// The project root is the nearest ancestor directory within fsys containing game.yaml, or the scene's directory.
func Load2DFS(fsys fs.FS, scenePath string) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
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
	rootDir, rel := scenefbx.ProjectRootFS(fsys, clean)
	rootFS := fsys
	if rootDir != "." {
		rootFS, err = fs.Sub(fsys, rootDir)
		if err != nil {
			return nil, nil, err
		}
	}
	s := &sceneclothedit1.Scene{Path: clean, Dir: path.Dir(clean), Data: data, Fsys: rootFS, Root2D: rootDir}
	ds, err := s.Load2D(project.NewResolver(rootFS).ForScene(rel))
	diag.Sort(ds)
	return s, ds, err
}
