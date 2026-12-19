package climesh

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sameFile reports whether a and b name the same file, by absolute path or, when both exist, by identity.
func SameFile(a, b string) bool {
	if fa, err := os.Stat(a); err == nil {
		if fb, err := os.Stat(b); err == nil {
			return os.SameFile(fa, fb)
		}
	}
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && aa == bb
}

// bodyShapeOffsets works out the bone offsets of the -add-shapes body length sliders from the humanoid skeleton of the body at path.
func BodyShapeOffsets(body *scenemodel.Built, path string) (map[string][]scenebodyshapes.BodyBoneOffset, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return nil, fmt.Errorf("%s is not a .glb or .gltf file", filepath.Base(path))
	}
	gdoc, err := LoadGLTFModel(path)
	if err != nil {
		return nil, err
	}
	bm, err := animcore.DetectRigBoneMap(gdoc)
	if err != nil {
		return nil, err
	}
	return scenebodyshapes.BodyShapeOffsets(body, bm.Bones)
}
