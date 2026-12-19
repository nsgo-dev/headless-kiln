package scenecore8

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// readFloatAccessor returns the values of a FLOAT SCALAR or VEC accessor and its component count.
func (ed *GlbEditor) ReadFloatAccessor(acc int) ([]float32, int, error) {
	if acc < 0 || acc >= len(ed.Accessors) {
		return nil, 0, fmt.Errorf("accessor %d out of range", acc)
	}
	var typ string
	_ = json.Unmarshal(ed.Accessors[acc]["type"], &typ)
	w := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[typ]
	off, stride, count, compType, err := ed.AccessorLayout(acc)
	if err != nil {
		return nil, 0, err
	}
	if compType != 5126 || w == 0 {
		return nil, 0, errors.New("not a FLOAT SCALAR or VEC")
	}
	if stride == 0 {
		stride = 4 * w
	}
	if count > 0 && off+(count-1)*stride+4*w > len(ed.Bin) {
		return nil, 0, errors.New("accessor exceeds BIN chunk")
	}
	vals := make([]float32, 0, count*w)
	for i := range count {
		for c := range w {
			p := off + i*stride + 4*c
			vals = append(vals, math.Float32frombits(binary.LittleEndian.Uint32(ed.Bin[p:p+4])))
		}
	}
	return vals, w, nil
}
