package sceneface

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ToonCharacter splits the visible meshes of b, an upright character from an image-to-3D generator with one material over a texture atlas, into face, skin, hair and cloth parts by the colours of their texture and the head it finds, or, given a model of several materials, keeps each material whole as the part its name or most of its surface says (ClassifyToonMaterials), gives each a material of its own carrying its ToonLook, keeps the hair opaque, turns the face normals toward a head ellipsoid (opts.Face), gives the hair a strand highlight for its angel ring (opts.Ring) and paints crease ink into the clothes (opts.Lines). It returns the looks by the MaterialID of the parts that draw them, for EncodeGLBToon. Parts with morph targets or levels of detail are refused, as their targets and levels cannot follow the split.
func ToonCharacter(b *scenemodel.Built, opts scenefbx.ToonOptions) (scenefbx.ToonReport, map[uint32]scenefbx.ToonLook, error) {
	var rep scenefbx.ToonReport
	if b == nil {
		return rep, nil, fmt.Errorf("toon: nil scene")
	}
	opts.Face, opts.Ring, opts.Lines, opts.Flat = scenefbx.Clamp32(opts.Face, 0, 1), scenefbx.Clamp32(opts.Ring, 0, 1), scenefbx.Clamp32(opts.Lines, 0, 1), scenefbx.Clamp32(opts.Flat, 0, 1)
	var flatShare [scenefbx.ToonPartCount]float32
	for k := range scenefbx.ToonPartCount {
		flatShare[k] = opts.Flat
	}
	for _, n := range opts.FlatKeep {
		k := slices.Index(scenefbx.ToonPartNames[:], n)
		if k < 0 {
			return rep, nil, fmt.Errorf("toon: unknown part %q to keep painted; the parts are %s", n, strings.Join(scenefbx.ToonPartNames[:], ", "))
		}
		flatShare[k] = 0
	}

	// The parts are told apart by, and painted on, the texels their base colour reads at Mesh.UVs.
	rep.Left = sceneuvsets.ToFirst(b, nil)
	srcIdx := map[*scenemodel.Part]int{}
	var srcs []scenefbx.ToonSrc
	texCache := map[*scenemodel.Texture]*image.NRGBA{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			if len(d.MorphTargetNames()) > 0 {
				return rep, nil, &scenemesh.MeshModifierError{Object: d.Object, Part: pi, Modifier: "-toon", Msg: "the part has morph targets, which cannot follow it into the parts it splits into; run -toon before adding them"}
			}
			if len(p.LODs) > 0 {
				return rep, nil, &scenemesh.MeshModifierError{Object: d.Object, Part: pi, Modifier: "-toon", Msg: "the part has levels of detail, which cannot follow it into the parts it splits into; run -toon on the finest level and -lods with it"}
			}
			if len(p.Mesh.Indices) == 0 {
				p.Mesh.Indices = make([]uint32, len(p.Mesh.Positions))
				for i := range p.Mesh.Indices {
					p.Mesh.Indices[i] = uint32(i)
				}
			}
			if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
				p.Mesh.Normals = scenefbx.ToonVertexNormals(p.Mesh.Positions, p.Mesh.Indices)
			}
			s := scenefbx.ToonSrc{D: d, Pi: pi, Factor: scenefbx.LinearToSRGB3(p.Material.BaseColor)}
			if t := p.Material.BaseColorTexture; t != nil && t.Image != nil {
				img, ok := texCache[t]
				if !ok {
					img = scenefbx.ToNRGBA(t.Image)
					texCache[t] = img
				}
				s.Tex = img
			}
			n := len(p.Mesh.Positions)
			s.Wpos, s.Wnrm, s.Inv = make([]math3d.Vec3, n), make([]math3d.Vec3, n), make([]math3d.Mat4, n)
			srcIdx[p] = len(srcs)
			srcs = append(srcs, s)
		}
	}
	if len(srcs) == 0 {
		return rep, nil, fmt.Errorf("toon: the scene draws no mesh")
	}
	scenemesh.ForEachRestWorldVertex(b, func(d *scenemodel.Drawable, pi, v int, wp math3d.Vec3, m math3d.Mat4) {
		si, ok := srcIdx[&d.Parts[pi]]
		if !ok {
			return
		}
		s := &srcs[si]
		s.Wpos[v] = wp
		s.Wnrm[v] = scenefbx.Normalize3(m.TransformDir(d.Parts[pi].Mesh.Normals[v]))
		inv, ok := m.Inverse()
		if !ok {
			inv = math3d.Mat4Identity()
		}
		s.Inv[v] = inv
	})

	// Triangles, their colours and the welded vertices that join them across UV seams and parts.
	var tris []scenefbx.ToonTri
	for si := range srcs {
		s := &srcs[si]
		p := &s.D.Parts[s.Pi]
		s.Tri0 = len(tris)
		idx := p.Mesh.Indices
		for t := 0; t+2 < len(idx); t += 3 {
			v := [3]uint32{idx[t], idx[t+1], idx[t+2]}
			a, bb, c := s.Wpos[v[0]], s.Wpos[v[1]], s.Wpos[v[2]]
			cr := bb.Sub(a).Cross(c.Sub(a))
			tri := scenefbx.ToonTri{Src: si, V: v, Centroid: a.Add(bb).Add(c).Scale(1.0 / 3), Normal: scenefbx.Normalize3(cr), Area: cr.Len() / 2}
			tri.Color = s.TriColor(p.Mesh.UVs, v)
			tris = append(tris, tri)
		}
	}
	weld, nWeld := scenefbx.WeldToonVertices(srcs)
	triWeld := func(t int) [3]int32 {
		tr := &tris[t]
		w := weld[tr.Src]
		return [3]int32{w[tr.V[0]], w[tr.V[1]], w[tr.V[2]]}
	}

	box, ok := scenemesh.RestWorldBounds(b)
	if !ok || box.Max.Y <= box.Min.Y {
		return rep, nil, fmt.Errorf("toon: the model has no height")
	}
	head, skin := scenefbx.FindToonHead(tris, box)
	rep.Head = &scenefbx.ToonHead{
		Center: [3]float32{head.Center.X, head.Center.Y, head.Center.Z},
		Radii:  [3]float32{head.Radii.X, head.Radii.Y, head.Radii.Z},
		Facing: [3]float32{head.Facing.X, head.Facing.Y, head.Facing.Z},
		ChinY:  head.ChinY,
		NeckY:  head.NeckY,
	}
	scenefbx.ClassifyToonParts(tris, skin, head, box, nWeld, triWeld)
	// A model of several materials, as a rigged or modelled character comes, is already parted by them: each stays whole, drawing the one part its name or most of its surface says.
	// A material's name is the model file's, which the built parts do not carry.
	fileNames, _ := scenelod.ResolveGLTFMaterials(b)
	matIdx := map[uint32]int{}
	var matNames []string
	srcMat := make([]int, len(srcs))
	for si := range srcs {
		p := &srcs[si].D.Parts[srcs[si].Pi]
		k, ok := matIdx[p.MaterialID]
		if !ok {
			k = len(matNames)
			matIdx[p.MaterialID] = k
			name := p.Material.Name
			if name == "" {
				name = fileNames[p]
			}
			if name == "" {
				name = fmt.Sprintf("material %d", p.MaterialID)
			}
			matNames = append(matNames, name)
		}
		srcMat[si] = k
	}
	if len(matNames) > 1 {
		rep.Materials = scenefbx.ClassifyToonMaterials(tris, srcMat, matNames)
	}

	// Face normals, per source vertex a face triangle uses.
	faceNormals := make([][]math3d.Vec3, len(srcs))
	if opts.Face > 0 {
		for t := range tris {
			tr := &tris[t]
			if tr.Part != scenefbx.ToonFace {
				continue
			}
			s := &srcs[tr.Src]
			if faceNormals[tr.Src] == nil {
				faceNormals[tr.Src] = make([]math3d.Vec3, len(s.Wpos))
			}
			for _, v := range tr.V {
				if faceNormals[tr.Src][v] != (math3d.Vec3{}) {
					continue
				}
				wn := head.FaceNormal(s.Wpos[v], s.Wnrm[v], opts.Face)
				faceNormals[tr.Src][v] = scenefbx.Normalize3(s.Inv[v].TransformDir(wn))
				rep.FaceVertices++
			}
		}
	}

	// Flat cel colours, which the paint below then reads.
	var flatColors [scenefbx.ToonPartCount][]string
	flattened := map[*scenemodel.Texture]bool{}
	if slices.Max(flatShare[:]) > 0 && !opts.Debug {
		var flat map[*image.NRGBA]*image.NRGBA
		flat, flatColors = scenefbx.FlattenToonTextures(srcs, tris, flatShare)
		for si := range srcs {
			if f, ok := flat[srcs[si].Tex]; ok {
				srcs[si].Tex = f
			}
		}
		for t, img := range texCache {
			if f, ok := flat[img]; ok {
				texCache[t], flattened[t] = f, true
			}
		}
	}

	// Texture paint: crease ink into cloth texels and the mouth into face texels, read from the original images and written to copies, so texels two triangles share are painted once.
	painted := map[*image.NRGBA]*image.NRGBA{}
	copyOf := func(img *image.NRGBA) *image.NRGBA {
		if c, ok := painted[img]; ok {
			return c
		}
		c := image.NewNRGBA(img.Bounds())
		copy(c.Pix, img.Pix)
		painted[img] = c
		return c
	}
	var crease []float32
	if (opts.Lines > 0 || opts.Face > 0) && !opts.Debug {
		crease = scenefbx.CreaseField(srcs, tris, weld, nWeld, triWeld, box.Max.Y-box.Min.Y)
	}
	pf, pfErr := FindPaintedFace(b)
	// The mouth: turning the face's normals toward the ellipsoid takes away the shading that drew the groove of the lips, so the groove is inked into the face's base colour as the line an anime face draws, in proportion to opts.Face. Only below the painted eyes, when there are any: a generated eye socket folds into grooves as deep as the lips', and inked they draw dark wedges across the iris.
	if opts.Face > 0 && !opts.Debug {
		right := scenefbx.Normalize3(math3d.Vec3{Y: 1}.Cross(head.Facing))
		top := head.Center.Y
		if pfErr == nil {
			for _, e := range pf.Eyes {
				top = min(top, float32(e.Cy-e.Hh))
			}
		}
		for t := range tris {
			tr := &tris[t]
			s := &srcs[tr.Src]
			if tr.Part != scenefbx.ToonFace || s.Tex == nil {
				continue
			}
			c := tr.Centroid
			off := c.Sub(head.Center)
			if c.Y <= head.ChinY || c.Y >= top || off.Dot(head.Facing) <= 0 || float32(math.Abs(float64(off.Dot(right)))) > 0.45*head.Radii.X {
				continue
			}
			w := weld[tr.Src]
			cv := [3]float32{crease[w[tr.V[0]]], crease[w[tr.V[1]]], crease[w[tr.V[2]]]}
			if max(cv[0], cv[1], cv[2]) < scenefbx.MouthInkStart {
				continue
			}
			rep.MouthTexels += scenefbx.PaintToonTriangleBary(s, tr, copyOf(s.Tex), func(bary [3]float32, col [3]float32) ([3]float32, bool) {
				k := bary[0]*cv[0] + bary[1]*cv[1] + bary[2]*cv[2]
				ink := scenefbx.Smoothstep32(scenefbx.MouthInkStart, scenefbx.MouthInkFull, k) * opts.Face
				if ink <= 0 {
					return col, false
				}
				return [3]float32{col[0] * (1 - 0.45*ink), col[1] * (1 - 0.62*ink), col[2] * (1 - 0.58*ink)}, true
			})
		}
	}
	if opts.Lines > 0 && !opts.Debug {
		for t := range tris {
			tr := &tris[t]
			s := &srcs[tr.Src]
			if tr.Part != scenefbx.ToonCloth || s.Tex == nil {
				continue
			}
			w := weld[tr.Src]
			cv := [3]float32{crease[w[tr.V[0]]], crease[w[tr.V[1]]], crease[w[tr.V[2]]]}
			if max(cv[0], cv[1], cv[2]) < scenefbx.CreaseInkStart {
				continue
			}
			rep.LineTexels += scenefbx.PaintToonTriangleBary(s, tr, copyOf(s.Tex), func(bary [3]float32, c [3]float32) ([3]float32, bool) {
				k := bary[0]*cv[0] + bary[1]*cv[1] + bary[2]*cv[2]
				ink := scenefbx.Smoothstep32(scenefbx.CreaseInkStart, scenefbx.CreaseInkFull, k) * opts.Lines
				if ink <= 0 {
					return c, false
				}
				return [3]float32{c[0] * (1 - 0.6*ink), c[1] * (1 - 0.62*ink), c[2] * (1 - 0.55*ink)}, true
			})
		}
	}
	newTex := map[*scenemodel.Texture]*scenemodel.Texture{}
	for t, img := range texCache {
		c, ok := painted[img]
		if !ok && flattened[t] {
			c, ok = img, true
		}
		if ok {
			nt := *t
			nt.Image = c
			nt.Name = scenecore1.TextureName(t) + " (toon)"
			newTex[t] = &nt
		}
	}
	// Painted eyes and mouth, about which the face draws no outline; a model without them keeps the face's outline whole.
	var features []scenefbx.ToonFeature
	if pfErr == nil {
		for _, f := range append(pf.Eyes[:], pf.Mouth) {
			features = append(features, scenefbx.ToonFeature{Cx: float32(f.Cx), Cy: float32(f.Cy), Hw: float32(f.Hw), Hh: float32(f.Hh)})
		}
	}
	alpha := scenefbx.ToonOutlineAlpha(srcs, tris, head, features)

	// Looks, with outline colours from the parts' own colours.
	var looks [scenefbx.ToonPartCount]scenefbx.ToonLook
	for k := range scenefbx.ToonPartCount {
		looks[k] = scenefbx.ToonPresets[k]
		looks[k].Part = scenefbx.ToonPartNames[k]
		o := *looks[k].Outline
		o.Color = scenefbx.OutlineColor(scenefbx.MeanPartColor(tris, uint8(k)))
		looks[k].Outline = &o
	}
	if opts.Ring > 0 && !opts.Debug {
		looks[scenefbx.ToonHair].Toon = scenefbx.HairRing(looks[scenefbx.ToonHair].Toon, scenefbx.MeanPartColor(tris, scenefbx.ToonHair), opts.Ring)
	}

	// Split each source part into its toon parts.
	nSrcMats := map[uint32]int{}
	for si := range srcs {
		p := &srcs[si].D.Parts[srcs[si].Pi]
		if _, ok := nSrcMats[p.MaterialID]; !ok {
			nSrcMats[p.MaterialID] = len(nSrcMats)
		}
	}
	matName := func(si int, k uint8) string {
		if len(nSrcMats) == 1 {
			return scenefbx.ToonPartNames[k]
		}
		return fmt.Sprintf("%s-%d", scenefbx.ToonPartNames[k], nSrcMats[srcs[si].D.Parts[srcs[si].Pi].MaterialID])
	}
	outLooks := map[string]scenefbx.ToonLook{}
	counts := map[string]int{}
	type newParts struct {
		d     *scenemodel.Drawable
		parts []scenemodel.Part
	}
	byDrawable := map[*scenemodel.Drawable]*newParts{}
	var order []*newParts
	for si := range srcs {
		s := &srcs[si]
		np, ok := byDrawable[s.D]
		if !ok {
			np = &newParts{d: s.D}
			byDrawable[s.D] = np
			order = append(order, np)
		}
		p := &s.D.Parts[s.Pi]
		nTri := len(p.Mesh.Indices) / 3
		triPart := make([]int, nTri)
		for t := range nTri {
			triPart[t] = int(tris[s.Tri0+t].Part)
		}
		for k := range uint8(scenefbx.ToonPartCount) {
			var a []float32
			if looks[k].OutlineMask != nil {
				a = alpha[k][si]
			}
			sub, ok := scenefbx.ToonSubPart(p, triPart, int(k), faceNormals[si], k == scenefbx.ToonFace, a)
			if !ok {
				continue
			}
			m := &sub.Material
			if nt, ok := newTex[m.BaseColorTexture]; ok {
				m.BaseColorTexture = nt
			}
			name := matName(si, k)
			m.Name = name
			switch k {
			case scenefbx.ToonHair:
				// Hair draws opaque, writing depth, so strands sort and outline as solid geometry.
				m.AlphaMode, m.AlphaHash, m.DepthWrite, m.Blend = render3d.AlphaOpaque, false, scenemodel.DepthWriteAuto, scenemodel.MaterialBlendNormal
			case scenefbx.ToonFace:
				// A face drawn without its normal map keeps the smooth shading the turned normals give it.
				m.NormalTexture = nil
			}
			// A cel-shaded part draws neither metalness, roughness nor a normal map.
			m.MetallicRoughnessTexture, m.RoughnessTexture, m.NormalTexture, m.NormalScale = nil, nil, nil, 0
			sub.Mesh.Tangents = nil
			if opts.Debug {
				c := scenefbx.ToonDebugColors[k]
				m.BaseColorTexture = nil
				m.BaseColor = math3d.Vec4{X: scenefbx.SrgbToLinear32(c[0]), Y: scenefbx.SrgbToLinear32(c[1]), Z: scenefbx.SrgbToLinear32(c[2]), W: 1}
			}
			looks[k].Apply(m)
			outLooks[name] = looks[k]
			counts[name] += len(sub.Mesh.Indices) / 3
			np.parts = append(np.parts, sub)
		}
	}
	// The new parts replace the drawables' old ones, numbered after every mesh and material b already has.
	var nextMesh, nextMat uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			nextMesh, nextMat = max(nextMesh, p.MeshID+1), max(nextMat, p.MaterialID+1)
		}
	}
	matIDs := map[string]uint32{}
	for _, np := range order {
		for i := range np.parts {
			np.parts[i].MeshID = nextMesh
			nextMesh++
			id, ok := matIDs[np.parts[i].Material.Name]
			if !ok {
				id = nextMat
				nextMat++
				matIDs[np.parts[i].Material.Name] = id
			}
			np.parts[i].MaterialID = id
		}
		np.d.Parts = np.parts
	}
	meshes, mats := map[uint32]bool{}, map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			meshes[p.MeshID], mats[p.MaterialID] = true, true
		}
	}
	b.Meshes, b.Materials = len(meshes), len(mats)

	if opts.FaceShadow && !opts.Debug {
		face := map[string]bool{}
		for n, l := range outLooks {
			if l.Part == scenefbx.ToonPartNames[scenefbx.ToonFace] {
				face[n] = true
			}
		}
		if fs, ok := scenemesh.InternalToonFaceShadow(b, face, head, looks[scenefbx.ToonFace].Toon.Threshold); ok {
			for n := range face {
				l := outLooks[n]
				l.FaceShadow = &fs
				outLooks[n] = l
			}
			for _, d := range b.Drawables {
				if d == nil {
					continue
				}
				for pi := range d.Parts {
					if m := &d.Parts[pi].Material; face[m.Name] {
						outLooks[m.Name].Apply(m)
						if img := m.BaseColorTexture.Image; img != nil {
							rep.FaceShadow = fmt.Sprintf("%dx%d", img.Bounds().Dx(), img.Bounds().Dy())
						}
					}
				}
			}
		}
	}
	names := make([]string, 0, len(outLooks))
	byID := make(map[uint32]scenefbx.ToonLook, len(outLooks))
	for n := range outLooks {
		names = append(names, n)
		byID[matIDs[n]] = outLooks[n]
	}
	slices.Sort(names)
	for _, n := range names {
		pr := scenefbx.ToonPartReport{Part: outLooks[n].Part, Material: n, Triangles: counts[n], Look: outLooks[n]}
		if k := slices.Index(scenefbx.ToonPartNames[:], pr.Part); k >= 0 {
			pr.Colors = flatColors[k]
		}
		rep.Parts = append(rep.Parts, pr)
	}
	return rep, byID, nil
}
