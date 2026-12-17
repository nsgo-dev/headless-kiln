package scene

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
)

// GLBRigCounts reports how many skins and animations a GLB carries, so a command that bakes transforms into vertices can tell it would break a rig or drop clips.
func GLBRigCounts(glb []byte) (skins, animations int, err error) {
	doc, _, err := unpackGLB(glb)
	if err != nil {
		return 0, 0, err
	}
	var arr []json.RawMessage
	if raw, ok := doc["skins"]; ok {
		if err := json.Unmarshal(raw, &arr); err != nil {
			return 0, 0, fmt.Errorf("skins: %w", err)
		}
		skins = len(arr)
	}
	arr = nil
	if raw, ok := doc["animations"]; ok {
		if err := json.Unmarshal(raw, &arr); err != nil {
			return 0, 0, fmt.Errorf("animations: %w", err)
		}
		animations = len(arr)
	}
	return skins, animations, nil
}

// RigTransform is the similarity p' = Shift + Scale * Rotation * p applied to every world-space point of a model.
type RigTransform struct {
	// Scale is the uniform factor, > 0.
	Scale float64
	// Rotation is a unit quaternion (x, y, z, w); the zero value means identity.
	Rotation [4]float64
	// Shift is the world translation applied after scale and rotation.
	Shift [3]float64
}

// TransformRig applies t to a whole GLB without baking it into vertices, so skins and clips keep playing: RescaleRig scales every length, then the rigid part is composed onto each root node and onto the translation and rotation keys of clips that animate a root.
func TransformRig(glb []byte, t RigTransform) ([]byte, RescaleRigReport, error) {
	out, rep, err := RescaleRig(glb, RescaleRigOptions{Scale: t.Scale})
	if err != nil {
		return nil, rep, err
	}
	q := t.Rotation
	if q == ([4]float64{}) {
		q = [4]float64{0, 0, 0, 1}
	}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	q = [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
	rotates := q != [4]float64{0, 0, 0, 1}
	if !rotates && t.Shift == ([3]float64{}) {
		return out, rep, nil
	}
	ed, err := newGLBEditor(out)
	if err != nil {
		return nil, rep, fmt.Errorf("rig transform: %w", err)
	}
	if err := ed.composeRootRigid(q, t.Shift, rotates); err != nil {
		return nil, rep, fmt.Errorf("rig transform: %w", err)
	}
	if out, err = ed.pack(); err != nil {
		return nil, rep, fmt.Errorf("rig transform: %w", err)
	}
	return out, rep, nil
}

// composeRootRigid left-multiplies every parentless node, and every clip key on such a node, by the rigid transform (q, shift): t' = shift + R t and r' = q r, which keeps each root a TRS.
func (e *glbEditor) composeRootRigid(q [4]float64, shift [3]float64, rotates bool) error {
	parents := e.parentMap()
	isRoot := make([]bool, len(e.nodes))
	for i, p := range parents {
		isRoot[i] = p < 0
	}
	rm := quatMat3([4]float64{q[3], q[0], q[1], q[2]})
	point := func(v [3]float64) [3]float64 {
		r := mul3(rm, v)
		return [3]float64{r[0] + shift[0], r[1] + shift[1], r[2] + shift[2]}
	}
	for i, n := range e.nodes {
		if !isRoot[i] {
			continue
		}
		if raw, ok := n["matrix"]; ok {
			var m [16]float64
			if err := json.Unmarshal(raw, &m); err != nil {
				return fmt.Errorf("node %d matrix: %w", i, err)
			}
			// Column-major: columns 0-2 are directions, column 3 the translation.
			var o [16]float64
			for c := range 3 {
				d := mul3(rm, [3]float64{m[4*c], m[4*c+1], m[4*c+2]})
				o[4*c], o[4*c+1], o[4*c+2], o[4*c+3] = d[0], d[1], d[2], m[4*c+3]
			}
			p := point([3]float64{m[12], m[13], m[14]})
			o[12], o[13], o[14], o[15] = p[0], p[1], p[2], m[15]
			n["matrix"], _ = json.Marshal(o)
			continue
		}
		var tr [3]float64
		if raw, ok := n["translation"]; ok {
			if err := json.Unmarshal(raw, &tr); err != nil {
				return fmt.Errorf("node %d translation: %w", i, err)
			}
		}
		n["translation"], _ = json.Marshal(point(tr))
		if rotates {
			r := [4]float64{0, 0, 0, 1}
			if raw, ok := n["rotation"]; ok {
				if err := json.Unmarshal(raw, &r); err != nil {
					return fmt.Errorf("node %d rotation: %w", i, err)
				}
			}
			n["rotation"], _ = json.Marshal(quatMul(q, r))
		}
	}

	// Each output accessor is edited once; one shared with a non-root channel cannot be, since that node keeps its own frame.
	type use struct {
		path     string
		root     bool
		interp   string
		accessor int
	}
	var uses []use
	for ai, a := range e.animations {
		var an struct {
			Channels []struct {
				Sampler int `json:"sampler"`
				Target  struct {
					Node *int   `json:"node"`
					Path string `json:"path"`
				} `json:"target"`
			} `json:"channels"`
			Samplers []struct {
				Output        int    `json:"output"`
				Interpolation string `json:"interpolation"`
			} `json:"samplers"`
		}
		if err := remarshal(a, &an); err != nil {
			return fmt.Errorf("animation %d: %w", ai, err)
		}
		for _, ch := range an.Channels {
			if ch.Target.Node == nil || *ch.Target.Node < 0 || *ch.Target.Node >= len(e.nodes) {
				continue
			}
			if ch.Target.Path != "translation" && ch.Target.Path != "rotation" {
				continue
			}
			if ch.Sampler < 0 || ch.Sampler >= len(an.Samplers) {
				return fmt.Errorf("animation %d: sampler %d out of range", ai, ch.Sampler)
			}
			s := an.Samplers[ch.Sampler]
			uses = append(uses, use{ch.Target.Path, isRoot[*ch.Target.Node], s.Interpolation, s.Output})
		}
	}
	edited := map[int]use{}
	for _, u := range uses {
		if !u.root {
			continue
		}
		if prev, ok := edited[u.accessor]; ok {
			if prev.path != u.path || prev.interp != u.interp {
				return fmt.Errorf("accessor %d animates roots as both %s and %s", u.accessor, prev.path, u.path)
			}
			continue
		}
		edited[u.accessor] = u
	}
	for _, u := range uses {
		if _, ok := edited[u.accessor]; ok && !u.root {
			return fmt.Errorf("accessor %d animates both a root and a child node", u.accessor)
		}
	}
	for acc, u := range edited {
		cubic := u.interp == "CUBICSPLINE"
		switch u.path {
		case "translation":
			err := e.mapFloatAccessor(acc, 3, func(i int, v []float64) {
				if cubic && i%3 != 1 {
					r := mul3(rm, [3]float64(v)) // tangents rotate but do not move
					copy(v, r[:])
					return
				}
				p := point([3]float64(v))
				copy(v, p[:])
			})
			if err != nil {
				return err
			}
		case "rotation":
			if !rotates {
				continue
			}
			if err := e.mapFloatAccessor(acc, 4, func(_ int, v []float64) {
				r := quatMul(q, [4]float64(v))
				copy(v, r[:])
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// mapFloatAccessor rewrites every width-component element of float accessor acc through fn, which gets the element index and edits the values in place, and refreshes its min and max when present.
func (e *glbEditor) mapFloatAccessor(acc, width int, fn func(int, []float64)) error {
	var a struct {
		BufferView    *int            `json:"bufferView"`
		ComponentType int             `json:"componentType"`
		Count         int             `json:"count"`
		Sparse        json.RawMessage `json:"sparse"`
	}
	if acc < 0 || acc >= len(e.accessors) {
		return fmt.Errorf("accessor %d out of range", acc)
	}
	if err := remarshal(e.accessors[acc], &a); err != nil {
		return fmt.Errorf("accessor %d: %w", acc, err)
	}
	if a.ComponentType != 5126 || a.BufferView == nil || a.Sparse != nil {
		return fmt.Errorf("accessor %d is not a dense float accessor (dequantize the file first)", acc)
	}
	off, stride, count, _, err := e.accessorLayout(acc)
	if err != nil {
		return err
	}
	if stride == 0 {
		stride = 4 * width
	}
	if count > 0 && off+(count-1)*stride+4*width > len(e.bin) {
		return fmt.Errorf("accessor %d overruns the BIN chunk", acc)
	}
	lo := make([]float64, width)
	hi := make([]float64, width)
	v := make([]float64, width)
	for i := range count {
		base := off + i*stride
		for c := range width {
			v[c] = float64(math.Float32frombits(binary.LittleEndian.Uint32(e.bin[base+4*c:])))
		}
		fn(i, v)
		for c := range width {
			f := float32(v[c])
			binary.LittleEndian.PutUint32(e.bin[base+4*c:], math.Float32bits(f))
			if i == 0 || float64(f) < lo[c] {
				lo[c] = float64(f)
			}
			if i == 0 || float64(f) > hi[c] {
				hi[c] = float64(f)
			}
		}
	}
	if _, ok := e.accessors[acc]["min"]; ok && count > 0 {
		e.accessors[acc]["min"], _ = json.Marshal(lo)
	}
	if _, ok := e.accessors[acc]["max"]; ok && count > 0 {
		e.accessors[acc]["max"], _ = json.Marshal(hi)
	}
	return nil
}
