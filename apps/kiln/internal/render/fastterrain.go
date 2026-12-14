package render

import (
	"iter"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/game/pkg/world3d"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/texsample"
)

type previewItem struct {
	drawable *scenemodel.Drawable
	foliage  bool
	world    math3d.Mat4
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
func previewDrawables(b *scenemodel.Built, eye math3d.Vec3, vp math3d.Mat4) iter.Seq[previewItem] {
	return func(yield func(previewItem) bool) {
		for _, d := range b.Drawables {
			if !yield(previewItem{drawable: d}) {
				return
			}
		}
		var visible []world3d.FoliageInstance
		for _, t := range b.TerrainList {
			if t == nil || t.Node == nil || t.Heightmap == nil || !nodeVisible(t.Node) {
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
				if !yield(previewItem{drawable: d}) {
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
						if !yield(previewItem{drawable: plant, foliage: true, world: model.Mul(local)}) {
							return
						}
					}
				}
			}
		}
	}
}

// Terrain bounds only enclose the heightfield. Include the scattered canopy and the separately authored landmarks in the light volume.
func includeFoliageBounds(bounds math3d.AABB, terrains []*scenemodel.Terrain, mask uint32) math3d.AABB {
	for _, t := range terrains {
		if t == nil || t.Node == nil || t.Heightmap == nil || !nodeVisible(t.Node) || t.Node.Layer&mask == 0 || terrainShadow(t) == render3d.ShadowOff {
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
	color, normal, mr, height *texsample.Sampler
	scale                     math3d.Vec2
}

type previewTerrain struct {
	material render3d.TerrainMaterial
	weights  [2]*texsample.Sampler
	layers   []terrainLayerMaps
	inv      math3d.Mat4
}

func newPreviewTerrain(m render3d.TerrainMaterial, vp math3d.Mat4) *previewTerrain {
	t := &previewTerrain{material: m}
	t.inv, _ = vp.Inverse()
	t.weights[0] = texsample.FromImage(m.SplatMap0, gpu.AddressClampToEdge, gpu.AddressClampToEdge, false)
	t.weights[1] = texsample.FromImage(m.SplatMap1, gpu.AddressClampToEdge, gpu.AddressClampToEdge, false)
	for _, l := range m.Layers {
		s := l.UVScale
		if s.X == 0 {
			s.X = 1
		}
		if s.Y == 0 {
			s.Y = 1
		}
		t.layers = append(t.layers, terrainLayerMaps{
			color:  texsample.FromImage(l.AlbedoImage, gpu.AddressRepeat, gpu.AddressRepeat, false),
			normal: texsample.FromImage(l.NormalImage, gpu.AddressRepeat, gpu.AddressRepeat, false),
			mr:     texsample.FromImage(l.MetallicRoughnessImage, gpu.AddressRepeat, gpu.AddressRepeat, false),
			height: texsample.FromImage(l.HeightImage, gpu.AddressRepeat, gpu.AddressRepeat, false), scale: s})
	}
	return t
}

func (l *terrainLayerMaps) sample(x, y float32) render3d.TerrainEvalLayerSample {
	u, v := float64(x*l.scale.X), float64(y*l.scale.Y)
	var s render3d.TerrainEvalLayerSample
	if l.color != nil {
		c := l.color.Sample(u, v, true)
		s.HasAlbedo = true
		s.AlbedoLinear = [3]float32{float32(c[0]), float32(c[1]), float32(c[2])}
	}
	if l.normal != nil {
		c := l.normal.Sample(u, v, false)
		s.HasNormal = true
		s.NormalSample = [3]float32{float32(c[0]), float32(c[1]), float32(c[2])}
	}
	if l.mr != nil {
		c := l.mr.Sample(u, v, false)
		s.HasMetallicRoughness = true
		s.RoughnessSample = float32(c[1])
		s.MetallicSample = float32(c[2])
	}
	if l.height != nil {
		s.HasHeight = true
		s.HeightSample = float32(l.height.Sample(u, v, false)[0])
	}
	return s
}

func (t *previewTerrain) evaluate(uv math3d.Vec2, n, ndc math3d.Vec3) render3d.TerrainEvalResult {
	in := render3d.TerrainEvalInput{Material: t.material, Normal: n}
	for i, s := range t.weights {
		if s != nil {
			c := s.Sample(float64(uv.X), float64(uv.Y), false)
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
	for i := range t.layers {
		samples[i] = t.layers[i].sample(uv.X, uv.Y)
	}
	if render3d.EvaluateTerrainTriplanarFactor(n, t.material.Triplanar) > 0 {
		var x, y, z [render3d.MaxTerrainLayers]render3d.TerrainEvalLayerSample
		in.WorldPos = t.inv.TransformPoint(ndc)
		scale := t.material.Triplanar.Scale
		if scale == 0 {
			scale = render3d.DefaultTerrainTriplanarScale
		}
		p := in.WorldPos.Scale(scale)
		for i := range t.layers {
			l := &t.layers[i]
			x[i] = l.sample(p.Z, -p.Y)
			y[i] = l.sample(p.X, p.Z)
			z[i] = l.sample(p.X, -p.Y)
		}
		in.TriplanarX, in.TriplanarY, in.TriplanarZ = x[:], y[:], z[:]
	}
	return render3d.EvaluateTerrainMaterial(in)
}
