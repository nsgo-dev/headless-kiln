package cliassemble3

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
)

// readBlendRigidWorld reads the rigid body world of the .blend file at path, nil when it has none or Blender mutes it, and the scene's frame rate.
func readBlendRigidWorld(path string) (*blendsim.RigidWorld, float64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, err
	}
	dir := filepath.Dir(path)
	open := func(p string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(p, "//"))))
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: open, FileName: filepath.Base(path)})
	if err != nil {
		return nil, 0, err
	}
	w, err := blendsim.ReadRigidWorld(sc, open)
	if err != nil && w == nil {
		return nil, 0, err
	}
	if w == nil || !w.Enabled || len(w.Bodies) == 0 {
		return nil, sc.FPS, nil
	}
	return w, sc.FPS, nil
}
