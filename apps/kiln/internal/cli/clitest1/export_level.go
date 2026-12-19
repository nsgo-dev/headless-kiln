package clitest1

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
)

// levelSceneYAML repeats a crate model eleven times, two of them in a turned and scaled group, tints one, gives a twelfth another material, and adds spheres, an arrayed box, lights and colliders.
const LevelSceneYAML = `version: 4
name: yard
layers:
  - name: main
    objects:
      - id: crate_a
        model: models/crate.glb
        x: 1
        posZ: 2
        components:
          body3d: {version: 1, kind: static}
          collider3d: {version: 1, shape: box, width: 1, height: 1.5, depth: 1, offsetY: 0.75}
      - id: crate_b
        model: models/crate.glb
        x: -2.5
        rotY: 0.7
        scaleX: 1.5
      - id: crate_c
        model: models/crate.glb
        x: 3
        posZ: -1
        rotX: 0.2
        rotZ: -0.4
      - id: crate_d
        model: models/crate.glb
        posZ: 4.25
      - id: crate_e
        model: models/crate.glb
        x: -4
        posZ: -3
        rotY: 3.1
      - id: crate_f
        model: models/crate.glb
        x: 5
        y: 0.5
      - id: crate_g
        model: models/crate.glb
        x: -1
        posZ: -5
        scaleY: 0.5
      - id: crate_h
        model: models/crate.glb
        x: 2
        posZ: 6
        rotY: -1.2
        tint: "#ff3030"
      - id: crate_red
        model: models/crate.glb
        material: materials/red.material.yaml
        x: 6
        posZ: 6
      - id: shelf
        x: -6
        y: 1
        rotY: 0.5
        scaleX: 2
        scaleY: 2
        scaleZ: 2
        children:
          - id: crate_i
            model: models/crate.glb
            x: 0.5
            rotZ: 0.3
            scaleZ: 0.75
          - id: crate_j
            model: models/crate.glb
            x: -0.5
            posZ: 0.25
          - id: ball_b
            mesh: sphere
            y: 1
            scaleX: 0.4
            scaleY: 0.4
            scaleZ: 0.4
      - id: crate_k
        model: models/crate.glb
        x: 7
        posZ: -7
      - id: ball_a
        mesh: sphere
        x: 0.5
        y: 2
        posZ: -2
        scaleX: 0.5
        scaleY: 0.5
        scaleZ: 0.5
        components:
          body3d: {version: 1, kind: dynamic, mass: 3}
          collider3d: {version: 1, shape: sphere, radius: 0.5}
      - id: fence
        mesh: box
        x: -3
        posZ: 8
        scaleX: 2
        scaleY: 0.2
        scaleZ: 0.2
        array:
          count: 3
          offset: [2.5, 0, 0]
      - id: sun
        rotX: -0.9
        rotY: 0.4
        light: {kind: directional, color: "#fff4e0", intensity: 2, shadows: true}
      - id: lamp
        x: 1
        y: 3
        light: {kind: point, color: "#ffcc88", intensity: 4, range: 9}
      - id: spot
        x: -2
        y: 4
        posZ: 1
        rotX: -1.2
        light: {kind: spot, intensity: 5, range: 12, innerCone: 15, outerCone: 30}
      - id: panel
        x: 0
        y: 5
        rotX: -1.5708
        light: {kind: area, intensity: 3, range: 6, size: [2, 1]}
`

func M16TRS(t [3]float64, q [4]float64, s [3]float64) [16]float64 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	x, y, z, w = x/n, y/n, z/n, w/n
	return [16]float64{
		(1 - 2*(y*y+z*z)) * s[0], 2 * (x*y + w*z) * s[0], 2 * (x*z - w*y) * s[0], 0,
		2 * (x*y - w*z) * s[1], (1 - 2*(x*x+z*z)) * s[1], 2 * (y*z + w*x) * s[1], 0,
		2 * (x*z + w*y) * s[2], 2 * (y*z - w*x) * s[2], (1 - 2*(x*x+y*y)) * s[2], 0,
		t[0], t[1], t[2], 1,
	}
}

func M16Mul(a, b [16]float64) [16]float64 {
	var out [16]float64
	for c := range 4 {
		for r := range 4 {
			for k := range 4 {
				out[c*4+r] += a[k*4+r] * b[c*4+k]
			}
		}
	}
	return out
}

func M16Identity() [16]float64 { return [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1} }

func EngineNotes(rep clibakemaps.ExportLevelResult, engine string) []string {
	for _, e := range rep.Engines {
		if e.Engine == engine {
			return e.Notes
		}
	}
	return nil
}

func ReadJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func DirFiles(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = data
	}
	return out
}
