package scenemesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Deviation is how far a decimated surface lies from the one it was decimated from, both ways: points of each surface measured to the other. Max is the largest distance over those points, in metres: a sampled estimate of the symmetric Hausdorff distance: the true distance can only be as large or larger. The decimated side is sampled at every corner, edge midpoint and centre, where cutting across a concavity leaves it farthest from the source; the source side at the corners and centre of each triangle, where the detail decimation cut away lies.
type Deviation struct {
	Max  float64 `json:"max"`
	Mean float64 `json:"mean"`
	// MaxPercent is Max as a percentage of the source's bounding box diagonal.
	MaxPercent float64 `json:"maxPercent"`
}

// deviationSamples caps the points sampled from each surface, taken at an even stride over its triangles.
const deviationSamples = 2_000_000

// RestSurface is a capture of b's visible triangles at rest in world space, to measure how a later change of b moved them.
type RestSurface struct {
	Tris [][3][3]float64 `json:"-" yaml:"-" xml:"-"`
	// Seen are the triangles a change is measured from; empty means all of Tris. Those left out lie hidden inside the model, where leaving them out moves nothing anyone sees.
	Seen [][3][3]float64 `json:"-" yaml:"-" xml:"-"`
	bvh  *scenecore7.SurfaceBVH
	diag float64
}

// CaptureSurface captures the visible triangles of b at rest in world space.
func CaptureSurface(b *scenemodel.Built) *RestSurface {
	s := &RestSurface{Tris: RestWorldTriangles(b)}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, t := range s.Tris {
		for _, p := range t {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
			}
		}
	}
	if len(s.Tris) > 0 {
		s.diag = scenecore4.Vec3Len(scenecore3.Sub3(hi, lo))
	}
	return s
}

// Triangles counts the captured triangles.
func (s *RestSurface) Triangles() int { return len(s.Tris) }

// Deviation measures b against the capture, after mapping the capture through to, the similarity the modifiers applied since (MeshProcessReport.Transform), so a centred or rescaled model is measured in its new place. It is zero when either surface is empty.
func (s *RestSurface) Deviation(b *scenemodel.Built, to math3d.Mat4) Deviation {
	src, seen := s.Tris, s.Seen
	scale := 1.0
	if to != math3d.Mat4Identity() {
		move := func(tris [][3][3]float64) [][3][3]float64 {
			out := make([][3][3]float64, len(tris))
			for i, t := range tris {
				for k, p := range t {
					q := to.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
					out[i][k] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
				}
			}
			return out
		}
		src, seen = move(src), move(seen)
		scale = float64(to.Mat3().MulVec3(math3d.Vec3{X: 1}).Len())
	}
	dst := RestWorldTriangles(b)
	if len(src) == 0 || len(dst) == 0 {
		return Deviation{}
	}
	srcBVH := s.bvh
	switch {
	case to != math3d.Mat4Identity():
		srcBVH = scenecore8.NewSurfaceBVH(src)
	case srcBVH == nil:
		s.bvh = scenecore8.NewSurfaceBVH(src)
		srcBVH = s.bvh
	}
	dstBVH := scenecore8.NewSurfaceBVH(dst)
	var sum float64
	var n int
	var worst float64
	measure := func(from [][3][3]float64, onto *scenecore7.SurfaceBVH, dense bool) {
		pts := samplePoints(from, dense)
		for _, p := range pts {
			_, d := onto.Closest(p, nil)
			sum += d
			n++
			worst = math.Max(worst, d)
		}
	}
	measure(dst, srcBVH, true)
	if len(seen) == 0 {
		seen = src
	}
	measure(seen, dstBVH, false)
	dev := Deviation{Max: worst, Mean: sum / float64(n)}
	if diag := s.diag * scale; diag > 0 {
		dev.MaxPercent = 100 * worst / diag
	}
	return dev
}

// samplePoints returns the corners and centre of each of tris, and with dense their edge midpoints too, at an even stride when that makes more than deviationSamples points.
func samplePoints(tris [][3][3]float64, dense bool) [][3]float64 {
	per := 4
	if dense {
		per = 7
	}
	stride := max(1, (per*len(tris)+deviationSamples-1)/deviationSamples)
	out := make([][3]float64, 0, per*((len(tris)+stride-1)/stride))
	mid := func(a, b [3]float64) [3]float64 {
		return [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2}
	}
	for i := 0; i < len(tris); i += stride {
		t := tris[i]
		var c [3]float64
		for a := range 3 {
			c[a] = (t[0][a] + t[1][a] + t[2][a]) / 3
		}
		out = append(out, t[0], t[1], t[2], c)
		if dense {
			out = append(out, mid(t[0], t[1]), mid(t[1], t[2]), mid(t[2], t[0]))
		}
	}
	return out
}

// restWorldTriangles returns the triangles of b's visible parts at their rest world positions.
func RestWorldTriangles(b *scenemodel.Built) [][3][3]float64 {
	var out [][3][3]float64
	for _, p := range RestPartTriangles(b) {
		out = append(out, p.Tris...)
	}
	return out
}

// PartTriangles are the triangles of one part of a drawable at their rest world positions.
type PartTriangles struct {
	Drawable *scenemodel.Drawable
	Part     *scenemodel.Part
	Tris     [][3][3]float64
}

// RestPartTriangles returns the triangles of each of b's visible parts at their rest world positions, one entry per part in order.
func RestPartTriangles(b *scenemodel.Built) []PartTriangles {
	var out []PartTriangles
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			at := scenecore5.RestVertexMatrices(d, p, jms)
			pos := make([][3]float64, len(p.Mesh.Positions))
			for v, lp := range p.Mesh.Positions {
				w := at(v).TransformPoint(lp)
				pos[v] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}
			pt := PartTriangles{Drawable: d, Part: p}
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				pt.Tris = append(pt.Tris, [3][3]float64{pos[i0], pos[i1], pos[i2]})
			})
			out = append(out, pt)
		}
	}
	return out
}

// TopBounds returns the rest world bounds of the visible vertices of b in the top frac of its height, such as the head of an upright character for frac 1/7.
func TopBounds(b *scenemodel.Built, frac float32) (math3d.AABB, bool) {
	box, ok := RestWorldBounds(b)
	if !ok {
		return math3d.AABB{}, false
	}
	cut := box.Max.Y - frac*(box.Max.Y-box.Min.Y)
	top := math3d.AABB{Min: math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}, Max: math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}}
	found := false
	ForEachRestWorldVertex(b, func(_ *scenemodel.Drawable, _, _ int, wp math3d.Vec3, _ math3d.Mat4) {
		if wp.Y < cut {
			return
		}
		found = true
		top.Min = math3d.Vec3{X: min(top.Min.X, wp.X), Y: min(top.Min.Y, wp.Y), Z: min(top.Min.Z, wp.Z)}
		top.Max = math3d.Vec3{X: max(top.Max.X, wp.X), Y: max(top.Max.Y, wp.Y), Z: max(top.Max.Z, wp.Z)}
	})
	return top, found
}
