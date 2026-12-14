package render

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/texsample"
)

// ShadingSilhouette renders a high-contrast foreground/background silhouette in FastPreview.
const ShadingSilhouette = "silhouette"

const (
	fastTileSize   = 32
	fastTilePixels = fastTileSize * fastTileSize

	fastParallelVert = 4096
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
	// Cavity enables a lightweight screen-space cavity and depth-silhouette accent for clay/matcap/lit.
	// Nil defaults to true.
	Cavity *bool
	// Workers sets the parallel worker count; <= 0 uses runtime.GOMAXPROCS(0).
	Workers int
	// TerrainCache optionally retains mip levels across sequential views.
	TerrainCache *TerrainTextureCache
}

// ValidateFastShading reports whether s is a shading mode accepted by FastPreview.
func ValidateFastShading(s string) error {
	switch s {
	case "", ShadingLit, ShadingAnime, ShadingClay, ShadingMatcap, ShadingNormal, ShadingSilhouette, ShadingUnlit, ShadingDepth:
		return nil
	default:
		return fmt.Errorf("render: fast preview shading %q must be lit, anime, clay, matcap, normal, silhouette, unlit or depth", s)
	}
}

type fpPartInfo struct {
	terrain       *previewTerrain
	projection    *meshProjection
	glass         *previewGlass
	anime         animeSurface
	mr            *texsample.Sampler
	roughOnly     bool
	alpha, cutoff float32
	blended       bool
	blend         scenemodel.MaterialBlend
	albedo        *previewAlbedo
	uvTransform   render3d.UVTransform
	nmap          *lookdevNormalMap
	baseColor     [3]float32
	hasVCol       bool
	doubleSided   bool
	cullFront     bool
}

type fpVertex struct {
	clipX, clipY, clipZ, clipW float32
	scrX, scrY, scrZ, invW     float32
	nx, ny, nz                 float32
	u, v                       float32
	tx, ty, tz, tw             float32
	r, g, b, alpha             float32
	outcode                    uint8
}

type fpTri struct {
	x0, y0, z0, invW0  float32
	x1, y1, z1, invW1  float32
	x2, y2, z2, invW2  float32
	nx0, ny0, nz0      float32
	nx1, ny1, nz1      float32
	nx2, ny2, nz2      float32
	u0, v0             float32
	u1, v1             float32
	u2, v2             float32
	tx0, ty0, tz0, tw0 float32
	tx1, ty1, tz1, tw1 float32
	tx2, ty2, tz2, tw2 float32
	r0, g0, b0, alpha0 float32
	r1, g1, b1, alpha1 float32
	r2, g2, b2, alpha2 float32
	area               float32
	minX, maxX         int32
	minY, maxY         int32
	partIdx            int32
}

func (t *fpTri) perspective(w0, w1, w2 float32) (float32, float32, float32) {
	p0 := w0 * t.invW0
	p1 := w1 * t.invW1
	p2 := w2 * t.invW2
	denom := p0 + p1 + p2

	if denom > 1e-12 {
		invD := 1 / denom
		return p0 * invD, p1 * invD, p2 * invD
	}
	return w0, w1, w2
}

func (part *fpPartInfo) sampleAlbedo(t *fpTri, a0, a1, a2, w0, w1, w2 float32) [4]float64 {
	if part.projection != nil {
		return part.projectAlbedo(t, a0, a1, a2, w0, w1, w2)
	}
	return part.sampleUV(t, a0, a1, a2, w0, w1, w2)
}

func (part *fpPartInfo) sampleUV(t *fpTri, a0, a1, a2, w0, w1, w2 float32) [4]float64 {
	uv := part.uvTransform
	raw := math3d.Vec2{X: t.u0*a0 + t.u1*a1 + t.u2*a2, Y: t.v0*a0 + t.v1*a1 + t.v2*a2}
	u := float64(raw.X*uv.Scale[0] + uv.Offset[0])
	v := float64(raw.Y*uv.Scale[1] + uv.Offset[1])
	// Keep cutout coverage and color on the same base texels in both camera and shadow passes.
	if part.cutoff > 0 || part.albedo.filtered == nil {
		return part.albedo.base.Sample(u, v, true)
	}
	dx, dy, _, _ := t.gradients(raw, w0, w1, w2)
	scale := func(d math3d.Vec2) math3d.Vec2 { return math3d.Vec2{X: d.X * uv.Scale[0], Y: d.Y * uv.Scale[1]} }
	return part.albedo.filtered.sample(u, v, scale(dx), scale(dy))
}

// Reject cutout fragments before updating depth so geometry behind a hole remains visible.
func (part *fpPartInfo) covered(t *fpTri, w0, w1, w2 float32) bool {
	return part.cutoff <= 0 || part.alphaAt(t, w0, w1, w2) >= part.cutoff
}

func (part *fpPartInfo) alphaAt(t *fpTri, w0, w1, w2 float32) float32 {
	a0, a1, a2 := t.perspective(w0, w1, w2)
	alpha := part.alpha
	if part.hasVCol {
		alpha *= t.alpha0*a0 + t.alpha1*a1 + t.alpha2*a2
	}
	if part.albedo != nil {
		alpha *= float32(part.sampleAlbedo(t, a0, a1, a2, w0, w1, w2)[3])
	}
	return alpha
}

type fpClipVert struct {
	clipX, clipY, clipZ, clipW float32
	nx, ny, nz                 float32
	u, v                       float32
	tx, ty, tz, tw             float32
	r, g, b, alpha             float32
}

const (
	ocLeft   uint8 = 1 << 0
	ocRight  uint8 = 1 << 1
	ocBottom uint8 = 1 << 2
	ocTop    uint8 = 1 << 3
	ocNear   uint8 = 1 << 4
	ocFar    uint8 = 1 << 5
)

// FastPreview renders b through cam using a pure-Go multi-core deferred visibility-buffer
// tile rasterizer. Output pixels are strictly deterministic within a GOARCH regardless of
// goroutine scheduling. Returns ErrEmptyRender alongside the cleared image when no geometry
// is visible.
func FastPreview(b *scenemodel.Built, cam *scene3d.Camera, opts FastPreviewOptions) (*image.RGBA, Stats, error) {
	// Keep the same tile origins and one neighbouring pixel for the ink edge filter when cropping.
	frame := image.Rect(0, 0, opts.W, opts.H)
	crop := opts.Region
	if crop.Empty() || crop == frame || !crop.In(frame) {
		return fastRaster(b, cam, opts, nil, crop)
	}
	if (opts.Shading == "" || opts.Shading == ShadingLit || opts.Shading == ShadingAnime) && hasPreviewGlass(b) {
		// A refracted ray can sample outside the crop.
		opts.Region = frame
	} else if opts.Shading == ShadingAnime {
		opts.Region = crop.Inset(-1).Intersect(frame)
		opts.Region.Min = opts.Region.Min.Div(fastTileSize).Mul(fastTileSize)
	} else {
		return fastRaster(b, cam, opts, nil, crop)
	}
	img, stats, err := fastRaster(b, cam, opts, nil, crop)
	if img == nil {
		return nil, stats, err
	}
	rect := crop.Sub(opts.Region.Min)
	result := img.SubImage(rect).(*image.RGBA)
	result.Rect = rect.Sub(rect.Min)
	stats.Width, stats.Height = rect.Dx(), rect.Dy()
	return result, stats, err
}

// A non-nil target uses the same skinned geometry, clipping and masked coverage for a light-space depth pass.
func fastRaster(b *scenemodel.Built, cam *scene3d.Camera, opts FastPreviewOptions, target *animeShadow, crop image.Rectangle) (*image.RGBA, Stats, error) {
	start := time.Now()
	if b == nil {
		return nil, Stats{}, errors.New("render: nil scene")
	}
	if cam == nil {
		return nil, Stats{}, errors.New("render: nil camera")
	}
	if opts.W <= 0 || opts.H <= 0 {
		return nil, Stats{}, fmt.Errorf("render: size %dx%d must be positive", opts.W, opts.H)
	}
	frame := image.Rect(0, 0, opts.W, opts.H)
	region := opts.Region
	if region == (image.Rectangle{}) {
		region = frame
	} else if region.Empty() || !region.In(frame) {
		return nil, Stats{}, fmt.Errorf("render: region %v must be non-empty and inside %dx%d", region, opts.W, opts.H)
	}
	shading := opts.Shading
	if shading == "" {
		shading = ShadingLit
	}
	if err := ValidateFastShading(shading); err != nil {
		return nil, Stats{}, err
	}
	matcap := opts.Matcap
	if matcap == "" {
		matcap = MatcapClay
	}
	var mcTex *matcapTexture
	if IsMatcapPreset(matcap) {
		matcap = strings.ToLower(strings.TrimSpace(matcap))
		if matcap == "" {
			matcap = MatcapClay
		}
	} else {
		var err error
		mcTex, err = loadMatcapTexture(strings.TrimSpace(matcap))
		if err != nil {
			return nil, Stats{}, fmt.Errorf("render: matcap must be clay, pearl, chrome, normal or a readable PNG/JPEG image file, got %q: %w", matcap, err)
		}
	}

	var anime animeFrame
	if shading == ShadingAnime {
		var err error
		anime, err = newAnimeFrame(b, cam, opts)
		if err != nil {
			return nil, Stats{}, err
		}
	}
	lit := shading == ShadingLit || shading == ShadingAnime
	w, h := region.Dx(), region.Dy()
	var out *image.RGBA
	if target == nil {
		out = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if !opts.Transparent {
		bg := rgba8(ClearColor)
		if lit && b.Environment.SkyKind == sceneformat.SkyColor {
			bg = rgba8(b.Environment.SkyClearColor)
		}
		for i := 0; i < len(out.Pix); i += 4 {
			out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
		}
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	if workers < 1 {
		workers = 1
	}

	vp := cam.ViewProj()
	if target != nil {
		vp = target.uniforms.LightViewProj
	}
	frustum := math3d.FrustumFromMat4(vp)
	camRight := cam.Right().Norm()
	camUp := cam.Up().Norm()
	camBack := cam.Forward().Scale(-1).Norm()
	fw, fh := float32(opts.W), float32(opts.H)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)

	if !opts.Transparent && lit && b.Environment.SkyCubemap != nil {
		if inv, ok := vp.Inverse(); ok {
			parallelRange(h, workers, func(lo, hi int) {
				for y := lo; y < hi; y++ {
					for x := range w {
						ndc := math3d.Vec3{X: 2*(float32(x)+offX+0.5)/fw - 1, Y: 1 - 2*(float32(y)+offY+0.5)/fh}
						near := inv.TransformPoint(ndc)
						ndc.Z = 1
						dir := inv.TransformPoint(ndc).Sub(near).Norm()
						out.SetRGBA(x, y, previewSkyColor(b.Environment.SkyCubemap.Sample(dir), b.Environment.ToneMap))
					}
				}
			})
		}
	}
	useNormalMap := shading == ShadingMatcap || shading == ShadingClay || shading == ShadingNormal || lit
	useColor := lit || shading == ShadingUnlit
	useCavity := true
	if opts.Cavity != nil {
		useCavity = *opts.Cavity
	}
	if shading == ShadingNormal || shading == ShadingSilhouette || shading == ShadingUnlit || shading == ShadingDepth {
		useCavity = false
	}

	stats := Stats{
		Width:  w,
		Height: h,
		SS:     1,
		MSAA:   1,
	}

	maps := lookdevNormalMaps{}
	var transmission *transmissionFrame
	linearMaps := make(map[*scenemodel.Texture]*texsample.Sampler)
	linearMap := func(tex *scenemodel.Texture) (*texsample.Sampler, error) {
		if cached, ok := linearMaps[tex]; ok || tex == nil {
			return cached, nil
		}
		sampler, err := texsample.New(tex)
		if err == nil {
			linearMaps[tex] = sampler
		}
		return sampler, err
	}
	projectedNormals := make(map[*scenemodel.Texture]*texsample.Sampler)
	albedos := make(map[*scenemodel.Texture]*previewAlbedo)
	if target == nil {
		opts.TerrainCache.begin()
	}
	var parts []fpPartInfo
	var tris []fpTri
	var jointMats []math3d.Mat4
	var verts []fpVertex
	var scene glassScene
	collectScene := target == nil && lit && hasPreviewGlass(b)
	if collectScene {
		scene.reserve(b, shading == ShadingAnime)
	}

	for item := range previewDrawables(b, cam.Pos, vp) {
		d := item.drawable
		if d == nil || d.Node == nil || !nodeVisible(d.Node) {
			continue
		}
		if target != nil {
			if d.Shadow == render3d.ShadowOff || d.Node.Layer&target.mask == 0 {
				continue
			}
		} else if shading == ShadingAnime && d.Shadow == render3d.ShadowOnly {
			continue
		}
		stats.TotalItems += len(d.Parts)

		outside := false
		// Drawable-level frustum culling for rigid objects with explicit non-empty bounds.
		if !item.foliage && d.Skin == nil && d.Node.LocalBounds != (math3d.AABB{}) {
			wb := d.Node.WorldBounds()
			if wb.Min.X <= wb.Max.X && wb.Min.Y <= wb.Max.Y && wb.Min.Z <= wb.Max.Z {
				if d.ExtraCullMargin > 0 {
					m := d.ExtraCullMargin
					wb.Min = wb.Min.Sub(math3d.Vec3{X: m, Y: m, Z: m})
					wb.Max = wb.Max.Add(math3d.Vec3{X: m, Y: m, Z: m})
				}
				if !frustum.IntersectsAABB(wb) {
					stats.CulledItems += len(d.Parts)
					if !collectScene {
						continue
					}
					outside = true
				}
			}
		}

		wm := item.world
		if !item.foliage {
			wm = d.Node.WorldMatrix()
		}
		nMat := lookdevNormalMatrix(wm)
		mvp := vp.Mul(wm)
		flipRigid := mat3Det(wm) < 0

		if d.Skin != nil {
			jointMats = d.Skin.JointMatrices(jointMats[:0], nil)
		}

		var terrain *previewTerrain
		if t := b.Terrains[d.Object]; !item.foliage && t != nil && target == nil && (useColor || useNormalMap) {
			terrain = newPreviewTerrain(t.Material, vp, opts.TerrainCache)
		}
		tint, tinted := d.ObjectColor()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if target != nil && p.Material.AlphaMode == render3d.AlphaBlend {
				continue
			}
			m := p.Mesh
			nv := len(m.Positions)
			if nv < 3 {
				stats.CulledItems++
				continue
			}

			indexed := len(m.Indices) >= 3
			triCount := nv / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			if triCount == 0 {
				stats.CulledItems++
				continue
			}

			if !outside {
				stats.VisibleItems++
				stats.DrawCalls++
				stats.Triangles += uint64(triCount)
			}

			var nmap *lookdevNormalMap
			triplanar := p.Material.Triplanar && terrain == nil
			if useNormalMap && !triplanar {
				nmap = maps.get(p)
			}
			hasNorm := len(m.Normals) == nv
			var albedo *previewAlbedo
			validCoords := triplanar || (!p.Material.Triplanar && len(m.UVs) == nv)
			if tex := p.Material.BaseColorTexture; useColor && (target == nil || p.Material.AlphaMode == render3d.AlphaMask) && tex != nil && validCoords {
				var cached bool
				albedo, cached = albedos[tex]
				if !cached {
					var err error
					albedo, err = opts.TerrainCache.albedo(tex, target != nil)
					if err != nil {
						return nil, Stats{}, fmt.Errorf("render: %s base color: %w", d.Object, err)
					}
					albedos[tex] = albedo
				}
			}
			var glass *previewGlass
			if lit && transmits(&p.Material) {
				if transmission == nil {
					transmission = newTransmissionFrame(cam, w, h)
					if transmission == nil {
						return nil, Stats{}, fmt.Errorf("render: transmission requires an invertible camera projection")
					}
				}
				glass = &previewGlass{factor: p.Material.Transmission, ior: p.Material.EffectiveIOR(), alphaBlend: p.Material.AlphaMode == render3d.AlphaBlend}
				mask, err := linearMap(p.Material.TransmissionTexture)
				if err != nil {
					return nil, Stats{}, fmt.Errorf("render: %s transmission: %w", d.Object, err)
				}
				glass.mask = mask
				if v := p.Material.Volume; v != (scenemodel.MaterialVolume{}) {
					glass.volume = v
					glass.worldTranspose = wm.Transpose()
					if v.ThicknessFactor > 0 {
						glass.thickness, err = linearMap(p.Material.ThicknessTexture)
						if err != nil {
							return nil, Stats{}, fmt.Errorf("render: %s thickness: %w", d.Object, err)
						}
					}
				}
			}
			var mr *texsample.Sampler
			roughOnly := p.Material.MetallicRoughnessTexture == nil
			if terrain == nil && validCoords && (glass != nil || shading == ShadingAnime) {
				tex := p.Material.MetallicRoughnessTexture
				if roughOnly {
					tex = p.Material.RoughnessTexture
				}
				var err error
				mr, err = linearMap(tex)
				if err != nil {
					return nil, Stats{}, fmt.Errorf("render: %s metallic roughness: %w", d.Object, err)
				}
			}
			hasUV := !triplanar && (mr != nil || nmap != nil || albedo != nil || terrain != nil || glass != nil) && len(m.UVs) == nv
			hasTan := nmap != nil && len(m.Tangents) == nv
			hasVCol := useColor && len(p.VertexColors) == nv
			skinned := d.Skin != nil && p.Skin != nil && len(p.Skin.Joints) == nv && len(p.Skin.Weights) == nv && len(jointMats) > 0

			var projection *meshProjection
			if triplanar {
				projection = &meshProjection{normalMatrix: nMat, normalScale: p.Material.NormalScale, skinned: skinned}
				if tex := p.Material.NormalTexture; useNormalMap && tex != nil && p.Material.NormalScale != 0 {
					normal, ok := projectedNormals[tex]
					if !ok {
						var err error
						normal, err = texsample.New(tex)
						if err != nil {
							return nil, Stats{}, fmt.Errorf("render: %s projected normal: %w", d.Object, err)
						}
						projectedNormals[tex] = normal
					}
					projection.normal = normal
				}
			}
			bc := partLinearBaseColor(p.Material.BaseColor)
			if useColor && tinted {
				bc[0] *= tint.X
				bc[1] *= tint.Y
				bc[2] *= tint.Z
			}
			var cutoff float32
			if useColor && p.Material.AlphaMode == render3d.AlphaMask {
				cutoff = p.Material.AlphaCutoff
			}
			var tag float32
			if shading == ShadingAnime {
				kind, err := animeKind(b, d, p, item.foliage)
				if err != nil {
					return nil, Stats{}, err
				}
				tag = render3d.PackAnimeCustomTag(kind, 0)
			}
			partIdx := int32(len(parts))
			parts = append(parts, fpPartInfo{
				terrain:     terrain,
				projection:  projection,
				anime:       animeSurface{tag: tag, metallic: p.Material.Metallic, roughness: p.Material.Roughness, emissive: p.Material.Emissive},
				nmap:        nmap,
				alpha:       p.Material.BaseColor.W,
				glass:       glass,
				mr:          mr,
				roughOnly:   roughOnly,
				blended:     glass != nil || useColor && p.Material.AlphaMode == render3d.AlphaBlend,
				blend:       p.Material.Blend,
				cutoff:      cutoff,
				albedo:      albedo,
				uvTransform: p.Material.UVTransform.Normalized(),
				baseColor:   bc,
				hasVCol:     hasVCol,
				doubleSided: p.Material.DoubleSided,
				cullFront:   p.Material.CullFront,
			})

			if cap(verts) < nv {
				verts = make([]fpVertex, nv)
			} else {
				verts = verts[:nv]
			}

			var viewPoints, exitNormals []math3d.Vec3
			var view math3d.Mat4
			captureShell := glass != nil && glass.volume.ThicknessFactor > 0 && !p.Material.CullFront && p.Material.AlphaMode != render3d.AlphaMask && triCount >= 4
			if captureShell || collectScene {
				view = cam.ViewMatrix()
				viewPoints = make([]math3d.Vec3, nv)
				if captureShell && hasNorm {
					exitNormals = make([]math3d.Vec3, nv)
				}
			}
			transformVertRange := func(lo, hi int) {
				for vi := lo; vi < hi; vi++ {
					pos := m.Positions[vi]
					var clip math3d.Vec4
					var wn math3d.Vec3
					var wt math3d.Vec4

					if skinned {
						jm := blendSkinMatrix(p.Skin.Joints[vi], p.Skin.Weights[vi], jointMats)
						wp := jm.TransformPoint(pos)
						if viewPoints != nil {
							viewPoints[vi] = view.TransformPoint(wp)
						}
						clip = vp.MulVec4(wp.Vec4(1))
						if hasNorm {
							localN := m.Normals[vi]
							if projection != nil && projection.normal != nil {
								// Apply the joint transform to the perturbed bind-space normal.
								localN = projection.perturb(pos, localN, p.Material.UVTransform.Normalized())
							}
							wn = transformVec3Dir(jm, localN)
							if wn.LenSq() > 1e-12 {
								wn = wn.Norm()
							}
						}
						if hasTan {
							tg := m.Tangents[vi]
							td := transformVec3Dir(jm, math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z})
							wt = math3d.Vec4{X: td.X, Y: td.Y, Z: td.Z, W: tg.W}
						}
					} else {
						clip = mvp.MulVec4(pos.Vec4(1))
						if viewPoints != nil {
							viewPoints[vi] = view.TransformPoint(wm.TransformPoint(pos))
						}
						if hasNorm {
							wn = mulNormMat(nMat, m.Normals[vi])
							if wn.LenSq() > 1e-12 {
								wn = wn.Norm()
							}
						}
						if hasTan {
							tg := m.Tangents[vi]
							td := transformVec3Dir(wm, math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z})
							wt = math3d.Vec4{X: td.X, Y: td.Y, Z: td.Z, W: tg.W}
						}
					}

					var oc uint8
					if clip.W <= 0 || clip.Z < 0 {
						oc |= ocNear
					}
					if clip.Z > clip.W {
						oc |= ocFar
					}
					if clip.X < -clip.W {
						oc |= ocLeft
					}
					if clip.X > clip.W {
						oc |= ocRight
					}
					if clip.Y < -clip.W {
						oc |= ocBottom
					}
					if clip.Y > clip.W {
						oc |= ocTop
					}

					v := fpVertex{
						clipX: clip.X, clipY: clip.Y, clipZ: clip.Z, clipW: clip.W,
						nx: wn.X, ny: wn.Y, nz: wn.Z,
						outcode: oc,
					}
					if oc&ocNear == 0 {
						invW := 1 / clip.W
						v.invW = invW
						v.scrX = (clip.X*invW + 1) * 0.5 * fw
						v.scrY = (1 - clip.Y*invW) * 0.5 * fh
						v.scrZ = clip.Z * invW
					}
					if hasUV {
						uv := m.UVs[vi]
						v.u, v.v = uv.X, uv.Y
					}
					if hasTan {
						v.tx, v.ty, v.tz, v.tw = wt.X, wt.Y, wt.Z, wt.W
					}
					if projection != nil {
						// Triplanar materials use the six UV/tangent interpolants for bind-space position and normal, including during near clipping.
						v.u, v.v, v.tx = pos.X, pos.Y, pos.Z
						if hasNorm {
							n := m.Normals[vi]
							v.ty, v.tz, v.tw = n.X, n.Y, n.Z
						}
					}
					if hasVCol {
						vc := p.VertexColors[vi]
						v.r, v.g, v.b, v.alpha = vc.X, vc.Y, vc.Z, vc.W
					} else {
						v.r, v.g, v.b, v.alpha = 1, 1, 1, 1
					}
					if exitNormals != nil {
						exitNormals[vi] = view.TransformDir(wn)
					}
					verts[vi] = v
				}
			}

			if workers > 1 && nv >= fastParallelVert {
				parallelRange(nv, workers, transformVertRange)
			} else {
				transformVertRange(0, nv)
			}

			flipWinding := !skinned && flipRigid
			cullBack := !p.Material.DoubleSided && (target == nil || d.Shadow != render3d.ShadowDoubleSided)
			if collectScene {
				scene.add(viewPoints, verts, m.Indices, partIdx, flipWinding)
			}
			if captureShell {
				glass.shell = newGlassShell(viewPoints, exitNormals, m.Indices)
				if glass.shell != nil {
					cullBack = true
				}
			}
			if outside {
				continue
			}
			wantPositiveArea := p.Material.CullFront != flipWinding

			// Assemble triangles, frustum-cull, near-clip, and backface-cull.
			// For large meshes, split into deterministic chunks in parallel, then append in chunk order.
			assembleChunk := func(dst *[]fpTri, tLo, tHi int) {
				var clipBuf [4]fpClipVert
				for ti := tLo; ti < tHi; ti++ {
					var i0, i1, i2 int
					if indexed {
						base := ti * 3
						i0, i1, i2 = int(m.Indices[base]), int(m.Indices[base+1]), int(m.Indices[base+2])
					} else {
						base := ti * 3
						i0, i1, i2 = base, base+1, base+2
					}
					if i0 >= nv || i1 >= nv || i2 >= nv {
						continue
					}
					v0, v1, v2 := &verts[i0], &verts[i1], &verts[i2]
					if (v0.outcode & v1.outcode & v2.outcode) != 0 {
						continue
					}

					// Fallback face normal if mesh lacks vertex normals.
					var fnx, fny, fnz float32
					needFaceN := !hasNorm
					if needFaceN {
						var p0, p1, p2 math3d.Vec3
						if skinned {
							p0 = blendSkinMatrix(p.Skin.Joints[i0], p.Skin.Weights[i0], jointMats).TransformPoint(m.Positions[i0])
							p1 = blendSkinMatrix(p.Skin.Joints[i1], p.Skin.Weights[i1], jointMats).TransformPoint(m.Positions[i1])
							p2 = blendSkinMatrix(p.Skin.Joints[i2], p.Skin.Weights[i2], jointMats).TransformPoint(m.Positions[i2])
						} else {
							p0 = wm.TransformPoint(m.Positions[i0])
							p1 = wm.TransformPoint(m.Positions[i1])
							p2 = wm.TransformPoint(m.Positions[i2])
						}
						fn, ok := triNormal(p0, p1, p2)
						if !ok {
							continue
						}
						fn = fn.Norm()
						fnx, fny, fnz = fn.X, fn.Y, fn.Z
					}

					if (v0.outcode|v1.outcode|v2.outcode)&ocNear == 0 {
						area := (v1.scrX-v0.scrX)*(v2.scrY-v0.scrY) - (v1.scrY-v0.scrY)*(v2.scrX-v0.scrX)
						if area > -1e-4 && area < 1e-4 {
							continue
						}
						if cullBack {
							if wantPositiveArea {
								if area <= 0 {
									continue
								}
							} else {
								if area >= 0 {
									continue
								}
							}
						}
						minXf := min(v0.scrX, min(v1.scrX, v2.scrX))
						maxXf := max(v0.scrX, max(v1.scrX, v2.scrX))
						minYf := min(v0.scrY, min(v1.scrY, v2.scrY))
						maxYf := max(v0.scrY, max(v1.scrY, v2.scrY))
						minX := max(0, int(math.Floor(float64(minXf)))-region.Min.X)
						maxX := min(w-1, int(math.Ceil(float64(maxXf)))-region.Min.X)
						minY := max(0, int(math.Floor(float64(minYf)))-region.Min.Y)
						maxY := min(h-1, int(math.Ceil(float64(maxYf)))-region.Min.Y)
						if minX > maxX || minY > maxY {
							continue
						}

						ft := fpTri{
							x0: v0.scrX, y0: v0.scrY, z0: v0.scrZ, invW0: v0.invW,
							x1: v1.scrX, y1: v1.scrY, z1: v1.scrZ, invW1: v1.invW,
							x2: v2.scrX, y2: v2.scrY, z2: v2.scrZ, invW2: v2.invW,
							area:    area,
							minX:    int32(minX),
							maxX:    int32(maxX),
							minY:    int32(minY),
							maxY:    int32(maxY),
							partIdx: partIdx,
						}
						ft.attributes(v0, v1, v2)
						if needFaceN {
							ft.nx0, ft.ny0, ft.nz0 = fnx, fny, fnz
							ft.nx1, ft.ny1, ft.nz1 = fnx, fny, fnz
							ft.nx2, ft.ny2, ft.nz2 = fnx, fny, fnz
						}
						*dst = append(*dst, ft)
						continue
					}

					// Slow path: near-plane clipping (stack-allocated, zero heap allocs).
					var inTri [3]fpClipVert
					inTri[0] = fpVertexToClip(v0, needFaceN, fnx, fny, fnz)
					inTri[1] = fpVertexToClip(v1, needFaceN, fnx, fny, fnz)
					inTri[2] = fpVertexToClip(v2, needFaceN, fnx, fny, fnz)
					nClip := clipNearFast(inTri, &clipBuf)
					if nClip < 3 {
						continue
					}
					for k := 1; k+1 < nClip; k++ {
						c0, c1, c2 := &clipBuf[0], &clipBuf[k], &clipBuf[k+1]
						if c0.clipW <= 0 || c1.clipW <= 0 || c2.clipW <= 0 {
							continue
						}
						invW0, invW1, invW2 := 1/c0.clipW, 1/c1.clipW, 1/c2.clipW
						x0, y0, z0 := (c0.clipX*invW0+1)*0.5*fw, (1-c0.clipY*invW0)*0.5*fh, c0.clipZ*invW0
						x1, y1, z1 := (c1.clipX*invW1+1)*0.5*fw, (1-c1.clipY*invW1)*0.5*fh, c1.clipZ*invW1
						x2, y2, z2 := (c2.clipX*invW2+1)*0.5*fw, (1-c2.clipY*invW2)*0.5*fh, c2.clipZ*invW2
						area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
						if area > -1e-4 && area < 1e-4 {
							continue
						}
						if cullBack {
							if wantPositiveArea {
								if area <= 0 {
									continue
								}
							} else {
								if area >= 0 {
									continue
								}
							}
						}
						minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2)))))-region.Min.X)
						maxX := min(w-1, int(math.Ceil(float64(max(x0, max(x1, x2)))))-region.Min.X)
						minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2)))))-region.Min.Y)
						maxY := min(h-1, int(math.Ceil(float64(max(y0, max(y1, y2)))))-region.Min.Y)
						if minX > maxX || minY > maxY {
							continue
						}
						*dst = append(*dst, fpTri{
							x0: x0, y0: y0, z0: z0, invW0: invW0,
							x1: x1, y1: y1, z1: z1, invW1: invW1,
							x2: x2, y2: y2, z2: z2, invW2: invW2,
							nx0: c0.nx, ny0: c0.ny, nz0: c0.nz,
							nx1: c1.nx, ny1: c1.ny, nz1: c1.nz,
							nx2: c2.nx, ny2: c2.ny, nz2: c2.nz,
							u0: c0.u, v0: c0.v,
							u1: c1.u, v1: c1.v,
							u2: c2.u, v2: c2.v,
							tx0: c0.tx, ty0: c0.ty, tz0: c0.tz, tw0: c0.tw,
							tx1: c1.tx, ty1: c1.ty, tz1: c1.tz, tw1: c1.tw,
							tx2: c2.tx, ty2: c2.ty, tz2: c2.tz, tw2: c2.tw,
							r0: c0.r, g0: c0.g, b0: c0.b, alpha0: c0.alpha,
							r1: c1.r, g1: c1.g, b1: c1.b, alpha1: c1.alpha,
							r2: c2.r, g2: c2.g, b2: c2.b, alpha2: c2.alpha,
							area:    area,
							minX:    int32(minX),
							maxX:    int32(maxX),
							minY:    int32(minY),
							maxY:    int32(maxY),
							partIdx: partIdx,
						})
					}
				}
			}

			if workers > 1 && triCount >= fastParallelVert {
				chunkTris := make([][]fpTri, workers)
				var wg sync.WaitGroup
				chunkSize := (triCount + workers - 1) / workers
				for wi := range workers {
					tLo := wi * chunkSize
					if tLo >= triCount {
						break
					}
					tHi := min(triCount, tLo+chunkSize)
					wg.Add(1)
					go func(idx, lo, hi int) {
						defer wg.Done()
						local := make([]fpTri, 0, (hi-lo)/2+16)
						assembleChunk(&local, lo, hi)
						chunkTris[idx] = local
					}(wi, tLo, tHi)
				}
				wg.Wait()
				totalNew := 0
				for _, ct := range chunkTris {
					totalNew += len(ct)
				}
				if cap(tris)-len(tris) < totalNew {
					grown := make([]fpTri, len(tris), len(tris)+totalNew)
					copy(grown, tris)
					tris = grown
				}
				for _, ct := range chunkTris {
					tris = append(tris, ct...)
				}
			} else {
				assembleChunk(&tris, 0, triCount)
			}
		}
	}

	if len(tris) == 0 {
		stats.Elapsed = time.Since(start)
		return out, stats, ErrEmptyRender
	}

	// Stage 2: Deterministic tile binning into 32x32 screen-space tiles.
	tilesX := (w + fastTileSize - 1) / fastTileSize
	tilesY := (h + fastTileSize - 1) / fastTileSize
	numTiles := tilesX * tilesY

	// Bin in parallel across triangle chunks, keeping per-chunk bins separate so each tile
	// visits triangles in strictly deterministic global order (chunk 0..numBinWorkers-1).
	numBinWorkers := 1
	if workers > 1 && len(tris) >= fastParallelVert {
		numBinWorkers = min(workers, 8)
	}
	chunkBins := make([][][]int32, numBinWorkers)
	if numBinWorkers == 1 {
		bins := make([][]int32, numTiles)
		for ti := range tris {
			t := &tris[ti]
			tx0, tx1 := int(t.minX)/fastTileSize, int(t.maxX)/fastTileSize
			ty0, ty1 := int(t.minY)/fastTileSize, int(t.maxY)/fastTileSize
			for ty := ty0; ty <= ty1; ty++ {
				row := ty * tilesX
				for tx := tx0; tx <= tx1; tx++ {
					bins[row+tx] = append(bins[row+tx], int32(ti))
				}
			}
		}
		chunkBins[0] = bins
	} else {
		var wg sync.WaitGroup
		chunkSize := (len(tris) + numBinWorkers - 1) / numBinWorkers
		for wi := range numBinWorkers {
			lo := wi * chunkSize
			if lo >= len(tris) {
				continue
			}
			hi := min(len(tris), lo+chunkSize)
			wg.Add(1)
			go func(idx, tLo, tHi int) {
				defer wg.Done()
				bins := make([][]int32, numTiles)
				for ti := tLo; ti < tHi; ti++ {
					t := &tris[ti]
					tx0, tx1 := int(t.minX)/fastTileSize, int(t.maxX)/fastTileSize
					ty0, ty1 := int(t.minY)/fastTileSize, int(t.maxY)/fastTileSize
					for ty := ty0; ty <= ty1; ty++ {
						row := ty * tilesX
						for tx := tx0; tx <= tx1; tx++ {
							bins[row+tx] = append(bins[row+tx], int32(ti))
						}
					}
				}
				chunkBins[idx] = bins
			}(wi, lo, hi)
		}
		wg.Wait()
	}

	// Optional full-frame depth + view-normal buffers for seamless cross-tile screen-space cavity.
	var zFull []float32
	var vnFull [][3]float32
	if useCavity {
		nPix := w * h
		zFull = make([]float32, nPix)
		vnFull = make([][3]float32, nPix)
		for i := range zFull {
			zFull[i] = 2.0
		}
	}

	// Both passes use the same material evaluation at the fragment's own depth.
	shade := func(t *fpTri, z, w0, w1 float32, x, y int, ray *sceneSample) (color.RGBA, math3d.Vec3, float32) {
		alpha := parts[t.partIdx].alpha
		w2 := 1 - w0 - w1

		a0, a1, a2 := t.perspective(w0, w1, w2)
		var c color.RGBA
		var vn math3d.Vec3

		if shading == ShadingSilhouette {
			c = color.RGBA{R: 232, G: 236, B: 244, A: 255}
		} else if shading == ShadingDepth {
			// Invert NDC depth [0..1] so nearer surfaces are brighter.
			g := clampByte(float64(1-z) * 255)
			c = color.RGBA{R: g, G: g, B: g, A: 255}
		} else {
			norm := math3d.Vec3{
				X: t.nx0*a0 + t.nx1*a1 + t.nx2*a2,
				Y: t.ny0*a0 + t.ny1*a1 + t.ny2*a2,
				Z: t.nz0*a0 + t.nz1*a1 + t.nz2*a2,
			}
			if norm.LenSq() > 1e-12 {
				norm = norm.Norm()
			}
			part := &parts[t.partIdx]
			var surface render3d.TerrainEvalResult
			if part.terrain != nil {
				uv := math3d.Vec2{X: t.u0*a0 + t.u1*a1 + t.u2*a2, Y: t.v0*a0 + t.v1*a1 + t.v2*a2}
				ndc := math3d.Vec3{X: 2*(float32(x)+offX+.5)/fw - 1, Y: 1 - 2*(float32(y)+offY+.5)/fh, Z: z}
				if ray != nil {
					ndc = transmission.proj.TransformPoint(ray.point)
				}
				surface = part.terrain.evaluate(uv, norm, ndc, t.terrainFootprint(uv, w0, w1, w2, fw, fh))
				norm = surface.Normal
			}
			if proj := part.projection; proj != nil && proj.normal != nil && !proj.skinned {
				local := proj.perturb(t.localPosition(a0, a1, a2), t.localNormal(a0, a1, a2), part.uvTransform)
				if wn := mulNormMat(proj.normalMatrix, local); wn.LenSq() > 1e-12 {
					norm = wn.Norm()
				}
			}
			if part.nmap != nil {
				uv := math3d.Vec2{
					X: t.u0*a0 + t.u1*a1 + t.u2*a2,
					Y: t.v0*a0 + t.v1*a1 + t.v2*a2,
				}
				tan := math3d.Vec4{
					X: t.tx0*a0 + t.tx1*a1 + t.tx2*a2,
					Y: t.ty0*a0 + t.ty1*a1 + t.ty2*a2,
					Z: t.tz0*a0 + t.tz1*a1 + t.tz2*a2,
					W: t.tw0*a0 + t.tw1*a1 + t.tw2*a2,
				}
				norm = part.nmap.perturb(norm, tan, uv)
			}
			vn = math3d.Vec3{
				X: norm.Dot(camRight),
				Y: norm.Dot(camUp),
				Z: norm.Dot(camBack),
			}
			if vn.LenSq() > 1e-12 {
				vn = vn.Norm()
			}
			switch shading {
			case ShadingMatcap:
				if mcTex != nil {
					c = mcTex.sample(vn)
				} else {
					c = sampleMatcap(vn, matcap)
				}
			case ShadingClay:
				c = sampleFastClay(vn)
			case ShadingNormal:
				c = color.RGBA{
					R: clampByte((float64(norm.X)*0.5 + 0.5) * 255),
					G: clampByte((float64(norm.Y)*0.5 + 0.5) * 255),
					B: clampByte((float64(norm.Z)*0.5 + 0.5) * 255),
					A: 255,
				}
			case ShadingUnlit, ShadingLit, ShadingAnime:
				r, g, bl := part.baseColor[0], part.baseColor[1], part.baseColor[2]
				if part.terrain != nil {
					r *= surface.BaseColor.X
					g *= surface.BaseColor.Y
					bl *= surface.BaseColor.Z
				}
				if part.hasVCol {
					alpha *= t.alpha0*a0 + t.alpha1*a1 + t.alpha2*a2
					r *= t.r0*a0 + t.r1*a1 + t.r2*a2
					g *= t.g0*a0 + t.g1*a1 + t.g2*a2
					bl *= t.b0*a0 + t.b1*a1 + t.b2*a2
				}
				if part.albedo != nil {
					sample := part.sampleAlbedo(t, a0, a1, a2, w0, w1, w2)
					alpha *= float32(sample[3])
					r *= float32(sample[0])
					g *= float32(sample[1])
					bl *= float32(sample[2])
				}
				paint := part.anime
				if part.terrain != nil {
					paint.metallic, paint.roughness = surface.Metallic, surface.Roughness
				} else if part.mr != nil {
					value := part.sampleLinearMap(part.mr, t, a0, a1, a2)
					if part.roughOnly {
						paint.roughness *= value.X
					} else {
						paint.roughness *= value.Y
						paint.metallic *= value.Z
					}
				}
				if shading == ShadingAnime {
					if ray != nil {
						world := cam.Pos.Add(transmission.toWorld.TransformDir(ray.point))
						view := transmission.toWorld.TransformDir(ray.direction).Scale(-1)
						c = anime.shadeSurface(world, view, norm, math3d.Vec3{X: r, Y: g, Z: bl}, paint, world.Sub(cam.Pos).Len(), 0)
					} else {
						c = anime.shade(float32(x)+offX, float32(y)+offY, z, norm, math3d.Vec3{X: r, Y: g, Z: bl}, paint)
					}
				} else if shading == ShadingUnlit {
					c = linearToSRGB8(r, g, bl)
				} else {
					c = sampleFastLit(vn, r, g, bl)
				}
				if part.glass != nil {
					c = transmission.transmit(x, y, z, vn, math3d.Vec3{X: r, Y: g, Z: bl}, c, part.glass, paint, part.transmissionAt(t, a0, a1, a2), part.worldThickness(t, norm, a0, a1, a2), t.partIdx, ray)
					if !part.glass.alphaBlend {
						alpha = 1
					}
				}
			}
		}

		return c, vn, alpha
	}

	// Stage 3: Parallel deferred tile rasterization.
	var anyDrew atomic.Bool
	mixedLayers := false
	raster := func(backgroundOnly bool) {
		var nextTile atomic.Int32

		rasterWorkers := min(workers, numTiles)
		var wg sync.WaitGroup
		wg.Add(rasterWorkers)
		worker := func() {
			defer wg.Done()
			var (
				layers  *fpLayers
				tileZ   [fastTilePixels]float32
				tileTri [fastTilePixels]int32
				tileW0  [fastTilePixels]float32
				tileW1  [fastTilePixels]float32
			)
			localDrew := false
			for {
				tIdx := int(nextTile.Add(1) - 1)
				if tIdx >= numTiles {
					break
				}
				hasAny := false
				for ci := range chunkBins {
					if chunkBins[ci] != nil && len(chunkBins[ci][tIdx]) > 0 {
						hasAny = true
						break
					}
				}
				if !hasAny {
					continue
				}

				tx := tIdx % tilesX
				ty := tIdx / tilesX
				xStart := tx * fastTileSize
				yStart := ty * fastTileSize
				xEnd := min(w, xStart+fastTileSize)
				yEnd := min(h, yStart+fastTileSize)
				tw := xEnd - xStart
				th := yEnd - yStart

				for i := range th * tw {
					tileZ[i] = 2.0
					if transmission != nil && !backgroundOnly {
						tileZ[i] = transmission.depth[(yStart+i/tw)*w+xStart+i%tw]
					}
					tileTri[i] = -1
				}

				// Rasterize all triangles overlapping this tile in strictly deterministic order.
				for ci := range chunkBins {
					bins := chunkBins[ci]
					if bins == nil {
						continue
					}
					for _, triID := range bins[tIdx] {
						t := &tris[triID]
						if transmission != nil && parts[t.partIdx].blended == backgroundOnly {
							continue
						}
						minX := max(xStart, int(t.minX))
						maxX := min(xEnd-1, int(t.maxX))
						minY := max(yStart, int(t.minY))
						maxY := min(yEnd-1, int(t.maxY))
						if minX > maxX || minY > maxY {
							continue
						}

						invArea := 1 / t.area
						// Edge function coefficients (pre-multiplied by invArea so inside <=> w0,w1,w2 >= -eps).
						// w0(px,py) = ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
						//           = (y1-y2)*invArea*px + (x2-x1)*invArea*py + (x1*y2 - y1*x2)*invArea
						dW0dx := (t.y1 - t.y2) * invArea
						dW0dy := (t.x2 - t.x1) * invArea
						dW1dx := (t.y2 - t.y0) * invArea
						dW1dy := (t.x0 - t.x2) * invArea

						px0 := float32(minX+region.Min.X) + 0.5
						py0 := float32(minY+region.Min.Y) + 0.5
						w0Row := ((t.x1-px0)*(t.y2-py0) - (t.y1-py0)*(t.x2-px0)) * invArea
						w1Row := ((t.x2-px0)*(t.y0-py0) - (t.y2-py0)*(t.x0-px0)) * invArea

						z0, z1, z2 := t.z0, t.z1, t.z2
						const edgeEps = float32(-1e-5)

						for y := minY; y <= maxY; y++ {
							w0 := w0Row
							w1 := w1Row
							rowOff := (y - yStart) * tw
							for x := minX; x <= maxX; x++ {
								w2 := 1 - w0 - w1
								if w0 >= edgeEps && w1 >= edgeEps && w2 >= edgeEps {
									z := w0*z0 + w1*z1 + w2*z2
									if z >= 0 && z <= 1 {
										li := rowOff + (x - xStart)
										// Strict '<' preserves deterministic tie-breaking by triangle order.
										if parts[t.partIdx].blended {
											if z < tileZ[li] && t.ownsSample(float32(x+region.Min.X)+.5, float32(y+region.Min.Y)+.5) && parts[t.partIdx].covered(t, w0, w1, w2) {
												if layers == nil {
													layers = new(fpLayers)
												}
												layers[li] = append(layers[li], fpLayer{triID, z, w0, w1})
											}
										} else if z < tileZ[li] && parts[t.partIdx].covered(t, w0, w1, w2) {
											tileZ[li] = z
											tileTri[li] = triID
											tileW0[li] = w0
											tileW1[li] = w1
										}
									}
								}
								w0 += dW0dx
								w1 += dW1dx
							}
							w0Row += dW0dy
							w1Row += dW1dy
						}
					}
				}

				if target != nil {
					for ly := range th {
						start := (yStart+ly)*w + xStart
						for lx := range tw {
							i := ly*tw + lx
							if tileTri[i] >= 0 {
								target.grid.Depths[start+lx] = tileZ[i]
								localDrew = true
							}
						}
					}
					continue
				}
				// Shade the nearest opaque surface first, then the visible transparent fragments from back to front.
				for ly := range th {
					y := yStart + ly
					lRow := ly * tw
					imgRow := y * out.Stride
					bufRow := y * w
					for lx := range tw {
						li := lRow + lx
						var visible []fpLayer
						if layers != nil {
							visible = layers.visible(li, tileZ[li])
						}
						if tileTri[li] < 0 && len(visible) == 0 {
							continue
						}
						x := xStart + lx
						off := imgRow + x*4
						if !backgroundOnly && transmission != nil && (mixedLayers || len(visible) > 1) {
							transmission.tiles[tIdx].collect(ly*fastTileSize+lx, visible, tris, parts, out.RGBAAt(x, y))
							continue
						}
						var c color.RGBA
						var vn math3d.Vec3
						z := tileZ[li]
						drew := tileTri[li] >= 0
						if drew {
							c, vn, _ = shade(&tris[tileTri[li]], z, tileW0[li], tileW1[li], x, y, nil)
						}
						if len(visible) > 0 {
							if !drew {
								c = out.RGBAAt(x, y)
							}
							var composite fpComposite
							composite.over(c, float64(c.A)/255, scenemodel.MaterialBlendNormal)
							for _, f := range visible {
								src, n, alpha := shade(&tris[f.tri], f.z, f.w0, f.w1, x, y, nil)
								mode := parts[tris[f.tri].partIdx].blend
								if !composite.blendVisible(src, alpha, mode) {
									continue
								}
								z, vn, drew = f.z, n, true
							}
							c = composite.rgba()
						}
						if drew {
							out.Pix[off+0], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3] = c.R, c.G, c.B, c.A
							if useCavity {
								bi := bufRow + x
								zFull[bi] = z
								vnFull[bi] = [3]float32{vn.X, vn.Y, vn.Z}
							}
							if backgroundOnly {
								transmission.depth[bufRow+x] = z
							}
							localDrew = localDrew || crop.Empty() || image.Pt(x, y).Add(region.Min).In(crop)
						}
					}
				}
			}
			if localDrew {
				anyDrew.Store(true)
			}
		}
		for range rasterWorkers {
			go worker()
		}
		wg.Wait()
	}
	if transmission != nil {
		blended := 0
		for i := range parts {
			if parts[i].blended {
				blended++
			}
		}
		mixedLayers = blended > 1
		transmission.tiles = make([]glassTile, numTiles)
		transmission.columns = tilesX
		transmission.toWorld = cam.ViewMatrix().Transpose()
		if len(scene.faces) > 0 {
			scene.prepare(parts, transmission.toWorld, func(t fpTri, u, v float32, ray sceneSample) (color.RGBA, float32) {
				c, _, alpha := shade(&t, 0, u, v, 0, 0, &ray)
				return c, alpha
			})
			transmission.scene = &scene
		}
		if !opts.Transparent && b.Environment.SkyCubemap != nil {
			transmission.environment = &b.Environment
		}
		raster(true)
		transmission.background = image.NewRGBA(out.Bounds())
		copy(transmission.background.Pix, out.Pix)
	}
	raster(false)
	if transmission != nil {
		transmission.resolve(workers, func(f *glassFragment, composite *fpComposite, x, y int) {
			src, n, alpha := shade(&tris[f.tri], f.z, f.w0, f.w1, x, y, nil)
			if !composite.blendVisible(src, alpha, parts[f.part].blend) {
				return
			}
			f.result = composite.rgba()
			f.valid = true
			out.SetRGBA(x, y, f.result)
			if useCavity {
				zFull[y*w+x] = f.z
				vnFull[y*w+x] = [3]float32{n.X, n.Y, n.Z}
			}
			if !anyDrew.Load() && (crop.Empty() || image.Pt(x, y).Add(region.Min).In(crop)) {
				anyDrew.Store(true)
			}
		})
	}

	if !anyDrew.Load() {
		stats.Elapsed = time.Since(start)
		return out, stats, ErrEmptyRender
	}

	// Stage 4: Lightweight screen-space cavity (ridge/valley) & depth-silhouette accent.
	if useCavity {
		applyFastCavity(out, zFull, vnFull, w, h, workers)
	}

	stats.Elapsed = time.Since(start)
	return out, stats, nil
}

// sampleFastClay shades a view-space normal with neutral warm-grey studio clay lighting.
func sampleFastClay(vn math3d.Vec3) color.RGBA {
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
		R: clampByte(math.Pow(math.Min(1, r), 1/2.2) * 255),
		G: clampByte(math.Pow(math.Min(1, g), 1/2.2) * 255),
		B: clampByte(math.Pow(math.Min(1, b), 1/2.2) * 255),
		A: 255,
	}
}

// sampleFastLit shades a view-space normal and linear base color with 3-point studio lighting.
func sampleFastLit(vn math3d.Vec3, br, bg, bb float32) color.RGBA {
	nx, ny, nz := float64(vn.X), float64(vn.Y), math.Abs(float64(vn.Z))
	key := math.Max(0, (nx*0.48+ny*0.64+nz*0.60+0.15)/1.15)
	fill := math.Max(0, -nx*0.55+ny*0.20+nz*0.81)
	rim := math.Pow(1-nz, 2.6) * 0.22
	spec := math.Pow(math.Max(0, nx*0.35+ny*0.55+nz*0.76), 24) * 0.16

	lr := float64(br)*(0.14+0.74*key*1.03+0.14*fill*0.92) + rim*0.18 + spec
	lg := float64(bg)*(0.14+0.74*key*1.00+0.14*fill*0.97) + rim*0.20 + spec
	lb := float64(bb)*(0.14+0.74*key*0.95+0.14*fill*1.06) + rim*0.24 + spec
	return linearToSRGB8(float32(lr), float32(lg), float32(lb))
}

// A monotone transfer curve rounds to a single byte throughout any interval whose endpoints agree.
var previewGamma = func() [4097]uint8 {
	var table [4097]uint8
	for i := range table {
		table[i] = clampByte(math.Pow(float64(i)/4096, 1/2.2) * 255)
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
	return clampByte(math.Pow(float64(x), 1/2.2) * 255)
}

func linearToSRGB8(r, g, b float32) color.RGBA {
	return color.RGBA{R: previewChannel(r), G: previewChannel(g), B: previewChannel(b), A: 255}
}

// Keep cavity highlights within the premultiplied alpha of the composited surface.
func applyFastCavity(out *image.RGBA, zbuf []float32, vn [][3]float32, w, h, workers int) {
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
				out.Pix[off+0] = min(out.Pix[off+3], clampByte(float64(out.Pix[off+0])*float64(mul)))
				out.Pix[off+1] = min(out.Pix[off+3], clampByte(float64(out.Pix[off+1])*float64(mul)))
				out.Pix[off+2] = min(out.Pix[off+3], clampByte(float64(out.Pix[off+2])*float64(mul)))
			}
		}
	}
	if workers > 1 && h >= 64 {
		parallelRange(h, workers, processRows)
	} else {
		processRows(0, h)
	}
}

func partLinearBaseColor(bc math3d.Vec4) [3]float32 {
	if bc.X == 0 && bc.Y == 0 && bc.Z == 0 && bc.W == 0 {
		return [3]float32{0.8, 0.8, 0.8}
	}
	return [3]float32{bc.X, bc.Y, bc.Z}
}

func blendSkinMatrix(joints [4]uint16, weights math3d.Vec4, mats []math3d.Mat4) math3d.Mat4 {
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

func transformVec3Dir(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: m[0]*v.X + m[4]*v.Y + m[8]*v.Z,
		Y: m[1]*v.X + m[5]*v.Y + m[9]*v.Z,
		Z: m[2]*v.X + m[6]*v.Y + m[10]*v.Z,
	}
}

func mat3Det(m math3d.Mat4) float32 {
	a, b, c := m[0], m[4], m[8]
	d, e, f := m[1], m[5], m[9]
	g, h, i := m[2], m[6], m[10]
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

func fpVertexToClip(v *fpVertex, useFaceN bool, fnx, fny, fnz float32) fpClipVert {
	cv := fpClipVert{
		clipX: v.clipX, clipY: v.clipY, clipZ: v.clipZ, clipW: v.clipW,
		nx: v.nx, ny: v.ny, nz: v.nz,
		u: v.u, v: v.v,
		tx: v.tx, ty: v.ty, tz: v.tz, tw: v.tw,
		r: v.r, g: v.g, b: v.b, alpha: v.alpha,
	}
	if useFaceN {
		cv.nx, cv.ny, cv.nz = fnx, fny, fnz
	}
	return cv
}

// Clip at Z=0 in homogeneous coordinates. Clipping at W close to zero projects large crossing faces far beyond the viewport and loses depth precision.
func clipNearFast(tri [3]fpClipVert, out *[4]fpClipVert) int {
	n := 0
	for i := range 3 {
		a := tri[i]
		b := tri[(i+1)%3]
		aIn := a.clipZ >= 0
		bIn := b.clipZ >= 0
		if aIn {
			out[n] = a
			n++
		}
		if aIn != bIn && a.clipZ != 0 && b.clipZ != 0 {
			t := a.clipZ / (a.clipZ - b.clipZ)
			u := 1 - t
			out[n] = fpClipVert{
				clipX: a.clipX*u + b.clipX*t,
				clipY: a.clipY*u + b.clipY*t,
				clipZ: 0,
				clipW: a.clipW*u + b.clipW*t,
				nx:    a.nx*u + b.nx*t,
				ny:    a.ny*u + b.ny*t,
				nz:    a.nz*u + b.nz*t,
				u:     a.u*u + b.u*t,
				v:     a.v*u + b.v*t,
				tx:    a.tx*u + b.tx*t,
				ty:    a.ty*u + b.ty*t,
				tz:    a.tz*u + b.tz*t,
				tw:    a.tw*u + b.tw*t,
				r:     a.r*u + b.r*t,
				g:     a.g*u + b.g*t,
				b:     a.b*u + b.b*t,
				alpha: a.alpha*u + b.alpha*t,
			}
			n++
		}
	}
	return n
}

func parallelRange(total, workers int, fn func(lo, hi int)) {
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

func (t *fpTri) attributes(v0, v1, v2 *fpVertex) {
	t.u0 = v0.u
	t.v0 = v0.v
	t.u1 = v1.u
	t.v1 = v1.v
	t.u2 = v2.u
	t.v2 = v2.v
	t.tx0 = v0.tx
	t.ty0 = v0.ty
	t.tz0 = v0.tz
	t.tw0 = v0.tw
	t.tx1 = v1.tx
	t.ty1 = v1.ty
	t.tz1 = v1.tz
	t.tw1 = v1.tw
	t.tx2 = v2.tx
	t.ty2 = v2.ty
	t.tz2 = v2.tz
	t.tw2 = v2.tw
	t.r0 = v0.r
	t.g0 = v0.g
	t.b0 = v0.b
	t.alpha0 = v0.alpha
	t.r1 = v1.r
	t.g1 = v1.g
	t.b1 = v1.b
	t.alpha1 = v1.alpha
	t.r2 = v2.r
	t.g2 = v2.g
	t.b2 = v2.b
	t.alpha2 = v2.alpha

	t.nx0, t.ny0, t.nz0 = v0.nx, v0.ny, v0.nz
	t.nx1, t.ny1, t.nz1 = v1.nx, v1.ny, v1.nz
	t.nx2, t.ny2, t.nz2 = v2.nx, v2.ny, v2.nz
}
