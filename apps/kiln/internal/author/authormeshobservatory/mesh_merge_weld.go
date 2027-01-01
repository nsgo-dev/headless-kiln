package authormeshobservatory

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshMergeWeldEpsilon is the default distance in metres within which -dedup-verts welds vertices.
	DefaultMeshMergeWeldEpsilon = 1e-5

	mmergeWeldNormDotTol = 1.0 - 1e-4
	mmergeWeldUVTol      = 1e-4
	mmergeWeldColorTol   = 1e-3
	mmergeWeldMinNormLen = 1e-12
)

type mmergeWeldCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

// mmergeWeldDeduplicatePart welds the vertices of p within eps metres whose normals, UVs, tangents and colours also match, dropping the triangles that collapse.
func mmergeWeldDeduplicatePart(p *scenemodel.Part, eps float64) {
	m := &p.Mesh
	n := len(m.Positions)
	if n == 0 || len(m.Indices) < 3 {
		return
	}

	hasNormals := len(m.Normals) == n
	hasUV0 := len(m.UVs) == n
	hasUV1 := len(m.UV2s) == n
	hasTangents := len(m.Tangents) == n
	hasLinColors := len(m.LinearColors) == n
	hasPacked := len(m.Colors) == n

	invEps := 1.0 / eps
	epsSq := eps * eps

	grid := make(map[mmergeWeldCellKey][]uint32, n)
	remap := make([]uint32, n)

	newPos := make([]math3d.Vec3, 0, n)
	var newNrm []math3d.Vec3
	if hasNormals {
		newNrm = make([]math3d.Vec3, 0, n)
	}
	var newUV0 []math3d.Vec2
	if hasUV0 {
		newUV0 = make([]math3d.Vec2, 0, n)
	}
	var newUV1 []math3d.Vec2
	if hasUV1 {
		newUV1 = make([]math3d.Vec2, 0, n)
	}
	var newTan []math3d.Vec4
	if hasTangents {
		newTan = make([]math3d.Vec4, 0, n)
	}
	var newLin []math3d.Vec4
	if hasLinColors {
		newLin = make([]math3d.Vec4, 0, n)
	}
	var newPacked []core.Color
	if hasPacked {
		newPacked = make([]core.Color, 0, n)
	}

	for i := range n {
		pos := m.Positions[i]
		cx := int64(math.Floor(float64(pos.X) * invEps))
		cy := int64(math.Floor(float64(pos.Y) * invEps))
		cz := int64(math.Floor(float64(pos.Z) * invEps))

		found := false
		var matchIdx uint32
		for dx := int64(-1); dx <= 1 && !found; dx++ {
			for dy := int64(-1); dy <= 1 && !found; dy++ {
				for dz := int64(-1); dz <= 1 && !found; dz++ {
					bucket := grid[mmergeWeldCellKey{X: cx + dx, Y: cy + dy, Z: cz + dz}]
					for _, cand := range bucket {
						cp := newPos[cand]
						ddx := float64(pos.X) - float64(cp.X)
						ddy := float64(pos.Y) - float64(cp.Y)
						ddz := float64(pos.Z) - float64(cp.Z)
						if ddx*ddx+ddy*ddy+ddz*ddz > epsSq {
							continue
						}
						if hasNormals && !mmergeWeldNormalsMatch(m.Normals[i], newNrm[cand]) {
							continue
						}
						if hasUV0 && !mmergeWeldUVMatch(m.UVs[i], newUV0[cand]) {
							continue
						}
						if hasUV1 && !mmergeWeldUVMatch(m.UV2s[i], newUV1[cand]) {
							continue
						}
						if hasTangents && !mmergeWeldTangentsMatch(m.Tangents[i], newTan[cand]) {
							continue
						}
						if hasLinColors && !mmergeWeldVec4Match(m.LinearColors[i], newLin[cand], mmergeWeldColorTol) {
							continue
						}
						if hasPacked && m.Colors[i] != newPacked[cand] {
							continue
						}
						matchIdx = cand
						found = true
						break
					}
				}
			}
		}

		if found {
			remap[i] = matchIdx
			continue
		}

		ni := uint32(len(newPos))
		remap[i] = ni
		newPos = append(newPos, pos)
		if hasNormals {
			newNrm = append(newNrm, m.Normals[i])
		}
		if hasUV0 {
			newUV0 = append(newUV0, m.UVs[i])
		}
		if hasUV1 {
			newUV1 = append(newUV1, m.UV2s[i])
		}
		if hasTangents {
			newTan = append(newTan, m.Tangents[i])
		}
		if hasLinColors {
			newLin = append(newLin, m.LinearColors[i])
		}
		if hasPacked {
			newPacked = append(newPacked, m.Colors[i])
		}
		key := mmergeWeldCellKey{X: cx, Y: cy, Z: cz}
		grid[key] = append(grid[key], ni)
	}

	newIdx := make([]uint32, 0, len(m.Indices))
	picked := make([]int, 0, len(m.Indices)/3)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		r0, r1, r2 := remap[i0], remap[i1], remap[i2]
		if r0 == r1 || r1 == r2 || r2 == r0 {
			continue
		}
		newIdx = append(newIdx, r0, r1, r2)
		picked = append(picked, i/3)
	}

	m.Positions = newPos
	m.Normals = newNrm
	m.UVs = newUV0
	m.UV2s = newUV1
	m.Tangents = newTan
	m.LinearColors = newLin
	m.Colors = newPacked
	m.Faces = meshfaces.Pick(m.Faces, len(m.Indices)/3, picked)
	m.Indices = newIdx
	p.VertexColors = newLin
}

func mmergeWeldNormalsMatch(a, b math3d.Vec3) bool {
	la := math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
	lb := math.Sqrt(float64(b.X)*float64(b.X) + float64(b.Y)*float64(b.Y) + float64(b.Z)*float64(b.Z))
	if la <= mmergeWeldMinNormLen && lb <= mmergeWeldMinNormLen {
		return true
	}
	if la <= mmergeWeldMinNormLen || lb <= mmergeWeldMinNormLen {
		return false
	}
	dot := (float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)) / (la * lb)
	return dot >= mmergeWeldNormDotTol
}

func mmergeWeldUVMatch(a, b math3d.Vec2) bool {
	return math.Abs(float64(a.X)-float64(b.X)) <= mmergeWeldUVTol &&
		math.Abs(float64(a.Y)-float64(b.Y)) <= mmergeWeldUVTol
}

func mmergeWeldTangentsMatch(a, b math3d.Vec4) bool {
	if (a.W >= 0) != (b.W >= 0) {
		return false
	}
	return mmergeWeldNormalsMatch(math3d.Vec3{X: a.X, Y: a.Y, Z: a.Z}, math3d.Vec3{X: b.X, Y: b.Y, Z: b.Z})
}

func mmergeWeldVec4Match(a, b math3d.Vec4, tol float64) bool {
	return math.Abs(float64(a.X)-float64(b.X)) <= tol &&
		math.Abs(float64(a.Y)-float64(b.Y)) <= tol &&
		math.Abs(float64(a.Z)-float64(b.Z)) <= tol &&
		math.Abs(float64(a.W)-float64(b.W)) <= tol
}

// mmergeWeldRecomputeNormals sets smooth area-weighted vertex normals on m.
func mmergeWeldRecomputeNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	acc := make([][3]float64, n)
	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		// Unnormalized cross product weights each triangle by twice its surface area.
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		acc[i0][0] += nx
		acc[i0][1] += ny
		acc[i0][2] += nz
		acc[i1][0] += nx
		acc[i1][1] += ny
		acc[i1][2] += nz
		acc[i2][0] += nx
		acc[i2][1] += ny
		acc[i2][2] += nz
	}

	normals := make([]math3d.Vec3, n)
	for i := range n {
		ax, ay, az := acc[i][0], acc[i][1], acc[i][2]
		l := math.Sqrt(ax*ax + ay*ay + az*az)
		if l > mmergeWeldMinNormLen {
			normals[i] = math3d.Vec3{
				X: float32(ax / l),
				Y: float32(ay / l),
				Z: float32(az / l),
			}
		} else {
			normals[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = normals
}
