package render

import (
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
)

// Each primary cone sample has its own allowance. A glass hit consumes one visit and partitions the remainder among its children, bounding the whole tree rather than just its depth.
const glassVisitBudget = 20

type sceneSample struct {
	point, direction, fallback math3d.Vec3
	remaining                  int
}
type sceneShader func(fpTri, float32, float32, sceneSample) (color.RGBA, float32)

// Tile workers share the immutable scene. Bounce counters are local to each ray.
type glassScene struct {
	faces    []cadcore.BVHTri
	indices  [][3]int
	vertices []fpVertex
	tree     *cadcore.TriBVH
	parts    []fpPartInfo
	toWorld  math3d.Mat4
	shade    sceneShader
}

// Size the large contiguous buffers once for ordinary meshes. Generated foliage can still grow them.
func (s *glassScene) reserve(b *scenemodel.Built, anime bool) {
	var vertices, faces int
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeVisible(d.Node) || anime && d.Shadow == render3d.ShadowOnly {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			if len(p.Mesh.Positions) < 3 {
				continue
			}
			vertices += len(p.Mesh.Positions)
			if len(p.Mesh.Indices) >= 3 {
				faces += len(p.Mesh.Indices) / 3
			} else {
				faces += len(p.Mesh.Positions) / 3
			}
		}
	}
	s.vertices = make([]fpVertex, 0, vertices)
	s.faces = make([]cadcore.BVHTri, 0, faces)
	s.indices = make([][3]int, 0, faces)
}

func (s *glassScene) add(points []math3d.Vec3, verts []fpVertex, indices []uint32, part int32, flip bool) {
	base := len(s.vertices)
	s.vertices = append(s.vertices, verts...)
	count := len(points)
	if len(indices) >= 3 {
		count = len(indices)
	}
	s.faces = slices.Grow(s.faces, count/3)
	s.indices = slices.Grow(s.indices, count/3)
	for i := 0; i+2 < count; i += 3 {
		ids := [3]int{i, i + 1, i + 2}
		if len(indices) >= 3 {
			for j := range ids {
				ids[j] = int(indices[i+j])
			}
			if uint(ids[0]) >= uint(len(points)) || uint(ids[1]) >= uint(len(points)) || uint(ids[2]) >= uint(len(points)) {
				continue
			}
		}
		if flip {
			ids[1], ids[2] = ids[2], ids[1]
		}
		tri := cadcore.BVHTri{Bounds: cadcore.EmptyBBox(), Index: int(part)}
		for j, k := range ids {
			tri.V[j] = glassPoint(points[k])
			tri.Bounds.Expand(tri.V[j])
			ids[j] += base
		}
		n := tri.V[1].Sub(tri.V[0]).Cross(tri.V[2].Sub(tri.V[0]))
		if n.LenSq() == 0 {
			continue
		}
		tri.Normal = n.Norm()
		s.faces = append(s.faces, tri)
		s.indices = append(s.indices, ids)
	}
}

func (s *glassScene) prepare(parts []fpPartInfo, toWorld math3d.Mat4, shade sceneShader) {
	s.parts, s.toWorld, s.shade = parts, toWorld, shade
	s.tree = cadcore.NewTriBVH(s.faces)
}

func (s *glassScene) trace(origin, dir, fallback math3d.Vec3, source int32, remaining int) (math3d.Vec3, bool) {
	if s == nil {
		return fallback, false
	}
	type layer struct {
		c     color.RGBA
		alpha float32
		mode  scenemodel.MaterialBlend
	}
	var stack []layer
	o, d := glassPoint(origin), glassPoint(dir)
	composite := fpComposite{rgb: [3]float64{float64(fallback.X), float64(fallback.Y), float64(fallback.Z)}, alpha: 1}
	found := false
	for near := 1e-5; ; {
		hit := s.tree.Raycast(o, d, near, math.Inf(1))
		if !hit.Hit {
			break
		}
		// Advance past masks and shared edges without skipping a thin layer farther away.
		near = math.Nextafter(hit.Dist, math.Inf(1))
		face := &s.faces[hit.TriIndex]
		// Ignore reconstruction error at the emitting surface, but keep distant sheets of the same mesh.
		if int32(face.Index) == source && hit.Dist < 1e-4*max(1, o.Len()) {
			continue
		}
		part := &s.parts[face.Index]
		back := hit.Normal.Dot(d) > 0
		if !part.doubleSided && back != part.cullFront {
			continue
		}
		a, b, c := face.V[0].Sub(hit.Point), face.V[1].Sub(hit.Point), face.V[2].Sub(hit.Point)
		area := b.Sub(a).Cross(c.Sub(a)).Dot(hit.Normal)
		if !(area > 0) {
			continue
		}
		u, v := float32(b.Cross(c).Dot(hit.Normal)/area), float32(c.Cross(a).Dot(hit.Normal)/area)
		ids := s.indices[hit.TriIndex]
		// Intersection weights already include perspective. Zero reciprocal W keeps them affine.
		t := fpTri{partIdx: int32(face.Index)}
		t.attributes(&s.vertices[ids[0]], &s.vertices[ids[1]], &s.vertices[ids[2]])
		if !part.covered(&t, u, v, 1-u-v) {
			continue
		}
		if t.nx0 == 0 && t.ny0 == 0 && t.nz0 == 0 {
			n := s.toWorld.TransformDir(glassVec(hit.Normal))
			t.nx0, t.ny0, t.nz0 = n.X, n.Y, n.Z
			t.nx1, t.ny1, t.nz1 = n.X, n.Y, n.Z
			t.nx2, t.ny2, t.nz2 = n.X, n.Y, n.Z
		}
		if back {
			t.nx0, t.ny0, t.nz0 = -t.nx0, -t.ny0, -t.nz0
			t.nx1, t.ny1, t.nz1 = -t.nx1, -t.ny1, -t.nz1
			t.nx2, t.ny2, t.nz2 = -t.nx2, -t.ny2, -t.nz2
		}
		children := 0
		if part.glass != nil {
			share := float32(1)
			if part.glass.alphaBlend {
				switch part.blend {
				case scenemodel.MaterialBlendNormal, scenemodel.MaterialBlendAdd:
					share = clamp01f32(part.alphaAt(&t, u, v, 1-u-v))
					if share == 0 {
						continue
					}
					if part.blend == scenemodel.MaterialBlendAdd {
						share *= .5
					}
				default:
					// Multiply and screen both depend on the destination even at zero alpha.
					share = .5
				}
			}
			if remaining == 0 {
				break
			}
			remaining--
			children = int(float32(remaining)*share + .5)
			remaining -= children
		}
		src, alpha := s.shade(t, u, v, sceneSample{point: glassVec(hit.Point), direction: dir, fallback: fallback, remaining: children})
		if !part.blended || part.glass != nil && !part.glass.alphaBlend || part.blend == scenemodel.MaterialBlendNormal && alpha >= 1 {
			composite.rgb = [3]float64{previewLinear[src.R], previewLinear[src.G], previewLinear[src.B]}
			found = true
			break
		}
		stack = append(stack, layer{src, alpha, part.blend})
	}
	for i := len(stack) - 1; i >= 0; i-- {
		l := stack[i]
		found = composite.blendVisible(l.c, l.alpha, l.mode) || found
	}
	return math3d.Vec3{X: float32(composite.rgb[0]), Y: float32(composite.rgb[1]), Z: float32(composite.rgb[2])}, found
}

// Match the screen filter's quadratic roughness response with a deterministic cone in view space.
func (s *glassScene) sample(origin, dir, fallback math3d.Vec3, roughness float32, source int32) (math3d.Vec3, bool) {
	if s == nil {
		return fallback, false
	}
	center, found := s.trace(origin, dir, fallback, source, glassVisitBudget)
	if roughness <= .08 {
		return center, found
	}
	axis := math3d.Vec3{Y: 1}
	if abs32(dir.Y) > .95 {
		axis = math3d.Vec3{X: 1}
	}
	radius := .4 * roughness * roughness
	u := dir.Cross(axis).Norm().Scale(radius)
	v := dir.Cross(u)
	sum := center.Scale(2)
	for _, offset := range [...]math3d.Vec3{u, v, u.Add(v).Scale(.45), u.Sub(v).Scale(.45)} {
		for _, ray := range [...]math3d.Vec3{dir.Add(offset), dir.Sub(offset)} {
			c, ok := s.trace(origin, ray.Norm(), fallback, source, glassVisitBudget)
			found = found || ok
			sum = sum.Add(c)
		}
	}
	if !found {
		return fallback, false
	}
	return sum.Scale(.1), true
}
