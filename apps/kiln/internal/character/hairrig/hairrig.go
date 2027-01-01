// Package hairrig gives a rigged figure's long hair joints to swing by: it lays guides down the hair of a .glb (see hairguide), makes each a chain of joints under the head, hands the hair's vertices to them and writes the springs and colliders that go with them.
package hairrig

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairguide"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Options steers Add.
type Options struct {
	// Map maps the humanoid roles to the rig's joints, nil to go by their names.
	Map *anim3d.BoneMap
	// Long adds joints only to hair that reaches the shoulders.
	Long bool
	// Compact lays at most four guides of three segments.
	Compact bool
	// AlongBones turns each joint's +Y along its segment and its +Z to the front, as kiln rig -orient bone does, where the joints are otherwise turned as the head is.
	AlongBones bool
	// Influences is the most joints a vertex may follow, 0 for four.
	Influences int
}

// Chain is one guide's joints, from the root, a child of the head, to the tip, which only marks where the last segment ends.
type Chain struct {
	Joints []string
	// At are the joints' places at rest in the model's space and Vertices how many vertices each holds.
	At       [][3]float64
	Vertices []int
}

// Report is what Add added.
type Report struct {
	Chains []Chain
	// Vertices is how many vertices follow the chains or hang above them on the head.
	Vertices int
	// Head is the joint the chains hang off and Influences the most joints a vertex of the hair follows.
	Head       string
	Influences int
	// Setup is the VRMC_springBone extension written.
	Setup json.RawMessage
}

var (
	// ErrNoHair is Add's error for a figure on which no hair hangs that can be told from the body.
	ErrNoHair = errors.New("no hair hangs from the head as locks of its own or a part named hair")
	// ErrHasJoints is Add's error for hair that follows joints of its own already.
	ErrHasJoints = errors.New("the hair follows joints of its own already")
	// ErrHasSetup is Add's error for a model with springs on joints kiln did not name, whose setup it would have to replace.
	ErrHasSetup = errors.New("the model has a spring setup of its own, which stays as it is")
)

// vertex is one vertex of the figure's skin: where in the file it is, the joint that holds it most and whether its part is named hair.
type vertex struct {
	mesh, prim, index int
	joint             int
}

// Add adds the chains to the figure glb holds, which stands along +Y facing +Z, and returns the file with them.
func Add(glb []byte, o Options) ([]byte, *Report, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	m := o.Map
	if m == nil {
		m = animcore.InferredBoneMap(doc, rig)
	}
	rp := animclipedit.NewRigPose(rig)
	role := map[int]string{}
	body := hairguide.Body{Joints: map[string]hairguide.Vec{}, Skin: map[string][]hairguide.Vec{}}
	for _, r := range anim3d.HumanoidBones {
		if j, ok := rig.BoneIndex(m.Bones[r]); ok && m.Bones[r] != "" {
			role[j] = r
			body.Joints[r] = vec(rp.RestG[j].Pos)
		}
	}
	head, ok := rig.BoneIndex(m.Bones["Head"])
	if !ok || m.Bones["Head"] == "" {
		return nil, nil, errors.New("hair: the rig has no head joint; name it with -map")
	}
	swung := map[int]bool{}
	for _, c := range animbvh.RigChains(rig) {
		if c.Hair() {
			return nil, nil, ErrHasJoints
		}
		for _, j := range c.Joints {
			swung[j] = true
		}
	}
	if doc.Extensions[gltf.ExtVRMCSpringBone] != nil {
		sb, err := doc.SpringBone()
		if err != nil {
			return nil, nil, fmt.Errorf("hair: %w", err)
		}
		for _, sp := range sb.Springs {
			if slices.ContainsFunc(sp.Joints, func(j gltf.VRMCSpringJoint) bool { return !swung[j.Node] }) {
				return nil, nil, ErrHasSetup
			}
		}
	}
	mesh, verts, err := skinMesh(doc, rp)
	if err != nil {
		return nil, nil, err
	}
	// of is the role of joint j, or that of the joint it hangs off where it has none, as a twist joint's.
	of := func(j int) string {
		for ; j >= 0; j = rp.Parents[j] {
			if r := role[j]; r != "" {
				return r
			}
		}
		return ""
	}
	sk := hairguide.Skull{Pivot: body.Joints["Head"], Top: math.Inf(-1), Ground: math.Inf(1), Hips: body.Joints["Hips"][1]}
	for v, p := range mesh.Pos {
		sk.Ground = min(sk.Ground, p[1])
		if of(verts[v].joint) == "Head" {
			sk.Top = max(sk.Top, p[1])
		}
	}
	if sk.Top <= sk.Pivot[1] {
		return nil, nil, ErrNoHair
	}
	hair := hairguide.Find(*mesh, sk)
	if hair == nil || o.Long && !hair.Long {
		return nil, nil, ErrNoHair
	}
	own := 0
	isHair := make([]bool, len(mesh.Pos))
	for _, v := range hair.Verts {
		isHair[v] = true
		if role[verts[v].joint] == "" && rp.Parents[verts[v].joint] >= 0 {
			own++
		}
	}
	if 2*own > len(hair.Verts) {
		return nil, nil, ErrHasJoints
	}
	for v, p := range mesh.Pos {
		if r := of(verts[v].joint); r != "" && !isHair[v] {
			body.Skin[r] = append(body.Skin[r], p)
		}
	}
	most, segments := hairguide.MostGuides, hairguide.MostSegments
	if o.Compact {
		most, segments = 4, 3
	}
	lay := hairguide.Lay(*mesh, hair, sk, most, segments)
	low := sk.Pivot[1]
	for _, g := range lay.Guides {
		for _, p := range g.Points {
			low = min(low, p[1])
		}
	}
	caps := hairguide.Capsules(body, sk, lay.Guides, low)
	lay.Thicken(*mesh, hair, sk, caps)

	rep := &Report{Vertices: len(hair.Verts), Head: m.Bones["Head"]}
	setup := animbvh.SpringSetupOptions{FaceLocks: []string{}, Thick: map[string][]float64{}}
	for _, c := range caps {
		setup.HairColliders = append(setup.HairColliders, animbvh.ExplicitCollider{Bone: c.Bone, A: c.A, B: c.B, Radius: c.Radius})
	}
	// Joints of a guide hang in a row under the head, turned as it is. Guides side by side have numbers in a row and a number is left out at a parting, which is how the springs know which hold together.
	var joints []scenecore1.NewJoint
	first := make([]int, len(lay.Guides))
	number := 0
	for g, gd := range lay.Guides {
		number++
		if g > 0 && gd.Strand != lay.Guides[g-1].Strand {
			number++
		}
		name := fmt.Sprintf("Hair%d", number)
		first[g] = len(joints)
		ch := Chain{Vertices: make([]int, len(gd.Points))}
		parent := rp.RestG[head]
		at := head
		for k, p := range gd.Points {
			joint := fmt.Sprintf("%s_%d", name, k)
			if slices.ContainsFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == joint }) {
				return nil, nil, fmt.Errorf("%w: a node is named %s", ErrHasJoints, joint)
			}
			pos := math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
			local := math3d.TransformIdentity()
			if o.AlongBones {
				from, to := gd.Points[max(k-1, 0)], gd.Points[max(k, 1)]
				if k+1 < len(gd.Points) {
					from, to = p, gd.Points[k+1]
				}
				local.Rot = parent.Rot.Inverse().Mul(scenesculpt.BoneRestRotation(scenesculpt.Vec3f(to).Sub(scenesculpt.Vec3f(from)))).Norm()
			}
			local.Pos = parent.Inverse().TransformPoint(pos)
			joints = append(joints, scenecore1.NewJoint{Name: joint, Parent: at, Local: local})
			parent = parent.Mul(local)
			at = len(doc.Nodes) + len(joints) - 1
			ch.Joints, ch.At = append(ch.Joints, joint), append(ch.At, p)
		}
		rep.Chains = append(rep.Chains, ch)
		setup.Thick[name] = gd.Thick
		if math.Abs(gd.Angle) < 80*math.Pi/180 {
			setup.FaceLocks = append(setup.FaceLocks, name)
		}
	}
	out, err := scenecore8.AddJoints(glb, joints)
	if err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	if out, err = reweigh(out, doc, head, first, lay, verts, rep, o); err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	fitted, err := modelfile.Load(out, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	if rep.Setup, err = animbvh.SpringSetup(fitted, m, setup); err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	if out, err = scenecore4.SetGLBExtension(out, gltf.ExtVRMCSpringBone, rep.Setup); err != nil {
		return nil, nil, fmt.Errorf("hair: %w", err)
	}
	return out, rep, nil
}

func vec(v math3d.Vec3) hairguide.Vec {
	return hairguide.Vec{float64(v.X), float64(v.Y), float64(v.Z)}
}

// skinMesh gathers the skinned meshes of doc as they stand at rest, and what each vertex is in the file.
func skinMesh(doc *gltf.Document, rp *animclipedit.RigPose) (*hairguide.Mesh, []vertex, error) {
	mesh := &hairguide.Mesh{}
	var verts []vertex
	var named []bool
	any := false
	seen := map[int]bool{}
	for ni := range doc.Nodes {
		node := &doc.Nodes[ni]
		if node.Skin < 0 || node.Skin >= len(doc.Skins) || node.Mesh < 0 || node.Mesh >= len(doc.Meshes) || seen[node.Mesh] {
			continue
		}
		seen[node.Mesh] = true
		skin := &doc.Skins[node.Skin]
		if len(skin.InverseBindMatrices) != len(skin.Joints) {
			return nil, nil, errors.New("hair: a skin has no inverse bind matrices")
		}
		mats := make([]math3d.Mat4, len(skin.Joints))
		for k, n := range skin.Joints {
			mats[k] = rp.RestG[n].ToMat4().Mul(skin.InverseBindMatrices[k])
		}
		for pi := range doc.Meshes[node.Mesh].Primitives {
			prim := &doc.Meshes[node.Mesh].Primitives[pi]
			if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
				continue
			}
			hair := hairguide.Named(node.Name) || hairguide.Named(doc.Meshes[node.Mesh].Name)
			if prim.Material >= 0 && prim.Material < len(doc.Materials) {
				hair = hair || hairguide.Named(doc.Materials[prim.Material].Name)
			}
			any = any || hair
			at := int32(len(mesh.Pos))
			for v, p := range prim.Positions {
				js, ws := prim.Joints0[v], prim.Weights0[v]
				w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				var pos math3d.Vec3
				best := 0
				for c := range 4 {
					if w[c] > 0 && int(js[c]) < len(mats) {
						pos = pos.Add(mats[js[c]].TransformPoint(p).Scale(w[c]))
					}
					if w[c] > w[best] {
						best = c
					}
				}
				if int(js[best]) >= len(skin.Joints) {
					return nil, nil, errors.New("hair: a vertex follows a joint its skin lacks")
				}
				mesh.Pos = append(mesh.Pos, vec(pos))
				verts = append(verts, vertex{node.Mesh, pi, v, skin.Joints[js[best]]})
				named = append(named, hair)
			}
			n := int32(len(prim.Positions))
			if len(prim.Indices) == 0 {
				for t := int32(0); t+2 < n; t += 3 {
					mesh.Tris = append(mesh.Tris, [3]int32{at + t, at + t + 1, at + t + 2})
				}
			}
			for t := 0; t+2 < len(prim.Indices); t += 3 {
				a, b, c := int32(prim.Indices[t]), int32(prim.Indices[t+1]), int32(prim.Indices[t+2])
				if a < n && b < n && c < n {
					mesh.Tris = append(mesh.Tris, [3]int32{at + a, at + b, at + c})
				}
			}
		}
	}
	if len(mesh.Pos) == 0 {
		return nil, nil, errors.New("hair: the model has no skin")
	}
	if any {
		mesh.Named = named
	}
	return mesh, verts, nil
}

// reweigh hands the hair's vertices to the head and the joints added to glb after every node of doc, guide g's from first[g] on, and counts them in rep.
func reweigh(glb []byte, doc *gltf.Document, head int, first []int, lay *hairguide.Layout, verts []vertex, rep *Report, o Options) ([]byte, error) {
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, err
	}
	// slot is the place of node n among the joints of the skin that mesh mi has.
	skinOf := map[int]int{}
	for ni := range doc.Nodes {
		if n := &doc.Nodes[ni]; n.Skin >= 0 && n.Mesh >= 0 {
			if _, ok := skinOf[n.Mesh]; !ok {
				skinOf[n.Mesh] = n.Skin
			}
		}
	}
	slots := map[int]map[int]int{}
	for _, si := range skinOf {
		if slots[si] == nil {
			slots[si] = map[int]int{}
			for k, n := range ed.SkinJoints(si) {
				slots[si][n] = k
			}
		}
	}
	type key struct{ mesh, prim int }
	byPrim := map[key][]int{}
	var prims []key
	for i, v := range lay.Verts {
		k := key{verts[v].mesh, verts[v].prim}
		if byPrim[k] == nil {
			prims = append(prims, k)
		}
		byPrim[k] = append(byPrim[k], i)
	}
	for _, k := range prims {
		slot := slots[skinOf[k.mesh]]
		var list []map[string]json.RawMessage
		if err := json.Unmarshal(ed.Meshes[k.mesh]["primitives"], &list); err != nil {
			return nil, err
		}
		attrs := map[string]int{}
		if err := json.Unmarshal(list[k.prim]["attributes"], &attrs); err != nil {
			return nil, err
		}
		js, _, err := ed.ReadJointsAccessor(attrs["JOINTS_0"])
		if err != nil {
			return nil, err
		}
		ws, err := ed.ReadWeightsAccessor(attrs["WEIGHTS_0"])
		if err != nil {
			return nil, err
		}
		for _, i := range byPrim[k] {
			most := len(lay.Influences[i])
			if o.Influences > 0 {
				most = min(most, o.Influences)
			}
			rep.Influences = max(rep.Influences, most)
			v := verts[lay.Verts[i]].index
			var j4 [4]uint16
			var w4 [4]float32
			all, sum := 0.0, float32(0)
			for _, in := range lay.Influences[i][:most] {
				all += in.Weight
			}
			for c, in := range lay.Influences[i][:most] {
				n := head
				if in.Guide >= 0 {
					n = len(doc.Nodes) + first[in.Guide] + in.Joint
					rep.Chains[in.Guide].Vertices[in.Joint]++
				}
				at, ok := slot[n]
				if !ok {
					return nil, fmt.Errorf("the skin of mesh %d lacks the head", k.mesh)
				}
				j4[c] = uint16(at)
				if c > 0 {
					w4[c] = float32(in.Weight / all)
					sum += w4[c]
				}
			}
			w4[0] = 1 - sum
			js[v], ws[v] = j4, math3d.Vec4{X: w4[0], Y: w4[1], Z: w4[2], W: w4[3]}
		}
		if !ed.OverwriteSkinAccessors(attrs["JOINTS_0"], attrs["WEIGHTS_0"], js, ws) {
			attrs["JOINTS_0"], attrs["WEIGHTS_0"] = ed.WriteJointsAccessor(js, true), ed.WriteWeightsAccessor(ws)
			// More than four influences a vertex were the body's; the hair has none.
			delete(attrs, "JOINTS_1")
			delete(attrs, "WEIGHTS_1")
			if list[k.prim]["attributes"], err = json.Marshal(attrs); err != nil {
				return nil, err
			}
			if ed.Meshes[k.mesh]["primitives"], err = json.Marshal(list); err != nil {
				return nil, err
			}
		}
	}
	return ed.Pack()
}
