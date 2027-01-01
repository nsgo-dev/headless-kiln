// Package scenemultires stores sculpted detail as multiresolution displacement layers over a subdivision cage, behind kiln multires: each level is one round of Loop subdivision of the level below plus a displacement per vertex, captured from a high-poly target with kiln bakemaps' cage rays. It also bakes a level as a vector displacement map over the cage's UVs and rebuilds the level from such a map.
package scenemultires

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MaxLevels is the most subdivision levels a layer holds; render3d.MaxSubdivideTriangles bounds how many a large cage reaches.
const MaxLevels = 6

// autoReachFloor is the share of the target's bounding box diagonal below which an automatic cage offset or ray distance never falls.
const autoReachFloor = 1e-3

// CaptureOptions configure Capture.
type CaptureOptions struct {
	// Levels is how many subdivision levels to capture, from 1 to MaxLevels.
	Levels int
	// CageOffset is how far out along a vertex's normal its cage ray starts, and MaxRayDist how far past the vertex it searches, in metres; zero picks, per level, twice the farthest any vertex of that level, before it is displaced, lies from the target.
	CageOffset float64
	MaxRayDist float64
}

// LevelReport describes one captured level, summed over the cage's parts.
type LevelReport struct {
	Level int `json:"level"`
	// Vertices counts the level's welded vertices, the ones holding a displacement, and Triangles its triangles.
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
	// RayHits counts the vertices whose cage ray met the target and Misses those that took the closest target point instead.
	RayHits int `json:"rayHits"`
	Misses  int `json:"misses"`
	// CageOffset and MaxRayDist are what the level's rays used, in metres.
	CageOffset float64 `json:"cageOffset"`
	MaxRayDist float64 `json:"maxRayDist"`
	// MaxDisplacement is the longest displacement of the level, in metres.
	MaxDisplacement float64 `json:"maxDisplacement"`
	// MeanError and MaxError are the mean and largest distance, in metres, from the level's displaced vertices to the target surface.
	MeanError float64 `json:"meanError"`
	MaxError  float64 `json:"maxError"`
	// MeanTargetError and MaxTargetError are the mean and largest distance, in metres, from the target's triangle centroids to the level's surface, which shrinks as the levels resolve the target's detail.
	MeanTargetError float64 `json:"meanTargetError"`
	MaxTargetError  float64 `json:"maxTargetError"`
}

// CaptureReport describes a capture.
type CaptureReport struct {
	Parts         int           `json:"parts"`
	CageVertices  int           `json:"cageVertices"`
	CageTriangles int           `json:"cageTriangles"`
	Levels        []LevelReport `json:"levels"`
}

// Report describes the cage after Reconstruct or ApplyVDM.
type Report struct {
	Level     int `json:"level"`
	Parts     int `json:"parts"`
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
}

// cagePart is one visible part of the cage and the matrix that places it in the world.
type cagePart struct {
	d     *scenemodel.Drawable
	pi    int
	world math3d.Mat4
}

func (c cagePart) part() *scenemodel.Part { return &c.d.Parts[c.pi] }

// cageParts lists the cage's visible parts with geometry, in drawable and part order. Skinned parts and parts with morph targets are refused, since their joint weights and targets would not follow the subdivided vertices.
func cageParts(cage *scenemodel.Built) ([]cagePart, error) {
	if cage == nil {
		return nil, errors.New("multires: no cage")
	}
	var out []cagePart
	for _, d := range cage.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			if p.Skin != nil {
				return nil, fmt.Errorf("multires: cage %s part %d is skinned; capture the layer over the cage at rest and skin the result", d.Object, pi)
			}
			if len(d.MorphTargets(pi)) > 0 {
				return nil, fmt.Errorf("multires: cage %s part %d has morph targets, which would not follow the subdivided vertices", d.Object, pi)
			}
			out = append(out, cagePart{d: d, pi: pi, world: d.Node.WorldMatrix()})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("multires: the cage has no visible mesh")
	}
	return out, nil
}

// baseMesh is part p's geometry and interpolated attributes, without the normals and tangents each level recomputes.
func baseMesh(p *scenemodel.Part) render3d.Mesh {
	lc := p.Mesh.LinearColors
	if len(lc) == 0 && len(p.VertexColors) == len(p.Mesh.Positions) {
		lc = p.VertexColors
	}
	return render3d.Mesh{
		Positions:    p.Mesh.Positions,
		UVs:          p.Mesh.UVs,
		UV2s:         p.Mesh.UV2s,
		Colors:       p.Mesh.Colors,
		LinearColors: lc,
		Indices:      p.Mesh.Indices,
	}
}

// triCount is m's triangle count.
func triCount(m render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// eachTri calls fn with the vertex indices of every triangle of m, in order.
func eachTri(m render3d.Mesh, fn func(a, b, c int)) {
	if len(m.Indices) > 0 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			fn(int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2]))
		}
		return
	}
	for t := 0; t+2 < len(m.Positions); t += 3 {
		fn(t, t+1, t+2)
	}
}

// topologyHash identifies m's topology: its vertex count and triangle indices, not its positions.
func topologyHash(m render3d.Mesh) string {
	h := fnv.New64a()
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], uint32(len(m.Positions)))
	h.Write(buf[:])
	for _, i := range m.Indices {
		binary.LittleEndian.PutUint32(buf[:], i)
		h.Write(buf[:])
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

// subdivideOnce is one round of render3d's Loop subdivision of m, whose output depends only on m's positions and attributes.
func subdivideOnce(m render3d.Mesh) (render3d.Mesh, error) {
	in := render3d.Mesh{Positions: m.Positions, UVs: m.UVs, UV2s: m.UV2s, Colors: m.Colors, LinearColors: m.LinearColors, Indices: m.Indices}
	return in.Subdivide(1)
}

// frames are the welded vertices of a level and the frame each stores its displacement in.
type frames struct {
	// group maps every vertex to its welded vertex: vertices split along UV or colour seams share one, so the surface stays closed.
	group []int32
	// first is each welded vertex's first vertex.
	first []int32
	// t, b and n are each welded vertex's unit tangent, bitangent and normal.
	t, b, n [][3]float64
}

// weld groups the vertices of m that share a position bit for bit, numbering the groups in vertex order.
func weld(m render3d.Mesh) (group, first []int32) {
	group = make([]int32, len(m.Positions))
	ids := make(map[[3]uint32]int32, len(m.Positions))
	for v, p := range m.Positions {
		k := [3]uint32{math.Float32bits(p.X), math.Float32bits(p.Y), math.Float32bits(p.Z)}
		g, ok := ids[k]
		if !ok {
			g = int32(len(first))
			ids[k] = g
			first = append(first, int32(v))
		}
		group[v] = g
	}
	return group, first
}

// groupNormals is the area-weighted normal of every welded vertex of m, +Y where its triangles have no area.
func groupNormals(m render3d.Mesh, group []int32, groups int) [][3]float64 {
	n := make([][3]float64, groups)
	eachTri(m, func(a, b, c int) {
		pa, pb, pc := scenecore3.V64(m.Positions[a]), scenecore3.V64(m.Positions[b]), scenecore3.V64(m.Positions[c])
		f := scenecore3.Cross3(scenecore3.Sub3(pb, pa), scenecore3.Sub3(pc, pa))
		for _, v := range [3]int{a, b, c} {
			g := group[v]
			n[g] = [3]float64{n[g][0] + f[0], n[g][1] + f[1], n[g][2] + f[2]}
		}
	})
	for g := range n {
		u, ok := unit(n[g])
		if !ok {
			u = [3]float64{0, 1, 0}
		}
		n[g] = u
	}
	return n
}

// buildFrames welds m and gives every welded vertex its frame: the area-weighted normal, the first edge leaving the vertex in triangle order made orthogonal to it, and their cross product. The frame depends only on the positions and topology, so it turns with the surface when the cage is posed.
func buildFrames(m render3d.Mesh) frames {
	group, first := weld(m)
	ng := len(first)
	fr := frames{group: group, first: first, n: groupNormals(m, group, ng), t: make([][3]float64, ng), b: make([][3]float64, ng)}
	set := make([]bool, ng)
	eachTri(m, func(a, b, c int) {
		corners := [3]int{a, b, c}
		for k, v := range corners {
			g := group[v]
			if set[g] {
				continue
			}
			e := scenecore3.Sub3(scenecore3.V64(m.Positions[corners[(k+1)%3]]), scenecore3.V64(m.Positions[v]))
			n := fr.n[g]
			if t, ok := unit(scenecore3.Sub3(e, scale(n, scenecore3.Dot3(e, n)))); ok {
				fr.t[g] = t
				set[g] = true
			}
		}
	})
	for g := range ng {
		if !set[g] {
			fr.t[g] = perpendicular(fr.n[g])
		}
		fr.b[g] = scenecore3.Cross3(fr.n[g], fr.t[g])
	}
	return fr
}

// displaceBy moves every welded vertex of s by off, in s's own space, and gives the result area-weighted normals over the welded surface. A nil off keeps the positions and only recomputes the normals.
func displaceBy(s render3d.Mesh, fr frames, off [][3]float64) render3d.Mesh {
	out := s
	out.Tangents = nil
	pos := make([]math3d.Vec3, len(fr.first))
	for g, v := range fr.first {
		p := s.Positions[v]
		if off != nil {
			q := scenecore3.V64(p)
			p = math3d.Vec3{X: float32(q[0] + off[g][0]), Y: float32(q[1] + off[g][1]), Z: float32(q[2] + off[g][2])}
		}
		pos[g] = p
	}
	out.Positions = make([]math3d.Vec3, len(s.Positions))
	for v := range out.Positions {
		out.Positions[v] = pos[fr.group[v]]
	}
	n := groupNormals(out, fr.group, len(fr.first))
	out.Normals = make([]math3d.Vec3, len(s.Positions))
	for v := range out.Normals {
		g := n[fr.group[v]]
		out.Normals[v] = math3d.Vec3{X: float32(g[0]), Y: float32(g[1]), Z: float32(g[2])}
	}
	return out
}

// displace moves every welded vertex of s by its displacement in d, three values along its tangent, bitangent and normal.
func displace(s render3d.Mesh, fr frames, d []float32) render3d.Mesh {
	off := make([][3]float64, len(fr.first))
	for g := range off {
		x, y, z := float64(d[3*g]), float64(d[3*g+1]), float64(d[3*g+2])
		for k := range 3 {
			off[g][k] = fr.t[g][k]*x + fr.b[g][k]*y + fr.n[g][k]*z
		}
	}
	return displaceBy(s, fr, off)
}

// levelMesh rebuilds level of a part from its level-0 mesh base and its layer, one subdivision and displacement at a time; level 0 is base with recomputed normals.
func levelMesh(base render3d.Mesh, pl *PartLayer, level int) (render3d.Mesh, error) {
	m := displaceBy(base, buildFrames(base), nil)
	for lv := 1; lv <= level; lv++ {
		s, err := subdivideOnce(m)
		if err != nil {
			return render3d.Mesh{}, fmt.Errorf("multires: subdividing %s part %d to level %d: %w", pl.Object, pl.Part, lv, err)
		}
		fr := buildFrames(s)
		d := pl.Displacements[lv-1]
		if len(d) != 3*len(fr.first) {
			return render3d.Mesh{}, fmt.Errorf("multires: the layer holds %d vertices for level %d of %s part %d, whose subdivision has %d", len(d)/3, lv, pl.Object, pl.Part, len(fr.first))
		}
		m = displace(s, fr, d)
	}
	return m, nil
}

// smoothMesh is base subdivided level times with no displacement, the surface a vector displacement map displaces.
func smoothMesh(base render3d.Mesh, level int, object string, part int) (render3d.Mesh, error) {
	m := base
	for lv := 1; lv <= level; lv++ {
		s, err := subdivideOnce(m)
		if err != nil {
			return render3d.Mesh{}, fmt.Errorf("multires: subdividing %s part %d to level %d: %w", object, part, lv, err)
		}
		m = s
	}
	return displaceBy(m, buildFrames(m), nil), nil
}

// minVertexSeparation is how close two welded vertices of a captured level may come before Capture refuses it: render3d's subdivision welds positions on a 1e-5 grid, so vertices this far apart never share a grid cell, however the cage is turned or moved.
const minVertexSeparation = 4e-5

// checkSeparated refuses a displaced level m, framed by fr, in which two welded vertices lie within minVertexSeparation of each other. Subdividing such a level would weld them into one vertex, so the levels above would follow where the displacement put them rather than the cage's topology, and a posed cage could weld them differently.
func checkSeparated(m render3d.Mesh, fr frames, level int, pl *PartLayer) error {
	type cell [3]int64
	cellOf := func(p [3]float64) cell {
		return cell{int64(math.Floor(p[0] / minVertexSeparation)), int64(math.Floor(p[1] / minVertexSeparation)), int64(math.Floor(p[2] / minVertexSeparation))}
	}
	cells := make(map[cell][]int32, len(fr.first))
	for g, v := range fr.first {
		p := scenecore3.V64(m.Positions[v])
		c := cellOf(p)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, o := range cells[cell{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if length(scenecore3.Sub3(p, scenecore3.V64(m.Positions[fr.first[o]]))) < minVertexSeparation {
							return fmt.Errorf("multires: level %d of %s part %d moves two vertices to within %g of each other near (%.6g, %.6g, %.6g), so subdividing it would weld them and the levels above would no longer follow the cage's topology; capture %d levels at most, or let the rays reach the target with a larger cage offset and ray distance instead of snapping several vertices to its closest point", level, pl.Object, pl.Part, minVertexSeparation, p[0], p[1], p[2], level)
						}
					}
				}
			}
		}
		cells[c] = append(cells[c], int32(g))
	}
	return nil
}

// Capture subdivides every visible part of cage opts.Levels times and, at each level, projects every welded vertex onto target along its normal with kiln bakemaps' cage ray, storing the offset in the vertex's frame. Each level subdivides the displaced level below, so a level holds only the detail the levels below cannot; a level below the finest that moves two vertices together, which subdividing would weld into one, is refused, since the levels above would no longer follow the cage's topology. cage is left unchanged.
func Capture(cage, target *scenemodel.Built, opts CaptureOptions) (*Layer, CaptureReport, error) {
	if opts.Levels < 1 || opts.Levels > MaxLevels {
		return nil, CaptureReport{}, fmt.Errorf("multires: levels must be between 1 and %d, got %d", MaxLevels, opts.Levels)
	}
	for _, v := range []float64{opts.CageOffset, opts.MaxRayDist} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, CaptureReport{}, fmt.Errorf("multires: cage offset and ray distance must be finite and non-negative, got %v", v)
		}
	}
	parts, err := cageParts(cage)
	if err != nil {
		return nil, CaptureReport{}, err
	}
	bvh, err := sceneassembly.NewHighPolyBVH(target)
	if err != nil {
		return nil, CaptureReport{}, fmt.Errorf("multires: target: %w", err)
	}
	samples := targetSamples(bvh)
	floor := autoReachFloor * max(bvh.Diag, 1e-4)

	layer := &Layer{Levels: opts.Levels, Parts: make([]PartLayer, len(parts))}
	rep := CaptureReport{Parts: len(parts), Levels: make([]LevelReport, opts.Levels)}
	type state struct {
		m       render3d.Mesh
		inv     math3d.Mat4
		nMat    [9]float64
		hasNMat bool
	}
	st := make([]state, len(parts))
	for i, cp := range parts {
		base := baseMesh(cp.part())
		layer.Parts[i] = PartLayer{Object: cp.d.Object, Part: cp.pi, Vertices: len(base.Positions), Triangles: triCount(base), Topology: topologyHash(base), Displacements: make([][]float32, opts.Levels)}
		rep.CageVertices += len(base.Positions)
		rep.CageTriangles += triCount(base)
		inv, ok := cp.world.Inverse()
		if !ok {
			return nil, CaptureReport{}, fmt.Errorf("multires: cage %s part %d has a singular transform", cp.d.Object, cp.pi)
		}
		st[i] = state{m: displaceBy(base, buildFrames(base), nil), inv: inv}
		st[i].nMat, st[i].hasNMat = scenecore1.WorldNormalMatrix(cp.world)
	}

	for lv := 1; lv <= opts.Levels; lv++ {
		lr := &rep.Levels[lv-1]
		lr.Level = lv
		var errSum float64
		world := &scenemodel.Built{}
		type lvPart struct {
			s      render3d.Mesh
			fr     frames
			pw, nw [][3]float64
		}
		lps := make([]lvPart, len(parts))
		far := 0.0
		for i, cp := range parts {
			pl := &layer.Parts[i]
			s, err := subdivideOnce(st[i].m)
			if err != nil {
				return nil, CaptureReport{}, fmt.Errorf("multires: subdividing %s part %d to level %d: %w", pl.Object, pl.Part, lv, err)
			}
			fr := buildFrames(s)
			pw := make([][3]float64, len(fr.first))
			nw := make([][3]float64, len(fr.first))
			for g, v := range fr.first {
				pw[g] = xformPoint(cp.world, scenecore3.V64(s.Positions[v]))
				n := fr.n[g]
				if st[i].hasNMat {
					n = scenecore1.MulMat3Vec(st[i].nMat, n)
				}
				if u, ok := unit(n); ok {
					nw[g] = u
				} else {
					nw[g] = fr.n[g]
				}
			}
			if opts.CageOffset == 0 || opts.MaxRayDist == 0 {
				for _, d := range closestDistances(bvh, pw) {
					far = max(far, d)
				}
			}
			lps[i] = lvPart{s: s, fr: fr, pw: pw, nw: nw}
		}
		offset, reach := opts.CageOffset, opts.MaxRayDist
		if offset == 0 {
			offset = max(2*far, floor)
		}
		if reach == 0 {
			reach = max(2*far, floor)
		}
		lr.CageOffset, lr.MaxRayDist = offset, reach
		for i, cp := range parts {
			pl := &layer.Parts[i]
			s, fr, pw, nw := lps[i].s, lps[i].fr, lps[i].pw, lps[i].nw
			ng := len(fr.first)
			d := make([]float32, 3*ng)
			hit := make([]bool, ng)
			scenesculpt.ParallelChunks(ng, func(lo, hi int) {
				for g := lo; g < hi; g++ {
					h, rayHit, _ := bvh.ProjectCage(pw[g], nw[g], offset, reach)
					hit[g] = rayHit
					delta := scenecore3.Sub3(xformPoint(st[i].inv, h), scenecore3.V64(s.Positions[fr.first[g]]))
					d[3*g] = float32(scenecore3.Dot3(delta, fr.t[g]))
					d[3*g+1] = float32(scenecore3.Dot3(delta, fr.b[g]))
					d[3*g+2] = float32(scenecore3.Dot3(delta, fr.n[g]))
				}
			})
			pl.Displacements[lv-1] = d
			next := displace(s, fr, d)
			st[i].m = next
			if lv < opts.Levels {
				if err := checkSeparated(next, fr, lv, pl); err != nil {
					return nil, CaptureReport{}, err
				}
			}

			moved := make([][3]float64, ng)
			for g, v := range fr.first {
				moved[g] = xformPoint(cp.world, scenecore3.V64(next.Positions[v]))
			}
			lr.Vertices += ng
			lr.Triangles += triCount(next)
			for g := range ng {
				if hit[g] {
					lr.RayHits++
				} else {
					lr.Misses++
				}
				lr.MaxDisplacement = max(lr.MaxDisplacement, length(scenecore3.Sub3(moved[g], pw[g])))
			}
			for _, e := range closestDistances(bvh, moved) {
				errSum += e
				lr.MaxError = max(lr.MaxError, e)
			}
			world.Drawables = append(world.Drawables, worldDrawable(next, cp.world))
		}
		if lr.Vertices > 0 {
			lr.MeanError = errSum / float64(lr.Vertices)
		}
		levelBVH, err := sceneassembly.NewHighPolyBVH(world)
		if err != nil {
			return nil, CaptureReport{}, fmt.Errorf("multires: level %d: %w", lv, err)
		}
		var sum float64
		for _, e := range closestDistances(levelBVH, samples) {
			sum += e
			lr.MaxTargetError = max(lr.MaxTargetError, e)
		}
		if len(samples) > 0 {
			lr.MeanTargetError = sum / float64(len(samples))
		}
	}
	return layer, rep, nil
}

// maxTargetSamples bounds how many target triangle centroids a capture measures each level against.
const maxTargetSamples = 1 << 16

// targetSamples is the centroids of the target's triangles, every k-th one when there are more than maxTargetSamples.
func targetSamples(bvh *sceneassembly.BakeBVH) [][3]float64 {
	step := (len(bvh.Tris) + maxTargetSamples - 1) / maxTargetSamples
	out := make([][3]float64, 0, len(bvh.Tris)/max(step, 1)+1)
	for i := 0; i < len(bvh.Tris); i += max(step, 1) {
		t := &bvh.Tris[i]
		out = append(out, [3]float64{(t.V0[0] + t.V1[0] + t.V2[0]) / 3, (t.V0[1] + t.V1[1] + t.V2[1]) / 3, (t.V0[2] + t.V1[2] + t.V2[2]) / 3})
	}
	return out
}

// worldDrawable is a drawable at the origin holding m placed by world, so a BVH over it measures distances in the world.
func worldDrawable(m render3d.Mesh, world math3d.Mat4) *scenemodel.Drawable {
	w := render3d.Mesh{Positions: make([]math3d.Vec3, len(m.Positions)), Indices: m.Indices}
	for v, p := range m.Positions {
		q := xformPoint(world, scenecore3.V64(p))
		w.Positions[v] = math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}
	}
	return &scenemodel.Drawable{Object: "level", Node: scene3d.NewNode("level"), Parts: []scenemodel.Part{{Mesh: w}}}
}

// closestDistances is the distance from each point to the high-poly surface.
func closestDistances(bvh *sceneassembly.BakeBVH, pts [][3]float64) []float64 {
	out := make([]float64, len(pts))
	scenesculpt.ParallelChunks(len(pts), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			_, out[i], _ = bvh.ClosestPoint(pts[i])
		}
	})
	return out
}

// checkLayer reports whether layer was captured over parts: the same number of parts, in order, each of the same topology. Object names are not compared, since a model file wrapped as a scene takes its object name from the file name.
func checkLayer(parts []cagePart, layer *Layer) error {
	if layer == nil {
		return errors.New("multires: no layer")
	}
	if len(layer.Parts) != len(parts) {
		return fmt.Errorf("multires: the layer holds %d parts, the cage %d", len(layer.Parts), len(parts))
	}
	for i, cp := range parts {
		pl := &layer.Parts[i]
		base := baseMesh(cp.part())
		if pl.Vertices != len(base.Positions) || pl.Triangles != triCount(base) || pl.Topology != topologyHash(base) {
			return fmt.Errorf("multires: layer part %d was captured over %s part %d, of %d vertices and %d triangles, and the cage's %s part %d, of %d vertices and %d triangles, has another topology", i, pl.Object, pl.Part, pl.Vertices, pl.Triangles, cp.d.Object, cp.pi, len(base.Positions), triCount(base))
		}
	}
	return nil
}

// Reconstruct replaces every visible part of cage with its level of layer, rebuilt from the cage one subdivision and displacement at a time. Given the cage the layer was captured over, the result is bit for bit the level Capture built; given the cage posed or edited without changing its topology, the detail follows it.
func Reconstruct(cage *scenemodel.Built, layer *Layer, level int) (Report, error) {
	parts, err := cageParts(cage)
	if err != nil {
		return Report{}, err
	}
	if err := checkLayer(parts, layer); err != nil {
		return Report{}, err
	}
	if level < 0 || level > layer.Levels {
		return Report{}, fmt.Errorf("multires: level must be between 0 and %d, the layer's levels, got %d", layer.Levels, level)
	}
	meshes := make([]render3d.Mesh, len(parts))
	for i, cp := range parts {
		if meshes[i], err = levelMesh(baseMesh(cp.part()), &layer.Parts[i], level); err != nil {
			return Report{}, err
		}
	}
	return writeParts(cage, parts, meshes, level)
}

// writeParts replaces each part's mesh with its level under a fresh MeshID, regenerating tangents where the part had them and dropping the detail levels and lightmap the new vertices no longer match. Parts that shared a mesh before, such as instances of one glTF mesh or repeated primitive shapes, now hold different levels, and the glTF export would write them all with the first one's geometry if they kept the shared ID.
func writeParts(cage *scenemodel.Built, parts []cagePart, meshes []render3d.Mesh, level int) (Report, error) {
	rep := Report{Level: level, Parts: len(parts)}
	var next uint32
	for _, d := range cage.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			next = max(next, d.Parts[pi].MeshID+1)
		}
	}
	for i, cp := range parts {
		p := cp.part()
		m := meshes[i]
		if len(p.Mesh.Tangents) > 0 && len(m.UVs) == len(m.Positions) {
			if err := scenemesh.MikkTSpaceTangents(&m); err != nil {
				return Report{}, fmt.Errorf("multires: tangents of %s part %d: %w", cp.d.Object, cp.pi, err)
			}
		}
		if p.VertexColors != nil {
			p.VertexColors = m.LinearColors
		}
		p.Mesh = m
		p.MeshID = next
		next++
		p.LODs = nil
		p.Lightmap = nil
		rep.Vertices += len(m.Positions)
		rep.Triangles += triCount(m)
	}
	cage.Meshes = max(cage.Meshes, int(next))
	return rep, nil
}

// xformPoint is m applied to p in double precision.
func xformPoint(m math3d.Mat4, p [3]float64) [3]float64 {
	var out [3]float64
	for r := range 3 {
		out[r] = float64(m[r])*p[0] + float64(m[4+r])*p[1] + float64(m[8+r])*p[2] + float64(m[12+r])
	}
	return out
}

func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func length(a [3]float64) float64 { return math.Sqrt(scenecore3.Dot3(a, a)) }

// unit is a scaled to length 1, and false when a is too short to have a direction.
func unit(a [3]float64) ([3]float64, bool) {
	l := length(a)
	if l < 1e-20 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{}, false
	}
	return scale(a, 1/l), true
}

// perpendicular is a unit vector perpendicular to the unit vector n, continuous in n away from n = -Z (Duff et al., "Building an Orthonormal Basis, Revisited").
func perpendicular(n [3]float64) [3]float64 {
	s := math.Copysign(1, n[2])
	a := -1 / (s + n[2])
	b := n[0] * n[1] * a
	return [3]float64{1 + s*n[0]*n[0]*a, s * b, -s * n[0]}
}
