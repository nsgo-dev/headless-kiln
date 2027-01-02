package sceneautorig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// PartNamesKey is the key of a .glb's asset.extras under which kiln sculpt and kiln cad keep the names of the model's connected solids, for kiln rig to tell a belt from a bag by.
const PartNamesKey = "kilnParts"

// SetPartNames records names in the asset.extras of glb, keeping any other extras; nil names leave glb as it is.
func SetPartNames(glb []byte, names *autorig.PartNames) ([]byte, error) {
	if names == nil {
		return glb, nil
	}
	doc, bin, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil, err
	}
	asset, extras := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	if err := json.Unmarshal(doc["asset"], &asset); err != nil {
		return nil, fmt.Errorf("decode glTF asset: %w", err)
	}
	if raw, ok := asset["extras"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if json.Unmarshal(raw, &extras) != nil {
			return nil, errors.New("the model's asset.extras is not an object")
		}
	}
	if extras[PartNamesKey], err = json.Marshal(names); err != nil {
		return nil, err
	}
	if asset["extras"], err = json.Marshal(extras); err != nil {
		return nil, err
	}
	if doc["asset"], err = json.Marshal(asset); err != nil {
		return nil, err
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(js, bin), nil
}

// ReadPartNames returns the names SetPartNames recorded in glb, nil for a file without any: names only help kiln rig, so one it cannot read has none.
func ReadPartNames(glb []byte) *autorig.PartNames {
	doc, _, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil
	}
	var asset struct {
		Extras map[string]json.RawMessage `json:"extras"`
	}
	var names autorig.PartNames
	if json.Unmarshal(doc["asset"], &asset) != nil || json.Unmarshal(asset.Extras[PartNamesKey], &names) != nil {
		return nil
	}
	return &names
}
