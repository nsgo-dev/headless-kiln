package cadcore

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/sdfmesh"
)

// Remesh rebuilds a closed mesh as an evenly sized triangle surface by sampling its signed distance on a voxel grid of res cells along its longest side and extracting it with kiln sculpt's Surface Nets mesher. It heals what a boolean or bevel left uneven, at the cost of rounding edges and corners to the voxel size; the result is smooth-shaded with every face tagged remeshed.
func Remesh(m *PolyMesh, res int) (*PolyMesh, error) {
	bvh := BuildMeshBVH(m)
	if !bvh.closed {
		return nil, fmt.Errorf("remesh needs a closed mesh")
	}
	b := m.Bounds()
	sdf := func(x, y, z float64) float64 {
		p := Vec3{x, y, z}
		d2, _ := bvh.closestPoint(p)
		d := math.Sqrt(d2)
		if bvh.inside(p) {
			return -d
		}
		return d
	}
	rm, err := sdfmesh.Polygonize([3]float64{b.Min.X, b.Min.Y, b.Min.Z}, [3]float64{b.Max.X, b.Max.Y, b.Max.Z}, res, sdf)
	if err != nil {
		return nil, fmt.Errorf("remesh: %w", err)
	}
	out := NewPolyMesh()
	for _, p := range rm.Positions {
		out.AddVert(Vec3{float64(p.X), float64(p.Y), float64(p.Z)})
	}
	for i := 0; i+2 < len(rm.Indices); i += 3 {
		out.AddFace([]int{int(rm.Indices[i]), int(rm.Indices[i+1]), int(rm.Indices[i+2])}, "remeshed", true)
	}
	if mat := m.dominantMaterial(); mat != "" {
		for i := range out.Faces {
			out.Faces[i].Material = mat
		}
	}
	return weldCollapsed(out), nil
}

// dominantMaterial is the material covering most of m's faces, "" for the part's own.
func (m *PolyMesh) dominantMaterial() string {
	count := map[string]int{}
	best, n := "", 0
	for _, f := range m.Faces {
		count[f.Material]++
		if c := count[f.Material]; c > n || c == n && f.Material < best {
			best, n = f.Material, c
		}
	}
	return best
}
