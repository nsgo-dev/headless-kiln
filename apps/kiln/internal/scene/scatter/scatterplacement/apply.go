package scatterplacement

import (
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Apply bakes the placement into a new scene of the baked terrain through NSGo Game's own sceneformat.ApplyPlacement, as a game's tooling would, so its instances can be compared with kiln's baked scatter. NSGo Game reads the density maps from the written files, as a game does, rather than from r.Input.
func (r *Result) Apply(name string) (*sceneformat.SceneDoc, *sceneformat.PlacementApplyResult, error) {
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Layers: []sceneformat.LayerDoc{{
			Name:    "world",
			Objects: []sceneformat.ObjectDoc{{ID: "terrain", Terrain: r.Report.Terrain}},
		}},
	}
	res, err := sceneformat.ApplyPlacement(doc, r.Placement, sceneformat.PlacementSceneOptions{
		FS:        r.FS(),
		Layer:     "world",
		Source:    name + ".placement.yaml",
		Heightmap: r.Input.Heightmap,
	})
	if err != nil {
		return nil, nil, err
	}
	return doc, res, nil
}

// FS holds r.Files at the root, as they lie beside each other once written.
func (r *Result) FS() fstest.MapFS {
	fsys := fstest.MapFS{}
	for _, f := range r.Files {
		fsys[f.Name] = &fstest.MapFile{Data: f.Data}
	}
	return fsys
}
