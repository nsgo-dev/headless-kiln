package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// HairMaskAttribute is the application-specific FLOAT VEC3 glTF vertex attribute ExportHairGLB writes the hair shader masks into: for hair cards (root-to-tip t, per-strand random ID, root AO), for fur shells (shell height h, taper 1-h, root AO).
const HairMaskAttribute = "_HAIR_MASK"

// ExportHairGLB exports a BuildHairCards or BuildFurShells scene as a GLB with the shader masks the builders keep in each part's vertex colours moved to HairMaskAttribute and no COLOR_0. glTF multiplies COLOR_0 into the base colour, so writing masks there renders the roots black and tints each strand in any standard viewer or importer; an underscore-prefixed attribute is ignored by loaders that do not know it. sc is not modified. The attribute is added to the exported file because NSGo Game's scenemodel export writes only standard attributes (https://github.com/nsgo-dev/nsgo-game/issues/4030).
func ExportHairGLB(sc *Scene) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, errors.New("scene: nil hair scene")
	}
	var masks [][]math3d.Vec4
	var positions [][]math3d.Vec3
	stripped := *sc.Built
	stripped.Drawables = make([]*scenemodel.Drawable, len(sc.Built.Drawables))
	for di, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		dc := *d
		dc.Parts = make([]scenemodel.Part, len(d.Parts))
		for pi, p := range d.Parts {
			m := p.VertexColors
			if len(m) != len(p.Mesh.Positions) {
				m = p.Mesh.LinearColors
			}
			if len(m) != len(p.Mesh.Positions) {
				return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: hair part %d of %q has %d mask values for %d vertices", pi, d.Object, len(m), len(p.Mesh.Positions))
			}
			masks = append(masks, m)
			positions = append(positions, p.Mesh.Positions)
			p.VertexColors = nil
			p.Mesh.LinearColors = nil
			p.Mesh.Colors = nil
			dc.Parts[pi] = p
		}
		stripped.Drawables[di] = &dc
	}

	glb, report, err := ExportGLB(&stripped, nil)
	if err != nil {
		return nil, report, err
	}
	out, err := setHairMaskGLB(glb, positions, masks)
	if err != nil {
		return nil, report, fmt.Errorf("scene: hair mask attribute: %w", err)
	}
	return out, report, nil
}

// setHairMaskGLB writes masks[i] as HairMaskAttribute into the i-th primitive of glb in mesh and primitive order, checking that the primitive's POSITION is positions[i] so a reordering export cannot misassign masks.
func setHairMaskGLB(glb []byte, positions [][]math3d.Vec3, masks [][]math3d.Vec4) ([]byte, error) {
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, err
	}
	next := 0
	for mi, mesh := range ed.meshes {
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
			return nil, fmt.Errorf("mesh %d: primitives: %w", mi, err)
		}
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			if next >= len(masks) {
				return nil, fmt.Errorf("mesh %d primitive %d has no source part", mi, pi)
			}
			posAcc, ok := attrs["POSITION"]
			if !ok {
				return nil, fmt.Errorf("mesh %d primitive %d has no POSITION", mi, pi)
			}
			got, err := ed.readVec3FloatAccessor(posAcc)
			if err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: POSITION: %w", mi, pi, err)
			}
			want := positions[next]
			if len(got) != len(want) {
				return nil, fmt.Errorf("mesh %d primitive %d has %d vertices, source part %d has %d", mi, pi, len(got), next, len(want))
			}
			for vi := range got {
				if got[vi] != want[vi] {
					return nil, fmt.Errorf("mesh %d primitive %d vertex %d moved in export", mi, pi, vi)
				}
			}
			m := masks[next]
			buf := make([]byte, 0, 12*len(m))
			lo := [3]float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}
			hi := [3]float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
			for _, v := range m {
				for c, x := range [3]float32{v.X, v.Y, v.Z} {
					lo[c], hi[c] = min(lo[c], x), max(hi[c], x)
					buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(x))
				}
			}
			acc := ed.appendAccessorBytes(buf, 5126, "VEC3", len(m))
			if len(m) > 0 {
				ed.accessors[acc]["min"], _ = json.Marshal(lo)
				ed.accessors[acc]["max"], _ = json.Marshal(hi)
			}
			attrs[HairMaskAttribute] = acc
			prim["attributes"], _ = json.Marshal(attrs)
			next++
		}
		mesh["primitives"], _ = json.Marshal(prims)
	}
	if next != len(masks) {
		return nil, fmt.Errorf("export wrote %d primitives for %d hair parts", next, len(masks))
	}
	return ed.pack()
}
