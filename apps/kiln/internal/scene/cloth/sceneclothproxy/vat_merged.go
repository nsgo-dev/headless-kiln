package sceneclothproxy

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// buildVATMergedGLB returns the rest-pose mesh of a soft bake as one node with one primitive whose vertex i is texel column i % texWidth, row i / texWidth, so a shader that gets no lookup UVs finds its texel from the vertex index alone. It keeps each part's TEXCOORD_0 when every part has one, and returns the rest-pose bounds.
func buildVATMergedGLB(targets []vatPartTarget, restPositions, restNormals [][3]float64) ([]byte, [3]float64, [3]float64, error) {
	n := len(restPositions)
	mesh := render3d.Mesh{Positions: make([]math3d.Vec3, n), Normals: make([]math3d.Vec3, n)}
	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for vi, p := range restPositions {
		nm := restNormals[vi]
		mesh.Positions[vi] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
		mesh.Normals[vi] = math3d.Vec3{X: float32(nm[0]), Y: float32(nm[1]), Z: float32(nm[2])}
		vatGrowBounds(&bmin, &bmax, p)
	}
	uvs := true
	for _, tgt := range targets {
		uvs = uvs && len(tgt.drawable.Parts[tgt.partIndex].Mesh.UVs) == tgt.vertCount
	}
	if uvs {
		mesh.UVs = make([]math3d.Vec2, 0, n)
	}
	for _, tgt := range targets {
		src := &tgt.drawable.Parts[tgt.partIndex].Mesh
		if uvs {
			mesh.UVs = append(mesh.UVs, src.UVs...)
		}
		for _, i := range src.Indices {
			mesh.Indices = append(mesh.Indices, uint32(tgt.baseVert)+i)
		}
		if len(src.Indices) == 0 {
			for v := range tgt.vertCount {
				mesh.Indices = append(mesh.Indices, uint32(tgt.baseVert+v))
			}
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("vat")
	if err := root.AddChild(node); err != nil {
		return nil, bmin, bmax, err
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"vat": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "vat", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "vat", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1}}}}},
		Meshes:    1,
		Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	return glb, bmin, bmax, err
}
