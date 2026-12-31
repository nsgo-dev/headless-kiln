package renderlookdev

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// ShadingSilhouette renders a high-contrast foreground/background silhouette in FastPreview.
const ShadingSilhouette = "silhouette"

const (
	FastTileSize   = 32
	FastTilePixels = FastTileSize * FastTileSize

	FastParallelVert = 4096
)

// FastPreviewOptions configures FastPreview, Kiln's pure-Go multi-core tile rasterizer
// for rapid high-poly (200k-1M+ triangle) modeling-loop inspection.
type FastPreviewOptions struct {
	// W and H are the full frame dimensions in pixels.
	W, H int
	// Region optionally crops output to a sub-rectangle of W x H. Empty renders the full frame.
	Region image.Rectangle
	// Shading selects "lit" (default), "anime", "clay", "matcap", "normal", "silhouette", "unlit", or "depth".
	Shading string
	// Matcap selects the MatCap preset ("clay", "pearl", "chrome", "normal") when Shading == ShadingMatcap.
	Matcap string
	// Transparent leaves background pixels at alpha 0, including scenes with a sky.
	Transparent bool
	// GlassBackdrop is as in rendercore.Options.
	GlassBackdrop core.Color
	// Cavity enables a lightweight screen-space cavity and depth-silhouette accent for clay/matcap/lit.
	// Nil defaults to true.
	Cavity *bool
	// Workers sets the parallel worker count; <= 0 uses runtime.GOMAXPROCS(0).
	Workers int
	// TerrainCache optionally retains mip levels across sequential views.
	TerrainCache *TerrainTextureCache
	// DepthNear and DepthFar are the linear view depths, in metres, "depth" shading maps, nearer brighter. Zeros map the camera's normalized depth instead.
	DepthNear, DepthFar float32
}

// ValidateFastShading reports whether s is a shading mode accepted by FastPreview.
func ValidateFastShading(s string) error {
	switch s {
	case "", rendercore.ShadingLit, rendercore.ShadingAnime, rendercore.ShadingClay, rendercore.ShadingMatcap, rendercore.ShadingNormal, ShadingSilhouette, rendercore.ShadingUnlit, rendercore.ShadingDepth:
		return nil
	default:
		return fmt.Errorf("render: fast preview shading %q must be lit, anime, clay, matcap, normal, silhouette, unlit or depth", s)
	}
}

type FpPartInfo struct {
	Terrain        *PreviewTerrain `json:"-" yaml:"-" xml:"-"`
	Projection     *MeshProjection
	Glass          *rendercore.PreviewGlass `json:"-" yaml:"-" xml:"-"`
	Anime          rendercore.AnimeSurface
	Mr             *texsample.Sampler `json:"-" yaml:"-" xml:"-"`
	RoughOnly      bool
	Alpha, Cutoff  float32 `json:"-" yaml:"-" xml:"-"`
	Blended        bool    `json:"-" yaml:"-" xml:"-"`
	Blend          scenemodel.MaterialBlend
	Albedo         *PreviewAlbedo       `json:"-" yaml:"-" xml:"-"`
	UvTransform    render3d.UVTransform // the base colour's
	MrTransform    render3d.UVTransform // the metallic-roughness map's
	MaskTransform  render3d.UVTransform // the transmission map's
	ThickTransform render3d.UVTransform // the thickness map's
	Nmap           *LookdevNormalMap    `json:"-" yaml:"-" xml:"-"`
	BaseColor      [3]float32           `json:"-" yaml:"-" xml:"-"`
	HasVCol        bool                 `json:"-" yaml:"-" xml:"-"`
	DoubleSided    bool
	CullFront      bool
}

type FpVertex struct {
	ClipX, ClipY, ClipZ, ClipW float32 `json:"-" yaml:"-" xml:"-"`
	ScrX, ScrY, ScrZ, InvW     float32
	Nx, Ny, Nz                 float32 `json:"-" yaml:"-" xml:"-"`
	U, V                       float32 `json:"-" yaml:"-" xml:"-"`
	Tx, Ty, Tz, Tw             float32
	R, G, B, Alpha             float32 `json:"-" yaml:"-" xml:"-"`
	Outcode                    uint8
}

type FpTri struct {
	X0, Y0, Z0, InvW0  float32 `json:"-" yaml:"-" xml:"-"`
	X1, Y1, Z1, InvW1  float32
	X2, Y2, Z2, InvW2  float32 `json:"-" yaml:"-" xml:"-"`
	Nx0, Ny0, Nz0      float32
	Nx1, Ny1, Nz1      float32 `json:"-" yaml:"-" xml:"-"`
	Nx2, Ny2, Nz2      float32
	U0, V0             float32 `json:"-" yaml:"-" xml:"-"`
	U1, V1             float32 `json:"-" yaml:"-" xml:"-"`
	U2, V2             float32 `json:"-" yaml:"-" xml:"-"`
	Tx0, Ty0, Tz0, Tw0 float32
	Tx1, Ty1, Tz1, Tw1 float32 `json:"-" yaml:"-" xml:"-"`
	Tx2, Ty2, Tz2, Tw2 float32
	R0, G0, B0, Alpha0 float32 `json:"-" yaml:"-" xml:"-"`
	R1, G1, B1, Alpha1 float32
	R2, G2, B2, Alpha2 float32 `json:"-" yaml:"-" xml:"-"`
	Area               float32
	MinX, MaxX         int32 `json:"-" yaml:"-" xml:"-"`
	MinY, MaxY         int32 `json:"-" yaml:"-" xml:"-"`
	PartIdx            int32
}

func (t *FpTri) Perspective(w0, w1, w2 float32) (float32, float32, float32) {
	p0 := w0 * t.InvW0
	p1 := w1 * t.InvW1
	p2 := w2 * t.InvW2
	denom := p0 + p1 + p2

	if denom > 1e-12 {
		invD := 1 / denom
		return p0 * invD, p1 * invD, p2 * invD
	}
	return w0, w1, w2
}

func (part *FpPartInfo) SampleAlbedo(t *FpTri, a0, a1, a2, w0, w1, w2 float32) [4]float64 {
	if part.Projection != nil {
		return part.projectAlbedo(t, a0, a1, a2, w0, w1, w2)
	}
	return part.sampleUV(t, a0, a1, a2, w0, w1, w2)
}

// uvTurned reports whether t does more than scale and move.
func uvTurned(t render3d.UVTransform) bool { return t.Rotation != 0 || t.Center != (math3d.Vec2{}) }

func (part *FpPartInfo) sampleUV(t *FpTri, a0, a1, a2, w0, w1, w2 float32) [4]float64 {
	uv := part.UvTransform
	raw := math3d.Vec2{X: t.U0*a0 + t.U1*a1 + t.U2*a2, Y: t.V0*a0 + t.V1*a1 + t.V2*a2}
	u := float64(raw.X*uv.Scale[0] + uv.Offset[0])
	v := float64(raw.Y*uv.Scale[1] + uv.Offset[1])
	turned := uvTurned(uv)
	if turned {
		at := uv.Apply(raw)
		u, v = float64(at.X), float64(at.Y)
	}
	// Keep cutout coverage and color on the same base texels in both camera and shadow passes.
	if part.Cutoff > 0 || part.Albedo.filtered == nil {
		return part.Albedo.base.Sample(u, v, true)
	}
	dx, dy, _, _ := t.gradients(raw, w0, w1, w2)
	scale := func(d math3d.Vec2) math3d.Vec2 {
		if turned {
			m := uv.Affine2x3()
			return math3d.Vec2{X: m[0]*d.X + m[1]*d.Y, Y: m[3]*d.X + m[4]*d.Y}
		}
		return math3d.Vec2{X: d.X * uv.Scale[0], Y: d.Y * uv.Scale[1]}
	}
	return part.Albedo.filtered.Sample(u, v, scale(dx), scale(dy))
}

// Reject cutout fragments before updating depth so geometry behind a hole remains visible.
func (part *FpPartInfo) Covered(t *FpTri, w0, w1, w2 float32) bool {
	return part.Cutoff <= 0 || part.alphaAt(t, w0, w1, w2) >= part.Cutoff
}

func (part *FpPartInfo) alphaAt(t *FpTri, w0, w1, w2 float32) float32 {
	a0, a1, a2 := t.Perspective(w0, w1, w2)
	alpha := part.Alpha
	if part.HasVCol {
		alpha *= t.Alpha0*a0 + t.Alpha1*a1 + t.Alpha2*a2
	}
	if part.Albedo != nil {
		alpha *= float32(part.SampleAlbedo(t, a0, a1, a2, w0, w1, w2)[3])
	}
	return alpha
}

type FpClipVert struct {
	ClipX, ClipY, ClipZ, ClipW float32 `json:"-" yaml:"-" xml:"-"`
	Nx, Ny, Nz                 float32 `json:"-" yaml:"-" xml:"-"`
	U, V                       float32 `json:"-" yaml:"-" xml:"-"`
	Tx, Ty, Tz, Tw             float32
	R, G, B, Alpha             float32 `json:"-" yaml:"-" xml:"-"`
}

const (
	OcLeft   uint8 = 1 << 0
	OcRight  uint8 = 1 << 1
	OcBottom uint8 = 1 << 2
	OcTop    uint8 = 1 << 3
	OcNear   uint8 = 1 << 4
	OcFar    uint8 = 1 << 5
)

// sampleFastClay shades a view-space normal with neutral warm-grey studio clay lighting.
func SampleFastClay(vn math3d.Vec3) color.RGBA {
	nx, ny, nz := float64(vn.X), float64(vn.Y), math.Abs(float64(vn.Z))
	key := math.Max(0, (nx*0.50+ny*0.64+nz*0.58+0.20)/1.20)
	fill := math.Max(0, -nx*0.55+ny*0.18+nz*0.81)
	rim := math.Pow(1-nz, 2.4) * 0.18
	spec := math.Pow(math.Max(0, nx*0.36+ny*0.56+nz*0.75), 20) * 0.12
	l := 0.16 + 0.62*key + 0.14*fill + rim + spec
	r := l * 0.96
	g := l * 0.94
	b := l * 0.91
	return color.RGBA{
		R: ClampByte(math.Pow(math.Min(1, r), 1/2.2) * 255),
		G: ClampByte(math.Pow(math.Min(1, g), 1/2.2) * 255),
		B: ClampByte(math.Pow(math.Min(1, b), 1/2.2) * 255),
		A: 255,
	}
}

// sampleFastLit shades a view-space normal and linear base color with 3-point studio lighting.
func SampleFastLit(vn math3d.Vec3, br, bg, bb float32) color.RGBA {
	nx, ny, nz := float64(vn.X), float64(vn.Y), math.Abs(float64(vn.Z))
	key := math.Max(0, (nx*0.48+ny*0.64+nz*0.60+0.15)/1.15)
	fill := math.Max(0, -nx*0.55+ny*0.20+nz*0.81)
	rim := math.Pow(1-nz, 2.6) * 0.22
	spec := math.Pow(math.Max(0, nx*0.35+ny*0.55+nz*0.76), 24) * 0.16

	lr := float64(br)*(0.14+0.74*key*1.03+0.14*fill*0.92) + rim*0.18 + spec
	lg := float64(bg)*(0.14+0.74*key*1.00+0.14*fill*0.97) + rim*0.20 + spec
	lb := float64(bb)*(0.14+0.74*key*0.95+0.14*fill*1.06) + rim*0.24 + spec
	return LinearToSRGB8(float32(lr), float32(lg), float32(lb))
}

// A monotone transfer curve rounds to a single byte throughout any interval whose endpoints agree.
var previewGamma = func() [4097]uint8 {
	var table [4097]uint8
	for i := range table {
		table[i] = ClampByte(math.Pow(float64(i)/4096, 1/2.2) * 255)
	}
	return table
}()

func previewChannel(x float32) uint8 {
	if !(x > 0) {
		return 0
	}
	if x >= 1 {
		return 255
	}
	i := int(x * 4096)
	if c := previewGamma[i]; c == previewGamma[i+1] {
		return c
	}
	return ClampByte(math.Pow(float64(x), 1/2.2) * 255)
}

func LinearToSRGB8(r, g, b float32) color.RGBA {
	return color.RGBA{R: previewChannel(r), G: previewChannel(g), B: previewChannel(b), A: 255}
}

// Keep cavity highlights within the premultiplied alpha of the composited surface.
func ApplyFastCavity(out *image.RGBA, zbuf []float32, vn [][3]float32, w, h, workers int) {
	if w < 3 || h < 3 {
		return
	}
	processRows := func(yLo, yHi int) {
		for y := yLo; y < yHi; y++ {
			row := y * w
			imgRow := y * out.Stride
			for x := range w {
				idx := row + x
				z := zbuf[idx]
				if z > 1.0 {
					continue
				}
				n := vn[idx]
				var div float32
				var count float32
				silEdge := false

				if x > 0 {
					zi := zbuf[idx-1]
					if zi <= 1.0 && abs32(zi-z) < 0.02 {
						div += n[0] - vn[idx-1][0]
						count++
					} else if zi > z+0.02 {
						silEdge = true
					}
				}
				if x+1 < w {
					zi := zbuf[idx+1]
					if zi <= 1.0 && abs32(zi-z) < 0.02 {
						div += vn[idx+1][0] - n[0]
						count++
					} else if zi > z+0.02 {
						silEdge = true
					}
				}
				if y > 0 {
					zi := zbuf[idx-w]
					if zi <= 1.0 && abs32(zi-z) < 0.02 {
						div += vn[idx-w][1] - n[1]
						count++
					} else if zi > z+0.02 {
						silEdge = true
					}
				}
				if y+1 < h {
					zi := zbuf[idx+w]
					if zi <= 1.0 && abs32(zi-z) < 0.02 {
						div += n[1] - vn[idx+w][1]
						count++
					} else if zi > z+0.02 {
						silEdge = true
					}
				}

				mul := float32(1.0)
				if count > 0 {
					// Positive divergence => convex bevel (ridge brighten); negative => concave crease (valley darken).
					c := div / count
					if c > 0 {
						mul += min(float32(0.18), c*0.35)
					} else {
						mul += max(float32(-0.28), c*0.55)
					}
				}
				if silEdge {
					mul *= 0.88
				}
				if mul == 1.0 {
					continue
				}
				off := imgRow + x*4
				out.Pix[off+0] = min(out.Pix[off+3], ClampByte(float64(out.Pix[off+0])*float64(mul)))
				out.Pix[off+1] = min(out.Pix[off+3], ClampByte(float64(out.Pix[off+1])*float64(mul)))
				out.Pix[off+2] = min(out.Pix[off+3], ClampByte(float64(out.Pix[off+2])*float64(mul)))
			}
		}
	}
	if workers > 1 && h >= 64 {
		ParallelRange(h, workers, processRows)
	} else {
		processRows(0, h)
	}
}

func PartLinearBaseColor(bc math3d.Vec4) [3]float32 {
	if bc.X == 0 && bc.Y == 0 && bc.Z == 0 && bc.W == 0 {
		return [3]float32{0.8, 0.8, 0.8}
	}
	return [3]float32{bc.X, bc.Y, bc.Z}
}

func BlendSkinMatrix(joints [4]uint16, weights math3d.Vec4, mats []math3d.Mat4) math3d.Mat4 {
	var out math3d.Mat4
	ws := [4]float32{weights.X, weights.Y, weights.Z, weights.W}
	n := len(mats)
	var sumW float32
	for k := range 4 {
		w := ws[k]
		if w == 0 {
			continue
		}
		ji := int(joints[k])
		if ji < 0 || ji >= n {
			continue
		}
		sumW += w
		m := mats[ji]
		for c := range 16 {
			out[c] += m[c] * w
		}
	}
	if sumW == 0 {
		return math3d.Mat4Identity()
	}
	return out
}

func TransformVec3Dir(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}

func Mat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func FpVertexToClip(v *FpVertex, useFaceN bool, fnx, fny, fnz float32) FpClipVert {
	cv := FpClipVert{
		ClipX: v.ClipX, ClipY: v.ClipY, ClipZ: v.ClipZ, ClipW: v.ClipW,
		Nx: v.Nx, Ny: v.Ny, Nz: v.Nz,
		U: v.U, V: v.V,
		Tx: v.Tx, Ty: v.Ty, Tz: v.Tz, Tw: v.Tw,
		R: v.R, G: v.G, B: v.B, Alpha: v.Alpha,
	}
	if useFaceN {
		cv.Nx, cv.Ny, cv.Nz = fnx, fny, fnz
	}
	return cv
}

// Clip at Z=0 in homogeneous coordinates. Clipping at W close to zero projects large crossing faces far beyond the viewport and loses depth precision.
func ClipNearFast(tri [3]FpClipVert, out *[4]FpClipVert) int {
	n := 0
	for i := range 3 {
		a := tri[i]
		b := tri[(i+1)%3]
		aIn := a.ClipZ >= 0
		bIn := b.ClipZ >= 0
		if aIn {
			out[n] = a
			n++
		}
		if aIn != bIn && a.ClipZ != 0 && b.ClipZ != 0 {
			t := a.ClipZ / (a.ClipZ - b.ClipZ)
			u := 1 - t
			out[n] = FpClipVert{
				ClipX: a.ClipX*u + b.ClipX*t,
				ClipY: a.ClipY*u + b.ClipY*t,
				ClipZ: 0,
				ClipW: a.ClipW*u + b.ClipW*t,
				Nx:    a.Nx*u + b.Nx*t,
				Ny:    a.Ny*u + b.Ny*t,
				Nz:    a.Nz*u + b.Nz*t,
				U:     a.U*u + b.U*t,
				V:     a.V*u + b.V*t,
				Tx:    a.Tx*u + b.Tx*t,
				Ty:    a.Ty*u + b.Ty*t,
				Tz:    a.Tz*u + b.Tz*t,
				Tw:    a.Tw*u + b.Tw*t,
				R:     a.R*u + b.R*t,
				G:     a.G*u + b.G*t,
				B:     a.B*u + b.B*t,
				Alpha: a.Alpha*u + b.Alpha*t,
			}
			n++
		}
	}
	return n
}

func ParallelRange(total, workers int, fn func(lo, hi int)) {
	if workers <= 1 || total <= 1 {
		fn(0, total)
		return
	}
	n := min(workers, total)
	chunk := (total + n - 1) / n
	var wg sync.WaitGroup
	for i := range n {
		lo := i * chunk
		if lo >= total {
			break
		}
		hi := min(total, lo+chunk)
		wg.Add(1)
		go func(a, b int) {
			defer wg.Done()
			fn(a, b)
		}(lo, hi)
	}
	wg.Wait()
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func (t *FpTri) Attributes(v0, v1, v2 *FpVertex) {
	t.U0 = v0.U
	t.V0 = v0.V
	t.U1 = v1.U
	t.V1 = v1.V
	t.U2 = v2.U
	t.V2 = v2.V
	t.Tx0 = v0.Tx
	t.Ty0 = v0.Ty
	t.Tz0 = v0.Tz
	t.Tw0 = v0.Tw
	t.Tx1 = v1.Tx
	t.Ty1 = v1.Ty
	t.Tz1 = v1.Tz
	t.Tw1 = v1.Tw
	t.Tx2 = v2.Tx
	t.Ty2 = v2.Ty
	t.Tz2 = v2.Tz
	t.Tw2 = v2.Tw
	t.R0 = v0.R
	t.G0 = v0.G
	t.B0 = v0.B
	t.Alpha0 = v0.Alpha
	t.R1 = v1.R
	t.G1 = v1.G
	t.B1 = v1.B
	t.Alpha1 = v1.Alpha
	t.R2 = v2.R
	t.G2 = v2.G
	t.B2 = v2.B
	t.Alpha2 = v2.Alpha

	t.Nx0, t.Ny0, t.Nz0 = v0.Nx, v0.Ny, v0.Nz
	t.Nx1, t.Ny1, t.Nz1 = v1.Nx, v1.Ny, v1.Nz
	t.Nx2, t.Ny2, t.Nz2 = v2.Nx, v2.Ny, v2.Nz
}
