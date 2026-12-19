package scenecore8

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// cutMat4Accessor keeps the first keep matrices of the MAT4 float accessor acc, which alone reads its buffer view from its start, and removes the rest from the binary chunk, moving the buffer views after them.
func (e *GlbEditor) CutMat4Accessor(acc, keep int) error {
	var a struct {
		BufferView *int `json:"bufferView"`
		ByteOffset int  `json:"byteOffset"`
		Count      int  `json:"count"`
	}
	if err := scenecore1.Remarshal(e.Accessors[acc], &a); err != nil {
		return err
	}
	if a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(e.bufferViews) || a.ByteOffset != 0 || keep > a.Count {
		return fmt.Errorf("accessor %d is not a whole buffer view of %d matrices", acc, a.Count)
	}
	bv := *a.BufferView
	var v struct {
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	if err := scenecore1.Remarshal(e.bufferViews[bv], &v); err != nil {
		return err
	}
	from, to := v.ByteOffset+keep*64, v.ByteOffset+a.Count*64
	if to > v.ByteOffset+v.ByteLength || to > len(e.Bin) {
		return fmt.Errorf("accessor %d runs past its buffer view", acc)
	}
	e.Bin = slices.Delete(e.Bin, from, to)
	for i := range e.bufferViews {
		if i == bv {
			continue
		}
		var o struct {
			ByteOffset int `json:"byteOffset"`
		}
		if err := scenecore1.Remarshal(e.bufferViews[i], &o); err != nil {
			return err
		}
		if o.ByteOffset >= to {
			e.bufferViews[i]["byteOffset"], _ = json.Marshal(o.ByteOffset - (to - from))
		}
	}
	e.bufferViews[bv]["byteLength"], _ = json.Marshal(keep * 64)
	e.Accessors[acc]["count"], _ = json.Marshal(keep)
	return nil
}
