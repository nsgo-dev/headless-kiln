package blendgen

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/subdiv"
)

// MultiresModifierData flags, as the Python API's settings set them.
const (
	multiresCreases       = 4
	multiresCustomNormals = 8
)

// Multires evaluates the Multiresolution modifier at its viewport level, or its render level when evaluated for a render (blend.Modifier.ForRender): the mesh subdivided onto its Catmull-Clark limit surface as Subsurf does, with the modifier's quality, boundary and UV smoothing and creases, each vertex then moved by the displacement sculpted into the mesh (see multiresDisplace). Attributes are carried as Subsurf carries them. A level of 0 leaves the mesh as it is.
func Multires(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	total := int(v.Int("totlvl"))
	levels := min(int(v.Int("lvl")), total)
	if md.ForRender() {
		levels = min(int(v.Int("renderlvl")), total)
	}
	if levels <= 0 || len(m.Positions) == 0 {
		return m, nil
	}
	if total > 10 {
		return nil, errors.New("multiresolution: more than 10 levels")
	}
	if err := checkSubdivision(m, levels); err != nil {
		return nil, fmt.Errorf("multiresolution: %w", err)
	}
	grids, err := multiresGrids(m, total)
	if err != nil {
		return nil, err
	}
	flags := v.Int("flags")
	opts := subdiv.Options{Levels: levels, Quality: 4, Limit: true, SharpCorners: v.Int("boundary_smooth") == 1}
	if q := int(v.Int("quality")); q > 0 {
		opts.Quality = q
	}
	uvMode := subdiv.FVarBoundaries
	if i := int(v.Int("uv_smooth")); i >= 0 && i < len(subsurfUVModes) {
		uvMode = subsurfUVModes[i]
	}
	s, err := subdiv.Subdivide(subdivMesh(m, flags&multiresCreases != 0), opts)
	if err != nil {
		return nil, err
	}
	pos := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		pos[i] = f64(p)
	}
	limit, points := s.Grids(pos)
	positions := multiresDisplace(m, limit, points, grids, total, levels)
	return subdivided(m, s, positions, uvMode, flags&multiresCustomNormals != 0, v.File().Version), nil
}

// multiresGrids reads the displacement sculpted into m (its MDisps corner layer), one grid of side 2^(total-1)+1 per corner, row by row, nil for a mesh without one.
func multiresGrids(m *blend.Mesh, total int) ([][]float32, error) {
	v := m.Value
	if !v.Valid() {
		return nil, nil
	}
	f := v.File()
	cd := v.Sub("ldata", "corner_data")
	lb := cd.Deref("layers")
	if lb == nil {
		return nil, nil
	}
	side := 1<<(total-1) + 1
	for i, l := range f.Elems(lb) {
		if i >= int(cd.Int("totlayer")) {
			break
		}
		b := l.Deref("data")
		if b == nil || f.SDNA.Structs[b.SDNAIndex].Name != "MDisps" {
			continue
		}
		corners := f.Elems(b)
		if len(corners) != len(m.CornerVerts) {
			return nil, fmt.Errorf("multiresolution: displacement for %d corners on a mesh of %d", len(corners), len(m.CornerVerts))
		}
		grids := make([][]float32, len(corners))
		for c, e := range corners {
			if e.Int("totdisp") == 0 {
				continue
			}
			d := f.Float32s(e.Deref("disps"))
			if int(e.Int("totdisp")) != side*side || len(d) < 3*side*side {
				return nil, fmt.Errorf("multiresolution: corner %d holds %d displacements, want %d", c, e.Int("totdisp"), side*side)
			}
			grids[c] = d
		}
		return grids, nil
	}
	return nil, nil
}

// multiresDisplace moves each subdivided vertex from its limit position by the displacement its grids hold for it, sampled from the total-level grids at levels: a displacement x, y, z is x along the grid's X tangent, y along its Y tangent, both normalized, and z along the normal, Y × X normalized. Where grids disagree, a vertex takes what Blender makes of them: the grids of each face it lies on averaged in turn, corner by corner (so at a face's centre the last corner's grid counts for half and the first two for 1/2^(n-1) each), then the mean over those faces.
func multiresDisplace(m *blend.Mesh, limit [][3]float64, points []subdiv.GridPoint, grids [][]float32, total, levels int) [][3]float32 {
	sum := make([]vec3, len(limit))
	faces := make([]int, len(limit))
	chain := make([]vec3, len(limit))
	face := make([]int32, len(limit))
	for v := range face {
		face[v] = -1
	}
	side := int32(1)<<(total-1) + 1
	step := int32(1) << (total - levels)
	for _, g := range points {
		var d vec3
		if grids != nil {
			if disp := grids[m.FaceOffsets[g.Face]+g.Corner]; disp != nil {
				i := 3 * (g.Y*step*side + g.X*step)
				u, w := norm3(g.DU), norm3(g.DV)
				n := norm3(cross3(g.DV, g.DU))
				d = add3(add3(scale3(u, float64(disp[i])), scale3(w, float64(disp[i+1]))), scale3(n, float64(disp[i+2])))
			}
		}
		v := g.Vertex
		if face[v] == g.Face {
			chain[v] = scale3(add3(chain[v], d), 0.5)
			continue
		}
		if face[v] >= 0 {
			sum[v], faces[v] = add3(sum[v], chain[v]), faces[v]+1
		}
		face[v], chain[v] = g.Face, d
	}
	out := make([][3]float32, len(limit))
	for v, p := range limit {
		if face[v] >= 0 {
			p = add3(p, scale3(add3(sum[v], chain[v]), 1/float64(faces[v]+1)))
		}
		out[v] = f32(p)
	}
	return out
}
