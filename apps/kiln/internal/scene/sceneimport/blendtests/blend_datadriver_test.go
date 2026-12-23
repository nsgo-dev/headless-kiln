package blendtests

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendDataDriversMatchBlender converts the data driver fixture (testdata/gen/make_datadrivers_fixtures.py), saved with other values than its drivers give, and compares its lights, camera and material with Blender's glTF export, which evaluates the drivers: a point light's colour times intensity, a spot's cone, a camera's field of view and clip range and a material's base colour, metallic, roughness and emission, with nothing reported.
func TestConvertBlendDataDriversMatchBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/datadrivers_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	want, err := os.ReadFile(blendTestdata + "deform/datadrivers_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, wantV := glbValues(t, glb), glbValues(t, want)
	for key, w := range wantV {
		g, ok := got[key]
		if !ok {
			t.Errorf("%s: missing", key)
			continue
		}
		tol := 1e-4
		if strings.Contains(key, ".color") {
			// The scene file holds a light's colour in 8 bits a channel.
			tol = 1e-2
		}
		if math.Abs(g-w) > tol*max(1, math.Abs(w)) {
			t.Errorf("%s is %g, want %g", key, g, w)
		}
	}
}

// glbValues returns the light, camera and material values of glb the driver test compares, by name and property.
func glbValues(t *testing.T, glb []byte) map[string]float64 {
	t.Helper()
	var js struct {
		Materials []struct {
			Name           string
			EmissiveFactor []float64
			Extensions     struct {
				Strength *struct{ EmissiveStrength float64 } `json:"KHR_materials_emissive_strength"`
			}
			PBR struct {
				BaseColorFactor []float64
				MetallicFactor  *float64
				RoughnessFactor *float64
			} `json:"pbrMetallicRoughness"`
		}
		Cameras []struct {
			Name        string
			Perspective struct{ Yfov, Znear, Zfar float64 }
		}
		Extensions struct {
			Lights struct {
				Lights []struct {
					Name      string
					Color     []float64
					Intensity float64
					Spot      *struct{ InnerConeAngle, OuterConeAngle float64 }
				}
			} `json:"KHR_lights_punctual"`
		}
	}
	n := binary.LittleEndian.Uint32(glb[12:16])
	if err := json.Unmarshal(glb[20:20+n], &js); err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, l := range js.Extensions.Lights.Lights {
		// KHR_lights_punctual's colour stays within [0, 1], so kiln moves a brighter colour's scale into the intensity where Blender's exporter writes it as it is; their product is the light.
		for i, c := range l.Color {
			out[l.Name+".color"+string(rune('0'+i))] = c * l.Intensity
		}
		if l.Spot != nil {
			out[l.Name+".inner"], out[l.Name+".outer"] = l.Spot.InnerConeAngle, l.Spot.OuterConeAngle
		}
	}
	for _, c := range js.Cameras {
		out[c.Name+".yfov"], out[c.Name+".znear"], out[c.Name+".zfar"] = c.Perspective.Yfov, c.Perspective.Znear, c.Perspective.Zfar
	}
	for _, m := range js.Materials {
		for i, c := range m.PBR.BaseColorFactor {
			out[m.Name+".base"+string(rune('0'+i))] = c
		}
		out[m.Name+".metallic"], out[m.Name+".roughness"] = 1, 1
		if m.PBR.MetallicFactor != nil {
			out[m.Name+".metallic"] = *m.PBR.MetallicFactor
		}
		if m.PBR.RoughnessFactor != nil {
			out[m.Name+".roughness"] = *m.PBR.RoughnessFactor
		}
		k := 1.0
		if m.Extensions.Strength != nil {
			k = m.Extensions.Strength.EmissiveStrength
		}
		for i, c := range m.EmissiveFactor {
			out[m.Name+".emission"+string(rune('0'+i))] = c * k
		}
	}
	return out
}
