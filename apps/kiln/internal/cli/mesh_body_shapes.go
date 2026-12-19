package cli

import (
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// addBodyShapes adds the -add-shapes body sliders to sc, loaded from path, on the humanoid bones kiln retargetmap finds in path's skeleton.
func addBodyShapes(sc *scene.Scene, path string) ([]scene.AddedShape, *scene.BodyShapesReport, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return nil, nil, usagef("-add-shapes body needs a .glb or .gltf input, whose skeleton it maps to humanoid bones, not %s", filepath.Base(path))
	}
	gdoc, err := loadGLTFModel(path)
	if err != nil {
		return nil, nil, err
	}
	bm, err := animcore.DetectRigBoneMap(gdoc)
	if err != nil {
		return nil, nil, usagef("-add-shapes body: %v", err)
	}
	added, rep, err := scene.AddBodyShapes(sc.Built, bm.Bones)
	if err != nil {
		return nil, nil, usagef("-add-shapes body: %v", err)
	}
	return added, rep, nil
}
