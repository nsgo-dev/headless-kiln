package renderpasses

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Pass names accepted by -passes.
const (
	PassBeauty = "beauty"
	PassUnlit  = "unlit"
	PassDepth  = "depth"
	PassNormal = "normal"
	PassID     = "id"
	PassAO     = "ao"
)

// AllPasses lists every pass expanded by -passes all, in deterministic order.
var AllPasses = []string{
	PassBeauty, PassUnlit, PassDepth, PassNormal, PassID, PassAO,
	PassPosition, PassUV, PassMaterialID, PassMist,
	PassRoughness, PassMetallic, PassEmission, PassAlbedo,
	PassDiffuse, PassSpecular, PassVelocity,
	PassCryptomatte, PassVariance,
}

// ObjectIDMap returns a map from lowercase "#rrggbb" hex colours (as written by ShadingObjectID) to scene object IDs for every rendered object in b.
func ObjectIDMap(b *scenemodel.Built) map[string]string {
	if b == nil {
		return nil
	}
	out := make(map[string]string)
	add := func(id string) {
		if id == "" {
			return
		}
		c := scenemodel.ObjectIDColor(id)
		hex := fmt.Sprintf("#%02x%02x%02x", uint8(c>>24), uint8(c>>16), uint8(c>>8))
		out[hex] = id
	}
	for _, d := range b.Drawables {
		if d != nil {
			add(d.Object)
		}
	}
	for _, t := range b.TerrainList {
		if t != nil {
			add(t.Object)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
