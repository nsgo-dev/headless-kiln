package blendtests

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendLightCameraAnimationMatchesBlender converts the light and camera animation fixture (testdata/gen/make_animptr_fixtures.py) and compares its KHR_animation_pointer channels with those of Blender 5.2's glTF export, in the units of Blender's still lights: a point light's intensity and colour, a spot's intensity and cones, a sun's intensity, and a camera's vertical field of view and clip planes, at every frame, with nothing reported but the materials' animation, which the tests below hold.
func TestConvertBlendLightCameraAnimationMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/animptr_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Target != "Mat" && d.Target != "Brick" {
			t.Errorf("dropped %+v", d)
		}
	}
	want, err := os.ReadFile(blendTestdata + "deform/animptr_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, wantCh := pointerTracks(t, glb), pointerTracks(t, want)
	for k := range wantCh {
		if strings.HasPrefix(k, "Mat.") {
			delete(wantCh, k)
		}
	}
	if len(wantCh) != 9 {
		t.Fatalf("Blender's export has %d light and camera pointer channels, want 9", len(wantCh))
	}
	// Blender 5.2's exporter animates a light's intensity in other units than it writes the still light in (watts × 683 for a point or spot light, which it writes still as watts / 4π × 683, and a sun's strength unconverted, which it writes still × 683) and writes a spot's blend as its inner cone angle. kiln keys the values it writes for the still light, so the animation starts where the still light is; these channels are held to Blender's still conversion of the values Blender keys.
	still := map[string]func(i int, w []float32) float32{
		"Lamp.intensity": func(i int, w []float32) float32 { return w[i] / (4 * math.Pi) },
		"Spot.intensity": func(i int, w []float32) float32 { return w[i] / (4 * math.Pi) },
		"Sun.intensity":  func(i int, w []float32) float32 { return w[i] * 683 },
		"Spot.spot.innerConeAngle": func(i int, w []float32) float32 {
			outer := wantCh["Spot.spot.outerConeAngle"][i]
			return outer - outer*w[i]
		},
	}
	comparePointers(t, got, wantCh, still)
}

// TestConvertBlendMaterialAnimationMatchesBlender converts the cube of the same fixture, whose material's Principled BSDF has its inputs keyed, and compares its material pointer channels with Blender's: base colour and alpha, metallic, roughness, and emission as colour times strength times alpha, at every frame, and its keyed IOR, with nothing reported.
func TestConvertBlendMaterialAnimationMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/animptr_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var drops []string
	for _, d := range rep.Dropped {
		if d.Target == "Mat" {
			drops = append(drops, d.Detail)
		}
	}
	if len(drops) != 0 {
		t.Errorf("reported %q", drops)
	}
	want, err := os.ReadFile(blendTestdata + "deform/animptr_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, wantCh := pointerTracks(t, glb), pointerTracks(t, want)
	emission := func(ch map[string][]float32) []float32 {
		f, k := ch["Mat.emissiveFactor"], ch["Mat.emissiveStrength"]
		if len(f) != 3*len(k) {
			t.Fatalf("emissiveFactor has %d values and emissiveStrength %d", len(f), len(k))
		}
		out := make([]float32, len(f))
		for i := range f {
			out[i] = f[i] * k[i/3]
		}
		return out
	}
	// kiln writes the emission Cycles renders, which the Principled BSDF's alpha scales as it scales the rest of the BSDF, as it writes a still material; Blender's exporter writes it unscaled.
	wantEmit := emission(wantCh)
	for i := range wantEmit {
		wantEmit[i] *= wantCh["Mat.baseColorFactor"][i/3*4+3]
	}
	wantMat := map[string][]float32{"Mat.emission": wantEmit}
	got["Mat.emission"] = emission(got)
	for _, p := range []string{"baseColorFactor", "metallicFactor", "roughnessFactor", "ior"} {
		if _, ok := wantCh["Mat."+p]; !ok {
			t.Errorf("Blender's export has no %s channel; have %v", p, keysOf(wantCh))
		}
		wantMat["Mat."+p] = wantCh["Mat."+p]
	}
	comparePointers(t, got, wantMat, nil)
	if !strings.Contains(string(glb), `"alphaMode":"BLEND"`) {
		t.Error("the material whose alpha is keyed does not blend")
	}
}

// TestConvertBlendNodePropertyAnimationMatchesCycles converts the planes of the same fixture whose materials animate properties of their nodes other than socket values, a colour ramp's stop, a curves node's point and the clamp switches of Math, Mix and Map Range nodes, and holds their pointer channels to what Cycles bakes of them at every frame (animptr_b52.json): their emission, or the Float Curve's roughness, within 1e-4. The Brick Texture's animated offset, which only its baked map carries, is reported and writes no channel.
func TestConvertBlendNodePropertyAnimationMatchesCycles(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/animptr_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(blendTestdata + "deform/animptr_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs map[string]struct {
		Kind   string
		Values [][]float32
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	drops := map[string][]string{}
	for _, d := range rep.Dropped {
		drops[d.Target] = append(drops[d.Target], d.Detail)
	}
	if b := drops["Brick"]; len(b) != 1 || !strings.Contains(b[0], `nodes["Brick Texture"].offset[0], which only its baked maps carry`) {
		t.Errorf("Brick reported %q, want its offset as carried by its baked maps alone", b)
	}
	got := pointerTracks(t, glb)
	for key := range got {
		if strings.HasPrefix(key, "Brick.") {
			t.Errorf("%s: a channel for the material whose animation only its maps carry", key)
		}
	}
	if len(refs) != 7 {
		t.Fatalf("%d references, want 7", len(refs))
	}
	worst := 0.0
	for name, ref := range refs {
		if d := drops[name]; len(d) > 0 {
			t.Errorf("%s reported %q", name, d)
		}
		var vals []float32
		width := 1
		if ref.Kind == "rough" {
			vals = got[name+".roughnessFactor"]
		} else {
			f, k := got[name+".emissiveFactor"], got[name+".emissiveStrength"]
			if len(f) != 3*len(k) {
				t.Errorf("%s: emissiveFactor has %d values and emissiveStrength %d", name, len(f), len(k))
				continue
			}
			for i := range f {
				vals = append(vals, f[i]*k[i/3])
			}
			width = 3
		}
		// A clip spans its action's keys; Cycles' later frames hold the last key's values.
		if len(vals) == 0 || len(vals)%width != 0 || len(vals)/width > len(ref.Values) {
			t.Errorf("%s: %d values; have %v", name, len(vals), keysOf(got))
			continue
		}
		for f := range len(vals) / width {
			for c := range width {
				g, w := vals[f*width+c], ref.Values[f][c]
				worst = math.Max(worst, math.Abs(float64(g-w)))
				if math.Abs(float64(g-w)) > 1e-4*max(1, math.Abs(float64(w))) {
					t.Errorf("%s at frame %d: %v, Cycles %v", name, f+1, vals[f*width:f*width+width], ref.Values[f])
					break
				}
			}
		}
	}
	t.Logf("largest difference from Cycles: %.2g", worst)
}

// comparePointers compares the channels got with want, each first passed through still[key] where it is set, at a relative tolerance of 1e-4.
func comparePointers(t *testing.T, got, wantCh map[string][]float32, still map[string]func(i int, w []float32) float32) {
	t.Helper()
	for key, w := range wantCh {
		if f := still[key]; f != nil {
			conv := make([]float32, len(w))
			for i := range w {
				conv[i] = f(i, w)
			}
			w = conv
		}
		g, ok := got[key]
		if !ok {
			t.Errorf("%s: no channel; have %v", key, keysOf(got))
			continue
		}
		if len(g) != len(w) {
			t.Errorf("%s: %d values, want %d", key, len(g), len(w))
			continue
		}
		for i := range w {
			if math.Abs(float64(g[i]-w[i])) > 1e-4*max(1, math.Abs(float64(w[i]))) {
				t.Errorf("%s: value %d is %g, want %g", key, i, g[i], w[i])
				break
			}
		}
	}
}

// pointerTracks returns the values of every light, camera and material pointer channel of glb by the name of the node holding the light or camera, or of the material, and the property, such as Spot.spot.outerConeAngle or Mat.baseColorFactor.
func pointerTracks(t *testing.T, glb []byte) map[string][]float32 {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	var js struct {
		Materials []struct{ Name string }
		Nodes     []struct {
			Name       string
			Camera     *int
			Extensions struct {
				Lights *struct{ Light int } `json:"KHR_lights_punctual"`
			}
		}
	}
	n := binary.LittleEndian.Uint32(glb[12:16])
	if err := json.Unmarshal(glb[20:20+n], &js); err != nil {
		t.Fatal(err)
	}
	owner := map[string]string{}
	for _, nd := range js.Nodes {
		if nd.Camera != nil {
			owner["cameras/"+strconv.Itoa(*nd.Camera)] = nd.Name
		}
		if nd.Extensions.Lights != nil {
			owner["lights/"+strconv.Itoa(nd.Extensions.Lights.Light)] = nd.Name
		}
	}
	for i, m := range js.Materials {
		owner["materials/"+strconv.Itoa(i)] = m.Name
	}
	re := regexp.MustCompile(`^(?:/extensions/KHR_lights_punctual)?/((?:lights|cameras|materials)/\d+)/(?:perspective/|pbrMetallicRoughness/|extensions/KHR_materials_\w+/)?(.+)$`)
	out := map[string][]float32{}
	for _, a := range doc.Animations {
		for _, p := range a.Pointers {
			m := re.FindStringSubmatch(p.Pointer)
			if m == nil {
				t.Errorf("pointer %s", p.Pointer)
				continue
			}
			out[owner[m[1]]+"."+strings.ReplaceAll(m[2], "/", ".")] = p.Values
		}
	}
	return out
}

func keysOf(m map[string][]float32) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestConvertBlendMaterialExtensionAnimationMatchesBlender converts a cube whose material's Principled BSDF has its transmission, coat weight and roughness, sheen weight, tint and roughness, specular IOR level and tint, anisotropy and its rotation, and thin film thickness and IOR keyed (testdata/gen/make_matext_fixtures.py), and compares its KHR_materials_transmission, KHR_materials_clearcoat, KHR_materials_sheen, KHR_materials_specular, KHR_materials_anisotropy and KHR_materials_iridescence pointer channels with those of Blender 5.2's glTF export at every frame, and the still extensions with Blender's, with nothing reported. kiln writes the sheen Cycles renders, its tint times its weight, as it writes a still material, where Blender's exporter writes the tint alone, so Blender's sheen colour is scaled by the weight, keyed from 0.3 at frame 1 to 1 at frame 12. Blender's exporter keys the anisotropy rotation in Blender's turns where it writes the still one in radians, as glTF has it, and kiln keys radians, so Blender's channel is scaled by 2π.
func TestConvertBlendMaterialExtensionAnimationMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/actions/matext_b52.blend")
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
	want, err := os.ReadFile(blendTestdata + "deform/actions/matext_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, wantCh := pointerTracks(t, glb), pointerTracks(t, want)
	props := []string{"transmissionFactor", "clearcoatFactor", "clearcoatRoughnessFactor", "sheenColorFactor", "sheenRoughnessFactor", "specularFactor", "specularColorFactor", "anisotropyStrength", "anisotropyRotation", "iridescenceIor", "iridescenceThicknessMaximum"}
	wantExt := map[string][]float32{}
	for _, p := range props {
		w, ok := wantCh["Ext."+p]
		if !ok || len(w) == 0 {
			t.Fatalf("Blender's export has no %s channel; have %v", p, keysOf(wantCh))
		}
		wantExt["Ext."+p] = w
	}
	sheen := wantExt["Ext.sheenColorFactor"]
	if len(sheen) != 3*12 {
		t.Fatalf("Blender's sheen colour has %d values, want 12 keys", len(sheen))
	}
	for i := range sheen {
		sheen[i] *= 0.3 + 0.7*float32(i/3)/11
	}
	for i := range wantExt["Ext.anisotropyRotation"] {
		wantExt["Ext.anisotropyRotation"][i] *= 2 * math.Pi
	}
	comparePointers(t, got, wantExt, nil)
	still := func(glb []byte) map[string]map[string]any {
		var js struct {
			Materials []struct {
				Extensions map[string]map[string]any
			}
		}
		n := binary.LittleEndian.Uint32(glb[12:16])
		if err := json.Unmarshal(glb[20:20+n], &js); err != nil || len(js.Materials) != 1 {
			t.Fatalf("materials: %v", err)
		}
		return js.Materials[0].Extensions
	}
	gotExt, blenderExt := still(glb), still(want)
	for _, ext := range []string{"KHR_materials_transmission", "KHR_materials_clearcoat", "KHR_materials_specular", "KHR_materials_anisotropy", "KHR_materials_iridescence"} {
		if gotExt[ext] == nil {
			t.Errorf("the GLB's material has no %s", ext)
			continue
		}
		for k, w := range blenderExt[ext] {
			g, _ := json.Marshal(gotExt[ext][k])
			wb, _ := json.Marshal(w)
			var gv, wv []float64
			if json.Unmarshal(g, &gv) != nil {
				var f float64
				_ = json.Unmarshal(g, &f)
				gv = []float64{f}
			}
			if json.Unmarshal(wb, &wv) != nil {
				var f float64
				_ = json.Unmarshal(wb, &f)
				wv = []float64{f}
			}
			if len(gv) != len(wv) || gotExt[ext][k] == nil {
				t.Errorf("%s.%s is %s, Blender %s", ext, k, g, wb)
				continue
			}
			for i := range wv {
				if math.Abs(gv[i]-wv[i]) > 1e-4*max(1, math.Abs(wv[i])) {
					t.Errorf("%s.%s is %s, Blender %s", ext, k, g, wb)
					break
				}
			}
		}
	}
}
