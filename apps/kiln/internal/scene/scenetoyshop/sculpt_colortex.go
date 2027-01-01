package scenetoyshop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeSculptColors bakes the colours of f into one size x size sRGB base-colour texture over the UVs of sc's parts, a sculpt wrapped by WrapSculptAsScene whose mesh was unwrapped before PaintSculpt split it (so every part's UVs index one shared atlas), and toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). Every covered texel takes the colour SculptField.Blend gives at its own point: the barycentric interpolation of its triangle's final vertex positions, mapped back into sculpt space. So a colour edge stays as sharp as the field draws it wherever decimation or smoothing put the vertices, where interpolating vertex colours would smear it across every triangle it crosses. Every part's material then samples the texture with a white base colour, and the parts lose their vertex colours, which glTF would multiply in a second time.
func BakeSculptColors(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, size int) (scenesculpt.SculptColorTexture, error) {
	return BakeSculptColorsCtx(context.Background(), sc, f, toWorld, size)
}

// BakeSculptColorsCtx is BakeSculptColors that stops promptly when ctx is cancelled.
func BakeSculptColorsCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, size int) (scenesculpt.SculptColorTexture, error) {
	var out scenesculpt.SculptColorTexture
	err := bakeSculptAtlas(ctx, sc, f, toWorld, size, func(ctx context.Context, d *scenemodel.Drawable, meshes []render3d.Mesh, inv math3d.Mat4) error {
		img, covered, err := f.BakeFieldAtlasCtx(ctx, size, meshes, inv, sc.SculptShellTags)
		if err != nil {
			return err
		}
		tex := atlasTexture(d.Object+"_baseColor", img)
		for i := range d.Parts {
			p := &d.Parts[i]
			p.Material.BaseColorTexture = tex
			p.Material.BaseColor = scenesculpt.WithAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			p.VertexColors = nil
			p.Mesh.Colors = nil
		}
		out = scenesculpt.SculptColorTexture{Size: size, Coverage: coverage(covered, size), Sampling: "field"}
		return nil
	})
	return out, err
}

// coverage is the share of a size x size map's texels that covered ones are, to four places.
func coverage(covered, size int) float64 {
	return math.Round(float64(covered)/float64(size*size)*1e4) / 1e4
}

// atlasTexture is the texture named name that holds img.
func atlasTexture(name string, img *image.NRGBA) *scenemodel.Texture {
	return &scenemodel.Texture{Name: name, Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
}

// bakeSculptAtlas checks what a bake of sc's maps needs, as BakeSculptColors says, and calls bake with the meshes of sc's parts and the transform from them into sculpt space.
func bakeSculptAtlas(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, size int, bake func(ctx context.Context, d *scenemodel.Drawable, meshes []render3d.Mesh, inv math3d.Mat4) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return errors.New("sculpt colour texture: expected one drawable with parts")
	}
	if size < 1 {
		return fmt.Errorf("sculpt colour texture: size %d is not positive", size)
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return errors.New("sculpt colour texture: the mesh transform is not invertible")
	}
	d := sc.Built.Drawables[0]
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || n == 0 {
			return fmt.Errorf("sculpt colour texture: part %d has %d UVs for %d vertices", i, len(p.Mesh.UVs), n)
		}
		meshes[i] = p.Mesh
	}
	if f.HasShells() && sc.SculptShellTags == nil {
		return errors.New("sculpt colour texture: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	return bake(ctx, d, meshes, inv)
}

// BakeSculptLightCtx bakes the light f gives off into one emissive texture over the UVs of sc's parts, as BakeSculptColorsCtx bakes its colours, and gives every part's material that texture times its brightest value, so a glow fades across the surface and ends at the edge of a paint wherever the triangles and the parts do.
func BakeSculptLightCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, size int) (scenesculpt.SculptLightMap, error) {
	var out scenesculpt.SculptLightMap
	err := bakeSculptAtlas(ctx, sc, f, toWorld, size, func(ctx context.Context, d *scenemodel.Drawable, meshes []render3d.Mesh, inv math3d.Mat4) error {
		img, covered, peak, err := f.BakeLightAtlasCtx(ctx, size, meshes, inv, sc.SculptShellTags)
		if err != nil {
			return err
		}
		var tex *scenemodel.Texture
		if peak > 0 {
			tex = atlasTexture(d.Object+"_emissive", img)
		}
		for i := range d.Parts {
			d.Parts[i].Material.EmissiveTexture = tex
			d.Parts[i].Material.Emissive = math3d.Vec3{X: peak, Y: peak, Z: peak}
		}
		out = scenesculpt.SculptLightMap{Size: size, Coverage: coverage(covered, size), Peak: math.Round(float64(peak)*1e4) / 1e4}
		return nil
	})
	return out, err
}
