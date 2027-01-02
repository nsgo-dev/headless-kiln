package sceneassembly

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairguide"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonmaterial"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AutoRig fits the o.Template skeleton to the visible meshes of sc, a built model whose object is root, and binds them to it with weights by geodesic voxel binding (see package autorig). It bakes every visible mesh into world space, turns the meshes to stand along +Y facing +Z when o.Up or o.Front say otherwise, adds one joint per bone of the template under the object's node, named as autorig names it (a humanoid's for its anim3d role), at its head with unit scale, and skins every visible part to them, the inverse bind matrices inverting the joints' rest world matrices. A model with a skin already is refused with ErrAlreadySkinned.
func AutoRig(sc *sceneclothedit1.Scene, root string, o sceneautorig.AutoRigOptions) (sceneautorig.AutoRigReport, error) {
	var rep sceneautorig.AutoRigReport
	r, err := sceneautorig.RigTurn(o.Up, o.Front)
	if err != nil {
		return rep, err
	}
	identity := r == [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	template := o.Template
	if template == "" {
		template = autorig.TemplateHumanoid
	}
	segments := o.Segments
	if segments == 0 {
		segments = autorig.DefaultSegments
	}
	bones := autorig.TemplateBonesN(template, segments)
	if bones == nil {
		return rep, fmt.Errorf("auto-rig: template %q is not %s", o.Template, strings.Join(autorig.Templates, ", "))
	}
	if sc == nil || sc.Built == nil || sc.Built.Objects[root] == nil {
		return rep, fmt.Errorf("auto-rig: no object %q", root)
	}
	b := sc.Built
	var draws []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if d.Skin != nil {
			return rep, sceneautorig.ErrAlreadySkinned
		}
		for pi := range d.Parts {
			if d.Parts[pi].Skin != nil {
				return rep, sceneautorig.ErrAlreadySkinned
			}
		}
		if !identity && len(d.MorphTargetNames()) > 0 {
			return rep, fmt.Errorf("auto-rig: %s has morph targets, which turning the mesh to stand along +Y facing +Z would leave behind; export it standing along +Y facing +Z", d.Node.Name)
		}
		draws = append(draws, d)
	}
	if len(draws) == 0 {
		return rep, errors.New("auto-rig: the model has no visible mesh")
	}
	taken := map[string]bool{}
	b.Objects[root].Walk(func(n *scene3d.Node) bool {
		taken[n.Name] = true
		return true
	})
	clash := func(names []string) error {
		for _, n := range names {
			if taken[n] {
				return fmt.Errorf("auto-rig: the model already has a node named %s, which a joint takes; rename the node", n)
			}
		}
		return nil
	}
	var names []string
	for _, hb := range bones {
		names = append(names, hb.Name)
	}
	if err := clash(names); err != nil {
		return rep, err
	}

	// The toon parts' names, read before the parts are rewritten below.
	toon := scenetoonmaterial.PartToonLooks(b, nil)
	mm := &scenemesh.MeshMutator{Next: 1}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.Next = max(mm.Next, d.Parts[pi].MeshID+1)
		}
	}
	if err := scenemesh.BakeRigidWorldTransforms(b, mm, "rig"); err != nil {
		return rep, err
	}
	scenemesh.ResetAncestors(b)
	rep.Turned = !identity

	// Gather every visible part, turned, into one mesh for the fit, marking the bare skin of the parts kiln mesh -toon names so, which the hair chains leave to the body.
	var mesh autorig.Mesh
	var bareSkin []bool
	// hair are the vertices, from and to, of each part named hair.
	var hair [][2]int
	anySkin := false
	type span struct {
		d      *scenemodel.Drawable
		pi, at int
	}
	var spans []span
	// coats are the parts of fur, which take the weights of the surface under them rather than a fit of their own.
	var coats []*scenemodel.Part
	for _, d := range draws {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) > 0 && (len(rep.DroppedLODs) == 0 || rep.DroppedLODs[len(rep.DroppedLODs)-1] != d.Node.Name) {
				rep.DroppedLODs = append(rep.DroppedLODs, d.Node.Name)
			}
			if !identity {
				m := scenecore2.CloneMesh(p.Mesh)
				for v := range m.Positions {
					m.Positions[v] = sceneautorig.TurnVec3(r, m.Positions[v])
				}
				for v := range m.Normals {
					m.Normals[v] = sceneautorig.TurnVec3(r, m.Normals[v])
				}
				for v, t := range m.Tangents {
					xyz := sceneautorig.TurnVec3(r, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
					m.Tangents[v] = math3d.Vec4{X: xyz.X, Y: xyz.Y, Z: xyz.Z, W: t.W}
				}
				if err := mm.Set(d, pi, m, p.VertexColors, nil, "rig"); err != nil {
					return rep, err
				}
			}
			if furcoat.Shells(p) > 0 {
				coats = append(coats, p)
				continue
			}
			at := len(mesh.Positions)
			spans = append(spans, span{d, pi, at})
			tm, ok := toon[p.MaterialID]
			bare := ok && scenefbx.ToonSkinMaterial(tm.Name)
			anySkin = anySkin || bare
			for _, pos := range p.Mesh.Positions {
				mesh.Positions = append(mesh.Positions, [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)})
				bareSkin = append(bareSkin, bare)
			}
			if hairguide.Named(d.Node.Name) || hairguide.Named(p.SourceMaterialName()) {
				hair = append(hair, [2]int{at, len(mesh.Positions)})
			}
			idx := p.Mesh.Indices
			n := len(p.Mesh.Positions)
			if len(idx) == 0 {
				for t := 0; t+2 < n; t += 3 {
					mesh.Triangles = append(mesh.Triangles, [3]int32{int32(at + t), int32(at + t + 1), int32(at + t + 2)})
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				if int(idx[t]) < n && int(idx[t+1]) < n && int(idx[t+2]) < n {
					mesh.Triangles = append(mesh.Triangles, [3]int32{int32(at) + int32(idx[t]), int32(at) + int32(idx[t+1]), int32(at) + int32(idx[t+2])})
				}
			}
		}
	}
	var named []bool
	if len(hair) > 0 {
		named = make([]bool, len(mesh.Positions))
		for _, h := range hair {
			for v := h[0]; v < h[1]; v++ {
				named[v] = true
			}
		}
	}
	over := map[string][3]float64{}
	for name, p := range o.Landmarks {
		over[name] = sceneautorig.Turn(r, p)
	}
	// The joints a sculpt knows of its legs are a quadruped's or a bird's, and one the caller places comes before them.
	if template == autorig.TemplateQuadruped || template == autorig.TemplateBird {
		for name, p := range o.PartNames.JointsIn(mesh, func(p [3]float64) [3]float64 { return sceneautorig.Turn(r, p) }) {
			name, bird := strings.CutPrefix(name, scenelay.BirdJoint)
			if _, ok := over[name]; !ok && bird == (template == autorig.TemplateBird) && slices.Contains(autorig.TemplateLandmarks(template), name) {
				over[name] = p
			}
		}
	}
	if !anySkin {
		bareSkin = nil
	}
	var bind []autorig.Binding
	for _, name := range slices.Sorted(maps.Keys(o.Bind)) {
		if n, err := strconv.Atoi(name); err == nil {
			if n < 1 {
				return rep, fmt.Errorf("auto-rig: no piece %d to bind to %s: pieces are numbered from 1", n, o.Bind[name])
			}
			bind = append(bind, autorig.Binding{Piece: n - 1, Bone: o.Bind[name]})
			continue
		}
		found := false
		for _, sp := range spans {
			if name == sp.d.Node.Name || name == sp.d.Parts[sp.pi].SourceMaterialName() {
				bind = append(bind, autorig.Binding{Piece: -1, From: sp.at, To: sp.at + len(sp.d.Parts[sp.pi].Mesh.Positions), Bone: o.Bind[name]})
				found = true
			}
		}
		if !found {
			return rep, fmt.Errorf("auto-rig: no piece, node or material %q to bind to %s", name, o.Bind[name])
		}
	}
	// What the sculpt calls its solids says more than the nodes and materials of a model from elsewhere do.
	partNames := o.PartNames.In(mesh, func(p [3]float64) [3]float64 { return sceneautorig.Turn(r, p) })
	for _, sp := range spans {
		p := &sp.d.Parts[sp.pi]
		to := sp.at + len(p.Mesh.Positions)
		partNames = append(partNames, autorig.PartName{Name: sp.d.Node.Name, From: sp.at, To: to}, autorig.PartName{Name: p.SourceMaterialName(), From: sp.at, To: to})
	}
	// Chains nobody asked for give way to nodes that have their names.
	autoSkirt := o.AutoSkirt
	for n := range taken {
		var chain int
		var joint string
		if got, _ := fmt.Sscanf(n, "Skirt%d_%s", &chain, &joint); got == 2 {
			autoSkirt = false
		}
	}
	fitted := autorig.Fit
	if o.LooseHair {
		fitted = autorig.FitHaired
	}
	fit, err := fitted(template, mesh, autorig.Options{Resolution: o.Resolution, Segments: o.Segments, Landmarks: over, Chains: o.Chains, AutoSkirt: autoSkirt, Fingers: o.Fingers, CompactSkirt: o.CompactSkirt, CompactHair: o.CompactHair, Hair: named, Skin: bareSkin, Rigid: o.Rigid, Bind: bind, Names: partNames, Store: o.Store})
	if err != nil {
		return rep, err
	}
	names = names[:0]
	for _, ch := range fit.Chains {
		names = append(names, ch.Joints...)
		if ch.Helper != "" {
			names = append(names, ch.Helper)
		}
		rep.Chains = append(rep.Chains, sceneautorig.AutoRigChain{Kind: ch.Kind, Joints: ch.Joints, Helper: ch.Helper})
	}
	// The bones the mesh called for beyond the template's, a pair of wings'.
	for _, bn := range fit.Bones[len(bones):] {
		if !slices.Contains(names, bn.Name) {
			names = append(names, bn.Name)
		}
	}
	if err := clash(names); err != nil {
		return rep, err
	}
	rep.LooseHair = fit.LooseHair
	rep.VoxelSize, rep.OpenSurface, rep.FallbackVertices, rep.Warnings = scenecore2.R4(fit.VoxelSize), fit.Open, fit.FallbackVertices, fit.Warnings
	rep.Vertices = len(mesh.Positions)
	for _, l := range fit.Landmarks {
		rep.Landmarks = append(rep.Landmarks, sceneautorig.AutoRigLandmark{Name: l.Name, Pos: scenescatter.InternalVec(scenesculpt.Vec3f(l.Pos)), Source: l.Source})
	}

	// One joint per bone, as SkinSculpt adds them: at the bone's head, with unit scale and the identity or along-bone rest rotation.
	parent := b.Objects[root]
	joints := make([]*scene3d.Node, len(fit.Bones))
	world := make([]math3d.Vec3, len(fit.Bones))
	rest := make([]math3d.Quat, len(fit.Bones))
	for i, bn := range fit.Bones {
		world[i] = scenesculpt.Vec3f(bn.Head)
		rest[i] = math3d.QuatIdentity()
		if o.OrientBone {
			rest[i] = scenesculpt.BoneRestRotation(scenesculpt.Vec3f(bn.Tail).Sub(world[i]))
		}
		n := scene3d.NewNode(bn.Name)
		at, local, rot := parent, world[i], rest[i]
		if bn.Parent >= 0 {
			inv := rest[bn.Parent].Conj()
			at, local, rot = joints[bn.Parent], inv.RotateVec3(world[i].Sub(world[bn.Parent])), inv.Mul(rest[i]).Norm()
		}
		n.SetPosition(local)
		n.SetRotation(rot)
		if err := at.AddChild(n); err != nil {
			return rep, err
		}
		joints[i] = n
	}
	ibm := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		m, ok := j.WorldMatrix().Inverse()
		if !ok {
			return rep, errors.New("auto-rig: a joint's rest matrix is not invertible")
		}
		ibm[i] = m
	}
	skin := &scenemodel.Skin{Name: root, Joints: joints, InverseBind: ibm}
	b.Skins = append(b.Skins, skin)
	for _, d := range draws {
		d.Skin = skin
	}
	rep.Bones = make([]sceneautorig.AutoRigBone, len(fit.Bones))
	for i, bn := range fit.Bones {
		rep.Bones[i] = sceneautorig.AutoRigBone{Name: bn.Name, Head: scenescatter.InternalVec(scenesculpt.Vec3f(bn.Head)), Tail: scenescatter.InternalVec(scenesculpt.Vec3f(bn.Tail))}
		if bn.Parent >= 0 {
			rep.Bones[i].Parent = fit.Bones[bn.Parent].Name
		}
	}
	for _, pr := range fit.Props {
		rep.Props = append(rep.Props, sceneautorig.AutoRigProp{Bone: fit.Bones[pr.Bone].Name, Vertices: pr.Vertices, Min: scenescatter.InternalVec(scenesculpt.Vec3f(pr.Min)), Max: scenescatter.InternalVec(scenesculpt.Vec3f(pr.Max))})
	}
	rep.Jointed = fit.Jointed
	for i, pc := range fit.Pieces {
		rp := sceneautorig.AutoRigPiece{Piece: i + 1, Vertices: len(pc.Vertices), Min: scenescatter.InternalVec(scenesculpt.Vec3f(pc.Min)), Max: scenescatter.InternalVec(scenesculpt.Vec3f(pc.Max))}
		rp.Name = pc.Name
		for _, sp := range spans {
			if int(pc.Vertices[0]) >= sp.at {
				rp.Node = sp.d.Node.Name
			}
		}
		for _, bn := range pc.Bones {
			rp.Bones = append(rp.Bones, fit.Bones[bn].Name)
		}
		rep.Pieces = append(rep.Pieces, rp)
	}
	for _, sp := range spans {
		p := &sp.d.Parts[sp.pi]
		n := len(p.Mesh.Positions)
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
		for v := range n {
			in := fit.Influences[sp.at+v]
			ps.Joints[v] = in.Joints
			ps.Weights[v] = math3d.Vec4{X: in.Weights[0], Y: in.Weights[1], Z: in.Weights[2], W: in.Weights[3]}
			infl := 0
			for k, w := range in.Weights {
				if w > 0 {
					infl++
					rep.Bones[in.Joints[k]].Vertices++
				}
			}
			rep.MaxInfluences = max(rep.MaxInfluences, infl)
		}
		p.Skin = ps
		p.LODs = nil
	}
	for _, p := range coats {
		furcoat.Follow(p, draws)
		p.LODs = nil
	}
	return rep, nil
}
