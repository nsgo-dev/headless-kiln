package climesh

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

type MaterialResult struct {
	AdaptiveError   float64 `json:"adaptiveError,omitempty"`
	GPUReadbacks    int     `json:"gpuReadbacks,omitempty"`
	GPULightSamples uint64  `json:"gpuLightSamples,omitempty"`
	SamplesTraced   uint64  `json:"samplesTraced,omitempty"`

	clicore.JSONResult
	Material string `json:"material"`
	Preset   string `json:"preset,omitempty"`
	Shape    string `json:"shape"`
	File     string `json:"file,omitempty"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	clicore.DeviceDoc
	GOARCH      string `json:"goarch"`
	PixelSHA256 string `json:"pixelSha256,omitempty"`
	MS          int64  `json:"ms"`
}

type MaterialExportResult struct {
	clicore.JSONResult
	*authornormal.MaterialExportReport
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func BuildMaterialStageYAML(shape, relMat string) string {
	matLine := ""
	if relMat != "" {
		matLine = fmt.Sprintf("\n        material: %q", relMat)
	}
	var objSpec string
	switch shape {
	case "box":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.5
        rotY: 0.55
        mesh: box%s`, matLine)
	case "torus":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.52
        rotX: 0.55
        rotY: 0.35%s
        csg:
          shape: torus
          radius: 0.36
          tubeRadius: 0.16
          segments: 48
          rings: 24`, matLine)
	case "cylinder":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.5%s
        csg:
          shape: cylinder
          radius: 0.44
          height: 1.0
          segments: 48`, matLine)
	case "capsule":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.55
        rotZ: 0.25
        scaleX: 0.65
        scaleY: 0.65
        scaleZ: 0.65
        mesh: capsule%s`, matLine)
	case "plane":
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.55
        rotX: 0.85
        scaleX: 1.15
        scaleZ: 1.15
        mesh: plane%s`, matLine)
	default: // sphere
		objSpec = fmt.Sprintf(`      - id: specimen
        "y": 0.5%s
        csg:
          shape: sphere
          radius: 0.5
          segments: 48
          rings: 32`, matLine)
	}
	return fmt.Sprintf(`version: 4
name: MaterialPreview
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.3
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.15
        posZ: 2.35
        rotX: -0.28
        camera:
          fov: 35
          current: true
      - id: plinth
        scaleX: 4
        scaleZ: 4
        mesh: plane
%s
`, objSpec)
}
