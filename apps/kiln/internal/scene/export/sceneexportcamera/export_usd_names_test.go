package sceneexportcamera

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestEncodeUSDAMaterialPrimNames checks that Material prims take their materials' names as prim names, deduplicated in material order, with material_N left for unnamed materials and never shared with a named one.
func TestEncodeUSDAMaterialPrimNames(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{})
	d := b.Drawables[0]
	whole := d.Parts[0].Mesh
	names := []string{"brass", "brass", "Brass Trim!", "9mm", "", "material_7", ""}
	want := []string{"brass", "brass_1", "Brass_Trim_", "_9mm", "material_5", "material_7", "material_7_1"}
	d.Parts = nil
	for i, name := range names {
		m := whole
		m.Indices = slices.Clone(whole.Indices[3*i : 3*i+3])
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: m, MeshID: uint32(i + 1), MaterialID: uint32(i + 10), Material: scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: float32(i) / 8, W: 1}}})
	}
	data, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	l := parseUSDA(t, data)
	mesh := l.Find("/Root/main/cube/Mesh")
	if mesh == nil {
		t.Fatalf("no mesh:\n%s", data)
	}
	var got []string
	for _, p := range l.Find("/Root/Materials").Children {
		if p.Type != "Material" {
			t.Fatalf("%s is a %s", p.Name, p.Type)
		}
		got = append(got, p.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("materials %v, want %v", got, want)
	}
	for i, name := range want {
		sub := mesh.Child(name)
		if sub == nil || sub.Type != "GeomSubset" {
			t.Fatalf("no GeomSubset %s under the mesh:\n%s", name, data)
		}
		if b := sub.Props["material:binding"]; b != "</Root/Materials/"+name+">" {
			t.Fatalf("subset %s (material %q) binds %s", name, names[i], b)
		}
	}

	again, _, _, err := EncodeUSDA(b, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, again) {
		t.Fatal("two encodings of the same scene differ")
	}
}

// TestEncodeUSDZNamedMaterialMaps checks that a named material's maps inside a .usdz are filed under its name and that its shader reads them from there.
func TestEncodeUSDZNamedMaterialMaps(t *testing.T) {
	b := usdCubeScene(scenemodel.Material{Name: "oak planks", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: solidTexture("oak")})
	data, _, err := EncodeUSDZ(b, sceneexportsolid.SolidOptions{Name: "crate", Sidecar: "crate"})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	for _, f := range zr.File {
		entries = append(entries, f.Name)
	}
	if want := []string{"crate.usdc", "textures/oak_planks_baseColor.png"}; !slices.Equal(entries, want) {
		t.Fatalf("entries %v, want %v", entries, want)
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	var layer bytes.Buffer
	if _, err := layer.ReadFrom(rc); err != nil {
		t.Fatal(err)
	}
	rc.Close()
	text := usdzText(t, b, sceneexportsolid.SolidOptions{Name: "crate", Sidecar: "crate"}, layer.Bytes())
	for _, want := range []string{
		"rel material:binding = </crate/Materials/oak_planks>",
		`def Material "oak_planks"`,
		"asset inputs:file = @textures/oak_planks_baseColor.png@",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("layer lacks %q:\n%s", want, text)
		}
	}
}
