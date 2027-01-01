package scenecore8

import (
	"encoding/binary"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// OverwriteSkinAccessors writes joints and weights over the accessors that hold them and reports true, or reports false, having written nothing, when they do not fit there: weights kept as anything but floats, or a joint past 255 in bytes.
func (e *GlbEditor) OverwriteSkinAccessors(jointsAcc, weightsAcc int, joints [][4]uint16, weights []math3d.Vec4) bool {
	jo, js, jn, jt, err := e.AccessorLayout(jointsAcc)
	if err != nil || jn != len(joints) || jt != 5121 && jt != 5123 {
		return false
	}
	wo, ws, wn, wt, err := e.AccessorLayout(weightsAcc)
	if err != nil || wn != len(weights) || wt != 5126 {
		return false
	}
	size := 8
	if jt == 5121 {
		size = 4
		for _, j4 := range joints {
			for _, j := range j4 {
				if j > 255 {
					return false
				}
			}
		}
	}
	if js == 0 {
		js = size
	}
	if ws == 0 {
		ws = 16
	}
	if jn == 0 || jo+(jn-1)*js+size > len(e.Bin) || wo+(wn-1)*ws+16 > len(e.Bin) {
		return false
	}
	for i, j4 := range joints {
		for c, j := range j4 {
			if jt == 5121 {
				e.Bin[jo+i*js+c] = byte(j)
			} else {
				binary.LittleEndian.PutUint16(e.Bin[jo+i*js+2*c:], j)
			}
		}
	}
	for i, w := range weights {
		for c, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
			binary.LittleEndian.PutUint32(e.Bin[wo+i*ws+4*c:], math.Float32bits(x))
		}
	}
	return true
}
