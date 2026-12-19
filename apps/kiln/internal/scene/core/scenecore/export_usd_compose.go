package scenecore

import (
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// USDVariant is one variant of the materialVariant set EncodeUSDA writes (SolidOptions.USDVariants): Built is the scene exported again with the variant's materials, as a model's KHR_materials_variants variant selects them, so its drawables and parts pair one to one with the exported scene's.
type USDVariant struct {
	Name  string
	Built *scenemodel.Built
}
