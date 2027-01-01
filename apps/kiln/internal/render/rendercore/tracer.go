package rendercore

import (
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Tracer path-traces the pictures of a run, which share the meshes, the textures and the structure for rays as long as these stay as they are. Its zero value is ready for use, and a nil Tracer keeps nothing.
type Tracer struct {
	scene *lightbake.CameraScene
}

// Render is lightbake.RenderCamera of b as it is now.
func (t *Tracer) Render(b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions) (*lightbake.CameraImage, error) {
	if t == nil {
		return lightbake.RenderCamera(b, cam, opts)
	}
	var err error
	if t.scene == nil {
		t.scene, err = lightbake.PrepareCameraScene(b)
	} else {
		err = t.scene.Update(b)
	}
	if err != nil {
		return nil, err
	}
	return t.scene.Render(cam, opts)
}

// Close lets go of what t holds. Call it before closing the device t rendered on.
func (t *Tracer) Close() {
	if t != nil && t.scene != nil {
		t.scene.Close()
		t.scene = nil
	}
}
