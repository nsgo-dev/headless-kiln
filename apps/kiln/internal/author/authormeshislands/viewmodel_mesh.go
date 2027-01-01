package authormeshislands

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// vmJoint is one joint of the source skeleton, with its rest world transform, scale dropped.
type vmJoint struct {
	name   string
	parent int
	bind   vmXf
}

// vmMat is the part of a glTF material the viewmodel keeps: its factors and base colour image.
type vmMat struct {
	name      string
	color     [4]float64
	metallic  float64
	roughness float64
	double    bool
	alphaMode string
	cutoff    float64
	image     []byte
	mime      string
}

// vmPrim is one triangle list at rest, in world space, skinned to source joints (rigid primitives carry no joints).
type vmPrim struct {
	mat int
	pos []vmV
	nrm []vmV
	uv  [][2]float64
	col [][4]float64
	jnt [][4]int
	wt  [][4]float64
	idx []uint32
}

// vmSource is a rigged humanoid at rest, facing +Z with +Y up, and the joints of its humanoid slots.
type vmSource struct {
	joints  []vmJoint
	prims   []vmPrim
	mats    []vmMat
	slots   map[string]int
	dropped []string
}

func vmMat4(m math3d.Mat4) [16]float64 {
	var o [16]float64
	for i, v := range m {
		o[i] = float64(v)
	}
	return o
}

// vmLoadMaterial copies material mi of doc, with its base colour image when it is embedded in a buffer view.
func vmLoadMaterial(doc *gltf.Document, mi int, dropped map[string]bool) vmMat {
	m := vmMat{name: "viewmodel", color: [4]float64{0.8, 0.8, 0.8, 1}, roughness: 1, alphaMode: string(gltf.AlphaOpaque)}
	if mi < 0 || mi >= len(doc.Materials) {
		return m
	}
	g := doc.Materials[mi]
	m.name = g.Name
	m.color = [4]float64{float64(g.BaseColorFactor.X), float64(g.BaseColorFactor.Y), float64(g.BaseColorFactor.Z), float64(g.BaseColorFactor.W)}
	m.metallic, m.roughness = float64(g.MetallicFactor), float64(g.RoughnessFactor)
	m.double = g.DoubleSided
	if g.AlphaMode != "" {
		m.alphaMode = string(g.AlphaMode)
	}
	m.cutoff = float64(g.AlphaCutoff)
	if g.NormalTexture != nil || g.MetallicRoughnessTexture != nil || g.OcclusionTexture != nil || g.EmissiveTexture != nil {
		dropped["normal, metallic-roughness, occlusion and emissive textures"] = true
	}
	if r := g.BaseColorTexture; r != nil && r.TextureIndex >= 0 && r.TextureIndex < len(doc.Textures) {
		ii := doc.Textures[r.TextureIndex].ImageIndex()
		if ii >= 0 && ii < len(doc.Images) && doc.Images[ii].BufferView >= 0 && doc.Images[ii].BufferView < len(doc.BufferViews) {
			bv := doc.BufferViews[doc.Images[ii].BufferView]
			if bv.Buffer >= 0 && bv.Buffer < len(doc.Buffers) && bv.ByteOffset+bv.ByteLength <= len(doc.Buffers[bv.Buffer].Data) {
				m.image = slices.Clone(doc.Buffers[bv.Buffer].Data[bv.ByteOffset : bv.ByteOffset+bv.ByteLength])
				m.mime = doc.Images[ii].MimeType
				if m.mime == "" {
					m.mime = "image/png"
				}
			}
		}
		if m.image == nil {
			dropped["base colour images outside the GLB's buffer"] = true
		}
	}
	return m
}

// vmLoadSource reads a rigged humanoid .glb at its rest pose.
func vmLoadSource(glb []byte) (*vmSource, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, err
	}
	if len(doc.Skins) == 0 {
		return nil, errors.New("the model has no skin; rig it first with kiln rig")
	}
	src := &vmSource{slots: map[string]int{}}
	jointOf := map[int]int{}
	for _, sk := range doc.Skins {
		for _, n := range sk.Joints {
			if _, ok := jointOf[n]; !ok && n >= 0 && n < len(doc.Nodes) {
				jointOf[n] = -1
			}
		}
	}
	nodes := make([]int, 0, len(jointOf))
	for n := range jointOf {
		nodes = append(nodes, n)
	}
	slices.Sort(nodes)
	for i, n := range nodes {
		jointOf[n] = i
	}
	for _, n := range nodes {
		parent := -1
		for p := doc.Nodes[n].Parent; p >= 0; p = doc.Nodes[p].Parent {
			if j, ok := jointOf[p]; ok {
				parent = j
				break
			}
		}
		src.joints = append(src.joints, vmJoint{name: doc.Nodes[n].Name, parent: parent, bind: vmXfFromMat(vmMat4(doc.Nodes[n].WorldMatrix))})
	}
	bm, err := animcore.DetectRigBoneMap(doc)
	if err != nil {
		return nil, err
	}
	for slot, name := range bm.Bones {
		for _, n := range nodes {
			if doc.Nodes[n].Name == name {
				src.slots[slot] = jointOf[n]
				break
			}
		}
	}

	dropped := map[string]bool{}
	matOf := map[int]int{}
	for ni, node := range doc.Nodes {
		if node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
			continue
		}
		// A rigid mesh rides on its nearest joint ancestor; one with none is not part of the arms.
		rigid := -1
		var skin *gltf.Skin
		if node.Skin >= 0 && node.Skin < len(doc.Skins) {
			skin = &doc.Skins[node.Skin]
		} else {
			for p := node.Parent; p >= 0; p = doc.Nodes[p].Parent {
				if j, ok := jointOf[p]; ok {
					rigid = j
					break
				}
			}
			if rigid < 0 {
				continue
			}
		}
		var skinMats [][16]float64
		if skin != nil {
			for k, jn := range skin.Joints {
				ibm := Mat4Identity()
				if k < len(skin.InverseBindMatrices) {
					ibm = vmMat4(skin.InverseBindMatrices[k])
				}
				skinMats = append(skinMats, Mat4Mul(vmMat4(doc.Nodes[jn].WorldMatrix), ibm))
			}
		}
		world := vmMat4(doc.Nodes[ni].WorldMatrix)
		if len(doc.Meshes[node.Mesh].Primitives) > 0 && len(doc.Meshes[node.Mesh].Primitives[0].Targets) > 0 {
			dropped["morph targets"] = true
		}
		for _, gp := range doc.Meshes[node.Mesh].Primitives {
			if gp.Mode != gltf.ModeTriangles || len(gp.Positions) == 0 {
				continue
			}
			if skin != nil && (len(gp.Joints0) != len(gp.Positions) || len(gp.Weights0) != len(gp.Positions)) {
				continue
			}
			mi, ok := matOf[gp.Material]
			if !ok {
				mi = len(src.mats)
				matOf[gp.Material] = mi
				src.mats = append(src.mats, vmLoadMaterial(doc, gp.Material, dropped))
			}
			p := vmPrim{mat: mi}
			hasN := len(gp.Normals) == len(gp.Positions)
			hasUV := len(gp.TexCoords0) == len(gp.Positions) && src.mats[mi].image != nil
			p.col = vmColors(&gp)
			for v, pos := range gp.Positions {
				pv := vmV{float64(pos.X), float64(pos.Y), float64(pos.Z)}
				var nv vmV
				if hasN {
					nv = vmV{float64(gp.Normals[v].X), float64(gp.Normals[v].Y), float64(gp.Normals[v].Z)}
				}
				var jw [4]int
				var ww [4]float64
				if skin != nil {
					var wp, wn vmV
					wsum := 0.0
					for k := range 4 {
						w := float64([4]float32{gp.Weights0[v].X, gp.Weights0[v].Y, gp.Weights0[v].Z, gp.Weights0[v].W}[k])
						ji := int(gp.Joints0[v][k])
						if w <= 0 || ji >= len(skinMats) {
							continue
						}
						wp = vmAdd(wp, vmScale(Mat4TransformPoint(skinMats[ji], pv), w))
						wn = vmAdd(wn, vmScale(vmMatDir(skinMats[ji], nv), w))
						wsum += w
						jw[k], ww[k] = jointOf[skin.Joints[ji]], w
					}
					if wsum <= 0 {
						wp, wn = Mat4TransformPoint(world, pv), vmMatDir(world, nv)
						wsum = 1
					}
					pv, nv = vmScale(wp, 1/wsum), wn
					for k := range ww {
						ww[k] /= wsum
					}
				} else {
					pv, nv = Mat4TransformPoint(world, pv), vmMatDir(world, nv)
					jw, ww = [4]int{rigid}, [4]float64{1}
				}
				p.pos = append(p.pos, pv)
				p.nrm = append(p.nrm, vmNorm(nv))
				p.jnt = append(p.jnt, jw)
				p.wt = append(p.wt, ww)
				if hasUV {
					p.uv = append(p.uv, [2]float64{float64(gp.TexCoords0[v].X), float64(gp.TexCoords0[v].Y)})
				}
			}
			if gp.Indices != nil {
				p.idx = slices.Clone(gp.Indices[:len(gp.Indices)/3*3])
			} else {
				for v := range len(gp.Positions) / 3 * 3 {
					p.idx = append(p.idx, uint32(v))
				}
			}
			if !hasN {
				vmFlatNormals(&p)
			}
			src.prims = append(src.prims, p)
		}
	}
	for d := range dropped {
		src.dropped = append(src.dropped, d)
	}
	slices.Sort(src.dropped)
	return src, nil
}

// vmColors copies the vertex colours of gp, or returns nil when it has none.
func vmColors(gp *gltf.Primitive) [][4]float64 {
	if len(gp.Colors0) != len(gp.Positions) {
		return nil
	}
	col := make([][4]float64, len(gp.Colors0))
	for v, c := range gp.Colors0 {
		col[v] = [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
	}
	return col
}

// vmMatDir transforms direction d by the linear part of m, without normalizing.
func vmMatDir(m [16]float64, d vmV) vmV {
	return vmV{m[0]*d[0] + m[4]*d[1] + m[8]*d[2], m[1]*d[0] + m[5]*d[1] + m[9]*d[2], m[2]*d[0] + m[6]*d[1] + m[10]*d[2]}
}

// vmFlatNormals gives each vertex of p the area-weighted normal of the triangles that use it.
func vmFlatNormals(p *vmPrim) {
	acc := make([]vmV, len(p.pos))
	for t := 0; t+2 < len(p.idx); t += 3 {
		a, b, c := p.idx[t], p.idx[t+1], p.idx[t+2]
		n := vmCross(vmSub(p.pos[b], p.pos[a]), vmSub(p.pos[c], p.pos[a]))
		for _, v := range [3]uint32{a, b, c} {
			acc[v] = vmAdd(acc[v], n)
		}
	}
	for i := range acc {
		p.nrm[i] = vmNorm(acc[i])
	}
}

// Template arm dimensions, in metres: a T-posed adult's arms from the clavicles to the fingertips.
const (
	vmTemplateShoulderY = 1.42
	vmTemplateSegments  = 14
)

// vmTemplateSource builds procedural arms, each a closed tube from the clavicle to a flat hand, skinned to a VRM-named skeleton in a T-pose.
func vmTemplateSource() *vmSource {
	src := &vmSource{slots: map[string]int{}}
	add := func(name, slot string, parent int, pos vmV) int {
		src.joints = append(src.joints, vmJoint{name: name, parent: parent, bind: vmXf{t: pos, q: vmIdentity.q}})
		i := len(src.joints) - 1
		src.slots[slot] = i
		return i
	}
	head := add("Head", "head", -1, vmV{0, 1.6, 0})
	src.mats = []vmMat{{name: "skin", color: [4]float64{0.78, 0.6, 0.5, 1}, roughness: 0.6, alphaMode: string(gltf.AlphaOpaque)}}
	// station is one ring of a tube: its distance out from the centre line, its half height (Y) and half width (Z).
	type station struct{ x, ry, rz float64 }
	stations := []station{
		{0.04, 0.05, 0.05}, {0.1, 0.058, 0.058}, {0.16, 0.06, 0.06}, {0.2, 0.058, 0.058},
		{0.24, 0.056, 0.056}, {0.28, 0.054, 0.054}, {0.32, 0.052, 0.052}, {0.36, 0.05, 0.05},
		{0.4, 0.048, 0.048}, {0.44, 0.047, 0.047}, {0.48, 0.045, 0.045}, {0.52, 0.044, 0.044},
		{0.56, 0.043, 0.043}, {0.6, 0.041, 0.041}, {0.64, 0.039, 0.039}, {0.68, 0.037, 0.037},
		{0.72, 0.035, 0.035}, {0.76, 0.03, 0.033}, {0.8, 0.022, 0.044}, {0.84, 0.022, 0.046},
		{0.88, 0.019, 0.044}, {0.92, 0.015, 0.036}, {0.95, 0.01, 0.024},
	}
	for _, side := range []struct {
		sign   float64
		prefix string
		suffix string
	}{{1, "Left", "_l"}, {-1, "Right", "_r"}} {
		at := func(x float64) vmV { return vmV{side.sign * x, vmTemplateShoulderY, 0} }
		sh := add(side.prefix+"Shoulder", "shoulder"+side.suffix, head, at(0.04))
		ua := add(side.prefix+"UpperArm", "upper_arm"+side.suffix, sh, at(0.18))
		la := add(side.prefix+"LowerArm", "lower_arm"+side.suffix, ua, at(0.48))
		ha := add(side.prefix+"Hand", "hand"+side.suffix, la, at(0.76))
		// weightAt blends the two joints either side of each joint head over 3 cm.
		bounds := []struct {
			x    float64
			a, b int
		}{{0.18, sh, ua}, {0.48, ua, la}, {0.76, la, ha}}
		weightAt := func(x float64) ([4]int, [4]float64) {
			for _, b := range bounds {
				if math.Abs(x-b.x) < 0.03 {
					t := (x - b.x + 0.03) / 0.06
					return [4]int{b.a, b.b}, [4]float64{1 - t, t}
				}
			}
			j := sh
			for _, b := range bounds {
				if x >= b.x {
					j = b.b
				}
			}
			return [4]int{j}, [4]float64{1}
		}
		var p vmPrim
		dir := vmV{side.sign, 0, 0}
		for _, s := range stations {
			c := at(s.x)
			jw, ww := weightAt(s.x)
			for k := range vmTemplateSegments {
				a := 2 * math.Pi * float64(k) / vmTemplateSegments
				off := vmV{0, s.ry * math.Cos(a), s.rz * math.Sin(a)}
				p.pos = append(p.pos, vmAdd(c, off))
				p.nrm = append(p.nrm, vmNorm(vmV{0, math.Cos(a) / s.ry, math.Sin(a) / s.rz}))
				p.jnt = append(p.jnt, jw)
				p.wt = append(p.wt, ww)
			}
		}
		ring := func(i, k int) uint32 { return uint32(i*vmTemplateSegments + k%vmTemplateSegments) }
		// tri appends a triangle wound so its face looks away from out.
		tri := func(a, b, c uint32, out vmV) {
			n := vmCross(vmSub(p.pos[b], p.pos[a]), vmSub(p.pos[c], p.pos[a]))
			if vmDot(n, out) < 0 {
				b, c = c, b
			}
			p.idx = append(p.idx, a, b, c)
		}
		for i := 0; i+1 < len(stations); i++ {
			for k := range vmTemplateSegments {
				axis := at(stations[i].x)
				a, b, c, d := ring(i, k), ring(i, k+1), ring(i+1, k), ring(i+1, k+1)
				tri(a, b, c, vmSub(p.pos[a], axis))
				tri(b, d, c, vmSub(p.pos[b], axis))
			}
		}
		for _, end := range []struct {
			i   int
			out vmV
		}{{0, vmScale(dir, -1)}, {len(stations) - 1, dir}} {
			jw, ww := weightAt(stations[end.i].x)
			p.pos = append(p.pos, at(stations[end.i].x))
			p.nrm = append(p.nrm, end.out)
			p.jnt = append(p.jnt, jw)
			p.wt = append(p.wt, ww)
			ci := uint32(len(p.pos) - 1)
			for k := range vmTemplateSegments {
				tri(ring(end.i, k), ring(end.i, k+1), ci, end.out)
			}
		}
		src.prims = append(src.prims, p)
	}
	return src
}

// vmCutResult is what cutting the arms out found.
type vmCutResult struct {
	prims     []vmPrim
	seamLoops int
	openEdges int
}

// vmKey welds positions closer than a micrometre, so seams split for UVs or normals still close.
type vmKey [3]int64

func vmWeld(p vmV) vmKey {
	return vmKey{int64(math.Round(p[0] * 1e6)), int64(math.Round(p[1] * 1e6)), int64(math.Round(p[2] * 1e6))}
}

// vmCutArms keeps the triangles that mostly belong to each side's arm chain (sideOf names the chain's side per joint, -1 for none), clips them to the side's half-space past its plane, and caps every boundary loop the clipping leaves on a plane with a fan. Loops elsewhere were open in the source and stay open.
func vmCutArms(prims []vmPrim, sideOf []int, planes [2]struct{ p, n vmV }) vmCutResult {
	var res vmCutResult
	out := make([]vmPrim, len(prims))
	for pi := range prims {
		src := &prims[pi]
		dst := &out[pi]
		dst.mat = src.mat
		remap := make(map[uint32]uint32)
		addVert := func(v uint32) uint32 {
			if o, ok := remap[v]; ok {
				return o
			}
			o := uint32(len(dst.pos))
			dst.pos = append(dst.pos, src.pos[v])
			dst.nrm = append(dst.nrm, src.nrm[v])
			dst.jnt = append(dst.jnt, src.jnt[v])
			dst.wt = append(dst.wt, src.wt[v])
			if src.uv != nil {
				dst.uv = append(dst.uv, src.uv[v])
			}
			if src.col != nil {
				dst.col = append(dst.col, src.col[v])
			}
			remap[v] = o
			return o
		}
		cuts := map[[2]uint32]uint32{}
		// cutVert interpolates the edge a-b where it crosses the plane, from the endpoint that sorts first by position, so both triangles of a welded edge get the same point.
		cutVert := func(a, b uint32, pl struct{ p, n vmV }) uint32 {
			key := [2]uint32{min(a, b), max(a, b)}
			if o, ok := cuts[key]; ok {
				return o
			}
			if slices.Compare(src.pos[b][:], src.pos[a][:]) < 0 {
				a, b = b, a
			}
			da, db := vmDot(vmSub(src.pos[a], pl.p), pl.n), vmDot(vmSub(src.pos[b], pl.p), pl.n)
			t := da / (da - db)
			o := uint32(len(dst.pos))
			dst.pos = append(dst.pos, vmLerp(src.pos[a], src.pos[b], t))
			dst.nrm = append(dst.nrm, vmNorm(vmLerp(src.nrm[a], src.nrm[b], t)))
			dst.jnt = append(dst.jnt, src.jnt[a])
			dst.wt = append(dst.wt, src.wt[a])
			if t >= 0.5 {
				dst.jnt[o], dst.wt[o] = src.jnt[b], src.wt[b]
			}
			if src.uv != nil {
				ua, ub := src.uv[a], src.uv[b]
				dst.uv = append(dst.uv, [2]float64{ua[0] + (ub[0]-ua[0])*t, ua[1] + (ub[1]-ua[1])*t})
			}
			if src.col != nil {
				ca, cb := src.col[a], src.col[b]
				for k := range ca {
					ca[k] += (cb[k] - ca[k]) * t
				}
				dst.col = append(dst.col, ca)
			}
			cuts[key] = o
			return o
		}
		for t := 0; t+2 < len(src.idx); t += 3 {
			tri := [3]uint32{src.idx[t], src.idx[t+1], src.idx[t+2]}
			// The triangle's side is the chain holding most of its weight.
			var w [2]float64
			for _, v := range tri {
				for k, j := range src.jnt[v] {
					if j >= 0 && j < len(sideOf) && sideOf[j] >= 0 {
						w[sideOf[j]] += src.wt[v][k]
					}
				}
			}
			side := 0
			if w[1] > w[0] {
				side = 1
			}
			if w[side] < 1.5 {
				continue
			}
			pl := planes[side]
			var d [3]float64
			for i, v := range tri {
				d[i] = vmDot(vmSub(src.pos[v], pl.p), pl.n)
			}
			if d[0] >= 0 && d[1] >= 0 && d[2] >= 0 {
				dst.idx = append(dst.idx, addVert(tri[0]), addVert(tri[1]), addVert(tri[2]))
				continue
			}
			var poly []uint32
			for i := range 3 {
				j := (i + 1) % 3
				if d[i] >= 0 {
					poly = append(poly, addVert(tri[i]))
				}
				if (d[i] < 0 && d[j] > 0) || (d[i] > 0 && d[j] < 0) {
					poly = append(poly, cutVert(tri[i], tri[j], pl))
				}
			}
			for k := 1; k+1 < len(poly); k++ {
				dst.idx = append(dst.idx, poly[0], poly[k], poly[k+1])
			}
		}
	}

	// Boundary edges are the directed welded edges whose reverse no triangle uses.
	type edge struct {
		prim int
		a, b uint32
	}
	used := map[[2]vmKey]int{}
	var edges []edge
	for pi := range out {
		p := &out[pi]
		for t := 0; t+2 < len(p.idx); t += 3 {
			for i := range 3 {
				a, b := p.idx[t+i], p.idx[t+(i+1)%3]
				used[[2]vmKey{vmWeld(p.pos[a]), vmWeld(p.pos[b])}]++
				edges = append(edges, edge{pi, a, b})
			}
		}
	}
	var boundary []edge
	for _, e := range edges {
		ka, kb := vmWeld(out[e.prim].pos[e.a]), vmWeld(out[e.prim].pos[e.b])
		if used[[2]vmKey{kb, ka}] == 0 {
			boundary = append(boundary, e)
		}
	}
	// Group boundary edges into loops by the welded points they share.
	parent := map[vmKey]vmKey{}
	var find func(k vmKey) vmKey
	find = func(k vmKey) vmKey {
		p, ok := parent[k]
		if !ok || p == k {
			parent[k] = k
			return k
		}
		r := find(p)
		parent[k] = r
		return r
	}
	for _, e := range boundary {
		ra, rb := find(vmWeld(out[e.prim].pos[e.a])), find(vmWeld(out[e.prim].pos[e.b]))
		if ra != rb {
			if slices.Compare(ra[:], rb[:]) < 0 {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}
	loops := map[vmKey][]edge{}
	var roots []vmKey
	for _, e := range boundary {
		r := find(vmWeld(out[e.prim].pos[e.a]))
		if _, ok := loops[r]; !ok {
			roots = append(roots, r)
		}
		loops[r] = append(loops[r], e)
	}
	slices.SortFunc(roots, func(a, b vmKey) int { return slices.Compare(a[:], b[:]) })
	for _, r := range roots {
		loop := loops[r]
		// A loop is a seam when every point lies on one of the cut planes.
		onPlane := false
		for _, pl := range planes {
			all := true
			for _, e := range loop {
				for _, v := range [2]uint32{e.a, e.b} {
					if math.Abs(vmDot(vmSub(out[e.prim].pos[v], pl.p), pl.n)) > 1e-4 {
						all = false
					}
				}
			}
			onPlane = onPlane || all
		}
		if !onPlane {
			res.openEdges += len(loop)
			continue
		}
		res.seamLoops++
		var centre vmV
		for _, e := range loop {
			centre = vmAdd(centre, out[e.prim].pos[e.a])
		}
		centre = vmScale(centre, 1/float64(len(loop)))
		var normal vmV
		for _, e := range loop {
			pa, pb := out[e.prim].pos[e.a], out[e.prim].pos[e.b]
			normal = vmAdd(normal, vmCross(vmSub(pa, pb), vmSub(centre, pb)))
		}
		normal = vmNorm(normal)
		// The centre takes the weights and colour of the loop's first point; every cap triangle is wound against its boundary edge so the seam closes.
		centres := map[int]uint32{}
		for _, e := range loop {
			p := &out[e.prim]
			copyVert := func(v uint32, pos vmV) uint32 {
				o := uint32(len(p.pos))
				p.pos = append(p.pos, pos)
				p.nrm = append(p.nrm, normal)
				p.jnt = append(p.jnt, p.jnt[v])
				p.wt = append(p.wt, p.wt[v])
				if p.uv != nil {
					p.uv = append(p.uv, p.uv[v])
				}
				if p.col != nil {
					p.col = append(p.col, p.col[v])
				}
				return o
			}
			c, ok := centres[e.prim]
			if !ok {
				c = copyVert(e.a, centre)
				centres[e.prim] = c
			}
			p.idx = append(p.idx, copyVert(e.b, p.pos[e.b]), copyVert(e.a, p.pos[e.a]), c)
		}
	}
	for _, p := range out {
		if len(p.idx) > 0 {
			res.prims = append(res.prims, p)
		}
	}
	return res
}

func (s *vmSource) slot(name string) (int, error) {
	j, ok := s.slots[name]
	if !ok {
		return -1, fmt.Errorf("the rig has no %s bone", name)
	}
	return j, nil
}
