package scene

// This file is a Go port of the MikkTSpace tangent space generator, the reference that Blender, Substance, Unreal, Unity and xNormal bake and shade normal maps with, so maps baked elsewhere decode without seams on Kiln's tangents and Kiln's bakes decode without seams elsewhere.
//
// It follows mikktspace.c (Morten S. Mikkelsen, 2011) step by step for triangle meshes at the default 180 degree angular threshold, in float32 as the reference computes. The original notice:
//
// Copyright (C) 2011 by Morten S. Mikkelsen
//
// This software is provided 'as-is', without any express or implied warranty. In no event will the authors be held liable for any damages arising from the use of this software.
//
// Permission is granted to anyone to use this software for any purpose, including commercial applications, and to alter it and redistribute it freely, subject to the following restrictions:
//
// 1. The origin of this software must not be misrepresented; you must not claim that you wrote the original software. If you use this software in a product, an acknowledgment in the product documentation would be appreciated but is not required.
// 2. Altered source versions must be plainly marked as such, and must not be misrepresented as being the original software.
// 3. This notice may not be removed or altered from any source distribution.
//
// Altered from the original: ported to Go, restricted to triangles (Kiln meshes have no quads), the angular threshold fixed at 180 degrees, sorting and searches replaced by equivalent sorted and hashed lookups, and the per-corner result folded onto the mesh's vertices.

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

const (
	mikkMarkDegenerate    = 1
	mikkGroupWithAny      = 4
	mikkOrientPreserving  = 8
	mikkFltMin            = float32(1.17549435e-38) // FLT_MIN, the smallest normal float32
	mikkAngularThresholdC = float32(-1)             // cos(180 degrees): the reference's default threshold never splits a group
)

type mikkVec struct{ x, y, z float32 }

func (a mikkVec) add(b mikkVec) mikkVec     { return mikkVec{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a mikkVec) sub(b mikkVec) mikkVec     { return mikkVec{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a mikkVec) scale(s float32) mikkVec   { return mikkVec{s * a.x, s * a.y, s * a.z} }
func (a mikkVec) dot(b mikkVec) float32     { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a mikkVec) length() float32           { return float32(math.Sqrt(float64(a.x*a.x + a.y*a.y + a.z*a.z))) }
func (a mikkVec) normalize() mikkVec        { return a.scale(1 / a.length()) }
func (a mikkVec) notZero() bool             { return mikkNotZero(a.x) || mikkNotZero(a.y) || mikkNotZero(a.z) }
func (a mikkVec) project(n mikkVec) mikkVec { return a.sub(n.scale(n.dot(a))) }

func mikkNotZero(f float32) bool { return float32(math.Abs(float64(f))) > mikkFltMin }

// projectNormalized is the reference's recurring "project onto the normal plane, then normalize when non-zero".
func (a mikkVec) projectNormalized(n mikkVec) mikkVec {
	v := a.project(n)
	if v.notZero() {
		v = v.normalize()
	}
	return v
}

type mikkTriInfo struct {
	neighbors   [3]int32
	group       [3]int32
	os, ot      mikkVec
	magS, magT  float32
	orgFace     int32
	flag        int
	tSpacesOffs int32
	vertNum     [3]uint8
}

type mikkGroup struct {
	vertRep int32
	orient  bool
	faces   []int32
}

type mikkTSpace struct {
	os       mikkVec
	magS     float32
	ot       mikkVec
	magT     float32
	counter  int
	orient   bool
	assigned bool
}

// mikkMesh is the reference's SMikkTSpaceContext: corner c of triangle c/3 reads vertex vert(c).
type mikkMesh struct {
	pos []mikkVec
	nrm []mikkVec
	uv  [][2]float32
	idx []uint32
}

func (m *mikkMesh) vert(c int32) uint32 {
	if m.idx != nil {
		return m.idx[c]
	}
	return uint32(c)
}

func (m *mikkMesh) position(c int32) mikkVec { return m.pos[m.vert(c)] }
func (m *mikkMesh) normal(c int32) mikkVec   { return m.nrm[m.vert(c)] }
func (m *mikkMesh) texCoord(c int32) [2]float32 {
	return m.uv[m.vert(c)]
}

// mikkCorners runs MikkTSpace and returns one tangent space per triangle corner, three per triangle in triangle order: the tangent, whether the corner's UVs preserve orientation (the reference's bOrient, bitangent = cross(normal, tangent) when true) and whether the algorithm assigned it at all; an unassigned corner, on an isolated triangle whose UVs or positions are degenerate, keeps the reference's default tangent (1, 0, 0).
func mikkCorners(m *mikkMesh, nTris int) []mikkTSpace {
	nCorners := int32(3 * nTris)
	triList := make([]int32, nCorners)
	for c := range nCorners {
		triList[c] = c
	}
	mikkWeld(m, triList)

	infos := make([]mikkTriInfo, nTris)
	degenerate := 0
	for t := range infos {
		infos[t].orgFace = int32(t)
		infos[t].tSpacesOffs = int32(3 * t)
		infos[t].vertNum = [3]uint8{0, 1, 2}
		p0, p1, p2 := m.position(triList[3*t]), m.position(triList[3*t+1]), m.position(triList[3*t+2])
		if p0 == p1 || p0 == p2 || p1 == p2 {
			infos[t].flag |= mikkMarkDegenerate
			degenerate++
		}
	}
	nGood := nTris - degenerate

	// DegenPrologue: good triangles first in their original order, degenerate ones last.
	if degenerate > 0 {
		order := make([]int, 0, nTris)
		for t := range infos {
			if infos[t].flag&mikkMarkDegenerate == 0 {
				order = append(order, t)
			}
		}
		for t := range infos {
			if infos[t].flag&mikkMarkDegenerate != 0 {
				order = append(order, t)
			}
		}
		newList := make([]int32, nCorners)
		newInfos := make([]mikkTriInfo, nTris)
		for i, t := range order {
			copy(newList[3*i:3*i+3], triList[3*t:3*t+3])
			newInfos[i] = infos[t]
		}
		triList, infos = newList, newInfos
	}

	mikkInitTriInfo(m, infos[:nGood], triList)
	groups := mikkBuild4RuleGroups(infos[:nGood], triList)

	tspaces := make([]mikkTSpace, nCorners)
	for i := range tspaces {
		tspaces[i] = mikkTSpace{os: mikkVec{1, 0, 0}, magS: 1, ot: mikkVec{0, 1, 0}, magT: 1}
	}
	mikkGenerateTSpaces(m, tspaces, infos, groups, triList)

	// DegenEpilogue: a degenerate triangle's corner copies the space of the first good corner welded to the same vertex.
	if degenerate > 0 {
		first := make(map[int32]int32, 3*nGood)
		for j := int32(3*nGood) - 1; j >= 0; j-- {
			first[triList[j]] = j
		}
		for t := nGood; t < nTris; t++ {
			for i := range 3 {
				j, ok := first[triList[3*t+i]]
				if !ok {
					continue
				}
				src := infos[j/3].tSpacesOffs + int32(infos[j/3].vertNum[j%3])
				dst := infos[t].tSpacesOffs + int32(infos[t].vertNum[i])
				tspaces[dst] = tspaces[src]
			}
		}
	}
	return tspaces
}

// mikkWeld is GenerateSharedVerticesIndexList: corners with bit-equal position, normal and UV share one index, which every later step compares by identity.
func mikkWeld(m *mikkMesh, triList []int32) {
	type key [8]uint32
	bits := func(f float32) uint32 {
		if f == 0 {
			return 0 // -0 equals +0, as the reference's == comparison has it
		}
		return math.Float32bits(f)
	}
	seen := make(map[key]int32, len(triList))
	for c := range triList {
		ci := int32(c)
		p, n, uv := m.position(ci), m.normal(ci), m.texCoord(ci)
		k := key{bits(p.x), bits(p.y), bits(p.z), bits(n.x), bits(n.y), bits(n.z), bits(uv[0]), bits(uv[1])}
		if rep, ok := seen[k]; ok {
			triList[c] = rep
		} else {
			seen[k] = ci
		}
	}
}

func mikkInitTriInfo(m *mikkMesh, infos []mikkTriInfo, triList []int32) {
	for f := range infos {
		info := &infos[f]
		info.neighbors = [3]int32{-1, -1, -1}
		info.group = [3]int32{-1, -1, -1}
		info.os, info.ot = mikkVec{}, mikkVec{}
		info.magS, info.magT = 0, 0
		info.flag |= mikkGroupWithAny // assumed bad

		v1, v2, v3 := m.position(triList[3*f]), m.position(triList[3*f+1]), m.position(triList[3*f+2])
		t1, t2, t3 := m.texCoord(triList[3*f]), m.texCoord(triList[3*f+1]), m.texCoord(triList[3*f+2])
		t21x, t21y := t2[0]-t1[0], t2[1]-t1[1]
		t31x, t31y := t3[0]-t1[0], t3[1]-t1[1]
		d1, d2 := v2.sub(v1), v3.sub(v1)

		signedAreaSTx2 := t21x*t31y - t21y*t31x
		os := d1.scale(t31y).sub(d2.scale(t21y))
		ot := d1.scale(-t31x).add(d2.scale(t21x))
		if signedAreaSTx2 > 0 {
			info.flag |= mikkOrientPreserving
		}
		if mikkNotZero(signedAreaSTx2) {
			absArea := float32(math.Abs(float64(signedAreaSTx2)))
			lenOs, lenOt := os.length(), ot.length()
			s := float32(1)
			if info.flag&mikkOrientPreserving == 0 {
				s = -1
			}
			if mikkNotZero(lenOs) {
				info.os = os.scale(s / lenOs)
			}
			if mikkNotZero(lenOt) {
				info.ot = ot.scale(s / lenOt)
			}
			info.magS = lenOs / absArea
			info.magT = lenOt / absArea
			if mikkNotZero(info.magS) && mikkNotZero(info.magT) {
				info.flag &^= mikkGroupWithAny
			}
		}
	}
	mikkBuildNeighbors(infos, triList)
}

// mikkEdgeOf is GetEdge: the edge number of the triangle with corners idx that joins a and b, and its corners in the triangle's winding.
func mikkEdgeOf(idx []int32, a, b int32) (i0, i1 int32, edge int) {
	if idx[0] == a || idx[0] == b {
		if idx[1] == a || idx[1] == b {
			return idx[0], idx[1], 0
		}
		return idx[2], idx[0], 2
	}
	return idx[1], idx[2], 1
}

// mikkBuildNeighbors is BuildNeighborsFast: edges sorted by (lower index, higher index, face), each paired with the first later unassigned edge of opposite winding.
func mikkBuildNeighbors(infos []mikkTriInfo, triList []int32) {
	type edge struct{ i0, i1, f int32 }
	edges := make([]edge, 0, 3*len(infos))
	for f := range infos {
		for i := range 3 {
			a, b := triList[3*f+i], triList[3*f+(i+1)%3]
			edges = append(edges, edge{min(a, b), max(a, b), int32(f)})
		}
	}
	slices.SortFunc(edges, func(x, y edge) int {
		if x.i0 != y.i0 {
			return int(x.i0) - int(y.i0)
		}
		if x.i1 != y.i1 {
			return int(x.i1) - int(y.i1)
		}
		return int(x.f) - int(y.f)
	})
	for i, e := range edges {
		i0A, i1A, edgeA := mikkEdgeOf(triList[3*e.f:3*e.f+3], e.i0, e.i1)
		if infos[e.f].neighbors[edgeA] != -1 {
			continue
		}
		for j := i + 1; j < len(edges) && edges[j].i0 == e.i0 && edges[j].i1 == e.i1; j++ {
			t := edges[j].f
			i1B, i0B, edgeB := mikkEdgeOf(triList[3*t:3*t+3], e.i0, e.i1)
			if i0A == i0B && i1A == i1B && infos[t].neighbors[edgeB] == -1 {
				infos[e.f].neighbors[edgeA] = t
				infos[t].neighbors[edgeB] = e.f
				break
			}
		}
	}
}

func mikkBuild4RuleGroups(infos []mikkTriInfo, triList []int32) []mikkGroup {
	var groups []mikkGroup
	for f := range infos {
		for i := range 3 {
			if infos[f].flag&mikkGroupWithAny != 0 || infos[f].group[i] != -1 {
				continue
			}
			g := int32(len(groups))
			groups = append(groups, mikkGroup{vertRep: triList[3*f+i], orient: infos[f].flag&mikkOrientPreserving != 0})
			infos[f].group[i] = g
			groups[g].faces = append(groups[g].faces, int32(f))
			left, right := infos[f].neighbors[i], infos[f].neighbors[(i+2)%3]
			if left >= 0 {
				mikkAssignRecur(infos, triList, groups, left, g)
			}
			if right >= 0 {
				mikkAssignRecur(infos, triList, groups, right, g)
			}
		}
	}
	return groups
}

func mikkAssignRecur(infos []mikkTriInfo, triList []int32, groups []mikkGroup, tri, g int32) bool {
	info := &infos[tri]
	rep := groups[g].vertRep
	i := -1
	for k := range 3 {
		if triList[3*tri+int32(k)] == rep {
			i = k
			break
		}
	}
	if i < 0 {
		return false
	}
	if info.group[i] == g {
		return true
	}
	if info.group[i] != -1 {
		return false
	}
	if info.flag&mikkGroupWithAny != 0 && info.group == [3]int32{-1, -1, -1} {
		// The first group to reach a group-with-anything triangle sets its orientation, the reference's only order dependency.
		info.flag &^= mikkOrientPreserving
		if groups[g].orient {
			info.flag |= mikkOrientPreserving
		}
	}
	if (info.flag&mikkOrientPreserving != 0) != groups[g].orient {
		return false
	}
	groups[g].faces = append(groups[g].faces, tri)
	info.group[i] = g
	left, right := info.neighbors[i], info.neighbors[(i+2)%3]
	if left >= 0 {
		mikkAssignRecur(infos, triList, groups, left, g)
	}
	if right >= 0 {
		mikkAssignRecur(infos, triList, groups, right, g)
	}
	return true
}

func mikkGenerateTSpaces(m *mikkMesh, tspaces []mikkTSpace, infos []mikkTriInfo, groups []mikkGroup, triList []int32) {
	for g := range groups {
		group := &groups[g]
		var subGroups [][]int32
		var subSpaces []mikkTSpace
		for _, f := range group.faces {
			index := 0
			for index < 3 && infos[f].group[index] != int32(g) {
				index++
			}
			n := m.normal(triList[3*f+int32(index)])
			os := infos[f].os.projectNormalized(n)
			ot := infos[f].ot.projectNormalized(n)

			var members []int32
			for _, t := range group.faces {
				os2 := infos[t].os.projectNormalized(n)
				ot2 := infos[t].ot.projectNormalized(n)
				anyGroup := (infos[f].flag|infos[t].flag)&mikkGroupWithAny != 0
				sameOrgFace := infos[f].orgFace == infos[t].orgFace
				if anyGroup || sameOrgFace || (os.dot(os2) > mikkAngularThresholdC && ot.dot(ot2) > mikkAngularThresholdC) {
					members = append(members, t)
				}
			}
			slices.Sort(members)

			l := slices.IndexFunc(subGroups, func(s []int32) bool { return slices.Equal(s, members) })
			if l < 0 {
				l = len(subGroups)
				subGroups = append(subGroups, members)
				subSpaces = append(subSpaces, mikkEvalTSpace(m, members, infos, triList, group.vertRep))
			}

			out := &tspaces[infos[f].tSpacesOffs+int32(infos[f].vertNum[index])]
			if out.counter == 1 {
				*out = mikkAvgTSpace(*out, subSpaces[l])
				out.counter = 2
			} else {
				*out = subSpaces[l]
				out.counter = 1
			}
			out.orient = group.orient
			out.assigned = true
		}
	}
}

func mikkEvalTSpace(m *mikkMesh, faces []int32, infos []mikkTriInfo, triList []int32, vertRep int32) mikkTSpace {
	var res mikkTSpace
	var angleSum float32
	for _, f := range faces {
		if infos[f].flag&mikkGroupWithAny != 0 {
			continue
		}
		i := int32(0)
		for i < 3 && triList[3*f+i] != vertRep {
			i++
		}
		n := m.normal(triList[3*f+i])
		os := infos[f].os.projectNormalized(n)
		ot := infos[f].ot.projectNormalized(n)

		i2 := triList[3*f+(i+1)%3]
		i1 := triList[3*f+i]
		i0 := triList[3*f+(i+2)%3]
		p0, p1, p2 := m.position(i0), m.position(i1), m.position(i2)
		v1 := p0.sub(p1).projectNormalized(n)
		v2 := p2.sub(p1).projectNormalized(n)

		cos := min(max(v1.dot(v2), -1), 1)
		angle := float32(math.Acos(float64(cos)))
		res.os = res.os.add(os.scale(angle))
		res.ot = res.ot.add(ot.scale(angle))
		res.magS += angle * infos[f].magS
		res.magT += angle * infos[f].magT
		angleSum += angle
	}
	if res.os.notZero() {
		res.os = res.os.normalize()
	}
	if res.ot.notZero() {
		res.ot = res.ot.normalize()
	}
	if angleSum > 0 {
		res.magS /= angleSum
		res.magT /= angleSum
	}
	return res
}

func mikkAvgTSpace(a, b mikkTSpace) mikkTSpace {
	// Averaging equal spaces would drift them apart in float precision, so equal spaces pass through.
	if a.magS == b.magS && a.magT == b.magT && a.os == b.os && a.ot == b.ot {
		return a
	}
	res := mikkTSpace{magS: 0.5 * (a.magS + b.magS), magT: 0.5 * (a.magT + b.magT), os: a.os.add(b.os), ot: a.ot.add(b.ot)}
	if res.os.notZero() {
		res.os = res.os.normalize()
	}
	if res.ot.notZero() {
		res.ot = res.ot.normalize()
	}
	return res
}

// MikkTSpace returns one glTF TANGENT per vertex of the triangles indices draws (consecutive vertex triples when indices is empty), computed with MikkTSpace from positions, normals and uvs, which must each hold one entry per vertex. NSGo Game's render3d.Mesh.GenerateMikkTSpaceTangents (https://github.com/nsgo-dev/nsgo-game/issues/4047) agrees with it to float rounding but does not report the vertices no triangle assigns, which kiln meshtangents reports as fallbackVertices, so Kiln keeps this port.
//
// W is glTF's handedness: the bitangent cross(normal, tangent) * W points up the image, toward decreasing V, so UVs laid out as glTF reads an image get +1 and mirrored UVs -1. That is MikkTSpace's sign on V-up UVs, the space Blender runs it in, and the convention NSGo Game shades normal maps with.
//
// MikkTSpace works per triangle corner; where corners on one vertex disagree, at a mirror line whose UVs are shared or between triangles that do not connect, the vertex takes its first corner's tangent, since a tool that splits the vertex would write two. A vertex no triangle assigns, one on only degenerate triangles, gets a tangent orthogonal to its normal with W = +1; unassigned counts them. The caller guarantees every index is in range.
func MikkTSpace(positions, normals []math3d.Vec3, uvs []math3d.Vec2, indices []uint32) (tangents []math3d.Vec4, unassigned int) {
	n := len(positions)
	m := &mikkMesh{pos: make([]mikkVec, n), nrm: make([]mikkVec, n), uv: make([][2]float32, n), idx: indices}
	for i := range n {
		p, nv, uv := positions[i], normals[i], uvs[i]
		m.pos[i] = mikkVec{p.X, p.Y, p.Z}
		// The reference expects unit normals; renormalizing makes tangents exactly orthogonal to them.
		nn := mikkVec{nv.X, nv.Y, nv.Z}
		if nn.notZero() {
			nn = nn.normalize()
		}
		m.nrm[i] = nn
		m.uv[i] = [2]float32{uv.X, uv.Y}
	}
	nCorners := len(indices)
	if nCorners == 0 {
		nCorners = n
	}
	corners := mikkCorners(m, nCorners/3)

	out := make([]math3d.Vec4, n)
	done := make([]bool, n)
	for c, ts := range corners {
		v := m.vert(int32(c))
		if done[v] || !ts.assigned {
			continue
		}
		done[v] = true
		w := float32(1)
		if ts.orient {
			w = -1
		}
		out[v] = mikkTangent(ts.os, m.nrm[v], w)
	}
	for v := range out {
		if !done[v] {
			out[v] = mikkTangent(mikkVec{}, m.nrm[v], 1)
			unassigned++
		}
	}
	return out, unassigned
}

// mikkTangent packs t as a tangent with handedness w, replacing a zero t with the reference's default (1, 0, 0) made orthogonal to n, or (0, 1, 0) when n is along X.
func mikkTangent(t, n mikkVec, w float32) math3d.Vec4 {
	if !t.notZero() {
		t = mikkVec{1, 0, 0}.project(n)
		if t.length() < 1e-3 {
			t = mikkVec{0, 1, 0}.project(n)
		}
		t = t.normalize()
	}
	return math3d.Vec4{X: t.x + 0, Y: t.y + 0, Z: t.z + 0, W: w}
}

// MikkTSpaceTangents replaces m.Tangents with MikkTSpace's, one per vertex in glTF's convention (see MikkTSpace), generating smooth normals first when m has none. Tangents require one UV per position.
func MikkTSpaceTangents(m *render3d.Mesh) error {
	if m == nil {
		return fmt.Errorf("%w: nil mesh", render3d.ErrInvalidMesh)
	}
	m.Tangents = nil
	if err := m.Validate(); err != nil {
		return err
	}
	if len(m.UVs) != len(m.Positions) {
		return fmt.Errorf("%w: tangents require one UV per position", render3d.ErrInvalidMesh)
	}
	if len(m.Normals) != len(m.Positions) {
		if err := m.GenerateNormals(true, 0); err != nil {
			return err
		}
	}
	m.Tangents, _ = MikkTSpace(m.Positions, m.Normals, m.UVs, m.Indices)
	return nil
}
