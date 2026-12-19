package scenecore2

// Default tolerances of CompressMorphTargetsGLB.
const (
	DefaultMorphPositionTolerance = 1e-4
	DefaultMorphNormalTolerance   = 0.01
)

// Morph delta storage types, the values of MorphCompressOptions.Quantize and MorphAttributeCompression.Type.
const (
	MorphDeltaFloat = "float"
	MorphDeltaInt16 = "int16"
	MorphDeltaInt8  = "int8"
)

// MorphCompressOptions sets how CompressMorphTargetsGLB stores morph target deltas.
type MorphCompressOptions struct {
	// PositionTolerance is the most, in metres, a decoded POSITION delta may differ from the source: deltas no longer than it are dropped, and a quantized type is used only when its rounding stays within it.
	PositionTolerance float64
	// NormalTolerance is the same for NORMAL and TANGENT deltas, in unit lengths (radians, for small turns).
	NormalTolerance float64
	// Quantize is the smallest type deltas may be stored as: "" or MorphDeltaFloat keeps float, MorphDeltaInt16 allows KHR_mesh_quantization's normalized int16 and MorphDeltaInt8 normalized int8 too.
	Quantize string
}

// MorphAttributeCompression is one attribute of a morph target.
type MorphAttributeCompression struct {
	Semantic string `json:"semantic"`
	// Kept counts the vertices whose delta is longer than the tolerance, the ones a sparse accessor stores.
	Kept int    `json:"kept"`
	Type string `json:"type"`
	// Dense is set when storing every vertex takes fewer bytes than the sparse indices and values.
	Dense bool `json:"dense,omitempty"`
	// MaxError is the longest difference between a decoded delta and the source, over every vertex.
	MaxError float64 `json:"maxError"`
}

// glTF sparse index component types.
const (
	McUnsignedByte = 5121
	McUnsignedInt  = 5125
)

func McFloat32s(v [3]float64) []float32 {
	return []float32{float32(v[0]), float32(v[1]), float32(v[2])}
}

func McInts(v [3]float64) []int {
	return []int{int(v[0]), int(v[1]), int(v[2])}
}
