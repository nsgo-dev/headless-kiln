package scene

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// readVec3FloatAccessor reads a dense FLOAT VEC3 accessor such as POSITION.
func (e *glbEditor) readVec3FloatAccessor(accIdx int) ([]math3d.Vec3, error) {
	off, stride, count, compType, err := e.accessorLayout(accIdx)
	if err != nil {
		return nil, err
	}
	if compType != 5126 {
		return nil, fmt.Errorf("unsupported componentType %d", compType)
	}
	if stride == 0 {
		stride = 12
	}
	if count > 0 && off+(count-1)*stride+12 > len(e.bin) {
		return nil, errors.New("accessor exceeds BIN chunk")
	}
	out := make([]math3d.Vec3, count)
	for i := range count {
		p := off + i*stride
		out[i] = math3d.Vec3{
			X: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p : p+4])),
			Y: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p+4 : p+8])),
			Z: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p+8 : p+12])),
		}
	}
	return out, nil
}

// RasterUVTriangle calls fn for every texel of an iw x ih image covered by the UV triangle uv, with the texel's barycentric weights; see rasterUVTriangle.
func RasterUVTriangle(uv [3]math3d.Vec2, iw, ih int, fn func(tx, ty int, bary [3]float32)) {
	rasterUVTriangle(uv, iw, ih, fn)
}
