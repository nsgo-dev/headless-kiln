package scenevertex

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// DefaultHelperBoneRatio is the share of the bone's rotation a helper takes, the half-rotation joint helper game rigs place at elbows, knees and wrists.
	DefaultHelperBoneRatio = 0.5
	// DefaultHelperBoneWeight is the largest share of a vertex's weight on the bone and its parent that moves to the helper, reached at the joint.
	DefaultHelperBoneWeight = 0.5
	// DefaultHelperBoneFPS is the default rate helper clips are sampled at between source keys.
	DefaultHelperBoneFPS = 30
	// helperBoneSuffix names a helper joint after its bone.
	helperBoneSuffix = ".helper"
)

// ErrHelperBoneInput marks a request the model cannot satisfy as asked: no joint matches a pattern, a pattern is malformed, a bone has no parent joint, or a helper already exists.
var ErrHelperBoneInput = errors.New("invalid helper bone request")

// HelperBoneOptions configures AddHelperBones.
type HelperBoneOptions struct {
	// Bones holds path.Match patterns for the skin joints whose head is the joint to help, such as the forearm for the elbow.
	Bones []string
	// Ratio is the share of the bone's rotation away from its rest pose the helper follows, between its parent (0) and the bone (1).
	Ratio float64
	// Weight is the largest share of a vertex's weight on the bone and its parent that moves to the helper, at the joint itself.
	Weight float64
	// Radius is the rest-space distance from the joint, in metres, over which that share falls to zero; 0 uses half the bone's length.
	Radius float64
	// Push moves the helper, in metres at a 90-degree bend, towards the outside of the bend, keeping the volume of an elbow or knee; it grows as 2·sin(bend/2).
	Push float64
	// FPS samples helper clips between source keys; 0 keeps the source key times only.
	FPS float64
}

// DefaultHelperBoneOptions returns a half-rotation helper sharing up to half the weight within half a bone of the joint.
func DefaultHelperBoneOptions() HelperBoneOptions {
	return HelperBoneOptions{Ratio: DefaultHelperBoneRatio, Weight: DefaultHelperBoneWeight, FPS: DefaultHelperBoneFPS}
}

// HelperBoneReport describes one added helper.
type HelperBoneReport struct {
	Bone   string `json:"bone"`
	Parent string `json:"parent"`
	Helper string `json:"helper"`
	// Radius is the weight falloff distance used, in metres.
	Radius float64 `json:"radius"`
	// Vertices counts the vertices that gave weight to the helper.
	Vertices int      `json:"vertices"`
	Clips    []string `json:"clips,omitempty"`
}

// HelperBonesReport summarizes AddHelperBones.
type HelperBonesReport struct {
	Ratio              float64            `json:"ratio"`
	Weight             float64            `json:"weight"`
	Push               float64            `json:"push"`
	Bones              []HelperBoneReport `json:"bones"`
	JointsAdded        int                `json:"jointsAdded"`
	VerticesReweighted int                `json:"verticesReweighted"`
	// VerticesCapped counts vertices that ended with more than four influences and lost their weakest.
	VerticesCapped  int `json:"verticesCapped"`
	ClipsRetargeted int `json:"clipsRetargeted"`
	KeysWritten     int `json:"keysWritten"`
	TotalBones      int `json:"totalBones"`
}

// NormalizeHelperBoneOptions trims the bone patterns and checks every option, wrapping ErrHelperBoneInput.
func NormalizeHelperBoneOptions(o *HelperBoneOptions) error {
	var pats []string
	for _, p := range o.Bones {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if _, err := path.Match(p, ""); err != nil {
			return fmt.Errorf("%w: bone pattern %q: %v", ErrHelperBoneInput, p, err)
		}
		pats = append(pats, p)
	}
	if len(pats) == 0 {
		return fmt.Errorf("%w: -joints needs at least one bone name or pattern", ErrHelperBoneInput)
	}
	o.Bones = pats
	for _, f := range []struct {
		name   string
		v      float64
		lo, hi float64
	}{
		{"-ratio", o.Ratio, 0, 1},
		{"-weight", o.Weight, 0, 1},
		{"-radius", o.Radius, 0, 1000},
		{"-push", o.Push, -10, 10},
		{"-fps", o.FPS, 0, 1000},
	} {
		if math.IsNaN(f.v) || f.v < f.lo || f.v > f.hi {
			return fmt.Errorf("%w: %s must be in [%g, %g], got %g", ErrHelperBoneInput, f.name, f.lo, f.hi, f.v)
		}
	}
	return nil
}

// helperRig holds one helper's rest geometry.
type helperRig struct {
	bone, parent int
	name         string
	node         int
	rest         bbTRS
	tailDir      bv3 // bone direction in the bone's local space
	pushScale    float64
	radius       float64
	head         math3d.Vec3 // joint position at rest, world space
	vertices     int
	clips        []string
}

// pose returns the helper's local transform under its parent for the bone's local transform lb: the bone's head, a Ratio share of its rotation and scale away from rest, pushed towards the outside of the bend.
func (r *helperRig) pose(lb bbTRS, opts HelperBoneOptions) bbTRS {
	q := bq4Slerp(r.rest.q, lb.q, opts.Ratio)
	s := r.rest.s.Add(lb.s.Sub(r.rest.s).Scale(opts.Ratio))
	p := lb.p
	if opts.Push != 0 {
		restDir := r.rest.q.Rotate(r.tailDir)
		curDir := lb.q.Rotate(r.tailDir)
		p = p.Add(restDir.Sub(curDir).Scale(opts.Push * r.pushScale / math.Sqrt2))
	}
	return bbTRS{p: p, q: q, s: s}
}

// AddHelperBones adds a joint-angle helper joint for every skin joint matching opts.Bones, the corrective bone game rigs put at elbows, knees and wrists so the joint keeps its volume in engines without corrective shapes. Each helper sits under the bone's parent at the bone's head, coincides with the bone at rest, and in every clip that moves the bone takes opts.Ratio of its rotation and scale, pushed opts.Push towards the outside of the bend. Vertices near the joint give it up to opts.Weight of their weight on the bone and its parent, with a smoothstep falloff over opts.Radius, capped at four influences and renormalized, so the rest pose skins exactly as before.
func AddHelperBones(glb []byte, opts HelperBoneOptions) ([]byte, HelperBonesReport, error) {
	var rep HelperBonesReport
	if err := NormalizeHelperBoneOptions(&opts); err != nil {
		return nil, rep, err
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("helperbone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("helperbone: model has no skins")
	}
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("helperbone: %w", err)
	}
	if len(doc.Nodes) != len(ed.Nodes) || len(doc.Animations) != len(ed.Animations) || len(doc.Meshes) != len(ed.Meshes) {
		return nil, rep, errors.New("helperbone: decoded document does not match the file's nodes, meshes or animations")
	}

	inSkin := ed.SkinJointMask()
	var selected []int
	for _, p := range opts.Bones {
		hit := false
		for i := range ed.Nodes {
			if !inSkin[i] {
				continue
			}
			if ok, _ := path.Match(p, ed.NodeName(i)); ok {
				hit = true
				if !slices.Contains(selected, i) {
					selected = append(selected, i)
				}
			}
		}
		if !hit {
			return nil, rep, fmt.Errorf("%w: no skin joint matches %q", ErrHelperBoneInput, p)
		}
	}
	slices.Sort(selected)

	names := map[string]bool{}
	for i := range ed.Nodes {
		names[ed.NodeName(i)] = true
	}
	parents := ed.ParentMap()
	locals := ed.LocalTransforms()
	worlds := ed.WorldMatrices()

	rigs := make([]*helperRig, 0, len(selected))
	for _, b := range selected {
		p := parents[b]
		if p < 0 || !inSkin[p] {
			return nil, rep, fmt.Errorf("%w: bone %q has no parent joint to share a helper with", ErrHelperBoneInput, ed.NodeName(b))
		}
		name := ed.NodeName(b) + helperBoneSuffix
		if names[name] {
			return nil, rep, fmt.Errorf("%w: node %q already exists; bone %q has a helper already", ErrHelperBoneInput, name, ed.NodeName(b))
		}
		names[name] = true
		tail, _ := bboneTail(ed, b, locals, inSkin)
		head := worlds[b].TransformPoint(math3d.Vec3{})
		radius := opts.Radius
		if radius == 0 {
			radius = 0.5 * float64(worlds[b].TransformPoint(tail.toVec3()).Sub(head).Len())
		}
		// Push is in metres; the helper's translation is in its parent's space.
		pw := worlds[p]
		parentScale := float64(math3d.Vec3{X: pw[0], Y: pw[1], Z: pw[2]}.Len())
		rigs = append(rigs, &helperRig{
			bone: b, parent: p, name: name,
			rest:      bbTRSFrom(locals[b]),
			tailDir:   tail.norm(),
			pushScale: 1 / bbNonZero(parentScale),
			radius:    radius,
			head:      head,
		})
	}

	// Append each helper under the bone's parent, coinciding with the bone at rest.
	for _, r := range rigs {
		r.node = ed.InternalAppendNode(r.name, r.rest.transform())
		ed.SetNodeChildren(r.parent, append(ed.NodeChildren(r.parent), r.node))
	}

	// Append the helpers to every skin holding their bone, bound where the bone is, and move weight near each joint to its helper.
	for si := range ed.Skins {
		joints := ed.SkinJoints(si)
		type share struct {
			rig          int
			bone, parent int // skin joint indices; parent is -1 when the skin lacks it
			helper       uint16
		}
		var shares []share
		mBind := ed.SkinBindBaseMatrix(si, worlds, doc)
		var ibms []math3d.Mat4
		if si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints) {
			ibms = slices.Clone(doc.Skins[si].InverseBindMatrices)
		} else {
			ibms = make([]math3d.Mat4, len(joints))
			for k, j := range joints {
				inv, ok := worlds[j].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("helperbone: joint %q matrix is not invertible", ed.NodeName(j))
				}
				ibms[k] = inv.Mul(mBind)
			}
		}
		oldSkinMats := make([]math3d.Mat4, len(joints))
		for k, j := range joints {
			oldSkinMats[k] = worlds[j].Mul(ibms[k])
		}
		for ri, r := range rigs {
			bi := slices.Index(joints, r.bone)
			if bi < 0 {
				continue
			}
			if len(joints) >= math.MaxUint16 {
				return nil, rep, fmt.Errorf("helperbone: skin %d has too many joints", si)
			}
			inv, ok := worlds[r.bone].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("helperbone: joint %q matrix is not invertible", ed.NodeName(r.bone))
			}
			shares = append(shares, share{rig: ri, bone: bi, parent: slices.Index(joints, r.parent), helper: uint16(len(joints))})
			joints = append(joints, r.node)
			ibms = append(ibms, inv.Mul(mBind))
		}
		if len(shares) == 0 {
			continue
		}
		ed.SetSkinJoints(si, joints)
		if err := ed.WriteSkinIBMs(si, ibms); err != nil {
			return nil, rep, fmt.Errorf("helperbone: %w", err)
		}
		if opts.Weight == 0 {
			continue
		}

		meshIDs, err := bboneSkinMeshes(ed, si)
		if err != nil {
			return nil, rep, err
		}
		for _, mi := range meshIDs {
			var prims []map[string]json.RawMessage
			if err := json.Unmarshal(ed.Meshes[mi]["primitives"], &prims); err != nil {
				return nil, rep, fmt.Errorf("helperbone: mesh %d primitives: %w", mi, err)
			}
			if len(prims) != len(doc.Meshes[mi].Primitives) {
				return nil, rep, fmt.Errorf("helperbone: mesh %d primitives do not match the decoded mesh", mi)
			}
			changed := false
			for pi := range prims {
				var attrs map[string]int
				if err := json.Unmarshal(prims[pi]["attributes"], &attrs); err != nil {
					return nil, rep, fmt.Errorf("helperbone: mesh %d primitive %d attributes: %w", mi, pi, err)
				}
				jAcc, hasJ := attrs["JOINTS_0"]
				wAcc, hasW := attrs["WEIGHTS_0"]
				if !hasJ || !hasW {
					continue
				}
				if _, more := attrs["JOINTS_1"]; more {
					return nil, rep, fmt.Errorf("helperbone: mesh %d primitive %d has a second joint set; merge it with kiln meshskinfix first", mi, pi)
				}
				vj, compType, err := ed.ReadJointsAccessor(jAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("helperbone: %w", err)
				}
				vw, err := ed.ReadWeightsAccessor(wAcc)
				if err != nil {
					return nil, rep, fmt.Errorf("helperbone: %w", err)
				}
				pos := doc.Meshes[mi].Primitives[pi].Positions
				if len(vj) != len(vw) || len(vj) != len(pos) {
					return nil, rep, fmt.Errorf("helperbone: mesh %d primitive %d joint, weight and position counts differ", mi, pi)
				}
				primChanged := false
				for v := range vj {
					infl := scenecore6.UnpackInfluences(vj[v], vw[v])
					var rp math3d.Vec3
					for _, in := range infl {
						if int(in.Joint) < len(oldSkinMats) {
							rp = rp.Add(oldSkinMats[in.Joint].TransformPoint(pos[v]).Scale(float32(in.Weight)))
						}
					}
					entries := slices.Clone(infl)
					moved := false
					for _, sh := range shares {
						r := rigs[sh.rig]
						d := float64(rp.Sub(r.head).Len())
						if d >= r.radius {
							continue
						}
						s := 1 - d/r.radius
						f := opts.Weight * s * s * (3 - 2*s)
						var gave float64
						for k := range entries {
							if j := int(entries[k].Joint); j == sh.bone || j == sh.parent {
								g := entries[k].Weight * f
								entries[k].Weight -= g
								gave += g
							}
						}
						if gave <= 0 {
							continue
						}
						entries = append(entries, scenecore3.JointWeight{Joint: sh.helper, Weight: gave})
						r.vertices++
						moved = true
					}
					if !moved {
						continue
					}
					merged := scenecore6.MergeJointWeights(entries)
					if len(merged) > 4 {
						rep.VerticesCapped++
					}
					j4, w4, _ := scenecore7.PackInfluences(merged, 4, scenelod.FallbackJointFor(vj[v], len(joints)))
					vj[v], vw[v] = j4, w4
					rep.VerticesReweighted++
					primChanged = true
				}
				if primChanged {
					attrs["JOINTS_0"] = ed.WriteJointsAccessor(vj, compType == 5121)
					attrs["WEIGHTS_0"] = ed.WriteWeightsAccessor(vw)
					prims[pi]["attributes"], _ = json.Marshal(attrs)
					changed = true
				}
			}
			if changed {
				ed.Meshes[mi]["primitives"], _ = json.Marshal(prims)
			}
		}
	}

	// Bake helper tracks into every clip that moves the bone.
	for ai := range doc.Animations {
		a := &doc.Animations[ai]
		retargeted := false
		for _, r := range rigs {
			var chans []*gltf.AnimationChannel
			var times []float64
			for ci := range a.Channels {
				ch := &a.Channels[ci]
				if ch.TargetNode != r.bone || (ch.Path != gltf.PathTranslation && ch.Path != gltf.PathRotation && ch.Path != gltf.PathScale) {
					continue
				}
				chans = append(chans, ch)
				for _, t := range ch.Times {
					times = append(times, float64(t))
				}
			}
			if len(chans) == 0 || len(times) == 0 {
				continue
			}
			times = bboneSampleTimes(times, opts.FPS)
			n := len(times)
			trans := make([]float32, 0, 3*n)
			rots := make([]float32, 0, 4*n)
			scales := make([]float32, 0, 3*n)
			tf := make([]float32, n)
			var prevQ bq4
			for ti, t := range times {
				tf[ti] = float32(t)
				h := r.pose(bbTRSFrom(bboneSampleLocal(locals[r.bone], r.bone, chans, float32(t))), opts)
				q := h.q
				if ti > 0 && q.Dot(prevQ) < 0 {
					q = q.neg()
				}
				prevQ = q
				trans = append(trans, float32(h.p[0]), float32(h.p[1]), float32(h.p[2]))
				rots = append(rots, float32(q.x), float32(q.y), float32(q.z), float32(q.w))
				scales = append(scales, float32(h.s[0]), float32(h.s[1]), float32(h.s[2]))
			}
			if err := ed.InternalAppendBBoneTracks(ai, []int{r.node}, tf, [][]float32{trans}, [][]float32{rots}, [][]float32{scales}); err != nil {
				return nil, rep, fmt.Errorf("helperbone: %w", err)
			}
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("#%d", ai)
			}
			r.clips = append(r.clips, name)
			rep.KeysWritten += n * 3
			retargeted = true
		}
		if retargeted {
			rep.ClipsRetargeted++
		}
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("helperbone: %w", err)
	}
	rep.Ratio, rep.Weight, rep.Push = opts.Ratio, opts.Weight, opts.Push
	for _, r := range rigs {
		rep.Bones = append(rep.Bones, HelperBoneReport{
			Bone:     ed.NodeName(r.bone),
			Parent:   ed.NodeName(r.parent),
			Helper:   r.name,
			Radius:   scenelod.PoseRound6(r.radius),
			Vertices: r.vertices,
			Clips:    r.clips,
		})
	}
	rep.JointsAdded = len(rigs)
	rep.TotalBones = ed.CountSkinJoints()
	return out, rep, nil
}

// bq4Slerp interpolates from a to b by t along the shorter arc.
func bq4Slerp(a, b bq4, t float64) bq4 {
	d := a.Dot(b)
	if d < 0 {
		b, d = b.neg(), -d
	}
	if d > 1-1e-12 {
		return bq4{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t, a.w + (b.w-a.w)*t}.Normalize()
	}
	th := math.Acos(min(d, 1))
	sa, sb := math.Sin((1-t)*th)/math.Sin(th), math.Sin(t*th)/math.Sin(th)
	return bq4{a.x*sa + b.x*sb, a.y*sa + b.y*sb, a.z*sa + b.z*sb, a.w*sa + b.w*sb}
}
