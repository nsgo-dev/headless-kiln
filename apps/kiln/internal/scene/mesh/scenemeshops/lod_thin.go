package scenemeshops

import (
	"cmp"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// lodThinSamples is how many points of each part's surface MeasureLODThinning measures the thickness at.
	lodThinSamples = 1024
	// lodThinKept is the share of its thickness a point must keep not to count as thinned.
	lodThinKept = 0.5
	// lodThinShare is the share of a part's surface that must have thinned for the level to report the part. The legs make up less of a stand's surface than its beams, while rounding its corners off thins about a tenth of any solid.
	lodThinShare = 0.15
)

// MeasureLODThinning reports the parts of chain, built from b, that lose most of their thickness at a coarser level (LODGenLevelReport.ThinParts). The thickness at a point is measured twice, as how far the part's far side lies straight behind it and as how near the nearest surface behind it that faces away is, and both must shrink: the first alone misses a narrow far side that decimation turned into straight pieces, and the second takes a small flap for the far side. Open sheets have no far side and never count. A loss counts where it shows: when at the level's switching size on a screen refHeight pixels tall it is wider than pixelTol pixels, as a stand's legs turned to hairlines are and a tack's flattened head is not. b keeps its parts.
func MeasureLODThinning(b *scenemodel.Built, chain *scenelod.LODGenChain, pixelTol, refHeight float64) {
	if len(chain.Levels) < 2 || chain.BoundingSphereRadius <= 0 {
		return
	}
	own := scenelod.CaptureLODParts(b)
	defer scenelod.RestoreLODParts(own)

	type source struct {
		name   string
		points []lodThinPoint
	}
	scenelod.RestoreLODParts(chain.Levels[0].Parts)
	var sources []source
	for _, tris := range scenemesh.RestPartTriangles(b) {
		sources = append(sources, source{name: tris.Part.MaterialExportName(), points: lodThinPoints(tris.Tris)})
		if s := &sources[len(sources)-1]; s.name == "" {
			s.name = tris.Drawable.Object
		}
	}
	for i := 1; i < len(chain.Levels); i++ {
		scenelod.RestoreLODParts(chain.Levels[i].Parts)
		loss := pixelTol * 2 * chain.BoundingSphereRadius / (chain.Reports[i].ScreenSize * refHeight)
		var thin []scenelod.LODThinPart
		for si, tris := range scenemesh.RestPartTriangles(b) {
			if share := lodThinned(sources[si].points, tris.Tris, loss); share >= lodThinShare {
				thin = append(thin, scenelod.LODThinPart{Object: tris.Drawable.Object, Part: sources[si].name, Share: scenelod.RoundTo(share, 2)})
			}
		}
		slices.SortStableFunc(thin, func(a, b scenelod.LODThinPart) int { return cmp.Compare(b.Share, a.Share) })
		chain.Reports[i].ThinParts, chain.Levels[i].Report.ThinParts = thin, thin
	}
}

// lodThinPoint is a point of a part's surface, its outward normal and the part's thickness there, straight through and to the nearest surface facing away.
type lodThinPoint struct {
	p, n             [3]float64
	through, nearest float64
}

// lodThinPoints spreads lodThinSamples points evenly over the area of tris and returns those with a surface behind them.
func lodThinPoints(tris [][3][3]float64) []lodThinPoint {
	sums := make([]float64, len(tris))
	area := 0.0
	for i, t := range tris {
		area += scenecore4.Vec3Len(scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))) / 2
		sums[i] = area
	}
	if area == 0 {
		return nil
	}
	surface := newLODThinSurface(tris)
	var out []lodThinPoint
	for k := range lodThinSamples {
		ti := min(sort.SearchFloat64s(sums, area*(float64(k)+0.5)/lodThinSamples), len(tris)-1)
		// The additive recurrence of the plastic number spreads the points of one large triangle over it.
		_, u := math.Modf(0.5 + 0.7548776662466927*float64(k))
		_, v := math.Modf(0.5 + 0.5698402909980532*float64(k))
		if u+v > 1 {
			u, v = 1-u, 1-v
		}
		t, n := &tris[ti], surface.normals[ti]
		p := scenecore1.Add3(t[0], scenecore1.Add3(scale3(scenecore3.Sub3(t[1], t[0]), u), scale3(scenecore3.Sub3(t[2], t[0]), v)))
		if through, nearest := surface.thickness(p, n, int32(ti)); through > 0 && nearest > 0 {
			out = append(out, lodThinPoint{p: p, n: n, through: through, nearest: nearest})
		}
	}
	return out
}

// lodThinned returns the share of points whose thickness on the surface tris is below lodThinKept of what it was and more than loss smaller.
func lodThinned(points []lodThinPoint, tris [][3][3]float64, loss float64) float64 {
	if len(points) == 0 || len(tris) == 0 {
		return 0
	}
	surface := newLODThinSurface(tris)
	lost := func(was, is float64) bool { return is < lodThinKept*was && was-is > loss }
	thinned := 0
	for _, s := range points {
		if s.through <= loss || s.nearest <= loss {
			continue
		}
		// The nearest surface that faces the same way, so a point does not land on the far side of a part that has become thin.
		ti, _ := surface.bvh.Closest(s.p, func(ti int32) bool { return scenecore3.Dot3(surface.normals[ti], s.n) > 0 })
		var through, nearest float64
		if ti >= 0 {
			t := &tris[ti]
			q, _, _ := scenecore4.ClosestPointOnTri(s.p, t[0], t[1], t[2])
			// A ray from the very edge of the triangle would hit its neighbour.
			for a := range 3 {
				q[a] += ((t[0][a]+t[1][a]+t[2][a])/3 - q[a]) * 1e-3
			}
			through, nearest = surface.thickness(q, surface.normals[ti], ti)
		}
		if lost(s.through, through) && lost(s.nearest, nearest) {
			thinned++
		}
	}
	return float64(thinned) / float64(len(points))
}

// lodThinSurface is the surface of a part, ready to measure its thickness.
type lodThinSurface struct {
	bvh     *scenecore7.SurfaceBVH
	normals [][3]float64
}

func newLODThinSurface(tris [][3][3]float64) *lodThinSurface {
	s := &lodThinSurface{bvh: scenecore8.NewSurfaceBVH(tris), normals: make([][3]float64, len(tris))}
	for i, t := range tris {
		n := scenecore3.Cross3(scenecore3.Sub3(t[1], t[0]), scenecore3.Sub3(t[2], t[0]))
		if l := scenecore4.Vec3Len(n); l > 0 {
			s.normals[i] = scale3(n, 1/l)
		}
	}
	return s
}

// lodThinFacesAway is the cosine of the angle between two outward normals from which one surface counts as the far side of the other: past the 105 or so degrees between a face and a slightly bevelled neighbour, short of the 120 between the sides of a triangular bar.
const lodThinFacesAway = -0.3

// thickness returns how far behind p, a point of triangle ti whose outward normal is n, the surface lies straight through and at its nearest where it faces away; 0 where there is none, as in a part folded flat onto itself.
func (s *lodThinSurface) thickness(p, n [3]float64, ti int32) (through, nearest float64) {
	if _, d, ok := s.bvh.ClosestHit(p, scale3(n, -1), 0, math.MaxFloat64, ti); ok {
		through = d
	}
	if far, d := s.bvh.Closest(p, func(ti int32) bool {
		if scenecore3.Dot3(s.normals[ti], n) >= lodThinFacesAway {
			return false
		}
		t := &s.bvh.Tris[ti]
		var center [3]float64
		for a := range 3 {
			center[a] = (t[0][a] + t[1][a] + t[2][a]) / 3
		}
		return scenecore3.Dot3(scenecore3.Sub3(center, p), n) < 0
	}); far >= 0 {
		nearest = d
	}
	return through, nearest
}

func scale3(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}
