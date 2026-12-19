package scenecore2

import (
	"encoding/json"
	"math"
	"slices"
)

// QuantizeReport summarizes QuantizeGLB. The counts are accessors rewritten as integers.
type QuantizeReport struct {
	Positions int `json:"positions"`
	Normals   int `json:"normals"`
	Tangents  int `json:"tangents"`
	TexCoords int `json:"texCoords"`
	Colors    int `json:"colors"`
	// MorphDeltas counts the morph target POSITION, NORMAL and TANGENT accessors rewritten as integers.
	MorphDeltas int `json:"morphDeltas"`
	// FloatPositions lists each mesh whose positions stay float, as "mesh: reason", naming the node whose transform cannot dequantize them; a mesh drawn by several objects is named after the first.
	FloatPositions []string `json:"floatPositions,omitempty"`
	// FloatTexCoords counts texture coordinate accessors left float because they reach outside [-1, 1].
	FloatTexCoords int `json:"floatTexCoords,omitempty"`
	BytesBefore    int `json:"bytesBefore"`
	BytesAfter     int `json:"bytesAfter"`
}

const ExtMeshQuantization = "KHR_mesh_quantization"

// glTF component types and the vertex buffer target.
const (
	QzByte          = 5120
	QzShort         = 5122
	QzUnsignedShort = 5123
	QzFloat         = 5126
	QzArrayBuffer   = 34962
)

type QzUse struct {
	Semantic string `json:"-" yaml:"-" xml:"-"`
	Mesh     int
}

func QzRound(v float64, lo, hi int) int {
	return min(max(int(math.Round(v)), lo), hi)
}

// qzRotate rotates v by the unit quaternion r (x, y, z, w).
func QzRotate(r [4]float64, v [3]float64) [3]float64 {
	x, y, z, w := r[0], r[1], r[2], r[3]
	tx := 2 * (y*v[2] - z*v[1])
	ty := 2 * (z*v[0] - x*v[2])
	tz := 2 * (x*v[1] - y*v[0])
	return [3]float64{
		v[0] + w*tx + (y*tz - z*ty),
		v[1] + w*ty + (z*tx - x*tz),
		v[2] + w*tz + (x*ty - y*tx),
	}
}

func QzInt(v any) (int, bool) {
	switch t := v.(type) {
	case json.Number:
		i, err := t.Int64()
		return int(i), err == nil
	case int:
		return t, true
	}
	return 0, false
}

func QzNum(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case float64:
		return t, true
	case int:
		return float64(t), true
	}
	return 0, false
}

func QzSlice(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case []float64:
		out := make([]any, len(t))
		for i, f := range t {
			out[i] = f
		}
		return out
	}
	return nil
}

func QzSortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
