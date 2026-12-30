package cadcore

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/subdiv"
)

// MaxSubsurfLevels is the most times Subsurf subdivides.
const MaxSubsurfLevels = 6

// SubsurfOptions configures crease-aware Catmull-Clark subdivision.
type SubsurfOptions struct {
	Levels int  // subdivision iterations in [1, MaxSubsurfLevels]
	Crease bool // preserve PolyMesh.SharpEdges crease weights
	Smooth bool // mark output faces smooth (sharp edges still split normals)
}

// Subsurf applies crease-aware Catmull-Clark subdivision to m with OpenSubdiv's rules, a crease weight w as sharpness 10w², returning a new watertight quad-only PolyMesh.
func Subsurf(m *PolyMesh, opts SubsurfOptions) (*PolyMesh, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, fmt.Errorf("subsurf: empty mesh")
	}
	if opts.Levels < 1 || opts.Levels > MaxSubsurfLevels {
		return nil, fmt.Errorf("subsurf: levels must be in [1, %d], got %d", MaxSubsurfLevels, opts.Levels)
	}
	in := subdiv.Mesh{NumVerts: len(m.Verts), FaceOffsets: make([]int32, 1, len(m.Faces)+1)}
	edges := map[EdgeKey]bool{}
	for _, f := range m.Faces {
		for i, v := range f.Verts {
			in.CornerVerts = append(in.CornerVerts, int32(v))
			edges[MakeEdgeKey(v, f.Verts[(i+1)%len(f.Verts)])] = true
		}
		in.FaceOffsets = append(in.FaceOffsets, int32(len(in.CornerVerts)))
	}
	var creased []EdgeKey
	if opts.Crease {
		for e, w := range m.SharpEdges {
			if w > 0 && edges[e] {
				creased = append(creased, e)
			}
		}
		slices.SortFunc(creased, func(a, b EdgeKey) int {
			if a.A != b.A {
				return a.A - b.A
			}
			return a.B - b.B
		})
	}
	for _, e := range creased {
		in.Edges = append(in.Edges, [2]int32{int32(e.A), int32(e.B)})
		in.EdgeSharpness = append(in.EdgeSharpness, subdiv.Sharpness(m.SharpEdges[e]))
	}
	u, err := subdiv.Refine(in, subdiv.Options{Levels: opts.Levels})
	if err != nil {
		return nil, fmt.Errorf("subsurf: %w", err)
	}

	pos := make([][3]float64, len(m.Verts))
	for i, v := range m.Verts {
		pos[i] = [3]float64{v.X, v.Y, v.Z}
	}
	out := NewPolyMesh()
	out.Verts = make([]Vec3, u.NumVerts)
	for i, p := range u.Positions(pos) {
		out.Verts[i] = Vec3{X: p[0], Y: p[1], Z: p[2]}
	}
	for i, e := range creased {
		path := u.EdgePath(int32(i))
		for k := range len(path) - 1 {
			out.SetEdgeSharp(int(path[k]), int(path[k+1]), m.SharpEdges[e])
		}
	}
	// A face of n corners becomes n quads on the first level and four for each on every level below.
	out.Faces = make([]Face, 0, len(u.Corners)/4)
	at := 0
	for _, f := range m.Faces {
		for range len(f.Verts) << (2 * (opts.Levels - 1)) {
			c := u.Corners[4*at : 4*at+4]
			out.Faces = append(out.Faces, Face{Verts: []int{int(c[0]), int(c[1]), int(c[2]), int(c[3])}, Tag: f.Tag, Material: f.Material, Smooth: opts.Smooth})
			at++
		}
	}
	return out, nil
}
