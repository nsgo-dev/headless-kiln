package cadcompile

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// perspectiveSilhouette is Silhouette through a perspective camera: each vertex projects through the pinhole with the camera's focal lengths and lens shift (scene.PerspectiveIntrinsics), and the nearest surface wins by its depth along Forward, interpolated as 1/depth, which is linear across the screen. A triangle reaching behind the camera is skipped, as a reference camera stands outside the model. Each depth is then turned into the distance along the pixel's ray.
func (a *CompiledAssembly) perspectiveSilhouette(cam *scene3d.Camera, w, h int, bits []bool, depth []float64, partIdx []int32) {
	pos := cadcore.Vec3{X: float64(cam.Pos.X), Y: float64(cam.Pos.Y), Z: float64(cam.Pos.Z)}
	rv, uv, fv := cam.Right(), cam.Up(), cam.Forward()
	right := cadcore.Vec3{X: float64(rv.X), Y: float64(rv.Y), Z: float64(rv.Z)}
	up := cadcore.Vec3{X: float64(uv.X), Y: float64(uv.Y), Z: float64(uv.Z)}
	fwd := cadcore.Vec3{X: float64(fv.X), Y: float64(fv.Y), Z: float64(fv.Z)}
	fx, fy, cx, cy := scenecore5.PerspectiveIntrinsics(cam, w, h)
	if !(fx > 0) || !(fy > 0) {
		return
	}
	minDepth := float64(cam.Projection.Near) * 1e-3
	type projVert struct {
		x, y, iz float64
		ok       bool
	}
	var proj []projVert
	zbuf := make([]float64, w*h)
	rasterTri := func(a0, a1, a2 projVert, pi int32) {
		if !a0.ok || !a1.ok || !a2.ok {
			return
		}
		area := (a1.x-a0.x)*(a2.y-a0.y) - (a1.y-a0.y)*(a2.x-a0.x)
		if math.Abs(area) < 1e-12 {
			return
		}
		minX := max(0, int(math.Floor(min(a0.x, a1.x, a2.x)-0.5)))
		maxX := min(w-1, int(math.Ceil(max(a0.x, a1.x, a2.x)-0.5)))
		minY := max(0, int(math.Floor(min(a0.y, a1.y, a2.y)-0.5)))
		maxY := min(h-1, int(math.Ceil(max(a0.y, a1.y, a2.y)-0.5)))
		if minX > maxX || minY > maxY {
			return
		}
		invArea := 1.0 / area
		for py := minY; py <= maxY; py++ {
			pcy := float64(py) + 0.5
			for px := minX; px <= maxX; px++ {
				pcx := float64(px) + 0.5
				w0 := ((a1.x-pcx)*(a2.y-pcy) - (a1.y-pcy)*(a2.x-pcx)) * invArea
				if w0 < -1e-9 {
					continue
				}
				w1 := ((a2.x-pcx)*(a0.y-pcy) - (a2.y-pcy)*(a0.x-pcx)) * invArea
				if w1 < -1e-9 {
					continue
				}
				w2 := 1.0 - w0 - w1
				if w2 < -1e-9 {
					continue
				}
				iz := w0*a0.iz + w1*a1.iz + w2*a2.iz
				if !(iz > 0) {
					continue
				}
				z := 1 / iz
				idx := py*w + px
				if !bits[idx] || z < zbuf[idx] {
					bits[idx] = true
					zbuf[idx] = z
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
			z := rel.Dot(fwd)
			if z <= minDepth {
				proj[vi] = projVert{}
				continue
			}
			proj[vi] = projVert{x: cx + fx*rel.Dot(right)/z, y: cy - fy*rel.Dot(up)/z, iz: 1 / z, ok: true}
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
	for py := range h {
		for px := range w {
			idx := py*w + px
			if !bits[idx] {
				continue
			}
			dx, dy := (float64(px)+0.5-cx)/fx, (cy-float64(py)-0.5)/fy
			depth[idx] = zbuf[idx] * math.Sqrt(1+dx*dx+dy*dy)
		}
	}
}
