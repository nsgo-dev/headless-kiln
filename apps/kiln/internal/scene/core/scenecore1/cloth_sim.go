package scenecore1

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type ClothMeshData struct {
	Positions      [][3]float64  `json:"-" yaml:"-" xml:"-"`
	Uvs            []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Indices        []uint32
	Material       scenemodel.Material `json:"-" yaml:"-" xml:"-"`
	IsGrid         bool                `json:"-" yaml:"-" xml:"-"`
	ResX, ResY     int                 `json:"-" yaml:"-" xml:"-"`
	VertToParticle []int
	Particles      [][3]float64
	ParticleTris   [][3]int `json:"-" yaml:"-" xml:"-"`
	// vertWeights is the pressure vertex group per mesh vertex, nil without one.
	VertWeights []float64 `json:"-" yaml:"-" xml:"-"`
}
