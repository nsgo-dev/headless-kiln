package sceneexportglb

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ValidateDepthLayer checks a -depth-layer value: finite and within NSGo Game's render3d.MaxDepthLayer either way.
func ValidateDepthLayer(layer float64) error {
	if math.IsNaN(layer) || math.IsInf(layer, 0) || math.Abs(layer) > float64(render3d.MaxDepthLayer) {
		return fmt.Errorf("must be a number from %v to %v, got %v", -render3d.MaxDepthLayer, render3d.MaxDepthLayer, layer)
	}
	return nil
}

// SetMaterialDepthLayer sets layer as the DepthLayer of every part of b whose material ExportGLB names material, so ExportGLB writes it as that material's extras.depthLayer, which NSGo Game's glTF loader (gltf.Material.DepthLayer) and scene loader (scenemodel.Material.DepthLayer) read back. A material with a higher layer draws over coplanar surfaces of a lower one (positive pulls toward the camera, 0 is unlayered). An error when no part's material has that name.
func SetMaterialDepthLayer(b *scenemodel.Built, material string, layer float32) error {
	found := false
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if p := &d.Parts[pi]; p.MaterialExportName() == material {
				p.Material.DepthLayer = layer
				found = true
			}
		}
	}
	if !found {
		return fmt.Errorf("depth layer: no material is named %q", material)
	}
	return nil
}
