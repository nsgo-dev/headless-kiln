package scene

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// EncodeOBJ serializes every visible drawable in b to Wavefront OBJ format in world space, grouped by object ID with positions, normals and UVs.
// Returns the OBJ bytes and total exported triangle count.
func EncodeOBJ(b *scenemodel.Built) ([]byte, int, error) {
	if b == nil {
		return nil, 0, errors.New("scene: nil built scene")
	}
	var buf bytes.Buffer
	buf.WriteString("# Exported by kiln\n")

	vBase, vtBase, vnBase := 1, 1, 1
	totalTris := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := normalMatrix3(wm)
		flip := mat3Det(wm) < 0
		if d.Object != "" {
			fmt.Fprintf(&buf, "o %s\n", d.Object)
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			for _, p := range m.Positions {
				wp := wm.TransformPoint(p)
				fmt.Fprintf(&buf, "v %.6g %.6g %.6g\n", cleanZero(wp.X), cleanZero(wp.Y), cleanZero(wp.Z))
			}
			hasUV := len(m.UVs) == len(m.Positions)
			if hasUV {
				for _, uv := range m.UVs {
					fmt.Fprintf(&buf, "vt %.6g %.6g\n", cleanZero(uv.X), cleanZero(uv.Y))
				}
			}
			hasNorm := len(m.Normals) == len(m.Positions)
			if hasNorm {
				for _, n := range m.Normals {
					wn := mulMat3Vec3(nMat, n)
					if wn.LenSq() > 1e-12 {
						wn = wn.Norm()
					}
					fmt.Fprintf(&buf, "vn %.6g %.6g %.6g\n", cleanZero(wn.X), cleanZero(wn.Y), cleanZero(wn.Z))
				}
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				if flip {
					i1, i2 = i2, i1
				}
				switch {
				case hasUV && hasNorm:
					fmt.Fprintf(&buf, "f %d/%d/%d %d/%d/%d %d/%d/%d\n",
						vBase+i0, vtBase+i0, vnBase+i0,
						vBase+i1, vtBase+i1, vnBase+i1,
						vBase+i2, vtBase+i2, vnBase+i2)
				case hasNorm:
					fmt.Fprintf(&buf, "f %d//%d %d//%d %d//%d\n",
						vBase+i0, vnBase+i0,
						vBase+i1, vnBase+i1,
						vBase+i2, vnBase+i2)
				case hasUV:
					fmt.Fprintf(&buf, "f %d/%d %d/%d %d/%d\n",
						vBase+i0, vtBase+i0,
						vBase+i1, vtBase+i1,
						vBase+i2, vtBase+i2)
				default:
					fmt.Fprintf(&buf, "f %d %d %d\n", vBase+i0, vBase+i1, vBase+i2)
				}
				totalTris++
			}
			vBase += len(m.Positions)
			if hasUV {
				vtBase += len(m.UVs)
			}
			if hasNorm {
				vnBase += len(m.Normals)
			}
		}
	}
	if totalTris == 0 {
		return nil, 0, errors.New("scene has no visible triangles to export")
	}
	return buf.Bytes(), totalTris, nil
}

// EncodeSTL serializes every visible drawable in b to Binary STL format in world space (metres).
// Returns the STL bytes and total exported triangle count.
func EncodeSTL(b *scenemodel.Built) ([]byte, int, error) {
	if b == nil {
		return nil, 0, errors.New("scene: nil built scene")
	}
	type worldTri struct {
		n, a, b, c math3d.Vec3
	}
	var tris []worldTri
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		flip := mat3Det(wm) < 0
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0, i1, i2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
				} else {
					i0, i1, i2 = ti*3, ti*3+1, ti*3+2
				}
				if i0 >= len(m.Positions) || i1 >= len(m.Positions) || i2 >= len(m.Positions) {
					continue
				}
				if flip {
					i1, i2 = i2, i1
				}
				va := wm.TransformPoint(m.Positions[i0])
				vb := wm.TransformPoint(m.Positions[i1])
				vc := wm.TransformPoint(m.Positions[i2])
				fn := vb.Sub(va).Cross(vc.Sub(va))
				if fn.LenSq() > 1e-12 {
					fn = fn.Norm()
				}
				tris = append(tris, worldTri{n: fn, a: va, b: vb, c: vc})
			}
		}
	}
	if len(tris) == 0 {
		return nil, 0, errors.New("scene has no visible triangles to export")
	}

	out := make([]byte, 84+len(tris)*50)
	copy(out[:80], "kiln binary STL export")
	binary.LittleEndian.PutUint32(out[80:84], uint32(len(tris)))
	putVec := func(dst []byte, v math3d.Vec3) {
		binary.LittleEndian.PutUint32(dst[0:4], math.Float32bits(cleanZero(v.X)))
		binary.LittleEndian.PutUint32(dst[4:8], math.Float32bits(cleanZero(v.Y)))
		binary.LittleEndian.PutUint32(dst[8:12], math.Float32bits(cleanZero(v.Z)))
	}
	for i, tr := range tris {
		off := 84 + i*50
		putVec(out[off+0:off+12], tr.n)
		putVec(out[off+12:off+24], tr.a)
		putVec(out[off+24:off+36], tr.b)
		putVec(out[off+36:off+48], tr.c)
	}
	return out, len(tris), nil
}

func cleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mat3Det(m math3d.Mat4) float32 {
	// Column-major Mat4: M[col*4 + row].
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

// normalMatrix3 returns the inverse-transpose of the upper-left 3x3 of column-major m (or identity if singular).
func normalMatrix3(m math3d.Mat4) [9]float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	c00 := e*i - f*h
	c01 := -(d*i - f*g)
	c02 := d*h - e*g
	c10 := -(b*i - c*h)
	c11 := a*i - c*g
	c12 := -(a*h - b*g)
	c20 := b*f - c*e
	c21 := -(a*f - c*d)
	c22 := a*e - b*d
	det := a*c00 + b*c01 + c*c02
	if math.Abs(float64(det)) < 1e-12 {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	inv := 1 / det
	// Row-major cofactor matrix / det == inverse-transpose!
	return [9]float32{
		c00 * inv, c01 * inv, c02 * inv,
		c10 * inv, c11 * inv, c12 * inv,
		c20 * inv, c21 * inv, c22 * inv,
	}
}

func mulMat3Vec3(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}
