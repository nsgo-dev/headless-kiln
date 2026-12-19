package scenecore4

import (
	"encoding/binary"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// qzWalkViews calls f on every "bufferView" reference in the document, accessors and their sparse data, images and extensions alike, replacing it with the result.
func QzWalkViews(doc map[string]any, f func(int) int) {
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, c := range t {
				if k == "bufferView" {
					if i, ok := scenecore2.QzInt(c); ok {
						t[k] = f(i)
						continue
					}
				}
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		case []map[string]any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	for k, v := range doc {
		if k != "bufferViews" {
			walk(v)
		}
	}
}

// qzPackUnitBytes writes vectors of comps components as normalized int8, the first three renormalized to unit length, each padded to 4 bytes.
func QzPackUnitBytes(vals []float64, comps int) []byte {
	out := make([]byte, 0, len(vals)/comps*4)
	for i := 0; i+comps <= len(vals); i += comps {
		l := math.Sqrt(vals[i]*vals[i] + vals[i+1]*vals[i+1] + vals[i+2]*vals[i+2])
		if l == 0 {
			l = 1
		}
		for c := range comps {
			v := vals[i+c]
			if c < 3 {
				v /= l
			} else if v < 0 {
				v = -1
			} else {
				v = 1
			}
			out = append(out, byte(int8(scenecore2.QzRound(v*127, -127, 127))))
		}
		for range 4 - comps {
			out = append(out, 0)
		}
	}
	return out
}

// qzPackUnorm16 writes vectors of comps components clamped to [0, 1] as normalized uint16, each padded to padded components.
func QzPackUnorm16(vals []float64, comps, padded int) []byte {
	out := make([]byte, 0, len(vals)/comps*2*padded)
	for i := 0; i+comps <= len(vals); i += comps {
		for c := range comps {
			out = binary.LittleEndian.AppendUint16(out, uint16(scenecore2.QzRound(vals[i+c]*65535, 0, 65535)))
		}
		for range padded - comps {
			out = append(out, 0, 0)
		}
	}
	return out
}

// qzPackSnorm16 writes vectors of comps components in [-1, 1] as normalized int16, each padded to padded components.
func QzPackSnorm16(vals []float64, comps, padded int) []byte {
	out := make([]byte, 0, len(vals)/comps*2*padded)
	for i := 0; i+comps <= len(vals); i += comps {
		for c := range comps {
			out = binary.LittleEndian.AppendUint16(out, uint16(int16(scenecore2.QzRound(vals[i+c]*32767, -32767, 32767))))
		}
		for range padded - comps {
			out = append(out, 0, 0)
		}
	}
	return out
}

func QzVec(v any, def [3]float64) [3]float64 {
	s := scenecore2.QzSlice(v)
	if len(s) != 3 {
		return def
	}
	for i, c := range s {
		def[i], _ = scenecore2.QzNum(c)
	}
	return def
}

// qzObjects returns the objects of a JSON array, writing the typed slice back is the caller's job.
func QzObjects(v any) []map[string]any {
	var out []map[string]any
	for _, e := range scenecore2.QzSlice(v) {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func QzStrings(v any) []string {
	var out []string
	switch t := v.(type) {
	case []string:
		return t
	default:
		for _, e := range scenecore2.QzSlice(v) {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}
