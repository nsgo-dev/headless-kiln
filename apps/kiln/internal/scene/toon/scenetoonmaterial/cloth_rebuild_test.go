package scenetoonmaterial

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestSheerGarmentKeepsToonLook checks that a sheer piece with an outline still exports its toon look: a blended surface draws no outline, so a look with one would not match the material and the file would carry the piece unshaded.
func TestSheerGarmentKeepsToonLook(t *testing.T) {
	var cloth scenemodel.Material
	scenefbx.ToonPresets[scenefbx.ToonCloth].Apply(&cloth)
	look := scenegarments.GarmentLook(cloth)
	look.Outline = &scenefbx.ToonOutline{Color: "#324552", Width: 1.5}
	var parts []scenemodel.Part
	for i, a := range []float64{1, 0.55} {
		m := scenegarments.GarmentMat(garment.Material{Name: fmt.Sprintf("Piece%d", i), Color: [3]float64{0.6, 0.75, 0.85}, Alpha: a, Outline: 1}, look)
		parts = append(parts, scenemodel.Part{MaterialID: uint32(i + 1), Material: m})
	}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode(scenegarments.OutfitName), Parts: parts}}}
	looks := PartToonLooks(b, nil)
	for _, p := range parts {
		if _, ok := looks[p.MaterialID]; !ok {
			t.Errorf("%s (alpha %v) has no toon look to export", p.Material.Name, p.Material.BaseColor.W)
		}
	}
}
