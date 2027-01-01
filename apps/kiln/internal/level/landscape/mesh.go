package landscape

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// Object is a model made for a landscape.
type Object struct {
	Name                string // the file it goes in
	Scene               *sceneclothedit1.Scene
	Vertices, Triangles int
}

// surface is geometry in one material.
type surface struct {
	pos, nrm []math3d.Vec3
	uv       []math3d.Vec2
	col      []math3d.Vec4
	idx      []uint32
	mat      scenemodel.Material
}

func v3(p Vec) math3d.Vec3 { return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])} }

func vec(p math3d.Vec3) Vec { return Vec{float64(p.X), float64(p.Y), float64(p.Z)} }

// add appends a vertex and returns its index.
func (s *surface) add(p, n Vec, u, v float64) uint32 {
	s.pos = append(s.pos, v3(p))
	s.nrm = append(s.nrm, v3(n))
	s.uv = append(s.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return uint32(len(s.pos) - 1)
}

// tint gives the vertices added since the last call a colour that multiplies the image.
func (s *surface) tint(c Vec, a float64) {
	for len(s.col) < len(s.pos) {
		s.col = append(s.col, math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(a)})
	}
}

func (s *surface) quad(a, b, c, d uint32) { s.idx = append(s.idx, a, b, c, a, c, d) }

func (s *surface) mesh() (render3d.Mesh, error) {
	m := render3d.Mesh{Positions: s.pos, Normals: s.nrm, UVs: s.uv, Indices: s.idx, LinearColors: s.col}
	if s.mat.NormalTexture != nil {
		if err := scenemesh.GltfTangents(&m); err != nil {
			return m, fmt.Errorf("%s: %w", s.mat.Name, err)
		}
	}
	return m, nil
}

// object makes surfaces one model called name. Those whose materials have one name share it.
func object(name string, surfaces ...*surface) (Object, error) {
	o := Object{Name: name + ".glb"}
	root, node := scene3d.NewNode("main"), scene3d.NewNode(name)
	if err := root.AddChild(node); err != nil {
		return o, err
	}
	d := &scenemodel.Drawable{Node: node, Object: name}
	names := map[uint32]string{}
	for _, s := range surfaces {
		if len(s.idx) == 0 {
			continue
		}
		m, err := s.mesh()
		if err != nil {
			return o, err
		}
		id := uint32(len(d.Parts))
		mat := id
		for i, p := range d.Parts {
			if p.Material.Name == s.mat.Name {
				mat = uint32(i)
				break
			}
		}
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: m, MeshID: id, MaterialID: mat, Material: s.mat, VertexColors: m.LinearColors})
		names[mat] = s.mat.Name
		o.Vertices += len(m.Positions)
		o.Triangles += len(m.Indices) / 3
	}
	o.Scene = &sceneclothedit1.Scene{Path: name + ".glb", MaterialNames: names, Built: &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: len(names),
	}}
	return o, nil
}

// picture is an opaque image as a texture that is written as JPEG, a tenth of the size of a PNG of the same ground.
func picture(name string, img *image.NRGBA, quality int, sampler render3d.SamplerOptions) (*scenemodel.Texture, error) {
	var b bytes.Buffer
	// The encoder has a fast path for RGBA, and an opaque NRGBA has the same bytes.
	rgba := &image.RGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}
	if err := jpeg.Encode(&b, rgba, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &scenemodel.Texture{Name: name, Image: img, Sampler: sampler, Mipmaps: true, Encoded: &scenemodel.EncodedImage{Bytes: b.Bytes(), MimeType: "image/jpeg"}}, nil
}

// plain is a material without images.
func plain(name string, c Vec, rough float64) scenemodel.Material {
	return scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}, Roughness: float32(rough)}
}

var white = Vec{1, 1, 1}

// srgbTable is the sRGB byte of a linear value from 0 to 1 in 4096 steps, which is much faster than a power for every texel of a large ground.
var srgbTable = func() (t [4097]uint8) {
	for i := range t {
		c := float64(i) / 4096
		if c <= 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		t[i] = uint8(math.Round(c * 255))
	}
	return t
}()

func setColor(img *image.NRGBA, x, y int, c Vec) {
	i := img.PixOffset(x, y)
	for k := range 3 {
		img.Pix[i+k] = srgbTable[int(Clamp(c[k], 0, 1)*4096+0.5)]
	}
	img.Pix[i+3] = 255
}

func setNormal(img *image.NRGBA, x, y int, n Vec) {
	i := img.PixOffset(x, y)
	for k := range 3 {
		img.Pix[i+k] = uint8(math.Round(Clamp(n[k]/2+0.5, 0, 1) * 255))
	}
	img.Pix[i+3] = 255
}

// frame is the tangent space of a point of a mesh.
type frame struct{ n, t, b Vec }

func frameOf(m *render3d.Mesh, i int) frame {
	n, t := vec(m.Normals[i]), m.Tangents[i]
	tv := Vec{float64(t.X), float64(t.Y), float64(t.Z)}
	return frame{n, tv, Scale(Cross(n, tv), float64(t.W))}
}

// framesOf is the tangent space of every point of a mesh.
func framesOf(m *render3d.Mesh) []frame {
	fs := make([]frame, len(m.Positions))
	rows(len(fs)/4096+1, func(c int) {
		for i := c * 4096; i < min((c+1)*4096, len(fs)); i++ {
			fs[i] = frameOf(m, i)
		}
	})
	return fs
}

// into expresses a direction of the model in a tangent space, interpolated between four corners of a cell.
func into(a, b, c, d *frame, u, v float64, n Vec) Vec {
	// Unit, with the product arm64 does not fuse named, so that flat ground is flat to the last bit.
	at := func(a, b, c, d *Vec) Vec {
		m := Lerp(Lerp(*a, *b, u), Lerp(*c, *d, u), v)
		if l := math.Sqrt(m[0]*m[0] + float64(m[1]*m[1]) + m[2]*m[2]); l > 1e-12 {
			return Scale(m, 1/l)
		}
		return Vec{0, 1, 0}
	}
	return Unit(Vec{Dot(n, at(&a.t, &b.t, &c.t, &d.t)), Dot(n, at(&a.b, &b.b, &c.b, &d.b)), Dot(n, at(&a.n, &b.n, &c.n, &d.n))})
}

// tangents gives a mesh the tangents a normal map is baked and shaded with.
func tangents(m *render3d.Mesh) error { return scenemesh.GltfTangents(m) }
