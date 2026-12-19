package renderlookdev

import (
	"image"
	"math"
	"runtime"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultShadowCatcherOpacity is the default maximum shadow alpha for -shadow-catcher.
const DefaultShadowCatcherOpacity = 0.65

// ShadowCatcherOptions configures the deterministic ground-plane shadow catcher pass.
type ShadowCatcherOptions struct {
	// Opacity caps the shadow alpha in (0, 1]; non-positive values use DefaultShadowCatcherOpacity.
	Opacity float32
	// FullW and FullH give the full frame dimensions when Region crops the render.
	FullW, FullH int
	// Region is the rendered sub-rectangle inside FullW x FullH; empty means the full frame.
	Region image.Rectangle
}

// ApplyShadowCatcher composites a Cycles-style invisible ground plane at the scene's bottom (bounds.Min.Y)
// underneath dst (*image.RGBA or *image.RGBA64). Lit ground pixels remain alpha=0, while pixels occluded
// from the key light or nearby geometry receive dark alpha-blended directional and contact shadows.
func ApplyShadowCatcher(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, opts ShadowCatcherOptions) {
	if dst == nil || b == nil || cam == nil {
		return
	}
	bounds := dst.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	fullW, fullH := opts.FullW, opts.FullH
	if fullW <= 0 || fullH <= 0 {
		fullW, fullH = w, h
	}
	region := opts.Region
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	opacity := float64(opts.Opacity)
	if opacity <= 0 {
		opacity = DefaultShadowCatcherOpacity
	}
	if opacity > 1 {
		opacity = 1
	}

	wb, ok := b.WorldBounds()
	if !ok {
		return
	}
	invVP, ok := cam.ViewProj().Inverse()
	if !ok {
		return
	}

	tris := collectShadowCatcherTris(b)
	if len(tris) == 0 {
		return
	}
	bvh := buildSCBVH(tris)

	groundY := wb.Min.Y
	size := wb.Size()
	diag := size.Len()
	if diag < 1e-4 {
		diag = 1
	}
	eps := max(float32(1e-4), diag*1e-4)
	margin := max(diag*2.5, float32(1.0))
	minX, maxX := wb.Min.X-margin, wb.Max.X+margin
	minZ, maxZ := wb.Min.Z-margin, wb.Max.Z+margin
	fadeBand := max(margin*0.2, float32(0.1))
	aoDist := max(float32(0.25), diag*0.45)

	keyDir := shadowCatcherKeyDir(b, wb.Center())
	sunRays := buildSoftSunRays(keyDir, 0.105)
	aoRays := buildHemisphereAORays()

	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)

	rgba8Img, isRGBA8 := dst.(*image.RGBA)
	rgba16Img, isRGBA16 := dst.(*image.RGBA64)
	if !isRGBA8 && !isRGBA16 {
		return
	}

	evalRow := func(y int) {
		py := offY + float32(y) + 0.5
		ndcY := 1 - (py/fh)*2
		for x := range w {
			var curA float64
			var off int
			if isRGBA8 {
				off = rgba8Img.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
				a := rgba8Img.Pix[off+3]
				if a == 255 {
					continue
				}
				curA = float64(a) / 255.0
			} else {
				off = rgba16Img.PixOffset(bounds.Min.X+x, bounds.Min.Y+y)
				a := uint16(rgba16Img.Pix[off+6])<<8 | uint16(rgba16Img.Pix[off+7])
				if a == 65535 {
					continue
				}
				curA = float64(a) / 65535.0
			}

			px := offX + float32(x) + 0.5
			ndcX := (px/fw)*2 - 1
			orig, dir, valid := unprojectPixelRay(invVP, ndcX, ndcY)
			if !valid || math.Abs(float64(dir.Y)) < 1e-6 {
				continue
			}
			tPlane := (groundY - orig.Y) / dir.Y
			if tPlane <= 0 {
				continue
			}
			hit := orig.Add(dir.Scale(tPlane))
			if hit.X < minX || hit.X > maxX || hit.Z < minZ || hit.Z > maxZ {
				continue
			}

			// Smoothly fade near the outer margin so shadows never clip abruptly.
			edgeDist := min(min(hit.X-minX, maxX-hit.X), min(hit.Z-minZ, maxZ-hit.Z))
			edgeFade := 1.0
			if edgeDist < fadeBand {
				t := float64(edgeDist / fadeBand)
				edgeFade = t * t * (3 - 2*t)
			}

			p := math3d.Vec3{X: hit.X, Y: groundY + eps, Z: hit.Z}

			// Directional soft shadow from key light.
			var dirHits int
			for i := range sunRays {
				if bvh.hitAny(p, sunRays[i], diag*8+10) {
					dirHits++
				}
			}
			dirOcc := float64(dirHits) / float64(len(sunRays))

			// Short-range hemisphere contact AO.
			var aoSum float64
			for i := range aoRays {
				if tHit, hit := bvh.hitClosest(p, aoRays[i], aoDist); hit {
					f := 1.0 - float64(tHit/aoDist)
					aoSum += f * f
				}
			}
			aoOcc := min(1.0, (aoSum/float64(len(aoRays)))*1.8)

			shadow := 1.0 - (1.0-0.68*dirOcc)*(1.0-0.55*aoOcc)
			sa := shadow * edgeFade * opacity
			if sa <= 1e-4 {
				continue
			}

			// Composite pure dark shadow (0, 0, 0, sa) underneath dst pixel.
			if isRGBA8 {
				if rgba8Img.Pix[off+3] == 0 {
					rgba8Img.Pix[off+0] = 0
					rgba8Img.Pix[off+1] = 0
					rgba8Img.Pix[off+2] = 0
					rgba8Img.Pix[off+3] = ClampByte(sa * 255)
				} else {
					outA := curA + sa*(1-curA)
					rgba8Img.Pix[off+3] = ClampByte(outA * 255)
				}
			} else {
				if curA == 0 {
					v := clampUint16(sa * 65535)
					rgba16Img.Pix[off+0], rgba16Img.Pix[off+1] = 0, 0
					rgba16Img.Pix[off+2], rgba16Img.Pix[off+3] = 0, 0
					rgba16Img.Pix[off+4], rgba16Img.Pix[off+5] = 0, 0
					rgba16Img.Pix[off+6], rgba16Img.Pix[off+7] = uint8(v>>8), uint8(v)
				} else {
					outA := curA + sa*(1-curA)
					v := clampUint16(outA * 65535)
					rgba16Img.Pix[off+6], rgba16Img.Pix[off+7] = uint8(v>>8), uint8(v)
				}
			}
		}
	}

	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	if workers == 1 || w*h < 4096 || h < 8 {
		for y := range h {
			evalRow(y)
		}
		return
	}
	if workers > h {
		workers = h
	}
	var wg sync.WaitGroup
	rowsPerWorker := (h + workers - 1) / workers
	for wi := range workers {
		y0 := wi * rowsPerWorker
		y1 := min(h, y0+rowsPerWorker)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(startY, endY int) {
			defer wg.Done()
			for y := startY; y < endY; y++ {
				evalRow(y)
			}
		}(y0, y1)
	}
	wg.Wait()
}

func clampUint16(v float64) uint16 {
	if v <= 0 {
		return 0
	}
	if v >= 65535 {
		return 65535
	}
	return uint16(math.Round(v))
}

func unprojectPixelRay(invVP math3d.Mat4, ndcX, ndcY float32) (orig, dir math3d.Vec3, ok bool) {
	n4 := invVP.MulVec4(math3d.Vec4{X: ndcX, Y: ndcY, Z: 0, W: 1})
	f4 := invVP.MulVec4(math3d.Vec4{X: ndcX, Y: ndcY, Z: 1, W: 1})
	if math.Abs(float64(n4.W)) < 1e-8 || math.Abs(float64(f4.W)) < 1e-8 {
		return math3d.Vec3{}, math3d.Vec3{}, false
	}
	pNear := math3d.Vec3{X: n4.X / n4.W, Y: n4.Y / n4.W, Z: n4.Z / n4.W}
	pFar := math3d.Vec3{X: f4.X / f4.W, Y: f4.Y / f4.W, Z: f4.Z / f4.W}
	d := pFar.Sub(pNear)
	if d.LenSq() < 1e-12 {
		return math3d.Vec3{}, math3d.Vec3{}, false
	}
	return pNear, d.Norm(), true
}

func shadowCatcherKeyDir(b *scenemodel.Built, center math3d.Vec3) math3d.Vec3 {
	if key, _, _ := b.ShadowLights(); key != nil {
		toLight := key.Direction.Norm().Scale(-1)
		if toLight.Y > 0.08 {
			return toLight
		}
	}
	var bestDir math3d.Vec3
	bestWeight := float32(-1)
	for _, l := range b.Lights {
		if l == nil || l.Node == nil || !NodeVisible(l.Node) {
			continue
		}
		wm := l.Node.WorldMatrix()
		var toLight math3d.Vec3
		switch l.Doc.Kind {
		case sceneformat.LightDirectional:
			fwd := wm.TransformDir(math3d.Vec3{Z: -1})
			if fwd.LenSq() < 1e-10 {
				continue
			}
			toLight = fwd.Norm().Scale(-1)
		case sceneformat.LightPoint, sceneformat.LightSpot, sceneformat.LightArea:
			pos := wm.TransformPoint(math3d.Vec3{})
			d := pos.Sub(center)
			if d.LenSq() < 1e-10 {
				continue
			}
			toLight = d.Norm()
		default:
			continue
		}
		if toLight.Y <= 0.08 {
			continue
		}
		weight := float32(1)
		if l.Doc.Intensity != nil && *l.Doc.Intensity > 0 {
			weight = *l.Doc.Intensity
		}
		if l.Doc.Kind == sceneformat.LightDirectional {
			weight *= 2
		}
		if weight > bestWeight {
			bestWeight = weight
			bestDir = toLight
		}
	}
	if bestWeight > 0 {
		return bestDir
	}
	return math3d.Vec3{X: 0.45, Y: 0.85, Z: 0.35}.Norm()
}

func buildSoftSunRays(keyDir math3d.Vec3, tanHalfAngle float32) [9]math3d.Vec3 {
	up := math3d.Vec3{Y: 1}
	if math.Abs(float64(keyDir.Y)) > 0.95 {
		up = math3d.Vec3{X: 1}
	}
	tU := up.Cross(keyDir).Norm()
	tV := keyDir.Cross(tU).Norm()

	var rays [9]math3d.Vec3
	rays[0] = keyDir
	const goldenAngle = 2.39996322972865332
	for i := range 8 {
		r := float32(math.Sqrt((float64(i)+0.5)/8.0)) * tanHalfAngle
		ang := float64(i) * goldenAngle
		dx := float32(math.Cos(ang)) * r
		dy := float32(math.Sin(ang)) * r
		d := keyDir.Add(tU.Scale(dx)).Add(tV.Scale(dy)).Norm()
		if d.Y < 0.02 {
			d.Y = 0.02
			d = d.Norm()
		}
		rays[i+1] = d
	}
	return rays
}

func buildHemisphereAORays() [8]math3d.Vec3 {
	var rays [8]math3d.Vec3
	const goldenAngle = 2.39996322972865332
	for i := range 8 {
		// Cosine-weighted stratified elevation in (0.25, 0.94) so rays hug ground crevices and overhead silhouette.
		u := (float64(i) + 0.5) / 8.0
		y := math.Sqrt(0.15 + 0.80*u)
		r := math.Sqrt(max(0, 1-y*y))
		ang := float64(i) * goldenAngle
		rays[i] = math3d.Vec3{
			X: float32(math.Cos(ang) * r),
			Y: float32(y),
			Z: float32(math.Sin(ang) * r),
		}.Norm()
	}
	return rays
}

type scTri struct {
	v0, e1, e2 math3d.Vec3
	min, max   math3d.Vec3
	cx, cy, cz float32
}

type scBVHNode struct {
	min, max     math3d.Vec3
	left, right  int32
	start, count int32
}

type scBVH struct {
	tris  []scTri
	nodes []scBVHNode
}

func collectShadowCatcherTris(b *scenemodel.Built) []scTri {
	var tris []scTri
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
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
				var idx [3]int
				if indexed {
					idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
				} else {
					idx = [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
				}
				if idx[0] >= len(m.Positions) || idx[1] >= len(m.Positions) || idx[2] >= len(m.Positions) {
					continue
				}
				p0 := wm.TransformPoint(m.Positions[idx[0]])
				p1 := wm.TransformPoint(m.Positions[idx[1]])
				p2 := wm.TransformPoint(m.Positions[idx[2]])
				e1 := p1.Sub(p0)
				e2 := p2.Sub(p0)
				if e1.Cross(e2).LenSq() < 1e-12 {
					continue
				}
				tMin := math3d.Vec3{
					X: min(p0.X, min(p1.X, p2.X)),
					Y: min(p0.Y, min(p1.Y, p2.Y)),
					Z: min(p0.Z, min(p1.Z, p2.Z)),
				}
				tMax := math3d.Vec3{
					X: max(p0.X, max(p1.X, p2.X)),
					Y: max(p0.Y, max(p1.Y, p2.Y)),
					Z: max(p0.Z, max(p1.Z, p2.Z)),
				}
				tris = append(tris, scTri{
					v0:  p0,
					e1:  e1,
					e2:  e2,
					min: tMin,
					max: tMax,
					cx:  (tMin.X + tMax.X) * 0.5,
					cy:  (tMin.Y + tMax.Y) * 0.5,
					cz:  (tMin.Z + tMax.Z) * 0.5,
				})
			}
		}
	}
	return tris
}

func buildSCBVH(tris []scTri) *scBVH {
	b := &scBVH{
		tris:  tris,
		nodes: make([]scBVHNode, 0, len(tris)*2),
	}
	b.buildNode(0, len(tris))
	return b
}

func (b *scBVH) buildNode(start, end int) int32 {
	nodeIdx := int32(len(b.nodes))
	b.nodes = append(b.nodes, scBVHNode{})

	bMin := b.tris[start].min
	bMax := b.tris[start].max
	cMin := math3d.Vec3{X: b.tris[start].cx, Y: b.tris[start].cy, Z: b.tris[start].cz}
	cMax := cMin
	for i := start + 1; i < end; i++ {
		t := &b.tris[i]
		bMin.X, bMin.Y, bMin.Z = min(bMin.X, t.min.X), min(bMin.Y, t.min.Y), min(bMin.Z, t.min.Z)
		bMax.X, bMax.Y, bMax.Z = max(bMax.X, t.max.X), max(bMax.Y, t.max.Y), max(bMax.Z, t.max.Z)
		cMin.X, cMin.Y, cMin.Z = min(cMin.X, t.cx), min(cMin.Y, t.cy), min(cMin.Z, t.cz)
		cMax.X, cMax.Y, cMax.Z = max(cMax.X, t.cx), max(cMax.Y, t.cy), max(cMax.Z, t.cz)
	}

	count := end - start
	if count <= 4 {
		b.nodes[nodeIdx] = scBVHNode{min: bMin, max: bMax, left: -1, right: -1, start: int32(start), count: int32(count)}
		return nodeIdx
	}

	extX := cMax.X - cMin.X
	extY := cMax.Y - cMin.Y
	extZ := cMax.Z - cMin.Z
	axis := 0
	if extY > extX && extY >= extZ {
		axis = 1
	} else if extZ > extX && extZ > extY {
		axis = 2
	}
	var pivot float32
	switch axis {
	case 0:
		pivot = (cMin.X + cMax.X) * 0.5
	case 1:
		pivot = (cMin.Y + cMax.Y) * 0.5
	default:
		pivot = (cMin.Z + cMax.Z) * 0.5
	}

	mid := start
	for i := start; i < end; i++ {
		var c float32
		switch axis {
		case 0:
			c = b.tris[i].cx
		case 1:
			c = b.tris[i].cy
		default:
			c = b.tris[i].cz
		}
		if c < pivot {
			b.tris[mid], b.tris[i] = b.tris[i], b.tris[mid]
			mid++
		}
	}
	if mid == start || mid == end {
		mid = start + count/2
	}

	left := b.buildNode(start, mid)
	right := b.buildNode(mid, end)
	b.nodes[nodeIdx] = scBVHNode{min: bMin, max: bMax, left: left, right: right}
	return nodeIdx
}

func (b *scBVH) hitAny(orig, dir math3d.Vec3, maxT float32) bool {
	if len(b.nodes) == 0 {
		return false
	}
	invDir := safeInvDir(dir)
	var stack [64]int32
	sp := 1
	stack[0] = 0
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !rayHitsAABB(orig, invDir, n.min, n.max, maxT) {
			continue
		}
		if n.count > 0 {
			end := n.start + n.count
			for i := n.start; i < end; i++ {
				if _, ok := rayHitsTri(orig, dir, &b.tris[i], maxT); ok {
					return true
				}
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp] = n.left
			stack[sp+1] = n.right
			sp += 2
		}
	}
	return false
}

func (b *scBVH) hitClosest(orig, dir math3d.Vec3, maxT float32) (float32, bool) {
	if len(b.nodes) == 0 {
		return 0, false
	}
	invDir := safeInvDir(dir)
	best := maxT
	hit := false
	var stack [64]int32
	sp := 1
	stack[0] = 0
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !rayHitsAABB(orig, invDir, n.min, n.max, best) {
			continue
		}
		if n.count > 0 {
			end := n.start + n.count
			for i := n.start; i < end; i++ {
				if t, ok := rayHitsTri(orig, dir, &b.tris[i], best); ok {
					best = t
					hit = true
				}
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp] = n.left
			stack[sp+1] = n.right
			sp += 2
		}
	}
	return best, hit
}

// safeInvDir returns 1/d per axis, infinite on an axis d runs parallel to, which rayHitsAABB tests apart.
func safeInvDir(d math3d.Vec3) math3d.Vec3 {
	inv := func(v float32) float32 {
		if math.Abs(float64(v)) < 1e-12 {
			return float32(math.Inf(1))
		}
		return 1 / v
	}
	return math3d.Vec3{X: inv(d.X), Y: inv(d.Y), Z: inv(d.Z)}
}

// rayHitsAABB reports whether the ray orig + t*dir, with invDir from safeInvDir, meets the box for some t in [0, maxT), touching included. An axis the ray runs parallel to (an infinite invDir) bounds no t when orig lies in its slab, faces included, and misses otherwise: the slab formula there would keep only one side of an origin on a face.
func rayHitsAABB(orig, invDir, bMin, bMax math3d.Vec3, maxT float32) bool {
	tMin, tMax := float32(math.Inf(-1)), float32(math.Inf(1))
	ok := true
	tMin, tMax, ok = scSlab(orig.X, invDir.X, bMin.X, bMax.X, tMin, tMax, ok)
	tMin, tMax, ok = scSlab(orig.Y, invDir.Y, bMin.Y, bMax.Y, tMin, tMax, ok)
	tMin, tMax, ok = scSlab(orig.Z, invDir.Z, bMin.Z, bMax.Z, tMin, tMax, ok)
	return ok && tMax >= max(float32(0), tMin) && tMin < maxT
}

// scSlab narrows [tMin, tMax] to where the ray, at o with reciprocal direction inv on one axis, lies within [lo, hi] on it; ok turns false when it never does.
func scSlab(o, inv, lo, hi, tMin, tMax float32, ok bool) (float32, float32, bool) {
	if math.IsInf(float64(inv), 0) {
		return tMin, tMax, ok && o >= lo && o <= hi
	}
	t1, t2 := (lo-o)*inv, (hi-o)*inv
	return max(tMin, min(t1, t2)), min(tMax, max(t1, t2)), ok
}

func rayHitsTri(orig, dir math3d.Vec3, tri *scTri, maxT float32) (float32, bool) {
	pvec := dir.Cross(tri.e2)
	det := tri.e1.Dot(pvec)
	if math.Abs(float64(det)) < 1e-8 {
		return 0, false
	}
	invDet := 1 / det
	tvec := orig.Sub(tri.v0)
	u := tvec.Dot(pvec) * invDet
	if u < 0 || u > 1 {
		return 0, false
	}
	qvec := tvec.Cross(tri.e1)
	v := dir.Dot(qvec) * invDet
	if v < 0 || u+v > 1 {
		return 0, false
	}
	t := tri.e2.Dot(qvec) * invDet
	if t <= 0 || t >= maxT {
		return 0, false
	}
	return t, true
}
