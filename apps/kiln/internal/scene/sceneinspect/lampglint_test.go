package sceneinspect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// TestLampGlint checks that lights inside lamps over a smooth puddle the camera looks into are reported once, and not when the puddle is out of their reach, rough, out of view or behind something, or the lights have no highlight.
func TestLampGlint(t *testing.T) {
	const scene = `version: 4
environment: {ambientIntensity: 0.3}
layers:
  - name: main
    objects:
      - {id: puddle, mesh: plane, scaleX: 4, scaleZ: 4, material: wet.material.yaml}
      - {id: lamp, mesh: sphere, "y": 1.5, scaleX: 0.4, scaleY: 0.4, scaleZ: 0.4, material: paper.material.yaml}
      - {id: glow, "y": 1.5, light: {kind: point, intensity: 3}}
      - {id: lamp2, mesh: sphere, x: 0.6, "y": 1.5, scaleX: 0.4, scaleY: 0.4, scaleZ: 0.4, material: paper.material.yaml}
      - {id: glow2, x: 0.6, "y": 1.5, light: {kind: point, intensity: 3}}
      - {id: fill, x: -0.6, "y": 1.5, light: {kind: point, intensity: 3}}
      - {id: cam, "y": 1.5, posZ: 3, rotX: -0.5, camera: {fov: 60, current: true}}
`
	const wet = "type: material\nversion: 1\nbaseColor: '#15171c'\nroughness: 0.1\n"
	for name, c := range map[string]struct {
		edit []string
		wet  string
		want bool
	}{
		"puddle":         {want: true},
		"reflections":    {want: true, edit: []string{"ambientIntensity: 0.3", "ambientIntensity: 0.3, ssr: {}"}},
		"masked":         {edit: []string{"scaleZ: 4,", "scaleZ: 4, layers: 2,", "intensity: 3}", "intensity: 3, lightMask: 1}"}},
		"no specular":    {edit: []string{"intensity: 3}", "intensity: 3, specular: 0}"}},
		"rough":          {wet: "type: material\nversion: 1\nroughness: 0.6\n"},
		"looks up":       {edit: []string{"rotX: -0.5", "rotX: 0.5"}},
		"short":          {edit: []string{"scaleX: 4, scaleZ: 4", "posZ: -1, scaleX: 1, scaleZ: 1"}},
		"behind a wall":  {edit: []string{"      - {id: cam,", "      - {id: wall, mesh: box, \"y\": 0.6, posZ: 2, scaleX: 4, scaleY: 1.3, scaleZ: 0.1}\n      - {id: cam,"}},
		"lid under it":   {edit: []string{"      - {id: cam,", "      - {id: lid, mesh: box, \"y\": 1.1, scaleX: 4, scaleY: 0.02, scaleZ: 1}\n      - {id: cam,"}},
		"glass under it": {want: true, edit: []string{"      - {id: cam,", "      - {id: lid, mesh: box, \"y\": 1.1, scaleX: 4, scaleY: 0.02, scaleZ: 1, material: glass.material.yaml}\n      - {id: cam,"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if c.wet == "" {
				c.wet = wet
			}
			for file, data := range map[string]string{
				"lamps.scene.yaml":    strings.NewReplacer(c.edit...).Replace(scene),
				"wet.material.yaml":   c.wet,
				"glass.material.yaml": "type: material\nversion: 1\nbaseColor: '#ffffff'\nopacity: 0.2\nroughness: 0.5\n",
				"paper.material.yaml": "type: material\nversion: 1\nroughness: 0.7\nemissive: '#d0401c'\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			s, lds, err := sceneclothedit1.Load(filepath.Join(dir, "lamps.scene.yaml"), scenecore2.LoadOptions{})
			if err != nil || diag.HasErrors(lds) {
				t.Fatalf("Load: %v %v", err, lds)
			}
			_, ds := Inspect(s, scenescatter.InspectOptions{Width: 64, Height: 36})
			var got []diag.Diagnostic
			for _, d := range ds {
				if d.Code == diag.CodeLampGlint {
					got = append(got, d)
				}
			}
			if !c.want {
				if len(got) != 0 {
					t.Errorf("reported: %v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Object != "glow" || !strings.Contains(got[0].Message, `2 lights (glow, glow2)`) || !strings.Contains(got[0].Fix, `"puddle" layers: 2`) || strings.Contains(got[0].Fix, "ssr: {}") == (name == "reflections") {
				t.Errorf("got %v", got)
			}
		})
	}
}
