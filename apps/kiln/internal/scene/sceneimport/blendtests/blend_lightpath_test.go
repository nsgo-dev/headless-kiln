package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendLightPathMatchesCycles converts the Light Path fixture (testdata/gen/make_lightpath_fixtures.py) and holds the emission of its Light Path material, built from Is Camera Ray, Ray Length, Is Shadow Ray and Ray Depth, to what Cycles bakes for it, and checks that the Light Path node is reported as read for the camera ray, that the Camera Data, Raycast and Script nodes are reported by name, and that the Vertex Weight Edit modifier whose mask texture uses texture nodes is left out with a report.
func TestConvertBlendLightPathMatchesCycles(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "lightpath_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Emission [3]float32 `json:"light_path_emission"`
	}
	js, err := os.ReadFile(dir + "lightpath_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(js, &want); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := loadGLBParts(t, glb)
	i := slices.IndexFunc(doc.Materials, func(m gltf.Material) bool { return m.Name == "light_path" })
	if i < 0 {
		t.Fatal("no material light_path")
	}
	m := doc.Materials[i]
	s, err := m.EmissiveStrength()
	if err != nil {
		t.Fatal(err)
	}
	got := [3]float32{m.EmissiveFactor.X * s, m.EmissiveFactor.Y * s, m.EmissiveFactor.Z * s}
	for c := range got {
		if math.Abs(float64(got[c]-want.Emission[c])) > 1e-4 {
			t.Errorf("light_path emission %v, Cycles bakes %v", got, want.Emission)
			break
		}
	}
	var dropped []string
	for _, d := range rep.Dropped {
		dropped = append(dropped, d.Kind+" "+d.Target+": "+d.Detail)
	}
	for _, w := range []string{"Light Path node Light Path is read as the camera ray", "Camera Data node probe CameraData is not evaluated", "Raycast node probe Raycast is not evaluated", "Script node probe Script is not evaluated", "the texture noded uses texture nodes"} {
		if !slices.ContainsFunc(dropped, func(d string) bool { return strings.Contains(d, w) }) {
			t.Errorf("no report of %q in %v", w, dropped)
		}
	}
}
