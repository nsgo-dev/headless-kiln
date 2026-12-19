package cliassemble2

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenebillboardcloud"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// cloudFill is the share of the atlas the cards' texels aim for before packing; MaxRects packs rectangles of mixed shapes to about 80%, and the rest is headroom so the first try usually fits.
	cloudFill = 0.6
	// cloudMargin is the texels of empty border each card keeps around its triangles, so their antialiased edges are not cut off.
	cloudMargin  = 1.5
	cloudMinCell = 4
)

// cloudCard is a billboard cloud baked from a model: its cards in world space and the albedo and optional normal atlases they show.
type cloudCard struct {
	Albedo, Normal image.Image
	Cards          []scenevfx.BillboardCard
	Center         math3d.Vec3
	Width, Height  float64
	Report         scenebillboardcloud.Report
}

// spec is the BillboardSpec of k's card mesh, as CrossCard.Spec builds a cross card's.
func (k *cloudCard) spec(name, albedoName, normalName string, alphaCutoff float64, unlit bool) scenevfx.BillboardSpec {
	s := scenevfx.BillboardSpec{
		Mode:        scenevfx.BillboardModeCloud,
		Name:        name,
		Center:      k.Center,
		Width:       k.Width,
		Height:      k.Height,
		Cards:       k.Cards,
		Albedo:      k.Albedo,
		AlbedoName:  albedoName,
		AlphaCutoff: alphaCutoff,
		Unlit:       unlit,
	}
	if k.Normal != nil {
		s.Normal = k.Normal
		s.NormalName = normalName
	}
	return s
}

// bakeCloud fits a billboard cloud to built, or its object target, and renders each plane's triangles alone, lit and shadowed as in the model, orthographically onto its card, at one texel density chosen so the cards pack into an atlas at most atlasSize square, for kiln billboard -mode cloud and kiln lodgen -far-lod cloud.
func (a *App) bakeCloud(built *scenemodel.Built, target string, bounds math3d.AABB, opts scenebillboardcloud.Options, atlasSize int, wantNormals bool, c *clicore.Common) (*cloudCard, error) {
	src, err := scenebillboardcloud.Collect(built, target)
	if err != nil {
		return nil, err
	}
	cloud, err := scenebillboardcloud.Fit(src.Triangles, opts)
	if err != nil {
		return nil, err
	}
	sizes, scale, err := cloudCellSizes(cloud.Planes, atlasSize)
	if err != nil {
		return nil, err
	}
	for _, sz := range sizes {
		if sz[0]*c.Ss > clicore.MaxEdge || sz[1]*c.Ss > clicore.MaxEdge {
			return nil, clicore.Usagef("billboard cloud card size %dx%d with -ss %d exceeds %d", sz[0], sz[1], c.Ss, clicore.MaxEdge)
		}
	}

	k := &cloudCard{Center: bounds.Center(), Report: cloud.Report()}
	size := bounds.Size()
	k.Width = max(float64(size.X), float64(size.Z), 1e-3)
	k.Height = max(float64(size.Y), 1e-3)

	albedo := make([]mediasprite.SpriteAtlasInput, len(cloud.Planes))
	var normal []mediasprite.SpriteAtlasInput
	if wantNormals {
		normal = make([]mediasprite.SpriteAtlasInput, len(cloud.Planes))
	}
	wasUnpinned := c.Pinned == nil
	for i := range cloud.Planes {
		p := &cloud.Planes[i]
		w, h := sizes[i][0], sizes[i][1]
		halfW, halfH := float64(w)/(2*scale), float64(h)/(2*scale)
		center := vec3(p.Point(p.Center[0], p.Center[1]))
		u, v, n := vec3(p.U), vec3(p.V), vec3(p.Normal)
		du, dv := u.Scale(float32(halfW)), v.Scale(float32(halfH))
		k.Cards = append(k.Cards, scenevfx.BillboardCard{
			Corners: [4]math3d.Vec3{center.Sub(du).Sub(dv), center.Add(du).Sub(dv), center.Add(du).Add(dv), center.Sub(du).Add(dv)},
			Normal:  n,
		})
		k.Report.Cards[i].Width = climesh.BillboardRound6(2 * halfW)
		k.Report.Cards[i].Height = climesh.BillboardRound6(2 * halfH)

		// The camera faces the plane from the side of its normal, its right along U and its up along V, so the image lies on the card as its UVs map it.
		dist := 2*cloud.Epsilon + 1
		cam := scene3d.NewOrthographicCamera(center.Add(n.Scale(float32(dist))), float32(2*halfH), float32(w)/float32(h), 0.05, float32(dist+2*cloud.Epsilon+1))
		cam.LookAt(center, v)

		lit, flat := src.PlaneScene(cloud, i)
		ro := c.RenderOptions()
		ro.W, ro.H = w, h
		ro.Shading = rendercore.ShadingLit
		ro.Transparent = true
		img, err := renderCloudPlane(lit, ro, cam, c)
		if err != nil {
			return nil, fmt.Errorf("billboard cloud plane %d: %w", i, err)
		}
		name := fmt.Sprintf("plane%03d", i)
		albedo[i] = mediasprite.SpriteAtlasInput{Name: name, Image: img}
		if wantNormals {
			nImg, _ := climesh.RenderBillboardCompanions(flat, cam, img, center, float32(cloud.Epsilon+1), w, h, true, mediatexdelight.ImpostorNormalSpaceTangent, false)
			normal[i] = mediasprite.SpriteAtlasInput{Name: name, Image: nImg}
		}
	}
	if wasUnpinned && c.Pinned != nil {
		a.WarnDevice(*c.Pinned)
	}

	packed, err := mediasprite.PackSpriteAtlas(albedo, cloudAtlasOptions(atlasSize))
	if err != nil {
		return nil, err
	}
	k.Albedo = packed.Image
	for i, e := range packed.Entries {
		k.Cards[i].UV = e.UV
		k.Report.Cards[i].Atlas = [4]int{e.Frame.X, e.Frame.Y, e.Frame.W, e.Frame.H}
	}
	if wantNormals {
		np, err := mediasprite.PackSpriteAtlas(normal, cloudAtlasOptions(atlasSize))
		if err != nil {
			return nil, err
		}
		for i, e := range np.Entries {
			if e.Frame != packed.Entries[i].Frame {
				return nil, fmt.Errorf("billboard cloud: normal atlas packed %s at %+v, albedo at %+v", e.Name, e.Frame, packed.Entries[i].Frame)
			}
		}
		k.Normal = np.Image
	}
	return k, nil
}

// renderCloudPlane renders one plane's scene, pinning c's device to the first session's.
func renderCloudPlane(b *scenemodel.Built, ro rendercore.Options, cam *scene3d.Camera, c *clicore.Common) (*image.RGBA, error) {
	sess, err := renderanime.NewSession(b, ro)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	c.PinDevice(sess.DeviceInfo())
	img, _, err := sess.Frame(cam)
	if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
		return nil, err
	}
	if img == nil {
		img = image.NewRGBA(image.Rect(0, 0, ro.W, ro.H))
	}
	return img, nil
}

// cloudAtlasOptions packs cards as they are, without trimming or turning them, which would move their texels off the UVs, with a gutter and a bled edge against filtering across cards.
func cloudAtlasOptions(atlasSize int) mediasprite.SpriteAtlasOptions {
	return mediasprite.SpriteAtlasOptions{MaxSize: atlasSize, Pad: mediasprite.DefaultSpriteAtlasPad, Extrude: mediasprite.DefaultSpriteAtlasExtrude, Pow2: true}
}

// cloudCellSizes returns each plane's card size in texels and the texels per metre they share: the density that fills cloudFill of an atlasSize square, lowered by tenths until MaxRects packs the cards into it. One density for every card keeps the texture of neighbouring cards equally sharp.
func cloudCellSizes(planes []scenebillboardcloud.Plane, atlasSize int) ([][2]int, float64, error) {
	var area, longest float64
	for _, p := range planes {
		area += 4 * p.HalfW * p.HalfH
		longest = max(longest, 2*p.HalfW, 2*p.HalfH)
	}
	if longest <= 0 {
		return nil, 0, errors.New("billboard cloud: cards have no size")
	}
	edge := float64(atlasSize - 2*(mediasprite.DefaultSpriteAtlasPad+mediasprite.DefaultSpriteAtlasExtrude))
	scale := (edge - 2*cloudMargin) / longest
	if area > 0 {
		scale = min(scale, math.Sqrt(cloudFill*float64(atlasSize*atlasSize)/area))
	}
	sizes := make([][2]int, len(planes))
	for range 60 {
		inputs := make([]mediasprite.SpriteAtlasInput, len(planes))
		for i, p := range planes {
			w := max(cloudMinCell, int(math.Ceil(2*p.HalfW*scale+2*cloudMargin)))
			h := max(cloudMinCell, int(math.Ceil(2*p.HalfH*scale+2*cloudMargin)))
			sizes[i] = [2]int{w, h}
			inputs[i] = mediasprite.SpriteAtlasInput{Name: fmt.Sprintf("plane%03d", i), Image: image.NewNRGBA(image.Rect(0, 0, w, h))}
		}
		if _, err := mediasprite.PackSpriteAtlas(inputs, cloudAtlasOptions(atlasSize)); err == nil {
			return sizes, scale, nil
		}
		scale *= 0.9
	}
	return nil, 0, clicore.Usagef("%d billboard cloud cards do not fit a %d-pixel atlas; raise the atlas size or lower the plane budget", len(planes), atlasSize)
}

func vec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func (a *App) runCloudBillboard(
	built *scenemodel.Built,
	target string,
	bounds math3d.AABB,
	stem, outGLB string,
	opts scenebillboardcloud.Options,
	atlasSize int,
	wantNormals bool,
	alphaCutoff float64,
	unlit bool,
	c *clicore.Common,
	doc *climesh.BillboardResult,
) error {
	k, err := a.bakeCloud(built, target, bounds, opts, atlasSize, wantNormals, c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outGLB), 0o755); err != nil {
		return err
	}
	baseStem := strings.TrimSuffix(outGLB, filepath.Ext(outGLB))
	albedoPath := baseStem + "_albedo.png"
	if err := mediaexr.WritePNG(albedoPath, k.Albedo); err != nil {
		return err
	}
	var normalPath string
	if k.Normal != nil {
		normalPath = baseStem + "_normal.png"
		if err := mediaexr.WritePNG(normalPath, k.Normal); err != nil {
			return err
		}
	}
	cardScene, stats, err := scenevfx.BuildBillboardMesh(k.spec(stem+"_billboard", filepath.Base(albedoPath), filepath.Base(normalPath), alphaCutoff, unlit))
	if err != nil {
		return err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(cardScene.Built, nil)
	if err != nil {
		return err
	}
	if err := mediaexr.WriteFile(outGLB, glbBytes); err != nil {
		return err
	}

	doc.Albedo = albedoPath
	doc.Normal = normalPath
	if normalPath != "" {
		doc.NormalSpace = mediatexdelight.ImpostorNormalSpaceTangent
	}
	doc.Mesh = outGLB
	doc.MeshStats = &stats
	doc.Bytes = len(glbBytes)
	b := k.Albedo.Bounds()
	doc.AtlasWidth, doc.AtlasHeight = b.Dx(), b.Dy()
	doc.Views = len(k.Cards)
	doc.Cloud = &k.Report
	doc.PixelSHA256 = renderanime.PixelHashImage(k.Albedo)

	if !c.Json {
		fmt.Fprintf(a.Stdout, "%s (%d planes, %d tris, %d bytes, %.1f%% of triangles covered)\n%s\n", outGLB, k.Report.Planes, stats.Triangles, len(glbBytes), 100*k.Report.Coverage, albedoPath)
		if normalPath != "" {
			fmt.Fprintln(a.Stdout, normalPath)
		}
	}
	return nil
}
