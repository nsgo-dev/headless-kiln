package sceneexportmesh

import (
	"bytes"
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
	var verts []plyVertex
	var faces [][3]uint32
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, pt := range parts {
		d, p := pt.d, pt.p
		m := p.Mesh
		wm := d.Node.WorldMatrix()
		if rm, ok := scenecore.SkinnedRestMesh(d, p, jms); ok {
			m, wm = rm, math3d.Mat4Identity()
		}
		nMat := scenecore1.NormalMatrix3(wm)
		flip := scenecore1.Mat3Det(wm) < 0
		base := uint32(len(verts))
		colors := plyColors(p)
		factor := plyBase(p.Material)
		n := len(m.Positions)
		for v := range n {
			pv := plyVertex{pos: frame.FilePoint(wm.TransformPoint(m.Positions[v]))}
			if allNormals {
				wn := scenecore1.MulMat3Vec3(nMat, m.Normals[v])
				// A unit normal is kept as it is, so a file read back and written again keeps its bytes.
				if l := wn.LenSq(); l > 1e-12 && math.Abs(float64(l)-1) > 1e-6 {
					wn = wn.Norm()
				}
				pv.nrm = frame.FileDir(wn)
			}
			if anyUV && len(m.UVs) == n {
				// PLY puts t = 0 at the bottom of the image, glTF puts v = 0 at the top.
				pv.uv = [2]float64{float64(m.UVs[v].X), 1 - float64(m.UVs[v].Y)}
			}
			if anyColor {
				c := factor
				if colors != nil && v < len(colors) {
					c = math3d.Vec4{X: c.X * colors[v].X, Y: c.Y * colors[v].Y, Z: c.Z * colors[v].Z, W: c.W * colors[v].W}
				}
				pv.rgba = [4]uint8{
					scenesculpt.LinearToSRGBByte(float64(c.X)), scenesculpt.LinearToSRGBByte(float64(c.Y)), scenesculpt.LinearToSRGBByte(float64(c.Z)),
					uint8(math.Round(math.Max(0, math.Min(1, float64(c.W))) * 255)),
				}
			}
			verts = append(verts, pv)
		}
		for _, t := range plyTriangles(m) {
			if flip {
				t[1], t[2] = t[2], t[1]
			}
			faces = append(faces, [3]uint32{base + t[0], base + t[1], base + t[2]})
		}
	}
	if len(faces) == 0 {
		return nil, 0, errors.New("scene has no visible triangles to export")
	}
	format := ply.BinaryLittleEndian
	if opts.PLYASCII {
		format = ply.ASCII
	}
	vertex := ply.Element{Name: "vertex", Count: len(verts), Props: []ply.Property{{Name: "x", Type: ply.Float32}, {Name: "y", Type: ply.Float32}, {Name: "z", Type: ply.Float32}}}
	if allNormals {
		vertex.Props = append(vertex.Props, ply.Property{Name: "nx", Type: ply.Float32}, ply.Property{Name: "ny", Type: ply.Float32}, ply.Property{Name: "nz", Type: ply.Float32})
	}
	if anyUV {
		vertex.Props = append(vertex.Props, ply.Property{Name: "s", Type: ply.Float32}, ply.Property{Name: "t", Type: ply.Float32})
	}
	if anyColor {
		vertex.Props = append(vertex.Props, ply.Property{Name: "red", Type: ply.Uint8}, ply.Property{Name: "green", Type: ply.Uint8}, ply.Property{Name: "blue", Type: ply.Uint8}, ply.Property{Name: "alpha", Type: ply.Uint8})
	}
	face := ply.Element{Name: "face", Count: len(faces), Props: []ply.Property{{Name: "vertex_indices", Type: ply.Uint32, CountType: ply.Uint8}}}
	h := ply.Header{Format: format, Comments: []string{"Exported by kiln"}, Elements: []ply.Element{vertex, face}}
	var buf bytes.Buffer
	err = ply.Write(&buf, h, func(e *ply.Element, i int, row *ply.Row) {
		if e.Name == "face" {
			f := faces[i]
			row.Lists[0] = append(row.Lists[0][:0], float64(f[0]), float64(f[1]), float64(f[2]))
			return
		}
		v := verts[i]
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
	return buf.Bytes(), len(faces), nil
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
