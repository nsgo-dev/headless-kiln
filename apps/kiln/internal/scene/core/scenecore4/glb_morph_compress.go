package scenecore4

import (
	"encoding/binary"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// MorphTargetCompression is what one morph target of one mesh became, summed over the mesh's primitives.
type MorphTargetCompression struct {
	Mesh     string `json:"mesh"`
	Name     string `json:"name"`
	Vertices int    `json:"vertices"`
	// Moved counts the vertices with a delta longer than its tolerance; 0 leaves the target in place with no data, so its weight keeps its index.
	Moved      int                                    `json:"moved"`
	Attributes []scenecore2.MorphAttributeCompression `json:"attributes"`
	// BytesBefore and BytesAfter are the binary data of the target's accessors, without padding or JSON.
	BytesBefore int `json:"bytesBefore"`
	BytesAfter  int `json:"bytesAfter"`
}

// mcEncode stores x as component type ct: a float32 value, or a normalized signed integer.
func McEncode(x float64, ct int) float64 {
	switch ct {
	case scenecore2.QzShort:
		return float64(scenecore2.QzRound(x*32767, -32767, 32767))
	case scenecore2.QzByte:
		return float64(scenecore2.QzRound(x*127, -127, 127))
	}
	return float64(float32(x))
}

// mcDequant decodes a value mcEncode stored, with the float32 arithmetic of the loader.
func McDequant(raw float64, ct int) float64 {
	switch ct {
	case scenecore2.QzShort:
		return float64(max(float32(raw)/32767, -1))
	case scenecore2.QzByte:
		return float64(max(float32(raw)/127, -1))
	}
	return raw
}

func McAppend(b []byte, raw float64, ct int) []byte {
	switch ct {
	case scenecore2.QzShort:
		return binary.LittleEndian.AppendUint16(b, uint16(int16(raw)))
	case scenecore2.QzByte:
		return append(b, byte(int8(raw)))
	}
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(raw)))
}

// mcDecode reads one component of type ct as the glTF loader does.
func McDecode(b []byte, ct int, norm bool) float64 {
	var v float32
	switch ct {
	case scenecore2.QzFloat:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	case scenecore2.QzByte:
		v = float32(int8(b[0]))
		if norm {
			v = max(v/127, -1)
		}
	case scenecore2.McUnsignedByte:
		v = float32(b[0])
		if norm {
			v /= 255
		}
	case scenecore2.QzShort:
		v = float32(int16(binary.LittleEndian.Uint16(b)))
		if norm {
			v = max(v/32767, -1)
		}
	case scenecore2.QzUnsignedShort:
		v = float32(binary.LittleEndian.Uint16(b))
		if norm {
			v /= 65535
		}
	}
	return float64(v)
}

func McSize(ct int) int {
	switch ct {
	case scenecore2.QzByte, scenecore2.McUnsignedByte:
		return 1
	case scenecore2.QzShort, scenecore2.QzUnsignedShort:
		return 2
	}
	return 4
}

func McTypeName(ct int) string {
	switch ct {
	case scenecore2.QzShort:
		return scenecore2.MorphDeltaInt16
	case scenecore2.QzByte:
		return scenecore2.MorphDeltaInt8
	}
	return scenecore2.MorphDeltaFloat
}
