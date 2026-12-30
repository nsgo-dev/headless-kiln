package sceneexportcamera

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportdae"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// textureSlots returns the fields of v, a material or a part of one, that hold a texture, by their names.
func textureSlots(v reflect.Value, path string) map[string]**scenemodel.Texture {
	out := map[string]**scenemodel.Texture{}
	for i := range v.NumField() {
		f, name := v.Field(i), path+v.Type().Field(i).Name
		if !v.Type().Field(i).IsExported() {
			continue
		}
		if t, ok := f.Addr().Interface().(**scenemodel.Texture); ok {
			out[name] = t
		} else if f.Kind() == reflect.Struct {
			for n, t := range textureSlots(f, name+".") {
				out[n] = t
			}
		}
	}
	return out
}

// Every map a material can have is in the file, or named by the export-attribute-dropped warning, and never both. Slots the engine adds fail here until sceneuvsets.AllTextures knows them.
func TestMapsAreWrittenOrNamed(t *testing.T) {
	material := func() scenemodel.Material {
		return scenemodel.Material{
			BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Metallic: 1, Roughness: 1, NormalScale: 1, OcclusionStrength: 1, Emissive: math3d.Vec3{X: 1, Y: 1, Z: 1},
			Clearcoat: 1, ClearcoatRoughness: 1, ClearcoatNormalScale: 1, Transmission: 1, IOR: 1.5, Sheen: render3d.SheenFeature{Color: [3]float32{1, 1, 1}, Roughness: 1},
			Specular: scenemodel.MaterialSpecular{Enabled: true, Factor: 1, Color: math3d.Vec3{X: 1, Y: 1, Z: 1}},
		}
	}
	// Each slot has an image of a colour of its own, by which a file's PNG says whose it is.
	var slots []string
	full := material()
	for name := range textureSlots(reflect.ValueOf(&full).Elem(), "") {
		slots = append(slots, name)
	}
	slices.Sort(slots)
	if len(slots) < 30 {
		t.Fatalf("a material has the maps %v", slots)
	}
	fill := func(m *scenemodel.Material, names ...string) map[string]string {
		called := map[string]string{}
		at := textureSlots(reflect.ValueOf(m).Elem(), "")
		for _, name := range names {
			// An .fbx holds green and blue of a metallic-roughness map as maps of their own, each a plain value when it is the same all over.
			img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
			c := uint8(1 + slices.Index(slots, name))
			img.Set(0, 0, color.NRGBA{R: c, G: c, B: c, A: 255})
			*at[name] = &scenemodel.Texture{Name: name, Image: img}
		}
		for _, tex := range sceneuvsets.AllTextures(m) {
			called[(*tex.Field).Name] = tex.Name
		}
		return called
	}
	for _, c := range []struct{ format, mode string }{{"fbx", ""}, {"dae", ""}, {"usda", ""}, {"usda", sceneexportmtlx.USDMaterialPreview}, {"usda", sceneexportmtlx.USDMaterialMaterialX}, {"usda", sceneexportmtlx.USDMaterialBoth}} {
		t.Run(c.format+c.mode, func(t *testing.T) {
			check := func(names ...string) {
				t.Helper()
				m := material()
				called := fill(&m, names...)
				b := usdCubeScene(m)
				opts := sceneexportsolid.SolidOptions{Name: "o", Sidecar: "o", MapPrefix: "o", USDMaterial: c.mode}
				var data []byte
				var files []sceneexportmesh.MeshFile
				var err error
				switch c.format {
				case "fbx":
					data, files, _, err = EncodeFBX(b, nil, opts)
				case "dae":
					data, files, _, err = sceneexportdae.EncodeDAE(b, nil, opts)
				default:
					data, files, _, err = EncodeUSDA(b, opts)
				}
				if err != nil {
					t.Fatal(err)
				}
				written := map[string]bool{}
				for _, f := range files {
					img, err := png.Decode(bytes.NewReader(f.Data))
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Contains(data, []byte(f.Name)) {
						t.Errorf("%s is beside a file that does not name it", f.Name)
					}
					written[slots[color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA).R-1]] = true
				}
				var named []string
				for _, d := range sceneexportmesh.MeshFormatDrops(b, c.format, c.mode) {
					list := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(d.What, "the "), "s"), " map")
					named = append(named, strings.Split(list, ", ")...)
				}
				for _, name := range names {
					if says := slices.Contains(named, called[name]); called[name] == "" || says == written[name] {
						t.Errorf("%s of %d maps, called %q: in the file %v, named as left out %v", name, len(names), called[name], written[name], says)
					}
				}
			}
			check(slots...)
			for _, name := range slots {
				check(name)
			}
		})
	}
}
