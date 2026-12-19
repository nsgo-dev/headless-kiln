package sceneperf

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshtransfer"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// RemeshBuilt converts any visible triangle mesh in src into a clean, watertight,
// uniform-density surface by evaluating its signed distance field (exact BVH
// distance signed by a hierarchical generalized winding number) onto a sparse
// voxel grid and extracting it with Kiln's Surface Nets / sharp dual-contouring
// polygonizer. Optional Taubin smoothing, QEM target-triangle decimation, UV
// unwrapping and attribute re-projection run on the extracted mesh.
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

	res := opts.Resolution
	if opts.VoxelSize > 0 {
		// sculptPadVoxel adds 2.5 exterior voxels on each side so voxel = span / (res - 5).
		derived := int(math.Round(maxSpan/opts.VoxelSize)) + 5
		res = max(scenesculpt.SculptMinResolution, min(scenesculpt.SculptMaxResolution, derived))
	} else {
		if res == 0 {
			res = scenemesh.RemeshDefaultResolution
		}
		if res < scenesculpt.SculptMinResolution || res > scenesculpt.SculptMaxResolution {
			return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: resolution must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, res)
		}
	}

	bvh := scenecore8.NewSurfaceBVH(tris)
	wn := scenemesh.NewWindingBVH(bvh)
	sdf := func(x, y, z float64) float64 {
		p := [3]float64{x, y, z}
		_, dist := bvh.Closest(p, nil)
		if math.Abs(wn.Eval(p)) >= 0.5 {
			return -dist
		}
		return dist
	}

	var pos, size [3]float64
	for c := range 3 {
		pos[c] = 0.5 * (lo[c] + hi[c])
		size[c] = max(hi[c]-lo[c], 1e-6)
	}
	k := 0.0
	doc := &scenesculpt.SculptDoc{
		Version:    1,
		Resolution: res,
		Primitives: []scenesculpt.SculptPrimitive{{
			Shape: "box",
			Pos:   pos,
			Size:  size,
			K:     &k,
			Sharp: opts.Sharp,
		}},
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: compile grid: %w", err)
	}
	f.Prims[0].Sdf = sdf

	mesh, _, ext, err := f.PolygonizeStats()
	if err != nil {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: polygonize: %w", err)
	}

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
		Resolution:       res,
		VoxelSize:        f.InternalVoxel,
		Sharp:            opts.Sharp,
		FeatureVertices:  ext.FeatureVertices,
		Smooth:           opts.Smooth,
		TargetTriangles:  opts.TargetTriangles,
		Watertight:       boundary == 0 && nonManifold == 0,
		BoundaryEdges:    boundary,
		NonManifoldEdges: nonManifold,
		ProjectedAttrs:   projectedAttrs,
		UVCharts:         uvCharts,
		Bounds: scenecore4.Box{
			Min: scenecore2.Vec{float64(bb.Min.X), float64(bb.Min.Y), float64(bb.Min.Z)},
			Max: scenecore2.Vec{float64(bb.Max.X), float64(bb.Max.Y), float64(bb.Max.Z)},
		},
	}
	return sc, report, nil
}
