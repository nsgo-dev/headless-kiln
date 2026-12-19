package cadcompile

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// AABB returns the assembly's world-space bounding box as a math3d.AABB.
func (a *CompiledAssembly) AABB() math3d.AABB {
	if a == nil || a.Bounds.IsEmpty() {
		return math3d.AABB{}
	}
	return math3d.AABB{
		Min: math3d.Vec3{X: float32(a.Bounds.Min.X), Y: float32(a.Bounds.Min.Y), Z: float32(a.Bounds.Min.Z)},
		Max: math3d.Vec3{X: float32(a.Bounds.Max.X), Y: float32(a.Bounds.Max.Y), Z: float32(a.Bounds.Max.Z)},
	}
}

// Silhouette rasterizes the assembly's exact silhouette into a w x h grid
// using cam's float64 basis (matching scene.PixelRay). It returns:
//   - bits: foreground mask (len w*h)
//   - depth: distance along the pixel's ray (scene.PixelRay) to the nearest hit surface, or NaN on background
//   - partIdx: index into a.Parts of the nearest hit part at each pixel, or -1 on background
//
// The rasterizer is pure Go, double-precision, and deterministic across platforms.
func (a *CompiledAssembly) Silhouette(cam *scene3d.Camera, w, h int) (bits []bool, depth []float64, partIdx []int32) {
	n := w * h
	bits = make([]bool, n)
	depth = make([]float64, n)
	partIdx = make([]int32, n)
	nan := math.NaN()
	for i := range n {
		depth[i] = nan
		partIdx[i] = -1
	}
	if a == nil || cam == nil || w <= 0 || h <= 0 {
		return bits, depth, partIdx
	}
	if cam.Projection.Kind != scene3d.ProjectionOrthographic {
		a.perspectiveSilhouette(cam, w, h, bits, depth, partIdx)
		return bits, depth, partIdx
	}

	pos := cadcore.Vec3{X: float64(cam.Pos.X), Y: float64(cam.Pos.Y), Z: float64(cam.Pos.Z)}
	rightV := cam.Right()
	upV := cam.Up()
	fwdV := cam.Forward()
	right := cadcore.Vec3{X: float64(rightV.X), Y: float64(rightV.Y), Z: float64(rightV.Z)}
	up := cadcore.Vec3{X: float64(upV.X), Y: float64(upV.Y), Z: float64(upV.Z)}
	fwd := cadcore.Vec3{X: float64(fwdV.X), Y: float64(fwdV.Y), Z: float64(fwdV.Z)}

	ph := float64(cam.Projection.OrthoHeight) / float64(h)
	pw := float64(cam.Projection.OrthoHeight) * float64(cam.Projection.Aspect) / float64(w)
	if !(pw > 0) || !(ph > 0) {
		return bits, depth, partIdx
	}
	invPW := 1.0 / pw
	invPH := 1.0 / ph
	halfW := float64(w) * 0.5
	halfH := float64(h) * 0.5

	type projVert struct {
		x, y, t float64
	}
	var proj []projVert

	rasterTri := func(a0, a1, a2 projVert, pi int32) {
		area := (a1.x-a0.x)*(a2.y-a0.y) - (a1.y-a0.y)*(a2.x-a0.x)
		if math.Abs(area) < 1e-12 {
			return
		}
		minX := max(0, int(math.Floor(min(a0.x, a1.x, a2.x)-0.5)))
		maxX := min(w-1, int(math.Ceil(max(a0.x, a1.x, a2.x)-0.5)))
		if minX > maxX {
			return
		}
		minY := max(0, int(math.Floor(min(a0.y, a1.y, a2.y)-0.5)))
		maxY := min(h-1, int(math.Ceil(max(a0.y, a1.y, a2.y)-0.5)))
		if minY > maxY {
			return
		}
		invArea := 1.0 / area
		for py := minY; py <= maxY; py++ {
			cy := float64(py) + 0.5
			row := py * w
			for px := minX; px <= maxX; px++ {
				cx := float64(px) + 0.5
				w0 := ((a1.x-cx)*(a2.y-cy) - (a1.y-cy)*(a2.x-cx)) * invArea
				if w0 < -1e-9 {
					continue
				}
				w1 := ((a2.x-cx)*(a0.y-cy) - (a2.y-cy)*(a0.x-cx)) * invArea
				if w1 < -1e-9 {
					continue
				}
				w2 := 1.0 - w0 - w1
				if w2 < -1e-9 {
					continue
				}
				t := w0*a0.t + w1*a1.t + w2*a2.t
				if t < 0 {
					continue
				}
				idx := row + px
				if !bits[idx] || t < depth[idx] {
					bits[idx] = true
					depth[idx] = t
					partIdx[idx] = pi
				}
			}
		}
	}

	for pi, cp := range a.Parts {
		if cp.Mesh == nil || len(cp.Mesh.Verts) == 0 || len(cp.Mesh.Faces) == 0 {
			continue
		}
		if cap(proj) < len(cp.Mesh.Verts) {
			proj = make([]projVert, len(cp.Mesh.Verts))
		} else {
			proj = proj[:len(cp.Mesh.Verts)]
		}
		for vi, v := range cp.Mesh.Verts {
			rel := v.Sub(pos)
			proj[vi] = projVert{
				x: rel.Dot(right)*invPW + halfW,
				y: halfH - rel.Dot(up)*invPH,
				t: rel.Dot(fwd),
			}
		}
		pidx := int32(pi)
		for _, f := range cp.Mesh.Faces {
			fv := f.Verts
			switch len(fv) {
			case 0, 1, 2:
				continue
			case 3:
				rasterTri(proj[fv[0]], proj[fv[1]], proj[fv[2]], pidx)
			case 4:
				rasterTri(proj[fv[0]], proj[fv[1]], proj[fv[2]], pidx)
				rasterTri(proj[fv[0]], proj[fv[2]], proj[fv[3]], pidx)
			default:
				for _, tri := range cp.Mesh.TriangulateFace(fv) {
					rasterTri(proj[tri[0]], proj[tri[1]], proj[tri[2]], pidx)
				}
			}
		}
	}

	return bits, depth, partIdx
}
