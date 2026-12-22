package cliassemble3

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func PolyMeshToScene(name string, m *cadcore.PolyMesh) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)

	tris := m.Triangulate(cadcompile.DefaultMaterialName)
	defaultMat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1.0},
		Roughness: 0.5,
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts:  make([]scenemodel.Part, 0, len(tris)),
	}
	for i, tp := range tris {
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:       tp.Mesh,
			MeshID:     uint32(i + 1),
			Material:   defaultMat,
			MaterialID: 1,
		})
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         b,
		MaterialNames: map[uint32]string{1: cadcompile.DefaultMaterialName},
	}
}
