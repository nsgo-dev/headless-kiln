package renderlookdev

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// MatCap preset names accepted by -matcap.
const (
	MatcapClay   = "clay"
	MatcapPearl  = "pearl"
	MatcapChrome = "chrome"
	MatcapNormal = "normal"
)

// IsMatcapPreset reports whether name is empty or one of the built-in MatCap presets (case-insensitive).
func IsMatcapPreset(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", MatcapClay, MatcapPearl, MatcapChrome, MatcapNormal:
		return true
	default:
		return false
	}
}

// ValidateMatcap returns an error if name is neither a supported MatCap preset nor a readable PNG/JPEG sphere-map image file (empty defaults to clay).
func ValidateMatcap(name string) error {
	if IsMatcapPreset(name) {
		return nil
	}
	if _, err := LoadMatcapTexture(strings.TrimSpace(name)); err != nil {
		if filepath.Ext(name) == "" {
			return diag.Usagef("matcap must be clay, pearl, chrome, normal or a PNG or JPEG image file, got %q", name)
		}
		return fmt.Errorf("matcap must be clay, pearl, chrome, normal or a readable PNG/JPEG image file, got %q: %w", name, err)
	}
	return nil
}

// matcapTexture holds a decoded sphere-mapped MatCap image in straight 8-bit NRGBA for bilinear sampling.
type MatcapTexture struct {
	w, h int
	pix  []uint8
}

func LoadMatcapTexture(path string) (*MatcapTexture, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("empty image %dx%d", w, h)
	}
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(nrgba, nrgba.Bounds(), src, b.Min, draw.Src)
	return &MatcapTexture{w: w, h: h, pix: nrgba.Pix}, nil
}

// sample bilinearly samples the sphere-mapped MatCap texture by view-space normal (u = nx*0.5+0.5, v = 0.5-ny*0.5).
func (t *MatcapTexture) Sample(vn math3d.Vec3) color.RGBA {
	u := math.Max(0, math.Min(1, float64(vn.X)*0.5+0.5))
	v := math.Max(0, math.Min(1, 0.5-float64(vn.Y)*0.5))
	fx := u * float64(t.w-1)
	fy := v * float64(t.h-1)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := min(x0+1, t.w-1)
	y1 := min(y0+1, t.h-1)
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	i00 := (y0*t.w + x0) * 4
	i10 := (y0*t.w + x1) * 4
	i01 := (y1*t.w + x0) * 4
	i11 := (y1*t.w + x1) * 4
	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty
	r := w00*float64(t.pix[i00+0]) + w10*float64(t.pix[i10+0]) + w01*float64(t.pix[i01+0]) + w11*float64(t.pix[i11+0])
	g := w00*float64(t.pix[i00+1]) + w10*float64(t.pix[i10+1]) + w01*float64(t.pix[i01+1]) + w11*float64(t.pix[i11+1])
	bl := w00*float64(t.pix[i00+2]) + w10*float64(t.pix[i10+2]) + w01*float64(t.pix[i01+2]) + w11*float64(t.pix[i11+2])
	return color.RGBA{R: ClampByte(r), G: ClampByte(g), B: ClampByte(bl), A: 255}
}

// clipVertex holds clip-space position plus attributes carried through near-plane clipping.
type ClipVertex struct {
	Clip math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Pos  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Norm math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv   math3d.Vec2
	// Uv2 is a second coordinate pair, read only by the passes of a part whose maps read different UV sets.
	Uv2 math3d.Vec2
	// tan is the world-space tangent, W its handedness, read only when the part draws a normal map.
	tan math3d.Vec4
	// col is a colour interpolated across the triangle, read only by RenderSkinWeights.
	col math3d.Vec3
	// nextPos is the world-space position at t+dt (or t-dt), read only when rendering the velocity AOV pass.
	NextPos math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

func ClipNearPlaneVerts(tri [3]ClipVertex, nearEps float32) []ClipVertex {
	in := tri[:]
	out := make([]ClipVertex, 0, 4)
	for i := range in {
		a := in[i]
		b := in[(i+1)%len(in)]
		aIn := a.Clip.W > nearEps
		bIn := b.Clip.W > nearEps
		if aIn {
			out = append(out, a)
		}
		if aIn != bIn {
			t := (nearEps - a.Clip.W) / (b.Clip.W - a.Clip.W)
			out = append(out, lerpClipVertex(a, b, t))
		}
	}
	return out
}

func lerpClipVertex(a, b ClipVertex, t float32) ClipVertex {
	u := 1 - t
	return ClipVertex{
		Clip: math3d.Vec4{
			X: a.Clip.X*u + b.Clip.X*t,
			Y: a.Clip.Y*u + b.Clip.Y*t,
			Z: a.Clip.Z*u + b.Clip.Z*t,
			W: a.Clip.W*u + b.Clip.W*t,
		},
		Pos:     a.Pos.Scale(u).Add(b.Pos.Scale(t)),
		Norm:    a.Norm.Scale(u).Add(b.Norm.Scale(t)),
		Uv:      math3d.Vec2{X: a.Uv.X*u + b.Uv.X*t, Y: a.Uv.Y*u + b.Uv.Y*t},
		Uv2:     math3d.Vec2{X: a.Uv2.X*u + b.Uv2.X*t, Y: a.Uv2.Y*u + b.Uv2.Y*t},
		tan:     math3d.Vec4{X: a.tan.X*u + b.tan.X*t, Y: a.tan.Y*u + b.tan.Y*t, Z: a.tan.Z*u + b.tan.Z*t, W: a.tan.W*u + b.tan.W*t},
		col:     a.col.Scale(u).Add(b.col.Scale(t)),
		NextPos: a.NextPos.Scale(u).Add(b.NextPos.Scale(t)),
	}
}

func LookdevNormalMatrix(m math3d.Mat4) [9]float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	c00, c01, c02 := e*i-f*h, -(d*i - f*g), d*h-e*g
	c10, c11, c12 := -(b*i - c*h), a*i-c*g, -(a*h - b*g)
	c20, c21, c22 := b*f-c*e, -(a*f - c*d), a*e-b*d
	det := a*c00 + b*c01 + c*c02
	if math.Abs(float64(det)) < 1e-12 {
		return [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	inv := 1 / det
	return [9]float32{
		c00 * inv, c01 * inv, c02 * inv,
		c10 * inv, c11 * inv, c12 * inv,
		c20 * inv, c21 * inv, c22 * inv,
	}
}

func MulNormMat(m [9]float32, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[1]*v.Y + m[2]*v.Z,
		Y: m[3]*v.X + m[4]*v.Y + m[5]*v.Z,
		Z: m[6]*v.X + m[7]*v.Y + m[8]*v.Z,
	}
}

// RenderUVChecker renders a Blender-style UV Color Grid checker onto every visible mesh using perspective-correct UV interpolation.
// Meshes lacking UVs are shaded in high-contrast magenta/black warning stripes.
func RenderUVChecker(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) (*image.RGBA, bool) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := rendercore.Rgba8(rendercore.ClearColor)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, true
	}
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	const nearEps = float32(1e-4)
	drewAny := false

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			nMat := LookdevNormalMatrix(wm)
			mvp := vp.Mul(wm)
			if len(m.Positions) < 3 {
				continue
			}
			uvs := sceneuvsets.At(&m, sceneuvsets.Lead(&d.Parts[pi].Material))
			hasUV := len(uvs) == len(m.Positions)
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
				var tri [3]ClipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					p := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(p)
					tri[k].Clip = mvp.MulVec4(p.Vec4(1))
					tri[k].Pos = wp[k]
					if hasUV {
						tri[k].Uv = uvs[idx[k]]
					}
				}
				faceN, ok := TriNormal(wp[0], wp[1], wp[2])
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				for k := range 3 {
					if hasNorm {
						wn := MulNormMat(nMat, m.Normals[idx[k]])
						if wn.LenSq() > 1e-12 {
							tri[k].Norm = wn.Norm()
						} else {
							tri[k].Norm = faceN
						}
					} else {
						tri[k].Norm = faceN
					}
				}
				if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
					continue
				}
				poly := ClipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeLookdev(out, zbuf, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1], nil, func(px, py int, pos, n math3d.Vec3, uv math3d.Vec2, _ math3d.Vec3) color.RGBA {
						vDir := cam.Pos.Sub(pos)
						if vDir.LenSq() > 1e-12 {
							vDir = vDir.Norm()
						}
						shade := float32(0.55 + 0.45*math.Abs(float64(n.Dot(vDir))))
						if !hasUV {
							// High-contrast magenta/charcoal diagonal stripes for missing UVs.
							if ((px + py) / 6 % 2) == 0 {
								return scaleRGBA(255, 40, 210, shade)
							}
							return scaleRGBA(48, 20, 44, shade)
						}
						return sampleUVColorGrid(uv.X, uv.Y, shade)
					}) {
						drewAny = true
					}
				}
			}
		}
	}
	return out, !drewAny
}

var uvPalette = [8][3]float32{
	{228, 88, 88},
	{236, 154, 72},
	{228, 212, 76},
	{108, 198, 108},
	{78, 196, 196},
	{90, 142, 232},
	{162, 110, 228},
	{226, 108, 178},
}

func sampleUVColorGrid(u, v, shade float32) color.RGBA {
	oob := u < 0 || u > 1 || v < 0 || v > 1
	// Wrap into [0,1) for tile coloring while marking out-of-range tiles.
	uf := u - float32(math.Floor(float64(u)))
	vf := v - float32(math.Floor(float64(v)))
	tx := int(math.Floor(float64(uf * 8)))
	ty := int(math.Floor(float64(vf * 8)))
	if tx > 7 {
		tx = 7
	}
	if ty > 7 {
		ty = 7
	}
	subX := uf*8 - float32(tx)
	subY := vf*8 - float32(ty)

	// Crisp tile borders and 2x2 sub-checker inside each colored cell.
	if subX < 0.05 || subX > 0.95 || subY < 0.05 || subY > 0.95 {
		if oob {
			return scaleRGBA(255, 64, 64, shade)
		}
		return scaleRGBA(24, 26, 30, shade)
	}
	base := uvPalette[(tx+ty)%len(uvPalette)]
	subCheck := (int(subX*2) + int(subY*2)) % 2
	mul := float32(1.0)
	if subCheck == 1 {
		mul = 0.72
	}
	// Subtle cross hair at cell center to reveal anisotropic stretching.
	if math.Abs(float64(subX-0.5)) < 0.035 || math.Abs(float64(subY-0.5)) < 0.035 {
		return scaleRGBA(245, 248, 252, shade)
	}
	if oob {
		mul *= 0.65
	}
	return scaleRGBA(base[0]*mul, base[1]*mul, base[2]*mul, shade)
}

// RenderMatcap renders every visible mesh using a view-space normal MatCap preset ("clay", "pearl", "chrome", or "normal"). A part whose material has a normal map and whose mesh has UVs and tangents is shaded with its normal perturbed as NSGo Game's lit shader perturbs it (lookdevNormalMap), so a sculpt's baked detail shows in its preview.
func RenderMatcap(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, preset string) (*image.RGBA, bool) {
	return renderMatcap(b, cam, fullW, fullH, region, preset, nil)
}

// TriangleTint gives the sRGB colour of triangle t of part p of drawable d, whose vertex indices are idx.
type TriangleTint func(d, p, t int, idx [3]int) [3]uint8

// RenderTinted renders every visible mesh like the clay MatCap, but in a flat colour per triangle that tint gives, shaded by the same key light, so a view of categories (which primitive, group, material or bone owns each part) reads both its colours and its shape.
func RenderTinted(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, tint TriangleTint) (*image.RGBA, bool) {
	return renderMatcap(b, cam, fullW, fullH, region, MatcapClay, tint)
}

func renderMatcap(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, preset string, tint TriangleTint) (*image.RGBA, bool) {
	var mcTex *MatcapTexture
	preset = strings.TrimSpace(preset)
	if tint == nil && !IsMatcapPreset(preset) {
		if tex, err := LoadMatcapTexture(preset); err == nil {
			mcTex = tex
		}
	}
	if IsMatcapPreset(preset) {
		preset = strings.ToLower(preset)
	}
	if preset == "" {
		preset = MatcapClay
	}
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := rendercore.Rgba8(rendercore.ClearColor)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, true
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
	drewAny := false
	maps := LookdevNormalMaps{}

	for di, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			nMat := LookdevNormalMatrix(wm)
			mvp := vp.Mul(wm)
			if len(m.Positions) < 3 {
				continue
			}
			nmap := maps.Get(&d.Parts[pi])
			var uvs []math3d.Vec2
			if nmap != nil {
				uvs, _ = sceneuvsets.Raw(&m, &d.Parts[pi].Material, sceneuvsets.Normal)
			}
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
				var tri [3]ClipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					p := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(p)
					tri[k].Clip = mvp.MulVec4(p.Vec4(1))
					tri[k].Pos = wp[k]
					if nmap != nil {
						tg := m.Tangents[idx[k]]
						wt := wm.TransformPoint(math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z}).Sub(wm.TransformPoint(math3d.Vec3{}))
						tri[k].tan = math3d.Vec4{X: wt.X, Y: wt.Y, Z: wt.Z, W: tg.W}
						tri[k].Uv = uvs[idx[k]]
					}
				}
				faceN, ok := TriNormal(wp[0], wp[1], wp[2])
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				for k := range 3 {
					if hasNorm {
						wn := MulNormMat(nMat, m.Normals[idx[k]])
						if wn.LenSq() > 1e-12 {
							tri[k].Norm = wn.Norm()
						} else {
							tri[k].Norm = faceN
						}
					} else {
						tri[k].Norm = faceN
					}
				}
				if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
					continue
				}
				poly := ClipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				var tc [3]uint8
				if tint != nil {
					tc = tint(di, pi, ti, idx)
				}
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeLookdev(out, zbuf, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1], nmap, func(_, _ int, _, n math3d.Vec3, _ math3d.Vec2, _ math3d.Vec3) color.RGBA {
						vn := math3d.Vec3{
							X: n.Dot(camRight),
							Y: n.Dot(camUp),
							Z: n.Dot(camBack),
						}
						if vn.LenSq() > 1e-12 {
							vn = vn.Norm()
						}
						if tint != nil {
							return sampleTint(vn, tc)
						}
						if mcTex != nil {
							return mcTex.Sample(vn)
						}
						return SampleMatcap(vn, preset)
					}) {
						drewAny = true
					}
				}
			}
		}
	}
	return out, !drewAny
}

// sampleTint shades the sRGB colour c by the clay MatCap's wrapped key light, from 40% in shadow to full colour facing the light.
func sampleTint(vn math3d.Vec3, c [3]uint8) color.RGBA {
	nx, ny, nz := float64(vn.X), float64(vn.Y), math.Abs(float64(vn.Z))
	key := math.Max(0, (nx*0.48+ny*0.62+nz*0.62+0.25)/1.25)
	l := math.Min(1, 0.4+0.6*key)
	return color.RGBA{R: ClampByte(float64(c[0]) * l), G: ClampByte(float64(c[1]) * l), B: ClampByte(float64(c[2]) * l), A: 255}
}

func SampleMatcap(vn math3d.Vec3, preset string) color.RGBA {
	nx, ny, nz := float64(vn.X), float64(vn.Y), float64(vn.Z)
	if nz < 0 {
		nz = -nz
	}
	switch preset {
	case MatcapNormal:
		return color.RGBA{
			R: ClampByte((nx*0.5 + 0.5) * 255),
			G: ClampByte((ny*0.5 + 0.5) * 255),
			B: ClampByte((nz*0.5 + 0.5) * 255),
			A: 255,
		}
	case MatcapPearl:
		key := math.Max(0, nx*0.45+ny*0.65+nz*0.61)
		fill := math.Max(0, -nx*0.55+ny*0.25+nz*0.80)
		spec1 := math.Pow(math.Max(0, nx*0.32+ny*0.55+nz*0.77), 32)
		spec2 := math.Pow(math.Max(0, -nx*0.5+ny*0.35+nz*0.79), 18) * 0.35
		fresnel := math.Pow(1-nz, 3) * 0.28
		luma := 0.14 + 0.58*key + 0.18*fill + 0.45*spec1 + spec2 + fresnel
		return color.RGBA{
			R: ClampByte(luma * 242),
			G: ClampByte(luma * 246),
			B: ClampByte(luma * 255),
			A: 255,
		}
	case MatcapChrome:
		// Reflected view ray R = 2*(N·V)*N - V where V=(0,0,1).
		rx := 2 * nz * nx
		ry := 2 * nz * ny
		rz := 2*nz*nz - 1
		// Studio horizon + softboxes for curvature inspection.
		var r, g, b float64
		if ry >= 0 {
			t := math.Pow(ry, 0.6)
			r = 0.22 + 0.55*t
			g = 0.25 + 0.58*t
			b = 0.32 + 0.62*t
		} else {
			t := math.Min(1, -ry*1.8)
			r = 0.16 * (1 - 0.65*t)
			g = 0.17 * (1 - 0.65*t)
			b = 0.20 * (1 - 0.60*t)
		}
		// Crisp horizon stripe + overhead softbox highlights.
		if math.Abs(ry) < 0.06 {
			band := 1 - math.Abs(ry)/0.06
			r += 0.35 * band
			g += 0.37 * band
			b += 0.40 * band
		}
		box1 := math.Pow(math.Max(0, rx*0.45+ry*0.72+rz*0.53), 24)
		box2 := math.Pow(math.Max(0, -rx*0.60+ry*0.45+rz*0.66), 16) * 0.6
		r += box1*0.95 + box2*0.65
		g += box1*0.96 + box2*0.72
		b += box1*1.00 + box2*0.85
		return color.RGBA{
			R: ClampByte(math.Pow(math.Min(1, r), 1/2.2) * 255),
			G: ClampByte(math.Pow(math.Min(1, g), 1/2.2) * 255),
			B: ClampByte(math.Pow(math.Min(1, b), 1/2.2) * 255),
			A: 255,
		}
	default: // MatcapClay (warm sculpting terracotta)
		// Wrap-diffuse key + cool bounce fill + subtle specular sheen.
		key := math.Max(0, (nx*0.48+ny*0.62+nz*0.62+0.25)/1.25)
		fill := math.Max(0, -nx*0.50-ny*0.25+nz*0.83)
		rim := math.Pow(1-nz, 2.5) * 0.22
		spec := math.Pow(math.Max(0, nx*0.35+ny*0.55+nz*0.76), 16) * 0.22
		r := 0.16 + 0.66*key + 0.08*fill + 0.20*rim + spec
		g := 0.08 + 0.37*key + 0.09*fill + 0.14*rim + spec*0.85
		b := 0.06 + 0.27*key + 0.12*fill + 0.12*rim + spec*0.75
		return color.RGBA{
			R: ClampByte(math.Pow(math.Min(1, r), 1/2.2) * 255),
			G: ClampByte(math.Pow(math.Min(1, g), 1/2.2) * 255),
			B: ClampByte(math.Pow(math.Min(1, b), 1/2.2) * 255),
			A: 255,
		}
	}
}

// RenderAO computes a deterministic screen-space / world-space hemisphere Ambient Occlusion pass from an exact float32 G-buffer.
// Background pixels are white (unoccluded, 255); geometry contact crevices darken toward 0.
func RenderAO(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) (*image.RGBA, bool) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = 255, 255, 255, 255
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, true
	}

	nPix := w * h
	zbuf := make([]float32, nPix)
	posBuf := make([]math3d.Vec3, nPix)
	normBuf := make([]math3d.Vec3, nPix)
	hitBuf := make([]bool, nPix)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}

	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	const nearEps = float32(1e-4)
	drewAny := false

	// Derive AO world radius from scene scale (default 0.5 m, clamped to [0.15, 2.5]).
	aoRadius := float32(0.5)
	if wb, ok := b.WorldBounds(); ok {
		diag := wb.Size().Len()
		if diag > 0 {
			aoRadius = max(float32(0.15), min(float32(2.5), diag*0.12))
		}
	}

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m, wm := d.PosedMesh(pi)
			nMat := LookdevNormalMatrix(wm)
			mvp := vp.Mul(wm)
			if len(m.Positions) < 3 {
				continue
			}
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
				var tri [3]ClipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					p := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(p)
					tri[k].Clip = mvp.MulVec4(p.Vec4(1))
					tri[k].Pos = wp[k]
				}
				faceN, ok := TriNormal(wp[0], wp[1], wp[2])
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				for k := range 3 {
					if hasNorm {
						wn := MulNormMat(nMat, m.Normals[idx[k]])
						if wn.LenSq() > 1e-12 {
							tri[k].Norm = wn.Norm()
						} else {
							tri[k].Norm = faceN
						}
					} else {
						tri[k].Norm = faceN
					}
				}
				if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
					continue
				}
				poly := ClipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeGBuffer(zbuf, posBuf, normBuf, hitBuf, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1]) {
						drewAny = true
					}
				}
			}
		}
	}
	if !drewAny {
		return out, true
	}

	// Precompute 16 deterministic golden-angle spiral pixel offsets spanning [2, maxRad] px.
	const numTaps = 16
	maxScreenRad := max(6.0, min(28.0, float64(min(fullW, fullH))*0.06))
	var tapDX, tapDY [numTaps]float64
	const goldenAngle = 2.39996322972865332
	for i := range numTaps {
		frac := (float64(i) + 0.5) / float64(numTaps)
		r := 1.5 + frac*maxScreenRad
		ang := float64(i) * goldenAngle
		tapDX[i] = math.Cos(ang) * r
		tapDY[i] = math.Sin(ang) * r
	}

	rawAO := make([]float32, nPix)
	for i := range rawAO {
		rawAO[i] = 1
	}
	const bias = float32(0.04)
	for y := range h {
		for x := range w {
			idx := y*w + x
			if !hitBuf[idx] {
				continue
			}
			p := posBuf[idx]
			n := normBuf[idx]
			// Flip normal toward camera if back-facing.
			if n.Dot(cam.Pos.Sub(p)) < 0 {
				n = n.Scale(-1)
			}
			// Deterministic per-pixel rotation using integer hash so spiral taps don't band.
			hVal := uint32((x*73856093)^(y*19349663)) & 255
			rot := float64(hVal) * (2 * math.Pi / 256.0)
			cosR, sinR := math.Cos(rot), math.Sin(rot)

			var occ float32
			for t := range numTaps {
				sx := x + int(math.Round(tapDX[t]*cosR-tapDY[t]*sinR))
				sy := y + int(math.Round(tapDX[t]*sinR+tapDY[t]*cosR))
				if sx < 0 || sx >= w || sy < 0 || sy >= h {
					continue
				}
				sIdx := sy*w + sx
				if !hitBuf[sIdx] {
					continue
				}
				v := posBuf[sIdx].Sub(p)
				d2 := v.LenSq()
				if d2 < 1e-8 {
					continue
				}
				d := float32(math.Sqrt(float64(d2)))
				if d > aoRadius {
					continue
				}
				dir := v.Scale(1 / d)
				nd := n.Dot(dir) - bias
				if nd <= 0 {
					continue
				}
				falloff := 1 - d/aoRadius
				occ += nd * falloff * falloff
			}
			ao := 1 - min(float32(1), (occ/float32(numTaps))*3.2)
			rawAO[idx] = ao * ao
		}
	}

	// Edge-preserving 3x3 bilateral smooth to eliminate tap rotation grain while preserving crease sharpness.
	for y := range h {
		for x := range w {
			idx := y*w + x
			if !hitBuf[idx] {
				continue
			}
			n0 := normBuf[idx]
			p0 := posBuf[idx]
			var sum, wSum float32
			for dy := -1; dy <= 1; dy++ {
				ny := y + dy
				if ny < 0 || ny >= h {
					continue
				}
				for dx := -1; dx <= 1; dx++ {
					nx := x + dx
					if nx < 0 || nx >= w {
						continue
					}
					nIdx := ny*w + nx
					if !hitBuf[nIdx] {
						continue
					}
					nDot := max(float32(0), n0.Dot(normBuf[nIdx]))
					dist := posBuf[nIdx].Sub(p0).Len()
					if dist > aoRadius*0.35 || nDot < 0.7 {
						continue
					}
					wt := nDot
					if dx == 0 && dy == 0 {
						wt *= 2
					}
					sum += rawAO[nIdx] * wt
					wSum += wt
				}
			}
			val := rawAO[idx]
			if wSum > 0 {
				val = sum / wSum
			}
			g := ClampByte(float64(val) * 255)
			off := idx * 4
			out.Pix[off+0], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3] = g, g, g, 255
		}
	}
	return out, false
}

func rasterizeLookdev(
	out *image.RGBA,
	zbuf []float32,
	w, h int,
	fw, fh, offX, offY float32,
	v0, v1, v2 ClipVertex,
	nmap *LookdevNormalMap,
	shade func(px, py int, pos, norm math3d.Vec3, uv math3d.Vec2, col math3d.Vec3) color.RGBA,
) bool {
	invW0, invW1, invW2 := 1/v0.Clip.W, 1/v1.Clip.W, 1/v2.Clip.W
	x0, y0, z0 := (v0.Clip.X*invW0+1)*0.5*fw-offX, (1-v0.Clip.Y*invW0)*0.5*fh-offY, v0.Clip.Z*invW0
	x1, y1, z1 := (v1.Clip.X*invW1+1)*0.5*fw-offX, (1-v1.Clip.Y*invW1)*0.5*fh-offY, v1.Clip.Z*invW1
	x2, y2, z2 := (v2.Clip.X*invW2+1)*0.5*fw-offX, (1-v2.Clip.Y*invW2)*0.5*fh-offY, v2.Clip.Z*invW2

	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(float64(area)) < 1e-4 {
		return false
	}
	invArea := 1 / area
	minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
	maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
	minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
	maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
	if minX > maxX || minY > maxY {
		return false
	}

	drew := false
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
			w1 := ((x2-px)*(y0-py) - (y2-py)*(x0-px)) * invArea
			w2 := 1 - w0 - w1
			if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
				continue
			}
			z := w0*z0 + w1*z1 + w2*z2
			if z < 0 || z > 1 {
				continue
			}
			idx := y*w + x
			if z >= zbuf[idx] {
				continue
			}
			zbuf[idx] = z
			// Perspective-correct interpolation.
			p0, p1, p2 := w0*invW0, w1*invW1, w2*invW2
			denom := p0 + p1 + p2
			if denom <= 1e-12 {
				continue
			}
			invD := 1 / denom
			a0, a1, a2 := p0*invD, p1*invD, p2*invD
			pos := v0.Pos.Scale(a0).Add(v1.Pos.Scale(a1)).Add(v2.Pos.Scale(a2))
			norm := v0.Norm.Scale(a0).Add(v1.Norm.Scale(a1)).Add(v2.Norm.Scale(a2))
			if norm.LenSq() > 1e-12 {
				norm = norm.Norm()
			}
			uv := math3d.Vec2{
				X: v0.Uv.X*a0 + v1.Uv.X*a1 + v2.Uv.X*a2,
				Y: v0.Uv.Y*a0 + v1.Uv.Y*a1 + v2.Uv.Y*a2,
			}
			if nmap != nil {
				tan := math3d.Vec4{
					X: v0.tan.X*a0 + v1.tan.X*a1 + v2.tan.X*a2,
					Y: v0.tan.Y*a0 + v1.tan.Y*a1 + v2.tan.Y*a2,
					Z: v0.tan.Z*a0 + v1.tan.Z*a1 + v2.tan.Z*a2,
					W: v0.tan.W*a0 + v1.tan.W*a1 + v2.tan.W*a2,
				}
				norm = nmap.Perturb(norm, tan, uv)
			}
			col := v0.col.Scale(a0).Add(v1.col.Scale(a1)).Add(v2.col.Scale(a2))
			c := shade(x, y, pos, norm, uv, col)
			off := idx * 4
			out.Pix[off+0], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3] = c.R, c.G, c.B, c.A
			drew = true
		}
	}
	return drew
}

func rasterizeGBuffer(
	zbuf []float32,
	posBuf, normBuf []math3d.Vec3,
	hitBuf []bool,
	w, h int,
	fw, fh, offX, offY float32,
	v0, v1, v2 ClipVertex,
) bool {
	invW0, invW1, invW2 := 1/v0.Clip.W, 1/v1.Clip.W, 1/v2.Clip.W
	x0, y0, z0 := (v0.Clip.X*invW0+1)*0.5*fw-offX, (1-v0.Clip.Y*invW0)*0.5*fh-offY, v0.Clip.Z*invW0
	x1, y1, z1 := (v1.Clip.X*invW1+1)*0.5*fw-offX, (1-v1.Clip.Y*invW1)*0.5*fh-offY, v1.Clip.Z*invW1
	x2, y2, z2 := (v2.Clip.X*invW2+1)*0.5*fw-offX, (1-v2.Clip.Y*invW2)*0.5*fh-offY, v2.Clip.Z*invW2

	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(float64(area)) < 1e-4 {
		return false
	}
	invArea := 1 / area
	minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
	maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
	minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
	maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
	if minX > maxX || minY > maxY {
		return false
	}

	drew := false
	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
			w1 := ((x2-px)*(y0-py) - (y2-py)*(x0-px)) * invArea
			w2 := 1 - w0 - w1
			if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
				continue
			}
			z := w0*z0 + w1*z1 + w2*z2
			if z < 0 || z > 1 {
				continue
			}
			idx := y*w + x
			if z >= zbuf[idx] {
				continue
			}
			zbuf[idx] = z
			p0, p1, p2 := w0*invW0, w1*invW1, w2*invW2
			denom := p0 + p1 + p2
			if denom <= 1e-12 {
				continue
			}
			invD := 1 / denom
			a0, a1, a2 := p0*invD, p1*invD, p2*invD
			posBuf[idx] = v0.Pos.Scale(a0).Add(v1.Pos.Scale(a1)).Add(v2.Pos.Scale(a2))
			norm := v0.Norm.Scale(a0).Add(v1.Norm.Scale(a1)).Add(v2.Norm.Scale(a2))
			if norm.LenSq() > 1e-12 {
				norm = norm.Norm()
			}
			normBuf[idx] = norm
			hitBuf[idx] = true
			drew = true
		}
	}
	return drew
}

func scaleRGBA(r, g, b, shade float32) color.RGBA {
	return color.RGBA{
		R: ClampByte(float64(r * shade)),
		G: ClampByte(float64(g * shade)),
		B: ClampByte(float64(b * shade)),
		A: 255,
	}
}

func ClampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// lookdevNormalMap is a part's tangent-space normal map as RenderMatcap reads it: the image's channels in [0, 1], sampled bilinearly with the edge clamped as render3d.SamplerLinearClamp samples it, and the material's NormalScale.
type LookdevNormalMap struct {
	w, h  int
	pix   []float32
	scale float32
	// at takes the coordinates of the map's UV set to its own when moved is set, and wraps those the sampler repeats.
	moved bool
	wrap  [2]bool
	at    sceneuvsets.Transform
}

// lookdevNormalMaps converts each normal map image once per render.
type LookdevNormalMaps map[*scenemodel.Texture]*LookdevNormalMap

// get is the normal map p draws with, or nil when it has none, it is scaled to nothing, or its mesh lacks the UVs, normals and tangents it needs.
func (c LookdevNormalMaps) Get(p *scenemodel.Part) *LookdevNormalMap {
	t := p.Material.NormalTexture
	n := len(p.Mesh.Positions)
	s := p.Material.NormalScale
	if t == nil || t.Image == nil || len(p.Mesh.Tangents) != n || len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || s == 0 || math.IsNaN(float64(s)) || math.IsInf(float64(s), 0) {
		return nil
	}
	m, ok := c[t]
	if !ok {
		bnd := t.Image.Bounds()
		if bnd.Empty() {
			c[t] = nil
			return nil
		}
		m = &LookdevNormalMap{w: bnd.Dx(), h: bnd.Dy()}
		m.pix = make([]float32, 3*m.w*m.h)
		for y := range m.h {
			for x := range m.w {
				r, g, b, _ := t.Image.At(bnd.Min.X+x, bnd.Min.Y+y).RGBA()
				o := 3 * (y*m.w + x)
				m.pix[o], m.pix[o+1], m.pix[o+2] = float32(r)/65535, float32(g)/65535, float32(b)/65535
			}
		}
		c[t] = m
	}
	if m == nil {
		return nil
	}
	out := *m
	out.scale = s
	if uv := sceneuvsets.Resolve(&p.Material, sceneuvsets.Normal).Transform; !uv.IsIdentity() {
		out.moved, out.at = true, sceneuvsets.TransformOf(uv)
		out.wrap = [2]bool{t.Sampler.AddressU == gpu.AddressRepeat, t.Sampler.AddressV == gpu.AddressRepeat}
	}
	return &out
}

// sample is the bilinear texel at uv, texel (x, y) centred on ((x + 0.5) / w, (y + 0.5) / h), clamped at the edges.
func (m *LookdevNormalMap) Sample(uv math3d.Vec2) [3]float32 {
	fx := float64(uv.X)*float64(m.w) - 0.5
	fy := float64(uv.Y)*float64(m.h) - 0.5
	x0, y0 := math.Floor(fx), math.Floor(fy)
	tx, ty := float32(fx-x0), float32(fy-y0)
	xa, xb := min(max(int(x0), 0), m.w-1), min(max(int(x0)+1, 0), m.w-1)
	ya, yb := min(max(int(y0), 0), m.h-1), min(max(int(y0)+1, 0), m.h-1)
	var out [3]float32
	for c := range 3 {
		top := m.pix[3*(ya*m.w+xa)+c]*(1-tx) + m.pix[3*(ya*m.w+xb)+c]*tx
		bot := m.pix[3*(yb*m.w+xa)+c]*(1-tx) + m.pix[3*(yb*m.w+xb)+c]*tx
		out[c] = top*(1-ty) + bot*ty
	}
	return out
}

// perturb is the world-space normal n turned by the map at uv in the tangent frame NSGo Game's lit shader builds: t is the tangent tan made perpendicular to n, b = cross(n, t) * sign(tan.W), and the texel's X and Y, scaled by the material's NormalScale, weigh t and b against n. n comes back unchanged where the frame or the result degenerates.
func (m *LookdevNormalMap) Perturb(n math3d.Vec3, tan math3d.Vec4, uv math3d.Vec2) math3d.Vec3 {
	tv := math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}
	t := tv.Sub(n.Scale(n.Dot(tv)))
	if t.LenSq() <= 1e-12 {
		return n
	}
	t = t.Norm()
	b := n.Cross(t)
	if tan.W < 0 {
		b = b.Scale(-1)
	}
	sx, sy := m.scale, m.scale
	if m.moved {
		u, v := m.at.Apply(float64(uv.X), float64(uv.Y))
		if m.wrap[0] {
			u -= math.Floor(u)
		}
		if m.wrap[1] {
			v -= math.Floor(v)
		}
		uv = math3d.Vec2{X: float32(u), Y: float32(v)}
		// A negative scale mirrors the tangents the map is read in.
		if mu, mv := m.at.Mirrors(); mu || mv {
			if mu {
				sx = -sx
			}
			if mv {
				sy = -sy
			}
		}
	}
	tx := m.Sample(uv)
	p := t.Scale((tx[0]*2 - 1) * sx).Add(b.Scale((tx[1]*2 - 1) * sy)).Add(n.Scale(tx[2]*2 - 1))
	if p.LenSq() <= 1e-12 {
		return n
	}
	return p.Norm()
}

// triNormal is the unnormalized normal of triangle a, b, c and whether the triangle has one. Degenerate means nearly collinear relative to its edges, not small: an absolute bound on the cross product would drop every triangle of a part a few millimetres across.
func TriNormal(a, b, c math3d.Vec3) (math3d.Vec3, bool) {
	e1, e2 := b.Sub(a), c.Sub(a)
	n := e1.Cross(e2)
	n2 := n.LenSq()
	return n, n2 > 0 && n2 > 1e-12*e1.LenSq()*e2.LenSq()
}
