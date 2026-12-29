package climesh

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// SceneRef is the path the scene file at scene names the file target by: relative to the scene's own directory, which NSGo Game does not let a path leave.
func SceneRef(scene, target string) (string, error) {
	absScene, err := filepath.Abs(scene)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(filepath.Dir(absScene), absTarget)
	if err != nil || !filepath.IsLocal(rel) {
		return "", clicore.Usagef("the scene %q must be in the directory of %q or above it, so it can name the file without '..'", scene, target)
	}
	return filepath.ToSlash(rel), nil
}

// MoveSceneRefs makes doc, read from the scene file in, name its files from the directory of out, the scene file it is about to be written to, and refuses an out that cannot name them. A path that is no file beside in is left alone: it is relative to an asset root, which writing the scene elsewhere does not move. With out "-", which has no directory, doc keeps its paths.
func MoveSceneRefs(doc *sceneformat.SceneDoc, in, out string) error {
	if out == "-" {
		return nil
	}
	absIn, err := filepath.Abs(in)
	if err != nil {
		return err
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	inDir, outDir := filepath.Dir(absIn), filepath.Dir(absOut)
	if inDir == outDir {
		return nil
	}
	// Files that name others, such as an instanced scene, are read before and after, since theirs are not rewritten.
	before, beforeErr := sceneformat.Dependencies(doc, sceneformat.FSAssets{FS: os.DirFS(inDir)})

	var refErr error
	moveFilePaths(reflect.ValueOf(doc), func(p string) string {
		if refErr != nil || path.Ext(p) == "" || !isFile(filepath.Join(inDir, filepath.FromSlash(p))) {
			return p
		}
		ref, err := SceneRef(out, filepath.Join(inDir, filepath.FromSlash(p)))
		if err != nil {
			refErr = clicore.Usagef("the output scene %q must be in the directory of %q or above it, so it can name %q without '..'", out, in, p)
			return p
		}
		return ref
	})
	if refErr != nil {
		return refErr
	}
	if beforeErr != nil {
		return nil
	}
	return checkSceneFiles(doc, before, in, out)
}

// SceneInstanceRef is SceneRef for a scene that another at scene instances. The paths in it are read from the directory of the one that instances it, so it refuses a scene whose files are not found from there.
func SceneInstanceRef(scene, target string) (string, error) {
	ref, err := SceneRef(scene, target)
	if err != nil || filepath.Clean(filepath.Dir(scene)) == filepath.Clean(filepath.Dir(target)) {
		return ref, err
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		return "", err
	}
	doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: target})
	if err != nil {
		return "", fmt.Errorf("parse scene %s: %w", target, err)
	}
	before, err := sceneformat.Dependencies(doc, sceneformat.FSAssets{FS: os.DirFS(filepath.Dir(target))})
	if err != nil {
		return ref, nil
	}
	return ref, checkSceneFiles(doc, before, target, scene)
}

// checkSceneFiles refuses out for doc when a file doc needs, itself or through a scene or material it names, was found from the directory of in, as before lists, and is not from the directory of out.
func checkSceneFiles(doc *sceneformat.SceneDoc, before []sceneformat.Dependency, in, out string) error {
	after, err := sceneformat.Dependencies(doc, sceneformat.FSAssets{FS: os.DirFS(filepath.Dir(out))})
	if err != nil {
		return clicore.Usagef("the output scene %q must be beside %q, whose files name others by their path from there: %v", out, in, err)
	}
	lost := func(d sceneformat.Dependency, scene string) bool {
		return path.Ext(d.Path) != "" && !isFile(filepath.Join(filepath.Dir(scene), filepath.FromSlash(d.Path)))
	}
	was := map[string]bool{}
	for _, d := range before {
		was[d.Path] = lost(d, in)
	}
	for _, d := range after {
		if !was[d.Path] && lost(d, out) {
			return clicore.Usagef("the output scene %q must be beside %q, whose files name %q by its path from there", out, in, d.Path)
		}
	}
	return nil
}

func isFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

// moveFilePaths replaces every string v holds, but for ids and names, with move of it.
func moveFilePaths(v reflect.Value, move func(string) string) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			moveFilePaths(v.Elem(), move)
		}
	case reflect.Interface:
		if v.IsNil() || !v.CanSet() {
			return
		}
		c := reflect.New(v.Elem().Type()).Elem()
		c.Set(v.Elem())
		moveFilePaths(c, move)
		v.Set(c)
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Field(i)
			if f.IsExported() && f.Name != "ID" && f.Name != "Name" {
				moveFilePaths(v.Field(i), move)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			moveFilePaths(v.Index(i), move)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			c := reflect.New(v.Type().Elem()).Elem()
			c.Set(v.MapIndex(k))
			moveFilePaths(c, move)
			v.SetMapIndex(k, c)
		}
	case reflect.String:
		if v.CanSet() && !strings.ContainsAny(v.String(), "\n\\") {
			v.SetString(move(v.String()))
		}
	}
}

// SceneOutputBeside is the default output of a command that writes a changed copy of the scene or model at in: beside it, named <stem>-<suffix>.scene.yaml, so the copy names the same files.
func SceneOutputBeside(in, suffix string) string {
	stem := clicore.MoodSceneStem(in)
	if clicore.IsMeshModel(in) {
		stem = strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	}
	return filepath.Join(filepath.Dir(in), fmt.Sprintf("%s-%s.scene.yaml", stem, suffix))
}
