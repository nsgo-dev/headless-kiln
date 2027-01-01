// Package sceneexportdae writes built scenes as Collada (.dae) documents that sceneimport.ReadCollada reads back, through the collada package's writer.
package sceneexportdae

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/collada"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportfbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// EncodeDAE serializes b and the clips anims to a Collada 1.4.1 document in metres with Y up, as sceneimport.ReadCollada reads it back. Every scene node that carries a visible rigid mesh, is a joint of a visible skinned mesh or is animated by anims becomes a node under its parent with its local matrix, along with its ancestors; a rigid drawable's parts are one geometry in its node's space with one triangles or polylist element per part, bound to its material, with normals, both UV sets and vertex colours. Skinned parts are a geometry in their bind space under a node of their own at the root, drawn through a skin controller of each vertex's joints and weights; morph targets are a NORMALIZED morph controller at the drawable's default weights, the skin deforming it when both are present. Each material is a common-profile effect: its base colour, opacity, emission, roughness (as a Blinn-Phong shininess), unlit and double-sided flags, and its base colour, emissive and normal maps as the PNG files <MapPrefix>_<material>_<map>.png (with _2, _3 and so on after the map when two material names give the same file name), returned as the files to write beside the document, each read at its own UV set and transform (collada.Placement) unless all maps of a part are read at one place of the first set, which the texture coordinates then hold; metallic and the other maps have no common-profile slot and are left out, the mean of a roughness map scaling the roughness. Each clip of anims is an animation_clip keying the local matrices of the nodes its translation, rotation and scale tracks move and the weights of the morphs its weight tracks key, at its times; tracks on nodes the document has no node for are left out.
// Returns the document, those files and the exported triangle count.
func EncodeDAE(b *scenemodel.Built, anims []scenemodel.GLBAnimation, opts sceneexportsolid.SolidOptions) ([]byte, []sceneexportmesh.MeshFile, int, error) {
	if b == nil {
		return nil, nil, 0, errors.New("scene: nil built scene")
	}
	b, opts = opts.UVSets(b, sceneuvsets.File{Writes: sceneexportmesh.WrittenMaps("dae", "")})
	if opts.Unit != "" && opts.Unit != "m" {
		return nil, nil, 0, fmt.Errorf("scene: a Collada file is written in metres, not %s", opts.Unit)
	}
	if opts.Up != "" && opts.Up != "y" {
		return nil, nil, 0, fmt.Errorf("scene: a Collada file is written Y-up, not %s-up", opts.Up)
	}
	prefix := opts.MapPrefix
	if prefix == "" {
		prefix = "kiln"
	}
	e := &encoder{
		opts:   opts,
		prefix: prefix,
		sc:     &collada.Scene{Tool: "kiln", Meter: 1, UpAxis: "Y"},
		nodes:  map[*scene3d.Node]*collada.Node{},
		mats:   map[uint32]int{},
		names:  map[string]bool{},
		files:  map[*scenemodel.Texture]string{},
		used:   map[string]bool{},
		morphs: map[*scene3d.Node][]*collada.Morph{},
	}
	groups := sceneexportfbx.FbxGroups(b)
	e.writeNodes(groups, anims)
	tris := 0
	for _, g := range groups {
		n, err := e.writeGroup(g)
		if err != nil {
			return nil, nil, 0, err
		}
		tris += n
	}
	if tris == 0 {
		return nil, nil, 0, errors.New("scene has no visible triangles to export")
	}
	for i, a := range anims {
		e.writeClip(a, i)
	}
	data, err := collada.Write(e.sc)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("scene: %w", err)
	}
	return data, e.out, tris, nil
}

// uvSets are the texcoord semantics the effects read the UV sets of a mesh by.
var uvSets = [2]string{"UVMap", "UVMap1"}

type encoder struct {
	opts   sceneexportsolid.SolidOptions
	prefix string
	sc     *collada.Scene
	// nodes maps each scene node written to its Collada node.
	nodes map[*scene3d.Node]*collada.Node
	// mats maps a part's MaterialID to its index in sc.Materials, and names holds the material names given.
	mats  map[uint32]int
	names map[string]bool
	// files names the PNG written for each map, used holds the PNG names taken, and out holds the files to write beside the document.
	files map[*scenemodel.Texture]string
	used  map[string]bool
	out   []sceneexportmesh.MeshFile
	// morphs maps a morphed drawable's node to its morphs, one per group written (a drawable's rigid and skinned parts are two), which weight tracks key.
	morphs map[*scene3d.Node][]*collada.Morph
}

func mat4(m math3d.Mat4) polymesh.Mat4 {
	var out polymesh.Mat4
	for i, v := range m {
		out[i] = float64(v)
	}
	return out
}

func vec3(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

// writeNodes writes a node for every scene node that carries a rigid group, is a joint of a skinned group or is animated by anims, and for their ancestors, parent before child in scene order; a node without a parent, a layer, is written only when it carries something itself or has a transform of its own, else its children are roots.
func (e *encoder) writeNodes(groups []sceneexportfbx.FbxGroup, anims []scenemodel.GLBAnimation) {
	direct := map[*scene3d.Node]bool{}
	joints := map[*scene3d.Node]bool{}
	var tops []*scene3d.Node
	need := func(n *scene3d.Node) {
		if n == nil || direct[n] {
			return
		}
		direct[n] = true
		top := n
		for top.Parent() != nil {
			top = top.Parent()
		}
		if !slices.Contains(tops, top) {
			tops = append(tops, top)
		}
	}
	for _, g := range groups {
		if !g.Skinned {
			need(g.D.Node)
			continue
		}
		for _, j := range g.D.Skin.Joints {
			if j != nil {
				joints[j] = true
				need(j)
			}
		}
	}
	for _, a := range anims {
		for _, ch := range a.Channels {
			if ch.Path != scenemodel.GLBPathWeights {
				need(ch.Node)
			}
		}
	}
	emit := map[*scene3d.Node]bool{}
	for n := range direct {
		emit[n] = true
		for cur := n.Parent(); cur != nil; cur = cur.Parent() {
			if cur.Parent() == nil && cur.Local == math3d.TransformIdentity() {
				break
			}
			emit[cur] = true
		}
	}
	var visit func(n *scene3d.Node, parent *collada.Node)
	visit = func(n *scene3d.Node, parent *collada.Node) {
		if emit[n] {
			name := n.Name
			if name == "" {
				name = fmt.Sprintf("node_%d", len(e.nodes)+1)
			}
			cn := &collada.Node{Name: name, Joint: joints[n], Matrix: mat4(n.Local.ToMat4())}
			e.nodes[n] = cn
			if parent == nil {
				e.sc.Roots = append(e.sc.Roots, cn)
			} else {
				parent.Children = append(parent.Children, cn)
			}
			parent = cn
		}
		for _, c := range n.Children() {
			visit(c, parent)
		}
	}
	for _, t := range tops {
		visit(t, nil)
	}
}

// writeGroup writes g's parts as one mesh, instanced on its node's Collada node, or for a skinned group on a node of its own at the root through its skin; it returns the triangles written.
func (e *encoder) writeGroup(g sceneexportfbx.FbxGroup) (int, error) {
	d := g.D
	name := d.Node.Name
	if name == "" || g.Skinned && name == d.Object+"_skin" {
		// sceneimport draws a skinned mesh it reads at a node of its own named <node>_skin, and names its object <node>, so a document read and written again keeps the name.
		name = d.Object
	}
	m := &collada.Mesh{Name: name}
	in := &collada.Instance{Mesh: m}
	// Normals are written only when every part has them, as the FBX, USD and PLY writers do, so a reader generates them for a group where some part lacks them instead of reading zero vectors.
	hasN, hasUV, hasUV2, hasC := len(g.Parts) > 0, false, false, false
	for _, pi := range g.Parts {
		p := &d.Parts[pi]
		n := len(p.Mesh.Positions)
		hasN = hasN && len(p.Mesh.Normals) == n
		hasUV = hasUV || len(p.Mesh.UVs) == n
		hasUV2 = hasUV2 || len(p.Mesh.UV2s) == n
		hasC = hasC || sceneexportfbx.FbxPartColors(p) != nil
	}
	hasUV2 = hasUV2 && hasUV
	if hasUV2 {
		m.MoreUVs = []collada.UVSet{{Set: 1}}
	}
	names := d.MorphTargetNames()
	var morphed bool
	for _, pi := range g.Parts {
		morphed = morphed || len(d.MorphTargets(pi)) > 0
	}
	if morphed {
		m.Targets = make([]collada.Target, len(names))
	}
	var skin *collada.Skin
	if g.Skinned {
		skin = &collada.Skin{Name: d.Skin.Name}
		if skin.Name == "" {
			skin.Name = name
		}
		for i, j := range d.Skin.Joints {
			skin.Joints = append(skin.Joints, e.nodes[j])
			ibm := polymesh.Identity()
			if i < len(d.Skin.InverseBind) {
				ibm = mat4(d.Skin.InverseBind[i])
			}
			skin.InverseBind = append(skin.InverseBind, ibm)
		}
	}
	tris := 0
	for _, pi := range g.Parts {
		p := &d.Parts[pi]
		pm := p.Mesh
		base := len(m.Positions)
		n := len(pm.Positions)
		colors := sceneexportfbx.FbxPartColors(p)
		// Collada puts v = 0 at the bottom of the image, glTF at the top.
		flipped := func(uvs []math3d.Vec2, v int) [2]float64 {
			if len(uvs) != n {
				return [2]float64{}
			}
			return [2]float64{float64(uvs[v].X), 1 - float64(uvs[v].Y)}
		}
		second := pm.UV2s
		if len(second) != n {
			second = pm.UVs // where a map on the second set is read then
		}
		for v := range n {
			m.Positions = append(m.Positions, vec3(pm.Positions[v]))
			m.Points = append(m.Points, base+v)
			if hasN {
				m.Normals = append(m.Normals, vec3(pm.Normals[v]))
			}
			if hasUV {
				m.UVs = append(m.UVs, flipped(pm.UVs, v))
			}
			if hasUV2 {
				m.MoreUVs[0].UVs = append(m.MoreUVs[0].UVs, flipped(second, v))
			}
			if hasC {
				c := [4]float64{1, 1, 1, 1}
				if colors != nil {
					c = [4]float64{float64(colors[v].X), float64(colors[v].Y), float64(colors[v].Z), float64(colors[v].W)}
				}
				m.Colors = append(m.Colors, c)
			}
			if skin != nil {
				var inf []collada.Influence
				if p.Skin != nil && v < len(p.Skin.Weights) {
					w := p.Skin.Weights[v]
					for k, wt := range [4]float32{w.X, w.Y, w.Z, w.W} {
						if wt > 0 {
							inf = append(inf, collada.Influence{Joint: int(p.Skin.Joints[v][k]), Weight: float64(wt)})
						}
					}
				}
				skin.Weights = append(skin.Weights, inf)
			}
		}
		if morphed {
			targets := d.MorphTargets(pi)
			for ti := range m.Targets {
				t := &m.Targets[ti]
				for v := range n {
					var dp, dn [3]float64
					if ti < len(targets) {
						if v < len(targets[ti].Positions) {
							dp = vec3(targets[ti].Positions[v])
						}
						if v < len(targets[ti].Normals) {
							dn = vec3(targets[ti].Normals[v])
						}
					}
					t.Positions = append(t.Positions, dp)
					if hasN {
						t.Normals = append(t.Normals, dn)
					}
				}
			}
		}
		var polys meshfaces.Builder
		meshfaces.Each(&pm, func(corners []uint32) { polys.Face(corners, meshfaces.Positions(pm.Positions)) })
		idx := polys.Indices
		for i := range idx {
			idx[i] += uint32(base)
		}
		tris += len(idx) / 3
		mi, err := e.material(p)
		if err != nil {
			return 0, err
		}
		m.Groups = append(m.Groups, collada.Group{Indices: idx, Faces: polys.Counts()})
		in.Materials = append(in.Materials, mi)
		if hasUV2 {
			in.UVSets = append(in.UVSets, map[string]int{uvSets[0]: 0, uvSets[1]: 1})
		}
	}
	if morphed {
		weights := d.MorphWeights()
		mo := &collada.Morph{Name: name + "-morph", Method: "NORMALIZED", Targets: make([]string, len(names)), Weights: make([]float64, len(names))}
		for i, tn := range names {
			if tn == "" {
				tn = fmt.Sprint(i)
			}
			mo.Targets[i] = tn
			if i < len(weights) {
				mo.Weights[i] = float64(weights[i])
			}
		}
		in.Morph = mo
		e.morphs[d.Node] = append(e.morphs[d.Node], mo)
	}
	if skin != nil {
		in.Skin = skin
		host := &collada.Node{Name: name, Matrix: polymesh.Identity(), Instances: []*collada.Instance{in}}
		e.sc.Roots = append(e.sc.Roots, host)
		return tris, nil
	}
	cn := e.nodes[d.Node]
	cn.Instances = append(cn.Instances, in)
	return tris, nil
}

// material returns the index of p's material in the scene's, adding it and writing its maps the first time.
func (e *encoder) material(p *scenemodel.Part) (int, error) {
	if i, ok := e.mats[p.MaterialID]; ok {
		return i, nil
	}
	name := sceneexportmesh.MaterialName(p, e.opts.MaterialNames)
	if name == "" {
		name = fmt.Sprintf("material_%d", len(e.sc.Materials)+1)
	}
	for base, n := name, 2; e.names[name]; n++ {
		name = fmt.Sprintf("%s_%d", base, n)
	}
	e.names[name] = true
	src := p.Material
	_, roughness := sceneexportmesh.WrittenFactors(&src, sceneexportmesh.WrittenMaps("dae", "")(&src))
	base := glassvolume.Tint(&src)
	m := &collada.Material{
		Name:        name,
		BaseColor:   [4]float64{float64(base.X), float64(base.Y), float64(base.Z), 1},
		Emissive:    vec3(src.Emissive),
		Roughness:   float64(roughness),
		Unlit:       src.Unlit,
		DoubleSided: src.DoubleSided,
	}
	if src.AlphaMode != render3d.AlphaOpaque {
		m.BaseColor[3] = float64(src.BaseColor.W)
	}
	file := sceneexportfbx.FbxFileName(name)
	var err error
	if m.BaseColorMap, err = e.texture(&src, sceneuvsets.BaseColor, &src.BaseColorTexture, file+"_basecolor"); err != nil {
		return 0, err
	}
	m.AlphaFromMap = m.BaseColorMap != nil && src.AlphaMode != render3d.AlphaOpaque
	if m.EmissiveMap, err = e.texture(&src, sceneuvsets.Emissive, &src.EmissiveTexture, file+"_emissive"); err != nil {
		return 0, err
	}
	if m.NormalMap, err = e.texture(&src, sceneuvsets.Normal, &src.NormalTexture, file+"_normal"); err != nil {
		return 0, err
	}
	i := len(e.sc.Materials)
	e.sc.Materials = append(e.sc.Materials, m)
	e.mats[p.MaterialID] = i
	return i, nil
}

// texture returns map s of m, whose texture is in field, with its image and where it is read; nil for one that is not written.
func (e *encoder) texture(m *scenemodel.Material, s sceneuvsets.Map, field **scenemodel.Texture, file string) (*collada.Texture, error) {
	if !slices.Contains(sceneexportmesh.WrittenMaps("dae", "")(m), field) {
		return nil, nil
	}
	name, err := e.image(*field, file)
	if err != nil {
		return nil, err
	}
	uv := sceneuvsets.FileUV(m, s, false)
	out := &collada.Texture{File: name, UVSet: uvSets[uv.UVSet]}
	if p := collada.Placement(sceneuvsets.PlacementOf(uv.Transform)); !uv.Transform.IsIdentity() {
		out.Placement = &p
	}
	return out, nil
}

// image returns the file of t's image, written as the PNG <prefix>_<file>.png the first time, or <prefix>_<file>_2.png and so on when another map took that name (two material names can sanitize to the same file name, or differ in case alone, which macOS and Windows file names do not).
func (e *encoder) image(t *scenemodel.Texture, file string) (string, error) {
	if name, ok := e.files[t]; ok {
		return name, nil
	}
	var img bytes.Buffer
	if err := png.Encode(&img, t.Image); err != nil {
		return "", fmt.Errorf("scene: encode the %s map: %w", file, err)
	}
	name := e.prefix + "_" + file + ".png"
	for n := 2; e.used[strings.ToLower(name)]; n++ {
		name = fmt.Sprintf("%s_%s_%d.png", e.prefix, file, n)
	}
	e.used[strings.ToLower(name)] = true
	e.files[t] = name
	e.out = append(e.out, sceneexportmesh.MeshFile{Name: name, Data: img.Bytes()})
	return name, nil
}

// writeClip adds clip a: each node its translation, rotation or scale tracks move keyed by its local matrix at the clip's times, its other components held at the node's own, and each morphed drawable's weights at them.
func (e *encoder) writeClip(a scenemodel.GLBAnimation, i int) {
	if len(a.Times) == 0 {
		return
	}
	name := a.Name
	if name == "" {
		name = fmt.Sprintf("animation_%d", i+1)
	}
	c := &collada.Clip{Name: name}
	for _, t := range a.Times {
		c.Times = append(c.Times, float64(t))
	}
	type trs struct{ t, r, s *scenemodel.GLBChannel }
	byNode := map[*scene3d.Node]*trs{}
	var order []*scene3d.Node
	for k := range a.Channels {
		ch := &a.Channels[k]
		if ch.Path == scenemodel.GLBPathWeights {
			if len(ch.Weights) != len(a.Times) {
				continue
			}
			for _, mo := range e.morphs[ch.Node] {
				wc := collada.WeightChannel{Morph: mo}
				for _, key := range ch.Weights {
					vs := make([]float64, len(mo.Targets))
					for j := range vs {
						if j < len(key) {
							vs[j] = float64(key[j])
						}
					}
					wc.Values = append(wc.Values, vs)
				}
				c.Weights = append(c.Weights, wc)
			}
			continue
		}
		if e.nodes[ch.Node] == nil {
			continue
		}
		tr := byNode[ch.Node]
		if tr == nil {
			tr = &trs{}
			byNode[ch.Node] = tr
			order = append(order, ch.Node)
		}
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			if len(ch.Translations) == len(a.Times) {
				tr.t = ch
			}
		case scenemodel.GLBPathRotation:
			if len(ch.Rotations) == len(a.Times) {
				tr.r = ch
			}
		case scenemodel.GLBPathScale:
			if len(ch.Scales) == len(a.Times) {
				tr.s = ch
			}
		}
	}
	for _, n := range order {
		tr := byNode[n]
		if tr.t == nil && tr.r == nil && tr.s == nil {
			continue
		}
		ch := collada.Channel{Node: e.nodes[n]}
		for k := range a.Times {
			local := n.Local
			if tr.t != nil {
				local.Pos = tr.t.Translations[k]
			}
			if tr.r != nil {
				local.Rot = tr.r.Rotations[k]
			}
			if tr.s != nil {
				local.Scale = tr.s.Scales[k]
			}
			ch.Matrices = append(ch.Matrices, mat4(local.ToMat4()))
		}
		c.Channels = append(c.Channels, ch)
	}
	if len(c.Channels) == 0 && len(c.Weights) == 0 {
		return
	}
	e.sc.Clips = append(e.sc.Clips, c)
}
