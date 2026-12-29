package animbvh

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ErrBVHExportInput marks an ExportBVH failure caused by the input model or the options naming something it lacks, as opposed to a malformed file.
var ErrBVHExportInput = errors.New("bvh export")

// BVHRotateModes are the rotation channel orders ExportBVH writes, as the CHANNELS line lists them; native is the order Blender writes for quaternion bones.
var BVHRotateModes = []string{"native", "XYZ", "XZY", "YXZ", "YZX", "ZXY", "ZYX"}

// BVHUnits are the length units ExportBVH writes, in metres per unit.
var BVHUnits = map[string]float64{"m": 1, "cm": 0.01, "mm": 0.001, "in": 0.0254}

// BVHExportOptions selects what ExportBVH writes, after Blender's Motion Capture (.bvh) exporter.
type BVHExportOptions struct {
	// Clip names the animation to write, or gives its index; empty picks the model's only clip.
	Clip string
	// Root names the joint the hierarchy starts at; empty takes the skin's skeleton root.
	Root string
	// RotateMode is one of BVHRotateModes; empty is ZXY.
	RotateMode string
	// RootTransformOnly gives position channels to the root alone, so the other joints keep their rest offsets.
	RootTransformOnly bool
	// Unit is one of BVHUnits' keys; empty is m. Scale multiplies every length on top of it; 0 is 1.
	Unit  string
	Scale float64
	// FPS is the sampling rate; 0 is 30.
	FPS float64
	// Start and End bound the written range in seconds; End 0 runs to the clip's end.
	Start, End float64
}

// BVHExportReport describes a written BVH file.
type BVHExportReport struct {
	Clip       string   `json:"clip"`
	Root       string   `json:"root"`
	Joints     []string `json:"joints"`
	EndSites   int      `json:"endSites"`
	Channels   int      `json:"channels"`
	Frames     int      `json:"frames"`
	FPS        float64  `json:"fps"`
	FrameTime  float64  `json:"frameTime"`
	RotateMode string   `json:"rotateMode"`
	Unit       string   `json:"unit"`
	Scale      float64  `json:"scale"`
	Start      float64  `json:"start"`
	End        float64  `json:"end"`
}

func bvhInputf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBVHExportInput, fmt.Sprintf(format, args...))
}

// ExportBVH writes one clip of a skinned glTF model as a BVH motion capture, as Blender's File > Export > Motion Capture (.bvh) does for an armature's action. The hierarchy holds the skin joints under the root, each joint's OFFSET being its rest head relative to its parent's in model axes (the root's from the model origin), and an End Site on every leaf at its tail, as bvhEndSite places it. Each frame turns a joint by its model-space rotation relative to its rest rotation, decomposed into Euler angles in the chosen order and kept continuous from frame to frame, and moves the root (and, unless RootTransformOnly, every joint) to its sampled position, so ParseBVH poses every joint where the clip puts it. Lengths are written in Unit times Scale; values have six decimals.
func ExportBVH(doc *gltf.Document, o BVHExportOptions) ([]byte, BVHExportReport, error) {
	var rep BVHExportReport
	if o.RotateMode == "" {
		o.RotateMode = "ZXY"
	}
	if !slices.Contains(BVHRotateModes, o.RotateMode) {
		return nil, rep, fmt.Errorf("bvh export: rotate mode must be one of %s, got %q", strings.Join(BVHRotateModes, ", "), o.RotateMode)
	}
	if o.Unit == "" {
		o.Unit = "m"
	}
	perUnit, ok := BVHUnits[o.Unit]
	if !ok {
		return nil, rep, fmt.Errorf("bvh export: unit must be m, cm, mm or in, got %q", o.Unit)
	}
	if o.Scale == 0 {
		o.Scale = 1
	}
	if o.FPS == 0 {
		o.FPS = 30
	}
	if !(o.Scale > 0) || math.IsInf(o.Scale, 0) || !(o.FPS > 0) || math.IsInf(o.FPS, 0) || !(o.Start >= 0) || math.IsInf(o.Start, 0) || !(o.End >= 0) || math.IsInf(o.End, 0) {
		return nil, rep, fmt.Errorf("bvh export: scale and fps must be positive and start and end non-negative, got scale %v, fps %v, start %v, end %v", o.Scale, o.FPS, o.Start, o.End)
	}
	order := o.RotateMode
	if order == "native" {
		order = "ZYX"
	}
	lengthScale := o.Scale / perUnit

	if len(doc.Skins) == 0 {
		return nil, rep, bvhInputf("the model has no skin, so there is no skeleton to write")
	}
	// Building the rig checks the node hierarchy is a forest before anything walks it.
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("bvh export: %w", err)
	}
	ai, err := bvhClip(doc, o.Clip)
	if err != nil {
		return nil, rep, err
	}
	parentOf := nodeParents(doc)
	joints, err := bvhJoints(doc, parentOf, o.Root)
	if err != nil {
		return nil, rep, err
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("bvh export: %w", err)
	}
	player.SetLoop(false)
	if err := player.Play(ai); err != nil {
		return nil, rep, fmt.Errorf("bvh export: %w", err)
	}
	dur := player.Duration().Seconds()
	end := o.End
	if end == 0 {
		end = dur
	}
	if o.Start > dur || end < o.Start || end > dur+1e-6 {
		return nil, rep, bvhInputf("range %gs to %gs is outside clip %q, which runs 0s to %gs", o.Start, end, bvhClipName(doc, ai), dur)
	}
	frames := scenecore2.FramesWithin(end-o.Start, o.FPS) + 1

	n := len(doc.Nodes)
	restLocal := make([]affine, n)
	for i := range n {
		restLocal[i] = affineOf(rig.RestTransform(i))
	}
	restWorld := worldAffines(parentOf, restLocal)

	// Hierarchy: names, parents within the exported joints, offsets and end sites.
	names := bvhNames(doc, joints)
	index := map[int]int{}
	for k, j := range joints {
		index[j] = k
	}
	parent := make([]int, len(joints))
	children := make([][]int, len(joints))
	for k, j := range joints {
		parent[k] = -1
		for p := parentOf[j]; p >= 0; p = parentOf[p] {
			if pk, ok := index[p]; ok {
				parent[k] = pk
				children[pk] = append(children[pk], k)
				break
			}
		}
	}
	restRot := make([]mat3, len(joints))
	offsets := make([]Vec, len(joints))
	for k, j := range joints {
		restRot[k] = restWorld[j].m.rotation()
		head := restWorld[j].t
		if parent[k] >= 0 {
			head = head.Sub(restWorld[joints[parent[k]]].t)
		}
		offsets[k] = head
	}

	ends := newBVHEnds(doc, rig)
	var sb strings.Builder
	sb.WriteString("HIERARCHY\n")
	channels := 0
	endSites := 0
	var write func(k, depth int)
	write = func(k, depth int) {
		ind := strings.Repeat("\t", depth)
		kw := "JOINT"
		if parent[k] < 0 {
			kw = "ROOT"
		}
		fmt.Fprintf(&sb, "%s%s %s\n%s{\n", ind, kw, names[k], ind)
		fmt.Fprintf(&sb, "%s\tOFFSET %s\n", ind, bvhVec(offsets[k].Scale(lengthScale)))
		rot := fmt.Sprintf("%crotation %crotation %crotation", order[0], order[1], order[2])
		if parent[k] < 0 || !o.RootTransformOnly {
			fmt.Fprintf(&sb, "%s\tCHANNELS 6 Xposition Yposition Zposition %s\n", ind, rot)
			channels += 6
		} else {
			fmt.Fprintf(&sb, "%s\tCHANNELS 3 %s\n", ind, rot)
			channels += 3
		}
		for _, c := range children[k] {
			write(c, depth+1)
		}
		if len(children[k]) == 0 {
			tail := ends.tail(joints[k], parentOf[joints[k]], restWorld)
			fmt.Fprintf(&sb, "%s\tEnd Site\n%s\t{\n%s\t\tOFFSET %s\n%s\t}\n", ind, ind, ind, bvhVec(tail.Scale(lengthScale)), ind)
			endSites++
		}
		fmt.Fprintf(&sb, "%s}\n", ind)
	}
	// Joints are in hierarchy order with the root first, so writing it writes them all; the motion follows the same depth-first order.
	var dfs []int
	var walk func(k int)
	walk = func(k int) {
		dfs = append(dfs, k)
		for _, c := range children[k] {
			walk(c)
		}
	}
	walk(0)
	write(0, 0)

	frameTime := 1 / o.FPS
	fmt.Fprintf(&sb, "MOTION\nFrames: %d\nFrame Time: %s\n", frames, bvhNum(frameTime))
	local := make([]affine, n)
	prev := make([]Vec, len(joints))
	gRot := make([]mat3, len(joints))
	gPos := make([]Vec, len(joints))
	row := make([]string, 0, channels)
	for f := range frames {
		t := min(o.Start+float64(f)/o.FPS, dur)
		player.Seek(time.Duration(math.Round(t * float64(time.Second))))
		for i := range n {
			local[i] = affineOf(player.LocalTransform(i))
		}
		world := worldAffines(parentOf, local)
		row = row[:0]
		for _, k := range dfs {
			j := joints[k]
			gRot[k] = world[j].m.rotation().Mul(restRot[k].transpose())
			gPos[k] = world[j].t
			var lr mat3
			var lp Vec
			if p := parent[k]; p >= 0 {
				lr = gRot[p].transpose().Mul(gRot[k])
				lp = gRot[p].transpose().Apply(gPos[k].Sub(gPos[p]))
			} else {
				lr = gRot[k]
				lp = gPos[k]
			}
			if parent[k] < 0 || !o.RootTransformOnly {
				lp = lp.Scale(lengthScale)
				row = append(row, bvhNum(lp[0]), bvhNum(lp[1]), bvhNum(lp[2]))
			}
			e := eulerFromMat(lr, order, prev[k], f > 0)
			prev[k] = e
			for _, a := range e {
				row = append(row, bvhNum(a*180/math.Pi))
			}
		}
		sb.WriteString(strings.Join(row, " "))
		sb.WriteByte('\n')
	}

	rep = BVHExportReport{
		Clip: bvhClipName(doc, ai), Root: names[0], EndSites: endSites, Channels: channels, Frames: frames,
		FPS: o.FPS, FrameTime: frameTime, RotateMode: o.RotateMode, Unit: o.Unit, Scale: o.Scale, Start: o.Start, End: min(o.Start+float64(frames-1)/o.FPS, dur),
	}
	for _, k := range dfs {
		rep.Joints = append(rep.Joints, names[k])
	}
	return []byte(sb.String()), rep, nil
}

// bvhEnds places the End Sites of leaf joints: skin holds the rest positions of the vertices weighted most to each joint, low and high the height range of all of them.
type bvhEnds struct {
	rig       *anim3d.Rig
	skin      map[int][]Vec
	low, high float64
}

func newBVHEnds(doc *gltf.Document, rig *anim3d.Rig) *bvhEnds {
	e := &bvhEnds{rig: rig, skin: map[int][]Vec{}, low: math.Inf(1), high: math.Inf(-1)}
	animclipedit.RestSkin(doc, animclipedit.NewRigPose(rig), func(p math3d.Vec3, j int, _ float32) {
		v := VecOf(p)
		e.skin[j] = append(e.skin[j], v)
		e.low, e.high = min(e.low, v[1]), max(e.high, v[1])
	})
	return e
}

// tail is the offset from leaf joint j, under parent p, to its End Site in model axes. A foot or toe, whose skin stands on the model's lowest point, ends on the ground under its tip, which is where a reader of the file finds the floor, whatever way the joint points. Of the others, a joint whose parent points its +Y at it belongs to a rig that points along its bones, so its bone ends on its own +Y, as far on as its parent is back. On any other rig +Y says nothing of the bone, so it ends at its skin's farthest point along the way its parent runs, or without skin as far on as its parent is back.
func (e *bvhEnds) tail(j, p int, world []affine) Vec {
	rest := e.rig.RestTransform(j)
	head := world[j].t
	skin := e.skin[j]
	if low, tip := bvhLowTip(head, skin); p >= 0 && len(skin) > 0 && head[1]+low < e.low+0.02*(e.high-e.low) {
		return Vec{tip[0], low, tip[2]}
	}
	if p < 0 || rest.Pos.Len() < 1e-6 || scenecore2.PointsAlongY(rest) {
		return world[j].Apply(VecOf(scenecore2.LeafTail(rest, p < 0))).Sub(head)
	}
	dir := head.Sub(world[p].t)
	reach := dir.Len()
	dir = dir.Norm()
	far := 0.0
	for _, v := range skin {
		far = max(far, v.Sub(head).Dot(dir))
	}
	if far < 1e-6 {
		far = reach
		if dir[1] < 0 && head[1] >= e.low {
			// Never under the floor the skinned model stands on.
			far = min(far, (head[1]-e.low)/-dir[1])
		}
	}
	return dir.Scale(far)
}

// bvhLowTip is how far the lowest of skin lies above head, negative below it, and the offset from head to the vertex of skin farthest from it over the ground.
func bvhLowTip(head Vec, skin []Vec) (low float64, tip Vec) {
	low = math.Inf(1)
	for _, v := range skin {
		d := v.Sub(head)
		low = min(low, d[1])
		if math.Hypot(d[0], d[2]) > math.Hypot(tip[0], tip[2]) {
			tip = d
		}
	}
	return low, tip
}

// bvhClip finds the animation sel names, or whose index it gives, or the only one when sel is empty.
func bvhClip(doc *gltf.Document, sel string) (int, error) {
	if len(doc.Animations) == 0 {
		return 0, bvhInputf("the model has no animation clips")
	}
	var names []string
	for i := range doc.Animations {
		names = append(names, bvhClipName(doc, i))
	}
	if sel == "" {
		if len(doc.Animations) > 1 {
			return 0, bvhInputf("the model has %d clips (%s); name one with -clip", len(names), strings.Join(names, ", "))
		}
		return 0, nil
	}
	for i := range doc.Animations {
		if doc.Animations[i].Name == sel {
			return i, nil
		}
	}
	if i, err := strconv.Atoi(sel); err == nil && i >= 0 && i < len(doc.Animations) {
		return i, nil
	}
	return 0, bvhInputf("no clip %q (clips: %s)", sel, strings.Join(names, ", "))
}

// bvhClipName is animation i's name, or its index for an unnamed one.
func bvhClipName(doc *gltf.Document, i int) string {
	if n := doc.Animations[i].Name; n != "" {
		return n
	}
	return strconv.Itoa(i)
}

// bvhJoints returns the skin joints (of every skin) at and under the root in hierarchy order, the root first: the named one, else the first skin's skeleton root, else the one top joint all the others hang from.
func bvhJoints(doc *gltf.Document, parentOf []int, root string) ([]int, error) {
	in := make([]bool, len(doc.Nodes))
	for _, s := range doc.Skins {
		for _, j := range s.Joints {
			if j >= 0 && j < len(in) {
				in[j] = true
			}
		}
	}
	top := -1
	switch {
	case root != "":
		for i, nd := range doc.Nodes {
			if in[i] && nd.Name == root {
				top = i
				break
			}
		}
		if top < 0 {
			var all []string
			for i, nd := range doc.Nodes {
				if in[i] {
					all = append(all, nd.Name)
				}
			}
			return nil, bvhInputf("no skin joint %q (joints: %s)", root, listJoints(all))
		}
	case doc.Skins[0].Skeleton >= 0 && doc.Skins[0].Skeleton < len(in) && in[doc.Skins[0].Skeleton]:
		top = doc.Skins[0].Skeleton
	default:
		var roots []string
		for i := range doc.Nodes {
			if !in[i] {
				continue
			}
			isRoot := true
			for p := parentOf[i]; p >= 0; p = parentOf[p] {
				if in[p] {
					isRoot = false
					break
				}
			}
			if isRoot {
				if top < 0 {
					top = i
				}
				roots = append(roots, doc.Nodes[i].Name)
			}
		}
		if len(roots) > 1 {
			return nil, bvhInputf("the skin has %d top joints (%s) and a BVH has one root; pick it with -root", len(roots), listJoints(roots))
		}
	}
	var out []int
	var walk func(i int)
	walk = func(i int) {
		if in[i] {
			out = append(out, i)
		}
		for _, c := range doc.Nodes[i].Children {
			if c >= 0 && c < len(doc.Nodes) {
				walk(c)
			}
		}
	}
	walk(top)
	return out, nil
}

func listJoints(names []string) string {
	if len(names) > 12 {
		return fmt.Sprintf("%s and %d more", strings.Join(names[:12], ", "), len(names)-12)
	}
	return strings.Join(names, ", ")
}

// bvhNames gives each joint a BVH name: its node name with whitespace replaced, joint<node> when it has none, and a numeric suffix when two would collide.
func bvhNames(doc *gltf.Document, joints []int) []string {
	used := map[string]bool{}
	out := make([]string, len(joints))
	for k, j := range joints {
		name := strings.Join(strings.Fields(doc.Nodes[j].Name), "_")
		if name == "" || name == "{" || name == "}" {
			name = "joint" + strconv.Itoa(j)
		}
		base := name
		for s := 2; used[name]; s++ {
			name = base + "_" + strconv.Itoa(s)
		}
		used[name] = true
		out[k] = name
	}
	return out
}

// bvhNum formats a value with six decimals, as Blender does, writing zero without a sign.
func bvhNum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 6, 64)
	if s == "-0.000000" {
		return "0.000000"
	}
	return s
}

func bvhVec(v Vec) string { return bvhNum(v[0]) + " " + bvhNum(v[1]) + " " + bvhNum(v[2]) }

// mat3 is a row-major 3x3 matrix in float64.
type mat3 [3][3]float64

func (a mat3) Mul(b mat3) mat3 {
	var r mat3
	for i := range 3 {
		for j := range 3 {
			r[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return r
}

func (a mat3) transpose() mat3 {
	var r mat3
	for i := range 3 {
		for j := range 3 {
			r[i][j] = a[j][i]
		}
	}
	return r
}

func (a mat3) Apply(v Vec) Vec {
	return Vec{a[0][0]*v[0] + a[0][1]*v[1] + a[0][2]*v[2], a[1][0]*v[0] + a[1][1]*v[1] + a[1][2]*v[2], a[2][0]*v[0] + a[2][1]*v[1] + a[2][2]*v[2]}
}

// rotation is the rotation part of a matrix with scale: its columns made orthonormal by Gram-Schmidt, exact for uniform scale; a mirroring scale keeps a proper rotation by taking the third axis from the first two.
func (a mat3) rotation() mat3 {
	c0 := Vec{a[0][0], a[1][0], a[2][0]}.Norm()
	c1 := Vec{a[0][1], a[1][1], a[2][1]}
	c1 = c1.Sub(c0.Scale(c1.Dot(c0))).Norm()
	c2 := c0.Cross(c1)
	return mat3{{c0[0], c1[0], c2[0]}, {c0[1], c1[1], c2[1]}, {c0[2], c1[2], c2[2]}}
}

func matFromQuat(r math3d.Quat) mat3 {
	qq := quat(r)
	l := math.Sqrt(qq.X*qq.X + qq.Y*qq.Y + qq.Z*qq.Z + qq.W*qq.W)
	if l == 0 {
		return mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	x, y, z, w := qq.X/l, qq.Y/l, qq.Z/l, qq.W/l
	return mat3{
		{1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w)},
		{2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w)},
		{2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y)},
	}
}

// affine is a float64 linear map plus translation.
type affine struct {
	m mat3
	t Vec
}

func affineOf(tr math3d.Transform) affine {
	m := matFromQuat(tr.Rot)
	s := VecOf(tr.Scale)
	for i := range 3 {
		for j := range 3 {
			m[i][j] *= s[j]
		}
	}
	return affine{m: m, t: VecOf(tr.Pos)}
}

func (a affine) Mul(b affine) affine { return affine{m: a.m.Mul(b.m), t: a.m.Apply(b.t).Add(a.t)} }

func (a affine) Apply(v Vec) Vec { return a.m.Apply(v).Add(a.t) }

// nodeParents is each node's parent from the nodes' children lists, -1 for a scene root.
func nodeParents(doc *gltf.Document) []int {
	p := make([]int, len(doc.Nodes))
	for i := range p {
		p[i] = -1
	}
	for i, nd := range doc.Nodes {
		for _, c := range nd.Children {
			if c >= 0 && c < len(p) {
				p[c] = i
			}
		}
	}
	return p
}

// worldAffines composes every node's local transform with its ancestors'.
func worldAffines(parentOf []int, local []affine) []affine {
	world := make([]affine, len(local))
	done := make([]bool, len(local))
	var get func(i int) affine
	get = func(i int) affine {
		if done[i] {
			return world[i]
		}
		w := local[i]
		if p := parentOf[i]; p >= 0 {
			w = get(p).Mul(w)
		}
		world[i], done[i] = w, true
		return w
	}
	for i := range local {
		get(i)
	}
	return world
}

var bvhAxisIndex = map[byte]int{'X': 0, 'Y': 1, 'Z': 2}

// eulerFromMat decomposes r into angles (a, b, c) in radians with r = R_i(a)·R_j(b)·R_k(c) for the axes order names, the composition ParseBVH reads its channels in. With prior, the result is the equivalent triple nearest prev, each angle unwrapped by whole turns, so a motion never jumps by a turn or flips between the two solutions; at gimbal lock it keeps prev's last angle.
func eulerFromMat(r mat3, order string, prev Vec, prior bool) Vec {
	i, j, k := bvhAxisIndex[order[0]], bvhAxisIndex[order[1]], bvhAxisIndex[order[2]]
	s := 1.0
	if (j-i+3)%3 != 1 {
		s = -1
	}
	sb := math.Max(-1, math.Min(1, s*r[i][k]))
	b := math.Asin(sb)
	var c float64
	if math.Sqrt(1-sb*sb) < 1e-9 {
		// Gimbal lock: a and c turn about the same axis; keep c and solve a.
		if prior {
			c = prev[2]
		}
	} else {
		c = math.Atan2(-s*r[i][j], r[i][i])
	}
	// R_i(a)·R_j(b) = r·R_k(-c), whose j column is R_i(a) e_j = cos a e_j + s sin a e_k.
	m := r.Mul(axisRot(k, -c))
	a := math.Atan2(s*m[k][j], m[j][j])
	e := Vec{a, b, c}
	if !prior {
		return e
	}
	alt := Vec{a + math.Pi, math.Pi - b, c + math.Pi}
	best, bestD := e, math.Inf(1)
	for _, cand := range []Vec{e, alt} {
		var d float64
		for n := range 3 {
			cand[n] = prev[n] + math.Remainder(cand[n]-prev[n], 2*math.Pi)
			d += math.Abs(cand[n] - prev[n])
		}
		if d < bestD-1e-12 {
			best, bestD = cand, d
		}
	}
	return best
}

// axisRot is the rotation by angle about axis (0 X, 1 Y, 2 Z).
func axisRot(axis int, angle float64) mat3 {
	c, s := math.Cos(angle), math.Sin(angle)
	switch axis {
	case 0:
		return mat3{{1, 0, 0}, {0, c, -s}, {0, s, c}}
	case 1:
		return mat3{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
	default:
		return mat3{{c, -s, 0}, {s, c, 0}, {0, 0, 1}}
	}
}
