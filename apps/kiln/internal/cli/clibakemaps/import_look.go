package clibakemaps

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

// importLook is the lighting, backdrop and materials kiln import -look writes around a model. Toon shading has no energy-conserving specular to darken it and maps N·L straight to flat bands, so the physically based rig, bright enough for PBR, clips toon colours to white: the toon look lights at about a third of the intensity, without tone mapping, so the textures keep their painted colours.
type importLook struct {
	// environment is the scene's environment block.
	Environment string `json:"-" yaml:"-" xml:"-"`
	// lights are the scene's light objects.
	Lights string `json:"-" yaml:"-" xml:"-"`
	// floor is the ground plane's material file: a radial fade to transparent, so the plane has no edge for a camera orbiting the model to see, over a backdrop whose lower half its lit far field matches. The PBR floor's albedo is brighter than the sky's ground colour by what its lighting takes away, and a slightly darker centre pools under the model.
	Floor string `json:"-" yaml:"-" xml:"-"`
	// model is the material file laid over the model's own materials with materialOverlay, or "" to leave them as they are. The toon outline is an inverted hull, which also traces the folds of a face such as the nose and lips, so it is thin and a muted plum rather than black.
	Model string `json:"-" yaml:"-" xml:"-"`
}

const (
	LookPBR  = "pbr"
	LookToon = "toon"
	// LookBlend stages a .blend file's own scene: its world, colour management, cameras, lights, light probes and speakers.
	LookBlend = "blend"
)

var importLooks = map[string]importLook{
	LookPBR: {
		Environment: `environment:
  sky:
    kind: gradient
    horizon: "#a8b8c7"
    ground: "#a8b8c7"
  ambientIntensity: 0.3
`,
		Lights: `      - id: key_light
        "y": 6
        rotX: -0.65
        rotY: 0.6
        light:
          kind: directional
          color: "#fff4e6"
          intensity: 2.4
          shadows: true
      - id: fill_light
        "y": 4
        rotX: -0.35
        rotY: -0.85
        light:
          kind: directional
          color: "#c8dcff"
          intensity: 0.8
`,
		Floor: `type: material
version: 1
name: Floor
roughness: 0.9
procedural:
  kind: gradient
  direction: radial
  colors: ["#9fb3c8", "#b7cde2", "#b7cde200"]
alpha:
  mode: blend
`,
	},
	LookToon: {
		Environment: `environment:
  sky:
    kind: gradient
    zenith: "#b4c4d8"
    horizon: "#eef1f5"
    ground: "#eef1f5"
  ambientIntensity: 0.3
  tonemapping: none
`,
		Lights: `      - id: key_light
        "y": 6
        rotX: -0.65
        rotY: 0.6
        light:
          kind: directional
          color: "#fff6ec"
          intensity: 0.7
          shadows: true
      - id: fill_light
        "y": 4
        rotX: -0.35
        rotY: -0.85
        light:
          kind: directional
          color: "#d4e0ff"
          intensity: 0.15
`,
		Floor: `type: material
version: 1
name: Floor
shading: toon
toon:
  bands: 2
  smoothness: 0.1
  threshold: 0.05
  shadowColor: "#b8a6d0"
  shadowColorKeyOnly: true
procedural:
  kind: gradient
  direction: radial
  colors: ["#e6e9ee", "#e6e9ee", "#e6e9ee00"]
alpha:
  mode: blend
`,
		Model: `type: material
version: 1
name: Toon
shading: toon
toon:
  bands: 2
  smoothness: 0.06
  threshold: 0.05
  shadowColor: "#b8a6d0"
  shadowColorKeyOnly: true
  rim: 0.15
outline:
  color: "#4e4155"
  width: 1.5
`,
	},
}

// parseLook returns the look -look names.
func ParseLook(s string) (importLook, error) {
	l, ok := importLooks[strings.ToLower(strings.TrimSpace(s))]
	if !ok {
		return importLook{}, clicore.Usagef("-look must be %s, %s or, for a .blend file, %s, got %q", LookPBR, LookToon, LookBlend, s)
	}
	return l, nil
}

// StagedLook is the look of a .blend file staged with -look blend: the file brings its own environment and lights, and a floor asked for is the physically based one.
func StagedLook() importLook {
	return importLook{Floor: importLooks[LookPBR].Floor}
}

// materialRef is the object keys that lay the material file name over a model's own materials.
func (l importLook) MaterialRef(name string) string {
	if l.Model == "" {
		return ""
	}
	return fmt.Sprintf("        material: %q\n        materialOverlay: true\n", name)
}
