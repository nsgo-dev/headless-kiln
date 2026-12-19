package gsplat

import (
	"errors"
	"fmt"
	"math"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Mesh defaults and limits.
const (
	DefaultMeshResolution = 128
	MinMeshResolution     = 16
	MaxMeshResolution     = 384
	DefaultMeshIso        = 0.5
	// maxMeshVertices bounds the density grid, 8 bytes and a 4-byte vertex list head per grid vertex.
	maxMeshVertices = 1 << 24
)

// MeshOptions configure Cloud.Mesh.
type MeshOptions struct {
	// Resolution is the number of grid cells along the longest side of the cloud's extent.
	Resolution int
	// Iso is the density the surface is drawn at: density at a point sums each splat's opacity times its Gaussian falloff there, so 0.5 is where a lone opaque splat is half covering.
	Iso float64
}

// MeshReport describes a mesh made by Cloud.Mesh.
type MeshReport struct {
	Grid      [3]int  `json:"grid"`
	Voxel     float64 `json:"voxel"`
	Iso       float64 `json:"iso"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
}

// Mesh turns the cloud into a closed triangle mesh: it sums the splats' Gaussians, each widened to at least three quarters of a cell so thin splats are not missed between samples, on a grid padded to stay empty at its border, extracts the Iso surface with scene.MarchingCubesGrid and colours each vertex with the splats' base colours weighted by their density there. The result is one drawable, object gsplat, with smooth normals and linear vertex colours.
func (c *Cloud) Mesh(opts MeshOptions) (*scenemodel.Built, MeshReport, error) {
	if opts.Resolution == 0 {
		opts.Resolution = DefaultMeshResolution
	}
	if opts.Iso == 0 {
		opts.Iso = DefaultMeshIso
	}
	rep := MeshReport{Iso: opts.Iso}
	if opts.Resolution < MinMeshResolution || opts.Resolution > MaxMeshResolution {
		return nil, rep, fmt.Errorf("gsplat: mesh resolution must be %d to %d cells, got %d", MinMeshResolution, MaxMeshResolution, opts.Resolution)
	}
	if !(opts.Iso > 0) || math.IsInf(opts.Iso, 0) {
		return nil, rep, fmt.Errorf("gsplat: mesh iso level must be positive, got %v", opts.Iso)
	}
	if len(c.Splats) == 0 {
		return nil, rep, errors.New("gsplat: no splats to mesh")
	}
	// The extent of the centres sizes the cells; the grid then reaches three of each splat's (widened) deviations past them.
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range c.Splats {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], float64(s.Pos[k])), max(hi[k], float64(s.Pos[k]))
		}
	}
	ext := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if ext <= 0 {
		ext = 3 * float64(maxScale(c.Splats[0]))
	}
	if !(ext > 0) {
		return nil, rep, errors.New("gsplat: the splats have no extent to mesh")
	}
	h := ext / float64(opts.Resolution)
	minSigma := 0.75 * h
	reach := 0.0
	for _, s := range c.Splats {
		reach = max(reach, 3*max(float64(maxScale(s)), minSigma))
	}
	reach = min(reach, ext)
	var origin [3]float64
	var dims [3]int
	total := 1
	for k := range 3 {
		origin[k] = lo[k] - reach - 2*h
		dims[k] = int(math.Ceil((hi[k]-lo[k]+2*reach)/h)) + 5
		total *= dims[k]
	}
	rep.Grid, rep.Voxel = dims, h
	if total > maxMeshVertices {
		return nil, rep, fmt.Errorf("gsplat: the density grid %dx%dx%d exceeds %d vertices; lower the resolution, or crop or clean the cloud so its splats are smaller", dims[0], dims[1], dims[2], maxMeshVertices)
	}
	grid := make([]float64, total)
	sx, sxy := dims[0], dims[0]*dims[1]
	c.eachInfluence(origin, h, dims, minSigma, func(_ int, gi int, w float64) { grid[gi] += w })
	for i := range grid {
		grid[i] -= opts.Iso
	}
	pos, idx := scenevertex.MarchingCubesGrid(grid, dims, origin, [3]float64{h, h, h})
	if len(idx) == 0 {
		return nil, rep, fmt.Errorf("gsplat: no density reaches the iso level %g; lower -mesh-iso or keep more opaque splats", opts.Iso)
	}
	// Colour: each vertex sits on a grid edge; list the vertices by the grid vertex below them, then let every splat weight its colour into the vertices of the cells it reaches, at their exact positions.
	head := make([]int32, total)
	for i := range head {
		head[i] = -1
	}
	next := make([]int32, len(pos))
	cell := func(v math3d.Vec3) int {
		var g [3]int
		p := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
		for k := range 3 {
			g[k] = min(dims[k]-1, max(0, int(math.Floor((p[k]-origin[k])/h+1e-6))))
		}
		return g[0] + g[1]*sx + g[2]*sxy
	}
	for i, v := range pos {
		ci := cell(v)
		next[i] = head[ci]
		head[ci] = int32(i)
	}
	sum := make([][4]float64, len(pos))
	c.eachInfluence(origin, h, dims, minSigma, func(si int, gi int, _ float64) {
		for vi := head[gi]; vi >= 0; vi = next[vi] {
			w := c.density(si, minSigma, pos[vi])
			if w <= 0 {
				continue
			}
			col := c.Splats[si].Color()
			sum[vi][0] += w * col[0]
			sum[vi][1] += w * col[1]
			sum[vi][2] += w * col[2]
			sum[vi][3] += w
		}
	})
	colors := make([]math3d.Vec4, len(pos))
	for i, s := range sum {
		col := [3]float64{0.5, 0.5, 0.5}
		if s[3] > 0 {
			col = [3]float64{s[0] / s[3], s[1] / s[3], s[2] / s[3]}
		}
		colors[i] = math3d.Vec4{X: float32(scenelighting.SRGBToLinear(col[0])), Y: float32(scenelighting.SRGBToLinear(col[1])), Z: float32(scenelighting.SRGBToLinear(col[2])), W: 1}
	}
	part := scenemodel.Part{Material: scenemodel.Material{Name: "gsplat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.9, NormalScale: 1, OcclusionStrength: 1}}
	part.Mesh.Positions, part.Mesh.Indices, part.Mesh.LinearColors = pos, idx, colors
	if err := part.Mesh.GenerateNormals(true, 0); err != nil {
		return nil, rep, fmt.Errorf("gsplat: mesh normals: %w", err)
	}
	part.VertexColors = part.Mesh.LinearColors
	rep.Vertices, rep.Triangles = len(part.Mesh.Positions), len(part.Mesh.Indices)/3
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("gsplat")
	if err := root.AddChild(node); err != nil {
		return nil, rep, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"gsplat": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "gsplat", Parts: []scenemodel.Part{part}}},
		Meshes:    1,
		Materials: 1,
	}
	return b, rep, nil
}

// widened is splat s's deviations, each at least minSigma.
func widened(s Splat, minSigma float64) [3]float64 {
	return [3]float64{max(float64(s.Scale[0]), minSigma), max(float64(s.Scale[1]), minSigma), max(float64(s.Scale[2]), minSigma)}
}

// density is splat si's contribution at p, zero beyond three deviations.
func (c *Cloud) density(si int, minSigma float64, p math3d.Vec3) float64 {
	s := c.Splats[si]
	r := rotMatrix(s.Rot)
	sd := widened(s, minSigma)
	d := [3]float64{float64(p.X - s.Pos[0]), float64(p.Y - s.Pos[1]), float64(p.Z - s.Pos[2])}
	q := 0.0
	for a := range 3 {
		l := (r[0][a]*d[0] + r[1][a]*d[1] + r[2][a]*d[2]) / sd[a]
		q += l * l
	}
	if q > 9 {
		return 0
	}
	return float64(s.Opacity) * math.Exp(-0.5*q)
}

// eachInfluence calls fn, splat by splat in order, for every grid vertex within three of the splat's widened deviations, with the splat's density there.
func (c *Cloud) eachInfluence(origin [3]float64, h float64, dims [3]int, minSigma float64, fn func(si, gi int, w float64)) {
	sx, sxy := dims[0], dims[0]*dims[1]
	for si, s := range c.Splats {
		if s.Opacity <= 0 {
			continue
		}
		r := rotMatrix(s.Rot)
		sd := widened(s, minSigma)
		var g0, g1 [3]int
		for k := range 3 {
			// The ellipsoid's half extent along world axis k.
			e := 3 * math.Sqrt(sq(r[k][0]*sd[0])+sq(r[k][1]*sd[1])+sq(r[k][2]*sd[2]))
			g0[k] = max(0, int(math.Ceil((float64(s.Pos[k])-e-origin[k])/h)))
			g1[k] = min(dims[k]-1, int(math.Floor((float64(s.Pos[k])+e-origin[k])/h)))
		}
		var inv [3][3]float64
		for a := range 3 {
			for k := range 3 {
				inv[a][k] = r[k][a] / sd[a]
			}
		}
		op := float64(s.Opacity)
		for z := g0[2]; z <= g1[2]; z++ {
			dz := origin[2] + float64(z)*h - float64(s.Pos[2])
			for y := g0[1]; y <= g1[1]; y++ {
				dy := origin[1] + float64(y)*h - float64(s.Pos[1])
				row := y*sx + z*sxy
				for x := g0[0]; x <= g1[0]; x++ {
					dx := origin[0] + float64(x)*h - float64(s.Pos[0])
					q := 0.0
					for a := range 3 {
						l := inv[a][0]*dx + inv[a][1]*dy + inv[a][2]*dz
						q += l * l
					}
					if q > 9 {
						continue
					}
					fn(si, row+x, op*math.Exp(-0.5*q))
				}
			}
		}
	}
}
