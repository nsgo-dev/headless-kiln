package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ClothBodyXf is an affine transform as a row-major 3x4 matrix: the rotation and scale in columns 0-2 and the translation in column 3.
type ClothBodyXf [12]float64

// ClothBodyIdentity is the transform that leaves points where they are.
var ClothBodyIdentity = ClothBodyXf{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}

// Apply returns x applied to the point p.
func (x ClothBodyXf) Apply(p [3]float64) [3]float64 {
	return [3]float64{
		x[0]*p[0] + x[1]*p[1] + x[2]*p[2] + x[3],
		x[4]*p[0] + x[5]*p[1] + x[6]*p[2] + x[7],
		x[8]*p[0] + x[9]*p[1] + x[10]*p[2] + x[11],
	}
}

// Mul returns x after y: (x.Mul(y)).Apply(p) == x.Apply(y.Apply(p)).
func (x ClothBodyXf) Mul(y ClothBodyXf) ClothBodyXf {
	var o ClothBodyXf
	for r := range 3 {
		for c := range 4 {
			v := x[r*4]*y[c] + x[r*4+1]*y[4+c] + x[r*4+2]*y[8+c]
			if c == 3 {
				v += x[r*4+3]
			}
			o[r*4+c] = v
		}
	}
	return o
}

// Inverse returns the inverse of x, or the identity when x is singular.
func (x ClothBodyXf) Inverse() ClothBodyXf {
	a, b, c := x[0], x[1], x[2]
	d, e, f := x[4], x[5], x[6]
	g, h, i := x[8], x[9], x[10]
	det := a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
	if math.Abs(det) < 1e-18 || math.IsNaN(det) {
		return ClothBodyIdentity
	}
	inv := 1 / det
	r := [9]float64{
		(e*i - f*h) * inv, (c*h - b*i) * inv, (b*f - c*e) * inv,
		(f*g - d*i) * inv, (a*i - c*g) * inv, (c*d - a*f) * inv,
		(d*h - e*g) * inv, (b*g - a*h) * inv, (a*e - b*d) * inv,
	}
	t := [3]float64{x[3], x[7], x[11]}
	var o ClothBodyXf
	for row := range 3 {
		o[row*4] = r[row*3]
		o[row*4+1] = r[row*3+1]
		o[row*4+2] = r[row*3+2]
		o[row*4+3] = -(r[row*3]*t[0] + r[row*3+1]*t[1] + r[row*3+2]*t[2])
	}
	return o
}

func clothBodyXfFromMat4(m math3d.Mat4) ClothBodyXf {
	// math3d.Mat4 is column-major: element (row r, col c) is m[c*4+r].
	var o ClothBodyXf
	for r := range 3 {
		for c := range 4 {
			o[r*4+c] = float64(m[c*4+r])
		}
	}
	return o
}

// ClothBodyCapsule is a collision capsule of one joint in the body's rest pose: the segment A-B swept by Radius. Pose it with the joint's ClothBody.Delta.
type ClothBodyCapsule struct {
	Joint  int        `json:"joint"`
	A      [3]float64 `json:"a"`
	B      [3]float64 `json:"b"`
	Radius float64    `json:"radius"`
}

// ClothBody is a skinned body posed through one embedded clip at a fixed rate, for cloth to collide with and pin to: its joints' rest and posed world transforms, collision capsules fitted to the skin around each bone, and its posed vertices.
type ClothBody struct {
	Clip     string
	Duration float64
	FPS      int
	// Times holds the sampled clip times, frame i at i/FPS and the last at the clip's end, so a bake keyed at i/FPS lines up with the clip frame for frame.
	Times []float64
	// Joints names the skin joints, in the order of the first skin listing each.
	Joints []string
	// Delta holds per frame and joint the transform from the joint's rest pose to its pose at that frame.
	Delta [][]ClothBodyXf
	// Capsules are the collision proxy, in rest world space.
	Capsules []ClothBodyCapsule
	// Verts are the body's rest world vertices, VertJoint each one's heaviest joint (-1 for rigid parts), Tris its triangles and Frames its posed vertices per frame.
	Verts     [][3]float64
	VertJoint []int
	Tris      [][3]int
	Frames    [][][3]float64
}

// clothBodyRadiusQuantile is the share of a bone's skin vertices its capsule encloses: the rest stick out of it by a little.
const clothBodyRadiusQuantile = 0.9

// SampleClothBody poses the skinned meshes of b through the embedded clip clipName (default the first) at fps, recording the joints' transforms from the rest pose, as the model was loaded, and the posed vertices, and fits one capsule per bone to the skin vertices that bone weighs most. A bone runs from its joint to each child joint, a leaf joint along its parent's direction to its farthest vertex, so neighbouring capsules meet at the joints.
func SampleClothBody(b *scenemodel.Built, clipName string, fps int) (*ClothBody, error) {
	if b == nil {
		return nil, errors.New("cloth body: nil built scene")
	}
	if fps < 1 || fps > 240 {
		return nil, fmt.Errorf("cloth body: fps must be between 1 and 240, got %d", fps)
	}
	model, anim, name, err := findVATClip(b, clipName)
	if err != nil {
		return nil, errors.New("cloth body: " + strings.TrimPrefix(err.Error(), "vat bake: "))
	}
	body := &ClothBody{Clip: name, Duration: vatClipDuration(anim), FPS: fps}
	if body.Duration <= 0 {
		return nil, fmt.Errorf("cloth body: clip %q has no duration to sample", name)
	}
	n := max(1, int(math.Round(body.Duration*float64(fps))))
	body.Times = make([]float64, n+1)
	for fi := range n + 1 {
		body.Times[fi] = math.Min(float64(fi)/float64(fps), body.Duration)
	}

	var joints []*scene3d.Node
	jointIdx := map[*scene3d.Node]int{}
	var targets []vatPartTarget
	nv := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if d.Skin != nil {
			for _, j := range d.Skin.Joints {
				if _, ok := jointIdx[j]; !ok && j != nil {
					jointIdx[j] = len(joints)
					joints = append(joints, j)
				}
			}
		}
		for pi := range d.Parts {
			if c := len(d.Parts[pi].Mesh.Positions); c > 0 {
				targets = append(targets, vatPartTarget{drawable: d, partIndex: pi, baseVert: nv, vertCount: c})
				nv += c
			}
		}
	}
	if len(joints) == 0 {
		return nil, errors.New("cloth body: the body has no skinned mesh: give a rigged model, such as kiln rig writes")
	}
	body.Joints = make([]string, len(joints))
	for i, j := range joints {
		body.Joints[i] = j.Name
	}

	body.VertJoint = make([]int, nv)
	for _, t := range targets {
		p := &t.drawable.Parts[t.partIndex]
		for v := range t.vertCount {
			body.VertJoint[t.baseVert+v] = -1
			if p.Skin == nil || t.drawable.Skin == nil || v >= len(p.Skin.Joints) || v >= len(p.Skin.Weights) {
				continue
			}
			w := p.Skin.Weights[v]
			ws := [4]float32{w.X, w.Y, w.Z, w.W}
			best := 0
			for k := 1; k < 4; k++ {
				if ws[k] > ws[best] {
					best = k
				}
			}
			if ji := int(p.Skin.Joints[v][best]); ws[best] > 0 && ji < len(t.drawable.Skin.Joints) {
				if gi, ok := jointIdx[t.drawable.Skin.Joints[ji]]; ok {
					body.VertJoint[t.baseVert+v] = gi
				}
			}
		}
		idx := clothBodyTriIndices(&p.Mesh)
		for k := 0; k+2 < len(idx); k += 3 {
			a, bb, c := int(idx[k]), int(idx[k+1]), int(idx[k+2])
			if a < t.vertCount && bb < t.vertCount && c < t.vertCount {
				body.Tris = append(body.Tris, [3]int{t.baseVert + a, t.baseVert + bb, t.baseVert + c})
			}
		}
	}

	locals := make([]math3d.Transform, len(model.Nodes))
	for i, nd := range model.Nodes {
		if nd != nil {
			locals[i] = nd.Local
		}
	}
	byNode := map[*scene3d.Node][]*scenemodel.Drawable{}
	var morphs []vatMorphRest
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil {
			byNode[d.Node] = append(byNode[d.Node], d)
		}
		if w := d.MorphWeights(); len(w) > 0 {
			morphs = append(morphs, vatMorphRest{drawable: d, weights: slices.Clone(w)})
		}
	}
	restore := func() {
		for i, nd := range model.Nodes {
			if nd != nil {
				nd.SetLocal(locals[i])
			}
		}
		for _, m := range morphs {
			_ = m.drawable.SetMorphWeights(m.weights)
		}
	}
	defer restore()
	sample := func() [][3]float64 {
		pos := make([][3]float64, nv)
		for _, t := range targets {
			p, _ := sampleVATPartPose(t.drawable, t.partIndex)
			copy(pos[t.baseVert:], p)
		}
		return pos
	}
	worlds := func() []ClothBodyXf {
		out := make([]ClothBodyXf, len(joints))
		for i, j := range joints {
			out[i] = clothBodyXfFromMat4(j.WorldMatrix())
		}
		return out
	}

	restore()
	body.Verts = sample()
	rest := worlds()
	restInv := make([]ClothBodyXf, len(rest))
	for i, x := range rest {
		restInv[i] = x.Inverse()
	}
	body.Delta = make([][]ClothBodyXf, len(body.Times))
	body.Frames = make([][][3]float64, len(body.Times))
	for fi, t := range body.Times {
		restore()
		applyVATClipAt(model, anim, byNode, float32(t))
		w := worlds()
		body.Delta[fi] = make([]ClothBodyXf, len(joints))
		for j := range joints {
			body.Delta[fi][j] = w[j].Mul(restInv[j])
		}
		body.Frames[fi] = sample()
	}

	body.Capsules = fitClothBodyCapsules(joints, jointIdx, rest, body.Verts, body.VertJoint)
	if len(body.Capsules) == 0 {
		return nil, errors.New("cloth body: no bone weighs enough skin vertices to fit a collision capsule")
	}
	return body, nil
}

// clothBodyTriIndices returns m's triangle-list indices, numbering the positions in order when m is unindexed.
func clothBodyTriIndices(m *render3d.Mesh) []uint32 {
	if len(m.Indices) > 0 {
		return m.Indices
	}
	idx := make([]uint32, len(m.Positions)/3*3)
	for i := range idx {
		idx[i] = uint32(i)
	}
	return idx
}

// fitClothBodyCapsules fits a capsule to each bone of every joint that weighs skin vertices: one from the joint to each child joint, or for a leaf from the joint along its parent's direction to its farthest vertex, or a sphere round the vertices of a joint with neither. Each vertex counts toward its joint's nearest bone, whose radius encloses clothBodyRadiusQuantile of them.
func fitClothBodyCapsules(joints []*scene3d.Node, jointIdx map[*scene3d.Node]int, rest []ClothBodyXf, verts [][3]float64, vertJoint []int) []ClothBodyCapsule {
	pos := make([][3]float64, len(joints))
	for j, x := range rest {
		pos[j] = [3]float64{x[3], x[7], x[11]}
	}
	parent := make([]int, len(joints))
	children := make([][]int, len(joints))
	for j, nd := range joints {
		parent[j] = -1
		for p := nd.Parent(); p != nil; p = p.Parent() {
			if pi, ok := jointIdx[p]; ok {
				parent[j] = pi
				children[pi] = append(children[pi], j)
				break
			}
		}
	}
	byJoint := make([][]int, len(joints))
	for v, j := range vertJoint {
		if j >= 0 {
			byJoint[j] = append(byJoint[j], v)
		}
	}
	var out []ClothBodyCapsule
	for j := range joints {
		vs := byJoint[j]
		if len(vs) < 3 {
			continue
		}
		var segs [][2][3]float64
		for _, c := range children[j] {
			if clothBodyDist(pos[c], pos[j]) > 1e-6 {
				segs = append(segs, [2][3]float64{pos[j], pos[c]})
			}
		}
		if len(segs) == 0 && parent[j] >= 0 && clothBodyDist(pos[j], pos[parent[j]]) > 1e-6 {
			dir := clothBodySub(pos[j], pos[parent[j]])
			l := math.Sqrt(clothBodyDot(dir, dir))
			dir = [3]float64{dir[0] / l, dir[1] / l, dir[2] / l}
			tmax := 0.0
			for _, v := range vs {
				tmax = math.Max(tmax, clothBodyDot(clothBodySub(verts[v], pos[j]), dir))
			}
			segs = append(segs, [2][3]float64{pos[j], {pos[j][0] + dir[0]*tmax, pos[j][1] + dir[1]*tmax, pos[j][2] + dir[2]*tmax}})
		}
		if len(segs) == 0 {
			var c [3]float64
			for _, v := range vs {
				c = [3]float64{c[0] + verts[v][0], c[1] + verts[v][1], c[2] + verts[v][2]}
			}
			inv := 1 / float64(len(vs))
			c = [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
			segs = append(segs, [2][3]float64{c, c})
		}
		dists := make([][]float64, len(segs))
		for _, v := range vs {
			best, bestD := 0, math.Inf(1)
			for si, s := range segs {
				if d := ClothBodySegmentDist(verts[v], s[0], s[1]); d < bestD {
					best, bestD = si, d
				}
			}
			dists[best] = append(dists[best], bestD)
		}
		for si, s := range segs {
			ds := dists[si]
			if len(ds) < 3 {
				continue
			}
			slices.Sort(ds)
			k := min(len(ds)-1, max(0, int(math.Ceil(clothBodyRadiusQuantile*float64(len(ds))))-1))
			if r := ds[k]; r > 1e-5 {
				out = append(out, ClothBodyCapsule{Joint: j, A: s[0], B: s[1], Radius: r})
			}
		}
	}
	return out
}

// ClothBodySegmentDist returns the distance from p to the segment a-b.
func ClothBodySegmentDist(p, a, b [3]float64) float64 {
	q := ClothBodyClosestOnSegment(p, a, b)
	return clothBodyDist(p, q)
}

// ClothBodyClosestOnSegment returns the point of the segment a-b nearest p.
func ClothBodyClosestOnSegment(p, a, b [3]float64) [3]float64 {
	ab := clothBodySub(b, a)
	l2 := clothBodyDot(ab, ab)
	if l2 < 1e-20 {
		return a
	}
	t := clothBodyDot(clothBodySub(p, a), ab) / l2
	t = math.Max(0, math.Min(1, t))
	return [3]float64{a[0] + ab[0]*t, a[1] + ab[1]*t, a[2] + ab[2]*t}
}

func clothBodySub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func clothBodyDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func clothBodyDist(a, b [3]float64) float64 {
	d := clothBodySub(a, b)
	return math.Sqrt(clothBodyDot(d, d))
}
