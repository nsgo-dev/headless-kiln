package sceneface

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PoseFileSuffix ends the name of a pose library file; the rest of the name is the pose's name.
const PoseFileSuffix = ".pose.yaml"

// NamedPose is a pose ShapesFromPoses bakes: a moment of an embedded clip or a pose library entry, under the name that picks its set member.
type NamedPose struct {
	Name  string
	Clip  *ShapePose
	Asset *scenelod.PoseAsset
}

// FromPosesOptions configures ShapesFromPoses.
type FromPosesOptions struct {
	// Set is the shape set the targets are named after: arkit or visemes.
	Set string
	// Map gives the pose of a set member whose pose is named differently, set name to pose name (ResolvePoseMap).
	Map map[string]string
	// DropBones removes from the skins the joints the baked shapes fully stand in for (see ShapesFromPoses).
	DropBones bool
}

// FromPosesShape is one morph target ShapesFromPoses added.
type FromPosesShape struct {
	Name     string  `json:"name"`
	Pose     string  `json:"pose"`
	Vertices int     `json:"vertices"`
	MaxDelta float64 `json:"maxDelta"`
}

// FromPosesReport summarises ShapesFromPoses.
type FromPosesReport struct {
	Set      string           `json:"set"`
	Expected int              `json:"expected"`
	Shapes   []FromPosesShape `json:"shapes"`
	// Missing are the set members no pose gave a shape, in set order; Still are the poses among them that move no vertex.
	Missing []string `json:"missing,omitempty"`
	Still   []string `json:"still,omitempty"`
	// Unused are the poses that name no set member.
	Unused []string `json:"unused,omitempty"`
	// UnknownBones are pose library bones the model has no joint of.
	UnknownBones []string `json:"unknownBones,omitempty"`
	// DroppedJoints left the skins under DropBones; KeptJoints are the posed joints that stayed, because a vertex no shape moves depends on them, a joint under them stays, or folding them would move the rest pose.
	DroppedJoints []string `json:"droppedJoints,omitempty"`
	KeptJoints    []string `json:"keptJoints,omitempty"`

	dropped []*scene3d.Node
}

// LoadPoseLibrary reads every *.pose.yaml file of dir as a pose named after the file, in name order.
func LoadPoseLibrary(dir string) ([]NamedPose, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []NamedPose
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, PoseFileSuffix) || len(name) == len(PoseFileSuffix) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		p, err := scenelod.UnmarshalPoseYAML(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		out = append(out, NamedPose{Name: strings.TrimSuffix(name, PoseFileSuffix), Asset: p})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s has no *%s files", dir, PoseFileSuffix)
	}
	slices.SortFunc(out, func(a, b NamedPose) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// ClipPoses returns the poses of embedded clip clip: one at each of its markers (clip events), named after the marker, or, when markers is set, at those markers only. A clip without markers gives one pose per key time instead, named after the members of set in set order.
func ClipPoses(b *scenemodel.Built, clip string, markers []string, set string) ([]NamedPose, error) {
	_, a, ok := scenecore3.FindModelClip(b, clip)
	if !ok {
		return nil, fmt.Errorf("the model has no embedded clip %q", clip)
	}
	var out []NamedPose
	for _, e := range scenefbx.ModelClipEvents(a.Extras) {
		if len(markers) > 0 && !slices.Contains(markers, e.Name) {
			continue
		}
		ps := &ShapePose{Clip: clip, Time: float64(e.Time)}
		if i := slices.IndexFunc(out, func(p NamedPose) bool { return p.Name == e.Name }); i >= 0 {
			// The same marker under both "events" and "nsgo_events" is one pose.
			if math.Abs(out[i].Clip.Time-ps.Time) <= 1e-6 {
				continue
			}
			return nil, fmt.Errorf("clip %q has two markers named %q, at %g s and %g s", clip, e.Name, out[i].Clip.Time, ps.Time)
		}
		out = append(out, NamedPose{Name: e.Name, Clip: ps})
	}
	for _, m := range markers {
		if !slices.ContainsFunc(out, func(p NamedPose) bool { return p.Name == m }) {
			return nil, fmt.Errorf("clip %q has no marker %q", clip, m)
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	want, ok := ShapeSetNames(set)
	if !ok {
		return nil, fmt.Errorf("unknown shape set %q (want arkit or visemes)", set)
	}
	var times []float32
	for ci := range a.Channels {
		times = append(times, a.Channels[ci].Times...)
	}
	slices.Sort(times)
	times = slices.Compact(times)
	if len(times) == 0 {
		return nil, fmt.Errorf("clip %q has no keys", clip)
	}
	if len(times) > len(want) {
		return nil, fmt.Errorf("clip %q has no markers and %d key times, more than the %d %s shapes its keys would name in order; mark each pose with kiln clip events -add", clip, len(times), len(want), set)
	}
	for k, t := range times {
		out = append(out, NamedPose{Name: want[k], Clip: &ShapePose{Clip: clip, Time: float64(t)}})
	}
	return out, nil
}

// ResolvePoseMap orients the entries of raw, a -map file, as set name to pose name: an entry is either set name: pose name or pose name: set name, its set name spelled as shape check would match it. Two entries for one set member are an error.
func ResolvePoseMap(set string, raw map[string]string) (map[string]string, error) {
	want, ok := ShapeSetNames(set)
	if !ok {
		return nil, fmt.Errorf("unknown shape set %q (want arkit or visemes)", set)
	}
	member := func(s string) (string, bool) {
		if slices.Contains(want, s) {
			return s, true
		}
		key := shapeSetKey(s)
		i := slices.IndexFunc(want, func(w string) bool { return shapeSetKey(w) == key })
		if i < 0 {
			return "", false
		}
		return want[i], true
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := map[string]string{}
	for _, k := range keys {
		v := strings.TrimSpace(raw[k])
		k = strings.TrimSpace(k)
		if k == "" || v == "" {
			return nil, fmt.Errorf("entry %q: %q needs both a set name and a pose name", k, v)
		}
		m, pose := "", ""
		if s, ok := member(k); ok {
			m, pose = s, v
		} else if s, ok := member(v); ok {
			m, pose = s, k
		} else {
			return nil, fmt.Errorf("entry %s: %s names no %s shape", k, v, set)
		}
		if prev, dup := out[m]; dup {
			return nil, fmt.Errorf("%s is mapped to both %q and %q", m, prev, pose)
		}
		out[m] = pose
	}
	return out, nil
}

// ShapesFromPoses bakes a morph target for each member of opts.Set that one of poses names, as ShapeFromPose bakes a pose relative to rest, named exactly as the set and added in set order. A pose names a member when opts.Map maps the member to it, when it has the member's name, or when its name matches the member as kiln shape check matches a misnamed target.
//
// With opts.DropBones, the skin joints the poses move are removed from their skins, their weights folded into their nearest kept ancestor joint, when the shapes stand in for them fully: every vertex weighted to such a joint is moved by some shape, every joint under it goes too, and its rest skinning matrix equals the ancestor's, so folding keeps the rest pose. Channels on the removed joints go with ExportAnims. b's pose is left at rest.
func ShapesFromPoses(b *scenemodel.Built, poses []NamedPose, opts FromPosesOptions) (FromPosesReport, error) {
	want, ok := ShapeSetNames(opts.Set)
	rep := FromPosesReport{Set: opts.Set, Expected: len(want), Shapes: []FromPosesShape{}}
	if !ok {
		return rep, fmt.Errorf("unknown shape set %q (want arkit or visemes)", opts.Set)
	}
	for i, p := range poses {
		if slices.ContainsFunc(poses[:i], func(q NamedPose) bool { return q.Name == p.Name }) {
			return rep, fmt.Errorf("two poses are named %q", p.Name)
		}
	}

	// Match members to poses: mapped first, then by exact name, then as shape check matches a misnamed target.
	of := make([]int, len(want))
	used := make([]bool, len(poses))
	for k, w := range want {
		of[k] = -1
		name, mapped := opts.Map[w]
		if !mapped {
			continue
		}
		i := slices.IndexFunc(poses, func(p NamedPose) bool { return p.Name == name })
		if i < 0 {
			return rep, fmt.Errorf("-map names pose %q for %s, which no pose source has", name, w)
		}
		of[k], used[i] = i, true
	}
	for k, w := range want {
		if of[k] >= 0 || opts.Map[w] != "" {
			continue
		}
		if i := slices.IndexFunc(poses, func(p NamedPose) bool { return p.Name == w }); i >= 0 && !used[i] {
			of[k], used[i] = i, true
		}
	}
	for k, w := range want {
		if of[k] >= 0 || opts.Map[w] != "" {
			continue
		}
		key := shapeSetKey(w)
		for i, p := range poses {
			if !used[i] && shapeSetKey(p.Name) == key {
				of[k], used[i] = i, true
				break
			}
		}
	}
	for i, p := range poses {
		if !used[i] {
			rep.Unused = append(rep.Unused, p.Name)
		}
	}
	if !slices.Contains(used, true) {
		return rep, fmt.Errorf("no pose names a %s shape (poses: %s); name them after the set or map them with -map", opts.Set, strings.Join(rep.Unused, ", "))
	}

	joints := skinJointsByName(b)
	posers := make([]func() error, len(poses))
	var unknown []string
	for i, p := range poses {
		if !used[i] {
			continue
		}
		switch {
		case p.Clip != nil:
			dur, ok := scenecore5.GLTFClipDuration(b, p.Clip.Clip)
			if !ok {
				return rep, fmt.Errorf("pose %q: the model has no embedded clip %q", p.Name, p.Clip.Clip)
			}
			if p.Clip.Time < 0 || p.Clip.Time > dur+1e-6 {
				return rep, fmt.Errorf("pose %q: time %g s is outside clip %q (0..%g s)", p.Name, p.Clip.Time, p.Clip.Clip, dur)
			}
			ps := *p.Clip
			ps.Time = min(ps.Time, dur)
			posers[i] = clipPoser(b, &ps)
		case p.Asset != nil:
			poser, missing, err := assetPoser(p.Name, p.Asset, joints)
			if err != nil {
				return rep, err
			}
			unknown = append(unknown, missing...)
			posers[i] = poser
		default:
			return rep, fmt.Errorf("pose %q has neither a clip nor a pose file", p.Name)
		}
	}
	slices.Sort(unknown)
	rep.UnknownBones = slices.Compact(unknown)

	var bakes []poseBake
	var bakedPosers []func() error
	for k, w := range want {
		i := of[k]
		if i < 0 {
			rep.Missing = append(rep.Missing, w)
			continue
		}
		pb, err := bakePoseShape(b, w, posers[i], nil)
		if err != nil {
			return rep, fmt.Errorf("pose %q: %w", poses[i].Name, err)
		}
		if pb.vertices == 0 {
			rep.Missing = append(rep.Missing, w)
			rep.Still = append(rep.Still, poses[i].Name)
			continue
		}
		if err := pb.Add(); err != nil {
			return rep, err
		}
		bakes = append(bakes, pb)
		bakedPosers = append(bakedPosers, posers[i])
		rep.Shapes = append(rep.Shapes, FromPosesShape{Name: w, Pose: poses[i].Name, Vertices: pb.vertices, MaxDelta: scenescatter.Round6(pb.maxDelta)})
	}
	if opts.DropBones && len(bakes) > 0 {
		dropFaceJoints(b, bakes, bakedPosers, &rep)
	}
	return rep, nil
}

// ExportAnims returns anims without the channels on the joints ShapesFromPoses dropped, and without the clips left with no channels.
func (rep *FromPosesReport) ExportAnims(anims []scenemodel.GLBAnimation) []scenemodel.GLBAnimation {
	if len(rep.dropped) == 0 {
		return anims
	}
	var out []scenemodel.GLBAnimation
	for _, a := range anims {
		chs := slices.DeleteFunc(slices.Clone(a.Channels), func(ch scenemodel.GLBChannel) bool { return slices.Contains(rep.dropped, ch.Node) })
		if len(chs) == 0 && len(a.Channels) > 0 {
			continue
		}
		a.Channels = chs
		out = append(out, a)
	}
	return out
}

// skinJointsByName maps the name of every joint of b's skins to its node, the first such joint for a repeated name.
func skinJointsByName(b *scenemodel.Built) map[string]*scene3d.Node {
	out := map[string]*scene3d.Node{}
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil {
			continue
		}
		for _, n := range d.Skin.Joints {
			if n == nil || n.Name == "" {
				continue
			}
			if _, ok := out[n.Name]; !ok {
				out[n.Name] = n
			}
		}
	}
	return out
}

// assetPoser returns the poser that sets each joint p names to its pose from rest, as kiln pose apply does, and the bones of p the model has no joint of.
func assetPoser(name string, p *scenelod.PoseAsset, joints map[string]*scene3d.Node) (func() error, []string, error) {
	type set struct {
		n  *scene3d.Node
		bp scenelod.BonePose
	}
	var sets []set
	var unknown []string
	bones := make([]string, 0, len(p.Bones))
	for bn := range p.Bones {
		bones = append(bones, bn)
	}
	slices.Sort(bones)
	for _, bn := range bones {
		n, ok := joints[bn]
		if !ok {
			unknown = append(unknown, bn)
			continue
		}
		sets = append(sets, set{n, p.Bones[bn]})
	}
	if len(sets) == 0 {
		return nil, nil, fmt.Errorf("pose %q names no joint of the model", name)
	}
	return func() error {
		for _, s := range sets {
			s.n.SetLocal(scenelod.ResolveBonePose(s.n.Local, s.bp))
		}
		return nil
	}, unknown, nil
}

// dropFaceJoints removes from each glTF skin of b the joints bakes fully stand in for, as ShapesFromPoses describes, and records them in rep.
func dropFaceJoints(b *scenemodel.Built, bakes []poseBake, posers []func() error, rep *FromPosesReport) {
	// shaped reports, per part, which vertices some shape moves.
	shaped := map[scenecore3.DrawablePart][]bool{}
	for _, pb := range bakes {
		for i, jp := range pb.rest {
			s := shaped[jp.dp]
			if s == nil {
				s = make([]bool, len(pb.moved[i]))
				shaped[jp.dp] = s
			}
			for v, w := range pb.moved[i] {
				if w > 1e-6 {
					s[v] = true
				}
			}
		}
	}
	var skins []*scenemodel.Skin
	users := map[*scenemodel.Skin][]*scenemodel.Drawable{}
	for _, d := range b.Drawables {
		if d == nil || d.Skin == nil || len(d.Skin.Joints) == 0 || d.Skin.WorldSpace || d.Skin.Doc != nil {
			continue
		}
		if _, ok := users[d.Skin]; !ok {
			skins = append(skins, d.Skin)
		}
		users[d.Skin] = append(users[d.Skin], d)
	}
	restore := scenecore5.SnapshotNodeLocals(b)
	defer restore()
	for _, src := range skins {
		restore()
		restM := scenecore2.SkinRestJointMatrices(src)
		rest := src.JointMatrices(nil, nil)
		moved := make([]bool, len(src.Joints))
		for _, poser := range posers {
			restore()
			if poser() != nil {
				continue
			}
			for j, m := range src.JointMatrices(nil, nil) {
				if !m.ApproxEqual(rest[j], 1e-6) {
					moved[j] = true
				}
			}
		}
		restore()
		if !slices.Contains(moved, true) {
			continue
		}

		// A moved joint is a candidate when every vertex weighted to it, and every vertex of a rigid drawable under it, is shaped.
		removed := slices.Clone(moved)
		for _, d := range users[src] {
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.Skin == nil || !scenecore2.SkinLengthsMatch(p) {
					continue
				}
				s := shaped[scenecore3.DrawablePart{D: d, Pi: pi}]
				for v := range p.Skin.Joints {
					if s != nil && s[v] {
						continue
					}
					for k, w := range [4]float32{p.Skin.Weights[v].X, p.Skin.Weights[v].Y, p.Skin.Weights[v].Z, p.Skin.Weights[v].W} {
						if j := int(p.Skin.Joints[v][k]); w > 0 && j < len(removed) {
							removed[j] = false
						}
					}
				}
			}
		}
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || partsSkinned(d) {
				continue
			}
			whole := true
			for pi := range d.Parts {
				s := shaped[scenecore3.DrawablePart{D: d, Pi: pi}]
				if s == nil || slices.Contains(s, false) {
					whole = false
				}
			}
			if whole {
				continue
			}
			for j, n := range src.Joints {
				if removed[j] && n != nil && nodeUnder(d.Node, n) {
					removed[j] = false
				}
			}
		}

		bl := scenelod.NewBoneLODSkin(src)
		var target []int
		for {
			target = bl.Settle(removed)
			changed := false
			for j, n := range src.Joints {
				if !removed[j] {
					continue
				}
				keep := !restM[j].ApproxEqual(restM[target[j]], 1e-5)
				for k, c := range src.Joints {
					if !keep && !removed[k] && k != j && c != nil && nodeUnder(c, n) {
						keep = true
					}
				}
				if keep {
					removed[j], changed = false, true
				}
			}
			if !changed {
				break
			}
		}
		for j, n := range src.Joints {
			if !moved[j] || n == nil {
				continue
			}
			if removed[j] {
				rep.DroppedJoints = append(rep.DroppedJoints, n.Name)
				rep.dropped = append(rep.dropped, n)
			} else {
				rep.KeptJoints = append(rep.KeptJoints, n.Name)
			}
		}
		if !slices.Contains(removed, true) {
			continue
		}

		sub := &scenemodel.Skin{Name: src.Name, Object: src.Object, Node: src.Node, Drawable: src.Drawable, Radius: src.Radius}
		local := make([]uint16, len(src.Joints))
		for j, n := range src.Joints {
			if removed[j] {
				continue
			}
			local[j] = uint16(len(sub.Joints))
			sub.Joints = append(sub.Joints, n)
			sub.InverseBind = append(sub.InverseBind, scenelod.SkinInverseBind(src, j))
			if len(src.JointNodes) == len(src.Joints) {
				sub.JointNodes = append(sub.JointNodes, src.JointNodes[j])
			}
		}
		for _, d := range users[src] {
			for pi := range d.Parts {
				ps := d.Parts[pi].Skin
				if ps == nil {
					continue
				}
				out := &scenemodel.PartSkin{Joints: make([][4]uint16, len(ps.Joints)), Weights: make([]math3d.Vec4, len(ps.Weights))}
				for v := range ps.Joints {
					js, ws, n := scenelod.FoldInfluences(ps.Joints[v], ps.Weights[v], target)
					var sum float32
					for k := range n {
						sum += ws[k]
					}
					for k := range n {
						if int(js[k]) < len(local) {
							js[k] = local[js[k]]
						}
						if sum > 0 {
							ws[k] /= sum
						}
					}
					out.Joints[v] = js
					out.Weights[v] = math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
				}
				d.Parts[pi].Skin = out
			}
			d.Skin = sub
		}
	}
}

// partsSkinned reports whether any part of d is skinned.
func partsSkinned(d *scenemodel.Drawable) bool {
	for pi := range d.Parts {
		if scenecore2.PartSkinned(d, &d.Parts[pi]) {
			return true
		}
	}
	return false
}

// nodeUnder reports whether n is a proper descendant of anc.
func nodeUnder(n, anc *scene3d.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p == anc {
			return true
		}
	}
	return false
}
