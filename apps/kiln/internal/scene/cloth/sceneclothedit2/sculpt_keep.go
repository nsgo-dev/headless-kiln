package sceneclothedit2

import (
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// SculptKeeps lists, brick by brick, the primitives that can take a share of the surface in one blend mode, so blending over a brick's list gives exactly the weights that blending over every primitive gives, at a fraction of the cost on a sculpt of hundreds of primitives. Its bricks are found on first use, and several goroutines may use it at once.
type SculptKeeps struct {
	f     *SculptField
	bands keepBands
	keeps sync.Map
}

// NewKeeps returns the lists for the weights BlendOf gives in mode with minK.
func (f *SculptField) NewKeeps(mode scenesculpt.BlendMode, minK float64) *SculptKeeps {
	return &SculptKeeps{f: f, bands: keepBands{color: mode == scenesculpt.BlendColour, paints: mode != scenesculpt.BlendShape, wide: minK}}
}

// SculptKeepCursor looks bricks up in a SculptKeeps for one goroutine, remembering the last brick, since a mesh's vertices follow one another through the same one.
type SculptKeepCursor struct {
	ks   *SculptKeeps
	key  [4]int64
	keep *scenesculpt.SculptKeep
}

// Cursor returns a lookup for one goroutine.
func (ks *SculptKeeps) Cursor() SculptKeepCursor { return SculptKeepCursor{ks: ks} }

// At returns the field of the surface tagged tag and the primitives to fold it over at (x, y, z) in sculpt space.
func (c *SculptKeepCursor) At(tag int32, x, y, z float64) (*SculptField, *scenesculpt.SculptKeep) {
	sf := c.ks.f.SurfaceField(tag)
	side := scenesculpt.SculptBrick * sf.InternalVoxel
	key := [4]int64{int64(math.Floor((x - sf.MinB[0]) / side)), int64(math.Floor((y - sf.MinB[1]) / side)), int64(math.Floor((z - sf.MinB[2]) / side)), int64(tag)}
	if c.keep != nil && key == c.key {
		return sf, c.keep
	}
	c.key = key
	if k, ok := c.ks.keeps.Load(key); ok {
		c.keep = k.(*scenesculpt.SculptKeep)
		return sf, c.keep
	}
	var p [3]float64
	for a := range 3 {
		p[a] = sf.MinB[a] + (float64(key[a])+0.5)*side
	}
	k := scenesculpt.KeepOf(func(k *scenesculpt.SculptKeep) {
		sf.boundBands(p[0], p[1], p[2], (scenesculpt.SculptBrickReach*math.Sqrt(3)+0.01)*sf.InternalVoxel, k, c.ks.bands)
	})
	actual, _ := c.ks.keeps.LoadOrStore(key, &k)
	c.keep = actual.(*scenesculpt.SculptKeep)
	return sf, c.keep
}
