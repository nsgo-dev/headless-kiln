package render

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// Debug shading modes for texel density and GPU overdraw inspection.
const (
	// ShadingTexelDensity renders a per-triangle texel-density heatmap (px/m relative to target).
	ShadingTexelDensity = "texel-density"
	// ShadingOverdraw renders a depth-less triangle overdraw heatmap (triangles covering each pixel).
	ShadingOverdraw = "overdraw"

	// DefaultTargetTexelDensity is the default target texel density in pixels per metre.
	DefaultTargetTexelDensity float32 = 512
	// DefaultTexelDensityTexSize is the default fallback texture size in pixels when a material has no basecolor texture.
	DefaultTexelDensityTexSize = 1024
)

// TexelDensityStats summarizes per-triangle texel density (px/m) across visible geometry.
type TexelDensityStats struct {
	Min            float64 `json:"min"`
	Max            float64 `json:"max"`
	Mean           float64 `json:"mean"`
	Median         float64 `json:"median"`
	UnderBudgetPct float64 `json:"underBudgetPct"`
	OnTargetPct    float64 `json:"onTargetPct"`
	OverBudgetPct  float64 `json:"overBudgetPct"`
}

// OverdrawStats summarizes per-pixel triangle overdraw across covered pixels in the rendered frame.
type OverdrawStats struct {
	MaxOverdraw      int     `json:"maxOverdraw"`
	MeanOverdraw     float64 `json:"meanOverdraw"`
	OverdrawPct4Plus float64 `json:"overdrawPct4Plus"`
}

// RenderTexelDensity rasterizes every visible mesh triangle and shades it by its per-triangle texel density
// TD = sqrt(A_uv * texW * texH / A_3d) (px/m) relative to targetTD, lightly modulated by view-space N·L so 3D form stays readable.
// Each part uses its material's basecolor texture dimensions when present, else fallbackTexSize x fallbackTexSize.
// Triangles with missing or zero-area UVs are shaded magenta.
func RenderTexelDensity(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, targetTD float32, fallbackTexSize int) (*image.RGBA, TexelDensityStats, bool) {
	if targetTD <= 0 {
		targetTD = DefaultTargetTexelDensity
	}
	if fallbackTexSize <= 0 {
		fallbackTexSize = DefaultTexelDensityTexSize
	}
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := rgba8(ClearColor)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, TexelDensityStats{}, true
	}

	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	vp := cam.ViewProj()
	camRight := cam.Right().Norm()
	camUp := cam.Up().Norm()
	camBack := cam.Forward().Scale(-1).Norm()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	const nearEps = float32(1e-4)

	target := float64(targetTD)
	var (
		tds        []float64
		totalTris  int
		underCount int
		onCount    int
		overCount  int
		drewAny    bool
	)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := lookdevNormalMatrix(wm)
		mvp := vp.Mul(wm)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := p.Mesh
			if len(m.Positions) < 3 {
				continue
			}
			texW, texH := float64(fallbackTexSize), float64(fallbackTexSize)
			if t := p.Material.BaseColorTexture; t != nil && t.Image != nil && !t.Image.Bounds().Empty() {
				bnd := t.Image.Bounds()
				texW, texH = float64(bnd.Dx()), float64(bnd.Dy())
			}
			texPixels := texW * texH
			hasUV := len(m.UVs) == len(m.Positions)
			hasNorm := len(m.Normals) == len(m.Positions)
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
				var tri [3]clipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					pos := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(pos)
					tri[k].clip = mvp.MulVec4(pos.Vec4(1))
					tri[k].pos = wp[k]
				}
				faceN, ok := triNormal(wp[0], wp[1], wp[2])
				if !ok {
					continue
				}
				faceN = faceN.Norm()

				// Exact double-precision world-space triangle area.
				e1x, e1y, e1z := float64(wp[1].X-wp[0].X), float64(wp[1].Y-wp[0].Y), float64(wp[1].Z-wp[0].Z)
				e2x, e2y, e2z := float64(wp[2].X-wp[0].X), float64(wp[2].Y-wp[0].Y), float64(wp[2].Z-wp[0].Z)
				cx := e1y*e2z - e1z*e2y
				cy := e1z*e2x - e1x*e2z
				cz := e1x*e2y - e1y*e2x
				a3d := 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
				if a3d <= 1e-18 {
					continue
				}

				var (
					td        float64
					missingUV = true
				)
				if hasUV {
					uv0, uv1, uv2 := m.UVs[idx[0]], m.UVs[idx[1]], m.UVs[idx[2]]
					du1, dv1 := float64(uv1.X-uv0.X), float64(uv1.Y-uv0.Y)
					du2, dv2 := float64(uv2.X-uv0.X), float64(uv2.Y-uv0.Y)
					aUV := 0.5 * math.Abs(du1*dv2-dv1*du2)
					if aUV > 1e-12 {
						td = math.Sqrt(aUV * texPixels / a3d)
						missingUV = false
					}
				}

				totalTris++
				if missingUV {
					underCount++
				} else {
					tds = append(tds, td)
					logRatio := math.Log2(td / target)
					switch {
					case logRatio < -0.5:
						underCount++
					case logRatio > 0.5:
						overCount++
					default:
						onCount++
					}
				}

				for k := range 3 {
					if hasNorm {
						wn := mulNormMat(nMat, m.Normals[idx[k]])
						if wn.LenSq() > 1e-12 {
							tri[k].norm = wn.Norm()
						} else {
							tri[k].norm = faceN
						}
					} else {
						tri[k].norm = faceN
					}
				}
				if tri[0].clip.W <= nearEps && tri[1].clip.W <= nearEps && tri[2].clip.W <= nearEps {
					continue
				}
				poly := clipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				baseCol := texelDensityColor(td, target, missingUV)
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeLookdev(out, zbuf, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1], nil, func(_, _ int, _, n math3d.Vec3, _ math3d.Vec2, _ math3d.Vec3) color.RGBA {
						vn := math3d.Vec3{
							X: n.Dot(camRight),
							Y: n.Dot(camUp),
							Z: n.Dot(camBack),
						}
						if vn.LenSq() > 1e-12 {
							vn = vn.Norm()
						}
						return shadeTexelHeatmap(vn, baseCol)
					}) {
						drewAny = true
					}
				}
			}
		}
	}

	stats := computeTexelDensityStats(tds, totalTris, underCount, onCount, overCount)
	return out, stats, !drewAny
}

func computeTexelDensityStats(tds []float64, totalTris, underCount, onCount, overCount int) TexelDensityStats {
	var st TexelDensityStats
	if totalTris > 0 {
		inv := 100.0 / float64(totalTris)
		st.UnderBudgetPct = float64(underCount) * inv
		st.OnTargetPct = float64(onCount) * inv
		st.OverBudgetPct = float64(overCount) * inv
	}
	if len(tds) == 0 {
		return st
	}
	slices.Sort(tds)
	st.Min = tds[0]
	st.Max = tds[len(tds)-1]
	var sum float64
	for _, v := range tds {
		sum += v
	}
	st.Mean = sum / float64(len(tds))
	mid := len(tds) / 2
	if len(tds)%2 == 1 {
		st.Median = tds[mid]
	} else {
		st.Median = 0.5 * (tds[mid-1] + tds[mid])
	}
	return st
}

// texelDensityColor maps log2(td / targetTD) to the game-art texel-density heatmap ramp:
// <= -2 (0.25x): deep blue, -1 (0.5x): cyan, 0 (1.0x): vibrant green, +1 (2.0x): yellow, >= +2 (4.0x): red.
// Missing or zero-area UVs map to magenta.
func texelDensityColor(td, targetTD float64, missingUV bool) [3]uint8 {
	if missingUV || td <= 0 || targetTD <= 0 {
		return [3]uint8{255, 0, 220}
	}
	stops := [5][3]float64{
		{24, 56, 220},  // -2: deep blue (<= 0.25x)
		{24, 210, 235}, // -1: cyan (0.5x)
		{40, 220, 72},  //  0: vibrant green (1.0x)
		{245, 224, 36}, // +1: yellow (2.0x)
		{235, 36, 36},  // +2: red (>= 4.0x)
	}
	v := math.Log2(td / targetTD)
	if v <= -2 {
		return [3]uint8{uint8(stops[0][0]), uint8(stops[0][1]), uint8(stops[0][2])}
	}
	if v >= 2 {
		return [3]uint8{uint8(stops[4][0]), uint8(stops[4][1]), uint8(stops[4][2])}
	}
	scaled := v + 2 // [0, 4)
	i := int(math.Floor(scaled))
	if i < 0 {
		i = 0
	} else if i > 3 {
		i = 3
	}
	t := scaled - float64(i)
	a, b := stops[i], stops[i+1]
	return [3]uint8{
		clampByte(a[0] + (b[0]-a[0])*t),
		clampByte(a[1] + (b[1]-a[1])*t),
		clampByte(a[2] + (b[2]-a[2])*t),
	}
}

// shadeTexelHeatmap modulates a heatmap RGB colour lightly by view-space wrapped N·L so 3D form stays readable.
func shadeTexelHeatmap(vn math3d.Vec3, c [3]uint8) color.RGBA {
	nx, ny, nz := float64(vn.X), float64(vn.Y), math.Abs(float64(vn.Z))
	key := math.Max(0, (nx*0.48+ny*0.62+nz*0.62+0.25)/1.25)
	l := math.Min(1, 0.55+0.45*key)
	return color.RGBA{
		R: clampByte(float64(c[0]) * l),
		G: clampByte(float64(c[1]) * l),
		B: clampByte(float64(c[2]) * l),
		A: 255,
	}
}

// RenderOverdraw rasterizes every visible mesh triangle without depth-rejection, counting how many
// triangles cover each screen pixel, and maps the per-pixel overdraw count to a debug heatmap.
func RenderOverdraw(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) (*image.RGBA, OverdrawStats, bool) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = 0, 0, 0, 255
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, OverdrawStats{}, true
	}

	counts := make([]int, w*h)
	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	const nearEps = float32(1e-4)
	drewAny := false

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		mvp := vp.Mul(wm)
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
				var tri [3]clipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					pos := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(pos)
					tri[k].clip = mvp.MulVec4(pos.Vec4(1))
				}
				if _, ok := triNormal(wp[0], wp[1], wp[2]); !ok {
					continue
				}
				if tri[0].clip.W <= nearEps && tri[1].clip.W <= nearEps && tri[2].clip.W <= nearEps {
					continue
				}
				poly := clipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeOverdraw(counts, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1]) {
						drewAny = true
					}
				}
			}
		}
	}

	var (
		maxOD     int
		sumOD     int64
		covered   int
		over4Plus int
	)
	for i, c := range counts {
		col := overdrawColor(c)
		off := i * 4
		out.Pix[off+0], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3] = col.R, col.G, col.B, col.A
		if c > 0 {
			covered++
			sumOD += int64(c)
			if c > maxOD {
				maxOD = c
			}
			if c >= 4 {
				over4Plus++
			}
		}
	}

	var stats OverdrawStats
	if covered > 0 {
		stats.MaxOverdraw = maxOD
		stats.MeanOverdraw = float64(sumOD) / float64(covered)
		stats.OverdrawPct4Plus = 100.0 * float64(over4Plus) / float64(covered)
	}
	return out, stats, !drewAny
}

func isTopLeftEdge(ax, ay, bx, by int64) bool {
	return (ay == by && bx > ax) || by < ay
}

// rasterizeOverdraw increments counts for every pixel covered by the screen-space triangle (no depth test),
// using 28.4 fixed-point integer edge evaluation and the top-left fill rule so adjacent triangles sharing
// an edge neither leave cracks nor double-count shared pixels.
func rasterizeOverdraw(
	counts []int,
	w, h int,
	fw, fh, offX, offY float32,
	v0, v1, v2 clipVertex,
) bool {
	invW0, invW1, invW2 := 1/v0.clip.W, 1/v1.clip.W, 1/v2.clip.W
	x0, y0, z0 := (v0.clip.X*invW0+1)*0.5*fw-offX, (1-v0.clip.Y*invW0)*0.5*fh-offY, v0.clip.Z*invW0
	x1, y1, z1 := (v1.clip.X*invW1+1)*0.5*fw-offX, (1-v1.clip.Y*invW1)*0.5*fh-offY, v1.clip.Z*invW1
	x2, y2, z2 := (v2.clip.X*invW2+1)*0.5*fw-offX, (1-v2.clip.Y*invW2)*0.5*fh-offY, v2.clip.Z*invW2

	const sub = 16.0
	sx0, sy0 := int64(math.Round(float64(x0)*sub)), int64(math.Round(float64(y0)*sub))
	sx1, sy1 := int64(math.Round(float64(x1)*sub)), int64(math.Round(float64(y1)*sub))
	sx2, sy2 := int64(math.Round(float64(x2)*sub)), int64(math.Round(float64(y2)*sub))

	area := (sx1-sx0)*(sy2-sy0) - (sy1-sy0)*(sx2-sx0)
	if area == 0 {
		return false
	}
	if area < 0 {
		sx1, sy1, z1, sx2, sy2, z2 = sx2, sy2, z2, sx1, sy1, z1
		area = -area
	}
	invArea := 1.0 / float64(area)
	minX := max(0, int(min(sx0, min(sx1, sx2))>>4))
	maxX := min(w-1, int((max(sx0, max(sx1, sx2))+15)>>4))
	minY := max(0, int(min(sy0, min(sy1, sy2))>>4))
	maxY := min(h-1, int((max(sy0, max(sy1, sy2))+15)>>4))
	if minX > maxX || minY > maxY {
		return false
	}

	tl01 := isTopLeftEdge(sx0, sy0, sx1, sy1)
	tl12 := isTopLeftEdge(sx1, sy1, sx2, sy2)
	tl20 := isTopLeftEdge(sx2, sy2, sx0, sy0)

	drew := false
	for y := minY; y <= maxY; y++ {
		py := int64(y)*16 + 8
		rowOff := y * w
		for x := minX; x <= maxX; x++ {
			px := int64(x)*16 + 8
			e01 := (sx1-sx0)*(py-sy0) - (sy1-sy0)*(px-sx0)
			if e01 < 0 || (e01 == 0 && !tl01) {
				continue
			}
			e12 := (sx2-sx1)*(py-sy1) - (sy2-sy1)*(px-sx1)
			if e12 < 0 || (e12 == 0 && !tl12) {
				continue
			}
			e20 := (sx0-sx2)*(py-sy2) - (sy0-sy2)*(px-sx2)
			if e20 < 0 || (e20 == 0 && !tl20) {
				continue
			}
			w0 := float64(e12) * invArea
			w1 := float64(e20) * invArea
			w2 := 1.0 - w0 - w1
			z := w0*float64(z0) + w1*float64(z1) + w2*float64(z2)
			if z < 0 || z > 1 {
				continue
			}
			counts[rowOff+x]++
			drew = true
		}
	}
	return drew
}

// overdrawColor maps a per-pixel triangle coverage count to the overdraw debug palette:
// 0 -> black, 1 -> dark blue, 2 -> teal, 3 -> green, 4..6 -> yellow/orange, 7 -> red-orange, 8+ -> bright red to white.
func overdrawColor(count int) color.RGBA {
	switch {
	case count <= 0:
		return color.RGBA{0, 0, 0, 255}
	case count == 1:
		return color.RGBA{18, 42, 130, 255}
	case count == 2:
		return color.RGBA{20, 148, 168, 255}
	case count == 3:
		return color.RGBA{44, 200, 76, 255}
	case count == 4:
		return color.RGBA{235, 220, 40, 255}
	case count == 5:
		return color.RGBA{245, 162, 32, 255}
	case count == 6:
		return color.RGBA{245, 102, 24, 255}
	case count == 7:
		return color.RGBA{238, 48, 32, 255}
	case count == 8:
		return color.RGBA{245, 32, 32, 255}
	default:
		t := math.Min(1, float64(count-8)/8.0)
		return color.RGBA{
			R: clampByte(245 + (255-245)*t),
			G: clampByte(32 + (255-32)*t),
			B: clampByte(32 + (255-32)*t),
			A: 255,
		}
	}
}
