package authormeshglobe

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// MeshFlagNSGoReport is what meshflag -engine nsgo wrote: an NSGo Game scene drawing the flag from the .glb and simulating its cloth mesh as a cloth3d mesh cloth, the cloth's settings, and every part of the flag the cloth carries only approximately.
type MeshFlagNSGoReport struct {
	Scene string `json:"scene"`
	Model string `json:"model"`
	// Object is the cloth3d object and Mesh the drawing node it simulates, "<model object>/<cloth node>".
	Object string `json:"object"`
	Mesh   string `json:"mesh"`
	// Vertices and Triangles count the .glb cloth mesh the cloth simulates.
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
	// Pin is the edge the cloth is attached by, "left" (the hoist at the pole) or "top" (the rod it hangs from), and PinnedVertices how many vertices lie on it, which the cloth keeps in place through MaxDistanceAttribute.
	Pin                  string  `json:"pin"`
	PinnedVertices       int     `json:"pinnedVertices"`
	MaxDistanceAttribute string  `json:"maxDistanceAttribute"`
	MaxDistanceScale     float64 `json:"maxDistanceScale"`
	Mass                 float64 `json:"mass"`
	BendCompliance       float64 `json:"bendCompliance"`
	// Wind is the air velocity in m/s that Drag and Lift push the cloth with, and Turbulence the largest gust per axis added to it, at TurbulenceFrequency Hz from Seed.
	Wind                [3]float64     `json:"wind"`
	Drag                float64        `json:"drag"`
	Lift                float64        `json:"lift"`
	Turbulence          float64        `json:"turbulence"`
	TurbulenceFrequency float64        `json:"turbulenceFrequency"`
	Seed                int            `json:"seed"`
	Damping             float64        `json:"damping"`
	Notes               []MeshFlagNote `json:"notes"`
}

// MeshFlagNote is one part of the generated flag the cloth3d cloth carries only approximately.
type MeshFlagNote struct {
	Value    string `json:"value"`
	Handling string `json:"handling"`
	Detail   string `json:"detail"`
}

// MeshFlagModelObject is the id of the scene object drawing the .glb, MeshFlagClothObject that of the cloth3d object, MeshFlagPoleNode and MeshFlagClothNode the .glb nodes of the pole and the cloth, and MeshFlagMaxDistanceAttribute the cloth's vertex attribute that pins it.
const (
	MeshFlagModelObject          = "flag"
	MeshFlagClothObject          = "flag_cloth"
	MeshFlagPoleNode             = "flag_pole"
	MeshFlagClothNode            = "flag_cloth"
	MeshFlagMaxDistanceAttribute = "_MAX_DISTANCE"
)

// mflgClothSeed is the fixed gust seed, so every run of the same flag flutters the same way.
const mflgClothSeed = 1

// mflgClothDrag and mflgClothLift are the aerodynamic coefficients of every style's cloth: full pressure drag on a sheet facing the wind and a little lift across it.
const (
	mflgClothDrag = 1.0
	mflgClothLift = 0.3
)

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

// mflgClothMotion is the damping per second and gust frequency in Hz of a style's cloth: a light flag or pennant keeps fluttering quickly, a banner less so, and a heavy standard or tapestry sways slowly and settles fastest.
func mflgClothMotion(style string) (damping, frequency float64) {
	switch style {
	case "flagpole", "pennant":
		return 0.05, 1.5
	case "banner":
		return 0.1, 1
	case "stand":
		return 0.2, 1
	default:
		return 0.3, 0.5
	}
}

// mflgClothWind is the air velocity in m/s for a style at ripple amplitude wave: a flag flies out from its pole (+X) in a breeze of 3 m/s in calm air up to 12 m/s at -wave 1, with a quarter of that across its face (+Z) so it lifts out of its plane; a hanging cloth is blown through its face (+Z) at 10 m/s times wave, and hangs still at -wave 0.
func mflgClothWind(style string, wave float64) [3]float64 {
	if style == "flagpole" || style == "pennant" {
		x := 3 + 9*wave
		return [3]float64{mflgR6(x), 0, mflgR6(x / 4)}
	}
	return [3]float64{0, 0, mflgR6(10 * wave)}
}

func mflgR6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// MeshFlagNSGo returns an NSGo Game scene of the flag opts describes, drawing the model at modelRel (its path from the scene's directory) and simulating its cloth node as a cloth3d mesh cloth, pinned along its hoist or rod edge by the cloth's MeshFlagMaxDistanceAttribute, which the model must have been written with (MeshFlagOptions.ClothMaxDistance). The style and -wave give the mass, bending compliance, damping, and an air velocity with drag, lift and seeded turbulence.
func MeshFlagNSGo(opts MeshFlagOptions, modelRel, sceneName string) ([]byte, *MeshFlagNSGoReport, error) {
	cfg, err := mflgNormalizeOptions(opts)
	if err != nil {
		return nil, nil, err
	}
	_, cloth := mflgBuildParts(cfg)
	p := cloth.panel
	density, bend := mflgClothFabric(cfg.style)
	damping, frequency := mflgClothMotion(cfg.style)
	wind := mflgClothWind(cfg.style, cfg.waveAmp)
	speed := math.Sqrt(wind[0]*wind[0] + wind[1]*wind[1] + wind[2]*wind[2])
	pinned := 0
	for _, on := range cloth.pinned() {
		if on {
			pinned++
		}
	}
	rep := &MeshFlagNSGoReport{
		Scene:          sceneName,
		Model:          modelRel,
		Object:         MeshFlagClothObject,
		Mesh:           MeshFlagModelObject + "/" + MeshFlagClothNode,
		Vertices:       len(cloth.positions),
		Triangles:      len(cloth.indices) / 3,
		Pin:            p.pin,
		PinnedVertices: pinned,
		// A vertex cannot get further from its rest position than twice its way along the cloth to the pinned edge, so a max distance of twice the panel's half perimeter never holds back a free vertex.
		MaxDistanceAttribute: MeshFlagMaxDistanceAttribute,
		MaxDistanceScale:     mflgR6(2 * (p.width + p.height)),
		Mass:                 mflgR6(density * mflgClothArea(cloth)),
		BendCompliance:       bend,
		Wind:                 wind,
		Drag:                 mflgClothDrag,
		Lift:                 mflgClothLift,
		Turbulence:           mflgR6(speed / 2),
		TurbulenceFrequency:  frequency,
		Seed:                 mflgClothSeed,
		Damping:              damping,
		Notes:                []MeshFlagNote{},
	}
	if cfg.waveAmp > 0 || p.pin == "left" {
		rep.Notes = append(rep.Notes, MeshFlagNote{Value: "restPose", Handling: "approximated", Detail: "cloth3d takes the .glb cloth's -wave ripple and droop as the sheet's rest shape, so its bending holds those folds as the cloth's natural shape rather than a flat sheet's"})
	}

	objs := []sceneformat.ObjectDoc{
		{ID: MeshFlagModelObject, Model: modelRel},
		{
			ID: MeshFlagClothObject,
			Components: map[string]any{sceneformat.Cloth3DComponentName: map[string]any{
				"version":              sceneformat.PhysicsComponentVersion,
				"mesh":                 rep.Mesh,
				"maxDistanceAttribute": rep.MaxDistanceAttribute,
				"maxDistanceScale":     rep.MaxDistanceScale,
				"mass":                 rep.Mass,
				"bendCompliance":       rep.BendCompliance,
				"wind":                 []any{rep.Wind[0], rep.Wind[1], rep.Wind[2]},
				"drag":                 rep.Drag,
				"lift":                 rep.Lift,
				"turbulence":           rep.Turbulence,
				"turbulenceFrequency":  rep.TurbulenceFrequency,
				"seed":                 rep.Seed,
				"damping":              rep.Damping,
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

// mflgClothArea is the surface area in m^2 of cloth's triangles.
func mflgClothArea(cloth *mflgBuilder) float64 {
	area := 0.0
	for i := 0; i+2 < len(cloth.indices); i += 3 {
		a, b, c := cloth.positions[cloth.indices[i]], cloth.positions[cloth.indices[i+1]], cloth.positions[cloth.indices[i+2]]
		area += float64(b.Sub(a).Cross(c.Sub(a)).Len()) / 2
	}
	return area
}

// MeshFlagNSGoScenePath is the scene -engine nsgo writes beside the .glb at glbPath: <stem>.cloth.scene.yaml.
func MeshFlagNSGoScenePath(glbPath string) string {
	return strings.TrimSuffix(glbPath, filepath.Ext(glbPath)) + ".cloth.scene.yaml"
}

// WriteMeshFlagNSGo writes MeshFlagNSGo's scene beside the .glb at glbPath, naming the .glb by its file name. The .glb must have been written with MeshFlagOptions.ClothMaxDistance.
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
