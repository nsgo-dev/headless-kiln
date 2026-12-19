package scenemeshops

import (
	"context"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyTiledProcTex puts res on every part of b. With a TileSize every part gets world-scale box-projected UVs (TileProjectUV) at that many metres per repeat across the texture's width, replacing any UVs it had, and repeating samplers; with a Strip, UVs that map every face onto the strip (TrimProjectUV). With neither the texture stretches once over the part's UVs, unwrapped into charts packed for an atlas of AtlasSize texels on parts without them.
func ApplyTiledProcTex(ctx context.Context, b *scenemodel.Built, res *sceneproctex.ProcTexResult, name string, o scenelod.TileOptions) error {
	tileSize, atlasSize, repeat := o.TileSize, o.AtlasSize, o.Repeat
	switch {
	case o.Strip != "":
		s, ok := res.Strip(o.Strip)
		if !ok {
			return fmt.Errorf("%s has no strip %q", res.Name, o.Strip)
		}
		// Half a texel in from each edge, so filtering stays inside the strip.
		inset := 0.5 / float64(res.Height)
		band := scenelod.TrimBand{V0: s.V0 + inset, V1: s.V1 - inset, Aspect: float64(res.Width) / float64(s.Height)}
		if _, err := ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVTrim: &band}); err != nil {
			return err
		}
		repeat = true
	case tileSize > 0:
		if _, err := ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVTile: scenelod.TileRepeat(tileSize, res.Width, res.Height)}); err != nil {
			return err
		}
		repeat = true
	case scenelod.BuiltNeedsUVs(b):
		if atlasSize == 0 {
			atlasSize = res.Width
		}
		if _, err := ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: atlasSize, UnwrapAtlasMax: max(atlasSize, 2048)}); err != nil {
			return err
		}
	}
	return sceneproctex.ApplyProcTexToBuilt(b, res, name, repeat)
}
