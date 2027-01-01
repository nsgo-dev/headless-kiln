package authorglb

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultGLBOptMaxVerts is the largest vertex count a primitive keeps before glbopt splits it: NSGo Game's exporter writes 16-bit indices up to this count and 32-bit ones above it, which WebGL1 without OES_element_index_uint and some mobile GPUs cannot draw.
const DefaultGLBOptMaxVerts = math.MaxUint16

// splitGLBParts replaces every part of b with more than maxVerts vertices by consecutive parts of the same drawable, each within maxVerts, and returns how many parts it split. The pieces are spatially coherent patches (splitGLBTriangles) that together draw the part's triangles with the same material, vertex attributes, skin and morph targets, and a piece holds only the vertices its triangles use, in first-use order. Parts within the limit are left untouched.
//
// A split part loses its Part.LODs, since a level belongs to one part and its triangles do not divide along the pieces. kiln glbopt never hands it any: every level is a drawable of its own while it optimizes them (OptimizeBuiltGLBLevels), which this splits like any other.
func splitGLBParts(b *scenemodel.Built, maxVerts int) (int, error) {
	if maxVerts <= 0 {
		return 0, nil
	}
	split := 0
	for _, d := range b.Drawables {
		if d == nil || !slices.ContainsFunc(d.Parts, func(p scenemodel.Part) bool { return len(p.Mesh.Positions) > maxVerts }) {
			continue
		}
		type pending struct {
			index   int
			targets []scenemodel.MorphTarget
		}
		var (
			parts  = make([]scenemodel.Part, 0, len(d.Parts)+1)
			morphs []pending
		)
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) <= maxVerts {
				parts = append(parts, p)
				continue
			}
			pieces := splitCoat(&p, maxVerts)
			if pieces == nil {
				pieces = splitGLBTriangles(p.Mesh, maxVerts)
			}
			if len(pieces) > 1 {
				split++
			}
			targets := d.MorphTargets(pi)
			for _, tris := range pieces {
				q := p
				q.Mesh = p.Mesh
				q.Mesh.Indices = tris
				q.LODs = nil
				att := &scenemesh.VertexFetchAttachments{VertexColors: p.VertexColors, MorphTargets: cloneMorphTargets(targets)}
				if p.Skin != nil {
					skin := *p.Skin
					att.Skin = &skin
				}
				if len(p.Mesh.Faces) > 0 {
					meshfaces.Carry(&q.Mesh, &p.Mesh)
				}
				compactGLBPiece(&q.Mesh, att)
				q.VertexColors = att.VertexColors
				if len(q.VertexColors) == len(q.Mesh.Positions) && len(q.Mesh.LinearColors) == len(q.Mesh.Positions) {
					q.Mesh.LinearColors = q.VertexColors
				}
				q.Skin = att.Skin
				if len(targets) > 0 {
					morphs = append(morphs, pending{len(parts), att.MorphTargets})
				}
				parts = append(parts, q)
			}
		}
		d.Parts = parts
		for _, m := range morphs {
			if err := d.SetMorphTargets(m.index, m.targets); err != nil {
				return split, fmt.Errorf("glbopt split %q: %w", d.Object, err)
			}
		}
	}
	return split, nil
}

// splitCoat divides a coat of fur into coats of as many whole shells as maxVerts holds, or returns nil for any other part and for a coat whose single shell is over it.
func splitCoat(p *scenemodel.Part, maxVerts int) (pieces [][]uint32) {
	shells := furcoat.Shells(p)
	if shells == 0 {
		return nil
	}
	per := maxVerts / (len(p.Mesh.Positions) / shells)
	if per == 0 {
		return nil
	}
	tris := len(p.Mesh.Indices) / shells
	for k := 0; k < shells; k += per {
		pieces = append(pieces, slices.Clone(p.Mesh.Indices[k*tris:min(k+per, shells)*tris]))
	}
	return pieces
}

// splitGLBTriangles divides m's triangles into spatially coherent groups that each reference at most maxVerts distinct vertices, and returns each group's indices into m. It halves a group that is over the limit at the median of its triangle centroids along their widest axis, so the pieces are balanced patches whose bounds barely overlap, and keeps each group's triangles in their order in m, which after the cache pass is Forsyth order.
func splitGLBTriangles(m render3d.Mesh, maxVerts int) [][]uint32 {
	idx := m.Indices
	if len(idx) == 0 {
		idx = make([]uint32, len(m.Positions)/3*3)
		for i := range idx {
			idx[i] = uint32(i)
		}
	}
	nt := len(idx) / 3
	centroids := make([]math3d.Vec3, nt)
	tris := make([]int, nt)
	for t := range nt {
		a, b, c := m.Positions[idx[3*t]], m.Positions[idx[3*t+1]], m.Positions[idx[3*t+2]]
		centroids[t] = math3d.Vec3{X: (a.X + b.X + c.X) / 3, Y: (a.Y + b.Y + c.Y) / 3, Z: (a.Z + b.Z + c.Z) / 3}
		tris[t] = t
	}
	// seen[v] is the stamp of the last group that counted vertex v.
	seen := make([]int32, len(m.Positions))
	var stamp int32
	var out [][]uint32
	var split func(group []int)
	split = func(group []int) {
		stamp++
		used := 0
		for _, t := range group {
			for _, v := range idx[3*t : 3*t+3] {
				if seen[v] != stamp {
					seen[v] = stamp
					used++
				}
			}
		}
		if used <= maxVerts || len(group) < 2 {
			piece := make([]uint32, 0, 3*len(group))
			for _, t := range group {
				piece = append(piece, idx[3*t:3*t+3]...)
			}
			out = append(out, piece)
			return
		}
		bb := math3d.AABBEmpty()
		for _, t := range group {
			bb = bb.ExpandPoint(centroids[t])
		}
		size := bb.Size()
		axis := func(v math3d.Vec3) float32 { return v.X }
		if size.Y > size.X && size.Y >= size.Z {
			axis = func(v math3d.Vec3) float32 { return v.Y }
		} else if size.Z > size.X && size.Z > size.Y {
			axis = func(v math3d.Vec3) float32 { return v.Z }
		}
		byAxis := slices.Clone(group)
		slices.SortFunc(byAxis, func(a, b int) int {
			if c := cmp.Compare(axis(centroids[a]), axis(centroids[b])); c != 0 {
				return c
			}
			return cmp.Compare(a, b)
		})
		half := len(byAxis) / 2
		lo, hi := byAxis[:half], byAxis[half:]
		slices.Sort(lo)
		slices.Sort(hi)
		split(lo)
		split(hi)
	}
	split(tris)
	return out
}

// compactGLBPiece keeps the vertices m.Indices references, in first-use order, and renumbers m.Indices to them. m's and att's slices other than m.Indices are only read, so a piece can share them with its source part.
func compactGLBPiece(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) {
	remap := make(map[uint32]uint32, len(m.Indices))
	order := make([]uint32, 0, len(m.Indices))
	for i, v := range m.Indices {
		nv, ok := remap[v]
		if !ok {
			nv = uint32(len(order))
			remap[v] = nv
			order = append(order, v)
		}
		m.Indices[i] = nv
	}
	remapGLBVertices(m, att, order)
}

func cloneMorphTargets(ts []scenemodel.MorphTarget) []scenemodel.MorphTarget {
	if len(ts) == 0 {
		return nil
	}
	return slices.Clone(ts)
}
