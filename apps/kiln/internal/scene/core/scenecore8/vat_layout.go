package scenecore8

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

func (e *GlbEditor) ReadVec2FloatAccessor(accIdx int) ([][2]float32, error) {
	off, stride, count, compType, err := e.AccessorLayout(accIdx)
	if err != nil {
		return nil, err
	}
	if compType != 5126 {
		return nil, fmt.Errorf("unsupported componentType %d", compType)
	}
	if stride == 0 {
		stride = 8
	}
	if count > 0 && off+(count-1)*stride+8 > len(e.Bin) {
		return nil, errors.New("accessor exceeds BIN chunk")
	}
	out := make([][2]float32, count)
	for i := range count {
		p := off + i*stride
		out[i] = [2]float32{
			math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p : p+4])),
			math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p+4 : p+8])),
		}
	}
	return out, nil
}
