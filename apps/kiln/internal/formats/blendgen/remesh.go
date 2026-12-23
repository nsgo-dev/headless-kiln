package blendgen

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendvol"
)

// The Remesh modifier's voxel mode and smooth shading flag as Blender saves them.
const (
	remeshVoxel  = 3
	remeshSmooth = 2
)

// remeshOnSurface is how near the surface, in voxels, a voxel centre counts as on it.
const remeshOnSurface = 1e-5

// remeshBand is how many voxels from the surface the signed distance Remesh meshes is measured, as wide as Blender's level set; farther voxels only take their side. Only Adaptivity sees beyond the voxels around the surface, in its central differences.
const remeshBand = 1

// Remesh is Blender's Remesh modifier. Its Blocks, Smooth and Sharp modes are RemeshOctree's; in Voxel mode it is the surface of the mesh's signed distance field, sampled at voxel centres on multiples of the voxel size in the object's space, meshed where it crosses 0 as Volume to Mesh meshes a grid, a voxel on the surface counting as inside. Each cell between eight voxel centres the surface passes through gets a vertex at the mean of the points where the distance, interpolated linearly along the cell's edges, is 0, and each pair of neighbouring voxels on either side of it a quad facing out. The result keeps the mesh's material slots and none of its attributes; its faces are flat unless Smooth Shading is on. A voxel is inside when a ray from it crosses the surface an odd number of times, so the mesh should be closed and not intersect itself. Distances are exact, where OpenVDB, which Blender meshes with, approximates those of some voxels away from faces that run along the grid, so on other meshes vertices may lie up to a fifth of a voxel from Blender's, a few near sharp edges up to half a voxel. Adaptivity merges the cells where the surface is flat into larger faces as blendvol's AdaptiveSurface does; where kiln's distances differ from OpenVDB's, a block can merge on one side of the bound and not the other, and the vertices of the few triangles OpenVDB finds facing the wrong way stay up to a voxel from where it moves them.
func Remesh(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	val := md.Value
	var out *blend.Mesh
	var err error
	switch mode := val.Int("mode"); mode {
	case remeshVoxel:
		out, err = remeshVoxels(m, val)
	case OctreeBlocks, OctreeSmooth, OctreeSharp:
		removeBelow := 0.0
		if val.Int("flag")&remeshRemoveDisconnected != 0 {
			removeBelow = val.Float("threshold")
		}
		out, err = RemeshOctree(m, mode, val.Int("depth"), val.Float("scale"), val.Float("hermite_num"), removeBelow)
	default:
		err = fmt.Errorf("mode %d is not evaluated", mode)
	}
	if err != nil {
		return nil, err
	}
	out.Name, out.Materials = m.Name, m.Materials
	out.Edges = meshEdges(out.CornerVerts, out.FaceOffsets, nil)
	if val.Int("flag")&remeshSmooth == 0 && out.Faces() > 0 {
		out.SharpFaces = make([]bool, out.Faces())
		for f := range out.SharpFaces {
			out.SharpFaces[f] = true
		}
	}
	return out, nil
}

// remeshVoxels is the Voxel mode's surface.
func remeshVoxels(m *blend.Mesh, val blend.Value) (*blend.Mesh, error) {
	vs := val.Float("voxel_size")
	if !(vs > 0) {
		return nil, fmt.Errorf("voxel size %g is not evaluated", vs)
	}
	var tris [][3]vec3
	for f := range m.Faces() {
		for _, t := range m.Triangles(f) {
			tris = append(tris, [3]vec3{f64(m.Positions[m.CornerVerts[t[0]]]), f64(m.Positions[m.CornerVerts[t[1]]]), f64(m.Positions[m.CornerVerts[t[2]]])})
		}
	}
	if len(tris) == 0 {
		return &blend.Mesh{}, nil
	}
	g, err := levelSet(tris, vs)
	if err != nil {
		return nil, err
	}
	return g.AdaptiveSurface(remeshBand*float32(vs), val.Float("adaptivity"), blend.Identity()), nil
}

// levelSet returns the signed distance of the closed surface tris, negative inside, at voxel centres on multiples of vs, as a grid of the band, remeshBand·vs, minus the distance clamped to the band: band on the surface, 0 a band's width outside and beyond, where the grid ends. It measures in index space, each corner divided by vs and rounded to float32 as OpenVDB stores it, so that a face within float32 rounding of a row of centres passes through them, as Blender's does.
func levelSet(tris [][3]vec3, vs float64) (*Grid, error) {
	idx := make([][3]vec3, len(tris))
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for n, t := range tris {
		for c, p := range t {
			for a := range 3 {
				x := float64(float32(p[a] / vs))
				idx[n][c][a] = x
				lo[a], hi[a] = min(lo[a], x), max(hi[a], x)
			}
		}
	}
	g := &Grid{VoxelSize: vs}
	for a := range 3 {
		g.Min[a] = int(math.Floor(lo[a])) - 1
		g.Size[a] = int(math.Ceil(hi[a])) + 1 - g.Min[a] + 1
	}
	if err := blendvol.CheckVoxels(g.Size); err != nil {
		return nil, err
	}
	nx, ny, nz := g.Size[0], g.Size[1], g.Size[2]
	centre := func(i, j, k int) vec3 {
		return vec3{float64(g.Min[0] + i), float64(g.Min[1] + j), float64(g.Min[2] + k)}
	}
	// Inside: the crossings of each row of voxel centres along X with the triangles, nudged off edges and vertices.
	inside := make([]bool, nx*ny*nz)
	const nudgeY, nudgeZ = 1.234567e-7, 2.345678e-7
	rows := make([][]float64, ny*nz)
	for _, t := range idx {
		j0, j1 := max(0, int(math.Floor(min(t[0][1], t[1][1], t[2][1])))-g.Min[1]), min(ny-1, int(math.Ceil(max(t[0][1], t[1][1], t[2][1])))-g.Min[1])
		k0, k1 := max(0, int(math.Floor(min(t[0][2], t[1][2], t[2][2])))-g.Min[2]), min(nz-1, int(math.Ceil(max(t[0][2], t[1][2], t[2][2])))-g.Min[2])
		for k := k0; k <= k1; k++ {
			for j := j0; j <= j1; j++ {
				c := centre(0, j, k)
				if x, ok := blendvol.RowCrossing(t, c[1]+nudgeY, c[2]+nudgeZ); ok {
					rows[k*ny+j] = append(rows[k*ny+j], x)
				}
			}
		}
	}
	for r, xs := range rows {
		if len(xs) < 2 {
			continue
		}
		slices.Sort(xs)
		for i := range nx {
			n, _ := slices.BinarySearch(xs, float64(g.Min[0]+i))
			inside[r*nx+i] = n%2 == 1
		}
	}
	// Distance: to the nearest triangle, for the voxels within the band of one.
	dist := make([]float64, len(inside))
	for i := range dist {
		dist[i] = remeshBand
	}
	for _, t := range idx {
		var r [2][3]int
		for a := range 3 {
			l, h := min(t[0][a], t[1][a], t[2][a])-remeshBand, max(t[0][a], t[1][a], t[2][a])+remeshBand
			r[0][a], r[1][a] = max(0, int(math.Floor(l))-g.Min[a]), min(g.Size[a]-1, int(math.Ceil(h))-g.Min[a])
		}
		for k := r[0][2]; k <= r[1][2]; k++ {
			for j := r[0][1]; j <= r[1][1]; j++ {
				for i := r[0][0]; i <= r[1][0]; i++ {
					n := (k*ny+j)*nx + i
					dist[n] = min(dist[n], blendvol.PointTriangle(centre(i, j, k), t))
				}
			}
		}
	}
	g.Values = make([]float32, len(dist))
	for n, d := range dist {
		// A voxel within float32 rounding of the surface counts as inside, as OpenVDB's do.
		if inside[n] || d < remeshOnSurface {
			d = -d
		}
		g.Values[n] = float32((remeshBand - d) * vs)
	}
	return g, nil
}
