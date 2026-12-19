package clitest4

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// hookFixture writes a sphere "body" and an empty "Empty" at x = 1 that the clip "lift" raises 1 m over 1 s; the export keeps an empty only when something animates it.
func HookFixture(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	body := scene3d.NewNode("body")
	_ = root.AddChild(body)
	empty := scene3d.NewNode("Empty")
	empty.SetPosition(math3d.Vec3{X: 1})
	_ = root.AddChild(empty)
	b.Objects["body"] = body
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: body, Object: "body", Parts: []scenemodel.Part{{
		Mesh: clitest3.SdefSphere(1, 8, 12, clitest3.SdefIdentity), MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
	}}})
	b.Meshes, b.Materials = 1, 1
	anims := []scenemodel.GLBAnimation{{Name: "lift", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{{
		Node: empty, NodeName: "Empty", Path: scenemodel.GLBPathTranslation,
		Translations: []math3d.Vec3{{X: 1}, {X: 1, Y: 1}},
	}}}}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "body.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
