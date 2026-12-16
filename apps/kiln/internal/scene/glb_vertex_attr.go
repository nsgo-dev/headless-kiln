package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// SetVertexScalarAttributeGLB writes a FLOAT SCALAR vertex attribute called name into every primitive of glb, taking each vertex's value from value at the vertex's position in the space of the first node that draws its mesh, and returns the new GLB and the number of primitives written. It exists because NSGo Game's scenemodel export only writes the standard glTF attributes, so an application-specific attribute (which glTF requires to start with an underscore) has to be added to the exported file afterwards. Remove it once https://github.com/nsgo-dev/nsgo-game/issues/4030 lands. A primitive that already has the attribute has it replaced; the old accessor stays in the file unreferenced.
func SetVertexScalarAttributeGLB(glb []byte, name string, value func(pos [3]float64) float32) ([]byte, int, error) {
	if !strings.HasPrefix(name, "_") || len(name) < 2 {
		return nil, 0, fmt.Errorf("attribute %q must start with an underscore and name something", name)
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, 0, err
	}
	worlds := ed.worldMatrices()
	meshWorld := make(map[int]math3d.Mat4)
	for i, n := range ed.nodes {
		raw, ok := n["mesh"]
		if !ok {
			continue
		}
		var mi int
		if err := json.Unmarshal(raw, &mi); err != nil {
			return nil, 0, fmt.Errorf("node %d: mesh: %w", i, err)
		}
		if _, seen := meshWorld[mi]; !seen {
			meshWorld[mi] = worlds[i]
		}
	}

	written := 0
	for mi, mesh := range ed.meshes {
		raw, ok := mesh["primitives"]
		if !ok {
			continue
		}
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &prims); err != nil {
			return nil, 0, fmt.Errorf("mesh %d: primitives: %w", mi, err)
		}
		wm, drawn := meshWorld[mi]
		if !drawn {
			wm = math3d.Mat4Identity()
		}
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			posAcc, ok := attrs["POSITION"]
			if !ok {
				continue
			}
			positions, err := ed.readVec3FloatAccessor(posAcc)
			if err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: POSITION: %w", mi, pi, err)
			}
			buf := make([]byte, 0, 4*len(positions))
			lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
			for _, p := range positions {
				w := wm.TransformPoint(p)
				v := value([3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
				lo, hi = min(lo, v), max(hi, v)
				buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
			}
			acc := ed.appendAccessorBytes(buf, 5126, "SCALAR", len(positions))
			if len(positions) > 0 {
				ed.accessors[acc]["min"], _ = json.Marshal([]float32{lo})
				ed.accessors[acc]["max"], _ = json.Marshal([]float32{hi})
			}
			attrs[name] = acc
			prim["attributes"], _ = json.Marshal(attrs)
			written++
		}
		mesh["primitives"], _ = json.Marshal(prims)
	}
	out, err := ed.pack()
	if err != nil {
		return nil, 0, err
	}
	return out, written, nil
}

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
