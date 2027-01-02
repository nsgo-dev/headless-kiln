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
	if err := t.take(b); err != nil {
		return nil, err
	}
	return t.scene.Render(cam, opts)
}

// Prepare has the GPU's driver compile what Render of b as it is now will need, while t goes on to another picture. A nil Tracer leaves it to Render.
func (t *Tracer) Prepare(b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions) error {
	if t == nil {
		return nil
	}
	if err := t.take(b); err != nil {
		return err
	}
	return t.scene.Prepare(cam, opts)
}

// take makes b as it is now the scene of t.
func (t *Tracer) take(b *scenemodel.Built) (err error) {
	if t.scene == nil {
		t.scene, err = lightbake.PrepareCameraScene(b)
		return err
	}
	return t.scene.Update(b)
}

// Close lets go of what t holds. Call it before closing the device t rendered on.
func (t *Tracer) Close() {
	if t != nil && t.scene != nil {
		t.scene.Close()
		t.scene = nil
	}
}
