package scenetemple

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/phase"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sculptkeep"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeSculptPBR bakes deterministic SDF Ambient Occlusion (AO), Curvature-modulated Roughness/Metallic (ORM), and optionally AO-darkened BaseColor over the shared UV atlas of sc's parts.
// When both BakeAO and BakeORM are true, AO is packed into the R channel of the shared ORM texture (R=AO, G=Roughness, B=Metallic) and both OcclusionTexture and MetallicRoughnessTexture reference that single *scenemodel.Texture so glTF export embeds one PNG.
// With BakeNormals it also bakes the map BakeSculptNormals does, at the points it has already placed on the detailed surface, since finding them costs more than the map itself.
func BakeSculptPBR(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, opts scenesculpt.SculptPBRBakeOptions) (scenesculpt.SculptPBRBakeResult, error) {
	return BakeSculptPBRCtx(context.Background(), sc, f, toWorld, opts)
}

// BakeSculptPBRCtx is BakeSculptPBR that stops promptly when ctx is cancelled.
func BakeSculptPBRCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, opts scenesculpt.SculptPBRBakeOptions) (scenesculpt.SculptPBRBakeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return scenesculpt.SculptPBRBakeResult{}, err
	}
	var res scenesculpt.SculptPBRBakeResult
	if !opts.BakeAO && !opts.BakeORM && !opts.ModulateBaseColor && !opts.BakeNormals {
		return res, nil
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return res, errors.New("sculpt PBR bake: expected one drawable with parts")
	}
	size := opts.Size
	if size < 1 {
		return res, fmt.Errorf("sculpt PBR bake: size %d is not positive", size)
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return res, errors.New("sculpt PBR bake: the mesh transform is not invertible")
	}
	d := sc.Built.Drawables[0]
	if opts.BakeNormals {
		if err := scenepagoda.SculptTangents(d); err != nil {
			return res, err
		}
	}
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || n == 0 {
			return res, fmt.Errorf("sculpt PBR bake: part %d has %d UVs and %d normals for %d vertices", i, len(p.Mesh.UVs), len(p.Mesh.Normals), n)
		}
		meshes[i] = p.Mesh
	}
	if f.HasShells() && sc.SculptShellTags == nil {
		return res, errors.New("sculpt PBR bake: a sculpt with separate shells must be painted by PaintSculpt first")
	}

	aoRadius := f.AORadius()
	if opts.AORadius > 0 {
		aoRadius = opts.AORadius
	}
	aoStrength := f.AOStrength()
	if opts.SetAOStrength {
		aoStrength = scenesculpt.ClampF64(opts.AOStrength, 0, 1)
	}

	needAO := opts.BakeAO || (opts.ModulateBaseColor && f.HasAODarken())
	needBlend := opts.BakeORM || opts.ModulateBaseColor
	shader := f.NewSurfaceShader(meshes, inv, size)
	res.Texel = sceneclothedit2.MapTexel(meshes, inv, size)
	if shader != nil {
		// A surface reads the sky it is open to and its curvature whichever maps bake.
		needAO, needBlend = true, true
	}

	at, err := scenepagoda.NewAtlasBake(ctx, f, meshes, sc.SculptShellTags, toWorld, inv, size)
	if err != nil {
		return res, err
	}
	owner, finest := at.Owner, at.Field().FinestDetail()
	var normals *scenepagoda.NormalTexels
	if opts.BakeNormals {
		normals = at.NewNormalTexels()
	}

	var colorKeeps sync.Map
	edges, widest := f.EdgeBands(meshes, inv, size)
	colorKeepAt := func(key [4]int64) *scenesculpt.SculptKeep {
		if k, ok := colorKeeps.Load(key); ok {
			return k.(*scenesculpt.SculptKeep)
		}
		sf := f.SurfaceField(int32(key[3]))
		brickSide := scenesculpt.SculptBrick * sf.InternalVoxel
		reach := (scenesculpt.SculptBrickReach*math.Sqrt(3) + 0.01) * sf.InternalVoxel
		var c [3]float64
		for a := range 3 {
			c[a] = sf.MinB[a] + (float64(key[a])+0.5)*brickSide
		}
		k := scenesculpt.KeepOf(func(k *scenesculpt.SculptKeep) { sf.ColorBoundIn(c[0], c[1], c[2], reach, widest, k) })
		actual, _ := colorKeeps.LoadOrStore(key, &k)
		return actual.(*scenesculpt.SculptKeep)
	}

	var aoBuf, ormBuf, baseBuf []float32
	if opts.BakeORM {
		ormBuf = make([]float32, size*size*3)
	} else if opts.BakeAO {
		aoBuf = make([]float32, size*size*3)
	}
	if opts.ModulateBaseColor {
		baseBuf = make([]float32, size*size*3)
	}
	var curvBuf []float32
	if opts.BakeORM {
		curvBuf = make([]float32, size*size)
	}

	var spots []colorSpot
	var faded []bool
	if opts.ModulateBaseColor && opts.ColorSize > size {
		spots = make([]colorSpot, size*size)
		for i := range spots {
			spots[i].mesh = -1
		}
		if shader != nil {
			faded = shader.Faded(res.Texel * float64(size) / float64(opts.ColorSize))
		}
	}

	// A surface is laid by the weights of the primitives, which the GPU does not give.
	var blended *sceneclothedit2.SculptField
	if needBlend && shader == nil {
		blended = f
	}
	// Finding the surface and measuring it is most of the bake, and the next build of these surfaces finds most texels where they are now.
	var kept, fresh *sculptkeep.Texels
	var known []bool
	var measured atomic.Int64
	keepAs := ""
	if opts.Kept != nil {
		keepAs = measuredAs(at, &opts, aoRadius, needAO, normals != nil, shader != nil || opts.BakeORM, toWorld, inv)
		if data, ok := opts.Kept.Kept(keepAs); ok {
			kept = sculptkeep.ReadTexels(data, size)
		}
		counts, missing := make([]int, size), true
		for o, own := range owner {
			if own != scenesculpt.AtlasUncovered {
				counts[o/size]++
			}
		}
		if kept != nil {
			if known, missing, err = knownTexels(ctx, at, kept); err != nil {
				return res, err
			}
		}
		if missing {
			fresh = sculptkeep.NewTexels(counts)
		}
	}
	onGPU, err := at.BakeGPU(ctx, sceneclothedit2.SculptGPUSearch{Radius: aoRadius, AO: needAO, Curvature: opts.BakeORM || shader != nil}, blended, known)
	if err != nil {
		return res, err
	}
	var around, seams *hollows
	var looks allLooks
	looksAs := ""
	var wet *waters
	if shader != nil {
		if around, err = newHollows(ctx, f, at, onGPU, kept, shader, aoRadius); err != nil {
			return res, err
		}
		if shader.Grooved() {
			if seams, err = newGrooves(ctx, f, at, onGPU, kept, shader); err != nil {
				return res, err
			}
		}
		looks = allLooks{around, seams}
		if keepAs != "" && opts.Looks != nil {
			looksAs = looks.keptAs(keepAs, aoRadius)
			if data, ok := opts.Looks.Kept(looksAs); ok && looksAs != "" {
				looks.takeUp(data)
			}
		}
		if wet, err = newWaters(ctx, f, at, shader); err != nil {
			return res, err
		}
	}
	var gpuTexels atomic.Int64
	samplers := scenepagoda.Samplers()
	if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		row, missed := 0, 0
		defer func() { gpuTexels.Add(int64(row)); measured.Add(int64(missed)) }()
		was, now := kept.Row(y), fresh.Row(y)
		defer now.End()
		s := samplers.Get().(*scenepagoda.Sampler)
		defer samplers.Put(s)
		var w []float64
		if needBlend {
			w = make([]float64, len(f.Prims))
		}
		var under []float64
		var near, seam hollowView
		var wets []scenelook.Water
		if shader != nil {
			under = make([]float64, len(f.Prims))
			near, seam = around.view(), seams.view()
		}
		var lastColorKey [4]int64
		var last time.Time
		var lastTag int32
		count := 0
		defer func() {
			if count > 0 {
				phase.Tag("texels", lastTag, count, time.Since(last))
			}
		}()
		var cKeep *scenesculpt.SculptKeep

		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			o := y*size + x
			// What the field's GPU baked, all or part of the texel; the rest is baked here.
			gs, gb := onGPU.At(o)
			var t scenepagoda.BakeTexel
			var ok, same bool
			var place uint64
			var before sculptkeep.Texel
			if t, ok = at.Place(x, y); ok && opts.Kept != nil {
				place = sculptkeep.Place(t.Tag, t.Point, t.Normal)
				before, same = was.Find(x, place)
			}
			if gs != nil {
				t.Found, t.Hit = gs.Found, [3]float64{float64(gs.Hit[0]), float64(gs.Hit[1]), float64(gs.Hit[2])}
				row++
				missed++
			} else {
				if same {
					t.Hit, t.Found = before.Hit, before.Found
					if before.GPU {
						row++
					}
				} else if ok {
					at.Settle(s, &t)
					missed++
				}
			}
			if !ok {
				continue
			}
			tag, sp, hit := t.Tag, t.Point, t.Hit
			if began := time.Now(); last.IsZero() || lastTag != tag {
				if !last.IsZero() {
					phase.Tag("texels", lastTag, count, began.Sub(last))
				}
				last, lastTag, count = began, tag, 0
			}
			count++

			ao := 1.0
			var normal [3]float64
			var curv float64
			if gs != nil {
				ao, curv = float64(gs.Occlusion), float64(gs.Curvature)
				if normal = [3]float64{float64(gs.Normal[0]), float64(gs.Normal[1]), float64(gs.Normal[2])}; onGPU.Coarse(o) {
					at.On(s, tag)
					normal = scenepagoda.BakeUnit(s.Shading(hit))
				}
				if normals != nil && shader == nil {
					normals.Put(x, y, &t, normal)
				}
			} else if same {
				normal, ao, curv = before.Normal, before.Open, before.Curve
				if normals != nil && shader == nil {
					normals.Put(x, y, &t, normal)
				}
			} else if needAO || normals != nil {
				sn := at.ShadingAt(s, &t)
				if needAO {
					ao = evalSculptAO(s, hit, sn, aoRadius)
					if v := s.Own(); v != nil {
						ao = 1 - (1-ao)*v.Shade()
					}
				}
				if normals != nil && shader == nil {
					normals.Put(x, y, &t, sn)
				}
				normal = sn
			}
			if gs == nil && !same && (shader != nil || opts.BakeORM) && s.Own() == nil {
				curv = evalSculptCurvature(s, hit, finest)
			}
			if spots != nil {
				spots[o] = colorSpot{p: single(t.Point), n: single(scenepagoda.BakeUnit(t.Normal)), tag: t.Tag, mesh: int32(t.Tri.Mesh), open: float32(ao), curv: float32(curv)}
			}
			if fresh != nil {
				now.Put(x, place, &sculptkeep.Texel{Hit: hit, Normal: normal, Open: ao, Curve: curv, Found: t.Found, GPU: gs != nil || same && before.GPU})
			}

			var rough, metal, aoDark, curvRough float64
			if gb != nil {
				rough, metal, aoDark, curvRough = float64(gb.Rough), float64(gb.Metal), float64(gb.AODarken), float64(gb.CurvatureRough)
			} else if needBlend {
				sf := f.SurfaceField(tag)
				brickSide := scenesculpt.SculptBrick * sf.InternalVoxel
				cKey := [4]int64{
					int64(math.Floor((sp[0] - sf.MinB[0]) / brickSide)),
					int64(math.Floor((sp[1] - sf.MinB[1]) / brickSide)),
					int64(math.Floor((sp[2] - sf.MinB[2]) / brickSide)),
					int64(tag),
				}
				if cKeep == nil || cKey != lastColorKey {
					cKeep, lastColorKey = colorKeepAt(cKey), cKey
				}
				if shader != nil {
					sf.BlendLook(cKeep, sp, faceIn(&meshes[t.Tri.Mesh], t.Tri.Idx, inv), edges[t.Tri.Mesh][t.Tri.Tri], w)
				} else {
					sf.BlendOf(cKeep, sp[0], sp[1], sp[2], edges[t.Tri.Mesh][t.Tri.Tri], w, nil, scenesculpt.BlendTexel)
				}
				rough, metal, aoDark, curvRough = f.BlendPBR(w)
			}

			if shader != nil {
				ground := w
				if shader.Tinted(w) {
					// A paint that only tints hides the weights of what lies under it, whose surface still shows.
					ground = under
					f.SurfaceField(tag).BlendOf(cKeep, sp[0], sp[1], sp[2], 0, ground, nil, scenesculpt.BlendGround)
				}
				if faded != nil {
					for i, g := range ground {
						if g > 0.05 && faded[f.Prims[i].Mat] {
							spots[o].faded = true
						}
					}
				}
				seen := near.at(x, y, &t, normal, ao, ground)
				if len(seen) > 0 && seen[0].Reach == 0 {
					// The maps are as dark in the gaps between the surfaces as the coats find them.
					ao = seen[0].Open
				}
				if g := seam.at(x, y, &t, normal, 1, ground); len(g) > 0 {
					// No coat looks round as far as this, so it says nothing but the groove.
					seen = append(seen, scenelook.Around{Reach: -1, Groove: 1 - g[0].Open})
				}
				wets = wet.at(wets, sp, normal)
				if st, ok := shader.Shade(w, ground, hit, normal, ao, curv, wets, seen...); ok {
					_, _, aoDark, curvRough = f.BlendPBR(ground)
					if normals != nil {
						normals.Put(x, y, &t, st.Normal)
					}
					ao *= st.Open
					if opts.BakeORM {
						curvBuf[o] = float32(curv)
						ormBuf[3*o], ormBuf[3*o+1], ormBuf[3*o+2] = 1, float32(scenesculpt.ClampF64(st.Rough-curvRough*curv, 0, 1)), float32(scenesculpt.ClampF64(st.Metal, 0, 1))
						if opts.BakeAO {
							ormBuf[3*o] = float32(ao)
						}
					} else if opts.BakeAO {
						aoBuf[3*o], aoBuf[3*o+1], aoBuf[3*o+2] = float32(ao), float32(ao), float32(ao)
					}
					if opts.ModulateBaseColor {
						factor := scenesculpt.ClampF64(1-aoDark*(1-ao), 0, 1)
						baseBuf[3*o], baseBuf[3*o+1], baseBuf[3*o+2] = float32(st.Color[0]*factor), float32(st.Color[1]*factor), float32(st.Color[2]*factor)
					}
					continue
				}
				if normals != nil {
					normals.Put(x, y, &t, normal)
				}
			}
			if opts.BakeORM {
				curvBuf[o] = float32(curv)
				rOut := scenesculpt.ClampF64(rough-curvRough*curv, 0, 1)
				mOut := scenesculpt.ClampF64(metal, 0, 1)
				aoChan := 1.0
				if opts.BakeAO {
					aoChan = ao
				}
				ormBuf[3*o], ormBuf[3*o+1], ormBuf[3*o+2] = float32(aoChan), float32(rOut), float32(mOut)
			} else if opts.BakeAO {
				ao32 := float32(ao)
				aoBuf[3*o], aoBuf[3*o+1], aoBuf[3*o+2] = ao32, ao32, ao32
			}

			if opts.ModulateBaseColor {
				var c [3]float64
				if gb != nil {
					c = [3]float64{float64(gb.Color[0]), float64(gb.Color[1]), float64(gb.Color[2])}
				} else {
					c = f.BlendColorAt(w, sp[0], sp[1], sp[2])
				}
				factor := scenesculpt.ClampF64(1.0-aoDark*(1.0-ao), 0, 1)
				baseBuf[3*o] = float32(c[0] * factor)
				baseBuf[3*o+1] = float32(c[1] * factor)
				baseBuf[3*o+2] = float32(c[2] * factor)
			}
		}
	}); err != nil {
		return res, err
	}

	if fresh != nil && measured.Load() > 0 {
		opts.Kept.Keep(keepAs, fresh.Bytes())
	}
	if looksAs != "" && looks.fresh() {
		opts.Looks.Keep(looksAs, looks.bytes())
	}

	// Compute deterministic statistics over covered texels before dilation alters buffer contents.
	covered := 0
	var sumAO, minAO, sumRough, sumMetal, sumCurv float64
	minAO = 1.0
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		covered++
		if opts.BakeORM {
			if opts.BakeAO {
				v := float64(ormBuf[3*o])
				sumAO += v
				if v < minAO {
					minAO = v
				}
			}
			sumRough += float64(ormBuf[3*o+1])
			sumMetal += float64(ormBuf[3*o+2])
			sumCurv += float64(curvBuf[o])
		} else if opts.BakeAO {
			v := float64(aoBuf[3*o])
			sumAO += v
			if v < minAO {
				minAO = v
			}
		}
	}
	if onGPU != nil {
		n := int(gpuTexels.Load())
		res.Texels = &scenesculpt.SculptBakeTexels{GPU: n, CPU: covered - n}
	}
	coverage := math.Round(float64(covered)/float64(size*size)*1e4) / 1e4
	if covered == 0 {
		minAO = 1.0
	}

	if opts.BakeORM {
		ormImg := scenesculpt.FinishLinearAtlas(size, ormBuf, owner, [3]float64{1, 0.55, 0})
		ormTex := &scenemodel.Texture{
			Name:    d.Object + "_orm",
			Image:   ormImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			p.Material.MetallicRoughnessTexture = ormTex
			p.Material.Roughness = 1
			p.Material.Metallic = 1
			if opts.BakeAO {
				p.Material.OcclusionTexture = ormTex
				p.Material.OcclusionStrength = float32(aoStrength)
			}
		}
		meanRough, meanMetal, meanCurv := 0.0, 0.0, 0.0
		if covered > 0 {
			meanRough = sumRough / float64(covered)
			meanMetal = sumMetal / float64(covered)
			meanCurv = sumCurv / float64(covered)
		}
		res.ORM = &scenesculpt.SculptORMMap{
			Size:          size,
			Coverage:      coverage,
			MeanRoughness: math.Round(meanRough*1e4) / 1e4,
			MeanMetallic:  math.Round(meanMetal*1e4) / 1e4,
			MeanCurvature: math.Round(meanCurv*1e4) / 1e4,
			HasAO:         opts.BakeAO,
		}
		if opts.BakeAO {
			meanAO := 1.0
			if covered > 0 {
				meanAO = sumAO / float64(covered)
			}
			res.AO = &scenesculpt.SculptAOMap{
				Size:        size,
				Coverage:    coverage,
				Radius:      math.Round(aoRadius*1e6) / 1e6,
				Strength:    math.Round(aoStrength*1e4) / 1e4,
				MeanAO:      math.Round(meanAO*1e4) / 1e4,
				MinAO:       math.Round(minAO*1e4) / 1e4,
				PackedInORM: true,
			}
		}
	} else if opts.BakeAO {
		aoImg := scenesculpt.FinishLinearAtlas(size, aoBuf, owner, [3]float64{1, 1, 1})
		aoTex := &scenemodel.Texture{
			Name:    d.Object + "_ao",
			Image:   aoImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for i := range d.Parts {
			d.Parts[i].Material.OcclusionTexture = aoTex
			d.Parts[i].Material.OcclusionStrength = float32(aoStrength)
		}
		meanAO := 1.0
		if covered > 0 {
			meanAO = sumAO / float64(covered)
		}
		res.AO = &scenesculpt.SculptAOMap{
			Size:     size,
			Coverage: coverage,
			Radius:   math.Round(aoRadius*1e6) / 1e6,
			Strength: math.Round(aoStrength*1e4) / 1e4,
			MeanAO:   math.Round(meanAO*1e4) / 1e4,
			MinAO:    math.Round(minAO*1e4) / 1e4,
		}
	}

	if opts.ModulateBaseColor {
		size, owner := size, owner
		if spots != nil {
			if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
				for o := y * size; o < (y+1)*size; o++ {
					for a := range 3 {
						spots[o].shown[a] = scenesculpt.LinearToSRGBByte(float64(baseBuf[3*o+a]))
					}
				}
			}); err != nil {
				return res, err
			}
			b := colorBake{at: at, f: f, inv: inv, aoRadius: aoRadius, finest: finest, wet: wet, needAO: needAO, keepAt: func(sf *sceneclothedit2.SculptField, tag int32, p [3]float64) *scenesculpt.SculptKeep {
				side := scenesculpt.SculptBrick * sf.InternalVoxel
				return colorKeepAt([4]int64{int64(math.Floor((p[0] - sf.MinB[0]) / side)), int64(math.Floor((p[1] - sf.MinB[1]) / side)), int64(math.Floor((p[2] - sf.MinB[2]) / side)), int64(tag)})
			}}
			size = opts.ColorSize
			// Maps that hold every pattern hold its relief as well.
			from := normals
			if faded == nil {
				from = nil
			}
			var fine *scenepagoda.NormalTexels
			if baseBuf, fine, owner, err = b.fineColors(ctx, size, baseBuf, spots, from); err != nil {
				return res, err
			}
			if fine != nil {
				normals = fine
			}
		}
		baseImg, baseCov := scenesculpt.FinishAtlas(size, baseBuf, owner)
		baseTex := &scenemodel.Texture{
			Name:    d.Object + "_baseColor",
			Image:   baseImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			p.Material.BaseColorTexture = baseTex
			p.Material.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			p.VertexColors = nil
			p.Mesh.Colors = nil
		}
		res.ColorTexture = &scenesculpt.SculptColorTexture{
			Size:     size,
			Coverage: math.Round(float64(baseCov)/float64(size*size)*1e4) / 1e4,
			Sampling: "field",
		}
	}

	if normals != nil {
		nm := normals.Finish(d, f, inv)
		res.Normal = &nm
	}
	return res, nil
}

// knownTexels marks the texels of at's atlas that kept holds, and reports whether any is missing.
func knownTexels(ctx context.Context, at *scenepagoda.AtlasBake, kept *sculptkeep.Texels) (known []bool, missing bool, err error) {
	known = make([]bool, len(at.Owner))
	var none atomic.Bool
	err = scenesculpt.ParallelCtx(ctx, at.Size, func(y int) {
		row := kept.Row(y)
		for x := range at.Size {
			if t, ok := at.Place(x, y); ok {
				_, found := row.Find(x, sculptkeep.Place(t.Tag, t.Point, t.Normal))
				if known[y*at.Size+x] = found; !found {
					none.Store(true)
				}
			}
		}
	})
	return known, none.Load(), err
}

// measuredAs names all but its place on the mesh that a texel's measurements depend on: the surfaces, how the mesh lies on them, how far a texel searches for them, and what is measured how.
func measuredAs(at *scenepagoda.AtlasBake, opts *scenesculpt.SculptPBRBakeOptions, aoRadius float64, ao, normal, curve bool, toWorld, inv math3d.Mat4) string {
	finest, texel := at.Field().FinestDetail(), 0.0
	if !math.IsInf(finest, 1) {
		// Stripes fade by the size of a texel.
		texel = sceneclothedit2.MapTexel(at.Meshes, inv, at.Size)
	}
	return fmt.Sprintf("%s %d %x %x %x %x %t %t %t %x", opts.Surfaces, at.Size, at.Cage, finest, texel, aoRadius, ao, normal, curve, toWorld)
}

// evalSculptAO evaluates deterministic multi-ray, multi-step SDF ambient occlusion at surface point hit with unit outward normal n over radius metres.
// Comparing the sampled SDF against h*cos(theta) gives exact 0 occlusion on flat planes and convex surfaces, and darkens concave crevices and detail folds.
func evalSculptAO(s *scenepagoda.Sampler, hit, n [3]float64, radius float64) float64 {
	u, v := scenesculpt.OrthoBasis(n)
	dirs := [5][3]float64{
		n,
		{scenesculpt.SculptAOTilt*u[0] + scenesculpt.SculptAOTilt*n[0], scenesculpt.SculptAOTilt*u[1] + scenesculpt.SculptAOTilt*n[1], scenesculpt.SculptAOTilt*u[2] + scenesculpt.SculptAOTilt*n[2]},
		{-scenesculpt.SculptAOTilt*u[0] + scenesculpt.SculptAOTilt*n[0], -scenesculpt.SculptAOTilt*u[1] + scenesculpt.SculptAOTilt*n[1], -scenesculpt.SculptAOTilt*u[2] + scenesculpt.SculptAOTilt*n[2]},
		{scenesculpt.SculptAOTilt*v[0] + scenesculpt.SculptAOTilt*n[0], scenesculpt.SculptAOTilt*v[1] + scenesculpt.SculptAOTilt*n[1], scenesculpt.SculptAOTilt*v[2] + scenesculpt.SculptAOTilt*n[2]},
		{-scenesculpt.SculptAOTilt*v[0] + scenesculpt.SculptAOTilt*n[0], -scenesculpt.SculptAOTilt*v[1] + scenesculpt.SculptAOTilt*n[1], -scenesculpt.SculptAOTilt*v[2] + scenesculpt.SculptAOTilt*n[2]},
	}
	cosWeights := [5]float64{1.0, scenesculpt.SculptAOTilt, scenesculpt.SculptAOTilt, scenesculpt.SculptAOTilt, scenesculpt.SculptAOTilt}
	minH := 2 * s.S.Eps
	occTotal := 0.0
	for r := range dirs {
		dir := dirs[r]
		cw := cosWeights[r]
		rayOcc := 0.0
		stepW := 1.0
		for _, t := range scenesculpt.SculptAOSteps {
			h := max(radius*t, minH)
			expected := h * cw
			q := [3]float64{hit[0] + h*dir[0], hit[1] + h*dir[1], hit[2] + h*dir[2]}
			d := s.Sdf(q)
			if d < expected {
				delta := (expected - d) / expected
				if delta > 1 {
					delta = 1
				}
				rayOcc += stepW * delta
			}
			stepW *= 0.5
		}
		occTotal += cw * (rayOcc / scenesculpt.SculptAOWeightSum)
	}
	return scenesculpt.ClampF64(1.0-occTotal/scenesculpt.SculptAOCosSum, 0, 1)
}

// evalSculptCurvature evaluates dimensionless signed mean curvature of the SDF at hit in [-1, 1] via the 6-point Laplacian (positive on convex ridges, 0 on flat planes, negative in concave crevices). When fine detail layers exist, it averages macro voxel-scale and fine detail-scale curvature.
func evalSculptCurvature(s *scenepagoda.Sampler, hit [3]float64, finestDetail float64) float64 {
	f0 := s.Sdf(hit)
	lapAt := func(h float64) float64 {
		sum := s.Sdf([3]float64{hit[0] + h, hit[1], hit[2]}) +
			s.Sdf([3]float64{hit[0] - h, hit[1], hit[2]}) +
			s.Sdf([3]float64{hit[0], hit[1] + h, hit[2]}) +
			s.Sdf([3]float64{hit[0], hit[1] - h, hit[2]}) +
			s.Sdf([3]float64{hit[0], hit[1], hit[2] + h}) +
			s.Sdf([3]float64{hit[0], hit[1], hit[2] - h}) - 6*f0
		return scenesculpt.ClampF64(0.5*sum/h, -1, 1)
	}
	hMed := max(2*s.S.Eps, s.S.F.InternalVoxel)
	c := lapAt(hMed)
	if finestDetail > 0 && finestDetail < hMed*0.75 {
		hFine := max(2*s.S.Eps, finestDetail*0.5)
		c = 0.5 * (c + lapAt(hFine))
	}
	return scenesculpt.ClampF64(c, -1, 1)
}

// faceIn is the unit normal of the triangle idx of m, taken to sculpt space by inv, or zero for one without an area.
func faceIn(m *render3d.Mesh, idx [3]int, inv math3d.Mat4) [3]float64 {
	var p [3][3]float64
	for k, i := range idx {
		v := inv.TransformPoint(m.Positions[i])
		p[k] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	n := scenecore3.Cross3(scenecore3.Sub3(p[1], p[0]), scenecore3.Sub3(p[2], p[0]))
	if l := scenesculpt.Norm3(n); l > 0 {
		return scenesculpt.Scale3(n, 1/l)
	}
	return n
}
