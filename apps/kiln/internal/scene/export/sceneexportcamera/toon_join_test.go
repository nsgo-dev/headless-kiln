package sceneexportcamera

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestEncodeGLBToonBindsLooksByMaterial checks that two characters whose materials share names keep their own looks through an export that renames one, and that a plain material sharing a name with a toon one takes no look.
func TestEncodeGLBToonBindsLooksByMaterial(t *testing.T) {
	tri := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}}, Indices: []uint32{0, 1, 2}}
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Objects: map[string]*scene3d.Node{}}
	add := func(obj string, parts ...scenemodel.Part) {
		n := scene3d.NewNode(obj)
		_ = layer.AddChild(n)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: obj, Parts: parts})
		b.Objects[obj] = n
	}
	look := func(width float32) scenefbx.ToonLook {
		return scenefbx.ToonLook{Part: "hair", Toon: scenefbx.ToonBands{Bands: 2, Threshold: 0.1, ShadowColor: "#a9b2dc"}, Outline: &scenefbx.ToonOutline{Color: "#203040", Width: width}}
	}
	part := func(mesh, mat uint32, name string, l *scenefbx.ToonLook) scenemodel.Part {
		p := scenemodel.Part{Mesh: tri, MeshID: mesh, MaterialID: mat, Material: scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}
		if l != nil {
			l.Apply(&p.Material)
		}
		return p
	}
	l1, l2 := look(1), look(2)
	add("prop", part(1, 1, "hair", nil))
	add("a", part(2, 2, "hair", &l1))
	add("b", part(3, 3, "hair", &l2))
	out, err := scenetoonmaterial.EncodeGLBToon(b, map[uint32]scenefbx.ToonLook{2: l1, 3: l2}, func() ([]byte, error) {
		var buf bytes.Buffer
		err := scenemodel.ExportGLB(b, &buf, scenemodel.ExportOptions{})
		return buf.Bytes(), err
	})
	if err != nil {
		t.Fatal(err)
	}
	var mats []struct {
		Name   string                     `json:"name"`
		Extras map[string]json.RawMessage `json:"extras"`
	}
	if err := json.Unmarshal(glbJSON(t, out)["materials"], &mats); err != nil {
		t.Fatal(err)
	}
	widths := map[string]float32{}
	for _, m := range mats {
		var l scenefbx.ToonLook
		if raw, ok := m.Extras[scenefbx.ToonExtrasKey]; ok {
			if err := json.Unmarshal(raw, &l); err != nil {
				t.Fatal(err)
			}
			widths[m.Name] = l.Outline.Width
		} else {
			widths[m.Name] = 0
		}
	}
	want := map[string]float32{"hair": 0, "hair.001": 1, "hair.002": 2}
	if len(widths) != len(want) {
		t.Fatalf("materials %v, want %v", widths, want)
	}
	for n, w := range want {
		if got, ok := widths[n]; !ok || got != w {
			t.Errorf("material %q outline width %v (present %v), want %v; all %v", n, got, ok, w, widths)
		}
	}
	for _, d := range b.Drawables {
		if d.Parts[0].Material.Name != "hair" {
			t.Errorf("%s's material is named %q after the export, want its name back", d.Object, d.Parts[0].Material.Name)
		}
	}
}
