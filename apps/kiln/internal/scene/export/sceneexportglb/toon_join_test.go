package sceneexportglb

import (
	"bytes"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestExportedSkipsDropsEncodedToonLooks checks that the toon shading and outline ExportGLB reports dropping are not reported for a material EncodeGLBToon writes its look into, but are for a toon material it has no look for, under the name the material is exported with.
func TestExportedSkipsDropsEncodedToonLooks(t *testing.T) {
	tri := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2}}
	layer := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Objects: map[string]*scene3d.Node{}}
	look := scenefbx.ToonLook{Toon: scenefbx.ToonBands{Bands: 2, Threshold: 0.1}, Outline: &scenefbx.ToonOutline{Color: "#203040", Width: 1}}
	for i, name := range []string{"skin", "cloth"} {
		p := scenemodel.Part{Mesh: tri, MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Material: scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}
		look.Apply(&p.Material)
		n := scene3d.NewNode(name)
		_ = layer.AddChild(n)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{p}})
		b.Objects[name] = n
	}
	var report scenemodel.ExportReport
	if _, err := scenetoonmaterial.EncodeGLBToon(b, map[uint32]scenefbx.ToonLook{1: look}, func() ([]byte, error) {
		var buf bytes.Buffer
		err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{Report: &report})
		return buf.Bytes(), err
	}); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, sk := range ExportedSkips(report.Skipped) {
		got = append(got, sk.Target+": "+sk.Detail)
	}
	if want := []string{"cloth: shading: toon", "cloth: outline"}; !slices.Equal(got, want) {
		t.Errorf("skips = %q, want %q", got, want)
	}
}
