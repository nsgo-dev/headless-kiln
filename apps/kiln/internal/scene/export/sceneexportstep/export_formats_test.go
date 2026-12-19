package sceneexportstep

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexport3mf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestEncode3MFLeavesOutTinyObjects checks that an object with fewer than four triangles, which 3MF cannot hold, is reported and left out rather than failing the package.
func TestEncode3MFLeavesOutTinyObjects(t *testing.T) {
	b := solidBuilt(t, solidPart{name: "box", mesh: mustMesh(cadcore.Box(0.02, 0.01, 0.03)), color: math3d.Vec4{X: 1, W: 1}})
	n := scene3d.NewNode("card")
	_ = b.Layers["main"].AddChild(n)
	b.Objects["card"] = n
	quad := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2, 0, 2, 3}}
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: "card", Parts: []scenemodel.Part{{Mesh: quad, MeshID: 9, MaterialID: 9, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}}})
	data, tris, issues, err := sceneexport3mf.Encode3MF(b, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatalf("Encode3MF: %v", err)
	}
	if tris != 12 {
		t.Errorf("triangles = %d, want the box's 12", tris)
	}
	var card *sceneexportsolid.SolidIssue
	for i := range issues {
		if issues[i].Object == "card" {
			card = &issues[i]
		}
	}
	if card == nil || !card.Omitted || !strings.Contains(card.String(), "left out of the 3MF") {
		t.Fatalf("card issue = %+v, want it reported as left out", card)
	}
	if len(data) == 0 {
		t.Fatal("no 3MF bytes")
	}
}
