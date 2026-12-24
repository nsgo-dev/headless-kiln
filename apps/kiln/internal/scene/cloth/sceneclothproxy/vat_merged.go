package sceneclothproxy

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The glTF application attributes a merged rigid or bones mesh carries, each four floats per vertex.
const (
	// VATPieceAttribute holds a rigid vertex's piece pivot in xyz, in the space of POSITION, and its piece index in w.
	VATPieceAttribute = "_VAT_PIECE"
	// VATJointsAttribute holds a bones vertex's four bone indices, as JOINTS_0 would, and VATWeightsAttribute their weights, summing to 1.
	VATJointsAttribute  = "_VAT_JOINTS"
	VATWeightsAttribute = "_VAT_WEIGHTS"
)

// buildVATMergedGLB returns positions and normals, one entry per baked vertex in texel order, as one node with one primitive whose vertex i is baked vertex i, so a shader finds its texel or piece from the vertex index or custom alone. It keeps each part's TEXCOORD_0 when every part has one, writes custom as application attributes, and returns the bounds of positions.
func buildVATMergedGLB(targets []vatPartTarget, positions, normals [][3]float64, custom map[string]render3d.VertexAttribute) ([]byte, [3]float64, [3]float64, error) {
	n := len(positions)
	mesh := render3d.Mesh{Positions: make([]math3d.Vec3, n), Normals: make([]math3d.Vec3, n), Custom: custom}
	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for vi, p := range positions {
		nm := normals[vi]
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

// vatRigidMergedAttributes returns the VATPieceAttribute of every baked vertex of a rigid bake, whose pieces hold their pivots.
func vatRigidMergedAttributes(targets []vatPartTarget, pieces []vatPiece) map[string]render3d.VertexAttribute {
	var data []float32
	for _, tgt := range targets {
		p := pieces[tgt.piece].pivot
		for range tgt.vertCount {
			data = append(data, float32(p[0]), float32(p[1]), float32(p[2]), float32(tgt.piece))
		}
	}
	return map[string]render3d.VertexAttribute{VATPieceAttribute: {Format: render3d.VertexAttributeFloat, Components: 4, Data: data}}
}

// mergedAttributes returns every baked vertex's bone indices and weights as the VATJointsAttribute and VATWeightsAttribute attributes.
func (bt *vatBoneTable) mergedAttributes() map[string]render3d.VertexAttribute {
	joints := make([]float32, 0, 4*len(bt.joints))
	weights := make([]float32, 0, 4*len(bt.weights))
	for i, j := range bt.joints {
		w := bt.weights[i]
		joints = append(joints, float32(j[0]), float32(j[1]), float32(j[2]), float32(j[3]))
		weights = append(weights, w.X, w.Y, w.Z, w.W)
	}
	return map[string]render3d.VertexAttribute{
		VATJointsAttribute:  {Format: render3d.VertexAttributeFloat, Components: 4, Data: joints},
		VATWeightsAttribute: {Format: render3d.VertexAttributeFloat, Components: 4, Data: weights},
	}
}
