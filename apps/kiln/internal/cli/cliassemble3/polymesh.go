package cliassemble3

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func loadPolyMesh(path string, repair bool) (*cadcore.PolyMesh, error) {
	verts, tris, err := sceneclothedit3.LoadMeshTriangles(path)
	if err != nil {
		return nil, err
	}
	m := trianglesToPolyMesh(verts, tris)
	topo := m.CheckTopology()
	if topo.Watertight && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume > 0 {
		return m, nil
	}
	if repair {
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range verts {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
			}
		}
		diagLen := cadcore.Vec3{X: hi[0] - lo[0], Y: hi[1] - lo[1], Z: hi[2] - lo[2]}.Len()
		res := meshrepair.Repair(verts, tris, meshrepair.Tolerance(diagLen))
		repairedTris := make([][3]int32, len(res.Tris))
		for i, t := range res.Tris {
			repairedTris[i] = t.V
		}
		m = trianglesToPolyMesh(res.Verts, repairedTris)
		topo = m.CheckTopology()
		if topo.Watertight && topo.NonManifoldEdges == 0 && topo.OrientationErrors == 0 && topo.Volume > 0 {
			return m, nil
		}
	}
	return nil, fmt.Errorf("%s is not a closed outward solid (boundary=%d, nonManifold=%d, orientErr=%d, volume=%.6g)",
		path, topo.BoundaryEdges, topo.NonManifoldEdges, topo.OrientationErrors, topo.Volume)
}

func trianglesToPolyMesh(verts [][3]float64, tris [][3]int32) *cadcore.PolyMesh {
	m := cadcore.NewPolyMesh()
	for _, v := range verts {
		m.AddVert(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]})
	}
	for _, t := range tris {
		m.AddFace([]int{int(t[0]), int(t[1]), int(t[2])}, "", false)
	}
	return m
}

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
