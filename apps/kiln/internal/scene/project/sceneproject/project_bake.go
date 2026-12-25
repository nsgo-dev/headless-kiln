package sceneproject

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ProjectView is one concept image a projection bake paints from: an orthographic view of the model, or a perspective one seen through its Camera, its colour and subject mask over a W x H rectangle, and where it sits in model space. MetresPerPixel 0 derives the placement from the model: the scale that makes the subject's height (its depth for top and bottom) the model's, with the bottom centre of the subject's box on the bottom centre of the model's.
type ProjectView struct {
	View string
	// Image is the view's colour, W x H; only its RGB is read.
	Image *image.NRGBA
	// Mask is the view's subject, W*H pixels row by row; a pixel outside it never paints.
	Mask           []bool
	MetresPerPixel float64
	AnchorPixel    [2]float64
	AnchorPoint    math3d.Vec3
	// Camera, when set, is the perspective camera the image was seen through, which places it instead of the scale and anchor.
	Camera *scenecore5.ReferenceCamera
}

// ProjectUV is how a projection bake gets the UVs it paints over.
type ProjectUV string

const (
	// ProjectUVAuto keeps the model's UVs when every visible part has them in the unit square without overlapping, and unwraps otherwise.
	ProjectUVAuto ProjectUV = "auto"
	// ProjectUVKeep paints over the model's own UVs, so its other maps stay valid.
	ProjectUVKeep ProjectUV = "keep"
	// ProjectUVUnwrap unwraps every visible part and packs all their charts into one atlas.
	ProjectUVUnwrap ProjectUV = "unwrap"
)

// ProjectRegister is how far a projection bake may move each view to fit its subject to the model's silhouette.
type ProjectRegister string

const (
	ProjectRegisterNone       ProjectRegister = "none"
	ProjectRegisterTranslate  ProjectRegister = "translate"
	ProjectRegisterSimilarity ProjectRegister = "similarity"
)

// ProjectOptions configures ProjectBake; the zero value of each field takes its default.
type ProjectOptions struct {
	// Size is the atlas's width and height in texels (IsValidBakeSize; default 1024).
	Size     int
	UV       ProjectUV
	Register ProjectRegister
	// MaxScale bounds registration's scale to [1/(1+MaxScale), 1+MaxScale] (default 0.15); MaxRotate its turn, in degrees (default 4).
	MaxScale  float64
	MaxRotate float64
	// Sharpness is the power k of a view's facing weight (normal · view)^k (default 4).
	Sharpness float64
	// MaxAngle is the angle, in degrees, between the surface normal and a view past which the view paints nothing, its weight fading over the last 12 degrees before it (default 78).
	MaxAngle float64
	// Feather is how many pixels in from the subject's outline a view's weight takes to reach full strength (default 4).
	Feather float64
	// Posterize, from 2 to 64, quantises the baked atlas to that many colours; 0 leaves it.
	Posterize int
	// Flatten, from 0 to 1, smooths the shading painted into each view, and into the model's own colour that ProjectFillTexture and ProjectFillOriginal fill with, by an edge-preserving filter, moving each colour that far towards the filtered one; 0 leaves them.
	Flatten float64
	// Fill is what texels no view sees take (default ProjectFillDiffuse).
	Fill ProjectFill
	// FillWeight is the fill's weight against a view's facing weight, which is 1 for a view facing the surface head-on: the fill takes over where the views' weights fall below it and hands over to them entirely by twice it, so texels the views see well keep their colour (default 0.15 for ProjectFillTexture, else 0.01). The face and eyes parts use at most 0.01, since the concept shows them head-on.
	FillWeight float64
	// Delight, from 0 to 1, is how much of the lighting baked into the model's own colour, the fill of ProjectFillTexture and ProjectFillOriginal, delightBase divides out.
	Delight float64
	// Parts splits the model into hair, skin, face, eyes and cloth parts with one material each, paints each part only from the pixels of a view that show that part, fitting each part of a view on its own, and, with ProjectFillTexture, mends hair and skin colour the generator's texture paints across the hair line.
	Parts bool
	// KeepFill leaves the fill's colours as they are; otherwise, with ProjectFillTexture, matchFill moves each colour region of the generator's texture towards the views' colours there, so the generator's estimate of the concept and the concept itself meet without patches. ProjectFillOriginal never matches: a material's own colours are authored, not an estimate.
	KeepFill bool
	// FaceDensity multiplies the texel density an unwrap gives the face and eyes parts over the rest (default 1); it needs Parts, forces an unwrap under ProjectUVAuto and cannot be combined with ProjectUVKeep.
	FaceDensity float64
	// FaceTexture paints the face into a texture of its own at twice the finest view's pixel density, from the views as drawn rather than flattened, so the concept's eyes, lashes, brows and mouth keep every pixel however few texels the atlas gives the head; the rest of the atlas stays as it is. The face is the face and eyes parts with Parts, else the surface about the eyes, brows and mouth found painted in the atlas, which takes a material of its own. It cannot be combined with FaceDensity.
	FaceTexture bool
	// FaceEyes redraws the front view's eyes into the face texture as faceart.EyeArt draws them, every edge of the lash line, iris and highlights a curve anti-aliased over the texel, and paints the texture at twice its density about them, so a close-up shows them sharp where the concept gives an eye too few pixels. It needs FaceTexture and a front view.
	FaceEyes bool
	// Name prefixes the baked texture's name (default "projected").
	Name string
}

// ProjectFill is where a projection bake's colour comes from where no view sees the surface.
type ProjectFill string

const (
	// ProjectFillDiffuse spreads the seen colours over the welded mesh.
	ProjectFillDiffuse ProjectFill = "diffuse"
	// ProjectFillOriginal keeps the model's own colour there: its material's base colour times its vertex colours and its base colour texture, read at every texel through the UVs the model was drawn with.
	ProjectFillOriginal ProjectFill = "original"
	// ProjectFillTexture reads the model's own colour as ProjectFillOriginal does, but as a generator's estimate of the concept: a generated model's texture keeps its detail on a decimated or unwrapped mesh, the views blend over it by facing, and it can be mended and matched to the views.
	ProjectFillTexture ProjectFill = "texture"
)

// ProjectViewReport is one view's registration and share of the bake.
type ProjectViewReport struct {
	View           string     `json:"view"`
	Width          int        `json:"width"`
	Height         int        `json:"height"`
	MetresPerPixel float64    `json:"metresPerPixel"`
	IoUBefore      float64    `json:"iouBefore"`
	IoUAfter       float64    `json:"iouAfter"`
	Scale          float64    `json:"scale"`
	Rotation       float64    `json:"rotation"`
	Offset         [2]float64 `json:"offset"`
	// Texels is the share of the surface's texels this view paints most of.
	Texels float64 `json:"texels"`
	// Parts is how each part group of the view was fitted on its own, with Parts.
	Parts []ProjectPartFit `json:"parts,omitempty"`
}

// ProjectResult is what ProjectBake baked.
type ProjectResult struct {
	Size int `json:"size"`
	// UV is "kept" or "unwrapped".
	UV         string  `json:"uv"`
	UVCharts   int     `json:"uvCharts,omitempty"`
	UVCoverage float64 `json:"uvCoverage"`
	// Seen, Partial and Unseen split the surface's texels by how much of their colour the views gave: at least half, some, or none (filled from the surface around them).
	Seen      float64             `json:"seen"`
	Partial   float64             `json:"partial"`
	Unseen    float64             `json:"unseen"`
	Views     []ProjectViewReport `json:"views"`
	Palette   []string            `json:"palette,omitempty"`
	Triangles int                 `json:"triangles"`
	// Parts is how the model was split into parts, with ProjectOptions.Parts; Repaired counts the texels whose hair or skin colour was mended.
	Parts    *ProjectPartsReport `json:"parts,omitempty"`
	Repaired int                 `json:"repaired,omitempty"`
	// Matched counts the fill's colour regions moved towards the views' colours.
	Matched int `json:"matched,omitempty"`
	// Delight is the lighting divided out of the model's own colour, with ProjectOptions.Delight.
	Delight *ProjectDelightReport `json:"delight,omitempty"`
	// BaseColor is the baked sRGB atlas the parts now sample; Coverage maps each texel's class: green seen, yellow partial, red unseen, dark grey no surface.
	BaseColor *image.NRGBA `json:"-"`
	Coverage  *image.NRGBA `json:"-"`
	// PartsMap draws each texel's part, with ProjectOptions.Parts.
	PartsMap *image.NRGBA `json:"-"`
	// FaceSize is the width and height of the face's own texture, FaceColor, with ProjectOptions.FaceTexture, and FaceTexelsPerPixel the texels it gives each pixel of the finest view across.
	FaceSize           int               `json:"faceSize,omitempty"`
	FaceTexelsPerPixel float64           `json:"faceTexelsPerPixel,omitempty"`
	FaceColor          *image.NRGBA      `json:"-"`
	Diagnostics        []diag.Diagnostic `json:"-"`
}

// projectPart is one visible part being painted, with its vertices' rest world positions and unit normals.
type ProjectPart struct {
	D   *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	P   *scenemodel.Part     `json:"-" yaml:"-" xml:"-"`
	Pos [][3]float64
	Nrm [][3]float64 `json:"-" yaml:"-" xml:"-"`
}

// projectCam is a view prepared for sampling: its camera basis, scale, registration and linear colours.
type ProjectCam struct {
	w, h      int
	pos       [3]float64
	right, up [3]float64
	toCam     [3]float64 // unit direction from the model towards the camera; a perspective camera's backward axis
	mpp       float64
	// persp marks a perspective view, whose points project through the focal lengths fx, fy and principal point cx, cy, in pixels.
	persp          bool
	fx, fy, cx, cy float64
	reg            projectSimilarity
	lin            []float32 // linear RGB, 3 per pixel
	// unflat is lin before Flatten smoothed it, kept for a face texture.
	unflat  []float32
	mask    []bool
	feather []float32 // weight from the subject's outline, 0..1
	// With grouped, masks, feathers and regs hold each part group's pixels, their feather and their fit; group groupAll is the whole subject.
	grouped  bool
	masks    [groupCount][]bool
	feathers [groupCount][]float32
	regs     [groupCount]projectSimilarity
}

// pixel is where world point p falls in the view's image, after group g's registration.
func (c *ProjectCam) Pixel(p [3]float64, g int) (float64, float64) {
	x, y := c.project(p)
	if c.grouped && g > GroupAll {
		return c.regs[g].Apply(x, y)
	}
	return c.reg.Apply(x, y)
}

// project is where world point p falls in the view's image before registration.
func (c *ProjectCam) project(p [3]float64) (float64, float64) {
	d := scenecore3.Sub3(p, c.pos)
	if c.persp {
		z := -scenecore3.Dot3(d, c.toCam)
		return c.cx + c.fx*scenecore3.Dot3(d, c.right)/z, c.cy - c.fy*scenecore3.Dot3(d, c.up)/z
	}
	return float64(c.w)/2 + scenecore3.Dot3(d, c.right)/c.mpp, float64(c.h)/2 - scenecore3.Dot3(d, c.up)/c.mpp
}

// towards is the unit direction from world point p towards the camera: toCam for an orthographic view, and towards the camera's position for a perspective one.
func (c *ProjectCam) towards(p [3]float64) [3]float64 {
	if c.persp {
		return scenesculpt.Unit3(scenecore3.Sub3(c.pos, p))
	}
	return c.toCam
}

// projectFaceFillWeight caps the fill's weight on the face and eyes parts, which the concept shows head-on: a generator's features sit elsewhere than the concept's, so any fill blended into a seen face shows as a second, offset eye.
const ProjectFaceFillWeight = 0.01

// projectFillBlend is the fill's weight in a texel whose views weigh w, for a fill weight prior: the whole prior where no view sees the texel, fading to nothing as w climbs from prior to twice it, so the fill takes over only where the views are weak and never dilutes a texel they see well.
func ProjectFillBlend(w, prior float64) float64 {
	return prior * (1 - sceneproctex.Smoothstep(prior, 2*prior, w))
}

func (o ProjectOptions) WithDefaults() ProjectOptions {
	if o.Size == 0 {
		o.Size = 1024
	}
	if o.UV == "" {
		o.UV = ProjectUVAuto
	}
	if o.Register == "" {
		o.Register = ProjectRegisterSimilarity
	}
	if o.MaxScale == 0 {
		o.MaxScale = 0.15
	}
	if o.MaxRotate == 0 {
		o.MaxRotate = 4
	}
	if o.Sharpness == 0 {
		o.Sharpness = 4
	}
	if o.MaxAngle == 0 {
		o.MaxAngle = 78
	}
	if o.Feather == 0 {
		o.Feather = 4
	}
	if o.Name == "" {
		o.Name = "projected"
	}
	if o.Fill == "" {
		o.Fill = ProjectFillDiffuse
	}
	if o.FillWeight == 0 {
		o.FillWeight = 0.01
		if o.Fill == ProjectFillTexture {
			o.FillWeight = 0.15
		}
	}
	if o.FaceDensity == 0 {
		o.FaceDensity = 1
	}
	return o
}

// atlasOwnerTri is the index into rasterizeAtlas's triangles of a covered texel's owner entry own: a covering triangle's, or that of the triangle whose centroid the texel holds.
func AtlasOwnerTri(own int32) int32 {
	if own < 0 {
		return -own - 2
	}
	return own
}

// collectProjectParts lists b's visible parts with triangles, with their vertices placed at rest as the renderer draws them, giving a part without normals flat ones first.
func CollectProjectParts(b *scenemodel.Built) []ProjectPart {
	var parts []ProjectPart
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 || ProjectTriCount(&p.Mesh) == 0 {
				continue
			}
			if len(p.Mesh.Normals) != n {
				sceneassembly.EnsureFlatNormals(&p.Mesh)
			}
			pl := sceneassembly.NewBakePlacement(d, p, jms)
			pp := ProjectPart{D: d, P: p, Pos: make([][3]float64, n), Nrm: make([][3]float64, n)}
			nm, ok := scenecore1.WorldNormalMatrix(pl.World)
			for v := range n {
				m := pl.At(v)
				pp.Pos[v] = scenecore3.V64(m.TransformPoint(p.Mesh.Positions[v]))
				if pl.PerVtx != nil {
					nm, ok = scenecore1.WorldNormalMatrix(m)
				}
				nv := scenecore3.V64(p.Mesh.Normals[v])
				if ok {
					nv = scenecore1.MulMat3Vec(nm, nv)
				}
				pp.Nrm[v] = scenesculpt.Unit3(nv)
			}
			parts = append(parts, pp)
		}
	}
	return parts
}

func ProjectTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// projectUVsUnusable says why the parts' own UVs cannot carry one painted atlas, or "" when they can: a part without UVs or with a triplanar material, UVs outside the unit square, or UV triangles overlapping, also across parts, on more than 2% of the texels they cover at 512 texels.
func ProjectUVsUnusable(parts []ProjectPart) string {
	const res = 512
	hits := make([]uint8, res*res)
	outside, total := 0, 0
	for _, pp := range parts {
		m := &pp.P.Mesh
		if len(m.UVs) != len(m.Positions) {
			return fmt.Sprintf("%s has no UVs", pp.D.Object)
		}
		if pp.P.Material.Triplanar {
			return fmt.Sprintf("%s's material is triplanar", pp.D.Object)
		}
		t := pp.P.Material.UVTransform.Normalized()
		uv := func(i int) (float64, float64) {
			u := m.UVs[i]
			return float64(u.X*t.Scale[0]+t.Offset[0]) * res, float64(u.Y*t.Scale[1]+t.Offset[1]) * res
		}
		for tri := range ProjectTriCount(m) {
			var px, py [3]float64
			for k := range 3 {
				i := 3*tri + k
				if len(m.Indices) > 0 {
					i = int(m.Indices[i])
				}
				px[k], py[k] = uv(i)
			}
			total++
			if min(px[0], px[1], px[2]) < -0.5 || min(py[0], py[1], py[2]) < -0.5 || max(px[0], px[1], px[2]) > res+0.5 || max(py[0], py[1], py[2]) > res+0.5 {
				outside++
				continue
			}
			area := (px[1]-px[0])*(py[2]-py[0]) - (py[1]-py[0])*(px[2]-px[0])
			if math.Abs(area) < 1e-12 {
				continue
			}
			x0, x1 := max(int(math.Ceil(min(px[0], px[1], px[2])-0.5)), 0), min(int(math.Floor(max(px[0], px[1], px[2])-0.5)), res-1)
			y0, y1 := max(int(math.Ceil(min(py[0], py[1], py[2])-0.5)), 0), min(int(math.Floor(max(py[0], py[1], py[2])-0.5)), res-1)
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					if _, in := scenesculpt.AtlasBary(px, py, area, x, y); in && hits[y*res+x] < 255 {
						hits[y*res+x]++
					}
				}
			}
		}
	}
	if outside*100 > total {
		return fmt.Sprintf("%d of %d UV triangles leave the unit square", outside, total)
	}
	covered, over := 0, 0
	for _, h := range hits {
		if h > 0 {
			covered++
		}
		if h > 1 {
			over++
		}
	}
	if covered == 0 {
		return "the UV triangles have no area"
	}
	if over*50 > covered {
		return fmt.Sprintf("%.1f%% of the texels the UVs cover are covered twice", float64(over)*100/float64(covered))
	}
	return ""
}

// stripTextureMaps drops the texture maps the parts' materials sample through UVs an unwrap is about to replace; captureProjectMaps has kept those the new atlas carries.
func StripTextureMaps(parts []ProjectPart) {
	for _, pp := range parts {
		m := &pp.P.Material
		m.BaseColorTexture, m.MetallicRoughnessTexture, m.RoughnessTexture, m.NormalTexture = nil, nil, nil, nil
		m.OcclusionTexture, m.EmissiveTexture, m.TransmissionTexture = nil, nil, nil
	}
}

// projectBVH builds the occlusion BVH over the parts' world triangles and returns it with their bounds. A cutout or blended part bounds the model but hides nothing: where its alpha lets the surface behind show, a view sees that surface.
func ProjectBVH(parts []ProjectPart) (*sceneassembly.BakeBVH, math3d.AABB) {
	bvh := &sceneassembly.BakeBVH{MinB: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, MaxB: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	bounds, boundsMax := bvh.MinB, bvh.MaxB
	for _, pp := range parts {
		m := &pp.P.Mesh
		occludes := pp.P.Material.AlphaMode == render3d.AlphaOpaque
		for t := range ProjectTriCount(m) {
			var idx [3]int
			for k := range 3 {
				idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					idx[k] = int(m.Indices[3*t+k])
				}
			}
			v0, v1, v2 := pp.Pos[idx[0]], pp.Pos[idx[1]], pp.Pos[idx[2]]
			tri := sceneassembly.BakeTri{V0: v0, V1: v1, V2: v2, E1: scenecore3.Sub3(v1, v0), E2: scenecore3.Sub3(v2, v0), Extra: -1}
			fn := scenecore3.Cross3(tri.E1, tri.E2)
			if scenesculpt.Norm3(fn) < 1e-20 {
				continue
			}
			tri.Fn = scenesculpt.Unit3(fn)
			for k := range 3 {
				tri.MinB[k] = min(v0[k], v1[k], v2[k])
				tri.MaxB[k] = max(v0[k], v1[k], v2[k])
				tri.Centroid[k] = (v0[k] + v1[k] + v2[k]) / 3
				bounds[k] = min(bounds[k], tri.MinB[k])
				boundsMax[k] = max(boundsMax[k], tri.MaxB[k])
			}
			if occludes {
				bvh.Tris = append(bvh.Tris, tri)
			}
		}
	}
	if math.IsInf(bounds[0], 1) {
		return bvh, math3d.AABB{}
	}
	bvh.MinB, bvh.MaxB = bounds, boundsMax
	bvh.Diag = scenesculpt.Norm3(scenecore3.Sub3(bvh.MaxB, bvh.MinB))
	if len(bvh.Tris) > 0 {
		bvh.TriIndices = make([]int, len(bvh.Tris))
		for i := range bvh.TriIndices {
			bvh.TriIndices[i] = i
		}
		bvh.Nodes = make([]scenecore1.BakeBVHNode, 0, 2*len(bvh.Tris))
		bvh.BuildNode(0, len(bvh.Tris))
	}
	f := func(v [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
	}
	return bvh, math3d.AABB{Min: f(bvh.MinB), Max: f(bvh.MaxB)}
}

// projector samples the prepared views at a surface point.
type Projector struct {
	Cams            []*ProjectCam `json:"-" yaml:"-" xml:"-"`
	Bvh             *sceneassembly.BakeBVH
	Eps, Far        float64 `json:"-" yaml:"-" xml:"-"`
	CosMax, CosFade float64 `json:"-" yaml:"-" xml:"-"`
	K               float64
}

// sample is the views' weighted linear colour at surface point p with unit shading normal n and unit geometric normal gn, read from the pixels of part group g (groupAll for any) through that group's fit, the sum of their weights and the view that weighs most (-1 for none). With faceTest, a view facing the triangle's back paints nothing.
func (pr *Projector) Sample(p, n, gn [3]float64, faceTest bool, g int) ([3]float64, float64, int) {
	var c [3]float64
	wsum, bestW, bestV := 0.0, 0.0, -1
	for vi, cam := range pr.Cams {
		toCam := cam.towards(p)
		f := scenecore3.Dot3(n, toCam)
		if f <= pr.CosMax {
			continue
		}
		if faceTest && scenecore3.Dot3(gn, toCam) <= 0 {
			continue
		}
		x, y := cam.Pixel(p, g)
		fe, col, ok := cam.Read(x, y, g)
		if !ok || fe <= 0 {
			continue
		}
		off := n
		if faceTest {
			off = gn
		}
		orig := scenecore1.Add3(p, scenesculpt.Scale3(off, pr.Eps))
		if pr.Bvh.AnyHit(orig, toCam, pr.Eps, pr.Far) {
			continue
		}
		w := math.Pow(f, pr.K) * sceneproctex.Smoothstep(pr.CosMax, pr.CosFade, f) * fe
		if w <= 0 {
			continue
		}
		for ch := range 3 {
			c[ch] += w * col[ch]
		}
		wsum += w
		if w > bestW {
			bestW, bestV = w, vi
		}
	}
	if wsum > 0 {
		c = scenesculpt.Scale3(c, 1/wsum)
	}
	return c, wsum, bestV
}

// read is the view's feather weight and linear colour at image point (x, y) among the pixels of part group g: Catmull-Rom bicubic where all sixteen taps are in the group, which keeps a concept's line art crisp when the atlas is denser than the image, clamped to the four nearest pixels' range so it never rings; else bilinear over the group's pixels only. It reports false outside the group.
func (c *ProjectCam) Read(x, y float64, g int) (float64, [3]float64, bool) {
	mask, feather := c.mask, c.feather
	if c.grouped && g > GroupAll {
		mask, feather = c.masks[g], c.feathers[g]
	}
	fx, fy := x-0.5, y-0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)
	var col [3]float64
	fe, wsum := 0.0, 0.0
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for j := range 2 {
		for i := range 2 {
			px, py := x0+i, y0+j
			if px < 0 || py < 0 || px >= c.w || py >= c.h {
				continue
			}
			o := py*c.w + px
			if !mask[o] {
				continue
			}
			w := (1 - math.Abs(float64(i)-tx)) * (1 - math.Abs(float64(j)-ty))
			for ch := range 3 {
				v := float64(c.lin[3*o+ch])
				lo[ch], hi[ch] = min(lo[ch], v), max(hi[ch], v)
			}
			if w <= 0 {
				continue
			}
			wsum += w
			fe += w * float64(feather[o])
			for ch := range 3 {
				col[ch] += w * float64(c.lin[3*o+ch])
			}
		}
	}
	if wsum < 0.25 {
		return 0, col, false
	}
	col = scenesculpt.Scale3(col, 1/wsum)
	if bc, ok := c.bicubic(mask, x0, y0, tx, ty); ok {
		for ch := range 3 {
			col[ch] = min(max(bc[ch], lo[ch]), hi[ch])
		}
	}
	// Bilinear coverage below one fades the weight as the point leaves the subject.
	return fe / wsum * min(wsum, 1), col, true
}

// bicubic is the Catmull-Rom interpolation of the view's colour at fraction (tx, ty) past pixel (x0, y0), or false when one of its sixteen taps is outside the image or mask.
func (c *ProjectCam) bicubic(mask []bool, x0, y0 int, tx, ty float64) ([3]float64, bool) {
	if x0 < 1 || y0 < 1 || x0+2 >= c.w || y0+2 >= c.h {
		return [3]float64{}, false
	}
	cr := func(t float64) [4]float64 {
		t2, t3 := t*t, t*t*t
		return [4]float64{(-t3 + 2*t2 - t) / 2, (3*t3 - 5*t2 + 2) / 2, (-3*t3 + 4*t2 + t) / 2, (t3 - t2) / 2}
	}
	wx, wy := cr(tx), cr(ty)
	var out [3]float64
	for j := range 4 {
		for i := range 4 {
			o := (y0-1+j)*c.w + x0 - 1 + i
			if !mask[o] {
				return [3]float64{}, false
			}
			w := wx[i] * wy[j]
			for ch := range 3 {
				out[ch] += w * float64(c.lin[3*o+ch])
			}
		}
	}
	return out, true
}

// prepareProjectView places, registers and converts one view.
func PrepareProjectView(ctx context.Context, v ProjectView, parts []ProjectPart, partLabel []uint8, grouped bool, bounds math3d.AABB, opts ProjectOptions) (*ProjectCam, ProjectViewReport, error) {
	r := v.Image.Bounds()
	w, h := r.Dx(), r.Dy()
	rep := ProjectViewReport{View: v.View, Width: w, Height: h}
	if !slices.Contains(v.Mask, true) {
		return nil, rep, fmt.Errorf("project: the %s view's mask holds no subject", v.View)
	}
	var c *ProjectCam
	mpp := v.MetresPerPixel
	if v.Camera != nil {
		cam, err := scenecore6.PerspectiveReferenceCamera(v.Camera, w, h, bounds)
		if err != nil {
			return nil, rep, fmt.Errorf("project: %w", err)
		}
		// A perspective view's scale is that at the depth of the model's centre.
		fx, fy, cx, cy := scenecore5.PerspectiveIntrinsics(cam, w, h)
		depth := scenecore3.Dot3(scenecore3.Sub3(scenecore3.V64(bounds.Center()), scenecore3.V64(cam.Pos)), scenecore3.V64(cam.Forward()))
		mpp = max(depth, 1e-6) / fy
		c = newProjectCam(cam, w, h, mpp)
		c.persp, c.fx, c.fy, c.cx, c.cy = true, fx, fy, cx, cy
	} else {
		anchorPx, point := v.AnchorPixel, v.AnchorPoint
		if !(mpp > 0) {
			var err error
			mpp, anchorPx, point, err = placeProjectView(v.View, v.Mask, w, h, bounds)
			if err != nil {
				return nil, rep, err
			}
		}
		cam, err := scenecore6.ReferenceCamera(v.View, w, h, mpp, anchorPx, point, bounds)
		if err != nil {
			return nil, rep, fmt.Errorf("project: %w", err)
		}
		c = newProjectCam(cam, w, h, mpp)
	}
	c.mask = v.Mask
	model := projectSilhouette(parts, c)
	c.reg, rep.IoUBefore, rep.IoUAfter = registerView(model, v.Mask, w, h, opts)
	rep.MetresPerPixel = mpp
	rep.Scale, rep.Rotation = scenecore3.Round4Topo(c.reg.s), scenecore3.Round4Topo(c.reg.theta*180/math.Pi)
	rep.Offset = [2]float64{scenecore3.Round4Topo(c.reg.tx), scenecore3.Round4Topo(c.reg.ty)}
	if err := ctx.Err(); err != nil {
		return nil, rep, err
	}
	c.lin = imageLinear(v.Image)
	if opts.FaceTexture && opts.Flatten > 0 {
		c.unflat = slices.Clone(c.lin)
	}
	if opts.Flatten > 0 {
		FlattenImage(c.lin, v.Mask, nil, w, h, opts.Flatten)
	}
	c.feather = maskFeather(v.Mask, w, h, opts.Feather)
	if grouped {
		groupView(c, projectLabelRaster(parts, partLabel, c), &rep)
		for g := GroupHair; g < groupCount && c.grouped; g++ {
			c.feathers[g] = maskFeather(c.masks[g], w, h, opts.Feather)
		}
	}
	return c, rep, nil
}

func newProjectCam(cam *scene3d.Camera, w, h int, mpp float64) *ProjectCam {
	return &ProjectCam{w: w, h: h, pos: scenecore3.V64(cam.Pos), right: scenesculpt.Unit3(scenecore3.V64(cam.Right())), up: scenesculpt.Unit3(scenecore3.V64(cam.Up())),
		toCam: scenesculpt.Scale3(scenesculpt.Unit3(scenecore3.V64(cam.Forward())), -1), mpp: mpp, reg: projectSimilarity{s: 1}}
}

// placeProjectView is the placement of a view given without one: the scale that makes the subject's box as tall as the model's extent along the image's up axis, and the anchor that puts the box's bottom centre on the bottom centre of the model's.
func placeProjectView(view string, mask []bool, w, h int, bounds math3d.AABB) (float64, [2]float64, math3d.Vec3, error) {
	x0, y0, x1, y1 := w, h, -1, -1
	for y := range h {
		for x := range w {
			if mask[y*w+x] {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
		}
	}
	_, up, _, err := scenecore5.ViewBasis(view)
	if err != nil {
		return 0, [2]float64{}, math3d.Vec3{}, err
	}
	u := scenecore3.V64(up)
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range 8 {
		c := [3]float64{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)}
		if i&1 != 0 {
			c[0] = float64(bounds.Max.X)
		}
		if i&2 != 0 {
			c[1] = float64(bounds.Max.Y)
		}
		if i&4 != 0 {
			c[2] = float64(bounds.Max.Z)
		}
		lo, hi = min(lo, scenecore3.Dot3(c, u)), max(hi, scenecore3.Dot3(c, u))
	}
	if !(hi > lo) {
		return 0, [2]float64{}, math3d.Vec3{}, fmt.Errorf("project: the model has no extent along the %s view's up axis", view)
	}
	mpp := (hi - lo) / float64(y1+1-y0)
	ctr := scenecore3.V64(bounds.Center())
	pt := scenecore1.Add3(ctr, scenesculpt.Scale3(u, lo-scenecore3.Dot3(ctr, u)))
	return mpp, [2]float64{float64(x0+x1+1) / 2, float64(y1 + 1)}, math3d.Vec3{X: float32(pt[0]), Y: float32(pt[1]), Z: float32(pt[2])}, nil
}

// imageLinear is img's RGB as linear floats, three per pixel.
func imageLinear(img *image.NRGBA) []float32 {
	r := img.Bounds()
	w, h := r.Dx(), r.Dy()
	out := make([]float32, 3*w*h)
	for y := range h {
		row := img.Pix[(y)*img.Stride:]
		for x := range w {
			o := 3 * (y*w + x)
			out[o], out[o+1], out[o+2] = scenesculpt.SrgbByteToLinear(row[4*x]), scenesculpt.SrgbByteToLinear(row[4*x+1]), scenesculpt.SrgbByteToLinear(row[4*x+2])
		}
	}
	return out
}

// maskFeather is, for each subject pixel, how far it lies inside the subject's outline (the rectangle's border counting as outline) over feather pixels, eased and clamped to 1, by a two-pass 3-4 chamfer distance.
func maskFeather(mask []bool, w, h int, feather float64) []float32 {
	const big = math.MaxInt32 / 2
	d := make([]int32, w*h)
	for i, m := range mask {
		if m {
			d[i] = big
		}
	}
	at := func(x, y int) int32 {
		if x < 0 || y < 0 || x >= w || y >= h {
			return 0
		}
		return d[y*w+x]
	}
	for y := range h {
		for x := range w {
			o := y*w + x
			if d[o] == 0 {
				continue
			}
			d[o] = min(d[o], at(x-1, y)+3, at(x, y-1)+3, at(x-1, y-1)+4, at(x+1, y-1)+4)
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			o := y*w + x
			if d[o] == 0 {
				continue
			}
			d[o] = min(d[o], at(x+1, y)+3, at(x, y+1)+3, at(x+1, y+1)+4, at(x-1, y+1)+4)
		}
	}
	out := make([]float32, w*h)
	for i, v := range d {
		if v > 0 {
			out[i] = float32(max(sceneproctex.Smoothstep(0, feather, float64(v)/3-0.5), 1e-3))
		}
	}
	return out
}

// finishProjectAtlas encodes lin as sRGB after growing the charts by projectDilation texels, the rest of the gutter taking the mean colour, as finishAtlas does with its wider dilation.
func FinishProjectAtlas(size int, lin []float32, owner []int32) (*image.NRGBA, int) {
	return scenesculpt.FinishAtlasDilated(size, lin, owner, scenecore3.ProjectDilation)
}

// projectCoverageImage draws each texel's class.
func ProjectCoverageImage(size int, class []uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	colors := [4][3]uint8{{40, 40, 46}, {48, 190, 90}, {236, 196, 52}, {220, 60, 60}}
	for o, c := range class {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		p[0], p[1], p[2], p[3] = colors[c][0], colors[c][1], colors[c][2], 255
	}
	return img
}

// originalVertexColors is the linear colour p draws at each vertex: its material's base colour times its vertex colours (Part.VertexColors, else Mesh.Colors) and its base colour texture sampled at the vertex's UV.
func OriginalVertexColors(p *scenemodel.Part) []math3d.Vec4 {
	m := &p.Mesh
	n := len(m.Positions)
	base := p.Material.BaseColor
	var tex *scenecore4.BakeTex
	if p.Material.BaseColorTexture != nil && len(m.UVs) == n && !p.Material.Triplanar {
		tex, _ = scenecore5.NewBakeTex(p.Material.BaseColorTexture)
	}
	uvs, t := sceneuvsets.Raw(m, &p.Material, sceneuvsets.BaseColor)
	out := make([]math3d.Vec4, n)
	for v := range n {
		c := [4]float64{float64(base.X), float64(base.Y), float64(base.Z), float64(base.W)}
		switch {
		case len(p.VertexColors) == n:
			vc := p.VertexColors[v]
			c = [4]float64{c[0] * float64(vc.X), c[1] * float64(vc.Y), c[2] * float64(vc.Z), c[3] * float64(vc.W)}
		case len(m.Colors) == n:
			mc := uint32(m.Colors[v])
			c[0] *= float64(scenesculpt.SrgbByteToLinear(uint8(mc >> 24)))
			c[1] *= float64(scenesculpt.SrgbByteToLinear(uint8(mc >> 16)))
			c[2] *= float64(scenesculpt.SrgbByteToLinear(uint8(mc >> 8)))
		}
		if tex != nil {
			uv := uvs[v]
			at := math3d.Vec2{X: uv.X*t.Scale[0] + t.Offset[0], Y: uv.Y*t.Scale[1] + t.Offset[1]}
			if t.Rotation != 0 || t.Center != (math3d.Vec2{}) {
				at = t.Apply(uv)
			}
			s := tex.SampleBilinear(float64(at.X), float64(at.Y), true)
			for k := range 4 {
				c[k] *= s[k]
			}
		}
		out[v] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(c[3])}
	}
	return out
}
