package modelfile_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile/modelfiletest"
)

func TestLoadsLargeModels(t *testing.T) {
	glb := modelfiletest.Large(t)
	fsys := fstest.MapFS{"large.glb": {Data: glb}}
	if _, err := modelfile.Load(glb, nil); err != nil {
		t.Errorf("Load: %v", err)
	}
	if _, err := modelfile.LoadFS(fsys, "large.glb"); err != nil {
		t.Errorf("LoadFS: %v", err)
	}
	if _, err := modelfile.LoadModelFS(fsys, "large.glb"); err != nil {
		t.Errorf("LoadModelFS: %v", err)
	}
}

// TestEveryCommandReadsLargeModels holds all of kiln to this package, since a command that reads a model with NSGo Game's own limit refuses what the others open.
func TestEveryCommandReadsLargeModels(t *testing.T) {
	direct := regexp.MustCompile(`\bgltf\.Load(FS|ModelFS)?\(|scenemodel\.NewAssets\(`)
	root := filepath.Join("..", "..", "..")
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "modelfile") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		for i, line := range strings.Split(string(src), "\n") {
			if direct.MatchString(line) && !strings.Contains(line, "MaxDecodedBytes(") && !strings.HasPrefix(strings.TrimSpace(line), "//") {
				t.Errorf("%s:%d reads models with NSGo Game's limit; use package modelfile or its MaxDecodedBytes: %s", path, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil || files < 100 {
		t.Fatalf("read %d files: %v", files, err)
	}
}
