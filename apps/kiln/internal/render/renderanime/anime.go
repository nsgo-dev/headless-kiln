package renderanime

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The same per-pixel surface evaluator serves the regular and tiled preview paths.
type animeFrame struct {
	shadow    *animeShadow
	inv       math3d.Mat4
	env       render3d.AnimeEnv
	points    []render3d.PointLight
	pos, back math3d.Vec3
	ortho     bool
	dx, dy    float32
}

func newAnimeFrame(b *scenemodel.Built, cam *scene3d.Camera, opts renderlookdev.FastPreviewOptions) (animeFrame, error) {
	w, h := float32(opts.W), float32(opts.H)
	inv, ok := cam.ViewProj().Inverse()
	if !ok {
		return animeFrame{}, fmt.Errorf("render: anime shading requires an invertible camera projection")
	}
	rig := b.LightRigNear(cam.Pos)
	env := render3d.DefaultAnimeEnv()
	var shadow *animeShadow
	key, _, _ := b.ShadowLights()
	if key != nil {
		var err error
		shadow, err = newAnimeShadow(b, cam, *key, opts.Workers)
		if err != nil {
			return animeFrame{}, err
		}
	} else if len(rig.Directional) > 0 {
		key = &rig.Directional[0]
	}
	if key != nil {
		env.SunDir = key.Direction.Norm().Scale(-1)
		env.ScatterSunDir = env.SunDir
		env.SunColor = key.Color.Scale(key.Intensity)
	}
	if b.Environment.Present || b.Environment.ToneMap.Exposure > 0 {
		env.Exposure = b.Environment.ToneMap.Exposure
	}
	return animeFrame{shadow: shadow, inv: inv, env: env, points: rig.Point, pos: cam.Pos, back: cam.Forward().Scale(-1).Norm(), ortho: cam.Projection.Kind == scene3d.ProjectionOrthographic, dx: 2 / w, dy: 2 / h}, nil
}

func animeKind(b *scenemodel.Built, d *scenemodel.Drawable, p *scenemodel.Part, foliage bool) (render3d.AnimeMaterialKind, error) {
	for node := d.Node; node != nil; node = node.Parent() {
		doc, ok := node.UserData.(*sceneformat.ObjectDoc)
		if !ok || doc == nil {
			continue
		}
		if value, found := doc.Properties["animeKind"]; found {
			for k := render3d.AnimeKindGouacheArch; k <= render3d.AnimeKindLuminous; k++ {
				if value == k.String() {
					return k, nil
				}
			}
			return 0, fmt.Errorf("render: object %q has invalid animeKind %v", d.Object, value)
		}
	}
	if p.Material.Emissive.LenSq() > 0 {
		return render3d.AnimeKindLuminous, nil
	}
	if d.Skin != nil && p.Skin != nil {
		return render3d.AnimeKindCelSubject, nil
	}
	if foliage {
		return render3d.AnimeKindGouacheFoliage, nil
	}
	if b.Terrains[d.Object] != nil {
		return render3d.AnimeKindGouacheGround, nil
	}
	return render3d.AnimeKindGouacheArch, nil
}

func (a *animeFrame) shade(x, y, z float32, n, base math3d.Vec3, m rendercore.AnimeSurface) color.RGBA {
	// Reconstruct in the original frame so crops and near-plane clipping preserve the world-space brush pattern.
	ndc := math3d.Vec3{X: (x+0.5)*a.dx - 1, Y: 1 - (y+0.5)*a.dy, Z: z}
	world := a.inv.TransformPoint(ndc)
	eye := a.pos.Sub(world)
	view := a.back
	if !a.ortho {
		view = eye.Norm()
	}
	ndc.X += a.dx
	footprint := a.inv.TransformPoint(ndc).Sub(world).Len()
	return a.shadeSurface(world, view, n, base, m, eye.Len(), footprint)
}

func (a *animeFrame) shadeSurface(world, view, n, base math3d.Vec3, m rendercore.AnimeSurface, dist, footprint float32) color.RGBA {
	var local math3d.Vec3
	for _, light := range a.points {
		l := light.Position.Sub(world)
		d2 := l.LenSq()
		if d2 <= 1e-10 {
			continue
		}
		cosine := max(n.Dot(l)/float32(math.Sqrt(float64(d2))), 0)
		local = local.Add(light.Color.Scale(cosine * light.Intensity * render3d.PointLightAttenuation(d2, light.Range)))
	}
	vis := float32(1)
	if a.shadow != nil {
		vis = render3d.EvaluateDirectionalShadow(world, n, a.shadow.uniforms, a.shadow.grid)
	}
	c := render3d.EvaluateAnimeSurface(render3d.AnimeSurfaceInput{
		WorldPos: world, GeomNormal: n, ViewDir: view, Dist: dist, BaseColor: base,
		Metallic: m.Metallic, Roughness: m.Roughness, Emissive: m.Emissive,
		CustomTag: m.Tag, ShadowVis: vis, AmbientOcc: 1, LocalLights: local,
		WorldUVFilterWidth: footprint, BandFilterWidth: a.dy,
	}, a.env)
	// Roll the evaluator's HDR carry into display RGB with one scale to preserve hue.
	if peak := max(c[0], c[1], c[2]); peak > 0.8 {
		scale := float32(1-0.2*math.Exp(-5*(float64(peak)-0.8))) / peak
		for i := range 3 {
			c[i] *= scale
		}
	}
	return color.RGBA{R: renderlookdev.ClampByte(float64(c[0]) * 255), G: renderlookdev.ClampByte(float64(c[1]) * 255), B: renderlookdev.ClampByte(float64(c[2]) * 255), A: 255}
}

type animeShadow struct {
	uniforms render3d.ShadowUniforms
	grid     render3d.ShadowDepthGrid
	mask     uint32
}

func newAnimeShadow(b *scenemodel.Built, cam *scene3d.Camera, key render3d.DirectionalLight, workers int) (*animeShadow, error) {
	bounds, ok := b.WorldBounds()
	if !ok {
		return nil, nil
	}
	bounds = renderlookdev.IncludeFoliageBounds(bounds, b.TerrainList, key.EffectiveShadowMask())
	cfg := render3d.DefaultDirectionalShadowConfig()
	cfg.Direction = key.Direction
	u, err := cfg.UniformsForBounds(bounds)
	if err != nil {
		return nil, fmt.Errorf("render: anime sun: %w", err)
	}
	size := int(cfg.Resolution)
	target := &animeShadow{uniforms: u, mask: key.EffectiveShadowMask(), grid: render3d.ShadowDepthGrid{Width: size, Height: size, Depths: make([]float32, size*size)}}
	for i := range target.grid.Depths {
		target.grid.Depths[i] = 1
	}
	_, _, err = fastRaster(b, cam, renderlookdev.FastPreviewOptions{W: size, H: size, Shading: rendercore.ShadingUnlit, Transparent: true, Workers: workers}, target, image.Rectangle{})
	if errors.Is(err, rendercore.ErrEmptyRender) {
		return nil, nil
	}
	return target, err
}
