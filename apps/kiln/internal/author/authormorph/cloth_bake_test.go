package authormorph

import (
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestClothGrid builds a subdivided vertical cloth sheet in the XY plane
// spanning x in [0, w], y in [0, h], z = 0, optionally with COLOR_0 vertex colors.
func makeTestClothGrid(t *testing.T, nx, ny int, w, h float32, vcolorFn func(ix, iy int) math3d.Vec4) *scenemodel.Built {
	t.Helper()
	nVerts := (nx + 1) * (ny + 1)
	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	var vcolors []math3d.Vec4
	if vcolorFn != nil {
		vcolors = make([]math3d.Vec4, 0, nVerts)
	}
	for iy := range ny + 1 {
		v := float32(iy) / float32(ny)
		for ix := range nx + 1 {
			u := float32(ix) / float32(nx)
			positions = append(positions, math3d.Vec3{X: u * w, Y: v * h, Z: 0})
			normals = append(normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
			uvs = append(uvs, math3d.Vec2{X: u, Y: v})
			if vcolorFn != nil {
				vcolors = append(vcolors, vcolorFn(ix, iy))
			}
		}
	}
	indices := make([]uint32, 0, nx*ny*6)
	stride := uint32(nx + 1)
	for iy := range ny {
		for ix := range nx {
			i0 := uint32(iy)*stride + uint32(ix)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			indices = append(indices, i0, i1, i3, i0, i3, i2)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("banner")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if vcolors != nil {
		mesh.LinearColors = vcolors
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"banner": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "banner",
			Parts: []scenemodel.Part{{
				Mesh:         mesh,
				MeshID:       1,
				MaterialID:   1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.8},
				VertexColors: vcolors,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

type clothTestGLBDoc struct {
	Meshes []struct {
		Primitives []struct {
			Targets []map[string]int `json:"targets"`
		} `json:"primitives"`
		Weights []float64 `json:"weights"`
		Extras  struct {
			TargetNames []string `json:"targetNames"`
		} `json:"extras"`
	} `json:"meshes"`
	Animations []struct {
		Name     string `json:"name"`
		Channels []struct {
			Sampler int `json:"sampler"`
			Target  struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		} `json:"channels"`
		Samplers []struct {
			Input         int    `json:"input"`
			Interpolation string `json:"interpolation"`
			Output        int    `json:"output"`
		} `json:"samplers"`
	} `json:"animations"`
}

func parseTestGLBJSON(t *testing.T, glb []byte) clothTestGLBDoc {
	t.Helper()
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 {
		t.Fatalf("invalid GLB header")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var doc clothTestGLBDoc
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON: %v", err)
	}
	return doc
}
