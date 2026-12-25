// Package pointcache bakes the points a VFX particle system spawns from, as Unity VFX Graph's Point Cache Bake Tool and Houdini's point attribute textures do: points sampled on a mesh's surface, inside its volume or at its vertices, with their normals, vertex colours, UVs and base colour, written as Unity's .pcache or as point textures with a JSON sidecar. It backs kiln pcache.
package pointcache

import (
	"errors"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Material is the base colour a triangle draws with.
type Material struct {
	// BaseColor is the linear RGBA base colour factor.
	BaseColor [4]float64
	// Texture is the sRGB base colour image, multiplied into BaseColor at each point's UV, or nil for none.
	Texture image.Image
}

// Mesh is the triangles to sample in world space. Normals, Colors and UVs hold one value per position.
type Mesh struct {
	Positions [][3]float64
	// Normals are unit vertex normals; FromBuilt fills a part without them with smooth normals of its faces.
	Normals [][3]float64
	// Colors are linear RGBA vertex colours, white where the source has none.
	Colors [][4]float64
	// UVs are the first texture coordinates, with v down the image as glTF has it, zero where the source has none.
	UVs  [][2]float64
	Tris [][3]int32
	// TriMaterial is each triangle's index into Materials.
	TriMaterial []int32
	Materials   []Material
	// HasColors, HasUVs and HasTexture say whether any part of the source has vertex colours, UVs and a base colour texture.
	HasColors, HasUVs, HasTexture bool
}

// FromBuilt collects the visible triangles of a built scene or model in world space, posing skinned parts at their current pose. Triangles of zero area are dropped, and triangles under a mirroring transform are turned back so their faces keep looking outward.
func FromBuilt(b *scenemodel.Built) (*Mesh, error) {
	if b == nil {
		return nil, errors.New("pointcache: nil scene")
	}
	m := &Mesh{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		world := d.Node.WorldMatrix()
		normalMat := world
		if inv, ok := world.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		mirrored := world.Det() < 0
		var jm []math3d.Mat4
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := &p.Mesh
			n := len(src.Positions)
			if n == 0 {
				continue
			}
			pos := scenecore6.PartWorldPositions(d, pi, &jm)
			skinned := scenecore5.SkinnedPart(d, pi)
			base := int32(len(m.Positions))
			for v := range n {
				m.Positions = append(m.Positions, vec3(pos[v]))
			}
			hasNormals := len(src.Normals) == n
			for v := range n {
				if !hasNormals {
					m.Normals = append(m.Normals, [3]float64{})
					continue
				}
				var w math3d.Vec3
				if skinned {
					w = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformDir(src.Normals[v])
				} else {
					w = normalMat.TransformDir(src.Normals[v])
				}
				m.Normals = append(m.Normals, unit(vec3(w)))
			}
			for v := range n {
				c := [4]float64{1, 1, 1, 1}
				switch {
				case len(p.VertexColors) == n:
					c = vec4(p.VertexColors[v])
				case len(src.LinearColors) == n:
					c = vec4(src.LinearColors[v])
				case len(src.Colors) == n:
					x := uint32(src.Colors[v])
					c = [4]float64{SRGBToLinear(float64(uint8(x>>24)) / 255), SRGBToLinear(float64(uint8(x>>16)) / 255), SRGBToLinear(float64(uint8(x>>8)) / 255), float64(uint8(x)) / 255}
				}
				m.Colors = append(m.Colors, c)
			}
			m.HasColors = m.HasColors || len(p.VertexColors) == n || len(src.LinearColors) == n || len(src.Colors) == n
			uvs := sceneuvsets.Of(src, &p.Material, sceneuvsets.BaseColor)
			hasUVs := len(uvs) == n
			m.HasUVs = m.HasUVs || hasUVs
			for v := range n {
				if hasUVs {
					m.UVs = append(m.UVs, [2]float64{float64(uvs[v].X), float64(uvs[v].Y)})
				} else {
					m.UVs = append(m.UVs, [2]float64{})
				}
			}
			mat := Material{BaseColor: vec4(p.Material.BaseColor)}
			if t := p.Material.BaseColorTexture; t != nil && t.Image != nil && hasUVs {
				mat.Texture = t.Image
				m.HasTexture = true
			}
			mi := int32(len(m.Materials))
			m.Materials = append(m.Materials, mat)
			first := len(m.Tris)
			add := func(i0, i1, i2 int) {
				if i0 >= n || i1 >= n || i2 >= n {
					return
				}
				if mirrored && !skinned {
					i1, i2 = i2, i1
				}
				t := [3]int32{base + int32(i0), base + int32(i1), base + int32(i2)}
				if m.triArea(t) <= 0 {
					return
				}
				m.Tris = append(m.Tris, t)
				m.TriMaterial = append(m.TriMaterial, mi)
			}
			if len(src.Indices) >= 3 {
				for i := 0; i+2 < len(src.Indices); i += 3 {
					add(int(src.Indices[i]), int(src.Indices[i+1]), int(src.Indices[i+2]))
				}
			} else {
				for i := 0; i+2 < n; i += 3 {
					add(i, i+1, i+2)
				}
			}
			if !hasNormals {
				m.smoothNormals(first)
			}
		}
	}
	if len(m.Tris) == 0 {
		return nil, errors.New("pointcache: the model has no visible triangles")
	}
	return m, nil
}

// smoothNormals sets the normal of every vertex of the triangles from first on to the area-weighted mean of their face normals.
func (m *Mesh) smoothNormals(first int) {
	for _, t := range m.Tris[first:] {
		fn := m.faceCross(t)
		for _, v := range t {
			for a := range 3 {
				m.Normals[v][a] += fn[a]
			}
		}
	}
	for _, t := range m.Tris[first:] {
		for _, v := range t {
			m.Normals[v] = unit(m.Normals[v])
		}
	}
}

// faceCross is the cross product of triangle t's edges: its outward normal scaled by twice its area.
func (m *Mesh) faceCross(t [3]int32) [3]float64 {
	a, b, c := m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]]
	return cross(sub(b, a), sub(c, a))
}

func (m *Mesh) triArea(t [3]int32) float64 {
	return 0.5 * norm(m.faceCross(t))
}

// Area is the mesh's total surface area.
func (m *Mesh) Area() float64 {
	var s float64
	for _, t := range m.Tris {
		s += m.triArea(t)
	}
	return s
}

// Bounds returns the corners of the box around the triangles' vertices.
func (m *Mesh) Bounds() (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range m.Tris {
		for _, v := range t {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], m.Positions[v][a]), max(hi[a], m.Positions[v][a])
			}
		}
	}
	return lo, hi
}

// point evaluates every attribute of triangle ti at barycentric weights w.
func (m *Mesh) point(ti int, w [3]float64) (pos, nrm [3]float64, col [4]float64, uv [2]float64, albedo [4]float64) {
	t := m.Tris[ti]
	for k, v := range t {
		for a := range 3 {
			pos[a] += w[k] * m.Positions[v][a]
			nrm[a] += w[k] * m.Normals[v][a]
		}
		for a := range 4 {
			col[a] += w[k] * m.Colors[v][a]
		}
		uv[0] += w[k] * m.UVs[v][0]
		uv[1] += w[k] * m.UVs[v][1]
	}
	if norm(nrm) < 1e-9 {
		nrm = m.faceCross(t)
	}
	nrm = unit(nrm)
	albedo = m.albedo(ti, uv)
	return
}

// albedo is triangle ti's base colour factor times its texture at uv.
func (m *Mesh) albedo(ti int, uv [2]float64) [4]float64 {
	mat := m.Materials[m.TriMaterial[ti]]
	c := mat.BaseColor
	if mat.Texture != nil {
		t := SampleSRGB(mat.Texture, uv)
		for a := range 4 {
			c[a] *= t[a]
		}
	}
	return c
}

// SampleSRGB returns img's linear RGBA at uv, filtered bilinearly with the image repeating, decoding its sRGB colour channels to linear and keeping alpha as it is.
func SampleSRGB(img image.Image, uv [2]float64) [4]float64 {
	bb := img.Bounds()
	w, h := bb.Dx(), bb.Dy()
	if w <= 0 || h <= 0 {
		return [4]float64{1, 1, 1, 1}
	}
	x := uv[0]*float64(w) - 0.5
	y := uv[1]*float64(h) - 0.5
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	texel := func(ix, iy int) [4]float64 {
		ix = ((ix % w) + w) % w
		iy = ((iy % h) + h) % h
		r, g, b, a := img.At(bb.Min.X+ix, bb.Min.Y+iy).RGBA()
		if a == 0 {
			return [4]float64{}
		}
		// RGBA is premultiplied; undo it before decoding sRGB.
		fa := float64(a)
		return [4]float64{SRGBToLinear(float64(r) / fa), SRGBToLinear(float64(g) / fa), SRGBToLinear(float64(b) / fa), fa / 0xffff}
	}
	ix, iy := int(x0), int(y0)
	c00, c10, c01, c11 := texel(ix, iy), texel(ix+1, iy), texel(ix, iy+1), texel(ix+1, iy+1)
	var out [4]float64
	for a := range 4 {
		top := c00[a]*(1-fx) + c10[a]*fx
		bot := c01[a]*(1-fx) + c11[a]*fx
		out[a] = top*(1-fy) + bot*fy
	}
	return out
}

// SRGBToLinear decodes one sRGB channel in [0, 1].
func SRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func vec3(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
func vec4(v math3d.Vec4) [4]float64 {
	return [4]float64{float64(v.X), float64(v.Y), float64(v.Z), float64(v.W)}
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func dot(a, b [3]float64) float64    { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func norm(a [3]float64) float64      { return math.Sqrt(dot(a, a)) }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit(a [3]float64) [3]float64 {
	l := norm(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
