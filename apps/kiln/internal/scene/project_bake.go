package scene

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// projectDilation is how many texels a projection bake grows every chart by before the rest of the gutter takes the mean colour; the tight packer keeps twice this between charts.
const projectDilation = 2

// ProjectView is one concept image a projection bake paints from: an orthographic view of the model, its colour and subject mask over a W x H rectangle, and where it sits in model space. MetresPerPixel 0 derives the placement from the model: the scale that makes the subject's height (its depth for top and bottom) the model's, with the bottom centre of the subject's box on the bottom centre of the model's.
type ProjectView struct {
	View string
	// Image is the view's colour, W x H; only its RGB is read.
	Image *image.NRGBA
	// Mask is the view's subject, W*H pixels row by row; a pixel outside it never paints.
	Mask           []bool
	MetresPerPixel float64
	AnchorPixel    [2]float64
	AnchorPoint    math3d.Vec3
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
type projectPart struct {
	d   *scenemodel.Drawable
	p   *scenemodel.Part
	pos [][3]float64
	nrm [][3]float64
}

// projectCam is a view prepared for sampling: its camera basis, scale, registration and linear colours.
type projectCam struct {
	w, h      int
	pos       [3]float64
	right, up [3]float64
	toCam     [3]float64 // unit direction from the model towards the camera
	mpp       float64
	reg       projectSimilarity
	lin       []float32 // linear RGB, 3 per pixel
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
func (c *projectCam) pixel(p [3]float64, g int) (float64, float64) {
	d := sub3(p, c.pos)
	x := float64(c.w)/2 + dot3(d, c.right)/c.mpp
	y := float64(c.h)/2 - dot3(d, c.up)/c.mpp
	if c.grouped && g > groupAll {
		return c.regs[g].apply(x, y)
	}
	return c.reg.apply(x, y)
}

// ProjectBake paints views onto the visible parts of b: every texel of a Size x Size atlas over the parts' UVs takes, from each view that sees its surface point (in front of the camera, not hidden by other surface, inside the subject), the view's colour there weighted by (normal · view)^Sharpness, faded towards the angle limit and the subject's outline, so views blend without seams. What no view sees is filled by diffusing the seen colours over the welded mesh, or with ProjectFillOriginal by the model's own colour there, which also gives a faint prior that weakly seen texels lean towards. Each view is first registered to the model's silhouette within the options' bounds. The parts then sample the atlas with a white base colour and lose their vertex colours; unwrapping replaces their UVs and drops the texture maps they sampled through the old ones, each a diagnostic. Every loop writes only its own outputs in a fixed order, so the atlas depends only on the inputs.
func ProjectBake(ctx context.Context, b *scenemodel.Built, views []ProjectView, opts ProjectOptions) (ProjectResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if b == nil {
		return ProjectResult{}, errors.New("project: no model")
	}
	if len(views) == 0 {
		return ProjectResult{}, errors.New("project: no views to paint from")
	}
	opts = opts.withDefaults()
	if !IsValidBakeSize(opts.Size) {
		return ProjectResult{}, fmt.Errorf("project: size %d is not a valid bake size", opts.Size)
	}
	if opts.Delight > 0 && opts.Fill == ProjectFillDiffuse {
		return ProjectResult{}, errors.New("project: delighting reads the model's own colour, which the diffuse fill does not use; fill with the texture or the original colours")
	}
	if opts.FaceDensity != 1 && !opts.Parts {
		return ProjectResult{}, errors.New("project: a face density needs the model split into parts to find the face")
	}
	if !(opts.FaceDensity >= 0.25 && opts.FaceDensity <= 8) {
		return ProjectResult{}, fmt.Errorf("project: face density %g is outside 0.25..8", opts.FaceDensity)
	}
	if opts.FaceDensity != 1 && opts.UV == ProjectUVKeep {
		return ProjectResult{}, errors.New("project: a face density repacks the UVs, which keeping the model's UVs forbids; unwrap them instead")
	}
	if opts.FaceTexture && opts.FaceDensity != 1 {
		return ProjectResult{}, errors.New("project: a face texture gives the face a density of its own, so it cannot be combined with a face density")
	}
	if opts.FaceEyes && !opts.FaceTexture {
		return ProjectResult{}, errors.New("project: redrawn eyes are painted into the face texture, so they need one")
	}
	for i, v := range views {
		if v.Image == nil {
			return ProjectResult{}, fmt.Errorf("project: view %d (%s) has no image", i, v.View)
		}
		r := v.Image.Bounds()
		if len(v.Mask) != r.Dx()*r.Dy() {
			return ProjectResult{}, fmt.Errorf("project: view %s has a %d-pixel mask for a %dx%d image", v.View, len(v.Mask), r.Dx(), r.Dy())
		}
	}
	res := ProjectResult{Size: opts.Size}

	// UVs: keep the model's or unwrap and pack every part into one atlas.
	parts := collectProjectParts(b)
	if len(parts) == 0 {
		return ProjectResult{}, errors.New("project: the model has no visible triangles")
	}
	texCache := map[*scenemodel.Texture]*bakeTex{}
	var seg *projectSegmentation
	if opts.Parts {
		srcs, err := captureProjectBase(ctx, parts, texCache)
		if err != nil {
			return ProjectResult{}, err
		}
		if seg, err = segmentProjectParts(ctx, b, parts, projectBaseList(parts, srcs)); err != nil {
			return ProjectResult{}, err
		}
		if err := splitProjectParts(b, parts, seg.labels); err != nil {
			return ProjectResult{}, err
		}
		parts = collectProjectParts(b)
		res.Parts = &seg.report
	}
	// partLabel is each part's label once the model is split; group is a texel's part group.
	partLabel := make([]uint8, len(parts))
	if seg != nil {
		for i, pp := range parts {
			if l := slices.Index(ProjectPartNames[:], pp.p.Material.Name); l >= 0 {
				partLabel[i] = uint8(l)
			}
		}
	}
	partGroupOf := func(mesh int) int {
		if seg == nil {
			return groupAll
		}
		return partGroup(partLabel[mesh])
	}
	// The model's own base colour, which its fills and the atlas's alpha read through the UVs it was drawn with.
	var baseSrc map[*scenemodel.Part]*projectBaseSource
	if opts.Fill != ProjectFillDiffuse || slices.ContainsFunc(parts, func(pp projectPart) bool { return pp.p.Material.AlphaMode != render3d.AlphaOpaque }) {
		var err error
		if baseSrc, err = captureProjectBase(ctx, parts, texCache); err != nil {
			return ProjectResult{}, err
		}
	}
	if opts.Fill == ProjectFillOriginal || opts.Fill == ProjectFillTexture {
		// The model's own colours also ride on the vertex colours, which an unwrap carries onto its new vertices, for a part whose triangles the unwrap changed.
		for i := range parts {
			parts[i].p.VertexColors = originalVertexColors(parts[i].p)
		}
	}
	mode := opts.UV
	var maps *projectMaps
	if mode == ProjectUVAuto {
		mode = ProjectUVKeep
		if why := projectUVsUnusable(parts); why != "" || (opts.FaceDensity != 1 && seg != nil) {
			mode = ProjectUVUnwrap
		}
	} else if mode == ProjectUVKeep {
		if why := projectUVsUnusable(parts); why != "" {
			return ProjectResult{}, fmt.Errorf("project: cannot paint over the model's UVs: %s; unwrap them instead", why)
		}
	}
	if mode == ProjectUVUnwrap {
		var ds []diag.Diagnostic
		maps, ds = captureProjectMaps(parts)
		res.Diagnostics = append(res.Diagnostics, ds...)
		stripTextureMaps(parts)
		if _, err := ApplyMeshModifiersCtx(ctx, b, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: opts.Size, UnwrapAtlasMax: max(opts.Size, 8192)}); err != nil {
			return ProjectResult{}, fmt.Errorf("project: unwrap: %w", err)
		}
		parts = collectProjectParts(b)
		meshes := make([]*render3d.Mesh, len(parts))
		pos := make([][][3]float64, len(parts))
		density := make([]float64, len(parts))
		for i := range parts {
			meshes[i] = &parts[i].p.Mesh
			pos[i] = parts[i].pos
			density[i] = 1
			if seg != nil && (partLabel[i] == partFace || partLabel[i] == partEyes) {
				density[i] = opts.FaceDensity
			}
		}
		rep, err := repackUVCharts(meshes, pos, opts.Size, density)
		if err != nil {
			return ProjectResult{}, fmt.Errorf("project: %w", err)
		}
		res.UV, res.UVCharts = "unwrapped", rep.Charts
		for i := range parts {
			parts[i].p.Material.UVTransform = render3d.UVTransform{}
			parts[i].p.Material.Triplanar = false
		}
	} else {
		res.UV = "kept"
	}

	// The atlas texels' triangles, over the UVs the material samples.
	uvMeshes := make([]render3d.Mesh, len(parts))
	for i, pp := range parts {
		m := render3d.Mesh{Positions: pp.p.Mesh.Positions, Indices: pp.p.Mesh.Indices, UVs: pp.p.Mesh.UVs}
		if t := pp.p.Material.UVTransform.Normalized(); t != render3d.IdentityUVTransform() {
			m.UVs = make([]math3d.Vec2, len(pp.p.Mesh.UVs))
			for k, uv := range pp.p.Mesh.UVs {
				m.UVs[k] = math3d.Vec2{X: uv.X*t.Scale[0] + t.Offset[0], Y: uv.Y*t.Scale[1] + t.Offset[1]}
			}
		}
		uvMeshes[i] = m
		res.Triangles += projectTriCount(&pp.p.Mesh)
	}
	size := opts.Size
	owner, tris := rasterizeAtlas(size, uvMeshes)
	mds, err := transferProjectMaps(ctx, maps, parts, uvMeshes, owner, tris, size, opts.Name)
	if err != nil {
		return ProjectResult{}, fmt.Errorf("project: carry texture maps: %w", err)
	}
	res.Diagnostics = append(res.Diagnostics, mds...)

	// Occlusion and silhouettes come from the parts' world triangles.
	bvh, bounds := projectBVH(parts)
	diagLen := max(bvh.diag, 1e-4)
	cams := make([]*projectCam, len(views))
	for i, v := range views {
		c, rep, err := prepareProjectView(ctx, v, parts, partLabel, seg != nil, bounds, opts)
		if err != nil {
			return ProjectResult{}, err
		}
		cams[i] = c
		res.Views = append(res.Views, rep)
	}
	pr := &projector{cams: cams, bvh: bvh, eps: 1e-4 * diagLen, far: 4 * diagLen,
		cosMax: math.Cos(opts.MaxAngle * math.Pi / 180), cosFade: math.Cos(max(opts.MaxAngle-12, 0) * math.Pi / 180), k: opts.Sharpness}

	// Texels: each view's weighted colour at the texel's surface point.
	n := size * size
	lin := make([]float32, 3*n)
	wsum := make([]float32, n)
	best := make([]int8, n)
	// The texels' surface points and normals, kept for mending and delighting the model's own colour.
	keepGeo := opts.Fill != ProjectFillDiffuse && (opts.Delight > 0 || seg != nil)
	var tpos, tnrm []float32
	if keepGeo {
		tpos, tnrm = make([]float32, 3*n), make([]float32, 3*n)
	}
	if err := parallelCtx(ctx, size, func(y int) {
		for x := range size {
			o := y*size + x
			best[o] = -1
			bw, t, ok := atlasTexelBary(size, uvMeshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			pp := &parts[t.mesh]
			var p, nn [3]float64
			for k := range 3 {
				p = add3(p, scale3(pp.pos[t.idx[k]], bw[k]))
				nn = add3(nn, scale3(pp.nrm[t.idx[k]], bw[k]))
			}
			gn := cross3(sub3(pp.pos[t.idx[1]], pp.pos[t.idx[0]]), sub3(pp.pos[t.idx[2]], pp.pos[t.idx[0]]))
			if dot3(gn, nn) < 0 {
				// A mirroring placement reverses the world winding; the shading normal, transformed by the inverse transpose, still faces out.
				gn = scale3(gn, -1)
			}
			c, w, v := pr.sample(p, unit3(nn), unit3(gn), true, partGroupOf(t.mesh))
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
			wsum[o], best[o] = float32(w), int8(v)
			if keepGeo {
				un := unit3(nn)
				for k := range 3 {
					tpos[3*o+k], tnrm[3*o+k] = float32(p[k]), float32(un[k])
				}
			}
		}
	}); err != nil {
		return ProjectResult{}, err
	}

	// Fill: per vertex, the seen colours diffused over the welded mesh or the model's own colours, interpolated into every texel; or per texel, the model's own texture.
	var fill [][][3]float64
	if opts.Fill == ProjectFillDiffuse {
		acc := make([]projectVertexAcc, len(parts))
		for i, pp := range parts {
			n := len(pp.pos)
			acc[i] = projectVertexAcc{w: make([]float64, n), cnt: make([]float64, n), c: make([][3]float64, n)}
		}
		for o := range n {
			bw, t, ok := atlasTexelBary(size, uvMeshes, tris, owner[o], o%size, o/size)
			if !ok {
				continue
			}
			a := &acc[t.mesh]
			w := float64(wsum[o])
			c := [3]float64{float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])}
			for k, v := range t.idx {
				a.cnt[v] += bw[k]
				a.w[v] += bw[k] * w
				a.c[v] = add3(a.c[v], scale3(c, bw[k]*w))
			}
		}
		if fill, err = projectFill(ctx, parts, acc, pr, diagLen); err != nil {
			return ProjectResult{}, err
		}
	} else {
		fill = make([][][3]float64, len(parts))
		for i, pp := range parts {
			fill[i] = make([][3]float64, len(pp.pos))
			for v := range fill[i] {
				if v < len(pp.p.VertexColors) {
					c := pp.p.VertexColors[v]
					fill[i][v] = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
				}
			}
		}
	}
	fillLin := make([]float32, 3*n)
	for o := range n {
		bw, t, ok := atlasTexelBary(size, uvMeshes, tris, owner[o], o%size, o/size)
		if !ok {
			continue
		}
		var f [3]float64
		for k := range 3 {
			f = add3(f, scale3(fill[t.mesh][t.idx[k]], bw[k]))
		}
		fillLin[3*o], fillLin[3*o+1], fillLin[3*o+2] = float32(f[0]), float32(f[1]), float32(f[2])
	}
	var alpha []float32
	if baseSrc != nil {
		srcs := make([]*projectBaseSource, len(parts))
		for i, pp := range parts {
			s := baseSrc[pp.p]
			if s != nil && s.tris != projectTriCount(&pp.p.Mesh) {
				if opts.Fill != ProjectFillDiffuse {
					res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, Object: pp.d.Object,
						Message: "the unwrap changed the part's triangles, so its own texture cannot be read through its old UVs and it fills with its colour at each vertex",
						Fix:     "paint over the model's own UVs with -uv keep when they do not overlap"})
				}
				s = nil
			}
			srcs[i] = s
		}
		texLin, a, err := bakeProjectBase(ctx, size, uvMeshes, tris, owner, srcs)
		if err != nil {
			return ProjectResult{}, err
		}
		alpha = a
		for o := range n {
			if opts.Fill == ProjectFillDiffuse {
				// Only the atlas's alpha was wanted.
				break
			}
			own := owner[o]
			if own == atlasUncovered {
				continue
			}
			t := tris[atlasOwnerTri(own)]
			if srcs[t.mesh] != nil {
				copy(fillLin[3*o:3*o+3], texLin[3*o:3*o+3])
			}
		}
	}
	if opts.Fill != ProjectFillDiffuse {
		group := make([]int8, n)
		for o := range n {
			group[o] = -1
			if own := owner[o]; own != atlasUncovered {
				group[o] = int8(partGroupOf(tris[atlasOwnerTri(own)].mesh))
			}
		}
		if seg != nil && opts.Fill == ProjectFillTexture {
			// Only the generator's estimate is mended, not authored colours. Around the eyes a hair-coloured iris is no stray hair.
			keep := make([]bool, n)
			for o := range n {
				if group[o] < 0 {
					continue
				}
				l := partLabel[tris[atlasOwnerTri(owner[o])].mesh]
				u, v, w := seg.face.coords([3]float64{float64(tpos[3*o]), float64(tpos[3*o+1]), float64(tpos[3*o+2])})
				keep[o] = l == partEyes || (l == partFace && v > seg.face.nose && v < seg.face.brows+0.1 && math.Abs(u) < 0.8 && w > 0)
			}
			res.Repaired = repairHairSkin(fillLin, group, keep, seg.cls)
		}
		var regions []int32
		match := !opts.KeepFill && opts.Fill == ProjectFillTexture
		if opts.Delight > 0 || match {
			regions = delightRegionsOf(fillLin, group)
		}
		if opts.Delight > 0 {
			ao, err := projectVertexAO(ctx, parts, bvh, delightAOReach*diagLen, 1e-4*diagLen)
			if err != nil {
				return ProjectResult{}, err
			}
			tex := make([]delightTexel, n)
			for o := range n {
				tex[o].region = regions[o]
				if regions[o] < 0 {
					continue
				}
				bw, t, _ := atlasTexelBary(size, uvMeshes, tris, owner[o], o%size, o/size)
				a := 0.0
				for k := range 3 {
					a += bw[k] * float64(ao[t.mesh][t.idx[k]])
				}
				tex[o].n = [3]float32{tnrm[3*o], tnrm[3*o+1], tnrm[3*o+2]}
				tex[o].ao = float32(a)
			}
			d := delightBase(fillLin, tex, opts.Delight)
			res.Delight = &d
		}
		if opts.Flatten > 0 {
			mi := make([]meshIndices, len(uvMeshes))
			for i := range uvMeshes {
				mi[i] = meshIndices{verts: len(uvMeshes[i].Positions), tris: projectTriCount(&uvMeshes[i]), idx: uvMeshes[i].Indices}
			}
			charts := atlasCharts(mi, tris, owner)
			surf := make([]bool, n)
			for o := range n {
				surf[o] = charts[o] >= 0
			}
			flattenImage(fillLin, surf, charts, size, size, opts.Flatten)
		}
		if match {
			res.Matched = matchFill(fillLin, lin, wsum, regions, opts.FillWeight)
		}
	}

	// Blend: each texel's views over its fill, which hands over to the views as their weight passes FillWeight.
	prior := opts.FillWeight
	counts := make([]int, len(cams))
	surface, seen, partial := 0, 0, 0
	class := make([]uint8, n) // 0 no surface, 1 seen, 2 partial, 3 unseen
	var texelPart []uint8
	if seg != nil {
		texelPart = make([]uint8, n)
	}
	for o := range n {
		if seg != nil {
			texelPart[o] = partCount
		}
		own := owner[o]
		if own == atlasUncovered {
			continue
		}
		if seg != nil {
			texelPart[o] = partLabel[tris[atlasOwnerTri(own)].mesh]
		}
		surface++
		w := float64(wsum[o])
		pr := prior
		if seg != nil && (texelPart[o] == partFace || texelPart[o] == partEyes) {
			pr = min(pr, projectFaceFillWeight)
		}
		f := projectFillBlend(w, pr)
		for ch := range 3 {
			lin[3*o+ch] = float32((float64(lin[3*o+ch])*w + float64(fillLin[3*o+ch])*f) / (w + f))
		}
		switch conf := w / (w + f); {
		case conf >= 0.5:
			seen++
			class[o] = 1
		case w > 0:
			partial++
			class[o] = 2
		default:
			class[o] = 3
		}
		if best[o] >= 0 {
			counts[best[o]]++
		}
	}
	if surface > 0 {
		res.Seen = round4Topo(float64(seen) / float64(surface))
		res.Partial = round4Topo(float64(partial) / float64(surface))
		res.Unseen = round4Topo(float64(surface-seen-partial) / float64(surface))
		res.UVCoverage = round4Topo(float64(surface) / float64(n))
		for i := range res.Views {
			res.Views[i].Texels = round4Topo(float64(counts[i]) / float64(surface))
		}
	}
	img, _ := finishProjectAtlas(size, lin, owner)
	if opts.Posterize > 0 {
		res.Palette = posterizeAtlas(img, opts.Posterize, class)
	}
	if alpha != nil {
		applyProjectAlpha(img, size, alpha, owner)
	}
	res.BaseColor = img
	res.Coverage = projectCoverageImage(size, class)
	if seg != nil {
		res.PartsMap = partsAtlasImage(size, texelPart)
	}

	tex := &scenemodel.Texture{Name: opts.Name + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	for i := range parts {
		p := parts[i].p
		p.Material.BaseColorTexture = tex
		p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: p.Material.BaseColor.W}
		p.VertexColors = nil
		p.Mesh.Colors = nil
		p.Mesh.LinearColors = nil
	}
	if opts.FaceTexture {
		// The face texture's parts, by material ID: the face and eyes parts, or the region about the eyes and mouth now painted, split off.
		var faceMats map[uint32]bool
		if seg != nil {
			faceMats = map[uint32]bool{}
			for _, pp := range parts {
				if n := pp.p.Material.Name; n == ProjectPartNames[partFace] || n == ProjectPartNames[partEyes] {
					faceMats[pp.p.MaterialID] = true
				}
			}
		} else {
			fm, ds, err := projectFaceRegion(b, parts)
			if err != nil {
				return ProjectResult{}, err
			}
			res.Diagnostics = append(res.Diagnostics, ds...)
			if fm != nil {
				faceMats = fm
				parts = collectProjectParts(b)
			}
		}
		if faceMats != nil {
			// Without parts every texel takes the fill weight and any pixel of a view, as the atlas's do.
			faceFill := opts.FillWeight
			if seg != nil {
				faceFill = min(prior, projectFaceFillWeight)
			}
			group := func(mesh int) int {
				if seg == nil {
					return groupAll
				}
				return partGroup(partLabel[mesh])
			}
			var eyes *projectEyes
			if opts.FaceEyes {
				var ds []diag.Diagnostic
				eyes, ds = newProjectEyes(views, cams)
				res.Diagnostics = append(res.Diagnostics, ds...)
			}
			fr, err := bakeProjectFace(ctx, parts, faceMats, tex, pr, group, faceFill, opts, res.Palette, eyes)
			if err != nil {
				return ProjectResult{}, err
			}
			res.Diagnostics = append(res.Diagnostics, fr.ds...)
			res.FaceSize, res.FaceTexelsPerPixel, res.FaceColor = fr.size, fr.texelsPerPixel, fr.img
		}
	}
	if res.Unseen > 0.25 && opts.Fill != ProjectFillTexture {
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeProjectUnseen, Stage: diag.StageBake,
			Message: fmt.Sprintf("no view sees %.1f%% of the surface, so its colour there comes only from the fill", res.Unseen*100),
			Fix:     "add a view that faces the unseen surface (the coverage map shows it in red), raise -max-angle, or keep the model's own colour there with -fill original or -fill texture"})
	}
	for _, v := range res.Views {
		if v.IoUAfter < 0.75 {
			res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeProjectRegistration, Stage: diag.StageBake,
				Message: fmt.Sprintf("the %s view's subject overlaps the model's silhouette by only %.2f IoU after registration, so its colours land off their surface", v.View, v.IoUAfter),
				Fix:     "use a view drawn in the model's pose and proportions, or check its placement (metresPerPixel and anchor)"})
		}
	}
	return res, nil
}

// projectFaceFillWeight caps the fill's weight on the face and eyes parts, which the concept shows head-on: a generator's features sit elsewhere than the concept's, so any fill blended into a seen face shows as a second, offset eye.
const projectFaceFillWeight = 0.01

// projectFillBlend is the fill's weight in a texel whose views weigh w, for a fill weight prior: the whole prior where no view sees the texel, fading to nothing as w climbs from prior to twice it, so the fill takes over only where the views are weak and never dilutes a texel they see well.
func projectFillBlend(w, prior float64) float64 {
	return prior * (1 - smoothstep(prior, 2*prior, w))
}

func (o ProjectOptions) withDefaults() ProjectOptions {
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
func atlasOwnerTri(own int32) int32 {
	if own < 0 {
		return -own - 2
	}
	return own
}

// collectProjectParts lists b's visible parts with triangles, with their vertices placed at rest as the renderer draws them, giving a part without normals flat ones first.
func collectProjectParts(b *scenemodel.Built) []projectPart {
	var parts []projectPart
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 || projectTriCount(&p.Mesh) == 0 {
				continue
			}
			if len(p.Mesh.Normals) != n {
				ensureFlatNormals(&p.Mesh)
			}
			pl := newBakePlacement(d, p, jms)
			pp := projectPart{d: d, p: p, pos: make([][3]float64, n), nrm: make([][3]float64, n)}
			nm, ok := worldNormalMatrix(pl.world)
			for v := range n {
				m := pl.at(v)
				pp.pos[v] = v64(m.TransformPoint(p.Mesh.Positions[v]))
				if pl.perVtx != nil {
					nm, ok = worldNormalMatrix(m)
				}
				nv := v64(p.Mesh.Normals[v])
				if ok {
					nv = mulMat3Vec(nm, nv)
				}
				pp.nrm[v] = unit3(nv)
			}
			parts = append(parts, pp)
		}
	}
	return parts
}

func projectTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

// projectUVsUnusable says why the parts' own UVs cannot carry one painted atlas, or "" when they can: a part without UVs or with a triplanar material, UVs outside the unit square, or UV triangles overlapping, also across parts, on more than 2% of the texels they cover at 512 texels.
func projectUVsUnusable(parts []projectPart) string {
	const res = 512
	hits := make([]uint8, res*res)
	outside, total := 0, 0
	for _, pp := range parts {
		m := &pp.p.Mesh
		if len(m.UVs) != len(m.Positions) {
			return fmt.Sprintf("%s has no UVs", pp.d.Object)
		}
		if pp.p.Material.Triplanar {
			return fmt.Sprintf("%s's material is triplanar", pp.d.Object)
		}
		t := pp.p.Material.UVTransform.Normalized()
		uv := func(i int) (float64, float64) {
			u := m.UVs[i]
			return float64(u.X*t.Scale[0]+t.Offset[0]) * res, float64(u.Y*t.Scale[1]+t.Offset[1]) * res
		}
		for tri := range projectTriCount(m) {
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
					if _, in := atlasBary(px, py, area, x, y); in && hits[y*res+x] < 255 {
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
func stripTextureMaps(parts []projectPart) {
	for _, pp := range parts {
		m := &pp.p.Material
		m.BaseColorTexture, m.MetallicRoughnessTexture, m.RoughnessTexture, m.NormalTexture = nil, nil, nil, nil
		m.OcclusionTexture, m.EmissiveTexture, m.TransmissionTexture = nil, nil, nil
	}
}

// projectBVH builds the occlusion BVH over the parts' world triangles and returns it with their bounds. A cutout or blended part bounds the model but hides nothing: where its alpha lets the surface behind show, a view sees that surface.
func projectBVH(parts []projectPart) (*bakeBVH, math3d.AABB) {
	bvh := &bakeBVH{minB: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, maxB: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	bounds, boundsMax := bvh.minB, bvh.maxB
	for _, pp := range parts {
		m := &pp.p.Mesh
		occludes := pp.p.Material.AlphaMode == render3d.AlphaOpaque
		for t := range projectTriCount(m) {
			var idx [3]int
			for k := range 3 {
				idx[k] = 3*t + k
				if len(m.Indices) > 0 {
					idx[k] = int(m.Indices[3*t+k])
				}
			}
			v0, v1, v2 := pp.pos[idx[0]], pp.pos[idx[1]], pp.pos[idx[2]]
			tri := bakeTri{v0: v0, v1: v1, v2: v2, e1: sub3(v1, v0), e2: sub3(v2, v0), extra: -1}
			fn := cross3(tri.e1, tri.e2)
			if norm3(fn) < 1e-20 {
				continue
			}
			tri.fn = unit3(fn)
			for k := range 3 {
				tri.minB[k] = min(v0[k], v1[k], v2[k])
				tri.maxB[k] = max(v0[k], v1[k], v2[k])
				tri.centroid[k] = (v0[k] + v1[k] + v2[k]) / 3
				bounds[k] = min(bounds[k], tri.minB[k])
				boundsMax[k] = max(boundsMax[k], tri.maxB[k])
			}
			if occludes {
				bvh.tris = append(bvh.tris, tri)
			}
		}
	}
	if math.IsInf(bounds[0], 1) {
		return bvh, math3d.AABB{}
	}
	bvh.minB, bvh.maxB = bounds, boundsMax
	bvh.diag = norm3(sub3(bvh.maxB, bvh.minB))
	if len(bvh.tris) > 0 {
		bvh.triIndices = make([]int, len(bvh.tris))
		for i := range bvh.triIndices {
			bvh.triIndices[i] = i
		}
		bvh.nodes = make([]bakeBVHNode, 0, 2*len(bvh.tris))
		bvh.buildNode(0, len(bvh.tris))
	}
	f := func(v [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
	}
	return bvh, math3d.AABB{Min: f(bvh.minB), Max: f(bvh.maxB)}
}

// projector samples the prepared views at a surface point.
type projector struct {
	cams            []*projectCam
	bvh             *bakeBVH
	eps, far        float64
	cosMax, cosFade float64
	k               float64
}

// sample is the views' weighted linear colour at surface point p with unit shading normal n and unit geometric normal gn, read from the pixels of part group g (groupAll for any) through that group's fit, the sum of their weights and the view that weighs most (-1 for none). With faceTest, a view facing the triangle's back paints nothing.
func (pr *projector) sample(p, n, gn [3]float64, faceTest bool, g int) ([3]float64, float64, int) {
	var c [3]float64
	wsum, bestW, bestV := 0.0, 0.0, -1
	for vi, cam := range pr.cams {
		f := dot3(n, cam.toCam)
		if f <= pr.cosMax {
			continue
		}
		if faceTest && dot3(gn, cam.toCam) <= 0 {
			continue
		}
		x, y := cam.pixel(p, g)
		fe, col, ok := cam.read(x, y, g)
		if !ok || fe <= 0 {
			continue
		}
		off := n
		if faceTest {
			off = gn
		}
		orig := add3(p, scale3(off, pr.eps))
		if pr.bvh.anyHit(orig, cam.toCam, pr.eps, pr.far) {
			continue
		}
		w := math.Pow(f, pr.k) * smoothstep(pr.cosMax, pr.cosFade, f) * fe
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
		c = scale3(c, 1/wsum)
	}
	return c, wsum, bestV
}

// read is the view's feather weight and linear colour at image point (x, y) among the pixels of part group g: Catmull-Rom bicubic where all sixteen taps are in the group, which keeps a concept's line art crisp when the atlas is denser than the image, clamped to the four nearest pixels' range so it never rings; else bilinear over the group's pixels only. It reports false outside the group.
func (c *projectCam) read(x, y float64, g int) (float64, [3]float64, bool) {
	mask, feather := c.mask, c.feather
	if c.grouped && g > groupAll {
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
	col = scale3(col, 1/wsum)
	if bc, ok := c.bicubic(mask, x0, y0, tx, ty); ok {
		for ch := range 3 {
			col[ch] = min(max(bc[ch], lo[ch]), hi[ch])
		}
	}
	// Bilinear coverage below one fades the weight as the point leaves the subject.
	return fe / wsum * min(wsum, 1), col, true
}

// bicubic is the Catmull-Rom interpolation of the view's colour at fraction (tx, ty) past pixel (x0, y0), or false when one of its sixteen taps is outside the image or mask.
func (c *projectCam) bicubic(mask []bool, x0, y0 int, tx, ty float64) ([3]float64, bool) {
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
func prepareProjectView(ctx context.Context, v ProjectView, parts []projectPart, partLabel []uint8, grouped bool, bounds math3d.AABB, opts ProjectOptions) (*projectCam, ProjectViewReport, error) {
	r := v.Image.Bounds()
	w, h := r.Dx(), r.Dy()
	rep := ProjectViewReport{View: v.View, Width: w, Height: h}
	if !slices.Contains(v.Mask, true) {
		return nil, rep, fmt.Errorf("project: the %s view's mask holds no subject", v.View)
	}
	mpp, anchorPx, point := v.MetresPerPixel, v.AnchorPixel, v.AnchorPoint
	if !(mpp > 0) {
		var err error
		mpp, anchorPx, point, err = placeProjectView(v.View, v.Mask, w, h, bounds)
		if err != nil {
			return nil, rep, err
		}
	}
	cam, err := ReferenceCamera(v.View, w, h, mpp, anchorPx, point, bounds)
	if err != nil {
		return nil, rep, fmt.Errorf("project: %w", err)
	}
	c := newProjectCam(cam, w, h, mpp)
	c.mask = v.Mask
	model := projectSilhouette(parts, c)
	c.reg, rep.IoUBefore, rep.IoUAfter = registerView(model, v.Mask, w, h, opts)
	rep.MetresPerPixel = mpp
	rep.Scale, rep.Rotation = round4Topo(c.reg.s), round4Topo(c.reg.theta*180/math.Pi)
	rep.Offset = [2]float64{round4Topo(c.reg.tx), round4Topo(c.reg.ty)}
	if err := ctx.Err(); err != nil {
		return nil, rep, err
	}
	c.lin = imageLinear(v.Image)
	if opts.FaceTexture && opts.Flatten > 0 {
		c.unflat = slices.Clone(c.lin)
	}
	if opts.Flatten > 0 {
		flattenImage(c.lin, v.Mask, nil, w, h, opts.Flatten)
	}
	c.feather = maskFeather(v.Mask, w, h, opts.Feather)
	if grouped {
		groupView(c, projectLabelRaster(parts, partLabel, c), &rep)
		for g := groupHair; g < groupCount && c.grouped; g++ {
			c.feathers[g] = maskFeather(c.masks[g], w, h, opts.Feather)
		}
	}
	return c, rep, nil
}

func newProjectCam(cam *scene3d.Camera, w, h int, mpp float64) *projectCam {
	return &projectCam{w: w, h: h, pos: v64(cam.Pos), right: unit3(v64(cam.Right())), up: unit3(v64(cam.Up())),
		toCam: scale3(unit3(v64(cam.Forward())), -1), mpp: mpp, reg: projectSimilarity{s: 1}}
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
	_, up, _, err := viewBasis(view)
	if err != nil {
		return 0, [2]float64{}, math3d.Vec3{}, err
	}
	u := v64(up)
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
		lo, hi = min(lo, dot3(c, u)), max(hi, dot3(c, u))
	}
	if !(hi > lo) {
		return 0, [2]float64{}, math3d.Vec3{}, fmt.Errorf("project: the model has no extent along the %s view's up axis", view)
	}
	mpp := (hi - lo) / float64(y1+1-y0)
	ctr := v64(bounds.Center())
	pt := add3(ctr, scale3(u, lo-dot3(ctr, u)))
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
			out[o], out[o+1], out[o+2] = srgbByteToLinear(row[4*x]), srgbByteToLinear(row[4*x+1]), srgbByteToLinear(row[4*x+2])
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
			out[i] = float32(max(smoothstep(0, feather, float64(v)/3-0.5), 1e-3))
		}
	}
	return out
}

// finishProjectAtlas encodes lin as sRGB after growing the charts by projectDilation texels, the rest of the gutter taking the mean colour, as finishAtlas does with its wider dilation.
func finishProjectAtlas(size int, lin []float32, owner []int32) (*image.NRGBA, int) {
	return finishAtlasDilated(size, lin, owner, projectDilation)
}

// projectCoverageImage draws each texel's class.
func projectCoverageImage(size int, class []uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	colors := [4][3]uint8{{40, 40, 46}, {48, 190, 90}, {236, 196, 52}, {220, 60, 60}}
	for o, c := range class {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		p[0], p[1], p[2], p[3] = colors[c][0], colors[c][1], colors[c][2], 255
	}
	return img
}

// originalVertexColors is the linear colour p draws at each vertex: its material's base colour times its vertex colours (Part.VertexColors, else Mesh.Colors) and its base colour texture sampled at the vertex's UV.
func originalVertexColors(p *scenemodel.Part) []math3d.Vec4 {
	m := &p.Mesh
	n := len(m.Positions)
	base := p.Material.BaseColor
	var tex *bakeTex
	if p.Material.BaseColorTexture != nil && len(m.UVs) == n && !p.Material.Triplanar {
		tex, _ = newBakeTex(p.Material.BaseColorTexture)
	}
	t := p.Material.UVTransform.Normalized()
	out := make([]math3d.Vec4, n)
	for v := range n {
		c := [4]float64{float64(base.X), float64(base.Y), float64(base.Z), float64(base.W)}
		switch {
		case len(p.VertexColors) == n:
			vc := p.VertexColors[v]
			c = [4]float64{c[0] * float64(vc.X), c[1] * float64(vc.Y), c[2] * float64(vc.Z), c[3] * float64(vc.W)}
		case len(m.Colors) == n:
			mc := uint32(m.Colors[v])
			c[0] *= float64(srgbByteToLinear(uint8(mc >> 24)))
			c[1] *= float64(srgbByteToLinear(uint8(mc >> 16)))
			c[2] *= float64(srgbByteToLinear(uint8(mc >> 8)))
		}
		if tex != nil {
			uv := m.UVs[v]
			s := tex.sampleBilinear(float64(uv.X*t.Scale[0]+t.Offset[0]), float64(uv.Y*t.Scale[1]+t.Offset[1]), true)
			for k := range 4 {
				c[k] *= s[k]
			}
		}
		out[v] = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: float32(c[3])}
	}
	return out
}
