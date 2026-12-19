package sceneface

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// addBodyJoints gives skin the skeleton's joints it lacks, at their rest places with the world rotation of their parents' rest, bound so the body lies at rest where it was built: UpperChest goes between the chest and the neck and shoulders, the fingers under the hands and the toes under the feet. It returns each skeleton joint's index in the skin and how many it added.
func AddBodyJoints(skin *scenemodel.Skin, joints []basebody.Joint, compact bool) ([]uint16, int, error) {
	byName := map[string]int{}
	for i, j := range skin.Joints {
		if j != nil {
			byName[j.Name] = i
		}
	}
	for len(skin.InverseBind) < len(skin.Joints) {
		skin.InverseBind = append(skin.InverseBind, math3d.Mat4Identity())
	}
	out := make([]uint16, len(joints))
	added := 0
	for i, j := range joints {
		if at, ok := byName[j.Name]; ok {
			out[i] = uint16(at)
			continue
		}
		if j.Parent < 0 {
			return nil, 0, fmt.Errorf("template body: the rig has no %s joint", j.Name)
		}
		if compact && (strings.HasSuffix(j.Name, "Intermediate") || strings.HasSuffix(j.Name, "Distal") || strings.HasSuffix(j.Name, "ThumbProximal")) {
			out[i] = out[j.Parent]
			continue
		}
		parent := skin.Joints[out[j.Parent]]
		inv, ok := parent.WorldMatrix().Inverse()
		if !ok {
			return nil, 0, fmt.Errorf("template body: the %s joint's transform is singular", parent.Name)
		}
		n := scene3d.NewNode(j.Name)
		n.SetPosition(inv.TransformPoint(scenecore1.V32(j.Pos)))
		if err := parent.AddChild(n); err != nil {
			return nil, 0, err
		}
		// UpperChest takes the chest's children above it: the neck and the shoulders.
		if j.Name == "UpperChest" {
			for _, c := range slices.Clone(parent.Children()) {
				if c != n && (c.Name == "Neck" || c.Name == "LeftShoulder" || c.Name == "RightShoulder") {
					if err := c.SetParent(n, true); err != nil {
						return nil, 0, err
					}
				}
			}
		}
		m, ok := n.WorldMatrix().Inverse()
		if !ok {
			return nil, 0, fmt.Errorf("template body: the %s joint's transform is singular", j.Name)
		}
		if len(skin.Joints) >= math.MaxUint16 {
			return nil, 0, errors.New("template body: too many joints")
		}
		skin.Joints = append(skin.Joints, n)
		skin.InverseBind = append(skin.InverseBind, m)
		if len(skin.JointNodes) > 0 {
			skin.JointNodes = append(skin.JointNodes, -1)
		}
		out[i] = uint16(len(skin.Joints) - 1)
		byName[j.Name] = int(out[i])
		added++
	}
	return out, added, nil
}

// addBodyDrawable adds the body, less its covered quads, as a drawable beside host's, skinned to host's skin, in a flat skin material with the look of the model's skin, mat.
func AddBodyDrawable(b *scenemodel.Built, host *scenemodel.Drawable, body *basebody.Body, infl []basebody.Influence, jointOf []uint16, covered []bool, mat scenemodel.Material, col [3]float64) error {
	parent := host.Node.Parent()
	if parent == nil {
		parent = host.Node
	}
	node := scene3d.NewNode(scenecore3.BodyName)
	if err := parent.AddChild(node); err != nil {
		return err
	}
	inv, ok := node.WorldMatrix().Inverse()
	if !ok {
		return errors.New("template body: the body's node is singular")
	}
	used := make([]int, len(body.Pos))
	for i := range used {
		used[i] = -1
	}
	var mesh render3d.Mesh
	ps := &scenemodel.PartSkin{}
	vert := func(v int) uint32 {
		if used[v] < 0 {
			used[v] = len(mesh.Positions)
			mesh.Positions = append(mesh.Positions, inv.TransformPoint(scenecore1.V32(body.Pos[v])))
			n, _ := scenecore3.NormalToWorld(inv, scenecore1.V32(body.Nrm[v]))
			mesh.Normals = append(mesh.Normals, n)
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(body.UV[v][0]), Y: float32(body.UV[v][1])})
			var j [4]uint16
			var w [4]float32
			for k := range 4 {
				if infl[v].Weights[k] > 0 {
					j[k], w[k] = jointOf[infl[v].Joints[k]], float32(infl[v].Weights[k])
				}
			}
			ps.Joints = append(ps.Joints, j)
			ps.Weights = append(ps.Weights, math3d.Vec4{X: w[0], Y: w[1], Z: w[2], W: w[3]})
		}
		return uint32(used[v])
	}
	for qi, q := range body.Quads {
		if covered[qi] {
			continue
		}
		var tri [][3]int
		if scenecore4.Vec3Len(scenecore3.Sub3(body.Pos[q[0]], body.Pos[q[2]])) <= scenecore4.Vec3Len(scenecore3.Sub3(body.Pos[q[1]], body.Pos[q[3]])) {
			tri = [][3]int{{q[0], q[1], q[2]}, {q[0], q[2], q[3]}}
		} else {
			tri = [][3]int{{q[0], q[1], q[3]}, {q[1], q[2], q[3]}}
		}
		for _, t := range tri {
			mesh.Indices = append(mesh.Indices, vert(t[0]), vert(t[1]), vert(t[2]))
		}
	}
	if len(mesh.Indices) == 0 {
		return errors.New("template body: the clothing covers the whole body")
	}
	var meshID, matID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			meshID, matID = max(meshID, p.MeshID), max(matID, p.MaterialID)
			for _, l := range p.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	m := mat
	m.Name = scenecore5.BodySkinMaterial
	m.BaseColorTexture = nil
	m.MetallicRoughnessTexture, m.NormalTexture, m.OcclusionTexture = nil, nil, nil
	m.BaseColor = math3d.Vec4{X: float32(scenecore1.SrgbToLinear(col[0])), Y: float32(scenecore1.SrgbToLinear(col[1])), Z: float32(scenecore1.SrgbToLinear(col[2])), W: 1}
	if mat.Shading == scenemodel.MaterialToon {
		l := scenefbx.ToonLookOfMaterial(mat)
		l.Part = "skin"
		l.Apply(&m)
	}
	dd := &scenemodel.Drawable{Node: node, Object: host.Object, Skin: host.Skin}
	dd.Parts = append(dd.Parts, scenemodel.Part{Mesh: mesh, MeshID: meshID + 1, MaterialID: matID + 1, Skin: ps, Material: m})
	b.Drawables = append(b.Drawables, dd)
	b.Meshes++
	b.Materials++
	return nil
}
