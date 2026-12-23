package authormeshglobe

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// MeshFlagNSGoReport is what meshflag -engine nsgo wrote: an NSGo Game scene drawing the pole from the .glb and the cloth as a cloth3d sheet, the sheet's settings, and every part of the flag the sheet carries only approximately.
type MeshFlagNSGoReport struct {
	Scene          string         `json:"scene"`
	Model          string         `json:"model"`
	Object         string         `json:"object"`
	Width          float64        `json:"width"`
	Height         float64        `json:"height"`
	Cols           int            `json:"cols"`
	Rows           int            `json:"rows"`
	Pins           []string       `json:"pins"`
	Mass           float64        `json:"mass"`
	BendCompliance float64        `json:"bendCompliance"`
	Wind           [3]float64     `json:"wind"`
	Notes          []MeshFlagNote `json:"notes"`
}

// MeshFlagNote is one part of the generated flag the cloth3d sheet carries only approximately.
type MeshFlagNote struct {
	Value    string `json:"value"`
	Handling string `json:"handling"`
	Detail   string `json:"detail"`
}

// MeshFlagClothObject is the id of the cloth3d object, and MeshFlagPoleNode the .glb node the pole object draws.
const (
	MeshFlagClothObject = "flag_cloth"
	MeshFlagPoleNode    = "flag_pole"
)

// mflgGravity is the 9.81 m/s^2 the wind is scaled by, NSGo Game's cloth gravity (physics3d.NewSoftWorld).
const mflgGravity = 9.81

// mflgClothFabric is the areal density in kg/m^2 and the dihedral bending compliance of a style's cloth: light bunting for flags and pennants, heavier banner cloth, and stiff woven wool for tapestries.
func mflgClothFabric(style string) (density, bend float64) {
	switch style {
	case "flagpole", "pennant":
		return 0.2, 0.02
	case "tapestry":
		return 0.8, 0.004
	default:
		return 0.35, 0.01
	}
}

// mflgClothWind is the constant wind acceleration in m/s^2 for a style at ripple amplitude wave: a flag flies out from its pole (+X) at half gravity in calm air up to five and a half times gravity at -wave 1, with a quarter of that across its face (+Z) so it lifts out of its plane; a hanging cloth is pushed through its face (+Z) at twice gravity times wave, and hangs still at -wave 0.
func mflgClothWind(style string, wave float64) [3]float64 {
	if style == "flagpole" || style == "pennant" {
		x := mflgGravity * (0.5 + 5*wave)
		return [3]float64{mflgR6(x), 0, mflgR6(x / 4)}
	}
	return [3]float64{0, 0, mflgR6(2 * mflgGravity * wave)}
}

func mflgR6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// MeshFlagNSGo returns an NSGo Game scene of the flag opts describes, drawing the pole node of the model at modelRel (its path from the scene's directory) and simulating the cloth as a cloth3d sheet over the cloth's rest rectangle, pinned along its hoist or rod edge, with a mass, bending compliance and wind taken from the style and -wave.
func MeshFlagNSGo(opts MeshFlagOptions, modelRel, sceneName string) ([]byte, *MeshFlagNSGoReport, error) {
	cfg, err := mflgNormalizeOptions(opts)
	if err != nil {
		return nil, nil, err
	}
	_, cloth := mflgBuildParts(cfg)
	p := cloth.panel
	density, bend := mflgClothFabric(cfg.style)
	rep := &MeshFlagNSGoReport{
		Scene:          sceneName,
		Model:          modelRel,
		Object:         MeshFlagClothObject,
		Width:          mflgR6(p.width),
		Height:         mflgR6(p.height),
		Cols:           p.cols,
		Rows:           p.rows,
		Pins:           []string{p.pin},
		Mass:           mflgR6(density * p.width * p.height),
		BendCompliance: bend,
		Wind:           mflgClothWind(cfg.style, cfg.waveAmp),
		Notes:          []MeshFlagNote{},
	}
	note := func(value, format string, args ...any) {
		rep.Notes = append(rep.Notes, MeshFlagNote{Value: value, Handling: "approximated", Detail: fmt.Sprintf(format, args...)})
	}
	// cloth3d simulates only a rectangular grid (sceneformat/cloth3d.go:51 and scenemodel/cloth3d.go:190 buildClothRestMesh, NSGo Game v0.7.0), so a shaped cloth is simulated as the rectangle around it (https://github.com/nsgo-dev/nsgo-game/issues/4099).
	switch cfg.style {
	case "banner":
		note("shape", "cloth3d is a rectangular grid, so the banner's swallowtail fork is simulated as the full %s by %s m rectangle", mflgFnum(p.width), mflgFnum(p.height))
	case "stand":
		note("shape", "cloth3d is a rectangular grid, so the standard's chevron point is simulated as the full %s by %s m rectangle", mflgFnum(p.width), mflgFnum(p.height))
	case "pennant":
		note("shape", "cloth3d is a rectangular grid, so the pennant's triangle is simulated as the %s by %s m rectangle around it", mflgFnum(p.width), mflgFnum(p.height))
	}
	if cfg.waveAmp > 0 || p.pin == "left" {
		note("restPose", "cloth3d starts flat, so the -wave ripple and droop the .glb bakes in are left to the wind")
	}
	// The cloth3d schema has no damping field (sceneformat/cloth3d.go:53-74), and every sheet gets physics3d.NewSoftWorld's 0.02 per second (scenemodel/cloth3d.go:361, physics3d/xpbd.go:278; https://github.com/nsgo-dev/nsgo-game/issues/4229).
	note("damping", "cloth3d has no damping field: NSGo Game damps every sheet's velocity at 0.02 per second")
	// SoftWorld.Wind is one constant acceleration added to gravity for every particle (physics3d/xpbd.go:938), with no gusts or drag against the face (https://github.com/nsgo-dev/nsgo-game/issues/4229).
	note("wind", "cloth3d wind is a constant, uniform acceleration with no gusts or face drag, so the cloth swings out and settles instead of fluttering")

	pins := make([]any, len(rep.Pins))
	for i, pin := range rep.Pins {
		pins[i] = pin
	}
	objs := []sceneformat.ObjectDoc{
		{ID: MeshFlagPoleNode, Model: modelRel, ModelNode: MeshFlagPoleNode},
		// Turned a quarter about X, the grid's local XZ plane stands in the model's XY plane with row 0 (local -Z) on top and column 0 (local -X) at the hoist, facing +Z as the .glb's cloth does.
		{
			ID:   MeshFlagClothObject,
			X:    float32(mflgR6(p.center[0])),
			Y:    float32(mflgR6(p.center[1])),
			PosZ: float32(mflgR6(p.center[2])),
			RotX: float32(math.Pi / 2),
			Tint: cfg.clothHex,
			Components: map[string]any{sceneformat.Cloth3DComponentName: map[string]any{
				"version":        sceneformat.PhysicsComponentVersion,
				"width":          rep.Width,
				"height":         rep.Height,
				"cols":           rep.Cols,
				"rows":           rep.Rows,
				"mass":           rep.Mass,
				"bendCompliance": rep.BendCompliance,
				"pins":           pins,
				"wind":           []any{rep.Wind[0], rep.Wind[1], rep.Wind[2]},
			}},
		},
	}
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "meshflag " + cfg.style + " cloth", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objs}}}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("gen mesh flag: validate %s: %w", sceneName, err)
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("gen mesh flag: encode %s: %w", sceneName, err)
	}
	return data, rep, nil
}

func mflgFnum(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", v), "0"), ".")
}

// MeshFlagNSGoScenePath is the scene -engine nsgo writes beside the .glb at glbPath: <stem>.cloth.scene.yaml.
func MeshFlagNSGoScenePath(glbPath string) string {
	return strings.TrimSuffix(glbPath, filepath.Ext(glbPath)) + ".cloth.scene.yaml"
}

// WriteMeshFlagNSGo writes MeshFlagNSGo's scene beside the .glb at glbPath, naming the .glb by its file name.
func WriteMeshFlagNSGo(glbPath string, opts MeshFlagOptions) (*MeshFlagNSGoReport, error) {
	scenePath := MeshFlagNSGoScenePath(glbPath)
	data, rep, err := MeshFlagNSGo(opts, filepath.Base(glbPath), filepath.Base(scenePath))
	if err != nil {
		return nil, err
	}
	if err := mflgWriteFileAtomic(scenePath, data); err != nil {
		return nil, fmt.Errorf("gen mesh flag: write %s: %w", scenePath, err)
	}
	rep.Scene = scenePath
	return rep, nil
}
