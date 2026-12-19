package scenecore4

import (
	"encoding/binary"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// qzPackQuats writes quaternions, renormalized, as normalized int16 and returns the largest angle in degrees between one and its stored value, or ok false for a zero quaternion.
func QzPackQuats(vals []float64) (data []byte, maxDeg float64, ok bool) {
	data = make([]byte, 0, len(vals)*2)
	for i := 0; i+4 <= len(vals); i += 4 {
		l := math.Sqrt(vals[i]*vals[i] + vals[i+1]*vals[i+1] + vals[i+2]*vals[i+2] + vals[i+3]*vals[i+3])
		if l == 0 {
			return nil, 0, false
		}
		var iq [4]int
		var dl float64
		for c := range 4 {
			iq[c] = scenecore2.QzRound(vals[i+c]/l*32767, -32767, 32767)
			d := float64(iq[c]) / 32767
			dl += d * d
			data = binary.LittleEndian.AppendUint16(data, uint16(int16(iq[c])))
		}
		dot := 0.0
		for c := range 4 {
			dot += vals[i+c] / l * float64(iq[c]) / 32767
		}
		dot = min(math.Abs(dot)/math.Sqrt(dl), 1)
		maxDeg = max(maxDeg, 2*math.Acos(dot)*180/math.Pi)
	}
	return data, maxDeg, true
}
