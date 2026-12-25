package rendercore

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// cullQuadGLB is a GLB of a single-sided glowing 1 m quad facing -Z, its material marked as .blend import marks one with Backface Culling when marked.
func cullQuadGLB(t *testing.T, marked bool) []byte {
	t.Helper()
	root := scene3d.NewNode("main")
	quad := scene3d.NewNode("quad")
	root.AddChild(quad)
	m := scenemodel.Material{Name: "Glow", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Emissive: math3d.Vec3One(), Roughness: 1, NormalScale: 1, OcclusionStrength: 1}
	if marked {
		m.Extras = `{"` + RasterCullingExtrasKey + `":true}`
	}
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: -0.5, Y: -0.5}, {X: -0.5, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: -0.5}},
		Normals:   []math3d.Vec3{{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	b := &scenemodel.Built{Nodes3D: sceneformat.Nodes3D{Layers: map[string]*scene3d.Node{"main": root}}}
	b.Drawables = []*scenemodel.Drawable{{Node: quad, Object: "quad", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, Material: m, MaterialID: 1}}}}
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{ResourceExtras: true}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestIgnoreRasterCulling path-traces single-sided quads seen from behind: those whose material carries the mark of a .blend material with Backface Culling show, alone or beside an unmarked one, the unmarked ones stay culled, and the materials are single-sided again after the render, so the rasterizer still culls them.
func TestIgnoreRasterCulling(t *testing.T) {
	fsys := fstest.MapFS{"marked.glb": {Data: cullQuadGLB(t, true)}, "plain.glb": {Data: cullQuadGLB(t, false)}}
	for _, tc := range []struct {
		name        string
		left, right string
		show        [2]bool
		ignore      bool
	}{
		{"marked alone", "marked.glb", "", [2]bool{true, false}, true},
		{"marked beside plain", "marked.glb", "plain.glb", [2]bool{true, false}, false},
		{"plain alone", "plain.glb", "", [2]bool{false, false}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := []sceneformat.ObjectDoc{{ID: "left", Model: tc.left, X: -1}}
			if tc.right != "" {
				objs = append(objs, sceneformat.ObjectDoc{ID: "right", Model: tc.right, X: 1})
			}
			b, err := scenemodel.Build(&sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "cull", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objs}}}, scene3d.NewScene().Root(), scenemodel.NewAssets(fsys))
			if err != nil {
				t.Fatal(err)
			}
			cam := &scene3d.Camera{Pos: math3d.Vec3{Z: 3}, Rot: math3d.QuatIdentity(), Projection: scene3d.Projection{Kind: scene3d.ProjectionPerspective, FOVY: math.Pi / 3, Aspect: 2, Near: 0.1, Far: 20}}
			opts := lightbake.CameraRenderOptions{Width: 32, Height: 16, Samples: 1, DirectOnly: true, Seed: 1}
			restore := IgnoreRasterCulling(b, &opts)
			if opts.IgnoreCulling != tc.ignore {
				t.Errorf("IgnoreCulling %v, want %v", opts.IgnoreCulling, tc.ignore)
			}
			ci, err := lightbake.RenderCamera(b, cam, opts)
			restore()
			if err != nil {
				t.Fatal(err)
			}
			// The view is 6.9 m wide at the quads, so their middles lie 1 / 6.9 of it from the centre.
			for i, x := range []int{11, 20} {
				if shown := ci.Pix[8*32+x].X > 0.5; shown != tc.show[i] {
					t.Errorf("quad %d shown %v, want %v", i, shown, tc.show[i])
				}
			}
			for _, d := range b.Drawables {
				if d.Parts[0].Material.DoubleSided {
					t.Errorf("%s is left double-sided", d.Object)
				}
			}
		})
	}
}
