package scatterplacement

import (
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Apply bakes the placement into a new scene of the baked terrain through NSGo Game's own sceneformat.ApplyPlacement, as a game's tooling would, so its instances can be compared with kiln's baked scatter.
func (r *Result) Apply(name string) (*sceneformat.SceneDoc, *sceneformat.PlacementApplyResult, error) {
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Layers: []sceneformat.LayerDoc{{
			Name:    "world",
			Objects: []sceneformat.ObjectDoc{{ID: "terrain", Terrain: r.Report.Terrain}},
		}},
	}
	res, err := sceneformat.ApplyPlacement(doc, r.Placement, sceneformat.PlacementSceneOptions{
		Layer:       "world",
		Source:      name + ".placement.yaml",
		Heightmap:   r.Input.Heightmap,
		DensityMaps: r.Input.DensityMaps,
	})
	if err != nil {
		return nil, nil, err
	}
	return doc, res, nil
}
