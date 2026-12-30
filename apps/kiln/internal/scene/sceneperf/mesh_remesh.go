package sceneperf

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshtransfer"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenevoxel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// RemeshBuilt converts any visible triangle mesh in src into a clean, watertight, uniform-density surface on a grid of voxels (scenevoxel). Optional Taubin smoothing, QEM target-triangle decimation, UV unwrapping and attribute re-projection run on it.
func RemeshBuilt(src *scenemodel.Built, opts scenemesh.RemeshOptions) (*sceneclothedit1.Scene, scenemesh.RemeshReport, error) {
	if src == nil {
		return nil, scenemesh.RemeshReport{}, errors.New("remesh: nil source scene")
	}
	if math.IsNaN(opts.VoxelSize) || math.IsInf(opts.VoxelSize, 0) || opts.VoxelSize < 0 {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: voxel-size must be non-negative, got %v", opts.VoxelSize)
	}
	if opts.Smooth < 0 || opts.Smooth > scenemesh.RemeshMaxSmooth {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: smooth must be between 0 and %d, got %d", scenemesh.RemeshMaxSmooth, opts.Smooth)
	}
	if opts.TargetTriangles < 0 {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: target-tris must be non-negative, got %d", opts.TargetTriangles)
	}

	tris, lo, hi, beforeVerts, baseMat, hasColors := scenemesh.CollectRemeshSource(src)
	if len(tris) == 0 {
		return nil, scenemesh.RemeshReport{}, errors.New("remesh: input mesh has no visible triangles")
	}

	span := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	maxSpan := max(span[0], max(span[1], span[2]))
	if maxSpan <= 1e-9 {
		return nil, scenemesh.RemeshReport{}, errors.New("remesh: input mesh has zero-sized bounds")
	}

	voxel := opts.VoxelSize
	if voxel == 0 {
		res := opts.Resolution
		if res == 0 {
			res = scenemesh.RemeshDefaultResolution
		}
		if res < scenesculpt.SculptMinResolution || res > scenesculpt.SculptMaxResolution {
			return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, res)
		}
		_, voxel = scenesculpt.SculptPadVoxel(maxSpan, 0, res)
	}
	surface, err := scenevoxel.Remesh(tris, voxel, opts.Sharp)
	if err != nil {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: %w", err)
	}
	mesh, features := voxelMesh(surface)
	quads := len(surface.Quads)

	if opts.Smooth > 0 {
		mesh = scenemesh.TaubinSmoothMesh(mesh, opts.Smooth, opts.Sharp)
	}

	name := opts.Name
	if name == "" {
		name = "remeshed"
	}
	sc := sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{{
		Mesh:     mesh,
		Material: baseMat,
	}})
	sc.Path = name + ".glb"

	if opts.TargetTriangles > 0 && len(mesh.Indices)/3 > opts.TargetTriangles {
		if _, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{
			TargetTriangles: opts.TargetTriangles,
		}); err != nil {
			return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: decimate: %w", err)
		}
	}

	uvCharts := 0
	if opts.UnwrapUV {
		mrep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{
			UnwrapUV: true,
		})
		if err != nil {
			return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: unwrap uv: %w", err)
		}
		uvCharts = mrep.UVCharts
	}

	var projectedAttrs []string
	if opts.ProjectDetails {
		attrs := []scenemesh.TransferAttr{scenemesh.TransferNormals}
		if hasColors {
			attrs = append(attrs, scenemesh.TransferColors)
		}
		trep, err := scenemeshtransfer.TransferAttributes(sc.Built, src, scenemesh.TransferOptions{
			Attrs: attrs,
			Mix:   1.0,
		})
		if err != nil {
			return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: project details: %w", err)
		}
		projectedAttrs = trep.Attrs
	}

	finalMesh := sc.Built.Drawables[0].Parts[0].Mesh
	boundary, nonManifold := scenemesh.CountWeldedOpenEdges(finalMesh)
	bb := finalMesh.Bounds()

	report := scenemesh.RemeshReport{
		BeforeVertices:   beforeVerts,
		BeforeTriangles:  len(tris),
		Vertices:         len(finalMesh.Positions),
		Triangles:        len(finalMesh.Indices) / 3,
		Resolution:       int(math.Round(maxSpan/voxel)) + 5,
		VoxelSize:        voxel,
		Sharp:            opts.Sharp,
		FeatureVertices:  features,
		Smooth:           opts.Smooth,
		TargetTriangles:  opts.TargetTriangles,
		Watertight:       boundary == 0 && nonManifold == 0,
		BoundaryEdges:    boundary,
		NonManifoldEdges: nonManifold,
		ProjectedAttrs:   projectedAttrs,
		UVCharts:         uvCharts,
		Quads:            quads,
		Bounds: scenecore4.Box{
			Min: scenecore2.Vec{float64(bb.Min.X), float64(bb.Min.Y), float64(bb.Min.Z)},
			Max: scenecore2.Vec{float64(bb.Max.X), float64(bb.Max.Y), float64(bb.Max.Z)},
		},
	}
	return sc, report, nil
}

// voxelMesh is s as triangles, two for each quad in turn as author.QuadLayout pairs them, smooth but for the edges of its feature vertices, and the number of those.
func voxelMesh(s *scenevoxel.Surface) (render3d.Mesh, int) {
	mesh := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(s.Positions)),
		Normals:   make([]math3d.Vec3, len(s.Positions)),
		Indices:   make([]uint32, 0, 6*len(s.Quads)),
	}
	for i, p := range s.Positions {
		mesh.Positions[i] = math3d.Vec3{X: p[0], Y: p[1], Z: p[2]}
	}
	for _, q := range s.Quads {
		mesh.Indices = append(mesh.Indices, uint32(q[0]), uint32(q[2]), uint32(q[3]), uint32(q[2]), uint32(q[0]), uint32(q[1]))
		// The product of the diagonals is the quad's normal, twice its area long.
		n := mesh.Positions[q[2]].Sub(mesh.Positions[q[0]]).Cross(mesh.Positions[q[3]].Sub(mesh.Positions[q[1]]))
		for _, v := range q {
			mesh.Normals[v] = mesh.Normals[v].Add(n)
		}
	}
	for i, n := range mesh.Normals {
		// Scaled up first, as the areas of small voxels squared can be too small for a float32.
		if m := max(n.X, -n.X, n.Y, -n.Y, n.Z, -n.Z); m > 0 {
			mesh.Normals[i] = n.Scale(1 / m).Norm()
		} else {
			mesh.Normals[i] = math3d.Vec3{Y: 1}
		}
	}
	features := 0
	for _, f := range s.Feature {
		if f {
			features++
		}
	}
	if features > 0 {
		scenesculpt.SplitCreaseNormals(&mesh, s.Feature)
	}
	return mesh, features
}
