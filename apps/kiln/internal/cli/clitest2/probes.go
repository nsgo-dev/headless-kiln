package clitest2

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

func WriteProbesFixture(t *testing.T, dir string) string {
	t.Helper()
	matDir := filepath.Join(dir, "materials")
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"materials/red.material.yaml":    "version: 1\ntype: material\nbaseColor: '#ff2020'\nemissive: '#ff1818'\nroughness: 0.9\n",
		"materials/blue.material.yaml":   "version: 1\ntype: material\nbaseColor: '#2040ff'\nemissive: '#1830ff'\nroughness: 0.9\n",
		"materials/chrome.material.yaml": "version: 1\ntype: material\nbaseColor: '#ffffff'\nmetallic: 0.85\nroughness: 0.15\n",
		"probes.scene.yaml": `version: 4
name: Probes
environment:
  sky: {kind: color, color: '#08080c'}
  ambientColor: '#000000'
  ambientIntensity: 0
  tonemapping: aces
  exposure: 1
layers:
  - name: world
    objects:
      - id: cam
        "y": 1
        posZ: 2.5
        camera:
          fov: 50
          current: true
      - id: red_wall
        x: 3
        "y": 1
        scaleX: 0.4
        scaleY: 4
        scaleZ: 6
        mesh: box
        material: materials/red.material.yaml
      - id: blue_wall
        x: -3
        "y": 1
        scaleX: 0.4
        scaleY: 4
        scaleZ: 6
        mesh: box
        material: materials/blue.material.yaml
      - id: chrome_orb
        "y": 1
        mesh: sphere
        material: materials/chrome.material.yaml
      - id: refl_probe
        "y": 1
        reflectionProbe:
          size: [8, 4, 8]
          blendDistance: 0.5
          intensity: 1.2
          boxProjection: true
          resolution: 32
      - id: light_grid
        "y": 1
        lightProbeGrid:
          size: [5, 2, 4]
          counts: [2, 1, 2]
`,
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "probes.scene.yaml")
}

func RunWithProbeOpts(t *testing.T, pOpts *scenelighting.ProbeBakeOptions, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := cliassetgraph.InternalRun(args, &cliassemble2.App{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, ProbeBakeOpts: pOpts})
	return code, out.String(), errOut.String()
}
