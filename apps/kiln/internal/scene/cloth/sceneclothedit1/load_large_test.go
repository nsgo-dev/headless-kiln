package sceneclothedit1

import (
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile/modelfiletest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// TestLoadLargeModel loads a scene with a model that decodes to more than NSGo Game's default limit.
func TestLoadLargeModel(t *testing.T) {
	glb := modelfiletest.Large(t)
	scene := "version: 4\nname: Large\nlayers:\n  - name: main\n    objects:\n      - {id: large, model: large.glb}\n"
	if _, ds, err := LoadBytes("large.scene.yaml", []byte(scene), scenecore2.LoadOptions{FS: fstest.MapFS{"large.glb": {Data: glb}}}); err != nil {
		t.Fatalf("%v %v", err, ds)
	}
}
