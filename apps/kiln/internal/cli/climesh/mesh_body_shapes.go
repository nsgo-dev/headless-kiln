package climesh

import (
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebodyshapes"
)

// addBodyShapes adds the -add-shapes body sliders to sc, loaded from path, on the humanoid bones kiln retargetmap finds in path's skeleton.
func AddBodyShapes(sc *sceneclothedit1.Scene, path string) ([]scenecore3.AddedShape, *scenebodyshapes.BodyShapesReport, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return nil, nil, clicore.Usagef("-add-shapes body needs a .glb or .gltf input, whose skeleton it maps to humanoid bones, not %s", filepath.Base(path))
	}
	gdoc, err := LoadGLTFModel(path)
	if err != nil {
		return nil, nil, err
	}
	bm, err := animcore.DetectRigBoneMap(gdoc)
	if err != nil {
		return nil, nil, clicore.Usagef("-add-shapes body: %v", err)
	}
	added, rep, err := sceneface.AddBodyShapes(sc.Built, bm.Bones)
	if err != nil {
		return nil, nil, clicore.Usagef("-add-shapes body: %v", err)
	}
	return added, rep, nil
}
