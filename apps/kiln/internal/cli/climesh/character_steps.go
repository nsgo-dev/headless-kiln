package climesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
)

// paintedFace reports whether the model at path has eyes and a mouth painted in its texture, which the vrm set moves with decals; the model's own load errors surface in the step that adds the shapes.
func PaintedFace(path string) bool {
	sc, ds, err := LoadMeshInput(path)
	if err != nil || diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return false
	}
	return sceneface.HasPaintedFace(sc.Built)
}
