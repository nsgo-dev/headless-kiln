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

const blendShaderTestdata = "../../../formats/blendshader/testdata/"

// glbMaterialsAndLights returns a GLB's materials' extensions by material name and its punctual lights by name.
func glbMaterialsAndLights(t *testing.T, glb []byte) (map[string]map[string]json.RawMessage, map[string]glbLight) {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(glb[12:]))
	var doc struct {
		Materials []struct {
			Name       string
			Extensions map[string]json.RawMessage
		}
		Extensions struct {
			Lights struct {
				Lights []glbLight
			} `json:"KHR_lights_punctual"`
		}
	}
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	mats := map[string]map[string]json.RawMessage{}
	for _, m := range doc.Materials {
		mats[m.Name] = m.Extensions
	}
	lights := map[string]glbLight{}
	for _, l := range doc.Extensions.Lights.Lights {
		lights[l.Name] = l
	}
	return mats, lights
}

type glbLight struct {
	Name      string
	Color     [3]float64
	Intensity float64
}

func nearF(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

// TestConvertBlendWorldLightsAndLobes converts the worlds, lights and remaining shaders of blendshader's world fixture: the volume, sheen and translucency reach glTF's extensions, a light's node tree scales its colour and intensity, and the scene's world comes back baked for its HDR sidecar.
func TestConvertBlendWorldLightsAndLobes(t *testing.T) {
	data, err := os.ReadFile(blendShaderTestdata + "world_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{BakeSize: 16})
	if err != nil {
		t.Fatal(err)
	}
	mats, lights := glbMaterialsAndLights(t, glb)

	var vol struct {
		ThicknessFactor     float64
		AttenuationDistance float64
		AttenuationColor    [3]float64
	}
	if err := json.Unmarshal(mats["glass_absorption"]["KHR_materials_volume"], &vol); err != nil {
		t.Fatalf("glass_absorption volume: %v (%s)", err, mats["glass_absorption"]["KHR_materials_volume"])
	}
	// A 2 m cube absorbing (0.4, 1.4, 1.6) per metre.
	if !nearF(vol.ThicknessFactor, 2, 1e-4) || !nearF(vol.AttenuationDistance, 0.625, 1e-4) || !nearF(vol.AttenuationColor[2], math.Exp(-1), 1e-4) || !nearF(vol.AttenuationColor[0], math.Exp(-0.25), 1e-4) {
		t.Errorf("glass_absorption volume = %+v", vol)
	}
	if _, ok := mats["glass_absorption"]["KHR_materials_transmission"]; !ok {
		t.Error("glass_absorption has no transmission")
	}

	var sheen struct {
		SheenColorFactor     [3]float64
		SheenRoughnessFactor float64
	}
	if err := json.Unmarshal(mats["sheen_cloth"]["KHR_materials_sheen"], &sheen); err != nil {
		t.Fatalf("sheen_cloth sheen: %v", err)
	}
	if !nearF(sheen.SheenColorFactor[0], 0.45, 1e-4) || !nearF(sheen.SheenRoughnessFactor, 0.3, 1e-4) {
		t.Errorf("sheen_cloth sheen = %+v", sheen)
	}

	var dt struct {
		DiffuseTransmissionFactor      float64
		DiffuseTransmissionColorFactor [3]float64
	}
	if err := json.Unmarshal(mats["translucent"]["KHR_materials_diffuse_transmission"], &dt); err != nil {
		t.Fatalf("translucent diffuse transmission: %v", err)
	}
	if !nearF(dt.DiffuseTransmissionFactor, 0.4, 1e-4) || !nearF(dt.DiffuseTransmissionColorFactor[1], 0.8, 1e-4) {
		t.Errorf("translucent diffuse transmission = %+v", dt)
	}

	// The tree's emission (1, 0.5, 0.25) times 2.5 scales the light's colour (1, 0.9, 0.8) to (2.5, 1.125, 0.5): the colour keeps its hue and the intensity, 100 W over 4π sr at 683 lm/W, takes the 2.5.
	l, ok := lights["lamp_colored"]
	if !ok {
		t.Fatalf("no lamp_colored light in %v", lights)
	}
	if want := 100 / (4 * math.Pi) * 683 * 2.5; !nearF(l.Intensity, want, want*1e-4) {
		t.Errorf("lamp_colored intensity = %g, want %g", l.Intensity, want)
	}
	if !nearF(l.Color[0], 1, 0.01) || !nearF(l.Color[1], 0.45, 0.01) || !nearF(l.Color[2], 0.2, 0.01) {
		t.Errorf("lamp_colored colour = %v, want (1, 0.45, 0.2)", l.Color)
	}

	dropped := map[string]bool{}
	for _, d := range rep.Dropped {
		if strings.Contains(d.Detail, "LightFalloff") || strings.Contains(d.Detail, "TexIES") {
			dropped[d.Target] = true
		}
	}
	if !dropped["lamp_falloff"] || !dropped["lamp_ies"] {
		t.Errorf("light node reports %v, want lamp_falloff and lamp_ies", rep.Dropped)
	}

	// The HDRI world samples a 64x32 panorama, so it bakes at its width.
	w := rep.World
	if w == nil || w.Name != "hdri" || w.Width != 64 || w.Height != 32 || len(w.Pix) != 64*32*4 {
		t.Fatalf("world = %+v", w)
	}
	bright := float32(0)
	for i := 0; i < len(w.Pix); i += 4 {
		bright = max(bright, w.Pix[i])
	}
	if bright < 2 {
		t.Errorf("the world's brightest red is %g; the panorama's sun is brighter than 2", bright)
	}
}

// TestConvertBlendDisplaces checks that a material whose method moves vertices moves them in the GLB, and one that only bumps leaves them.
func TestConvertBlendDisplaces(t *testing.T) {
	data, err := os.ReadFile(blendShaderTestdata + "shader_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{BakeSize: 8})
	if err != nil {
		t.Fatal(err)
	}
	_, parts := loadGLBParts(t, glb)
	// extent is the smallest side of a plane's world bounds, 0 for a flat plane lying in a world axis plane.
	extent := func(name string) float32 {
		ps := parts[name]
		if len(ps) == 0 {
			t.Fatalf("no mesh %s", name)
		}
		d := ps[0].hi.Sub(ps[0].lo)
		return min(d.X, d.Y, d.Z)
	}
	// The flat plane's Generated Z is 0.5 everywhere, so its object-space vector displacement sin(6x, 5y, 4z) * 0.15 lifts it by 0.15 sin 2 along Blender's Z, glTF's Y, as it slides in its plane.
	if ps := parts["displace_both"]; len(ps) == 0 || math.Abs(float64(ps[0].lo.Y)-0.15*math.Sin(2)) > 1e-3 || math.Abs(float64(ps[0].hi.Y)-0.15*math.Sin(2)) > 1e-3 {
		t.Errorf("displace_both parts %+v, want them lifted to %g", ps, 0.15*math.Sin(2))
	}
	// Tilted 0.2 rad about X, the flat 2 m plane spans 2 sin 0.2 in Z.
	if e, want := extent("displace_bump"), 2*math.Sin(0.2); math.Abs(float64(e)-want) > 1e-3 {
		t.Errorf("displace_bump spans %g, want %g: a bump alone must not move it", e, want)
	}
}
