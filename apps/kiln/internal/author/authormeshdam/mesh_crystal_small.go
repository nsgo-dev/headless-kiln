package authormeshdam

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
)

// mcrySmallFacets is the most triangles the small crystals of one model have.
const mcrySmallFacets = 6000

// holds reports whether p lies in the prism.
func (s *mcryPrismSpec) holds(p mcryVec3) bool {
	axis := mcryNorm(s.dir)
	d := mcrySub(p, s.origin)
	y := mcryDot(d, axis)
	if y < 0 || y > s.shaftLen+s.tipLen {
		return false
	}
	r := s.baseRadius + (s.topRadius-s.baseRadius)*min(y/s.shaftLen, 1)
	if over := y - s.shaftLen; over > 0 {
		r *= 1 - over/s.tipLen
	}
	return mcryLen(mcrySub(d, mcryScale(axis, y))) < r
}

// mcryAddSmall grows small crystals over the rock about the feet of the large ones, or over the hollow of a geode, and returns how many found a place.
func mcryAddSmall(cry, base *mcryBuilder, opts MeshCrystalOptions) int {
	var d sceneplume.Druse
	var bare func(p sceneplume.Vec) bool
	switch opts.Style {
	case mcryStyleCluster:
		d = sceneplume.Druse{Length: 0.26, Least: 0.16, At: &sceneplume.Vec{0, 0.2, 0}, Radius: 0.52}
	case mcryStyleSpire:
		d = sceneplume.Druse{Length: 0.3, Least: 0.14, At: &sceneplume.Vec{0, 0.18, 0}, Radius: 0.44}
	case mcryStyleGeode:
		// Only the hollow is lined, which lies within its radius of the middle and below the rim.
		middle := mcryVec3{0, mcryGeodeMiddle, 0}
		d = sceneplume.Druse{Length: 0.15, Least: 0.3, At: &sceneplume.Vec{middle.x, middle.y, middle.z}, Radius: 0.7}
		bare = func(p sceneplume.Vec) bool {
			r := mcrySub(mcryVec3{p[0], p[1], p[2]}, middle)
			return mcryLen(r) > 1.05*mcryGeodeHollow || mcryDot(r, mcryGeodeAxis()) > -0.04
		}
	default:
		return 0
	}
	if len(base.idx) == 0 {
		return 0
	}
	d.Most = mcrySmallFacets
	tris := make([][3]sceneplume.Vec, 0, len(base.idx)/3)
	for i := 0; i < len(base.idx); i += 3 {
		var t [3]sceneplume.Vec
		for k := range t {
			p := base.pos[base.idx[i+k]]
			t[k] = sceneplume.Vec{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		tris = append(tris, t)
	}
	body := sceneplume.MeshBody(tris)
	body.Bare = bare
	body.Blocked = func(p sceneplume.Vec) bool {
		for i := range cry.prisms {
			if cry.prisms[i].holds(mcryVec3{p[0], p[1], p[2]}) {
				return true
			}
		}
		return false
	}
	grown, err := sceneplume.Grow(d, []sceneplume.DruseBody{body}, opts.Seed)
	if err != nil {
		// The large ones left no room.
		return 0
	}
	pieces := grown.Pieces()
	for _, piece := range pieces {
		for i, t := range piece {
			var p [3]mcryVec3
			for k := range t {
				p[k] = mcryVec3{t[k][0], t[k][1], t[k][2]}
			}
			u := float32(math.Mod(float64(i)*0.1, 1))
			cry.AddTri(p[0], p[1], p[2], [2]float32{u, 0}, [2]float32{u + 0.1, 0}, [2]float32{u + 0.05, 1})
		}
	}
	return len(pieces)
}
