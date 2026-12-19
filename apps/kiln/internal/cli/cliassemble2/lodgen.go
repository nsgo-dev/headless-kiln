package cliassemble2

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lodgenFarCard bakes the far card of kiln lodgen -far-lod from b at rest with kiln billboard's cross-card bake, on the CPU so the same input gives the same bytes on every machine of a GOARCH, lit as kiln billboard lights a model without lights of its own. b is left as it was.
func (a *App) LodgenFarCard(b *scenemodel.Built, stem, mode string, atlasSize int, asJSON bool) (*sceneclothedit1.Scene, error) {
	if len(b.Lights) == 0 {
		defer scenecore8.ApplyStudioLighting(b)()
	}
	bounds, ok, err := scenecore8.TargetBounds(b, "")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("lodgen: model has no visible geometry for the far card")
	}
	c := &clicore.Common{Size: clicore.Size{W: 64, H: 64}, Ss: 1, Msaa: 4, Fxaa: "off", FxaaMode: rendercore.FXAAOff, Device: rendercore.DeviceCPU, Json: asJSON, Renders: true}
	k, err := a.bakeCrossCard(b, "", bounds, mode, atlasSize, true, c)
	if err != nil {
		return nil, err
	}
	name := stem + "_billboard"
	sc, _, err := scenevfx.BuildBillboardMesh(k.Spec(name, name+"_albedo.png", name+"_normal.png", scenevfx.DefaultBillboardAlphaCutoff, false))
	return sc, err
}
