package sceneprojectbake

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ProjectBake paints views onto the visible parts of b: every texel of a Size x Size atlas over the parts' UVs takes, from each view that sees its surface point (in front of the camera, not hidden by other surface, inside the subject), the view's colour there weighted by (normal · view)^Sharpness, faded towards the angle limit and the subject's outline, so views blend without seams. What no view sees is filled by diffusing the seen colours over the welded mesh, or with ProjectFillOriginal by the model's own colour there, which also gives a faint prior that weakly seen texels lean towards. Each view is first registered to the model's silhouette within the options' bounds. The parts then sample the atlas with a white base colour and lose their vertex colours; unwrapping replaces their UVs and drops the texture maps they sampled through the old ones, each a diagnostic. Every loop writes only its own outputs in a fixed order, so the atlas depends only on the inputs.
func ProjectBake(ctx context.Context, b *scenemodel.Built, views []sceneproject.ProjectView, opts sceneproject.ProjectOptions) (sceneproject.ProjectResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if b == nil {
		return sceneproject.ProjectResult{}, errors.New("project: no model")
	}
	if len(views) == 0 {
		return sceneproject.ProjectResult{}, errors.New("project: no views to paint from")
	}
	opts = opts.WithDefaults()
	if !scenecore5.IsValidBakeSize(opts.Size) {
		return sceneproject.ProjectResult{}, fmt.Errorf("project: size %d is not a valid bake size", opts.Size)
	}
	if opts.Delight > 0 && opts.Fill == sceneproject.ProjectFillDiffuse {
		return sceneproject.ProjectResult{}, errors.New("project: delighting reads the model's own colour, which the diffuse fill does not use; fill with the texture or the original colours")
	}
	if opts.FaceDensity != 1 && !opts.Parts {
		return sceneproject.ProjectResult{}, errors.New("project: a face density needs the model split into parts to find the face")
	}
	if !(opts.FaceDensity >= 0.25 && opts.FaceDensity <= 8) {
		return sceneproject.ProjectResult{}, fmt.Errorf("project: face density %g is outside 0.25..8", opts.FaceDensity)
	}
	if opts.FaceDensity != 1 && opts.UV == sceneproject.ProjectUVKeep {
		return sceneproject.ProjectResult{}, errors.New("project: a face density repacks the UVs, which keeping the model's UVs forbids; unwrap them instead")
	}
	if opts.FaceTexture && opts.FaceDensity != 1 {
		return sceneproject.ProjectResult{}, errors.New("project: a face texture gives the face a density of its own, so it cannot be combined with a face density")
	}
	if opts.FaceEyes && !opts.FaceTexture {
		return sceneproject.ProjectResult{}, errors.New("project: redrawn eyes are painted into the face texture, so they need one")
	}
	for i, v := range views {
		if v.Image == nil {
			return sceneproject.ProjectResult{}, fmt.Errorf("project: view %d (%s) has no image", i, v.View)
		}
		r := v.Image.Bounds()
		if len(v.Mask) != r.Dx()*r.Dy() {
			return sceneproject.ProjectResult{}, fmt.Errorf("project: view %s has a %d-pixel mask for a %dx%d image", v.View, len(v.Mask), r.Dx(), r.Dy())
		}
	}
	res := sceneproject.ProjectResult{Size: opts.Size}
	// The atlas is painted over Mesh.UVs, so the coordinates the base colour is read at go there first.
	res.Diagnostics = append(res.Diagnostics, sceneuvsets.Diagnostics("", sceneuvsets.ToFirst(b, nil))...)

	// UVs: keep the model's or unwrap and pack every part into one atlas.
	parts := sceneproject.CollectProjectParts(b)
	if len(parts) == 0 {
		return sceneproject.ProjectResult{}, errors.New("project: the model has no visible triangles")
	}
	texCache := map[*scenemodel.Texture]*scenecore4.BakeTex{}
	var seg *sceneproject.ProjectSegmentation
	if opts.Parts {
		srcs, err := sceneproject.CaptureProjectBase(ctx, parts, texCache)
		if err != nil {
			return sceneproject.ProjectResult{}, err
		}
		if seg, err = sceneproject.SegmentProjectParts(ctx, b, parts, sceneproject.ProjectBaseList(parts, srcs)); err != nil {
			return sceneproject.ProjectResult{}, err
		}
		if err := sceneproject.SplitProjectParts(b, parts, seg.Labels); err != nil {
			return sceneproject.ProjectResult{}, err
		}
		parts = sceneproject.CollectProjectParts(b)
		res.Parts = &seg.Report
	}
	// partLabel is each part's label once the model is split; group is a texel's part group.
	partLabel := make([]uint8, len(parts))
	if seg != nil {
		for i, pp := range parts {
			if l := slices.Index(sceneproject.ProjectPartNames[:], pp.P.Material.Name); l >= 0 {
				partLabel[i] = uint8(l)
			}
		}
	}
	partGroupOf := func(mesh int) int {
		if seg == nil {
			return sceneproject.GroupAll
		}
		return sceneproject.PartGroup(partLabel[mesh])
	}
	// The model's own base colour, which its fills and the atlas's alpha read through the UVs it was drawn with.
	var baseSrc map[*scenemodel.Part]*sceneproject.ProjectBaseSource
	if opts.Fill != sceneproject.ProjectFillDiffuse || slices.ContainsFunc(parts, func(pp sceneproject.ProjectPart) bool { return pp.P.Material.AlphaMode != render3d.AlphaOpaque }) {
		var err error
		if baseSrc, err = sceneproject.CaptureProjectBase(ctx, parts, texCache); err != nil {
			return sceneproject.ProjectResult{}, err
		}
	}
	if opts.Fill == sceneproject.ProjectFillOriginal || opts.Fill == sceneproject.ProjectFillTexture {
		// The model's own colours also ride on the vertex colours, which an unwrap carries onto its new vertices, for a part whose triangles the unwrap changed.
		for i := range parts {
			parts[i].P.VertexColors = sceneproject.OriginalVertexColors(parts[i].P)
		}
	}
	mode := opts.UV
	var maps *sceneproject.ProjectMaps
	if mode == sceneproject.ProjectUVAuto {
		mode = sceneproject.ProjectUVKeep
		if why := sceneproject.ProjectUVsUnusable(parts); why != "" || (opts.FaceDensity != 1 && seg != nil) {
			mode = sceneproject.ProjectUVUnwrap
		}
	} else if mode == sceneproject.ProjectUVKeep {
		if why := sceneproject.ProjectUVsUnusable(parts); why != "" {
			return sceneproject.ProjectResult{}, fmt.Errorf("project: cannot paint over the model's UVs: %s; unwrap them instead", why)
		}
	}
	if mode == sceneproject.ProjectUVUnwrap {
		var ds []diag.Diagnostic
		maps, ds = sceneproject.CaptureProjectMaps(parts)
		res.Diagnostics = append(res.Diagnostics, ds...)
		sceneproject.StripTextureMaps(parts)
		if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: opts.Size, UnwrapAtlasMax: max(opts.Size, 8192)}); err != nil {
			return sceneproject.ProjectResult{}, fmt.Errorf("project: unwrap: %w", err)
		}
		parts = sceneproject.CollectProjectParts(b)
		meshes := make([]*render3d.Mesh, len(parts))
		pos := make([][][3]float64, len(parts))
		density := make([]float64, len(parts))
		for i := range parts {
			meshes[i] = &parts[i].P.Mesh
			pos[i] = parts[i].Pos
			density[i] = 1
			if seg != nil && (partLabel[i] == sceneproject.PartFace || partLabel[i] == sceneproject.PartEyes) {
				density[i] = opts.FaceDensity
			}
		}
		rep, err := sceneuvpack.RepackUVCharts(meshes, pos, opts.Size, density)
		if err != nil {
			return sceneproject.ProjectResult{}, fmt.Errorf("project: %w", err)
		}
		res.UV, res.UVCharts = "unwrapped", rep.Charts
		for i := range parts {
			sceneuvsets.Clear(&parts[i].P.Material)
			parts[i].P.Material.Triplanar = false
		}
	} else {
		res.UV = "kept"
	}

	// The atlas texels' triangles, over the UVs the material samples.
	uvMeshes := make([]render3d.Mesh, len(parts))
	for i, pp := range parts {
		m := render3d.Mesh{Positions: pp.P.Mesh.Positions, Indices: pp.P.Mesh.Indices, UVs: pp.P.Mesh.UVs}
		if t := pp.P.Material.UVTransform.Normalized(); t != render3d.IdentityUVTransform() {
			m.UVs = make([]math3d.Vec2, len(pp.P.Mesh.UVs))
			for k, uv := range pp.P.Mesh.UVs {
				m.UVs[k] = math3d.Vec2{X: uv.X*t.Scale[0] + t.Offset[0], Y: uv.Y*t.Scale[1] + t.Offset[1]}
			}
		}
		uvMeshes[i] = m
		res.Triangles += sceneproject.ProjectTriCount(&pp.P.Mesh)
	}
	size := opts.Size
	owner, tris := scenesculpt.RasterizeAtlas(size, uvMeshes)
	mds, err := sceneproject.TransferProjectMaps(ctx, maps, parts, uvMeshes, owner, tris, size, opts.Name)
	if err != nil {
		return sceneproject.ProjectResult{}, fmt.Errorf("project: carry texture maps: %w", err)
	}
	res.Diagnostics = append(res.Diagnostics, mds...)

	// Occlusion and silhouettes come from the parts' world triangles.
	bvh, bounds := sceneproject.ProjectBVH(parts)
	diagLen := max(bvh.Diag, 1e-4)
	cams := make([]*sceneproject.ProjectCam, len(views))
	for i, v := range views {
		c, rep, err := sceneproject.PrepareProjectView(ctx, v, parts, partLabel, seg != nil, bounds, opts)
		if err != nil {
			return sceneproject.ProjectResult{}, err
		}
		cams[i] = c
		res.Views = append(res.Views, rep)
	}
	pr := &sceneproject.Projector{Cams: cams, Bvh: bvh, Eps: 1e-4 * diagLen, Far: 4 * diagLen,
		CosMax: math.Cos(opts.MaxAngle * math.Pi / 180), CosFade: math.Cos(max(opts.MaxAngle-12, 0) * math.Pi / 180), K: opts.Sharpness}

	// Texels: each view's weighted colour at the texel's surface point.
	n := size * size
	lin := make([]float32, 3*n)
	wsum := make([]float32, n)
	best := make([]int8, n)
	// The texels' surface points and normals, kept for mending and delighting the model's own colour.
	keepGeo := opts.Fill != sceneproject.ProjectFillDiffuse && (opts.Delight > 0 || seg != nil)
	var tpos, tnrm []float32
	if keepGeo {
		tpos, tnrm = make([]float32, 3*n), make([]float32, 3*n)
	}
	if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		for x := range size {
			o := y*size + x
			best[o] = -1
			bw, t, ok := scenesculpt.AtlasTexelBary(size, uvMeshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			pp := &parts[t.Mesh]
			var p, nn [3]float64
			for k := range 3 {
				p = scenecore1.Add3(p, scenesculpt.Scale3(pp.Pos[t.Idx[k]], bw[k]))
				nn = scenecore1.Add3(nn, scenesculpt.Scale3(pp.Nrm[t.Idx[k]], bw[k]))
			}
			gn := scenecore3.Cross3(scenecore3.Sub3(pp.Pos[t.Idx[1]], pp.Pos[t.Idx[0]]), scenecore3.Sub3(pp.Pos[t.Idx[2]], pp.Pos[t.Idx[0]]))
			if scenecore3.Dot3(gn, nn) < 0 {
				// A mirroring placement reverses the world winding; the shading normal, transformed by the inverse transpose, still faces out.
				gn = scenesculpt.Scale3(gn, -1)
			}
			c, w, v := pr.Sample(p, scenesculpt.Unit3(nn), scenesculpt.Unit3(gn), true, partGroupOf(t.Mesh))
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
			wsum[o], best[o] = float32(w), int8(v)
			if keepGeo {
				un := scenesculpt.Unit3(nn)
				for k := range 3 {
					tpos[3*o+k], tnrm[3*o+k] = float32(p[k]), float32(un[k])
				}
			}
		}
	}); err != nil {
		return sceneproject.ProjectResult{}, err
	}

	// Fill: per vertex, the seen colours diffused over the welded mesh or the model's own colours, interpolated into every texel; or per texel, the model's own texture.
	var fill [][][3]float64
	if opts.Fill == sceneproject.ProjectFillDiffuse {
		acc := make([]sceneproject.ProjectVertexAcc, len(parts))
		for i, pp := range parts {
			n := len(pp.Pos)
			acc[i] = sceneproject.ProjectVertexAcc{W: make([]float64, n), Cnt: make([]float64, n), C: make([][3]float64, n)}
		}
		for o := range n {
			bw, t, ok := scenesculpt.AtlasTexelBary(size, uvMeshes, tris, owner[o], o%size, o/size)
			if !ok {
				continue
			}
			a := &acc[t.Mesh]
			w := float64(wsum[o])
			c := [3]float64{float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])}
			for k, v := range t.Idx {
				a.Cnt[v] += bw[k]
				a.W[v] += bw[k] * w
				a.C[v] = scenecore1.Add3(a.C[v], scenesculpt.Scale3(c, bw[k]*w))
			}
		}
		if fill, err = sceneproject.InternalProjectFill(ctx, parts, acc, pr, diagLen); err != nil {
			return sceneproject.ProjectResult{}, err
		}
	} else {
		fill = make([][][3]float64, len(parts))
		for i, pp := range parts {
			fill[i] = make([][3]float64, len(pp.Pos))
			for v := range fill[i] {
				if v < len(pp.P.VertexColors) {
					c := pp.P.VertexColors[v]
					fill[i][v] = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
				}
			}
		}
	}
	fillLin := make([]float32, 3*n)
	for o := range n {
		bw, t, ok := scenesculpt.AtlasTexelBary(size, uvMeshes, tris, owner[o], o%size, o/size)
		if !ok {
			continue
		}
		var f [3]float64
		for k := range 3 {
			f = scenecore1.Add3(f, scenesculpt.Scale3(fill[t.Mesh][t.Idx[k]], bw[k]))
		}
		fillLin[3*o], fillLin[3*o+1], fillLin[3*o+2] = float32(f[0]), float32(f[1]), float32(f[2])
	}
	var alpha []float32
	if baseSrc != nil {
		srcs := make([]*sceneproject.ProjectBaseSource, len(parts))
		for i, pp := range parts {
			s := baseSrc[pp.P]
			if s != nil && s.Tris != sceneproject.ProjectTriCount(&pp.P.Mesh) {
				if opts.Fill != sceneproject.ProjectFillDiffuse {
					res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, Object: pp.D.Object,
						Message: "the unwrap changed the part's triangles, so its own texture cannot be read through its old UVs and it fills with its colour at each vertex",
						Fix:     "paint over the model's own UVs with -uv keep when they do not overlap"})
				}
				s = nil
			}
			srcs[i] = s
		}
		texLin, a, err := sceneproject.BakeProjectBase(ctx, size, uvMeshes, tris, owner, srcs)
		if err != nil {
			return sceneproject.ProjectResult{}, err
		}
		alpha = a
		for o := range n {
			if opts.Fill == sceneproject.ProjectFillDiffuse {
				// Only the atlas's alpha was wanted.
				break
			}
			own := owner[o]
			if own == scenesculpt.AtlasUncovered {
				continue
			}
			t := tris[sceneproject.AtlasOwnerTri(own)]
			if srcs[t.Mesh] != nil {
				copy(fillLin[3*o:3*o+3], texLin[3*o:3*o+3])
			}
		}
	}
	if opts.Fill != sceneproject.ProjectFillDiffuse {
		group := make([]int8, n)
		for o := range n {
			group[o] = -1
			if own := owner[o]; own != scenesculpt.AtlasUncovered {
				group[o] = int8(partGroupOf(tris[sceneproject.AtlasOwnerTri(own)].Mesh))
			}
		}
		if seg != nil && opts.Fill == sceneproject.ProjectFillTexture {
			// Only the generator's estimate is mended, not authored colours. Around the eyes a hair-coloured iris is no stray hair.
			keep := make([]bool, n)
			for o := range n {
				if group[o] < 0 {
					continue
				}
				l := partLabel[tris[sceneproject.AtlasOwnerTri(owner[o])].Mesh]
				u, v, w := seg.Face.Coords([3]float64{float64(tpos[3*o]), float64(tpos[3*o+1]), float64(tpos[3*o+2])})
				keep[o] = l == sceneproject.PartEyes || (l == sceneproject.PartFace && v > seg.Face.Nose && v < seg.Face.Brows+0.1 && math.Abs(u) < 0.8 && w > 0)
			}
			res.Repaired = sceneproject.RepairHairSkin(fillLin, group, keep, seg.Cls)
		}
		var regions []int32
		match := !opts.KeepFill && opts.Fill == sceneproject.ProjectFillTexture
		if opts.Delight > 0 || match {
			regions = sceneproject.DelightRegionsOf(fillLin, group)
		}
		if opts.Delight > 0 {
			ao, err := sceneproject.ProjectVertexAO(ctx, parts, sceneassembly.CPUAOTracer(bvh), sceneproject.DelightAOReach*diagLen, 1e-4*diagLen)
			if err != nil {
				return sceneproject.ProjectResult{}, err
			}
			tex := make([]sceneproject.DelightTexel, n)
			for o := range n {
				tex[o].Region = regions[o]
				if regions[o] < 0 {
					continue
				}
				bw, t, _ := scenesculpt.AtlasTexelBary(size, uvMeshes, tris, owner[o], o%size, o/size)
				a := 0.0
				for k := range 3 {
					a += bw[k] * float64(ao[t.Mesh][t.Idx[k]])
				}
				tex[o].N = [3]float32{tnrm[3*o], tnrm[3*o+1], tnrm[3*o+2]}
				tex[o].Ao = float32(a)
			}
			d := sceneproject.DelightBase(fillLin, tex, opts.Delight)
			res.Delight = &d
		}
		if opts.Flatten > 0 {
			mi := make([]sceneproject.MeshIndices, len(uvMeshes))
			for i := range uvMeshes {
				mi[i] = sceneproject.MeshIndices{Verts: len(uvMeshes[i].Positions), Tris: sceneproject.ProjectTriCount(&uvMeshes[i]), Idx: uvMeshes[i].Indices}
			}
			charts := sceneproject.AtlasCharts(mi, tris, owner)
			surf := make([]bool, n)
			for o := range n {
				surf[o] = charts[o] >= 0
			}
			sceneproject.FlattenImage(fillLin, surf, charts, size, size, opts.Flatten)
		}
		if match {
			res.Matched = sceneproject.MatchFill(fillLin, lin, wsum, regions, opts.FillWeight)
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
			texelPart[o] = sceneproject.PartCount
		}
		own := owner[o]
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		if seg != nil {
			texelPart[o] = partLabel[tris[sceneproject.AtlasOwnerTri(own)].Mesh]
		}
		surface++
		w := float64(wsum[o])
		pr := prior
		if seg != nil && (texelPart[o] == sceneproject.PartFace || texelPart[o] == sceneproject.PartEyes) {
			pr = min(pr, sceneproject.ProjectFaceFillWeight)
		}
		f := sceneproject.ProjectFillBlend(w, pr)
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
		res.Seen = scenecore3.Round4Topo(float64(seen) / float64(surface))
		res.Partial = scenecore3.Round4Topo(float64(partial) / float64(surface))
		res.Unseen = scenecore3.Round4Topo(float64(surface-seen-partial) / float64(surface))
		res.UVCoverage = scenecore3.Round4Topo(float64(surface) / float64(n))
		for i := range res.Views {
			res.Views[i].Texels = scenecore3.Round4Topo(float64(counts[i]) / float64(surface))
		}
	}
	img, _ := sceneproject.FinishProjectAtlas(size, lin, owner)
	if opts.Posterize > 0 {
		res.Palette = sceneproject.PosterizeAtlas(img, opts.Posterize, class)
	}
	if alpha != nil {
		sceneproject.ApplyProjectAlpha(img, size, alpha, owner)
	}
	res.BaseColor = img
	res.Coverage = sceneproject.ProjectCoverageImage(size, class)
	if seg != nil {
		res.PartsMap = sceneproject.PartsAtlasImage(size, texelPart)
	}

	tex := &scenemodel.Texture{Name: opts.Name + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	for i := range parts {
		p := parts[i].P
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
				if n := pp.P.Material.Name; n == sceneproject.ProjectPartNames[sceneproject.PartFace] || n == sceneproject.ProjectPartNames[sceneproject.PartEyes] {
					faceMats[pp.P.MaterialID] = true
				}
			}
		} else {
			fm, ds, err := sceneproject.ProjectFaceRegion(b, parts)
			if err != nil {
				return sceneproject.ProjectResult{}, err
			}
			res.Diagnostics = append(res.Diagnostics, ds...)
			if fm != nil {
				faceMats = fm
				parts = sceneproject.CollectProjectParts(b)
			}
		}
		if faceMats != nil {
			// Without parts every texel takes the fill weight and any pixel of a view, as the atlas's do.
			faceFill := opts.FillWeight
			if seg != nil {
				faceFill = min(prior, sceneproject.ProjectFaceFillWeight)
			}
			group := func(mesh int) int {
				if seg == nil {
					return sceneproject.GroupAll
				}
				return sceneproject.PartGroup(partLabel[mesh])
			}
			var eyes *sceneproject.ProjectEyes
			if opts.FaceEyes {
				var ds []diag.Diagnostic
				eyes, ds = sceneproject.NewProjectEyes(views, cams)
				res.Diagnostics = append(res.Diagnostics, ds...)
			}
			fr, err := sceneproject.BakeProjectFace(ctx, parts, faceMats, tex, pr, group, faceFill, opts, res.Palette, eyes)
			if err != nil {
				return sceneproject.ProjectResult{}, err
			}
			res.Diagnostics = append(res.Diagnostics, fr.Ds...)
			res.FaceSize, res.FaceTexelsPerPixel, res.FaceColor = fr.Size, fr.TexelsPerPixel, fr.Img
		}
	}
	if res.Unseen > 0.25 && opts.Fill != sceneproject.ProjectFillTexture {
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
