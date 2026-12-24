package interact

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// SmartObjectID is the ID of the prop object in the NSGo Game prefab scene Write writes for the nsgo engine.
const SmartObjectID = "prop"

// slotTags are the gameplay tags of each kind's slot, so a query for "interact.ladder" finds both ladder ends and "interact" every slot.
var slotTags = map[string]string{
	KindSit:          "interact.sit",
	KindLean:         "interact.lean",
	KindGrab:         "interact.grab",
	KindLadderBottom: "interact.ladder.bottom",
	KindLadderTop:    "interact.ladder.top",
}

// groundFrame maps a glTF point (right-handed, Y up) into NSGo Game's AI ground frame: x and y on the ground and z the height above it.
//
// kiln writes smart_object slots and cover_point objects for NSGo Game's 2D readers, in the plane of the objects' x and y with a 3D height apart (offsetZ, posZ), as cover3d stores a 3D level's X and Z as the ground and its Y as elevation; so glTF X stays X, glTF Z becomes y and glTF Y the height. NSGo Game reads Y-up 3D scenes now (sceneformat.ExtractSmartObjects3D, pkg/sceneformat/smart_object.go:267, and ExtractCoverPoints3D, pkg/sceneformat/cover.go:211); moving to them is pending because it changes the axes of every file kiln writes and the game code that loads them (https://github.com/nsgo-dev/nsgo-game/issues/4216).
func groundFrame(v vec) [3]float64 { return [3]float64{round4(v[0]), round4(v[2]), round4(v[1])} }

// groundFacing is the ground-frame angle in radians (0 = +x, pi/2 = +y) of the horizontal direction fwd in glTF axes.
func groundFacing(fwd vec) float64 { return round4(math.Atan2(fwd[2], fwd[0]) + 0) }

// SmartSlot is the smart_object slot of a: at its root in the ground frame, facing the way the character faces, its behavior the anchor kind and its params the clip, the contact point the character touches in the ground frame and the measures a game positions the character with.
func SmartSlot(a Anchor) sceneformat.SmartSlotDoc {
	p := groundFrame(a.Position)
	c := groundFrame(a.Contact)
	params := map[string]any{"contact": []float64{c[0], c[1], c[2]}, "height": round4(a.Height)}
	if a.Clip != "" {
		params["clip"] = a.Clip
	}
	switch a.Kind {
	case KindSit:
		// The seat's height above the character's root, which a sit clip lowers the hips to.
		params["seatHeight"] = round4(c[2] - p[2])
	case KindLean:
		params["contactHeight"] = round4(c[2] - p[2])
	case KindGrab, KindLadderBottom, KindLadderTop:
		// The point a hand IK target reaches for: the handle or the rung.
		params["handIK"] = []float64{c[0], c[1], c[2]}
	}
	return sceneformat.SmartSlotDoc{
		ID:       a.Name,
		Offset:   [2]float64{p[0], p[1]},
		OffsetZ:  p[2],
		Facing:   groundFacing(a.Forward),
		Tags:     []string{slotTags[a.Kind]},
		Behavior: a.Kind,
		Params:   params,
	}
}

// SmartObjectScene is an NSGo Game prefab scene of the prop model, a slash-separated path, as one object at the origin whose smart_object component has a slot per anchor, as an Unreal Smart Object advertises its slots.
func SmartObjectScene(name, model string, anchors []Anchor) *sceneformat.SceneDoc {
	slots := make([]sceneformat.SmartSlotDoc, len(anchors))
	for i, a := range anchors {
		slots[i] = SmartSlot(a)
	}
	obj := sceneformat.ObjectDoc{ID: SmartObjectID, Model: model, Components: map[string]any{
		sceneformat.SmartObjectComponentName: map[string]any{
			"version": sceneformat.SmartObjectComponentVersion,
			"enabled": true,
			"tags":    []string{"interact"},
			"slots":   slots,
		},
	}}
	return &sceneformat.SceneDoc{Version: 4, Name: name, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{obj}}}}
}

// encodeSmartObjectScene encodes doc after checking it as NSGo Game does, components included.
func encodeSmartObjectScene(doc *sceneformat.SceneDoc) ([]byte, error) {
	if err := sceneformat.Validate(doc); err != nil {
		return nil, err
	}
	if err := sceneformat.ValidateComponents(doc, sceneformat.SmartObjectComponentRegistry()); err != nil {
		return nil, err
	}
	return sceneformat.Encode(doc)
}
