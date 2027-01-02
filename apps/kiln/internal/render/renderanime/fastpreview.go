package renderanime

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ndcViewDepth returns the function from a normalized depth of p to the view depth in metres it stands for.
func ndcViewDepth(p scene3d.Projection) func(z float32) float32 {
	m := p.Matrix()
	zNear := m.TransformPoint(math3d.Vec3{Z: -p.Near}).Z
	zFar := m.TransformPoint(math3d.Vec3{Z: -p.Far}).Z
	return func(z float32) float32 {
		t := (z - zNear) / (zFar - zNear)
		if p.Kind == scene3d.ProjectionPerspective {
			return 1 / (1/p.Near + t*(1/p.Far-1/p.Near))
		}
		return p.Near + t*(p.Far-p.Near)
	}
}

// FastPreview renders b through cam using a pure-Go multi-core deferred visibility-buffer
// tile rasterizer. Output pixels are strictly deterministic within a GOARCH regardless of
// goroutine scheduling. Returns ErrEmptyRender alongside the cleared image when no geometry
// is visible.
func FastPreview(b *scenemodel.Built, cam *scene3d.Camera, opts renderlookdev.FastPreviewOptions) (*image.RGBA, renderlookdev.Stats, error) {
	// Keep the same tile origins and one neighbouring pixel for the ink edge filter when cropping.
	frame := image.Rect(0, 0, opts.W, opts.H)
	crop := opts.Region
	if crop.Empty() || crop == frame || !crop.In(frame) {
		return fastRaster(b, cam, opts, nil, crop)
	}
	if (opts.Shading == "" || opts.Shading == rendercore.ShadingLit || opts.Shading == rendercore.ShadingAnime) && rendercore.HasPreviewGlass(b) {
		// A refracted ray can sample outside the crop.
		opts.Region = frame
	} else if opts.Shading == rendercore.ShadingAnime {
		opts.Region = crop.Inset(-1).Intersect(frame)
		opts.Region.Min = opts.Region.Min.Div(renderlookdev.FastTileSize).Mul(renderlookdev.FastTileSize)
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
func fastRaster(b *scenemodel.Built, cam *scene3d.Camera, opts renderlookdev.FastPreviewOptions, target *animeShadow, crop image.Rectangle) (*image.RGBA, renderlookdev.Stats, error) {
	start := time.Now()
	if b == nil {
		return nil, renderlookdev.Stats{}, errors.New("render: nil scene")
	}
	if cam == nil {
		return nil, renderlookdev.Stats{}, errors.New("render: nil camera")
	}
	if opts.W <= 0 || opts.H <= 0 {
		return nil, renderlookdev.Stats{}, fmt.Errorf("render: size %dx%d must be positive", opts.W, opts.H)
	}
	frame := image.Rect(0, 0, opts.W, opts.H)
	region := opts.Region
	if region == (image.Rectangle{}) {
		region = frame
	} else if region.Empty() || !region.In(frame) {
		return nil, renderlookdev.Stats{}, fmt.Errorf("render: region %v must be non-empty and inside %dx%d", region, opts.W, opts.H)
	}
	shading := opts.Shading
	if shading == "" {
		shading = rendercore.ShadingLit
	}
	if err := renderlookdev.ValidateFastShading(shading); err != nil {
		return nil, renderlookdev.Stats{}, err
	}
	matcap := opts.Matcap
	if matcap == "" {
		matcap = renderlookdev.MatcapClay
	}
	var mcTex *renderlookdev.MatcapTexture
	if renderlookdev.IsMatcapPreset(matcap) {
		matcap = strings.ToLower(strings.TrimSpace(matcap))
		if matcap == "" {
			matcap = renderlookdev.MatcapClay
		}
	} else {
		var err error
		mcTex, err = renderlookdev.LoadMatcapTexture(strings.TrimSpace(matcap))
		if err != nil {
			return nil, renderlookdev.Stats{}, fmt.Errorf("render: matcap must be clay, pearl, chrome, normal or a readable PNG/JPEG image file, got %q: %w", matcap, err)
		}
	}

	var anime animeFrame
	if shading == rendercore.ShadingAnime {
		var err error
		anime, err = newAnimeFrame(b, cam, opts)
		if err != nil {
			return nil, renderlookdev.Stats{}, err
		}
	}
	lit := shading == rendercore.ShadingLit || shading == rendercore.ShadingAnime
	bare := rendercore.BareShading(shading)
	w, h := region.Dx(), region.Dy()
	var out *image.RGBA
	if target == nil {
		out = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if !opts.Transparent {
		bg := rendercore.Rgba8(rendercore.ClearColor)
		if lit && b.Environment.SkyKind == sceneformat.SkyColor {
			bg = rendercore.Rgba8(b.Environment.SkyClearColor)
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
			renderlookdev.ParallelRange(h, workers, func(lo, hi int) {
				for y := lo; y < hi; y++ {
					for x := range w {
						ndc := math3d.Vec3{X: 2*(float32(x)+offX+0.5)/fw - 1, Y: 1 - 2*(float32(y)+offY+0.5)/fh}
						near := inv.TransformPoint(ndc)
						ndc.Z = 1
						dir := inv.TransformPoint(ndc).Sub(near).Norm()
						out.SetRGBA(x, y, renderlookdev.PreviewSkyColor(b.Environment.SkyCubemap.Sample(dir), b.Environment.ToneMap))
					}
				}
			})
		}
	}
	useNormalMap := shading == rendercore.ShadingMatcap || shading == rendercore.ShadingClay || shading == rendercore.ShadingNormal || lit
	useColor := lit || shading == rendercore.ShadingUnlit
	useCavity := true
	if opts.Cavity != nil {
		useCavity = *opts.Cavity
	}
	if shading == rendercore.ShadingNormal || shading == renderlookdev.ShadingSilhouette || shading == rendercore.ShadingUnlit || shading == rendercore.ShadingDepth {
		useCavity = false
	}

	stats := renderlookdev.Stats{
		Width:  w,
		Height: h,
		SS:     1,
		MSAA:   1,
	}

	maps := renderlookdev.LookdevNormalMaps{}
	var transmission *renderlookdev.TransmissionFrame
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
	albedos := make(map[*scenemodel.Texture]*renderlookdev.PreviewAlbedo)
	if target == nil {
		opts.TerrainCache.Begin()
	}
	var parts []renderlookdev.FpPartInfo
	var tris []renderlookdev.FpTri
	var jointMats []math3d.Mat4
	var verts []renderlookdev.FpVertex
	var scene renderlookdev.GlassScene
	collectScene := target == nil && lit && rendercore.HasPreviewGlass(b)
	if collectScene {
		scene.Reserve(b, shading == rendercore.ShadingAnime)
	}

	for item := range renderlookdev.PreviewDrawables(b, cam.Pos, vp) {
		d := item.Drawable
		if d == nil || d.Node == nil || !renderlookdev.NodeVisible(d.Node) {
			continue
		}
		if target != nil {
			if d.Shadow == render3d.ShadowOff || d.Node.Layer&target.mask == 0 {
				continue
			}
		} else if shading == rendercore.ShadingAnime && d.Shadow == render3d.ShadowOnly {
			continue
		}
		stats.TotalItems += len(d.Parts)

		outside := false
		// Drawable-level frustum culling for rigid objects with explicit non-empty bounds.
		if !item.Foliage && d.Skin == nil && d.Node.LocalBounds != (math3d.AABB{}) {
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

		wm := item.World
		if !item.Foliage {
			wm = d.Node.WorldMatrix()
		}
		nMat := renderlookdev.LookdevNormalMatrix(wm)
		mvp := vp.Mul(wm)
		flipRigid := renderlookdev.Mat3Det(wm) < 0

		if d.Skin != nil {
			jointMats = d.Skin.JointMatrices(jointMats[:0], nil)
		}

		var terrain *renderlookdev.PreviewTerrain
		if t := b.Terrains[d.Object]; !item.Foliage && t != nil && target == nil && (useColor || useNormalMap) {
			terrain = renderlookdev.NewPreviewTerrain(t.Material, vp, opts.TerrainCache)
		}
		tint, tinted := d.ObjectColor()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if bare && furcoat.Shells(p) > 0 {
				stats.CulledItems++
				continue
			}
			if target != nil && p.Material.AlphaMode == render3d.AlphaBlend {
				continue
			}
			m := p.Mesh
			// A part with morph targets is drawn from its posed mesh (Drawable.PosedMesh), morphed and, when skinned, already skinned, in the space of the matrix that comes with it; other parts are skinned by jointMats below.
			wm, nMat, mvp, flipRigid := wm, nMat, mvp, flipRigid
			morphed := false
			if _, ok := d.PartMorphMesh(pi); ok && !item.Foliage {
				m, wm = d.PosedMesh(pi)
				nMat, mvp, flipRigid = renderlookdev.LookdevNormalMatrix(wm), vp.Mul(wm), d.PartMirrored(pi)
				morphed = true
			}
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

			var nmap *renderlookdev.LookdevNormalMap
			triplanar := p.Material.Triplanar && terrain == nil
			// A vertex carries one UV set, the one the base colour reads; the maps on the other are left out.
			meshUVs, onSet := m.UVs, func(sceneuvsets.Map) bool { return true }
			if terrain == nil && !triplanar {
				set := sceneuvsets.Lead(&p.Material).UVSet
				if set == 1 && len(m.UV2s) == nv {
					meshUVs = m.UV2s
				}
				if len(m.UV2s) == nv {
					onSet = func(s sceneuvsets.Map) bool { return sceneuvsets.Resolve(&p.Material, s).UVSet == set }
				}
			}
			if useNormalMap && !triplanar && onSet(sceneuvsets.Normal) {
				nmap = maps.Get(p)
			}
			hasNorm := len(m.Normals) == nv
			var albedo *renderlookdev.PreviewAlbedo
			validCoords := triplanar || (!p.Material.Triplanar && len(meshUVs) == nv)
			if tex := p.Material.BaseColorTexture; useColor && (target == nil || p.Material.AlphaMode == render3d.AlphaMask) && tex != nil && validCoords {
				var cached bool
				albedo, cached = albedos[tex]
				if !cached {
					var err error
					albedo, err = opts.TerrainCache.Albedo(tex, target != nil)
					if err != nil {
						return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s base color: %w", d.Object, err)
					}
					albedos[tex] = albedo
				}
			}
			var glass *rendercore.PreviewGlass
			if lit && rendercore.Transmits(&p.Material) {
				if transmission == nil {
					transmission = renderlookdev.NewTransmissionFrame(cam, w, h)
					if transmission == nil {
						return nil, renderlookdev.Stats{}, fmt.Errorf("render: transmission requires an invertible camera projection")
					}
					if opts.Transparent {
						transmission.Backdrop = rendercore.Rgba8(opts.GlassBackdrop)
					}
				}
				glass = &rendercore.PreviewGlass{Factor: p.Material.Transmission, Ior: p.Material.EffectiveIOR(), AlphaBlend: p.Material.AlphaMode == render3d.AlphaBlend}
				if onSet(sceneuvsets.Transmission) {
					mask, err := linearMap(p.Material.TransmissionTexture)
					if err != nil {
						return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s transmission: %w", d.Object, err)
					}
					glass.Mask = mask
				}
				if v := p.Material.Volume; v != (scenemodel.MaterialVolume{}) {
					glass.Volume = v
					glass.WorldTranspose = wm.Transpose()
					if v.ThicknessFactor > 0 && onSet(sceneuvsets.Thickness) {
						var err error
						glass.Thickness, err = linearMap(p.Material.ThicknessTexture)
						if err != nil {
							return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s thickness: %w", d.Object, err)
						}
					}
				}
			}
			var mr *texsample.Sampler
			roughOnly := p.Material.MetallicRoughnessTexture == nil
			if terrain == nil && validCoords && onSet(sceneuvsets.MetallicRoughness) && (glass != nil || shading == rendercore.ShadingAnime) {
				tex := p.Material.MetallicRoughnessTexture
				if roughOnly {
					tex = p.Material.RoughnessTexture
				}
				var err error
				mr, err = linearMap(tex)
				if err != nil {
					return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s metallic roughness: %w", d.Object, err)
				}
			}
			hasUV := !triplanar && (mr != nil || nmap != nil || albedo != nil || terrain != nil || glass != nil) && len(meshUVs) == nv
			hasTan := nmap != nil && len(m.Tangents) == nv
			hasVCol := useColor && len(p.VertexColors) == nv
			skinned := !morphed && d.Skin != nil && p.Skin != nil && len(p.Skin.Joints) == nv && len(p.Skin.Weights) == nv && len(jointMats) > 0

			var projection *renderlookdev.MeshProjection
			if triplanar {
				projection = &renderlookdev.MeshProjection{NormalMatrix: nMat, NormalScale: p.Material.NormalScale, Skinned: skinned}
				if tex := p.Material.NormalTexture; useNormalMap && tex != nil && p.Material.NormalScale != 0 {
					normal, ok := projectedNormals[tex]
					if !ok {
						var err error
						normal, err = texsample.New(tex)
						if err != nil {
							return nil, renderlookdev.Stats{}, fmt.Errorf("render: %s projected normal: %w", d.Object, err)
						}
						projectedNormals[tex] = normal
					}
					projection.Normal = normal
				}
			}
			bc := renderlookdev.PartLinearBaseColor(p.Material.BaseColor)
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
			if shading == rendercore.ShadingAnime {
				kind, err := animeKind(b, d, p, item.Foliage)
				if err != nil {
					return nil, renderlookdev.Stats{}, err
				}
				tag = render3d.PackAnimeCustomTag(kind, 0)
			}
			uvTransform := p.Material.UVTransform.Normalized()
			mrTransform, maskTransform, thickTransform := uvTransform, uvTransform, uvTransform
			if !triplanar && terrain == nil {
				uvTransform = sceneuvsets.Resolve(&p.Material, sceneuvsets.BaseColor).Transform
				mrTransform = sceneuvsets.Resolve(&p.Material, sceneuvsets.MetallicRoughness).Transform
				maskTransform = sceneuvsets.Resolve(&p.Material, sceneuvsets.Transmission).Transform
				thickTransform = sceneuvsets.Resolve(&p.Material, sceneuvsets.Thickness).Transform
			}
			partIdx := int32(len(parts))
			parts = append(parts, renderlookdev.FpPartInfo{
				Terrain:        terrain,
				Projection:     projection,
				Anime:          rendercore.AnimeSurface{Tag: tag, Metallic: p.Material.Metallic, Roughness: p.Material.Roughness, Emissive: p.Material.Emissive},
				Nmap:           nmap,
				Alpha:          p.Material.BaseColor.W,
				Glass:          glass,
				Mr:             mr,
				RoughOnly:      roughOnly,
				Blended:        glass != nil || useColor && p.Material.AlphaMode == render3d.AlphaBlend,
				Blend:          p.Material.Blend,
				Cutoff:         cutoff,
				Albedo:         albedo,
				UvTransform:    uvTransform,
				MrTransform:    mrTransform,
				MaskTransform:  maskTransform,
				ThickTransform: thickTransform,
				BaseColor:      bc,
				HasVCol:        hasVCol,
				DoubleSided:    p.Material.DoubleSided,
				CullFront:      p.Material.CullFront,
			})

			if cap(verts) < nv {
				verts = make([]renderlookdev.FpVertex, nv)
			} else {
				verts = verts[:nv]
			}

			var viewPoints, exitNormals []math3d.Vec3
			var view math3d.Mat4
			captureShell := glass != nil && glass.Volume.ThicknessFactor > 0 && !p.Material.CullFront && p.Material.AlphaMode != render3d.AlphaMask && triCount >= 4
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
						jm := renderlookdev.BlendSkinMatrix(p.Skin.Joints[vi], p.Skin.Weights[vi], jointMats)
						wp := jm.TransformPoint(pos)
						if viewPoints != nil {
							viewPoints[vi] = view.TransformPoint(wp)
						}
						clip = vp.MulVec4(wp.Vec4(1))
						if hasNorm {
							localN := m.Normals[vi]
							if projection != nil && projection.Normal != nil {
								// Apply the joint transform to the perturbed bind-space normal.
								localN = projection.Perturb(pos, localN, p.Material.UVTransform.Normalized())
							}
							wn = renderlookdev.TransformVec3Dir(jm, localN)
							if wn.LenSq() > 1e-12 {
								wn = wn.Norm()
							}
						}
						if hasTan {
							tg := m.Tangents[vi]
							td := renderlookdev.TransformVec3Dir(jm, math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z})
							wt = math3d.Vec4{X: td.X, Y: td.Y, Z: td.Z, W: tg.W}
						}
					} else {
						clip = mvp.MulVec4(pos.Vec4(1))
						if viewPoints != nil {
							viewPoints[vi] = view.TransformPoint(wm.TransformPoint(pos))
						}
						if hasNorm {
							wn = renderlookdev.MulNormMat(nMat, m.Normals[vi])
							if wn.LenSq() > 1e-12 {
								wn = wn.Norm()
							}
						}
						if hasTan {
							tg := m.Tangents[vi]
							td := renderlookdev.TransformVec3Dir(wm, math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z})
							wt = math3d.Vec4{X: td.X, Y: td.Y, Z: td.Z, W: tg.W}
						}
					}

					var oc uint8
					if clip.W <= 0 || clip.Z < 0 {
						oc |= renderlookdev.OcNear
					}
					if clip.Z > clip.W {
						oc |= renderlookdev.OcFar
					}
					if clip.X < -clip.W {
						oc |= renderlookdev.OcLeft
					}
					if clip.X > clip.W {
						oc |= renderlookdev.OcRight
					}
					if clip.Y < -clip.W {
						oc |= renderlookdev.OcBottom
					}
					if clip.Y > clip.W {
						oc |= renderlookdev.OcTop
					}

					v := renderlookdev.FpVertex{
						ClipX: clip.X, ClipY: clip.Y, ClipZ: clip.Z, ClipW: clip.W,
						Nx: wn.X, Ny: wn.Y, Nz: wn.Z,
						Outcode: oc,
					}
					if oc&renderlookdev.OcNear == 0 {
						invW := 1 / clip.W
						v.InvW = invW
						v.ScrX = (clip.X*invW + 1) * 0.5 * fw
						v.ScrY = (1 - clip.Y*invW) * 0.5 * fh
						v.ScrZ = clip.Z * invW
					}
					if hasUV {
						uv := meshUVs[vi]
						v.U, v.V = uv.X, uv.Y
					}
					if hasTan {
						v.Tx, v.Ty, v.Tz, v.Tw = wt.X, wt.Y, wt.Z, wt.W
					}
					if projection != nil {
						// Triplanar materials use the six UV/tangent interpolants for bind-space position and normal, including during near clipping.
						v.U, v.V, v.Tx = pos.X, pos.Y, pos.Z
						if hasNorm {
							n := m.Normals[vi]
							v.Ty, v.Tz, v.Tw = n.X, n.Y, n.Z
						}
					}
					if hasVCol {
						vc := p.VertexColors[vi]
						v.R, v.G, v.B, v.Alpha = vc.X, vc.Y, vc.Z, vc.W
					} else {
						v.R, v.G, v.B, v.Alpha = 1, 1, 1, 1
					}
					if exitNormals != nil {
						exitNormals[vi] = view.TransformDir(wn)
					}
					verts[vi] = v
				}
			}

			if workers > 1 && nv >= renderlookdev.FastParallelVert {
				renderlookdev.ParallelRange(nv, workers, transformVertRange)
			} else {
				transformVertRange(0, nv)
			}

			flipWinding := !skinned && flipRigid
			cullBack := !p.Material.DoubleSided && (target == nil || d.Shadow != render3d.ShadowDoubleSided)
			if collectScene {
				scene.Add(viewPoints, verts, m.Indices, partIdx, flipWinding)
			}
			if captureShell {
				glass.Shell = rendercore.NewGlassShell(viewPoints, exitNormals, m.Indices)
				if glass.Shell != nil {
					cullBack = true
				}
			}
			if outside {
				continue
			}
			wantPositiveArea := p.Material.CullFront != flipWinding

			// Assemble triangles, frustum-cull, near-clip, and backface-cull.
			// For large meshes, split into deterministic chunks in parallel, then append in chunk order.
			assembleChunk := func(dst *[]renderlookdev.FpTri, tLo, tHi int) {
				var clipBuf [4]renderlookdev.FpClipVert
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
					if (v0.Outcode & v1.Outcode & v2.Outcode) != 0 {
						continue
					}

					// Fallback face normal if mesh lacks vertex normals.
					var fnx, fny, fnz float32
					needFaceN := !hasNorm
					if needFaceN {
						var p0, p1, p2 math3d.Vec3
						if skinned {
							p0 = renderlookdev.BlendSkinMatrix(p.Skin.Joints[i0], p.Skin.Weights[i0], jointMats).TransformPoint(m.Positions[i0])
							p1 = renderlookdev.BlendSkinMatrix(p.Skin.Joints[i1], p.Skin.Weights[i1], jointMats).TransformPoint(m.Positions[i1])
							p2 = renderlookdev.BlendSkinMatrix(p.Skin.Joints[i2], p.Skin.Weights[i2], jointMats).TransformPoint(m.Positions[i2])
						} else {
							p0 = wm.TransformPoint(m.Positions[i0])
							p1 = wm.TransformPoint(m.Positions[i1])
							p2 = wm.TransformPoint(m.Positions[i2])
						}
						fn, ok := renderlookdev.TriNormal(p0, p1, p2)
						if !ok {
							continue
						}
						fn = fn.Norm()
						fnx, fny, fnz = fn.X, fn.Y, fn.Z
					}

					if (v0.Outcode|v1.Outcode|v2.Outcode)&renderlookdev.OcNear == 0 {
						area := (v1.ScrX-v0.ScrX)*(v2.ScrY-v0.ScrY) - (v1.ScrY-v0.ScrY)*(v2.ScrX-v0.ScrX)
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
						minXf := min(v0.ScrX, min(v1.ScrX, v2.ScrX))
						maxXf := max(v0.ScrX, max(v1.ScrX, v2.ScrX))
						minYf := min(v0.ScrY, min(v1.ScrY, v2.ScrY))
						maxYf := max(v0.ScrY, max(v1.ScrY, v2.ScrY))
						minX := max(0, int(math.Floor(float64(minXf)))-region.Min.X)
						maxX := min(w-1, int(math.Ceil(float64(maxXf)))-region.Min.X)
						minY := max(0, int(math.Floor(float64(minYf)))-region.Min.Y)
						maxY := min(h-1, int(math.Ceil(float64(maxYf)))-region.Min.Y)
						if minX > maxX || minY > maxY {
							continue
						}

						ft := renderlookdev.FpTri{
							X0: v0.ScrX, Y0: v0.ScrY, Z0: v0.ScrZ, InvW0: v0.InvW,
							X1: v1.ScrX, Y1: v1.ScrY, Z1: v1.ScrZ, InvW1: v1.InvW,
							X2: v2.ScrX, Y2: v2.ScrY, Z2: v2.ScrZ, InvW2: v2.InvW,
							Area:    area,
							MinX:    int32(minX),
							MaxX:    int32(maxX),
							MinY:    int32(minY),
							MaxY:    int32(maxY),
							PartIdx: partIdx,
						}
						ft.Attributes(v0, v1, v2)
						if needFaceN {
							ft.Nx0, ft.Ny0, ft.Nz0 = fnx, fny, fnz
							ft.Nx1, ft.Ny1, ft.Nz1 = fnx, fny, fnz
							ft.Nx2, ft.Ny2, ft.Nz2 = fnx, fny, fnz
						}
						*dst = append(*dst, ft)
						continue
					}

					// Slow path: near-plane clipping (stack-allocated, zero heap allocs).
					var inTri [3]renderlookdev.FpClipVert
					inTri[0] = renderlookdev.FpVertexToClip(v0, needFaceN, fnx, fny, fnz)
					inTri[1] = renderlookdev.FpVertexToClip(v1, needFaceN, fnx, fny, fnz)
					inTri[2] = renderlookdev.FpVertexToClip(v2, needFaceN, fnx, fny, fnz)
					nClip := renderlookdev.ClipNearFast(inTri, &clipBuf)
					if nClip < 3 {
						continue
					}
					for k := 1; k+1 < nClip; k++ {
						c0, c1, c2 := &clipBuf[0], &clipBuf[k], &clipBuf[k+1]
						if c0.ClipW <= 0 || c1.ClipW <= 0 || c2.ClipW <= 0 {
							continue
						}
						invW0, invW1, invW2 := 1/c0.ClipW, 1/c1.ClipW, 1/c2.ClipW
						x0, y0, z0 := (c0.ClipX*invW0+1)*0.5*fw, (1-c0.ClipY*invW0)*0.5*fh, c0.ClipZ*invW0
						x1, y1, z1 := (c1.ClipX*invW1+1)*0.5*fw, (1-c1.ClipY*invW1)*0.5*fh, c1.ClipZ*invW1
						x2, y2, z2 := (c2.ClipX*invW2+1)*0.5*fw, (1-c2.ClipY*invW2)*0.5*fh, c2.ClipZ*invW2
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
						*dst = append(*dst, renderlookdev.FpTri{
							X0: x0, Y0: y0, Z0: z0, InvW0: invW0,
							X1: x1, Y1: y1, Z1: z1, InvW1: invW1,
							X2: x2, Y2: y2, Z2: z2, InvW2: invW2,
							Nx0: c0.Nx, Ny0: c0.Ny, Nz0: c0.Nz,
							Nx1: c1.Nx, Ny1: c1.Ny, Nz1: c1.Nz,
							Nx2: c2.Nx, Ny2: c2.Ny, Nz2: c2.Nz,
							U0: c0.U, V0: c0.V,
							U1: c1.U, V1: c1.V,
							U2: c2.U, V2: c2.V,
							Tx0: c0.Tx, Ty0: c0.Ty, Tz0: c0.Tz, Tw0: c0.Tw,
							Tx1: c1.Tx, Ty1: c1.Ty, Tz1: c1.Tz, Tw1: c1.Tw,
							Tx2: c2.Tx, Ty2: c2.Ty, Tz2: c2.Tz, Tw2: c2.Tw,
							R0: c0.R, G0: c0.G, B0: c0.B, Alpha0: c0.Alpha,
							R1: c1.R, G1: c1.G, B1: c1.B, Alpha1: c1.Alpha,
							R2: c2.R, G2: c2.G, B2: c2.B, Alpha2: c2.Alpha,
							Area:    area,
							MinX:    int32(minX),
							MaxX:    int32(maxX),
							MinY:    int32(minY),
							MaxY:    int32(maxY),
							PartIdx: partIdx,
						})
					}
				}
			}

			if workers > 1 && triCount >= renderlookdev.FastParallelVert {
				chunkTris := make([][]renderlookdev.FpTri, workers)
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
						local := make([]renderlookdev.FpTri, 0, (hi-lo)/2+16)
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
					grown := make([]renderlookdev.FpTri, len(tris), len(tris)+totalNew)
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
		return out, stats, rendercore.ErrEmptyRender
	}

	// Stage 2: Deterministic tile binning into 32x32 screen-space tiles.
	tilesX := (w + renderlookdev.FastTileSize - 1) / renderlookdev.FastTileSize
	tilesY := (h + renderlookdev.FastTileSize - 1) / renderlookdev.FastTileSize
	numTiles := tilesX * tilesY

	// Bin in parallel across triangle chunks, keeping per-chunk bins separate so each tile
	// visits triangles in strictly deterministic global order (chunk 0..numBinWorkers-1).
	numBinWorkers := 1
	if workers > 1 && len(tris) >= renderlookdev.FastParallelVert {
		numBinWorkers = min(workers, 8)
	}
	chunkBins := make([][][]int32, numBinWorkers)
	if numBinWorkers == 1 {
		bins := make([][]int32, numTiles)
		for ti := range tris {
			t := &tris[ti]
			tx0, tx1 := int(t.MinX)/renderlookdev.FastTileSize, int(t.MaxX)/renderlookdev.FastTileSize
			ty0, ty1 := int(t.MinY)/renderlookdev.FastTileSize, int(t.MaxY)/renderlookdev.FastTileSize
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
					tx0, tx1 := int(t.MinX)/renderlookdev.FastTileSize, int(t.MaxX)/renderlookdev.FastTileSize
					ty0, ty1 := int(t.MinY)/renderlookdev.FastTileSize, int(t.MaxY)/renderlookdev.FastTileSize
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
	viewDepth := ndcViewDepth(cam.Projection)
	shade := func(t *renderlookdev.FpTri, z, w0, w1 float32, x, y int, ray *renderlookdev.SceneSample) (color.RGBA, math3d.Vec3, float32) {
		alpha := parts[t.PartIdx].Alpha
		w2 := 1 - w0 - w1

		a0, a1, a2 := t.Perspective(w0, w1, w2)
		var c color.RGBA
		var vn math3d.Vec3

		if shading == renderlookdev.ShadingSilhouette {
			c = color.RGBA{R: 232, G: 236, B: 244, A: 255}
		} else if shading == rendercore.ShadingDepth {
			// Invert NDC depth [0..1] so nearer surfaces are brighter.
			if opts.DepthFar > opts.DepthNear {
				z = (viewDepth(z) - opts.DepthNear) / (opts.DepthFar - opts.DepthNear)
			}
			g := renderlookdev.ClampByte(float64(1-z) * 255)
			c = color.RGBA{R: g, G: g, B: g, A: 255}
		} else {
			norm := math3d.Vec3{
				X: t.Nx0*a0 + t.Nx1*a1 + t.Nx2*a2,
				Y: t.Ny0*a0 + t.Ny1*a1 + t.Ny2*a2,
				Z: t.Nz0*a0 + t.Nz1*a1 + t.Nz2*a2,
			}
			if norm.LenSq() > 1e-12 {
				norm = norm.Norm()
			}
			part := &parts[t.PartIdx]
			var surface render3d.TerrainEvalResult
			if part.Terrain != nil {
				uv := math3d.Vec2{X: t.U0*a0 + t.U1*a1 + t.U2*a2, Y: t.V0*a0 + t.V1*a1 + t.V2*a2}
				ndc := math3d.Vec3{X: 2*(float32(x)+offX+.5)/fw - 1, Y: 1 - 2*(float32(y)+offY+.5)/fh, Z: z}
				if ray != nil {
					ndc = transmission.Proj.TransformPoint(ray.Point)
				}
				surface = part.Terrain.Evaluate(uv, norm, ndc, t.TerrainFootprint(uv, w0, w1, w2, fw, fh))
				norm = surface.Normal
			}
			if proj := part.Projection; proj != nil && proj.Normal != nil && !proj.Skinned {
				local := proj.Perturb(t.LocalPosition(a0, a1, a2), t.LocalNormal(a0, a1, a2), part.UvTransform)
				if wn := renderlookdev.MulNormMat(proj.NormalMatrix, local); wn.LenSq() > 1e-12 {
					norm = wn.Norm()
				}
			}
			if part.Nmap != nil {
				uv := math3d.Vec2{
					X: t.U0*a0 + t.U1*a1 + t.U2*a2,
					Y: t.V0*a0 + t.V1*a1 + t.V2*a2,
				}
				tan := math3d.Vec4{
					X: t.Tx0*a0 + t.Tx1*a1 + t.Tx2*a2,
					Y: t.Ty0*a0 + t.Ty1*a1 + t.Ty2*a2,
					Z: t.Tz0*a0 + t.Tz1*a1 + t.Tz2*a2,
					W: t.Tw0*a0 + t.Tw1*a1 + t.Tw2*a2,
				}
				norm = part.Nmap.Perturb(norm, tan, uv)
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
			case rendercore.ShadingMatcap:
				if mcTex != nil {
					c = mcTex.Sample(vn)
				} else {
					c = renderlookdev.SampleMatcap(vn, matcap)
				}
			case rendercore.ShadingClay:
				c = renderlookdev.SampleFastClay(vn)
			case rendercore.ShadingNormal:
				c = color.RGBA{
					R: renderlookdev.ClampByte((float64(norm.X)*0.5 + 0.5) * 255),
					G: renderlookdev.ClampByte((float64(norm.Y)*0.5 + 0.5) * 255),
					B: renderlookdev.ClampByte((float64(norm.Z)*0.5 + 0.5) * 255),
					A: 255,
				}
			case rendercore.ShadingUnlit, rendercore.ShadingLit, rendercore.ShadingAnime:
				r, g, bl := part.BaseColor[0], part.BaseColor[1], part.BaseColor[2]
				if part.Terrain != nil {
					r *= surface.BaseColor.X
					g *= surface.BaseColor.Y
					bl *= surface.BaseColor.Z
				}
				if part.HasVCol {
					alpha *= t.Alpha0*a0 + t.Alpha1*a1 + t.Alpha2*a2
					r *= t.R0*a0 + t.R1*a1 + t.R2*a2
					g *= t.G0*a0 + t.G1*a1 + t.G2*a2
					bl *= t.B0*a0 + t.B1*a1 + t.B2*a2
				}
				if part.Albedo != nil {
					sample := part.SampleAlbedo(t, a0, a1, a2, w0, w1, w2)
					alpha *= float32(sample[3])
					r *= float32(sample[0])
					g *= float32(sample[1])
					bl *= float32(sample[2])
				}
				paint := part.Anime
				if part.Terrain != nil {
					paint.Metallic, paint.Roughness = surface.Metallic, surface.Roughness
				} else if part.Mr != nil {
					value := part.SampleLinearMap(part.Mr, part.MrTransform, t, a0, a1, a2)
					if part.RoughOnly {
						paint.Roughness *= value.X
					} else {
						paint.Roughness *= value.Y
						paint.Metallic *= value.Z
					}
				}
				if shading == rendercore.ShadingAnime {
					if ray != nil {
						world := cam.Pos.Add(transmission.ToWorld.TransformDir(ray.Point))
						view := transmission.ToWorld.TransformDir(ray.Direction).Scale(-1)
						c = anime.shadeSurface(world, view, norm, math3d.Vec3{X: r, Y: g, Z: bl}, paint, world.Sub(cam.Pos).Len(), 0)
					} else {
						c = anime.shade(float32(x)+offX, float32(y)+offY, z, norm, math3d.Vec3{X: r, Y: g, Z: bl}, paint)
					}
				} else if shading == rendercore.ShadingUnlit {
					c = renderlookdev.LinearToSRGB8(r, g, bl)
				} else {
					c = renderlookdev.SampleFastLit(vn, r, g, bl)
				}
				if part.Glass != nil {
					c = transmission.Transmit(x, y, z, vn, math3d.Vec3{X: r, Y: g, Z: bl}, c, part.Glass, paint, part.TransmissionAt(t, a0, a1, a2), part.WorldThickness(t, norm, a0, a1, a2), t.PartIdx, ray)
					if !part.Glass.AlphaBlend {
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
				layers  *renderlookdev.FpLayers
				tileZ   [renderlookdev.FastTilePixels]float32
				tileTri [renderlookdev.FastTilePixels]int32
				tileW0  [renderlookdev.FastTilePixels]float32
				tileW1  [renderlookdev.FastTilePixels]float32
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
				xStart := tx * renderlookdev.FastTileSize
				yStart := ty * renderlookdev.FastTileSize
				xEnd := min(w, xStart+renderlookdev.FastTileSize)
				yEnd := min(h, yStart+renderlookdev.FastTileSize)
				tw := xEnd - xStart
				th := yEnd - yStart

				for i := range th * tw {
					tileZ[i] = 2.0
					if transmission != nil && !backgroundOnly {
						tileZ[i] = transmission.Depth[(yStart+i/tw)*w+xStart+i%tw]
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
						if transmission != nil && parts[t.PartIdx].Blended == backgroundOnly {
							continue
						}
						minX := max(xStart, int(t.MinX))
						maxX := min(xEnd-1, int(t.MaxX))
						minY := max(yStart, int(t.MinY))
						maxY := min(yEnd-1, int(t.MaxY))
						if minX > maxX || minY > maxY {
							continue
						}

						invArea := 1 / t.Area
						// Edge function coefficients (pre-multiplied by invArea so inside <=> w0,w1,w2 >= -eps).
						// w0(px,py) = ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
						//           = (y1-y2)*invArea*px + (x2-x1)*invArea*py + (x1*y2 - y1*x2)*invArea
						dW0dx := (t.Y1 - t.Y2) * invArea
						dW0dy := (t.X2 - t.X1) * invArea
						dW1dx := (t.Y2 - t.Y0) * invArea
						dW1dy := (t.X0 - t.X2) * invArea

						px0 := float32(minX+region.Min.X) + 0.5
						py0 := float32(minY+region.Min.Y) + 0.5
						w0Row := ((t.X1-px0)*(t.Y2-py0) - (t.Y1-py0)*(t.X2-px0)) * invArea
						w1Row := ((t.X2-px0)*(t.Y0-py0) - (t.Y2-py0)*(t.X0-px0)) * invArea

						z0, z1, z2 := t.Z0, t.Z1, t.Z2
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
										if parts[t.PartIdx].Blended {
											if z < tileZ[li] && t.OwnsSample(float32(x+region.Min.X)+.5, float32(y+region.Min.Y)+.5) && parts[t.PartIdx].Covered(t, w0, w1, w2) {
												if layers == nil {
													layers = new(renderlookdev.FpLayers)
												}
												layers[li] = append(layers[li], renderlookdev.FpLayer{Tri: triID, Z: z, W0: w0, W1: w1})
											}
										} else if z < tileZ[li] && parts[t.PartIdx].Covered(t, w0, w1, w2) {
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
						var visible []renderlookdev.FpLayer
						if layers != nil {
							visible = layers.Visible(li, tileZ[li])
						}
						if tileTri[li] < 0 && len(visible) == 0 {
							continue
						}
						x := xStart + lx
						off := imgRow + x*4
						if !backgroundOnly && transmission != nil && (mixedLayers || len(visible) > 1) {
							transmission.Tiles[tIdx].Collect(ly*renderlookdev.FastTileSize+lx, visible, tris, parts, out.RGBAAt(x, y))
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
							var composite renderlookdev.FpComposite
							composite.Over(c, float64(c.A)/255, scenemodel.MaterialBlendNormal)
							for _, f := range visible {
								src, n, alpha := shade(&tris[f.Tri], f.Z, f.W0, f.W1, x, y, nil)
								mode := parts[tris[f.Tri].PartIdx].Blend
								if !composite.BlendVisible(src, alpha, mode) {
									continue
								}
								z, vn, drew = f.Z, n, true
							}
							c = composite.Rgba()
						}
						if drew {
							out.Pix[off+0], out.Pix[off+1], out.Pix[off+2], out.Pix[off+3] = c.R, c.G, c.B, c.A
							if useCavity {
								bi := bufRow + x
								zFull[bi] = z
								vnFull[bi] = [3]float32{vn.X, vn.Y, vn.Z}
							}
							if backgroundOnly {
								transmission.Depth[bufRow+x] = z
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
			if parts[i].Blended {
				blended++
			}
		}
		mixedLayers = blended > 1
		transmission.Tiles = make([]renderlookdev.GlassTile, numTiles)
		transmission.Columns = tilesX
		transmission.ToWorld = cam.ViewMatrix().Transpose()
		if len(scene.Faces) > 0 {
			scene.Prepare(parts, transmission.ToWorld, func(t renderlookdev.FpTri, u, v float32, ray renderlookdev.SceneSample) (color.RGBA, float32) {
				c, _, alpha := shade(&t, 0, u, v, 0, 0, &ray)
				return c, alpha
			})
			transmission.Scene = &scene
		}
		if !opts.Transparent && b.Environment.SkyCubemap != nil {
			transmission.Environment = &b.Environment
		}
		raster(true)
		transmission.Background = image.NewRGBA(out.Bounds())
		copy(transmission.Background.Pix, out.Pix)
	}
	raster(false)
	if transmission != nil {
		transmission.Resolve(workers, func(f *renderlookdev.GlassFragment, composite *renderlookdev.FpComposite, x, y int) {
			src, n, alpha := shade(&tris[f.Tri], f.Z, f.W0, f.W1, x, y, nil)
			if !composite.BlendVisible(src, alpha, parts[f.Part].Blend) {
				return
			}
			f.Result = composite.Rgba()
			f.Valid = true
			out.SetRGBA(x, y, f.Result)
			if useCavity {
				zFull[y*w+x] = f.Z
				vnFull[y*w+x] = [3]float32{n.X, n.Y, n.Z}
			}
			if !anyDrew.Load() && (crop.Empty() || image.Pt(x, y).Add(region.Min).In(crop)) {
				anyDrew.Store(true)
			}
		})
	}

	if !anyDrew.Load() {
		stats.Elapsed = time.Since(start)
		return out, stats, rendercore.ErrEmptyRender
	}

	// Stage 4: Lightweight screen-space cavity (ridge/valley) & depth-silhouette accent.
	if useCavity {
		renderlookdev.ApplyFastCavity(out, zFull, vnFull, w, h, workers)
	}

	stats.Elapsed = time.Since(start)
	return out, stats, nil
}
