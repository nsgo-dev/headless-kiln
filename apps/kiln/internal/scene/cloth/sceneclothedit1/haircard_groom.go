package sceneclothedit1

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scatter/scenescatter"
)

// HairGroom returns the strands BuildHairCards or BuildHairCardsFromGuides traced, or nil for any other scene.
func (s *Scene) HairGroom() *scenescatter.HairGroom { return s.InternalHairGroom }
