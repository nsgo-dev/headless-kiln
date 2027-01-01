package animconstraints

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// DeformOnlyOptions configures DeformOnlyGLB.
type DeformOnlyOptions struct {
	// Keep names bones to keep although no vertex is weighted to them, such as sockets and attach points.
	Keep []string
}

// DeformOnlyReport summarizes DeformOnlyGLB.
type DeformOnlyReport struct {
	// Removed names the bones stripped, in node order.
	Removed []string `json:"removed"`
	// Kept names the unweighted bones Keep held on to.
	Kept []string `json:"kept,omitempty"`
	// Joints counts the distinct joints left across every skin.
	Joints int `json:"joints"`
	// Reparented names the nodes moved to their nearest surviving ancestor.
	Reparented []string `json:"reparented,omitempty"`
	// BakedChannels counts the channels resampled so reparented nodes keep their world motion.
	BakedChannels int `json:"bakedChannels,omitempty"`
	// DroppedChannels counts the channels of removed bones.
	DroppedChannels int `json:"droppedChannels,omitempty"`
	// DroppedClips names the clips that animated only removed bones.
	DroppedClips []string `json:"droppedClips,omitempty"`
}

// ErrNotAJoint reports a DeformOnlyOptions.Keep name that no skin joint has.
var ErrNotAJoint = errors.New("not a joint of any skin")

// deformOnlyShearTol is how far from orthogonal a collapsed transform's axes may be before a reparented node cannot express it as translation, rotation and scale.
const deformOnlyShearTol = 1e-4

// DeformOnlyGLB strips the skin joints no vertex is weighted to (control, IK target, pole and helper bones) from glb, the way Blender's glTF and FBX exporters do with Deform Bones Only. Surviving nodes are reparented to their nearest surviving ancestor with their world rest transform unchanged, and every clip is baked so they keep their world motion at each of its key times. Skin joint lists, inverse bind matrices and JOINTS_n indices are remapped. When nothing would be removed the input is returned unchanged.
func DeformOnlyGLB(glb []byte, opts DeformOnlyOptions) ([]byte, DeformOnlyReport, error) {
	rep := DeformOnlyReport{Removed: []string{}}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, err
	}
	nodes := doc.Nodes
	isJoint := make([]bool, len(nodes))
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < len(nodes) {
				isJoint[j] = true
			}
		}
	}

	// A joint deforms when some vertex bound to its skin carries weight on it; the joints of a skin no mesh uses are all kept.
	deform := make([]bool, len(nodes))
	skinUsed := make([]bool, len(doc.Skins))
	for _, n := range nodes {
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || n.Skin < 0 || n.Skin >= len(doc.Skins) {
			continue
		}
		skinUsed[n.Skin] = true
		sk := doc.Skins[n.Skin]
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for set, js := range p.Joints {
				if set >= len(p.Weights) {
					break
				}
				ws := p.Weights[set]
				for v := range min(len(js), len(ws)) {
					w := [4]float32{ws[v].X, ws[v].Y, ws[v].Z, ws[v].W}
					for c := range 4 {
						if w[c] > 0 && int(js[v][c]) < len(sk.Joints) {
							if j := sk.Joints[js[v][c]]; j >= 0 && j < len(nodes) {
								deform[j] = true
							}
						}
					}
				}
			}
		}
	}
	for si, sk := range doc.Skins {
		if !skinUsed[si] {
			for _, j := range sk.Joints {
				if j >= 0 && j < len(nodes) {
					deform[j] = true
				}
			}
		}
	}

	keep := make([]bool, len(nodes))
	for _, name := range opts.Keep {
		found := false
		for i, n := range nodes {
			if isJoint[i] && n.Name == name {
				keep[i], found = true, true
			}
		}
		if !found {
			return nil, rep, fmt.Errorf("%w: %q", ErrNotAJoint, name)
		}
	}
	remove := make([]bool, len(nodes))
	var removed []int
	for i, n := range nodes {
		pure := n.Mesh < 0 && n.Skin < 0 && n.Camera < 0 && n.Light < 0
		switch {
		case !isJoint[i] || deform[i]:
		case keep[i]:
			rep.Kept = append(rep.Kept, n.Name)
		case pure:
			remove[i] = true
			removed = append(removed, i)
			rep.Removed = append(rep.Removed, n.Name)
		}
	}
	if len(removed) == 0 {
		rep.Joints = countJoints(doc, remove)
		return glb, rep, nil
	}

	ed, err := newDeformEditor(glb)
	if err != nil {
		return nil, rep, err
	}
	if len(ed.nodes) != len(nodes) || len(ed.skins) != len(doc.Skins) || len(ed.meshes) != len(doc.Meshes) || len(ed.animations) != len(doc.Animations) {
		return nil, rep, errors.New("the decoded glTF does not match its JSON")
	}
	if raw, ok := ed.doc["extensions"]; ok {
		var exts map[string]json.RawMessage
		if err := json.Unmarshal(raw, &exts); err == nil {
			for name := range exts {
				if strings.HasPrefix(name, "VRM") {
					return nil, rep, fmt.Errorf("cannot strip bones from a model with the %s extension, which refers to nodes by index", name)
				}
			}
		}
	}
	for ai, a := range ed.animations {
		var chans []json.RawMessage
		if raw, ok := a["channels"]; ok {
			if err := json.Unmarshal(raw, &chans); err != nil {
				return nil, rep, fmt.Errorf("animation %d: %w", ai, err)
			}
		}
		if len(chans) != len(doc.Animations[ai].Channels) {
			return nil, rep, fmt.Errorf("animation %d has channels without a node target, which stripping bones cannot remap", ai)
		}
		for _, ch := range doc.Animations[ai].Channels {
			if ch.TargetNode < 0 {
				return nil, rep, fmt.Errorf("animation %d has channels without a node target, which stripping bones cannot remap", ai)
			}
		}
	}

	// New node indices, parents and the removed nodes between each reparented node and its new parent.
	newIndex := make([]int, len(nodes))
	next := 0
	for i := range nodes {
		newIndex[i] = -1
		if !remove[i] {
			newIndex[i] = next
			next++
		}
	}
	chains := map[int][]int{}
	for i, n := range nodes {
		if remove[i] || n.Parent < 0 || !remove[n.Parent] {
			continue
		}
		chain := []int{i}
		for p := n.Parent; p >= 0 && remove[p]; p = nodes[p].Parent {
			chain = append(chain, p)
		}
		slices.Reverse(chain)
		chains[i] = chain
		rep.Reparented = append(rep.Reparented, n.Name)
	}
	reparented := slices.Sorted(func(yield func(int) bool) {
		for i := range chains {
			if !yield(i) {
				return
			}
		}
	})

	// Rest transforms of the reparented nodes.
	newRest := map[int]dtrs{}
	for _, i := range reparented {
		m := dm4Identity()
		for _, c := range chains[i] {
			m = m.Mul(restLocal(nodes[c]))
		}
		tr, ok := m.decompose()
		if !ok {
			return nil, rep, fmt.Errorf("node %q: the removed bones above it shear or collapse its rest transform", nodes[i].Name)
		}
		newRest[i] = tr
	}

	// Bake every clip.
	var entries []animcore.AsliceAnimEntry
	for ai := range doc.Animations {
		a := &doc.Animations[ai]
		byNode := map[int][]int{}
		for ci, ch := range a.Channels {
			byNode[ch.TargetNode] = append(byNode[ch.TargetNode], ci)
		}
		clip := animcore.AsliceClip{Name: a.Name}
		for _, ch := range a.Channels {
			n := ch.TargetNode
			if remove[n] {
				rep.DroppedChannels++
				continue
			}
			if _, re := chains[n]; re && ch.Path != gltf.PathWeights {
				continue
			}
			clip.Channels = append(clip.Channels, animcore.AsliceChannel{Node: newIndex[n], Path: string(ch.Path), Interpolation: string(ch.Interpolation), Times: slices.Clone(ch.Times), Values: slices.Clone(ch.Values), Stride: ch.Stride})
		}
		for _, n := range reparented {
			baked, err := bakeReparented(nodes, a, byNode, chains[n], newRest[n])
			if err != nil {
				return nil, rep, fmt.Errorf("clip %q: %w", a.Name, err)
			}
			for _, b := range baked {
				b.Node = newIndex[n]
				clip.Channels = append(clip.Channels, b)
				rep.BakedChannels++
			}
		}
		if len(clip.Channels) == 0 {
			rep.DroppedClips = append(rep.DroppedClips, a.Name)
			continue
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &clip})
	}

	// Hierarchy.
	var expand func(kids []int) []int
	expand = func(kids []int) []int {
		var out []int
		for _, c := range kids {
			if c < 0 || c >= len(nodes) {
				continue
			}
			if remove[c] {
				out = append(out, expand(nodes[c].Children)...)
			} else {
				out = append(out, newIndex[c])
			}
		}
		return out
	}
	var outNodes []map[string]json.RawMessage
	for i, raw := range ed.nodes {
		if remove[i] {
			continue
		}
		if kids := expand(nodes[i].Children); len(kids) > 0 {
			raw["children"] = mustJSON(kids)
		} else {
			delete(raw, "children")
		}
		if tr, ok := newRest[i]; ok {
			delete(raw, "matrix")
			raw["translation"] = mustJSON(tr.t32())
			raw["rotation"] = mustJSON(tr.r32())
			raw["scale"] = mustJSON(tr.s32())
		}
		outNodes = append(outNodes, raw)
	}
	ed.nodes = outNodes
	for si, sc := range ed.scenes {
		var roots []int
		if raw, ok := sc["nodes"]; ok {
			if err := json.Unmarshal(raw, &roots); err != nil {
				return nil, rep, fmt.Errorf("scene %d: %w", si, err)
			}
		}
		sc["nodes"] = mustJSON(expand(roots))
	}

	// Skins.
	jointRemap := make([][]int, len(doc.Skins))
	for si, sk := range doc.Skins {
		remap := make([]int, len(sk.Joints))
		var joints []int
		var ibms []float32
		changed := false
		for k, j := range sk.Joints {
			remap[k] = -1
			if j < 0 || j >= len(nodes) || remove[j] {
				changed = true
				continue
			}
			remap[k] = len(joints)
			joints = append(joints, newIndex[j])
			if len(sk.InverseBindMatrices) == len(sk.Joints) {
				ibms = append(ibms, sk.InverseBindMatrices[k][:]...)
			}
		}
		if len(joints) == 0 {
			return nil, rep, fmt.Errorf("skin %d would lose every joint", si)
		}
		ed.skins[si]["joints"] = mustJSON(joints)
		if changed {
			jointRemap[si] = remap
			if _, ok := ed.skins[si]["inverseBindMatrices"]; ok && len(ibms) > 0 {
				ed.skins[si]["inverseBindMatrices"] = mustJSON(ed.appendFloats(ibms, "MAT4", 0))
			}
		}
		if s := sk.Skeleton; s >= 0 && s < len(nodes) {
			for s >= 0 && remove[s] {
				s = nodes[s].Parent
			}
			if s >= 0 {
				ed.skins[si]["skeleton"] = mustJSON(newIndex[s])
			} else {
				delete(ed.skins[si], "skeleton")
			}
		}
	}

	// JOINTS_n of the meshes bound to a remapped skin.
	meshSkin := make([]int, len(doc.Meshes))
	for i := range meshSkin {
		meshSkin[i] = -1
	}
	for _, n := range nodes {
		if n.Mesh < 0 || n.Mesh >= len(doc.Meshes) || n.Skin < 0 || n.Skin >= len(doc.Skins) || jointRemap[n.Skin] == nil {
			continue
		}
		if prev := meshSkin[n.Mesh]; prev >= 0 && prev != n.Skin {
			return nil, rep, fmt.Errorf("mesh %d is bound to skins %d and %d, whose joints are remapped differently", n.Mesh, prev, n.Skin)
		}
		meshSkin[n.Mesh] = n.Skin
	}
	for mi, si := range meshSkin {
		if si < 0 {
			continue
		}
		if err := ed.remapMeshJoints(mi, doc.Meshes[mi], jointRemap[si]); err != nil {
			return nil, rep, fmt.Errorf("mesh %d: %w", mi, err)
		}
	}

	packed, err := ed.pack()
	if err != nil {
		return nil, rep, err
	}
	out, err := animslice.AsliceRepackGLB(packed, entries)
	if err != nil {
		return nil, rep, err
	}
	if len(entries) == 0 {
		if out, err = dropEmptyAnimations(out); err != nil {
			return nil, rep, err
		}
	}
	rep.Joints = countJoints(doc, remove)
	return out, rep, nil
}

// countJoints counts the distinct joints of doc's skins that remove leaves.
func countJoints(doc *gltf.Document, remove []bool) int {
	seen := map[int]bool{}
	for _, sk := range doc.Skins {
		for _, j := range sk.Joints {
			if j >= 0 && j < len(remove) && !remove[j] {
				seen[j] = true
			}
		}
	}
	return len(seen)
}

// bakeReparented resamples a reparented node's local transform, the product of the removed bones above it and its own, at every key time of a. It returns no channels when a moves nothing in chain, and leaves out each path that stays at rest.
func bakeReparented(nodes []gltf.Node, a *gltf.Animation, byNode map[int][]int, chain []int, rest dtrs) ([]animcore.AsliceChannel, error) {
	var contrib []int
	for _, c := range chain {
		for _, ci := range byNode[c] {
			if a.Channels[ci].Path != gltf.PathWeights {
				contrib = append(contrib, ci)
			}
		}
	}
	if len(contrib) == 0 {
		return nil, nil
	}
	step := true
	for _, ci := range contrib {
		step = step && a.Channels[ci].Interpolation == gltf.InterpolationStep
	}
	// Every key time of the clip, so the whole skeleton matches wherever any of it was keyed.
	var times []float32
	for _, ch := range a.Channels {
		if ch.Path != gltf.PathWeights {
			times = append(times, ch.Times...)
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	times = slices.Compact(times)
	interp := string(gltf.InterpolationLinear)
	if step {
		interp = string(gltf.InterpolationStep)
	}

	samples := make([]dtrs, len(times))
	for k, t := range times {
		m := dm4Identity()
		for _, c := range chain {
			n := nodes[c]
			if n.HasMatrix {
				m = m.Mul(restLocal(n))
				continue
			}
			tr := dtrs{
				t: [3]float64{float64(n.Translation.X), float64(n.Translation.Y), float64(n.Translation.Z)},
				r: [4]float64{float64(n.Rotation.X), float64(n.Rotation.Y), float64(n.Rotation.Z), float64(n.Rotation.W)},
				s: [3]float64{float64(n.Scale.X), float64(n.Scale.Y), float64(n.Scale.Z)},
			}
			for _, ci := range byNode[c] {
				s := a.Channels[ci].Sample(t)
				switch s.Path {
				case gltf.PathTranslation:
					tr.t = [3]float64{float64(s.Translation.X), float64(s.Translation.Y), float64(s.Translation.Z)}
				case gltf.PathRotation:
					tr.r = [4]float64{float64(s.Rotation.X), float64(s.Rotation.Y), float64(s.Rotation.Z), float64(s.Rotation.W)}
				case gltf.PathScale:
					tr.s = [3]float64{float64(s.Scale.X), float64(s.Scale.Y), float64(s.Scale.Z)}
				}
			}
			m = m.Mul(tr.matrix())
		}
		tr, ok := m.decompose()
		if !ok {
			return nil, fmt.Errorf("node %q at %gs: the removed bones above it shear or collapse its transform", nodes[chain[len(chain)-1]].Name, t)
		}
		if k > 0 && quatDot(tr.r, samples[k-1].r) < 0 {
			tr.r = [4]float64{-tr.r[0], -tr.r[1], -tr.r[2], -tr.r[3]}
		} else if k == 0 && quatDot(tr.r, rest.r) < 0 {
			tr.r = [4]float64{-tr.r[0], -tr.r[1], -tr.r[2], -tr.r[3]}
		}
		samples[k] = tr
	}

	var out []animcore.AsliceChannel
	emit := func(path string, stride int, value func(dtrs) []float64, restV []float64, rot bool) {
		vals := make([]float32, 0, len(times)*stride)
		moves := false
		for _, s := range samples {
			v := value(s)
			for i, x := range v {
				d := math.Abs(x - restV[i])
				if rot {
					d = 1 - math.Abs(quatDot(s.r, rest.r))
				}
				if d > 1e-7 {
					moves = true
				}
				vals = append(vals, float32(x))
			}
		}
		if moves {
			out = append(out, animcore.AsliceChannel{Path: path, Interpolation: interp, Times: slices.Clone(times), Values: vals, Stride: stride})
		}
	}
	emit("translation", 3, func(s dtrs) []float64 { return s.t[:] }, rest.t[:], false)
	emit("rotation", 4, func(s dtrs) []float64 { return s.r[:] }, rest.r[:], true)
	emit("scale", 3, func(s dtrs) []float64 { return s.s[:] }, rest.s[:], false)
	return out, nil
}

func quatDot(a, b [4]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3] }

// dtrs is a translation, unit rotation quaternion (x, y, z, w) and scale in float64.
type dtrs struct {
	t [3]float64
	r [4]float64
	s [3]float64
}

func (tr dtrs) t32() [3]float32 {
	return [3]float32{float32(tr.t[0]), float32(tr.t[1]), float32(tr.t[2])}
}

func (tr dtrs) r32() [4]float32 {
	return [4]float32{float32(tr.r[0]), float32(tr.r[1]), float32(tr.r[2]), float32(tr.r[3])}
}

func (tr dtrs) s32() [3]float32 {
	return [3]float32{float32(tr.s[0]), float32(tr.s[1]), float32(tr.s[2])}
}

// matrix is T * R * S, column-major like glTF.
func (tr dtrs) matrix() dm4 {
	x, y, z, w := tr.r[0], tr.r[1], tr.r[2], tr.r[3]
	if l := math.Sqrt(x*x + y*y + z*z + w*w); l > 0 {
		x, y, z, w = x/l, y/l, z/l, w/l
	}
	var m dm4
	m[0] = (1 - 2*(y*y+z*z)) * tr.s[0]
	m[1] = 2 * (x*y + z*w) * tr.s[0]
	m[2] = 2 * (x*z - y*w) * tr.s[0]
	m[4] = 2 * (x*y - z*w) * tr.s[1]
	m[5] = (1 - 2*(x*x+z*z)) * tr.s[1]
	m[6] = 2 * (y*z + x*w) * tr.s[1]
	m[8] = 2 * (x*z + y*w) * tr.s[2]
	m[9] = 2 * (y*z - x*w) * tr.s[2]
	m[10] = (1 - 2*(x*x+y*y)) * tr.s[2]
	m[12], m[13], m[14], m[15] = tr.t[0], tr.t[1], tr.t[2], 1
	return m
}

// dm4 is a column-major 4x4 affine matrix in float64.
type dm4 [16]float64

func dm4Identity() dm4 { return dm4{0: 1, 5: 1, 10: 1, 15: 1} }

func (a dm4) Mul(b dm4) dm4 {
	var m dm4
	for c := range 4 {
		for r := range 4 {
			var s float64
			for k := range 4 {
				s += a[k*4+r] * b[c*4+k]
			}
			m[c*4+r] = s
		}
	}
	return m
}

// decompose factors an affine matrix without shear into translation, rotation and scale, putting a reflection on the x scale.
func (m dm4) decompose() (dtrs, bool) {
	var tr dtrs
	tr.t = [3]float64{m[12], m[13], m[14]}
	cols := [3][3]float64{{m[0], m[1], m[2]}, {m[4], m[5], m[6]}, {m[8], m[9], m[10]}}
	for i := range 3 {
		l := math.Sqrt(cols[i][0]*cols[i][0] + cols[i][1]*cols[i][1] + cols[i][2]*cols[i][2])
		if l < 1e-12 {
			return tr, false
		}
		tr.s[i] = l
		for k := range 3 {
			cols[i][k] /= l
		}
	}
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	if math.Abs(dot(cols[0], cols[1])) > deformOnlyShearTol || math.Abs(dot(cols[0], cols[2])) > deformOnlyShearTol || math.Abs(dot(cols[1], cols[2])) > deformOnlyShearTol {
		return tr, false
	}
	cross := [3]float64{cols[0][1]*cols[1][2] - cols[0][2]*cols[1][1], cols[0][2]*cols[1][0] - cols[0][0]*cols[1][2], cols[0][0]*cols[1][1] - cols[0][1]*cols[1][0]}
	if dot(cross, cols[2]) < 0 {
		tr.s[0] = -tr.s[0]
		cols[0] = [3]float64{-cols[0][0], -cols[0][1], -cols[0][2]}
	}
	// Rotation matrix element (row r, column c) is cols[c][r].
	m00, m11, m22 := cols[0][0], cols[1][1], cols[2][2]
	var x, y, z, w float64
	switch tc := m00 + m11 + m22; {
	case tc > 0:
		s := 0.5 / math.Sqrt(tc+1)
		w = 0.25 / s
		x = (cols[1][2] - cols[2][1]) * s
		y = (cols[2][0] - cols[0][2]) * s
		z = (cols[0][1] - cols[1][0]) * s
	case m00 > m11 && m00 > m22:
		s := 2 * math.Sqrt(1+m00-m11-m22)
		w = (cols[1][2] - cols[2][1]) / s
		x = 0.25 * s
		y = (cols[1][0] + cols[0][1]) / s
		z = (cols[2][0] + cols[0][2]) / s
	case m11 > m22:
		s := 2 * math.Sqrt(1+m11-m00-m22)
		w = (cols[2][0] - cols[0][2]) / s
		x = (cols[1][0] + cols[0][1]) / s
		y = 0.25 * s
		z = (cols[2][1] + cols[1][2]) / s
	default:
		s := 2 * math.Sqrt(1+m22-m00-m11)
		w = (cols[0][1] - cols[1][0]) / s
		x = (cols[2][0] + cols[0][2]) / s
		y = (cols[2][1] + cols[1][2]) / s
		z = 0.25 * s
	}
	l := math.Sqrt(x*x + y*y + z*z + w*w)
	tr.r = [4]float64{x / l, y / l, z / l, w / l}
	return tr, true
}

// restLocal is n's rest local matrix in float64.
func restLocal(n gltf.Node) dm4 {
	if n.HasMatrix {
		var m dm4
		for i, v := range n.LocalMatrix {
			m[i] = float64(v)
		}
		return m
	}
	return dtrs{
		t: [3]float64{float64(n.Translation.X), float64(n.Translation.Y), float64(n.Translation.Z)},
		r: [4]float64{float64(n.Rotation.X), float64(n.Rotation.Y), float64(n.Rotation.Z), float64(n.Rotation.W)},
		s: [3]float64{float64(n.Scale.X), float64(n.Scale.Y), float64(n.Scale.Z)},
	}.matrix()
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// deformEditor holds the JSON sections of a GLB that stripping bones rewrites, and its BIN chunk.
type deformEditor struct {
	doc         map[string]json.RawMessage
	bin         []byte
	nodes       []map[string]json.RawMessage
	scenes      []map[string]json.RawMessage
	skins       []map[string]json.RawMessage
	meshes      []map[string]json.RawMessage
	bufferViews []map[string]json.RawMessage
	accessors   []map[string]json.RawMessage
	animations  []map[string]json.RawMessage
}

func newDeformEditor(glb []byte) (*deformEditor, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	ed := &deformEditor{}
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		ed.bin = slices.Clone(rest[8 : 8+bLen])
	}
	if err := json.Unmarshal(glb[20:20+jLen], &ed.doc); err != nil {
		return nil, err
	}
	for key, dst := range map[string]*[]map[string]json.RawMessage{
		"nodes": &ed.nodes, "scenes": &ed.scenes, "skins": &ed.skins, "meshes": &ed.meshes,
		"bufferViews": &ed.bufferViews, "accessors": &ed.accessors, "animations": &ed.animations,
	} {
		if raw, ok := ed.doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	return ed, nil
}

// appendAccessor appends raw as a new bufferView (with target, unless 0) and an accessor over it, returning the accessor index.
func (e *deformEditor) appendAccessor(raw []byte, componentType int, typ string, count, target int) int {
	for len(e.bin)%4 != 0 {
		e.bin = append(e.bin, 0)
	}
	bv := map[string]json.RawMessage{"buffer": mustJSON(0), "byteOffset": mustJSON(len(e.bin)), "byteLength": mustJSON(len(raw))}
	if target != 0 {
		bv["target"] = mustJSON(target)
	}
	e.bin = append(e.bin, raw...)
	e.bufferViews = append(e.bufferViews, bv)
	e.accessors = append(e.accessors, map[string]json.RawMessage{
		"bufferView": mustJSON(len(e.bufferViews) - 1), "componentType": mustJSON(componentType), "count": mustJSON(count), "type": mustJSON(typ),
	})
	return len(e.accessors) - 1
}

func (e *deformEditor) appendFloats(vals []float32, typ string, target int) int {
	raw := make([]byte, 0, 4*len(vals))
	for _, v := range vals {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
	}
	comps := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4, "MAT4": 16}[typ]
	return e.appendAccessor(raw, 5126, typ, len(vals)/comps, target)
}

// remapMeshJoints rewrites every JOINTS_n of mesh mi through remap, sending the removed joints, which carry no weight, to joint 0.
func (e *deformEditor) remapMeshJoints(mi int, mesh gltf.Mesh, remap []int) error {
	var prims []map[string]json.RawMessage
	if err := json.Unmarshal(e.meshes[mi]["primitives"], &prims); err != nil {
		return err
	}
	if len(prims) != len(mesh.Primitives) {
		return errors.New("the decoded primitives do not match the JSON")
	}
	for pi, prim := range prims {
		var attrs map[string]int
		if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
			return err
		}
		changed := false
		for set := 0; ; set++ {
			acc, ok := attrs["JOINTS_"+strconv.Itoa(set)]
			if !ok {
				break
			}
			p := mesh.Primitives[pi]
			if set >= len(p.Joints) || p.Joints[set] == nil {
				return fmt.Errorf("primitive %d: JOINTS_%d was not decoded", pi, set)
			}
			compType := 5123
			if acc >= 0 && acc < len(e.accessors) {
				_ = json.Unmarshal(e.accessors[acc]["componentType"], &compType)
			}
			js := p.Joints[set]
			var raw []byte
			for _, j := range js {
				for c := range 4 {
					k := 0
					if int(j[c]) < len(remap) && remap[j[c]] >= 0 {
						k = remap[j[c]]
					}
					if compType == 5121 {
						raw = append(raw, byte(k))
					} else {
						raw = binary.LittleEndian.AppendUint16(raw, uint16(k))
					}
				}
			}
			if compType != 5121 {
				compType = 5123
			}
			attrs["JOINTS_"+strconv.Itoa(set)] = e.appendAccessor(raw, compType, "VEC4", len(js), 34962)
			changed = true
		}
		if changed {
			prim["attributes"] = mustJSON(attrs)
		}
	}
	e.meshes[mi]["primitives"] = mustJSON(prims)
	return nil
}

func (e *deformEditor) pack() ([]byte, error) {
	for key, v := range map[string][]map[string]json.RawMessage{
		"nodes": e.nodes, "scenes": e.scenes, "skins": e.skins, "meshes": e.meshes, "bufferViews": e.bufferViews, "accessors": e.accessors,
	} {
		if _, ok := e.doc[key]; ok || len(v) > 0 {
			e.doc[key] = mustJSON(v)
		}
	}
	var buffers []map[string]json.RawMessage
	if raw, ok := e.doc["buffers"]; ok {
		if err := json.Unmarshal(raw, &buffers); err != nil {
			return nil, fmt.Errorf("buffers: %w", err)
		}
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	}
	buffers[0]["byteLength"] = mustJSON(len(e.bin))
	e.doc["buffers"] = mustJSON(buffers)
	jb, err := json.Marshal(e.doc)
	if err != nil {
		return nil, err
	}
	return animcore.PackAnimGLB(jb, e.bin), nil
}

// dropEmptyAnimations removes an empty animations array, which glTF does not allow.
func dropEmptyAnimations(glb []byte) ([]byte, error) {
	ed, err := newDeformEditor(glb)
	if err != nil {
		return nil, err
	}
	if len(ed.animations) > 0 {
		return glb, nil
	}
	delete(ed.doc, "animations")
	jb, err := json.Marshal(ed.doc)
	if err != nil {
		return nil, err
	}
	return animcore.PackAnimGLB(jb, ed.bin), nil
}
