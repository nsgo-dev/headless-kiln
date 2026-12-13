package scene

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// A face texture is painted at projectFaceTexelsPerPixel texels for every pixel of the finest view across, so it holds every pixel the concept draws of the eyes, lashes, brows and mouth with room for the bicubic read between them, and a close-up enlarges only the concept, never the atlas too. It is the smallest power of two from projectFaceMinSize that reaches that density, and no larger than the atlas. With redrawn eyes it is painted at projectFaceEyesTexelsPerPixel, so a close-up shows the eyes' drawn edges at the texture's own density rather than enlarged.
const (
	projectFaceTexelsPerPixel     = 2
	projectFaceEyesTexelsPerPixel = 4
	projectFaceMinSize            = 256
)

// The face region a face texture holds on a model not split into parts is two boxes about the eyes and mouth found painted in the atlas, in their sizes. The eyes' runs out past each eye's corner by projectFaceSide of its half width, up over its top by projectFaceBrows of its height to take the brows, and down under its bottom by projectFaceSide of its height to take the lower lashes. The mouth's runs out past its corners by projectFaceSide of its half width, up over it by projectFaceSide of its half width and down under it by projectFaceChin of its half width. Both take only triangles turned towards the front by at least projectFaceFacing, the cosine of their normal with +Z, or within an eye's own box by projectFaceEyeFacing, no further back than projectFaceDepth of the head's height behind the face between the eyes. A triangle belongs when all three corners lie within one box, so the region's edge runs along triangle edges. The cheeks and the jaw's sides stay in the atlas: a generator often joins locks of hair to them, and painting them apart moves the line kiln mesh -toon draws between hair and face, so a lock swinging on its chain tears from the cheek.
const (
	projectFaceSide   = 0.4
	projectFaceBrows  = 1.2
	projectFaceChin   = 1.5
	projectFaceFacing = 0.2
	// A generated eye socket folds, and its slivers turned almost edge on still show from the front as lines across the iris and lash line, so within an eye they take the face texture, and with -face-eyes its redrawn eye, rather than the atlas's coarser colours.
	projectFaceEyeFacing = 0.01
	projectFaceDepth     = 0.15
)

// projectFaceRegion gives the face region of parts, a painted character standing along +Y and facing +Z and not split into parts, materials of their own, so a face texture can sample them apart from the atlas: a part with triangles on both sides splits in two, its face triangles taking a copy of its material, and a part wholly within takes a new material ID, as its material will sample other textures from then on. It returns the face parts' material IDs, or nil with a diagnostic when no painted face is found. It refuses skinned and morphed parts, whose skins and morph targets the face texture's unwrap would have to follow.
func projectFaceRegion(b *scenemodel.Built, parts []projectPart) (map[uint32]bool, []diag.Diagnostic, error) {
	pf, err := findPaintedFace(b)
	if err != nil {
		return nil, []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake,
			Message: fmt.Sprintf("found no painted eyes and mouth to give a texture of their own (%v), so the face stays in the atlas", err),
			Fix:     "paint from a front view that shows the face, with the character standing upright and facing +Z"}}, nil
	}
	type box struct{ x0, x1, y0, y1 float64 }
	eyes := box{math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)}
	for _, e := range pf.eyes {
		eyes.x0, eyes.x1 = min(eyes.x0, e.cx-(1+projectFaceSide)*e.hw), max(eyes.x1, e.cx+(1+projectFaceSide)*e.hw)
		eyes.y0, eyes.y1 = min(eyes.y0, e.cy-e.hh-projectFaceSide*2*e.hh), max(eyes.y1, e.cy+e.hh+projectFaceBrows*2*e.hh)
	}
	var eyeBoxes [2]box
	for k, e := range pf.eyes {
		eyeBoxes[k] = box{e.cx - e.hw, e.cx + e.hw, e.cy - e.hh, e.cy + e.hh}
	}
	m := pf.mouth
	mouth := box{m.cx - (1+projectFaceSide)*m.hw, m.cx + (1+projectFaceSide)*m.hw, m.cy - projectFaceChin*m.hw, m.cy + projectFaceSide*m.hw}
	back := pf.restDepth - projectFaceDepth*pf.hgt
	// Each row's span of the face's own pixels, its skin and the features painted on it, seen from the front.
	r := pf.r
	lo, hi := make([]int, r.h), make([]int, r.h)
	for j := range r.h {
		lo[j], hi[j] = r.w, -1
		if j >= r.head {
			continue
		}
		for i := range r.w {
			if pf.surface[j*r.w+i] {
				lo[j], hi[j] = min(lo[j], i), max(hi[j], i)
			}
		}
	}
	within := func(bx box, ps ...[3]float64) bool {
		for _, p := range ps {
			if p[0] < bx.x0 || p[0] > bx.x1 || p[1] < bx.y0 || p[1] > bx.y1 || p[2] < back {
				return false
			}
			at, ok := r.at(p[0], p[1])
			if !ok {
				return false
			}
			if i, j := at%r.w, at/r.w; i < lo[j] || i > hi[j] {
				return false
			}
		}
		return true
	}
	sel := map[*scenemodel.Part][]int{}
	for _, pp := range parts {
		m := &pp.p.Mesh
		nt := projectTriCount(m)
		tri := make([]int, nt)
		hit := false
		for t := range nt {
			c := cornerIdx(m.Indices, t)
			a, bb, cc := pp.pos[c[0]], pp.pos[c[1]], pp.pos[c[2]]
			if !within(eyes, a, bb, cc) && !within(mouth, a, bb, cc) {
				continue
			}
			gn := cross3(sub3(bb, a), sub3(cc, a))
			if dot3(gn, add3(add3(pp.nrm[c[0]], pp.nrm[c[1]]), pp.nrm[c[2]])) < 0 {
				gn = scale3(gn, -1)
			}
			facing := projectFaceFacing
			if within(eyeBoxes[0], a, bb, cc) || within(eyeBoxes[1], a, bb, cc) {
				facing = projectFaceEyeFacing
			}
			if unit3(gn)[2] >= facing {
				tri[t], hit = 1, true
			}
		}
		if !hit {
			continue
		}
		if pp.d.Skin != nil || pp.p.Skin != nil || len(pp.d.MorphTargetNames()) > 0 {
			return nil, nil, fmt.Errorf("project: a face texture cannot unwrap %s, which is skinned or has morph targets; paint a model before rigging it", pp.d.Object)
		}
		sel[pp.p] = tri
	}
	if len(sel) == 0 {
		return nil, []diag.Diagnostic{{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake,
			Message: "no surface faces the front about the painted eyes and mouth, so the face stays in the atlas"}}, nil
	}
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			nextMesh, nextMat = max(nextMesh, d.Parts[pi].MeshID+1), max(nextMat, d.Parts[pi].MaterialID+1)
		}
	}
	// One new material ID per material the face takes from, shared across drawables as the material is.
	newMat := map[uint32]uint32{}
	faceMats := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var out []scenemodel.Part
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tri, ok := sel[p]
			if !ok {
				out = append(out, *p)
				continue
			}
			id, ok := newMat[p.MaterialID]
			if !ok {
				id = nextMat
				nextMat++
				b.Materials++
				newMat[p.MaterialID] = id
			}
			faceMats[id] = true
			fp := *p
			fp.MaterialID = id
			fp.Material.Name = p.Material.Name + "-face"
			if !slices.Contains(tri, 0) {
				out = append(out, fp)
				continue
			}
			mesh := p.Mesh
			if len(mesh.Indices) == 0 {
				mesh.Indices = make([]uint32, len(mesh.Positions))
				for k := range mesh.Indices {
					mesh.Indices[k] = uint32(k)
				}
			}
			rest := *p
			rest.Mesh, rest.VertexColors = subMesh(mesh, p.VertexColors, tri, 0)
			fp.Mesh, fp.VertexColors = subMesh(mesh, p.VertexColors, tri, 1)
			if len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				rest.Mesh.LinearColors, fp.Mesh.LinearColors = rest.VertexColors, fp.VertexColors
			}
			rest.LODs, fp.LODs = nil, nil
			fp.MeshID = nextMesh
			nextMesh++
			b.Meshes++
			out = append(out, rest, fp)
		}
		d.Parts = out
	}
	return faceMats, nil, nil
}

// projectFaceResult is what bakeProjectFace painted.
type projectFaceResult struct {
	size int
	// texelsPerPixel is the density the face texture reached, in texels per pixel of the finest view.
	texelsPerPixel float64
	img            *image.NRGBA
	ds             []diag.Diagnostic
}

// bakeProjectFace moves the parts whose material IDs faceMats holds out of the atlas main into a texture of their own: unwrapped afresh and packed at projectFaceTexelsPerPixel texels per pixel of the finest view, every texel takes the views' colour at its surface point, read as drawn rather than flattened, over the colour main painted there, which hands over to the views as their weight passes the fill weight prior, just as the atlas's texels hand over from their fill. So the face is as sharp as the concept and, where no view sees it, as the atlas. The parts' other texture maps are carried over as an unwrap carries them, and the parts then sample the new textures.
func bakeProjectFace(ctx context.Context, parts []projectPart, faceMats map[uint32]bool, main *scenemodel.Texture, pr *projector, group func(int) int, prior float64, opts ProjectOptions, palette []string, eyes *projectEyes) (projectFaceResult, error) {
	var res projectFaceResult
	var idx []int
	for i, pp := range parts {
		if faceMats[pp.p.MaterialID] {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return res, nil
	}
	mpp := math.Inf(1)
	for _, c := range pr.cams {
		mpp = min(mpp, c.mpp/c.reg.s)
	}
	fparts := make([]projectPart, len(idx))
	for k, i := range idx {
		fparts[k] = parts[i]
	}
	maps, ds := captureProjectMaps(fparts)
	res.ds = ds

	// A fresh unwrap gives the face whole charts, as the atlas's UVs, a generator's above all, cut it into slivers; each new vertex keeps the UV it sampled main through.
	oldUV := make([][]math3d.Vec2, len(idx))
	pos := make([][][3]float64, len(idx))
	worldArea := 0.0
	for k, i := range idx {
		pp := &parts[i]
		src := render3d.Mesh{Positions: make([]math3d.Vec3, len(pp.pos)), Indices: pp.p.Mesh.Indices}
		for v, q := range pp.pos {
			src.Positions[v] = math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}
		}
		ures, _, err := unwrapForAtlas(src, math3d.Mat4Identity(), projectFaceMinSize, 8192, 0, true)
		if err != nil {
			return res, fmt.Errorf("project: face texture: unwrap %s: %w", pp.d.Object, err)
		}
		m, srcIdx, err := applyUnwrappedUV(pp.p.Mesh, ures, true)
		if err != nil {
			return res, fmt.Errorf("project: face texture: unwrap %s: %w", pp.d.Object, err)
		}
		if srcIdx == nil {
			srcIdx = make([]int, len(m.Positions))
			for v := range srcIdx {
				srcIdx[v] = v
			}
		}
		old := pp.p.Mesh.UVs
		if t := pp.p.Material.UVTransform.Normalized(); t != render3d.IdentityUVTransform() {
			old = make([]math3d.Vec2, len(pp.p.Mesh.UVs))
			for v, uv := range pp.p.Mesh.UVs {
				old[v] = math3d.Vec2{X: uv.X*t.Scale[0] + t.Offset[0], Y: uv.Y*t.Scale[1] + t.Offset[1]}
			}
		}
		oldUV[k] = make([]math3d.Vec2, len(srcIdx))
		npos, nnrm := make([][3]float64, len(srcIdx)), make([][3]float64, len(srcIdx))
		for v, sv := range srcIdx {
			oldUV[k][v], npos[v], nnrm[v] = old[sv], pp.pos[sv], pp.nrm[sv]
		}
		pp.p.VertexColors = expandVec4(pp.p.VertexColors, srcIdx, len(pp.pos))
		m.UV2s = nil
		pp.p.Mesh = m
		pp.pos, pp.nrm = npos, nnrm
		pos[k] = npos
		for t := range projectTriCount(&m) {
			c := cornerIdx(m.Indices, t)
			worldArea += norm3(cross3(sub3(npos[c[1]], npos[c[0]]), sub3(npos[c[2]], npos[c[0]]))) / 2
		}
		fparts[k] = *pp
	}
	if !(worldArea > 0) {
		return res, nil
	}

	// The smallest size whose packing reaches the target density.
	target := float64(projectFaceTexelsPerPixel)
	if eyes != nil {
		target = projectFaceEyesTexelsPerPixel
	}
	fuv := make([]render3d.Mesh, len(idx))
	for size := min(projectFaceMinSize, opts.Size); ; size *= 2 {
		ptrs := make([]*render3d.Mesh, len(idx))
		for k, i := range idx {
			m := &parts[i].p.Mesh
			fuv[k] = render3d.Mesh{Positions: m.Positions, Indices: m.Indices, UVs: slices.Clone(m.UVs)}
			ptrs[k] = &fuv[k]
		}
		if _, err := repackUVCharts(ptrs, pos, size, nil); err != nil {
			return res, fmt.Errorf("project: face texture: %w", err)
		}
		uvArea := 0.0
		for k := range fuv {
			for t := range projectTriCount(&fuv[k]) {
				_, _, a := atlasTriUV(float64(size), &fuv[k], atlasTri{mesh: k, idx: cornerIdx(fuv[k].Indices, t)})
				uvArea += math.Abs(a)
			}
		}
		res.size = size
		res.texelsPerPixel = round4Topo(math.Sqrt(uvArea/2/worldArea) * mpp)
		if res.texelsPerPixel >= target || size >= opts.Size {
			break
		}
	}
	size := res.size

	// The views as drawn: Flatten evens out shading over a view's large regions, but over the face it would smear the line art and highlights this texture keeps.
	fpr := *pr
	fpr.cams = make([]*projectCam, len(pr.cams))
	for k, c := range pr.cams {
		cc := *c
		if c.unflat != nil {
			cc.lin = c.unflat
		}
		fpr.cams[k] = &cc
	}
	src, err := newBakeTex(main)
	if err != nil {
		return res, fmt.Errorf("project: face texture: %w", err)
	}
	owner, tris := rasterizeAtlas(size, fuv)
	n := size * size
	lin := make([]float32, 3*n)
	atlas := make([]float32, 3*n)
	alpha := make([]float32, 3*n)
	// The redrawn eyes' linear colour and coverage over each texel.
	var art []float32
	if eyes != nil {
		art = make([]float32, 4*n)
	}
	if err := parallelCtx(ctx, size, func(y int) {
		for x := range size {
			o := y*size + x
			bw, t, ok := atlasTexelBary(size, fuv, tris, owner[o], x, y)
			if !ok {
				continue
			}
			i := idx[t.mesh]
			pp := &parts[i]
			var p, nn [3]float64
			var u, v float64
			for k := range 3 {
				p = add3(p, scale3(pp.pos[t.idx[k]], bw[k]))
				nn = add3(nn, scale3(pp.nrm[t.idx[k]], bw[k]))
				uv := oldUV[t.mesh][t.idx[k]]
				u += bw[k] * float64(uv.X)
				v += bw[k] * float64(uv.Y)
			}
			gn := cross3(sub3(pp.pos[t.idx[1]], pp.pos[t.idx[0]]), sub3(pp.pos[t.idx[2]], pp.pos[t.idx[0]]))
			if dot3(gn, nn) < 0 {
				gn = scale3(gn, -1)
			}
			c, w, _ := fpr.sample(p, unit3(nn), unit3(gn), true, group(i))
			was := src.sampleBilinear(u, v, true)
			f := projectFillBlend(w, prior)
			if w+f <= 0 {
				w, f = 0, 1
			}
			for ch := range 3 {
				lin[3*o+ch] = float32((c[ch]*w + was[ch]*f) / (w + f))
				atlas[3*o+ch] = float32(was[ch])
			}
			alpha[3*o] = float32(was[3])
			if eyes != nil {
				// The eyes take the front view's share of the views' weight, not of the fill's too: the generator's eye sits elsewhere, so wherever the front view sees the eye, even too steeply to weigh, the redrawn eye replaces what the generator painted there.
				if c, a, wf := eyes.sample(pr, p, unit3(nn), unit3(gn), group(i), mpp/res.texelsPerPixel); a > 0 {
					share := 1.0
					if w > 0 {
						share = min(wf/w, 1)
					}
					art[4*o], art[4*o+1], art[4*o+2], art[4*o+3] = float32(c[0]), float32(c[1]), float32(c[2]), float32(a*share)
				}
			}
		}
	}); err != nil {
		return res, err
	}
	finish := func() *image.NRGBA {
		img, _ := finishProjectAtlas(size, lin, owner)
		if len(palette) > 0 {
			posterizeToPalette(img, palette)
		}
		return img
	}
	img := finish()
	keep := projectFaceSkinFlips(img, toNRGBA(main.Image), fuv, oldUV, tris)
	if keep != nil {
		for o, own := range owner {
			if own != atlasUncovered && keep[atlasOwnerTri(own)] {
				copy(lin[3*o:3*o+3], atlas[3*o:3*o+3])
			}
		}
		img = finish()
	}
	// The eyes go over the views' colours, except on the triangles the skin check hands back to the atlas, and then on those whose skin reading the eyes would turn, which keep the views' colours: the sharper lash line can darken a triangle's samples where the views' blur did not.
	if art != nil {
		before := slices.Clone(lin)
		paint := func(skip []bool) {
			for o, own := range owner {
				a := art[4*o+3]
				if a <= 0 || own == atlasUncovered || keep != nil && keep[atlasOwnerTri(own)] || skip != nil && skip[atlasOwnerTri(own)] {
					continue
				}
				for ch := range 3 {
					lin[3*o+ch] = before[3*o+ch] + a*(art[4*o+ch]-before[3*o+ch])
				}
			}
		}
		paint(nil)
		img = finish()
		if turned := projectFaceSkinFlips(img, toNRGBA(main.Image), fuv, oldUV, tris); turned != nil {
			for k := range turned {
				if keep != nil && keep[k] {
					turned[k] = false
				}
			}
			copy(lin, before)
			paint(turned)
			img = finish()
		}
	}
	applyProjectAlpha(img, size, alpha, owner)
	res.img = img

	tex := &scenemodel.Texture{Name: opts.Name + "_face_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	for k, i := range idx {
		p := parts[i].p
		p.Mesh.UVs = fuv[k].UVs
		p.Material.UVTransform = render3d.UVTransform{}
		p.Material.Triplanar = false
		p.Material.BaseColorTexture = tex
		if len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0 {
			if err := gltfTangents(&p.Mesh); err != nil {
				return res, fmt.Errorf("project: face texture: tangents: %w", err)
			}
		}
	}
	mds, err := transferProjectMaps(ctx, maps, fparts, fuv, owner, tris, size, opts.Name+"_face")
	res.ds = append(res.ds, mds...)
	if err != nil {
		return res, fmt.Errorf("project: face texture: carry texture maps: %w", err)
	}
	return res, nil
}

// projectFaceSkinFlips marks the triangles of tris, the face texture's, that kiln mesh -toon would read as skin in one of img, the face texture over the face's UVs uvs, and atlas, the atlas over their former UVs old, and not in the other, or returns nil when there are none. Its parts are cut by colour, a triangle at a time, and the views' sharper colours turn some triangles of a lock of hair lying on the cheek, or of the cheek beside it, from one side of the line it draws between hair and face to the other; the lock then swings on its chain and leaves them behind on the head, tearing from the cheek. Those triangles keep the atlas's colours, so the line stays where the atlas puts it.
func projectFaceSkinFlips(img, atlas *image.NRGBA, uvs []render3d.Mesh, old [][]math3d.Vec2, tris []atlasTri) []bool {
	if atlas == nil {
		return nil
	}
	var keep []bool
	white := [3]float32{1, 1, 1}
	for k, t := range tris {
		v := [3]uint32{uint32(t.idx[0]), uint32(t.idx[1]), uint32(t.idx[2])}
		face := toonSrc{tex: img, factor: white}
		was := toonSrc{tex: atlas, factor: white}
		if roughSkin(face.triColor(uvs[t.mesh].UVs, v)) == roughSkin(was.triColor(old[t.mesh], v)) {
			continue
		}
		if keep == nil {
			keep = make([]bool, len(tris))
		}
		keep[k] = true
	}
	return keep
}

// posterizeToPalette moves every pixel of img to its nearest colour of palette, '#rrggbb' as posterizeAtlas returns it, so a texture painted beside a posterized atlas keeps its colours.
func posterizeToPalette(img *image.NRGBA, palette []string) {
	centres := make([][3]float64, 0, len(palette))
	rgb := make([][3]uint8, 0, len(palette))
	for _, h := range palette {
		var c [3]uint8
		if _, err := fmt.Sscanf(h, "#%02x%02x%02x", &c[0], &c[1], &c[2]); err != nil {
			continue
		}
		rgb = append(rgb, c)
		centres = append(centres, linearToOklab([3]float64{float64(srgbByteToLinear(c[0])), float64(srgbByteToLinear(c[1])), float64(srgbByteToLinear(c[2]))}))
	}
	if len(centres) == 0 {
		return
	}
	n := img.Bounds().Dx() * img.Bounds().Dy()
	parallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			p := img.Pix[4*o : 4*o+3 : 4*o+3]
			c := rgb[nearestLab(centres, linearToOklab([3]float64{float64(srgbByteToLinear(p[0])), float64(srgbByteToLinear(p[1])), float64(srgbByteToLinear(p[2]))}))]
			p[0], p[1], p[2] = c[0], c[1], c[2]
		}
	})
}
