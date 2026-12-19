package scenecore1

// FaceShapeSets are the preset sets AddFaceShapes generates, by name.
var FaceShapeSets = []string{"visemes", "arkit", "vrm"}

// VisemeShapeNames are the Oculus OVR Lipsync visemes under the viseme_ names Ready Player Me and most lip-sync runtimes read.
var VisemeShapeNames = []string{
	"viseme_sil", "viseme_PP", "viseme_FF", "viseme_TH", "viseme_DD", "viseme_kk", "viseme_CH", "viseme_SS",
	"viseme_nn", "viseme_RR", "viseme_aa", "viseme_E", "viseme_I", "viseme_O", "viseme_U",
}

// ARKitShapeNames are Apple ARKit's 52 face blend shape locations, as ARFaceAnchor.BlendShapeLocation names them.
var ARKitShapeNames = []string{
	"eyeBlinkLeft", "eyeLookDownLeft", "eyeLookInLeft", "eyeLookOutLeft", "eyeLookUpLeft", "eyeSquintLeft", "eyeWideLeft",
	"eyeBlinkRight", "eyeLookDownRight", "eyeLookInRight", "eyeLookOutRight", "eyeLookUpRight", "eyeSquintRight", "eyeWideRight",
	"jawForward", "jawLeft", "jawRight", "jawOpen",
	"mouthClose", "mouthFunnel", "mouthPucker", "mouthLeft", "mouthRight",
	"mouthSmileLeft", "mouthSmileRight", "mouthFrownLeft", "mouthFrownRight", "mouthDimpleLeft", "mouthDimpleRight",
	"mouthStretchLeft", "mouthStretchRight", "mouthRollLower", "mouthRollUpper", "mouthShrugLower", "mouthShrugUpper",
	"mouthPressLeft", "mouthPressRight", "mouthLowerDownLeft", "mouthLowerDownRight", "mouthUpperUpLeft", "mouthUpperUpRight",
	"browDownLeft", "browDownRight", "browInnerUp", "browOuterUpLeft", "browOuterUpRight",
	"cheekPuff", "cheekSquintLeft", "cheekSquintRight",
	"noseSneerLeft", "noseSneerRight",
	"tongueOut",
}

// ShapeRegion is one soft region a ShapeDelta moves: every point within Radius of Center moves by Move, in full at the centre and fading smoothly to nothing at the radius.
type ShapeRegion struct {
	Center [3]float64
	Radius float64
	Move   [3]float64
}
