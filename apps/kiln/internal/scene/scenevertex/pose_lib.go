package scenevertex

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyPose applies pose onto glb with optional blending, bone masking, L/R X-mirroring,
// clip export (-as-clip), or rest-pose baking (-bake-rest).
func ApplyPose(glb []byte, pose *scenelod.PoseAsset, opts scenelod.PoseApplyOptions) ([]byte, scenelod.PoseApplyReport, error) {
	var rep scenelod.PoseApplyReport
	if pose == nil || len(pose.Bones) == 0 {
		return nil, rep, errors.New("pose apply: pose has no bones")
	}
	if math.IsNaN(opts.Blend) || math.IsInf(opts.Blend, 0) || opts.Blend < 0 || opts.Blend > 1 {
		return nil, rep, fmt.Errorf("pose apply: blend must be in [0, 1], got %g", opts.Blend)
	}
	if opts.AsClip != "" && opts.BakeRest {
		return nil, rep, errors.New("pose apply: -as-clip and -bake-rest are mutually exclusive")
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose apply: %w", err)
	}
	rig, skinJoints, inSkin, err := scenelod.LoadRigJoints(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("pose apply: %w", err)
	}

	n := rig.JointCount()
	order := scenelod.TopoOrder(rig)
	restLocal := make([]math3d.Transform, n)
	for j := range n {
		restLocal[j] = rig.RestTransform(j)
	}

	// Map bone name -> joint index among skin joints.
	byName := make(map[string]int, len(skinJoints))
	for _, j := range skinJoints {
		name := doc.Nodes[j].Name
		if name != "" {
			if _, exists := byName[name]; !exists {
				byName[name] = j
			}
		}
	}

	// Build unmirrored target local transforms and record which bones exist in pose.
	targetLocal := slices.Clone(restLocal)
	hasPose := make([]bool, n)
	var skipped []string
	poseNames := make([]string, 0, len(pose.Bones))
	for name := range pose.Bones {
		poseNames = append(poseNames, name)
	}
	slices.Sort(poseNames)
	for _, name := range poseNames {
		bp := pose.Bones[name]
		j, ok := byName[name]
		if !ok {
			skipped = append(skipped, name)
			continue
		}
		targetLocal[j] = scenelod.ResolveBonePose(restLocal[j], bp)
		hasPose[j] = true
	}

	// Optional L/R mirroring across YZ plane (X = 0).
	if opts.Mirror {
		partner, pairs := scenelod.BuildRigMirrorPartners(doc, rig, skinJoints)
		rep.Mirrored = true
		rep.MirroredPairs = pairs
		restG := scenelod.ComputeGlobals(rig, order, restLocal)
		posedG := scenelod.ComputeGlobals(rig, order, targetLocal)
		mirrored := slices.Clone(restLocal)
		mirroredHas := make([]bool, n)
		og := make([]math3d.Transform, n)
		reflectQ := func(q math3d.Quat) math3d.Quat {
			return math3d.Quat{X: q.X, Y: -q.Y, Z: -q.Z, W: q.W}
		}
		for _, j := range order {
			k := partner[j]
			gp := scenelod.ParentGlobal(rig, og, j)
			if inSkin[j] && (hasPose[k] || hasPose[j]) {
				d := reflectQ(posedG[k].Rot.Mul(restG[k].Rot.Inverse()))
				mirrored[j].Rot = gp.Rot.Inverse().Mul(d.Mul(restG[j].Rot)).Norm()
				mirrored[j].Scale = targetLocal[k].Scale
				if !targetLocal[j].Pos.ApproxEqual(restLocal[j].Pos, 1e-6) || !targetLocal[k].Pos.ApproxEqual(restLocal[k].Pos, 1e-6) {
					mv := posedG[k].Pos.Sub(restG[k].Pos)
					mv.X = -mv.X
					mirrored[j].Pos = gp.Inverse().TransformPoint(restG[j].Pos.Add(mv))
				} else {
					mirrored[j].Pos = restLocal[j].Pos
				}
				mirroredHas[j] = hasPose[k]
			} else {
				mirrored[j] = restLocal[j]
			}
			og[j] = gp.Mul(mirrored[j])
		}
		targetLocal = mirrored
		hasPose = mirroredHas
	}

	// Resolve bone mask.
	masked, err := scenelod.ResolvePoseMask(doc, rig, skinJoints, inSkin, opts.Mask, opts.MaskChildren)
	if err != nil {
		return nil, rep, fmt.Errorf("pose apply: %w", err)
	}

	// Blend rest -> target on masked & posed bones.
	finalLocal := slices.Clone(restLocal)
	applied := make([]bool, n)
	var appliedNames []string
	for _, j := range skinJoints {
		if !hasPose[j] || (masked != nil && !masked[j]) {
			continue
		}
		finalLocal[j] = scenelod.BlendTransform(restLocal[j], targetLocal[j], opts.Blend)
		applied[j] = true
		if name := doc.Nodes[j].Name; name != "" {
			appliedNames = append(appliedNames, name)
		}
	}

	rep.Blend = opts.Blend
	rep.AppliedBones = appliedNames
	rep.SkippedBones = skipped

	switch {
	case opts.AsClip != "":
		rep.Mode = "clip"
		rep.Clip = opts.AsClip
		an := scenelod.BuildHoldClip(opts.AsClip, skinJoints, applied, restLocal, finalLocal)
		out, replaced, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{an})
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		rep.Replaced = replaced
		return out, rep, nil

	case opts.BakeRest:
		rep.Mode = "bake-rest"
		out, err := bakeRestPoseGLB(glb, doc, skinJoints, applied, finalLocal)
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		// The springs name their joints by node, which the rebuilt file numbers anew.
		if out, _, err = scenelod.CarryGLBSpringBones(glb, out); err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		out, carry, err := scenelod.CarryBakeRestClips(out, doc, applied, restLocal, finalLocal)
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		rep.KeptClips, rep.HeldChannels, rep.DroppedChannels = carry.Kept, carry.Held, carry.Dropped
		return out, rep, nil

	default:
		rep.Mode = "pose"
		out, err := scenelod.PatchGLBNodeTransforms(glb, skinJoints, applied, finalLocal)
		if err != nil {
			return nil, rep, fmt.Errorf("pose apply: %w", err)
		}
		return out, rep, nil
	}
}

func bakeRestPoseGLB(glb []byte, doc *gltf.Document, skinJoints []int, applied []bool, finalLocal []math3d.Transform) ([]byte, error) {
	const modelName = "model.glb"
	sc, _, err := sceneclothedit1.LoadBytes("wrapper.scene.yaml", scenecore8.WrapModelYAML("rig", "rig", modelName), scenecore2.LoadOptions{
		FS: scenelod.SingleFileFS{Name: modelName, Data: glb},
	})
	if err != nil || sc == nil || sc.Built == nil {
		if err == nil {
			err = errors.New("failed to load model for rest-pose bake")
		}
		return nil, err
	}

	// Build name -> target transform map for applied bones.
	posedByName := make(map[string]math3d.Transform, len(skinJoints))
	for _, j := range skinJoints {
		if applied[j] && doc.Nodes[j].Name != "" {
			posedByName[doc.Nodes[j].Name] = finalLocal[j]
		}
	}

	type capture struct {
		d *scenemodel.Drawable
		c *scenemesh.MorphCapture
	}
	var caps []capture
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Skin != nil && len(d.MorphTargetNames()) > 0 {
			if c := scenemesh.CaptureMorphs(d); c != nil {
				caps = append(caps, capture{d, c})
			}
		}
	}

	// Collect all unique skins from drawables and Built.Skins (glTF loaders populate d.Skin).
	var skins []*scenemodel.Skin
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Skin != nil && !seenSkin[d.Skin] {
			seenSkin[d.Skin] = true
			skins = append(skins, d.Skin)
		}
	}
	for _, sk := range sc.Built.Skins {
		if sk != nil && !seenSkin[sk] {
			seenSkin[sk] = true
			skins = append(skins, sk)
		}
	}

	// Apply local transforms to every skin's matching joint nodes.
	for _, sk := range skins {
		for _, jn := range sk.Joints {
			if jn == nil {
				continue
			}
			if tr, ok := posedByName[jn.Name]; ok {
				jn.SetPosition(tr.Pos)
				jn.SetRotation(scenecore3.CanonicalQuat(tr.Rot))
				jn.SetScale(tr.Scale)
			}
		}
	}

	// Deform skinned meshes and morph targets, then recompute inverse bind matrices.
	for _, sk := range skins {
		if sk.WorldSpace {
			continue
		}
		jm := scenecore2.SkinRestJointMatrices(sk)
		for _, d := range sc.Built.Drawables {
			if d == nil || d.Skin != sk {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) {
					continue
				}
				m := scenecore2.CloneMesh(p.Mesh)
				for v := range m.Positions {
					mv := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
					m.Positions[v] = mv.TransformPoint(m.Positions[v])
					if v < len(m.Normals) {
						if n, ok := scenecore3.NormalToWorld(mv, m.Normals[v]); ok {
							m.Normals[v] = n
						}
					}
					if v < len(m.Tangents) {
						t := m.Tangents[v]
						xyz := mv.Mat3().MulVec3(math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z})
						if xyz.Len() > 0 {
							xyz = xyz.Norm()
						}
						m.Tangents[v] = math3d.Vec4{X: xyz.X, Y: xyz.Y, Z: xyz.Z, W: t.W}
					}
				}
				for _, c := range caps {
					if c.d != d {
						continue
					}
					for ti := range c.c.Parts[pi].Targets {
						t := &c.c.Parts[pi].Targets[ti]
						for v := range t.Positions {
							m3 := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).Mat3()
							t.Positions[v] = m3.MulVec3(t.Positions[v])
							if v < len(t.Normals) {
								t.Normals[v] = m3.MulVec3(t.Normals[v])
							}
						}
					}
				}
				p.Mesh = m
			}
		}
		for i, jn := range sk.Joints {
			if jn == nil || i >= len(sk.InverseBind) {
				continue
			}
			inv, ok := jn.WorldMatrix().Inverse()
			if !ok {
				return nil, fmt.Errorf("bake rest: joint %q matrix is not invertible", jn.Name)
			}
			sk.InverseBind[i] = inv
		}
	}
	for _, c := range caps {
		for pi := range c.d.Parts {
			if err := c.d.SetMorphTargets(pi, c.c.Parts[pi].Targets); err != nil {
				return nil, err
			}
		}
		if err := c.d.SetMorphWeights(c.c.Weights); err != nil {
			return nil, err
		}
	}

	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}
