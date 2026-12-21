package sceneterraingen

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// graphBake evaluates a spatial texture graph on a model's surface, where its position and normal nodes read the surface point and its 2D patterns the mesh's UV0.
type graphBake struct {
	ev           *texEval
	full, height texPass
	// step is the world-space distance the normal's finite differences step along the tangent frame, and bump turns the height's slope per metre into the tangent-space normal's tilt.
	step, bump float64
}

// newGraphBake instantiates st for a bake at pattern scale and seed; tileSize is the metres one repeat of the flat tile covers, so a height gradient bends the normal as much as the flat tile's maps would at that scale.
func newGraphBake(st *sceneassembly.TextureStack, size int, scale float64, seed int64, tileSize float64) *graphBake {
	ev := newTexEval(st, size, size, scale, seed)
	var heights []int
	for i := range st.Layers {
		if st.Layers[i].Height != 0 {
			heights = append(heights, i)
		}
	}
	// The flat tile tilts its normal by bump*(size/256)*1.6 per texel of height difference, that is bump/160 per unit of UV.
	return &graphBake{ev: ev, full: ev.full, height: ev.plan(heights, true), step: tileSize / 512, bump: st.Spec.BumpStrength * tileSize / 160}
}

// surfacePoint is a point of a triangle: its UV0, its object- and world-space position and normal, and the triangle's edges from its first vertex in each, which carry a world-space step to the other coordinates.
type surfacePoint struct {
	uv       [2]float64
	pos, nrm [2][3]float64
	duv      [2][2]float64
	dpos     [2][2][3]float64
	gram     [3]float64 // e1.e1, e1.e2, e2.e2 of the world edges
}

// point is the surface point of part pd's triangle idx at barycentric weights bw, with world normal nW.
func (pd *bake3DPart) point(idx [3]int, bw [3]float64, nW [3]float64) surfacePoint {
	var sp surfacePoint
	m := &pd.mesh
	for k := range 3 {
		vi, w := idx[k], bw[k]
		sp.uv[0] += w * float64(m.UVs[vi].X)
		sp.uv[1] += w * float64(m.UVs[vi].Y)
		for a := range 3 {
			sp.pos[sceneassembly.SpaceObject][a] += w * pd.oPos[vi][a]
			sp.pos[sceneassembly.SpaceWorld][a] += w * pd.wPos[vi][a]
			sp.nrm[sceneassembly.SpaceObject][a] += w * pd.oNorm[vi][a]
		}
	}
	sp.nrm[sceneassembly.SpaceObject] = scenesculpt.Unit3(sp.nrm[sceneassembly.SpaceObject])
	sp.nrm[sceneassembly.SpaceWorld] = nW
	i0, i1, i2 := idx[0], idx[1], idx[2]
	for e, ik := range [2]int{i1, i2} {
		sp.duv[e] = [2]float64{float64(m.UVs[ik].X - m.UVs[i0].X), float64(m.UVs[ik].Y - m.UVs[i0].Y)}
		sp.dpos[sceneassembly.SpaceObject][e] = scenecore3.Sub3(pd.oPos[ik], pd.oPos[i0])
		sp.dpos[sceneassembly.SpaceWorld][e] = scenecore3.Sub3(pd.wPos[ik], pd.wPos[i0])
	}
	e1, e2 := sp.dpos[sceneassembly.SpaceWorld][0], sp.dpos[sceneassembly.SpaceWorld][1]
	sp.gram = [3]float64{scenecore3.Dot3(e1, e1), scenecore3.Dot3(e1, e2), scenecore3.Dot3(e2, e2)}
	return sp
}

// moved is sp stepped by world-space d within its triangle's plane: the step's edge coordinates (a, b), solved from the world edges' Gram matrix, move every coordinate along that coordinate's own edges.
func (sp *surfacePoint) moved(d [3]float64) surfacePoint {
	out := *sp
	e1, e2 := sp.dpos[sceneassembly.SpaceWorld][0], sp.dpos[sceneassembly.SpaceWorld][1]
	g11, g12, g22 := sp.gram[0], sp.gram[1], sp.gram[2]
	det := g11*g22 - g12*g12
	if det <= 1e-24*max(g11*g22, 1e-300) {
		return out
	}
	r1, r2 := scenecore3.Dot3(d, e1), scenecore3.Dot3(d, e2)
	a := (g22*r1 - g12*r2) / det
	b := (g11*r2 - g12*r1) / det
	out.uv[0] += a*sp.duv[0][0] + b*sp.duv[1][0]
	out.uv[1] += a*sp.duv[0][1] + b*sp.duv[1][1]
	for s := range 2 {
		for k := range 3 {
			out.pos[s][k] += a*sp.dpos[s][0][k] + b*sp.dpos[s][1][k]
		}
	}
	return out
}

// eval evaluates pass p at sp.
func (g *graphBake) eval(p *texPass, sc *texScratch, sp *surfacePoint, out *sceneproctex.TexelSurface) {
	sc.pos, sc.nrm = sp.pos, sp.nrm
	g.ev.texel(p, sc, 0, 0, sp.uv[0], sp.uv[1], out)
}

// texel evaluates the graph at sp and the tangent-space normal its height bends, from forward differences of the height a step along the tangent t and bitangent b.
func (g *graphBake) texel(sc *texScratch, sp *surfacePoint, t, b [3]float64) (sceneproctex.TexelSurface, [3]float64) {
	var surf, moved sceneproctex.TexelSurface
	g.eval(&g.full, sc, sp, &surf)
	slope := func(dir [3]float64) float64 {
		mp := sp.moved(scenesculpt.Scale3(dir, g.step))
		g.eval(&g.height, sc, &mp, &moved)
		return (moved.Height - surf.Height) / g.step
	}
	n := [3]float64{0, 0, 1}
	if g.bump != 0 && len(g.height.writers) > 0 {
		n = scenesculpt.Unit3([3]float64{-slope(t) * g.bump, -slope(b) * g.bump, 1})
	}
	return surf, n
}
