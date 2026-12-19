package sceneprojectbake

import (
	"errors"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestToonCharacterRefusesLODs(t *testing.T) {
	b := colorBuilt(render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}, nil)
	b.Drawables[0].Parts[0].LODs = []scenemodel.PartLOD{{}}
	_, _, err := sceneface.ToonCharacter(b, scenefbx.ToonOptions{})
	if me, ok := errors.AsType[*scenemesh.MeshModifierError](err); !ok || me.Modifier != "-toon" {
		t.Errorf("err = %v, want a -toon MeshModifierError", err)
	}
}
