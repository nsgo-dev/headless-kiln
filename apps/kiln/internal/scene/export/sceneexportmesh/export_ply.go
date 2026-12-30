package sceneexportmesh

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ply"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// plyVertex is one vertex of a PLY output in the file's frame.
type plyVertex struct {
	pos, nrm [3]float64
	uv       [2]float64
	rgba     [4]uint8
}

// EncodePLY serializes every visible drawable in b to one Stanford PLY mesh in world space, in opts.Unit (metres by default) with opts.Up up (Y by default), as scenelighting.ReadPLY reads it back: a vertex element of x, y and z; nx, ny and nz when every part has normals; s and t (t up, as PLY puts it) when any part has texture coordinates; and red, green, blue and alpha as 8-bit sRGB, alpha linear, when any part has vertex colours or a base colour other than opaque white, each vertex's colour times its material's base colour factor; then a face element of triangles as vertex_indices. The body is binary little endian, or ASCII with opts.PLYASCII. Skinned parts are written at their rest pose; materials and their maps are left out.
// Returns the PLY bytes and the exported triangle count.
func EncodePLY(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, int, error) {
	if b == nil {
		return nil, 0, errors.New("scene: nil built scene")
	}
	b = sceneuvsets.OneSet(b, false)
	frame, err := scenecore7.MeshFrame(".ply", opts.Unit, opts.Up)
	if err != nil {
		return nil, 0, err
	}
	type part struct {
		d *scenemodel.Drawable
		p *scenemodel.Part
	}
	var parts []part
	allNormals, anyUV, anyColor := true, false, false
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n < 3 {
				continue
			}
			parts = append(parts, part{d, p})
			allNormals = allNormals && len(p.Mesh.Normals) == n
			anyUV = anyUV || len(p.Mesh.UVs) == n
			anyColor = anyColor || plyColors(p) != nil || plyBase(p.Material) != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
	}
	// Each part's vertices and triangles go into the file after the parts' before it.
	type placed struct {
		m      render3d.Mesh
		wm     math3d.Mat4
		nMat   [9]float32
		flip   bool
		colors []math3d.Vec4
		factor math3d.Vec4
		tris   int
		all    bool
	}
	verts, faces := 0, 0
	pieces := make([]placed, 0, len(parts))
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, pt := range parts {
		d, p := pt.d, pt.p
		pc := placed{m: p.Mesh, wm: d.Node.WorldMatrix(), colors: plyColors(p), factor: plyBase(p.Material)}
		if rm, ok := scenecore.SkinnedRestMesh(d, p, jms); ok {
			pc.m, pc.wm = rm, math3d.Mat4Identity()
		}
		pc.nMat, pc.flip = scenecore1.NormalMatrix3(pc.wm), scenecore1.Mat3Det(pc.wm) < 0
		pc.tris, pc.all = plyTriangleCount(pc.m)
		verts += len(pc.m.Positions)
		faces += pc.tris
		pieces = append(pieces, pc)
	}
	if faces == 0 {
		return nil, 0, errors.New("scene has no visible triangles to export")
	}
	format := ply.BinaryLittleEndian
	if opts.PLYASCII {
		format = ply.ASCII
	}
	vertex := ply.Element{Name: "vertex", Count: verts, Props: []ply.Property{{Name: "x", Type: ply.Float32}, {Name: "y", Type: ply.Float32}, {Name: "z", Type: ply.Float32}}}
	if allNormals {
		vertex.Props = append(vertex.Props, ply.Property{Name: "nx", Type: ply.Float32}, ply.Property{Name: "ny", Type: ply.Float32}, ply.Property{Name: "nz", Type: ply.Float32})
	}
	if anyUV {
		vertex.Props = append(vertex.Props, ply.Property{Name: "s", Type: ply.Float32}, ply.Property{Name: "t", Type: ply.Float32})
	}
	if anyColor {
		vertex.Props = append(vertex.Props, ply.Property{Name: "red", Type: ply.Uint8}, ply.Property{Name: "green", Type: ply.Uint8}, ply.Property{Name: "blue", Type: ply.Uint8}, ply.Property{Name: "alpha", Type: ply.Uint8})
	}
	faceElement := ply.Element{Name: "face", Count: faces, Props: []ply.Property{{Name: "vertex_indices", Type: ply.Uint32, CountType: ply.Uint8}}}
	h := ply.Header{Format: format, Comments: []string{"Exported by kiln"}, Elements: []ply.Element{vertex, faceElement}}
	vertexOf := func(pc *placed, v int) plyVertex {
		m := &pc.m
		pv := plyVertex{pos: frame.FilePoint(pc.wm.TransformPoint(m.Positions[v]))}
		if allNormals {
			wn := scenecore1.MulMat3Vec3(pc.nMat, m.Normals[v])
			// A unit normal is kept as it is, so a file read back and written again keeps its bytes.
			if l := wn.LenSq(); l > 1e-12 && math.Abs(float64(l)-1) > 1e-6 {
				wn = wn.Norm()
			}
			pv.nrm = frame.FileDir(wn)
		}
		if anyUV && len(m.UVs) == len(m.Positions) {
			// PLY puts t = 0 at the bottom of the image, glTF puts v = 0 at the top.
			pv.uv = [2]float64{float64(m.UVs[v].X), 1 - float64(m.UVs[v].Y)}
		}
		if anyColor {
			c := pc.factor
			if v < len(pc.colors) {
				q := pc.colors[v]
				c = math3d.Vec4{X: c.X * q.X, Y: c.Y * q.Y, Z: c.Z * q.Z, W: c.W * q.W}
			}
			pv.rgba = [4]uint8{
				scenesculpt.LinearToSRGBByte(float64(c.X)), scenesculpt.LinearToSRGBByte(float64(c.Y)), scenesculpt.LinearToSRGBByte(float64(c.Z)),
				uint8(math.Round(math.Max(0, math.Min(1, float64(c.W))) * 255)),
			}
		}
		return pv
	}
	if format == ply.ASCII {
		var buf bytes.Buffer
		var tris [][3]uint32
		base := uint32(0)
		for i := range pieces {
			pc := &pieces[i]
			for _, t := range plyTriangles(pc.m) {
				if pc.flip {
					t[1], t[2] = t[2], t[1]
				}
				tris = append(tris, [3]uint32{base + t[0], base + t[1], base + t[2]})
			}
			base += uint32(len(pc.m.Positions))
		}
		pi, first := 0, 0
		err = ply.Write(&buf, h, func(e *ply.Element, i int, row *ply.Row) {
			if e.Name == "face" {
				f := tris[i]
				row.Lists[0] = append(row.Lists[0][:0], float64(f[0]), float64(f[1]), float64(f[2]))
				return
			}
			for i-first >= len(pieces[pi].m.Positions) {
				first += len(pieces[pi].m.Positions)
				pi++
			}
			v := vertexOf(&pieces[pi], i-first)
			vals := append(row.Values[:0], v.pos[0], v.pos[1], v.pos[2])
			if allNormals {
				vals = append(vals, v.nrm[0], v.nrm[1], v.nrm[2])
			}
			if anyUV {
				vals = append(vals, v.uv[0], v.uv[1])
			}
			if anyColor {
				vals = append(vals, float64(v.rgba[0]), float64(v.rgba[1]), float64(v.rgba[2]), float64(v.rgba[3]))
			}
			row.Values = vals
		})
		if err != nil {
			return nil, 0, err
		}
		return buf.Bytes(), faces, nil
	}

	// The rows of a binary body all have the same width, so the cores fill it side by side.
	stride := 12
	for _, has := range []struct {
		is    bool
		bytes int
	}{{allNormals, 12}, {anyUV, 8}, {anyColor, 4}} {
		if has.is {
			stride += has.bytes
		}
	}
	const faceBytes = 1 + 3*4
	head := h.Append(nil)
	data := make([]byte, len(head)+verts*stride+faces*faceBytes)
	copy(data, head)
	vertData := data[len(head) : len(head)+verts*stride]
	faceData := data[len(head)+verts*stride:]
	put := func(b []byte, vs []float64) []byte {
		for i, v := range vs {
			binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(float32(v)))
		}
		return b[4*len(vs):]
	}
	face := func(b []byte, base uint32, t [3]uint32, flip bool) {
		if flip {
			t[1], t[2] = t[2], t[1]
		}
		b[0] = 3
		for k, v := range t {
			binary.LittleEndian.PutUint32(b[1+4*k:], base+v)
		}
	}
	base := 0
	for i := range pieces {
		pc := &pieces[i]
		at := vertData[base*stride:]
		scenesculpt.ParallelChunks(len(pc.m.Positions), func(lo, hi int) {
			for v := lo; v < hi; v++ {
				pv := vertexOf(pc, v)
				b := put(at[v*stride:(v+1)*stride], pv.pos[:])
				if allNormals {
					b = put(b, pv.nrm[:])
				}
				if anyUV {
					b = put(b, pv.uv[:])
				}
				if anyColor {
					copy(b, pv.rgba[:])
				}
			}
		})
		if pc.all && len(pc.m.Indices) >= 3 {
			out, idx := faceData, pc.m.Indices
			scenesculpt.ParallelChunks(pc.tris, func(lo, hi int) {
				for t := lo; t < hi; t++ {
					face(out[t*faceBytes:(t+1)*faceBytes], uint32(base), [3]uint32{idx[3*t], idx[3*t+1], idx[3*t+2]}, pc.flip)
				}
			})
		} else {
			for t, tri := range plyTriangles(pc.m) {
				face(faceData[t*faceBytes:(t+1)*faceBytes], uint32(base), tri, pc.flip)
			}
		}
		faceData = faceData[pc.tris*faceBytes:]
		base += len(pc.m.Positions)
	}
	return data, faces, nil
}

// plyColors returns p's linear vertex colours, nil when it has none.
func plyColors(p *scenemodel.Part) []math3d.Vec4 {
	n := len(p.Mesh.Positions)
	if len(p.VertexColors) == n {
		return p.VertexColors
	}
	if len(p.Mesh.LinearColors) == n {
		return p.Mesh.LinearColors
	}
	return nil
}

// plyBase is the colour factor a material lends its vertices: its base colour, alpha 1 unless it blends or masks.
func plyBase(m scenemodel.Material) math3d.Vec4 {
	c := m.BaseColor
	if m.AlphaMode == render3d.AlphaOpaque {
		c.W = 1
	}
	return c
}

// plyTriangleCount is how many triangles plyTriangles returns, and whether those are all m has.
func plyTriangleCount(m render3d.Mesh) (n int, all bool) {
	if len(m.Indices) < 3 {
		return len(m.Positions) / 3, true
	}
	whole := len(m.Indices) / 3
	verts := uint32(len(m.Positions))
	for t := range whole {
		if i := m.Indices[3*t : 3*t+3]; i[0] < verts && i[1] < verts && i[2] < verts {
			n++
		}
	}
	return n, n == whole
}

// plyTriangles returns m's triangles as vertex indices, dropping those that name a vertex past it.
func plyTriangles(m render3d.Mesh) [][3]uint32 {
	n := len(m.Positions)
	var out [][3]uint32
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			t := [3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]}
			if !slices.ContainsFunc(t[:], func(v uint32) bool { return int(v) >= n }) {
				out = append(out, t)
			}
		}
		return out
	}
	for i := 0; i+2 < n; i += 3 {
		out = append(out, [3]uint32{uint32(i), uint32(i + 1), uint32(i + 2)})
	}
	return out
}
