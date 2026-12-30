package scenecore8

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyStudioLighting replaces b.Lights with a calibrated three-point lookdev rig (warm key with shadows, cool fill, neutral back rim, at about a quarter of the intensity for a scene drawn all in toon shading) and ensures soft studio ambient fill and backdrop sky when the scene lacks one.
// The returned closure restores b.Lights and b.Environment verbatim.
func ApplyStudioLighting(b *scenemodel.Built) func() {
	return scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: scenecore3.StudioPreset3Point})
}

// ApplyPreviewStudio lights b for a picture that is looked at to find faults rather than shipped: the 3-point rig in a room of softboxes, whose reflections show the shape of metal and the edges of flat faces, before a mid-grey backdrop.
func ApplyPreviewStudio(b *scenemodel.Built) func() {
	return scenecore7.ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: scenecore3.StudioPreset3Point, Softbox: true})
}

// PreviewDefaultStudio is ApplyPreviewStudio for a model without lights of its own, which was loaded under the plain rig; it leaves any other scene as it is.
func PreviewDefaultStudio(b *scenemodel.Built) func() {
	if !scenecore7.StudioLit(b) {
		return func() {}
	}
	return ApplyPreviewStudio(b)
}
