package sceneboids

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeUnitBoxScene(name string, color math3d.Vec4) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	boxNode := scene3d.NewNode(name)
	_ = root.AddChild(boxNode)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5},
			{X: -0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5},
		},
		Indices: []uint32{
			0, 2, 1, 0, 3, 2,
			4, 5, 6, 4, 6, 7,
			0, 1, 5, 0, 5, 4,
			2, 3, 7, 2, 7, 6,
			0, 4, 7, 0, 7, 3,
			1, 2, 6, 1, 6, 5,
		},
	}
	d := &scenemodel.Drawable{
		Node:   boxNode,
		Object: name,
		Parts: []scenemodel.Part{{
			Mesh:       m,
			MeshID:     1,
			MaterialID: 1,
			Material:   scenemodel.Material{BaseColor: color},
		}},
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: boxNode},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: name + ".glb", Built: built}
}

func TestBuildScatteredSceneAndExportGLB(t *testing.T) {
	surf := makeUnitBoxScene("terrain", math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.3, W: 1})
	propA := makeUnitBoxScene("rockA", math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	propB := makeUnitBoxScene("rockB", math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.3, W: 1})

	pts, _, err := sceneclothedit3.ScatterPointsFromScene(surf, scenescatter.ScatterOptions{
		Count:         15,
		MinDist:       0.1,
		Seed:          5,
		MaxSlopeDeg:   45,
		MaxSlopeSet:   true,
		NormalAlign:   0.5,
		ScaleMin:      0.1,
		ScaleMax:      0.2,
		YawRandom:     true,
		InstanceCount: 2,
	})
	if err != nil {
		t.Fatalf("ScatterPointsFromScene: %v", err)
	}
	if len(pts) == 0 {
		t.Fatal("expected placed points on terrain top face")
	}

	sc, err := sceneclothedit1.BuildScatteredScene("forest", surf, []*sceneclothedit1.Scene{propA, propB}, pts, true)
	if err != nil {
		t.Fatalf("BuildScatteredScene: %v", err)
	}
	// 1 surface drawable + len(pts) instanced drawables.
	if len(sc.Built.Drawables) != 1+len(pts) {
		t.Fatalf("expected %d drawables, got %d", 1+len(pts), len(sc.Built.Drawables))
	}
	// Only 3 distinct meshes (surface + propA + propB) thanks to MeshID sharing!
	if sc.Built.Meshes != 3 {
		t.Fatalf("expected 3 shared meshes, got %d", sc.Built.Meshes)
	}

	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glb) < 100 || report.Meshes != 3 {
		t.Fatalf("unexpected GLB export: bytes=%d report=%+v", len(glb), report)
	}
}
