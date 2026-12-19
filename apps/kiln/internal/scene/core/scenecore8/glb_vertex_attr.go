package scenecore8

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// readVec3FloatAccessor reads a dense FLOAT VEC3 accessor such as POSITION.
func (e *GlbEditor) ReadVec3FloatAccessor(accIdx int) ([]math3d.Vec3, error) {
	off, stride, count, compType, err := e.AccessorLayout(accIdx)
	if err != nil {
		return nil, err
	}
	if compType != 5126 {
		return nil, fmt.Errorf("unsupported componentType %d", compType)
	}
	if stride == 0 {
		stride = 12
	}
	if count > 0 && off+(count-1)*stride+12 > len(e.Bin) {
		return nil, errors.New("accessor exceeds BIN chunk")
	}
	out := make([]math3d.Vec3, count)
	for i := range count {
		p := off + i*stride
		out[i] = math3d.Vec3{
			X: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p : p+4])),
			Y: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p+4 : p+8])),
			Z: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p+8 : p+12])),
		}
	}
	return out, nil
}
