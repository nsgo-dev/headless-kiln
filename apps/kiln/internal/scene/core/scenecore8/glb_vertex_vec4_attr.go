package scenecore8

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SetVertexVec4AttributeGLB writes a FLOAT VEC4 vertex attribute called name (a further COLOR_n set or an underscore-prefixed name) into every primitive of glb, taking each vertex's value from value at the vertex's world position and unit world normal (hasNrm false when the primitive has no NORMAL) in the space of the first node that draws its mesh, and returns the new GLB and the number of primitives written. It exists because NSGo Game's scenemodel export writes the underscore-prefixed attributes of render3d.Mesh.Custom (https://github.com/nsgo-dev/nsgo-game/issues/4030) but no colour set beyond COLOR_0. A primitive that already has the attribute has it replaced.
func SetVertexVec4AttributeGLB(glb []byte, name string, value func(pos, nrm [3]float64, hasNrm bool) [4]float32) ([]byte, int, error) {
	return SetVertexVec4AttributeGLBByNode(glb, name, func(_ string, pos, nrm [3]float64, hasNrm bool) [4]float32 { return value(pos, nrm, hasNrm) })
}

// setVertexVec4AttributeGLBByNode is SetVertexVec4AttributeGLB with value also given the name of the first node that draws the vertex's mesh, empty when no node does, so a file holding several LOD levels can tell them apart by their <name>_LOD<n> nodes.
func SetVertexVec4AttributeGLBByNode(glb []byte, name string, value func(node string, pos, nrm [3]float64, hasNrm bool) [4]float32) ([]byte, int, error) {
	if err := scenecore4.ValidateVertexColorAttribute(name); err != nil {
		return nil, 0, err
	}
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, 0, err
	}
	worlds := ed.WorldMatrices()
	meshWorld := make(map[int]math3d.Mat4)
	meshNode := make(map[int]string)
	for i, n := range ed.Nodes {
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
			var nodeName string
			if raw, ok := n["name"]; ok {
				_ = json.Unmarshal(raw, &nodeName)
			}
			meshNode[mi] = nodeName
		}
	}

	written := 0
	for mi, mesh := range ed.Meshes {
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
		nm, nmOK := scenecore1.WorldNormalMatrix(wm)
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			posAcc, ok := attrs["POSITION"]
			if !ok {
				continue
			}
			positions, err := ed.ReadVec3FloatAccessor(posAcc)
			if err != nil {
				return nil, 0, fmt.Errorf("mesh %d primitive %d: POSITION: %w", mi, pi, err)
			}
			var normals []math3d.Vec3
			if nAcc, ok := attrs["NORMAL"]; ok && nmOK {
				if normals, err = ed.ReadVec3FloatAccessor(nAcc); err != nil || len(normals) != len(positions) {
					normals = nil
				}
			}
			buf := make([]byte, 0, 16*len(positions))
			for vi, p := range positions {
				w := wm.TransformPoint(p)
				var nrm [3]float64
				if normals != nil {
					nrm = scenecore2.UnitVec3(scenecore1.MulMat3Vec(nm, [3]float64{float64(normals[vi].X), float64(normals[vi].Y), float64(normals[vi].Z)}))
				}
				v := value(meshNode[mi], [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}, nrm, normals != nil)
				for _, c := range v {
					buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(c))
				}
			}
			attrs[name] = ed.InternalAppendAccessorBytes(buf, 5126, "VEC4", len(positions))
			prim["attributes"], _ = json.Marshal(attrs)
			written++
		}
		mesh["primitives"], _ = json.Marshal(prims)
	}
	out, err := ed.Pack()
	if err != nil {
		return nil, 0, err
	}
	return out, written, nil
}
