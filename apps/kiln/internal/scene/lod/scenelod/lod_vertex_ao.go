package scenelod

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Sources of BakeLODVertexAO.
const (
	// LODAOSourceLOD0 bakes LOD0 once and gives every coarser vertex the AO of the closest point of LOD0's surface, so the shading does not jump where the levels switch.
	LODAOSourceLOD0 = "lod0"
	// LODAOSourceSelf bakes every level's own vertices, each against LOD0's geometry as the occluder, so a coarser level keeps its own normals while its shadows stay LOD0's.
	LODAOSourceSelf = "self"
)

// LODVertexAOOptions configures BakeLODVertexAO.
type LODVertexAOOptions struct {
	Samples int
	// Source is LODAOSourceLOD0 or LODAOSourceSelf.
	Source string
	// Attr is COLOR_0, which the AO multiplies into existing colors or creates, or a further attribute ValidateVertexColorAttribute accepts, which LODVertexAO.WriteAttr writes into an exported GLB.
	Attr string
	// Distance is the AO ray length; 0 uses a quarter of LOD0's bounding diagonal.
	Distance float64
	Seed     int64
}

// LODVertexAOReport summarizes BakeLODVertexAO; Means holds each level's mean AO, finest first.
type LODVertexAOReport struct {
	Source   string  `json:"source"`
	Attr     string  `json:"attr"`
	Samples  int     `json:"samples"`
	Distance float64 `json:"distance"`
	// MultipliedParts counts the level parts whose existing COLOR_0 the AO multiplied into rather than created.
	MultipliedParts int       `json:"multipliedParts,omitempty"`
	Means           []float64 `json:"-"`
}

// lodAOTri is a triangle of LOD0's surface for the transfer: its world corners, unit face normal, the drawable it belongs to and its corners' AO.
type LodAOTri struct {
	D   *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Nrm [3]float64           `json:"-" yaml:"-" xml:"-"`
	Ao  [3]float64           `json:"-" yaml:"-" xml:"-"`
}

// lodAOClosest returns the triangle of LOD0's surface closest to pos among those of drawable d facing within 90 degrees of nrm, falling back to any of d's and then to any at all.
func LodAOClosest(surf *scenecore7.SurfaceBVH, tris []LodAOTri, d *scenemodel.Drawable, pos, nrm [3]float64) int32 {
	if ti, _ := surf.Closest(pos, func(ti int32) bool { return tris[ti].D == d && scenecore3.Dot3(tris[ti].Nrm, nrm) > 0 }); ti >= 0 {
		return ti
	}
	if ti, _ := surf.Closest(pos, func(ti int32) bool { return tris[ti].D == d }); ti >= 0 {
		return ti
	}
	ti, _ := surf.Closest(pos, nil)
	return ti
}
