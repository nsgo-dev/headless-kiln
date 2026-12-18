package scene

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
)

// AutoRigOptions steer AutoRig.
type AutoRigOptions struct {
	// Template is the skeleton to fit, one of autorig.Templates; empty means humanoid.
	Template string
	// Up and Front are the axes the character stands along and faces in the loaded model: +x, -x, +y, -y, +z or -z; empty means +y and +z.
	Up, Front string
	// Resolution is the voxel count along the character's height (a creature template's longest extent); 0 means autorig.DefaultResolution.
	Resolution int
	// Segments is a serpent's spine bone count; 0 means autorig.DefaultSegments.
	Segments int
	// Landmarks place autorig landmarks by name, in the loaded model's frame.
	Landmarks map[string][3]float64
	// OrientBone gives each joint the rest frame boneRestRotation turns along its bone, instead of the world axes.
	OrientBone bool
	// Chains asks a humanoid for secondary chains of the autorig.ChainKinds named.
	Chains []string
	// CompactSkirt fits only the four diagonal skirt sectors.
	CompactSkirt bool
	// CompactHair omits the two cheek chains and the extra crown lock.
	CompactHair bool
}

// AutoRigChain is one secondary chain AutoRig added, for a spring track to swing from its root joint to its tip joint. Helper is a skirt chain's root's parent, a joint under Hips at the root's place that no spring turns, which kiln clip keys to make the skirt follow the thighs.
type AutoRigChain struct {
	Kind   string   `json:"kind"`
	Joints []string `json:"joints"`
	Helper string   `json:"helper,omitempty"`
}

// AutoRigBone is one joint AutoRig added, in the output's frame.
type AutoRigBone struct {
	Name   string `json:"name"`
	Parent string `json:"parent,omitempty"`
	Head   Vec    `json:"head"`
	Tail   Vec    `json:"tail"`
	// Vertices counts the vertices the bone weighs above zero.
	Vertices int `json:"vertices"`
	// Color is the bone's "#rrggbb" in a skin weight preview, when one was drawn.
	Color string `json:"color,omitempty"`
}

// AutoRigLandmark is one landmark of the fit, in the output's frame.
type AutoRigLandmark struct {
	Name   string `json:"name"`
	Pos    Vec    `json:"pos"`
	Source string `json:"source"`
}

// AutoRigProp is a rigid part a hand holds, such as a weapon fused into the mesh, that AutoRig bound wholly to the hand's joint so it moves without bending; Min and Max bound its vertices in the output's frame.
type AutoRigProp struct {
	Bone     string `json:"bone"`
	Vertices int    `json:"vertices"`
	Min      Vec    `json:"min"`
	Max      Vec    `json:"max"`
}

// AutoRigReport says how AutoRig rigged a model.
type AutoRigReport struct {
	// Turned reports that the meshes were turned to stand along +Y facing +Z.
	Turned    bool              `json:"turned,omitempty"`
	Bones     []AutoRigBone     `json:"bones"`
	Landmarks []AutoRigLandmark `json:"landmarks"`
	// VoxelSize is the voxel edge in metres the fit and the weights worked at.
	VoxelSize float64 `json:"voxelSize"`
	// OpenSurface reports that the mesh has a hole its inside leaks through, so the inside was taken as what the surface hides from most directions.
	OpenSurface bool `json:"openSurface,omitempty"`
	Vertices    int  `json:"vertices"`
	// FallbackVertices counts the vertices on parts no bone passes through, weighted by straight-line distance to the bones.
	FallbackVertices int `json:"fallbackVertices,omitempty"`
	MaxInfluences    int `json:"maxInfluences"`
	// Chains are the secondary chains, root first.
	Chains []AutoRigChain `json:"chains,omitempty"`
	// Props are the rigid parts the hands hold.
	Props []AutoRigProp `json:"props,omitempty"`
	// Warnings are what the fit guessed or doubted.
	Warnings []autorig.Warning `json:"-"`
	// DroppedLODs names the drawables whose coarser LOD levels were dropped, since a skinned part has none.
	DroppedLODs []string `json:"-"`
}

// ErrAlreadySkinned is the error AutoRig returns for a model that already has a skin.
var ErrAlreadySkinned = errors.New("the model is already skinned")

// rigAxes maps an axis name to its unit vector.
var rigAxes = map[string][3]float64{"+x": {1, 0, 0}, "-x": {-1, 0, 0}, "+y": {0, 1, 0}, "-y": {0, -1, 0}, "+z": {0, 0, 1}, "-z": {0, 0, -1}}

// RigTurn returns the rotation from a model standing along up and facing front to one standing along +Y facing +Z, as the rows (left, up, front); left is up × front, the character's own left.
func RigTurn(up, front string) ([3][3]float64, error) {
	if up == "" {
		up = "+y"
	}
	if front == "" {
		front = "+z"
	}
	u, ok := rigAxes[strings.ToLower(up)]
	if !ok {
		return [3][3]float64{}, fmt.Errorf("up axis %q is not +x, -x, +y, -y, +z or -z", up)
	}
	f, ok := rigAxes[strings.ToLower(front)]
	if !ok {
		return [3][3]float64{}, fmt.Errorf("front axis %q is not +x, -x, +y, -y, +z or -z", front)
	}
	if u[0]*f[0]+u[1]*f[1]+u[2]*f[2] != 0 {
		return [3][3]float64{}, fmt.Errorf("up axis %s and front axis %s are not perpendicular", up, front)
	}
	l := [3]float64{u[1]*f[2] - u[2]*f[1], u[2]*f[0] - u[0]*f[2], u[0]*f[1] - u[1]*f[0]}
	return [3][3]float64{l, u, f}, nil
}

func turn(r [3][3]float64, p [3]float64) [3]float64 {
	var out [3]float64
	for a := range 3 {
		out[a] = r[a][0]*p[0] + r[a][1]*p[1] + r[a][2]*p[2]
	}
	return out
}

func turnVec3(r [3][3]float64, v math3d.Vec3) math3d.Vec3 {
	t := turn(r, [3]float64{float64(v.X), float64(v.Y), float64(v.Z)})
	return math3d.Vec3{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2])}
}

// AutoRig fits the o.Template skeleton to the visible meshes of sc, a built model whose object is root, and binds them to it with weights by geodesic voxel binding (see package autorig). It bakes every visible mesh into world space, turns the meshes to stand along +Y facing +Z when o.Up or o.Front say otherwise, adds one joint per bone of the template under the object's node, named as autorig names it (a humanoid's for its anim3d role), at its head with unit scale, and skins every visible part to them, the inverse bind matrices inverting the joints' rest world matrices. A model with a skin already is refused with ErrAlreadySkinned.
func AutoRig(sc *Scene, root string, o AutoRigOptions) (AutoRigReport, error) {
	var rep AutoRigReport
	r, err := RigTurn(o.Up, o.Front)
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
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if d.Skin != nil {
			return rep, ErrAlreadySkinned
		}
		for pi := range d.Parts {
			if d.Parts[pi].Skin != nil {
				return rep, ErrAlreadySkinned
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
	toon := partToonLooks(b, nil)
	mm := &meshMutator{next: 1}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.next = max(mm.next, d.Parts[pi].MeshID+1)
		}
	}
	if err := bakeRigidWorldTransforms(b, mm, "rig"); err != nil {
		return rep, err
	}
	resetAncestors(b)
	rep.Turned = !identity

	// Gather every visible part, turned, into one mesh for the fit, marking the bare skin of the parts kiln mesh -toon names so, which the hair chains leave to the body.
	var mesh autorig.Mesh
	var bareSkin []bool
	anySkin := false
	type span struct {
		d      *scenemodel.Drawable
		pi, at int
	}
	var spans []span
	for _, d := range draws {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) > 0 && (len(rep.DroppedLODs) == 0 || rep.DroppedLODs[len(rep.DroppedLODs)-1] != d.Node.Name) {
				rep.DroppedLODs = append(rep.DroppedLODs, d.Node.Name)
			}
			if !identity {
				m := cloneMesh(p.Mesh)
				for v := range m.Positions {
					m.Positions[v] = turnVec3(r, m.Positions[v])
				}
				for v := range m.Normals {
					m.Normals[v] = turnVec3(r, m.Normals[v])
				}
				for v, t := range m.Tangents {
					xyz := turnVec3(r, math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
					m.Tangents[v] = math3d.Vec4{X: xyz.X, Y: xyz.Y, Z: xyz.Z, W: t.W}
				}
				if err := mm.set(d, pi, m, p.VertexColors, nil, "rig"); err != nil {
					return rep, err
				}
			}
			at := len(mesh.Positions)
			spans = append(spans, span{d, pi, at})
			tm, ok := toon[p.MaterialID]
			bare := ok && toonSkinMaterial(tm.name)
			anySkin = anySkin || bare
			for _, pos := range p.Mesh.Positions {
				mesh.Positions = append(mesh.Positions, [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)})
				bareSkin = append(bareSkin, bare)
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
	over := map[string][3]float64{}
	for name, p := range o.Landmarks {
		over[name] = turn(r, p)
	}
	if !anySkin {
		bareSkin = nil
	}
	fit, err := autorig.Fit(template, mesh, autorig.Options{Resolution: o.Resolution, Segments: o.Segments, Landmarks: over, Chains: o.Chains, CompactSkirt: o.CompactSkirt, CompactHair: o.CompactHair, Skin: bareSkin})
	if err != nil {
		return rep, err
	}
	names = names[:0]
	for _, ch := range fit.Chains {
		names = append(names, ch.Joints...)
		if ch.Helper != "" {
			names = append(names, ch.Helper)
		}
		rep.Chains = append(rep.Chains, AutoRigChain{Kind: ch.Kind, Joints: ch.Joints, Helper: ch.Helper})
	}
	if err := clash(names); err != nil {
		return rep, err
	}
	rep.VoxelSize, rep.OpenSurface, rep.FallbackVertices, rep.Warnings = r4(fit.VoxelSize), fit.Open, fit.FallbackVertices, fit.Warnings
	rep.Vertices = len(mesh.Positions)
	for _, l := range fit.Landmarks {
		rep.Landmarks = append(rep.Landmarks, AutoRigLandmark{Name: l.Name, Pos: vec(vec3f(l.Pos)), Source: l.Source})
	}

	// One joint per bone, as SkinSculpt adds them: at the bone's head, with unit scale and the identity or along-bone rest rotation.
	parent := b.Objects[root]
	joints := make([]*scene3d.Node, len(fit.Bones))
	world := make([]math3d.Vec3, len(fit.Bones))
	rest := make([]math3d.Quat, len(fit.Bones))
	for i, bn := range fit.Bones {
		world[i] = vec3f(bn.Head)
		rest[i] = math3d.QuatIdentity()
		if o.OrientBone {
			rest[i] = boneRestRotation(vec3f(bn.Tail).Sub(world[i]))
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
	rep.Bones = make([]AutoRigBone, len(fit.Bones))
	for i, bn := range fit.Bones {
		rep.Bones[i] = AutoRigBone{Name: bn.Name, Head: vec(vec3f(bn.Head)), Tail: vec(vec3f(bn.Tail))}
		if bn.Parent >= 0 {
			rep.Bones[i].Parent = fit.Bones[bn.Parent].Name
		}
	}
	for _, pr := range fit.Props {
		rep.Props = append(rep.Props, AutoRigProp{Bone: fit.Bones[pr.Bone].Name, Vertices: pr.Vertices, Min: vec(vec3f(pr.Min)), Max: vec(vec3f(pr.Max))})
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
	return rep, nil
}

// toonSkinMaterial reports whether a material is one of the bare-skin parts kiln mesh -toon makes: face or skin, or face-<n> or skin-<n> when it split several source materials.
func toonSkinMaterial(name string) bool {
	base, n, numbered := strings.Cut(name, "-")
	if numbered {
		if _, err := strconv.Atoi(n); err != nil {
			return false
		}
	}
	return base == toonPartNames[toonFace] || base == toonPartNames[toonSkin]
}
