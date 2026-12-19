package collision

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"

// MeasureResolution is the number of voxels along the longest side of the box around a mesh and its colliders that Measure samples.
const MeasureResolution = 96

// ShapeFit is how one collider sits on the mesh.
type ShapeFit struct {
	// Volume is the collider's sampled volume; Inside the fraction of it inside the mesh.
	Volume float64
	Inside float64
	// Overshoot is the farthest the collider reaches beyond the mesh's surface.
	Overshoot float64
}

// Coverage compares colliders with the solid of a mesh, sampled on one voxel grid.
type Coverage struct {
	// Voxel is the edge of the sampling voxels, the precision of every other figure.
	Voxel float64
	// MeshVolume is the sampled volume of the mesh; Covered the fraction of it inside some collider.
	MeshVolume float64
	Covered    float64
	// Excess is the volume inside some collider and outside the mesh.
	Excess float64
	// Overshoot is the farthest any collider reaches beyond the mesh's surface.
	Overshoot float64
	Shapes    []ShapeFit
}

// Measure samples the box around tris and shapes at res voxels along its longest side and reports how the colliders cover the mesh's solid and how far they reach past it.
func Measure(tris [][3]cadcore.Vec3, shapes []Shape, res int) Coverage {
	bb := cadcore.EmptyBBox()
	for _, t := range tris {
		for _, v := range t {
			bb.Expand(v)
		}
	}
	sb := make([]cadcore.BBox, len(shapes))
	for i, s := range shapes {
		sb[i] = s.Bounds()
		bb.Expand(sb[i].Min)
		bb.Expand(sb[i].Max)
	}
	var out Coverage
	out.Shapes = make([]ShapeFit, len(shapes))
	if bb.IsEmpty() {
		return out
	}
	g := voxelize(tris, bb, res)
	out.Voxel = g.cell
	// A triangle mesh collider is filled on the same grid, so its voxels line up with the mesh's.
	filled := make([][]bool, len(shapes))
	for si, s := range shapes {
		if s.Kind == Trimesh {
			st := make([][3]cadcore.Vec3, len(s.Tris))
			for i, t := range s.Tris {
				st[i] = [3]cadcore.Vec3{s.Verts[t[0]], s.Verts[t[1]], s.Verts[t[2]]}
			}
			filled[si] = voxelize(st, bb, res).in
		}
	}
	// dist holds each voxel's distance, in voxels, to the nearest voxel inside the mesh.
	dist := distanceTransform(g.in, g.n)
	vv := g.voxelVolume()
	var meshN, coveredN, excessN int
	shapeN := make([]int, len(shapes))
	insideN := make([]int, len(shapes))
	for k := range g.n[2] {
		for j := range g.n[1] {
			for i := range g.n[0] {
				vi := g.idx(i, j, k)
				p := g.centre(i, j, k)
				in := g.in[vi]
				if in {
					meshN++
				}
				hit := false
				for si, s := range shapes {
					b := sb[si]
					if filled[si] != nil {
						if !filled[si][vi] {
							continue
						}
					} else if p.X < b.Min.X || p.Y < b.Min.Y || p.Z < b.Min.Z || p.X > b.Max.X || p.Y > b.Max.Y || p.Z > b.Max.Z || !s.Contains(p) {
						continue
					}
					hit = true
					shapeN[si]++
					if in {
						insideN[si]++
					} else {
						// A voxel just outside the mesh is half a voxel from its surface on average.
						o := max(0, dist[vi]-0.5) * g.cell
						out.Shapes[si].Overshoot = max(out.Shapes[si].Overshoot, o)
					}
				}
				switch {
				case hit && in:
					coveredN++
				case hit:
					excessN++
				}
			}
		}
	}
	out.MeshVolume = float64(meshN) * vv
	out.Excess = float64(excessN) * vv
	if meshN > 0 {
		out.Covered = float64(coveredN) / float64(meshN)
	}
	for si := range shapes {
		out.Shapes[si].Volume = float64(shapeN[si]) * vv
		if shapeN[si] > 0 {
			out.Shapes[si].Inside = float64(insideN[si]) / float64(shapeN[si])
		}
		out.Overshoot = max(out.Overshoot, out.Shapes[si].Overshoot)
	}
	return out
}
