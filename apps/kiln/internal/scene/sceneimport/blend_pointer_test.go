package sceneimport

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
)

// TestConvertBlendLightCameraAnimationMatchesBlender converts the light and camera animation fixture (testdata/gen/make_animptr_fixtures.py) and compares its KHR_animation_pointer channels with those of Blender 5.2's glTF export, in the units of Blender's still lights: a point light's intensity and colour, a spot's intensity and cones, a sun's intensity, and a camera's vertical field of view and clip planes, at every frame, with nothing reported.
func TestConvertBlendLightCameraAnimationMatchesBlender(t *testing.T) {
	data, err := os.ReadFile(blendTestdata + "deform/animptr_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertBlend(data, fstest.MapFS{}, ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("dropped %+v", d)
	}
	want, err := os.ReadFile(blendTestdata + "deform/animptr_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	got, wantCh := pointerTracks(t, glb), pointerTracks(t, want)
	if len(wantCh) != 9 {
		t.Fatalf("Blender's export has %d pointer channels, want 9", len(wantCh))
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

// pointerTracks returns the values of every light and camera pointer channel of glb by the name of the node holding the light or camera and the property, such as Spot.spot.outerConeAngle.
func pointerTracks(t *testing.T, glb []byte) map[string][]float32 {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	var js struct {
		Nodes []struct {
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
	re := regexp.MustCompile(`^(?:/extensions/KHR_lights_punctual)?/((?:lights|cameras)/\d+)/(?:perspective/)?(.+)$`)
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
