package sceneface

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// addOutfit adds the pieces, and the pieces cut from the model's own clothing, as drawables beside host's, skinned to host's skin: a piece bound to the body takes the body's weights nearest each vertex, a rigid one its bone's alone, the skirt hangs from the rig's skirt chains, and a cut piece keeps the weights it had. cloth is the model's clothing material, whose toon look the pieces take. It reports the rigid vertices and those of them bound to more than one bone.
func AddOutfit(b *scenemodel.Built, host *scenemodel.Drawable, pieces []garment.Piece, cut []sceneassembly.MeshPiece, surf *sceneassembly.BodySurface, cloth scenemodel.Material, rep *scenegarments.OutfitReport, compact bool) error {
	skin := host.Skin
	byName := map[string]uint16{}
	for i, j := range skin.Joints {
		if j != nil {
			byName[j.Name] = uint16(i)
		}
	}
	var blended []scenegarments.BlendPoint
	armJoint := map[uint16]bool{}
	for name, i := range byName {
		for _, k := range []string{"UpperArm", "LowerArm", "Hand", "Thumb", "Index", "Middle", "Ring", "Little"} {
			if strings.Contains(name, k) {
				armJoint[i] = true
			}
		}
	}
	hips, ok := byName["Hips"]
	if !ok {
		return errors.New("template body: the rig has no Hips joint")
	}
	hp := skin.Joints[hips].WorldMatrix().TransformPoint(math3d.Vec3{})
	axis := [2]float64{float64(hp.X), float64(hp.Z)}
	chains := scenegarments.SkirtChains(skin, axis, compact)
	parent := host.Node.Parent()
	if parent == nil {
		parent = host.Node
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
	look := scenegarments.GarmentLook(cloth)
	mats := map[string]uint32{}
	drawables := map[bool]*scenemodel.Drawable{}
	drawable := func(sheer bool) (*scenemodel.Drawable, math3d.Mat4, error) {
		if d, ok := drawables[sheer]; ok {
			inv, _ := d.Node.WorldMatrix().Inverse()
			return d, inv, nil
		}
		name := scenegarments.OutfitName
		if sheer {
			name = scenegarments.OutfitSheerName
		}
		node := scene3d.NewNode(name)
		if err := parent.AddChild(node); err != nil {
			return nil, math3d.Mat4{}, err
		}
		inv, ok := node.WorldMatrix().Inverse()
		if !ok {
			return nil, math3d.Mat4{}, errors.New("template body: the outfit's node is singular")
		}
		d := &scenemodel.Drawable{Node: node, Object: host.Object, Skin: skin}
		drawables[sheer] = d
		b.Drawables = append(b.Drawables, d)
		return d, inv, nil
	}
	for _, pc := range pieces {
		rep.Pieces = append(rep.Pieces, pc.Name)
		for _, pt := range pc.Parts {
			gm := pt.Mesh
			sheer := pt.Material.Alpha < 1
			d, inv, err := drawable(sheer)
			if err != nil {
				return err
			}
			var mesh render3d.Mesh
			ps := &scenemodel.PartSkin{}
			bone, parent, hasBone := uint16(0), uint16(0), false
			if gm.Bind == garment.BindBone || gm.Bind == garment.BindBlend {
				if bone, hasBone = byName[gm.Bone]; !hasBone {
					return fmt.Errorf("template body: the rig has no %s joint for the %s", gm.Bone, pt.Name)
				}
			}
			if gm.Bind == garment.BindBlend || gm.Bind == garment.BindTransferLimb {
				if bone, hasBone = byName[gm.Bone]; !hasBone {
					return fmt.Errorf("template body: the rig has no %s joint for the %s", gm.Bone, pt.Name)
				}
				if parent, hasBone = byName[gm.Parent]; !hasBone {
					return fmt.Errorf("template body: the rig has no %s joint for the %s", gm.Parent, pt.Name)
				}
			}
			for v, p := range gm.Pos {
				mesh.Positions = append(mesh.Positions, inv.TransformPoint(scenecore1.V32(p)))
				n, _ := scenecore3.NormalToWorld(inv, scenecore1.V32(gm.Nrm[v]))
				mesh.Normals = append(mesh.Normals, n)
				mesh.UVs = append(mesh.UVs, math3d.Vec2{X: float32(gm.UV[v][0]), Y: float32(gm.UV[v][1])})
				var j [4]uint16
				var w math3d.Vec4
				switch gm.Bind {
				case garment.BindBone:
					j[0], w = bone, math3d.Vec4{X: 1}
					rep.Rigid++
				case garment.BindBlend:
					h := float32(gm.Hang[v])
					j[0], j[1], w = bone, parent, math3d.Vec4{X: h, Y: 1 - h}
					blended = append(blended, scenegarments.BlendPoint{P: p, W: map[uint16]float64{bone: float64(h), parent: 1 - float64(h)}})
				case garment.BindSkirt:
					a := math.Mod(math.Atan2(p[0]-axis[0], p[2]-axis[1])+2*math.Pi, 2*math.Pi)
					cw := scenegarments.SkirtWeights(chains, hips, a, gm.Hang[v])
					// Keep the waistband on the body. Finish the handoff before the first swinging folds so the four-weight limit does not split a fold across the hips and two moving chains.
					transition := .25
					if len(chains) > 0 {
						transition = .13
					}
					if k := sceneproctex.Smoothstep(0, transition, gm.Hang[v]); k < 1 {
						// Anchor both compact layers to the same pelvis transform instead of sampling different thighs through the waistband.
						bw := map[uint16]float64{hips: 1}
						if !compact {
							_, bw = surf.At(p)
							for jt := range bw {
								if armJoint[jt] {
									delete(bw, jt)
								}
							}
						}
						sum := 0.0
						for _, x := range bw {
							sum += x
						}
						for jt := range cw {
							cw[jt] *= k
						}
						for jt, x := range bw {
							cw[jt] += (1 - k) * x / math.Max(sum, 1e-9)
						}
					}
					j, w = sceneassembly.Top4Joints(cw)
				case garment.BindTransferLimb:
					_, bw := surf.At(p)
					sum := 0.0
					for jt, x := range bw {
						if !armJoint[jt] && jt != parent {
							delete(bw, jt)
							continue
						}
						sum += x
					}
					// Where the body is the torso's, the sleeve's own share of the arm and the shoulder makes up the rest.
					h := gm.Hang[v]
					if sum < 1 {
						bw[bone] += (1 - sum) * h
						bw[parent] += (1 - sum) * (1 - h)
					}
					j, w = sceneassembly.Top4Joints(bw)
				case garment.BindTransfer:
					_, bw := surf.At(p)
					if len(bw) == 0 {
						bw = map[uint16]float64{hips: 1}
					}
					j, w = sceneassembly.Top4Joints(bw)
				default:
					_, bw := surf.At(p)
					// The torso's clothing never follows the arms: near the armpits the body's weights would drag the blouse into the sleeves as they swing.
					for jt := range bw {
						if armJoint[jt] {
							delete(bw, jt)
						}
					}
					if len(bw) == 0 {
						bw = map[uint16]float64{hips: 1}
					}
					// Clothing lying over a sleeve, such as the collar on the shoulders, takes the sleeve's weights there, so the sleeve does not swing through it.
					if bp, d := scenegarments.NearestBlend(blended, p); gm.Overlies && d < scenegarments.BlendReach {
						k := 1 - sceneproctex.Smoothstep(scenegarments.BlendReach/3, scenegarments.BlendReach, d)
						sum := 0.0
						for _, x := range bw {
							sum += x
						}
						for jt := range bw {
							bw[jt] *= (1 - k) / math.Max(sum, 1e-9)
						}
						for jt, x := range bp.W {
							bw[jt] += k * x
						}
					}
					j, w = sceneassembly.Top4Joints(bw)
				}
				ps.Joints = append(ps.Joints, j)
				ps.Weights = append(ps.Weights, w)
			}
			if gm.Bind == garment.BindBone {
				for _, w := range ps.Weights {
					if w.X != 1 || w.Y != 0 || w.Z != 0 || w.W != 0 {
						rep.RigidOff++
					}
				}
			}
			for _, t := range gm.Tris {
				mesh.Indices = append(mesh.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
			}
			rep.Parts++
			rep.Triangles += len(gm.Tris)
			rep.Quads += gm.Quads
			mat := scenegarments.GarmentMat(pt.Material, look)
			id, ok := mats[mat.Name]
			if !ok {
				matID++
				id = matID
				mats[mat.Name] = id
				b.Materials++
			}
			meshID++
			d.Parts = append(d.Parts, scenemodel.Part{Mesh: mesh, MeshID: meshID, MaterialID: id, Skin: ps, Material: mat})
			b.Meshes++
		}
	}
	for _, mc := range cut {
		d, inv, err := drawable(mc.Mat.Alpha < 1)
		if err != nil {
			return err
		}
		var mesh render3d.Mesh
		for v, p := range mc.Pos {
			mesh.Positions = append(mesh.Positions, inv.TransformPoint(scenecore1.V32(p)))
			n, _ := scenecore3.NormalToWorld(inv, scenecore1.V32(mc.Nrm[v]))
			mesh.Normals = append(mesh.Normals, n)
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: mc.Uv[v][0], Y: mc.Uv[v][1]})
			mesh.Indices = append(mesh.Indices, uint32(v))
		}
		mat := scenegarments.GarmentMat(mc.Mat, look)
		id, ok := mats[mat.Name]
		if !ok {
			matID++
			id = matID
			mats[mat.Name] = id
			b.Materials++
		}
		meshID++
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: mesh, MeshID: meshID, MaterialID: id, Skin: &scenemodel.PartSkin{Joints: slices.Clone(mc.Joints), Weights: slices.Clone(mc.Weights)}, Material: mat})
		b.Meshes++
		rep.Parts++
		rep.Triangles += len(mc.Pos) / 3
	}
	return nil
}
