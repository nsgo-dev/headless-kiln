package scenecore3

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NodeLookup is what LookupNode found for an id a cutscene names.
type NodeLookup struct {
	// Node is the built node the id names, nil when it names none.
	Node *scene3d.Node
	// Model is the id of the model object the id's prefix names when the id is a node-path id ("<object>/<glTF node name>" or "<object>/#<index>"); "" for a scene object id and for an id that names no model object.
	Model string
	// Index is the glTF node index the id names in Model's document, -1 when Model is "" or the id names no node of it.
	Index int
	// Problem says why a node-path id names no node, "" when it does or when Model is "".
	Problem string
	// Fix says what to name instead when Problem is set. When Model is "" and the part of id before a '/' is a likely misspelling of a model object's id, it names the node path id most likely meant, or that model's joints.
	Fix string
}

// modelHasJoints reports whether any skin of m's document names a joint.
func ModelHasJoints(m *scenemodel.Model) bool {
	for _, sk := range m.Doc.Skins {
		if len(sk.Joints) > 0 {
			return true
		}
	}
	return false
}

// ModelNodeID returns the id a cutscene names glTF node ni of model m of object obj by: scenemodel.Model.NodeID ("<obj>/<name>" when the trimmed name reads back as ni, "<obj>/#<ni>" otherwise), or "<obj>/#<ni>" for a node the build did not create, such as a skin joint outside a node selection.
func ModelNodeID(m *scenemodel.Model, obj string, ni int) string {
	if id := m.NodeID(obj, ni); id != "" {
		return id
	}
	return fmt.Sprintf("%s/#%d", obj, ni)
}

// SkinWeightLog counts the problems of a skin's vertex weights, taken from the glTF file for a glTF skin (scenemodel normalises them when it builds the skin) and from the built weights for an envelope skin. Invalid counts each bad vertex once.
type SkinWeightLog struct {
	Invalid         int `json:"invalid"`
	Negative        int `json:"negative"`
	NonFinite       int `json:"nonFinite"`
	NotNormalized   int `json:"notNormalized"`
	JointOutOfRange int `json:"jointOutOfRange"`
	// Unweighted counts the vertices whose every weight is zero, which are not counted as invalid.
	Unweighted int `json:"unweighted,omitempty"`
	// LengthMismatch counts the skinned primitives or parts whose JOINTS_0 or WEIGHTS_0 does not give every vertex an entry; NSGo Game draws such a glTF primitive rigid.
	LengthMismatch int `json:"lengthMismatch"`
	// Dropped counts the vertices of a glTF skin with more than four influences across their JOINTS_n/WEIGHTS_n sets, of which NSGo Game keeps the four largest and renormalises them (render3d.GLTFSkinInfluences). MaxDroppedShare is the largest share of one vertex's weight dropped that way.
	Dropped         int     `json:"dropped"`
	MaxDroppedShare float64 `json:"maxDroppedShare,omitempty"`
	// First names the first problem found, empty when there is none.
	First string `json:"first,omitempty"`
}

// WeightSumTol is how far a vertex's weights, summed over every JOINTS_n/WEIGHTS_n set, may be from 1 before skin-weights-invalid reports it.
const WeightSumTol = 1e-3

// skinRec is one distinct skin of the built scene and the drawables it deforms.
type SkinRec struct {
	Skin   *scenemodel.Skin `json:"-" yaml:"-" xml:"-"`
	Object string           `json:"-" yaml:"-" xml:"-"`
	Draws  []*scenemodel.Drawable
}

// gltfSkinIndex returns the index in doc of the glTF skin sk was built from, -1 when none matches.
func GltfSkinIndex(doc *gltf.Document, sk *scenemodel.Skin) int {
	if doc == nil || len(sk.JointNodes) == 0 {
		return -1
	}
	for si := range doc.Skins {
		if slices.Equal(doc.Skins[si].Joints, sk.JointNodes) && (doc.Skins[si].Name == sk.Name || sk.Name == "") {
			return si
		}
	}
	for si := range doc.Skins {
		if slices.Equal(doc.Skins[si].Joints, sk.JointNodes) {
			return si
		}
	}
	return -1
}
