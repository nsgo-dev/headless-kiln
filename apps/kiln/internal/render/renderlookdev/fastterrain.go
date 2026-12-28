package renderlookdev

import (
	"iter"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

type previewItem struct {
	Drawable *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Foliage  bool
	World    math3d.Mat4
}

func terrainShadow(t *scenemodel.Terrain) render3d.ShadowMode {
	if doc, ok := t.Node.UserData.(*sceneformat.ObjectDoc); ok && doc != nil {
		switch doc.CastShadow {
		case sceneformat.CastShadowOff:
			return render3d.ShadowOff
		case sceneformat.CastShadowDoubleSided:
			return render3d.ShadowDoubleSided
		case sceneformat.CastShadowOnly:
			return render3d.ShadowOnly
		}
	}
	return render3d.ShadowOn
}

// Stream instances in scene order and reuse one drawable per mesh part. A fresh terrain selection keeps preview order independent of the renderer's LOD history.
func PreviewDrawables(b *scenemodel.Built, eye math3d.Vec3, vp math3d.Mat4) iter.Seq[previewItem] {
	return func(yield func(previewItem) bool) {
		for _, d := range b.Drawables {
			if d.LODLevel() > 0 {
				continue
			}
			if !yield(previewItem{Drawable: d}) {
				return
			}
		}
		var visible []world3d.FoliageInstance
		for _, t := range b.TerrainList {
			if t == nil || t.Node == nil || t.Heightmap == nil || !NodeVisible(t.Node) {
				continue
			}
			model := t.Node.WorldMatrix()
			inv, ok := model.Inverse()
			if !ok {
				continue
			}
			f := math3d.FrustumFromMat4(vp.Mul(model))
			var cfg world3d.TerrainLODConfig
			if t.Doc != nil {
				cfg = t.Doc.LODConfig()
			}
			lod := world3d.NewTerrainLOD(t.Heightmap, cfg)
			localEye := inv.TransformPoint(eye)
			shadow := terrainShadow(t)
			d := &scenemodel.Drawable{Object: t.Object, Node: t.Node, Shadow: shadow}
			for _, ch := range lod.Update(localEye, &f) {
				if ch.Mesh == nil || len(ch.Mesh.Indices) == 0 || t.LOD != nil && !t.LOD.IsChunkActive(ch.Coord) {
					continue
				}
				d.Parts = append(d.Parts, scenemodel.Part{Mesh: render3d.MeshFromTerrainMesh(*ch.Mesh), Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}})
			}
			if len(d.Parts) > 0 {
				if !yield(previewItem{Drawable: d}) {
					return
				}
			}

			for _, layer := range t.Foliage {
				if layer == nil || layer.Field == nil || len(layer.Parts) == 0 {
					continue
				}
				q := layer.Quality
				if q == (world3d.QualityProfile{}) {
					q = world3d.DefaultQualityProfile(world3d.QualityHigh)
				}
				visible = layer.Field.CollectVisible(localEye, f, q, visible[:0])
				visible = append(visible, layer.Field.Layer.ExplicitInstances(t.Heightmap)...)
				if len(visible) == 0 {
					continue
				}
				for _, part := range layer.Parts {
					bounds := part.Mesh.Bounds()
					plant := &scenemodel.Drawable{Object: t.Object, Node: t.Node, Shadow: shadow, Parts: []scenemodel.Part{part.Part}}
					for _, instance := range visible {
						local := instance.Transform.Mul(part.LocalMatrix)
						if !f.IntersectsAABB(bounds.Transform(local)) {
							continue
						}
						if !yield(previewItem{Drawable: plant, Foliage: true, World: model.Mul(local)}) {
							return
						}
					}
				}
			}
		}
	}
}

// Terrain bounds only enclose the heightfield. Include the scattered canopy and the separately authored landmarks in the light volume.
func IncludeFoliageBounds(bounds math3d.AABB, terrains []*scenemodel.Terrain, mask uint32) math3d.AABB {
	for _, t := range terrains {
		if t == nil || t.Node == nil || t.Heightmap == nil || !NodeVisible(t.Node) || t.Node.Layer&mask == 0 || terrainShadow(t) == render3d.ShadowOff {
			continue
		}
		model := t.Node.WorldMatrix()
		for _, layer := range t.Foliage {
			if layer == nil || layer.Field == nil || len(layer.Parts) == 0 {
				continue
			}
			if box := layer.Field.Bounds(); !box.Empty() {
				bounds = bounds.Union(box.Transform(model))
			}
			explicit := layer.Field.Layer.ExplicitInstances(t.Heightmap)
			if len(explicit) == 0 {
				continue
			}
			for _, part := range layer.Parts {
				box := part.Mesh.Bounds()
				for _, inst := range explicit {
					bounds = bounds.Union(box.Transform(model.Mul(inst.Transform).Mul(part.LocalMatrix)))
				}
			}
		}
	}
	return bounds
}

type terrainLayerMaps struct {
	color, normal, mr, height *terrainTexture
	scale                     math3d.Vec2
}

type PreviewTerrain struct {
	material render3d.TerrainMaterial
	weights  [2]*terrainTexture
	layers   []terrainLayerMaps
	inv      math3d.Mat4
}

func NewPreviewTerrain(m render3d.TerrainMaterial, vp math3d.Mat4, cache *TerrainTextureCache) *PreviewTerrain {
	t := &PreviewTerrain{material: m}
	t.inv, _ = vp.Inverse()
	t.weights[0] = cache.texture(m.SplatMap0, gpu.AddressClampToEdge, false)
	t.weights[1] = cache.texture(m.SplatMap1, gpu.AddressClampToEdge, false)
	for _, l := range m.Layers {
		s := l.UVScale
		if s.X == 0 {
			s.X = 1
		}
		if s.Y == 0 {
			s.Y = 1
		}
		t.layers = append(t.layers, terrainLayerMaps{
			color:  cache.texture(l.AlbedoImage, gpu.AddressRepeat, true),
			normal: cache.texture(l.NormalImage, gpu.AddressRepeat, false),
			mr:     cache.texture(l.MetallicRoughnessImage, gpu.AddressRepeat, false),
			height: cache.texture(l.HeightImage, gpu.AddressRepeat, false), scale: s})
	}
	return t
}

func (l *terrainLayerMaps) Sample(x, y float32, dx, dy math3d.Vec2) render3d.TerrainEvalLayerSample {
	u, v := float64(x*l.scale.X), float64(y*l.scale.Y)
	dx.X *= l.scale.X
	dx.Y *= l.scale.Y
	dy.X *= l.scale.X
	dy.Y *= l.scale.Y
	var s render3d.TerrainEvalLayerSample
	if l.color != nil {
		c := l.color.Sample(u, v, dx, dy)
		s.HasAlbedo = true
		s.AlbedoLinear = [3]float32{float32(c[0]), float32(c[1]), float32(c[2])}
	}
	if l.normal != nil {
		c := l.normal.Sample(u, v, dx, dy)
		s.HasNormal = true
		s.NormalSample = [3]float32{float32(c[0]), float32(c[1]), float32(c[2])}
	}
	if l.mr != nil {
		c := l.mr.Sample(u, v, dx, dy)
		s.HasMetallicRoughness = true
		s.RoughnessSample = float32(c[1])
		s.MetallicSample = float32(c[2])
	}
	if l.height != nil {
		s.HasHeight = true
		s.HeightSample = float32(l.height.Sample(u, v, dx, dy)[0])
	}
	return s
}

func (t *PreviewTerrain) Evaluate(uv math3d.Vec2, n, ndc math3d.Vec3, fp terrainFootprint) render3d.TerrainEvalResult {
	in := render3d.TerrainEvalInput{Material: t.material, Normal: n}
	for i, s := range t.weights {
		if s != nil {
			c := s.Sample(float64(uv.X), float64(uv.Y), fp.dx, fp.dy)
			dst := &in.Splat0
			if i == 1 {
				dst = &in.Splat1
			}
			for j := range c {
				dst[j] = float32(c[j])
			}
		}
	}
	var samples [render3d.MaxTerrainLayers]render3d.TerrainEvalLayerSample
	in.Samples = samples[:len(t.layers)]
	// Weight zero remains zero under height blending. An empty splat falls back to layer zero.
	var active [render3d.MaxTerrainLayers]bool
	var sum float32
	for i := range t.layers {
		weight := in.Splat0[i%4]
		if i >= 4 {
			weight = in.Splat1[i-4]
		}
		sum += weight
		active[i] = weight > 0
	}
	if sum <= 1e-6 {
		active[0] = true
	}
	for i := range t.layers {
		if active[i] {
			samples[i] = t.layers[i].Sample(uv.X, uv.Y, fp.dx, fp.dy)
		}
	}
	if render3d.EvaluateTerrainTriplanarFactor(n, t.material.Triplanar) > 0 {
		var x, y, z [render3d.MaxTerrainLayers]render3d.TerrainEvalLayerSample
		in.WorldPos = t.inv.TransformPoint(ndc)
		scale := t.material.Triplanar.Scale
		if scale == 0 {
			scale = render3d.DefaultTerrainTriplanarScale
		}
		p := in.WorldPos.Scale(scale)
		dx := t.inv.TransformPoint(ndc.Add(fp.ndcX)).Sub(in.WorldPos).Scale(scale)
		dy := t.inv.TransformPoint(ndc.Add(fp.ndcY)).Sub(in.WorldPos).Scale(scale)
		for i := range t.layers {
			if !active[i] {
				continue
			}
			l := &t.layers[i]
			x[i] = l.Sample(p.Z, -p.Y, math3d.Vec2{X: dx.Z, Y: -dx.Y}, math3d.Vec2{X: dy.Z, Y: -dy.Y})
			y[i] = l.Sample(p.X, p.Z, math3d.Vec2{X: dx.X, Y: dx.Z}, math3d.Vec2{X: dy.X, Y: dy.Z})
			z[i] = l.Sample(p.X, -p.Y, math3d.Vec2{X: dx.X, Y: -dx.Y}, math3d.Vec2{X: dy.X, Y: -dy.Y})
		}
		in.TriplanarX, in.TriplanarY, in.TriplanarZ = x[:], y[:], z[:]
	}
	return render3d.EvaluateTerrainMaterial(in)
}
