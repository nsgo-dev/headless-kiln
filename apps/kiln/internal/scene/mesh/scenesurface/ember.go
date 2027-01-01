package scenesurface

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// Ember is coal that burns: black crust and grey ash over what glows red, orange and yellow. Of one colour it looks like painted plastic.
	Ember Surface = "ember"
	// Bread is a baked crust, brown on top.
	Bread Surface = "bread"
)

// emberWords in the name of a material that glows say that it is burning coal. A flame is none: it has no crust. coalWords alone say that it is coal, which may be cold.
var (
	emberWords = words("ember embers cinder cinders fire firebed coal coals charcoal briquette briquettes")
	coalWords  = words("coal coals charcoal briquette briquettes cinder cinders")
	flameWords = words("flame flames torch candle lamp lantern light engine truck extinguisher hydrant place")
)

func named(m *scenemodel.Material, of map[string]bool) bool {
	return slices.ContainsFunc(nameWords(m.Name), func(w string) bool { return of[w] })
}

// burning reports whether m is coal that burns: its name says so and its light, or its colour when it gives off none, is that of a fire, from red to yellow.
func burning(m *scenemodel.Material) bool {
	e := emberLight(m)
	return m.AlphaMode == render3d.AlphaOpaque && !m.Unlit && m.EmissiveTexture == nil && named(m, emberWords) && !named(m, flameWords) && e.X > 0.1 && e.Y <= 0.75*e.X && e.Z <= 0.35*e.X
}

// emberLight is the light that m gives off, or its colour when it gives off none.
func emberLight(m *scenemodel.Material) math3d.Vec3 {
	if e := m.Emissive; max(e.X, e.Y, e.Z) > 0 {
		return e
	}
	return math3d.Vec3{X: m.BaseColor.X, Y: m.BaseColor.Y, Z: m.BaseColor.Z}
}

// emberHeat is how hot the colour of m's light says its coals are, the more yellow the hotter.
func emberHeat(m *scenemodel.Material) float64 {
	e := emberLight(m)
	return 0.5 + 0.4*min(1, max(0, (float64(e.Y)/max(1e-6, float64(e.X))-0.04)/0.2))
}

// tongue reports whether p stands taller than it is wide, as a flame does and no coal.
func tongue(p *scenemodel.Part, world math3d.Mat4) bool {
	lo, hi := partBounds(p, world)
	return hi[1]-lo[1] > 1.5*max(hi[0]-lo[0], hi[2]-lo[2])
}

func partBounds(p *scenemodel.Part, world math3d.Mat4) (lo, hi vec) {
	lo, hi = vec{math.Inf(1), math.Inf(1), math.Inf(1)}, vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, q := range worldPositions(p, world) {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], q[a]), max(hi[a], q[a])
		}
	}
	return lo, hi
}

// bank settles which parts burn: a standing flame is no ember, and cold coal that lies in a fire takes part in it, as a material of its own.
func bank(b *scenemodel.Built, surface map[*scenemodel.Part]Surface, name func(*scenemodel.Part) string) {
	type bounds struct{ lo, hi vec }
	var fires []bounds
	eachPart(b, func(p *scenemodel.Part, world math3d.Mat4) {
		if surface[p] != Ember {
			return
		}
		if named(&scenemodel.Material{Name: name(p)}, words("fire")) && tongue(p, world) {
			surface[p] = Plain
			return
		}
		lo, hi := partBounds(p, world)
		fires = append(fires, bounds{lo, hi})
	})
	if len(fires) == 0 {
		return
	}
	var material uint32
	eachPart(b, func(p *scenemodel.Part, _ math3d.Mat4) { material = max(material, p.MaterialID+1) })
	own := map[uint32]uint32{}
	eachPart(b, func(p *scenemodel.Part, world math3d.Mat4) {
		s, called := surface[p], name(p)
		if s == Ember || s == Plain || s == Kept || !named(&scenemodel.Material{Name: called}, coalWords) {
			return
		}
		lo, hi := partBounds(p, world)
		if !slices.ContainsFunc(fires, func(f bounds) bool {
			return hi[0] > f.lo[0] && lo[0] < f.hi[0] && hi[1] > f.lo[1] && lo[1] < f.hi[1] && hi[2] > f.lo[2] && lo[2] < f.hi[2]
		}) {
			return
		}
		if _, ok := own[p.MaterialID]; !ok {
			own[p.MaterialID] = material
			material++
		}
		surface[p], p.MaterialID, p.Material.Name = Ember, own[p.MaterialID], called+"_in_fire"
	})
}

func eachPart(b *scenemodel.Built, do func(p *scenemodel.Part, world math3d.Mat4)) {
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		for i := range d.Parts {
			do(&d.Parts[i], world)
		}
	}
}
