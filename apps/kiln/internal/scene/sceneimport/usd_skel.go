package sceneimport

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/usdread"
)

// usdSkins turns a stage's UsdSkel bindings into skins, morphs and clip channels as UsdSkel defines them: a skinned mesh's points are in its skeleton's space once skel:geomBindTransform moves them, so they are baked into the skeleton's world frame at rest with its offsets, and each joint's inverse bind matrix is the inverse of the skeleton's world times its bindTransforms entry. A mesh bound rigidly (constant influences) to one joint no animation moves is not skinned but placed where the joint holds it, as Kiln writes a mesh that has blend shapes and no skin.
type usdSkins struct {
	us     *usdread.Scene
	drop   func(kind, target, detail string)
	byPath map[string]*usdread.Skeleton
	// skins holds the skeletons some mesh is skinned to, which get joint nodes; joints those nodes.
	skins  map[*usdread.Skeleton]bool
	joints map[*usdread.Skeleton][]*ixNode
	// worlds holds every prim's world matrix at rest, by path.
	worlds   map[string]polymesh.Mat4
	meshes   []usdMeshUse
	animated []ixChannel
	// morphs holds the morph of each mesh bound to a skeleton, whose animation keys its weights.
	morphs []usdMorph
}

type usdMeshUse struct {
	node        *ixNode
	mesh        *usdread.Mesh
	parentWorld polymesh.Mat4
	path        string
}

type usdMorph struct {
	morph  *ixMorph
	skel   *usdread.Skeleton
	tokens []string
}

func newUSDSkins(us *usdread.Scene, drop func(kind, target, detail string)) *usdSkins {
	s := &usdSkins{us: us, drop: drop, byPath: map[string]*usdread.Skeleton{}, skins: map[*usdread.Skeleton]bool{}, joints: map[*usdread.Skeleton][]*ixNode{}, worlds: map[string]polymesh.Mat4{}}
	for _, sk := range us.Skeletons {
		if _, dup := s.byPath[sk.Path]; !dup {
			s.byPath[sk.Path] = sk
		}
	}
	bound := map[*usdread.Skeleton]bool{}
	var walk func(n *usdread.Node)
	walk = func(n *usdread.Node) {
		if m := n.Mesh; m != nil && m.Skin != nil {
			if sk := s.byPath[m.Skin.Skeleton]; sk != nil {
				bound[sk] = true
				if _, rigid := s.rigidJoint(m.Skin, sk); !rigid {
					s.skins[sk] = true
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, n := range us.Roots {
		walk(n)
	}
	for _, sk := range us.Skeletons {
		if !bound[sk] {
			drop("skeleton", sk.Path, "no mesh is bound to the skeleton; left out")
		}
	}
	return s
}

// rigidJoint returns the one joint (an index into the skeleton's joints) a rigid binding holds the whole mesh to, and whether no animation moves it, so the mesh needs no skin.
func (s *usdSkins) rigidJoint(b *usdread.SkinBinding, sk *usdread.Skeleton) (int, bool) {
	if !b.Rigid || len(b.Influences) != 1 {
		return -1, false
	}
	j := -1
	for _, x := range b.Influences[0] {
		if x.Weight == 0 {
			continue
		}
		if j >= 0 && x.Joint != j {
			return -1, false
		}
		j = x.Joint
	}
	if j < 0 {
		return -1, false
	}
	if b.Joints != nil {
		if j >= len(b.Joints) {
			return -1, false
		}
		j = slices.Index(sk.Joints, b.Joints[j])
	}
	if j < 0 || j >= len(sk.Joints) {
		return -1, false
	}
	if an := sk.Anim; an != nil && an.Local != nil {
		for q := j; q >= 0; q = sk.Parents[q] {
			if slices.Contains(an.Joints, q) {
				return -1, false
			}
		}
	}
	return j, true
}

// addJoints puts sk's joints under its node out, each at its rest transform under its parent joint.
func (s *usdSkins) addJoints(sk *usdread.Skeleton, out *ixNode) {
	nodes := make([]*ixNode, len(sk.Joints))
	for j, tok := range sk.Joints {
		name := tok[strings.LastIndexByte(tok, '/')+1:]
		nodes[j] = &ixNode{name: name, label: out.name + ":" + name, m: sk.Rest[j]}
	}
	for j, n := range nodes {
		if p := sk.Parents[j]; p >= 0 {
			nodes[p].kids = append(nodes[p].kids, n)
		} else {
			out.kids = append(out.kids, n)
		}
	}
	s.joints[sk] = nodes
}

// restWorld returns joint j's transform in sk's space at rest.
func restWorld(sk *usdread.Skeleton, j int) polymesh.Mat4 {
	m := polymesh.Identity()
	for depth := 0; j >= 0 && depth < len(sk.Joints); depth++ {
		m = sk.Rest[j].Mul(m)
		j = sk.Parents[j]
	}
	return m
}

// bind gives each mesh its blend shapes as morph targets and its skin binding as a skin, or places a rigidly bound one, once every node is known.
func (s *usdSkins) bind() {
	for _, u := range s.meshes {
		m := u.mesh
		d := &u.node.draws[0]
		var sk *usdread.Skeleton
		if m.Skin != nil {
			if sk = s.byPath[m.Skin.Skeleton]; sk == nil {
				s.drop("skin", u.path, fmt.Sprintf("skel:skeleton names %s, which is not a Skeleton the import read; the mesh is read at its rest points", m.Skin.Skeleton))
			}
		}
		if len(m.BlendShapes) > 0 {
			s.blendShapes(u, d, sk)
		}
		if sk == nil {
			continue
		}
		skelWorld, ok := s.worlds[sk.Path]
		if !ok {
			s.drop("skin", u.path, "its skeleton is not drawn; the mesh is read at its rest points")
			continue
		}
		if j, rigid := s.rigidJoint(m.Skin, sk); rigid {
			// The mesh is drawn where the still joint holds it, its own transform replaced as UsdSkel ignores it.
			w := skelWorld.Mul(restWorld(sk, j))
			if inv, ok := sk.Bind[j].Inverse(); ok {
				w = w.Mul(inv)
			}
			w = w.Mul(m.Skin.GeomBind)
			if inv, ok := u.parentWorld.Inverse(); ok {
				u.node.m = inv.Mul(w)
			}
			continue
		}
		s.skin(u, d, sk, skelWorld)
	}
}

// skin binds the draw d of mesh u to skeleton sk, whose world matrix at rest is skelWorld.
func (s *usdSkins) skin(u usdMeshUse, d *ixDraw, sk *usdread.Skeleton, skelWorld polymesh.Mat4) {
	b := u.mesh.Skin
	order := make([]int, len(sk.Joints))
	for i := range order {
		order[i] = i
	}
	if b.Joints != nil {
		order = order[:0]
		for _, tok := range b.Joints {
			j := slices.Index(sk.Joints, tok)
			if j < 0 {
				s.drop("skin", u.path, fmt.Sprintf("skel:joints names %s, which its skeleton does not have; the mesh is read at its rest points", tok))
				return
			}
			order = append(order, j)
		}
	}
	jn := s.joints[sk]
	skin := &ixSkin{name: u.node.name}
	for _, j := range order {
		skin.joints = append(skin.joints, jn[j])
		ibm, ok := skelWorld.Mul(sk.Bind[j]).Inverse()
		if !ok {
			s.drop("skin", u.path, fmt.Sprintf("joint %s's bind transform is singular; the mesh is read at its rest points", sk.Joints[j]))
			return
		}
		skin.ibm = append(skin.ibm, ibm)
	}
	points := 0
	for _, p := range u.mesh.Points {
		points = max(points, p+1)
	}
	skin.weights = make([][]ixInfluence, points)
	for p := range skin.weights {
		inf := b.Influences[0]
		if !b.Rigid {
			if p >= len(b.Influences) {
				continue
			}
			inf = b.Influences[p]
		}
		for _, x := range inf {
			skin.weights[p] = append(skin.weights[p], ixInfluence{joint: x.Joint, weight: x.Weight})
		}
	}
	// The points move into the skeleton's world frame at rest: skinning applies jointWorld · inverse(skelWorld · bind) to skelWorld · geomBind · point.
	k := skelWorld.Mul(b.GeomBind)
	im := *d.mesh
	im.pos = make([][3]float64, len(d.mesh.pos))
	for i, p := range d.mesh.pos {
		im.pos[i] = k.Point(p)
	}
	if d.mesh.nrm != nil {
		im.nrm = make([][3]float64, len(d.mesh.nrm))
		for i, n := range d.mesh.nrm {
			im.nrm[i] = k.Normal(n)
		}
	}
	im.targets = nil
	for _, t := range d.mesh.targets {
		bt := ixTarget{pos: make([][3]float64, len(t.pos))}
		for i, v := range t.pos {
			bt.pos[i] = k.Vector(v)
		}
		if t.nrm != nil && d.mesh.nrm != nil {
			bt.nrm = make([][3]float64, len(t.nrm))
			for i, v := range t.nrm {
				n := d.mesh.nrm[i]
				bt.nrm[i] = sub3(k.Normal([3]float64{n[0] + v[0], n[1] + v[1], n[2] + v[2]}), im.nrm[i])
			}
		}
		im.targets = append(im.targets, bt)
	}
	d.mesh = &im
	d.skin = skin
}

func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// blendShapes gives the draw d of mesh u its blend shapes as morph targets, each vertex offset as the point it is welded from, at the default weights of the animation of skeleton sk (nil for none).
func (s *usdSkins) blendShapes(u usdMeshUse, d *ixDraw, sk *usdread.Skeleton) {
	m := u.mesh
	morph := &ixMorph{}
	used := map[string]bool{}
	var toks []string
	for _, bs := range m.BlendShapes {
		name := bs.Name
		for k := 2; used[name]; k++ {
			name = bs.Name + "_" + strconv.Itoa(k)
		}
		used[name] = true
		t := ixTarget{pos: make([][3]float64, len(m.Points))}
		if bs.NormalOffsets != nil && m.Normals != nil {
			t.nrm = make([][3]float64, len(m.Points))
		}
		for i, p := range m.Points {
			t.pos[i] = bs.Offsets[p]
			if t.nrm != nil {
				t.nrm[i] = bs.NormalOffsets[p]
			}
		}
		d.mesh.targets = append(d.mesh.targets, t)
		morph.names = append(morph.names, name)
		toks = append(toks, bs.Token)
	}
	morph.weights = make([]float64, len(toks))
	if sk != nil && sk.Anim != nil {
		for i, tok := range toks {
			if k := slices.Index(sk.Anim.BlendShapes, tok); k >= 0 && k < len(sk.Anim.Default) {
				morph.weights[i] = sk.Anim.Default[k]
			} else if k >= 0 && len(sk.Anim.Weights) > 0 {
				morph.weights[i] = sk.Anim.Weights[0][k]
			}
		}
		s.morphs = append(s.morphs, usdMorph{morph: morph, skel: sk, tokens: toks})
	}
	d.morph = morph
}

// clip is the stage's one clip at times (seconds): every time-sampled prim's transform, every skinned skeleton's animated joints and every bound mesh's blend shape weights.
func (s *usdSkins) clip(times []float64) ixClip {
	c := ixClip{name: "animation", times: times, channels: s.animated}
	for _, sk := range s.us.Skeletons {
		an, jn := sk.Anim, s.joints[sk]
		if an == nil || an.Local == nil || jn == nil || len(an.Local) != len(times) {
			continue
		}
		for k, j := range an.Joints {
			if j < 0 {
				continue
			}
			ch := ixChannel{node: jn[j]}
			for _, row := range an.Local {
				ch.matrices = append(ch.matrices, row[k])
			}
			c.channels = append(c.channels, ch)
		}
	}
	for _, mo := range s.morphs {
		an := mo.skel.Anim
		if len(an.Weights) != len(times) {
			continue
		}
		w := ixWeights{morph: mo.morph}
		for _, row := range an.Weights {
			key := make([]float64, len(mo.tokens))
			for i, tok := range mo.tokens {
				if k := slices.Index(an.BlendShapes, tok); k >= 0 && k < len(row) {
					key[i] = row[k]
				}
			}
			w.values = append(w.values, key)
		}
		c.weights = append(c.weights, w)
	}
	return c
}
