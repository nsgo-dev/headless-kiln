package clitintmask

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The defaults and limits of the octree modes, Blender's Remesh modifier's.
const (
	remeshOctreeDefaultDepth = 4
	remeshOctreeMaxDepth     = 24
	remeshOctreeDefaultScale = 0.9
	remeshOctreeMaxScale     = 0.99
	// remeshSharpness is Blender's default Sharpness, which -mode sharp keeps.
	remeshSharpness = 1
)

// remeshOctreeModes maps -mode's octree values to blendgen's modes.
var remeshOctreeModes = map[string]int64{
	"blocks": blendgen.OctreeBlocks,
	"smooth": blendgen.OctreeSmooth,
	"sharp":  blendgen.OctreeSharp,
}

// remeshOctreeOptions configures -mode blocks, smooth and sharp, as the Remesh modifier's Octree Depth, Scale and Remove Disconnected threshold do; a RemoveDisconnected of 0 keeps every piece.
type remeshOctreeOptions struct {
	Name               string
	Mode               string
	Depth              int
	Scale              float64
	RemoveDisconnected float64
}

// validate checks the options as the command and the stack step report them, naming each field by name(field).
func (o remeshOctreeOptions) validate(name func(string) string) error {
	if _, ok := remeshOctreeModes[o.Mode]; !ok {
		return fmt.Errorf("%s must be blocks, smooth or sharp, got %q", name("mode"), o.Mode)
	}
	if o.Depth < 1 || o.Depth > remeshOctreeMaxDepth {
		return fmt.Errorf("%s must be between 1 and %d, got %d", name("octree-depth"), remeshOctreeMaxDepth, o.Depth)
	}
	if !(o.Scale > 0 && o.Scale <= remeshOctreeMaxScale) {
		return fmt.Errorf("%s must be above 0 and at most %g, got %v", name("octree-scale"), remeshOctreeMaxScale, o.Scale)
	}
	if !(o.RemoveDisconnected >= 0 && o.RemoveDisconnected <= 1) {
		return fmt.Errorf("%s must be between 0 and 1, got %v", name("remove-disconnected"), o.RemoveDisconnected)
	}
	return nil
}

// remeshOctreeBuilt remeshes the visible triangles of src, joined in world space, as Blender's Remesh modifier does in Blocks, Smooth or Sharp mode on one object holding them with no transform: it turns them into Blender's axes, Z up, so that the octree, which depends on its axes, is Blender's, and turns the result back. The result is one flat-shaded part in the material of the largest source part; the report's Vertices are the remeshed surface's own and Triangles its quads' halves, each quad split along the diagonal from its first corner.
func remeshOctreeBuilt(src *scenemodel.Built, opts remeshOctreeOptions) (*sceneclothedit1.Scene, scenemesh.RemeshReport, error) {
	if src == nil {
		return nil, scenemesh.RemeshReport{}, errors.New("remesh: nil source scene")
	}
	tris, lo, hi, beforeVerts, baseMat, _ := scenemesh.CollectRemeshSource(src)
	if len(tris) == 0 {
		return nil, scenemesh.RemeshReport{}, errors.New("remesh: input mesh has no visible triangles")
	}
	in := &blend.Mesh{
		Positions:   make([][3]float32, 0, 3*len(tris)),
		FaceOffsets: make([]int32, 0, len(tris)+1),
		CornerVerts: make([]int32, 0, 3*len(tris)),
	}
	for _, t := range tris {
		in.FaceOffsets = append(in.FaceOffsets, int32(len(in.CornerVerts)))
		for _, p := range t {
			in.CornerVerts = append(in.CornerVerts, int32(len(in.Positions)))
			// glTF's +Y up is Blender's +Z, and glTF's +Z Blender's -Y.
			in.Positions = append(in.Positions, [3]float32{float32(p[0]), float32(-p[2]), float32(p[1])})
		}
	}
	in.FaceOffsets = append(in.FaceOffsets, int32(len(in.CornerVerts)))

	out, err := blendgen.RemeshOctree(in, remeshOctreeModes[opts.Mode], int64(opts.Depth), opts.Scale, remeshSharpness, opts.RemoveDisconnected)
	if err != nil {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: %w", err)
	}
	faces := len(out.FaceOffsets) - 1
	if faces <= 0 {
		return nil, scenemesh.RemeshReport{}, errors.New("remesh: the octree finds no surface; raise -octree-depth")
	}
	var mesh render3d.Mesh
	mesh.Positions = make([]math3d.Vec3, len(out.Positions))
	for i, p := range out.Positions {
		mesh.Positions[i] = math3d.Vec3{X: p[0], Y: p[2], Z: -p[1]}
	}
	quads := 0
	var built meshfaces.Builder
	corners := make([]uint32, 0, 4)
	for f := range faces {
		c := out.CornerVerts[out.FaceOffsets[f]:out.FaceOffsets[f+1]]
		if len(c) == 4 {
			quads++
			built.Quad(uint32(c[0]), uint32(c[1]), uint32(c[2]), uint32(c[3]))
			continue
		}
		corners = corners[:0]
		for _, v := range c {
			corners = append(corners, uint32(v))
		}
		built.Face(corners, meshfaces.Positions(mesh.Positions))
	}
	built.Into(&mesh)
	triangles := len(mesh.Indices) / 3
	boundary, nonManifold := scenemesh.CountWeldedOpenEdges(mesh)
	bb := mesh.Bounds()
	if err := mesh.GenerateNormals(false, 0); err != nil {
		return nil, scenemesh.RemeshReport{}, fmt.Errorf("remesh: normals: %w", err)
	}

	name := opts.Name
	if name == "" {
		name = "remeshed"
	}
	sc := sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{{Mesh: mesh, Material: baseMat}})
	sc.Path = name + ".glb"
	return sc, scenemesh.RemeshReport{
		BeforeVertices:   beforeVerts,
		BeforeTriangles:  len(tris),
		Vertices:         len(out.Positions),
		Triangles:        triangles,
		Quads:            quads,
		Resolution:       1 << opts.Depth,
		VoxelSize:        max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]) / opts.Scale / float64(int64(1)<<opts.Depth),
		Watertight:       boundary == 0 && nonManifold == 0,
		BoundaryEdges:    boundary,
		NonManifoldEdges: nonManifold,
		Bounds: scenecore4.Box{
			Min: scenecore2.Vec{float64(bb.Min.X), float64(bb.Min.Y), float64(bb.Min.Z)},
			Max: scenecore2.Vec{float64(bb.Max.X), float64(bb.Max.Y), float64(bb.Max.Z)},
		},
	}, nil
}
