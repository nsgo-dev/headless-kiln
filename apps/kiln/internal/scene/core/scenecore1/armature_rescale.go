package scenecore1

import (
	"encoding/json"
)

// RescaleRigOptions configures RescaleRig.
type RescaleRigOptions struct {
	// Scale is the uniform factor applied to every length in the file, such as 0.01 for a centimetre rig exported as metres.
	Scale float64
}

// RescaleRigReport summarizes RescaleRig.
type RescaleRigReport struct {
	Scale               float64  `json:"scale"`
	Nodes               int      `json:"nodes"`
	PositionAccessors   int      `json:"positionAccessors"`
	MorphTargets        int      `json:"morphTargets"`
	Skins               int      `json:"skins"`
	TranslationChannels int      `json:"translationChannels"`
	Cameras             int      `json:"cameras,omitempty"`
	Lights              int      `json:"lights,omitempty"`
	UnscaledExtensions  []string `json:"unscaledExtensions,omitempty"`
}

// rescaleLengthExtensions are extensions known to store lengths RescaleRig leaves alone, reported so the caller can fix them.
var RescaleLengthExtensions = []string{"KHR_physics_rigid_bodies", "KHR_implicit_shapes", "VRMC_springBone", "KHR_materials_volume", "VRMC_vrm"}

// scaleJSONNumber multiplies obj[key] by s when it is present.
func ScaleJSONNumber(obj map[string]json.RawMessage, key string, s float64) error {
	raw, ok := obj[key]
	if !ok {
		return nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	obj[key], _ = json.Marshal(v * s)
	return nil
}

// remarshal decodes a raw JSON object map into dst.
func Remarshal(src map[string]json.RawMessage, dst any) error {
	b, err := json.Marshal(src)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return err
	}
	return nil
}
