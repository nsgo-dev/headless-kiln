package rendercore

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Keep the complete posed surface in view space, including faces removed by clipping or backface culling. All tile workers share this read-only hierarchy.
type GlassShell struct {
	tree    *cadcore.TriBVH
	faces   []cadcore.BVHTri
	normals [][3]cadcore.Vec3
	epsilon float64
}

func GlassPoint(p math3d.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
}

func GlassVec(p cadcore.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)}
}

func NewGlassShell(points, normals []math3d.Vec3, indices []uint32) *GlassShell {
	count := len(points) / 3
	if len(indices) >= 3 {
		count = len(indices) / 3
	}
	if count < 4 {
		return nil
	}
	mesh := cadcore.PolyMesh{Verts: make([]cadcore.Vec3, len(points)), Faces: make([]cadcore.Face, count)}
	for i, p := range points {
		mesh.Verts[i] = GlassPoint(p)
	}
	corners := make([]int, 3*count)
	for i := range corners {
		j := i
		if len(indices) >= 3 {
			j = int(indices[i])
		}
		if j < 0 || j >= len(points) {
			return nil
		}
		corners[i] = j
	}
	for i := range mesh.Faces {
		mesh.Faces[i].Verts = corners[3*i : 3*i+3]
	}
	topology := mesh.CheckTopology()
	if !topology.Watertight || topology.Volume == 0 {
		return nil
	}
	shell := &GlassShell{faces: make([]cadcore.BVHTri, count), epsilon: mesh.Bounds().Size().Len() * 1e-6}
	if len(normals) == len(points) {
		shell.normals = make([][3]cadcore.Vec3, count)
	}
	for i, face := range mesh.Faces {
		tri := &shell.faces[i]
		tri.Bounds = cadcore.EmptyBBox()
		for k, index := range face.Verts {
			tri.V[k] = mesh.Verts[index]
			tri.Bounds.Expand(tri.V[k])
			if shell.normals != nil {
				shell.normals[i][k] = GlassPoint(normals[index])
			}
		}
		tri.Normal = tri.V[1].Sub(tri.V[0]).Cross(tri.V[2].Sub(tri.V[0])).Norm()
		if topology.Volume < 0 {
			tri.Normal = tri.Normal.Neg()
		}
	}
	shell.tree = cadcore.NewTriBVH(shell.faces)
	if math.Abs(shell.tree.WindingNumber(cadcore.Vec3{})) > .5 {
		return nil
	}
	return shell
}

func (s *GlassShell) exitNormal(hit cadcore.RayHit) cadcore.Vec3 {
	if s.normals == nil {
		return hit.Normal
	}
	tri := s.faces[hit.TriIndex]
	n := s.normals[hit.TriIndex]
	a, b, c := tri.V[0].Sub(hit.Point), tri.V[1].Sub(hit.Point), tri.V[2].Sub(hit.Point)
	// Signed subtriangle areas give barycentric weights. Normalization cancels the common denominator.
	normal := n[0].Scale(b.Cross(c).Dot(hit.Normal)).Add(n[1].Scale(c.Cross(a).Dot(hit.Normal))).Add(n[2].Scale(a.Cross(b).Dot(hit.Normal)))
	if normal.LenSq() == 0 {
		return hit.Normal
	}
	if normal.Dot(hit.Normal) < 0 {
		normal = normal.Neg()
	}
	return normal.Norm()
}

// Follow the interior ray until it leaves the material. A trapped ray has no transmitted contribution in this bounded preview.
func (s *GlassShell) Trace(pos, dir math3d.Vec3, ior float32) (point, out math3d.Vec3, path float32, ok bool) {
	origin, d := GlassPoint(pos), GlassPoint(dir).Norm()
	eta := float64(ior)
	for bounce := 0; bounce <= 4; bounce++ {
		hit := s.tree.Raycast(origin, d, s.epsilon, math.Inf(1))
		if !hit.Hit {
			// After total internal reflection an ambiguous edge cannot be treated as a transmitting slab.
			ok = bounce > 0
			return
		}
		// Reconstructed depth can put the entry point a few ulps outside the front face.
		if bounce == 0 && hit.Normal.Dot(d) < 0 {
			hit = s.tree.Raycast(hit.Point, d, s.epsilon, math.Inf(1))
			if !hit.Hit {
				return
			}
		}
		path += float32(hit.Dist)
		n := s.exitNormal(hit)
		if d.Dot(n) <= 0 {
			n = hit.Normal
		}
		cos := min(1., d.Dot(n))
		if cos <= 0 {
			ok = bounce > 0
			return
		}
		k := 1 - eta*eta*(1-cos*cos)
		if k >= 0 {
			exit := d.Scale(eta).Add(n.Scale(math.Sqrt(k) - eta*cos))
			return GlassVec(hit.Point), GlassVec(exit), path, true
		}
		origin = hit.Point
		d = d.Sub(n.Scale(2 * cos))
	}
	return math3d.Vec3{}, math3d.Vec3{}, path, true
}
