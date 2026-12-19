package scenecore2

// AnimQuantizeReport summarizes QuantizeAnimationGLB. The counts are sampler output accessors.
type AnimQuantizeReport struct {
	Rotations int `json:"rotations"`
	Weights   int `json:"weights"`
	// FloatRotations and FloatWeights count outputs left float: cubic-spline rotations, whose tangents are not unit, weights outside [-1, 1], and accessors something other than one kind of sampler output also reads.
	FloatRotations int `json:"floatRotations,omitempty"`
	FloatWeights   int `json:"floatWeights,omitempty"`
	// MaxRotErrorDeg is the largest angle between a stored rotation and the renormalized integer one replacing it.
	MaxRotErrorDeg float64 `json:"maxRotErrorDeg"`
	MaxWeightError float64 `json:"maxWeightError"`
	BytesBefore    int     `json:"bytesBefore"`
	BytesAfter     int     `json:"bytesAfter"`
}
