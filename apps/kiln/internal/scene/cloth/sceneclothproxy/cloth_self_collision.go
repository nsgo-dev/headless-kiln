package sceneclothproxy

import (
	"errors"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// newClothSelfCollider builds the self-collision state; with a vertex group it reads the channel from the input mesh again so the shared mesh extraction keeps a single weight slot.
func newClothSelfCollider(norm *scenevertex.ClothSelfNorm, m *scenecore1.ClothMeshData, input *sceneclothedit1.Scene, color string, hasFloor bool, floorMin float64) (*scenevertex.ClothSelfCollider, error) {
	sc := &scenevertex.ClothSelfCollider{Norm: norm, HasFloor: hasFloor, FloorMin: floorMin}
	if norm.Channel != nil {
		wm, err := extractClothInputMesh(input, color, norm.Channel)
		if err != nil {
			return nil, errors.New(strings.Replace(err.Error(), "pressure vgroup", "self-collision vgroup", 1))
		}
		if len(wm.Particles) != len(m.Particles) {
			return nil, errors.New("clothsim: self-collision vgroup: mesh changed between reads")
		}
		w := scenevertex.ClothParticleWeights(wm)
		sc.Masked = make([]bool, len(w))
		for i, v := range w {
			sc.Masked[i] = v > 0
		}
	}
	return sc, nil
}
