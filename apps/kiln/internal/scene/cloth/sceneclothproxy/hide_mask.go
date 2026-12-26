package sceneclothproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacedeform"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacequery"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// HideMaskAttribute is the application-specific glTF vertex attribute kiln hidemask writes on the body: a FLOAT SCALAR holding an integer bitmask, bit N set when every face around the vertex is hidden under outfit N.
const HideMaskAttribute = "_HIDE"

// HideMaskMaxOutfits is the most outfits one bitmask carries: a float32 holds every integer below 2^24 exactly.
const HideMaskMaxOutfits = 24

// hideMaskCone is the tilt of the four extra rays a point casts around its normal: a point counts as covered only when the garment also stops every tilted ray, so faces a camera could see under an open hem or cuff stay.
const hideMaskCone = math.Pi / 4

// HideMaskSpec configures ComputeHideMask.
type HideMaskSpec struct {
	// Offset is the least gap, in metres, between a body point and the garment along the body normal for the point to count as covered.
	Offset float64
	// Reach is how far, in metres along the normal, the garment may lie and still cover a point; the tilted rays reach Reach / cos(45°).
	Reach float64
	// Poses picks the sampled poses: rest, all (rest and every clip of the body) or clip (the frames of Clip).
	Poses string
	Clip  string
	// Samples is the number of frames taken evenly across each sampled clip, both ends included.
	Samples int
	// Mode is faces (each face tests its corners and centroid along its own normal) or vertices (each vertex tests along its smoothed normal and a face is hidden when all three corners are).
	Mode string
}

// HideMaskOutfit reports what one outfit hides.
type HideMaskOutfit struct {
	Name string `json:"name"`
	Bit  int    `json:"bit"`
	// HiddenFaces counts the body faces covered in every sampled pose.
	HiddenFaces int `json:"hiddenFaces"`
	// MaskFaces counts the faces kiln mask removes for this bit: those with a corner whose every face is hidden.
	MaskFaces int `json:"maskFaces"`
	// FlaggedVertices counts the vertices that carry the bit.
	FlaggedVertices int `json:"flaggedVertices"`
	// UnmatchedJoints are outfit joints the body has no node of that name for; they stay at rest in every pose.
	UnmatchedJoints []string `json:"unmatchedJoints,omitempty"`
}

// HideMaskPart holds the masks of one visible body part, in its vertex and triangle order, which the exported primitive keeps.
type HideMaskPart struct {
	Drawable *scenemodel.Drawable `json:"-"`
	Part     int                  `json:"part"`
	Object   string               `json:"object,omitempty"`
	Node     string               `json:"node,omitempty"`
	Vertices int                  `json:"vertices"`
	Faces    int                  `json:"faces"`
	// Bits is each vertex's bitmask.
	Bits []uint32 `json:"-"`
	// Hidden lists, per outfit, the indices of the part's hidden triangles.
	Hidden [][]int `json:"-"`
}

// HideMask is the result of ComputeHideMask.
type HideMask struct {
	Mode     string           `json:"mode"`
	Poses    []string         `json:"poses"`
	Offset   float64          `json:"offset"`
	Reach    float64          `json:"reach"`
	Vertices int              `json:"vertices"`
	Faces    int              `json:"faces"`
	Outfits  []HideMaskOutfit `json:"outfits"`
	Parts    []HideMaskPart   `json:"parts"`
}

// ValidateHideMaskSpec checks s without a scene.
func ValidateHideMaskSpec(s HideMaskSpec) error {
	switch {
	case math.IsNaN(s.Offset) || math.IsInf(s.Offset, 0) || s.Offset < 0:
		return fmt.Errorf("offset must be finite and >= 0, got %v", s.Offset)
	case math.IsNaN(s.Reach) || math.IsInf(s.Reach, 0) || s.Reach <= s.Offset:
		return fmt.Errorf("reach must be finite and greater than offset %v, got %v", s.Offset, s.Reach)
	case s.Samples < 1:
		return fmt.Errorf("samples must be >= 1, got %d", s.Samples)
	case s.Mode != "faces" && s.Mode != "vertices":
		return fmt.Errorf("mode must be faces or vertices, got %q", s.Mode)
	}
	switch s.Poses {
	case "rest", "all":
		if s.Clip != "" {
			return fmt.Errorf("clip applies only to poses clip")
		}
	case "clip":
		if strings.TrimSpace(s.Clip) == "" {
			return errors.New("poses clip needs a clip name")
		}
	default:
		return fmt.Errorf("poses must be rest, all or clip=<name>, got %q", s.Poses)
	}
	return nil
}

// hmOutfit is one outfit prepared for posing: its rest world vertices, triangles and, per part, the body node each skin joint (or the rigid part) follows.
type hmOutfit struct {
	parts   []scenecore3.DrawablePart
	off     []int
	rest    []math3d.Vec3
	tris    [][3]int
	follow  [][]string // per part: the body node name each skin joint follows, or one entry for a rigid part ("" stays at rest)
	skinned []bool
}

// ComputeHideMask finds, for each outfit, the faces of body's visible parts the outfit covers in every sampled pose. Body and outfits must share a rest pose; each pose skins the body through its own joints and each outfit through the body nodes its joints are named after (a rigid outfit part follows the nearest ancestor of its node the body has a node of that name for). A body point is covered when the ray along its outward normal meets the garment at least spec.Offset and at most spec.Reach away and four rays tilted 45° around it also meet the garment within reach; garments are tested one at a time, and the body never covers itself, so a face visible in any sampled pose is never hidden.
func ComputeHideMask(body *scenemodel.Built, outfits []*scenemodel.Built, names []string, spec HideMaskSpec) (HideMask, error) {
	hm := HideMask{Mode: spec.Mode, Offset: spec.Offset, Reach: spec.Reach}
	if err := ValidateHideMaskSpec(spec); err != nil {
		return hm, err
	}
	if body == nil {
		return hm, errors.New("body is not built")
	}
	if len(outfits) == 0 || len(outfits) > HideMaskMaxOutfits || len(names) != len(outfits) {
		return hm, fmt.Errorf("want 1 to %d named outfits, got %d", HideMaskMaxOutfits, len(outfits))
	}

	// The body's vertices, triangles and welded corners.
	parts := scenecore5.VisibleDrawableParts(body)
	off := make([]int, len(parts))
	n := 0
	for i, dp := range parts {
		off[i] = n
		n += len(dp.D.Parts[dp.Pi].Mesh.Positions)
	}
	var tris [][3]int
	triPart := []int{}
	for i, dp := range parts {
		p := &dp.D.Parts[dp.Pi]
		hp := HideMaskPart{Drawable: dp.D, Part: dp.Pi, Object: dp.D.Object, Node: scenecore3.DrawableLabel(dp.D), Vertices: len(p.Mesh.Positions)}
		scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
			tris = append(tris, [3]int{off[i] + i0, off[i] + i1, off[i] + i2})
			triPart = append(triPart, i)
			hp.Faces++
		})
		hm.Parts = append(hm.Parts, hp)
	}
	if len(tris) == 0 {
		return hm, errors.New("the body has no visible triangles")
	}
	hm.Vertices, hm.Faces = n, len(tris)
	restBody := scenesurfacedeform.SdefWorldPositions(parts, n, false)
	weld := sceneassembly.WeldPoints(restBody)

	// Rest world matrices of the body's named nodes, which the outfits follow.
	bodyNodes := map[string]*scene3d.Node{}
	restWorld := map[string]math3d.Mat4{}
	for _, nd := range scenecore3.CollectAllNodes(body) {
		if nd.Name == "" {
			continue
		}
		if _, ok := bodyNodes[nd.Name]; !ok {
			bodyNodes[nd.Name] = nd
			restWorld[nd.Name] = nd.WorldMatrix()
		}
	}

	ofs := make([]*hmOutfit, len(outfits))
	for k, ob := range outfits {
		if ob == nil {
			return hm, fmt.Errorf("outfit %s is not built", names[k])
		}
		o := &hmOutfit{parts: scenecore5.VisibleDrawableParts(ob)}
		on := 0
		o.off = make([]int, len(o.parts))
		for i, dp := range o.parts {
			o.off[i] = on
			on += len(dp.D.Parts[dp.Pi].Mesh.Positions)
		}
		for _, v := range scenesurfacedeform.SdefWorldPositions(o.parts, on, false) {
			o.rest = append(o.rest, scenesurfacedeform.SdefF32(v))
		}
		missing := map[string]bool{}
		for i, dp := range o.parts {
			p := &dp.D.Parts[dp.Pi]
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				o.tris = append(o.tris, [3]int{o.off[i] + i0, o.off[i] + i1, o.off[i] + i2})
			})
			sk := scenecore5.SkinnedPart(dp.D, dp.Pi)
			o.skinned = append(o.skinned, sk)
			var follow []string
			if sk {
				for _, j := range dp.D.Skin.Joints {
					name := ""
					if j != nil {
						if _, ok := bodyNodes[j.Name]; ok {
							name = j.Name
						} else {
							missing[j.Name] = true
						}
					}
					follow = append(follow, name)
				}
			} else {
				name := ""
				for nd := dp.D.Node; nd != nil; nd = nd.Parent() {
					if _, ok := bodyNodes[nd.Name]; ok && nd.Name != "" {
						name = nd.Name
						break
					}
				}
				follow = []string{name}
			}
			o.follow = append(o.follow, follow)
		}
		if len(o.tris) == 0 {
			return hm, fmt.Errorf("outfit %s has no visible triangles", names[k])
		}
		out := HideMaskOutfit{Name: names[k], Bit: k}
		for j := range missing {
			out.UnmatchedJoints = append(out.UnmatchedJoints, j)
		}
		slices.Sort(out.UnmatchedJoints)
		hm.Outfits = append(hm.Outfits, out)
		ofs[k] = o
	}

	// The sampled poses: rest and/or evenly spaced frames of the body's clips.
	type hmPose struct {
		label string
		clip  string
		t     float64
	}
	var poses []hmPose
	if spec.Poses == "rest" || spec.Poses == "all" {
		poses = append(poses, hmPose{label: "rest"})
	}
	var clips []string
	switch spec.Poses {
	case "all":
		clips = builtClipNames(body)
	case "clip":
		spec.Clip = scenecore3.ResolveClip(body, spec.Clip)
		if !slices.Contains(builtClipNames(body), spec.Clip) {
			return hm, diag.Usagef("the body has no clip %q (clips: %s)", spec.Clip, strings.Join(builtClipNames(body), ", "))
		}
		clips = []string{spec.Clip}
	}
	posers := map[string]*ClipPoser{}
	for _, c := range clips {
		cp, err := NewClipPoser(body, c)
		if err != nil {
			return hm, err
		}
		posers[c] = cp
		for f := range spec.Samples {
			t := 0.0
			if spec.Samples > 1 {
				t = cp.Duration * float64(f) / float64(spec.Samples-1)
			}
			poses = append(poses, hmPose{label: fmt.Sprintf("%s@%.4gs", c, t), clip: c, t: t})
		}
	}
	restore := scenecore5.SnapshotNodeLocals(body)
	defer restore()

	// hidden[k][f] stays true while face f has been covered by outfit k in every pose so far.
	hidden := make([][]bool, len(outfits))
	for k := range hidden {
		hidden[k] = make([]bool, len(tris))
		for f := range hidden[k] {
			hidden[k][f] = true
		}
	}
	tilt := spec.Reach / math.Cos(hideMaskCone)
	covered := func(q *scenesurfacequery.SurfaceQuery, p, nrm [3]float64) bool {
		nrm, ok := scenesurfacedeform.SdefNormalize(nrm)
		if !ok {
			return false
		}
		if t, _, hit := q.Raycast(p, nrm, spec.Reach); !hit || t < spec.Offset {
			return false
		}
		a := [3]float64{1, 0, 0}
		if math.Abs(nrm[0]) > 0.9 {
			a = [3]float64{0, 1, 0}
		}
		u, _ := scenesurfacedeform.SdefNormalize(scenecore3.Cross3(nrm, a))
		v := scenecore3.Cross3(nrm, u)
		c, s := math.Cos(hideMaskCone), math.Sin(hideMaskCone)
		for _, w := range [4][3]float64{u, scenesculpt.Scale3(u, -1), v, scenesculpt.Scale3(v, -1)} {
			d := scenecore1.Add3(scenesculpt.Scale3(nrm, c), scenesculpt.Scale3(w, s))
			if _, _, hit := q.Raycast(p, d, tilt); !hit {
				return false
			}
		}
		return true
	}

	for _, ps := range poses {
		hm.Poses = append(hm.Poses, ps.label)
		restore()
		if ps.clip != "" {
			posers[ps.clip].Pose(ps.t)
		}
		posed := scenesurfacedeform.SdefWorldPositions(parts, n, true)
		faceN := make([][3]float64, len(tris))
		for f, t := range tris {
			faceN[f] = scenecore3.Cross3(scenecore3.Sub3(posed[t[1]], posed[t[0]]), scenecore3.Sub3(posed[t[2]], posed[t[0]]))
		}
		var vertN [][3]float64
		if spec.Mode == "vertices" {
			// Area-weighted normals summed over welded copies, so seams test one direction.
			vertN = make([][3]float64, n)
			for f, t := range tris {
				for _, i := range t {
					vertN[weld[i]] = scenecore1.Add3(vertN[weld[i]], faceN[f])
				}
			}
		}
		delta := map[string]math3d.Mat4{}
		for name, nd := range bodyNodes {
			if inv, ok := restWorld[name].Inverse(); ok {
				delta[name] = nd.WorldMatrix().Mul(inv)
			}
		}
		for k, o := range ofs {
			q := scenesurfacequery.NewSurfaceQuery(o.posedTriangles(delta))
			var vertCovered map[int]bool
			if spec.Mode == "vertices" {
				vertCovered = map[int]bool{}
			}
			for f, t := range tris {
				if !hidden[k][f] {
					continue
				}
				ok := true
				if spec.Mode == "faces" {
					c := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(posed[t[0]], posed[t[1]]), posed[t[2]]), 1.0/3)
					for _, p := range [4][3]float64{c, posed[t[0]], posed[t[1]], posed[t[2]]} {
						if !covered(q, p, faceN[f]) {
							ok = false
							break
						}
					}
				} else {
					for _, i := range t {
						r := weld[i]
						cv, seen := vertCovered[r]
						if !seen {
							cv = covered(q, posed[r], vertN[r])
							vertCovered[r] = cv
						}
						if !cv {
							ok = false
							break
						}
					}
				}
				hidden[k][f] = ok
			}
		}
	}
	for _, cp := range posers {
		cp.Restore()
	}

	// Per part: hidden triangle lists and vertex bits (set when every triangle using the vertex is hidden).
	for i := range hm.Parts {
		hp := &hm.Parts[i]
		hp.Bits = make([]uint32, hp.Vertices)
		hp.Hidden = make([][]int, len(outfits))
	}
	first := make([]int, len(hm.Parts))
	for i := range first {
		first[i] = -1
	}
	for f, pi := range triPart {
		if first[pi] < 0 {
			first[pi] = f
		}
	}
	for k := range outfits {
		used := make([]bool, n)
		visible := make([]bool, n)
		for f, t := range tris {
			for _, i := range t {
				used[i] = true
				if !hidden[k][f] {
					visible[i] = true
				}
			}
			if hidden[k][f] {
				pi := triPart[f]
				hm.Parts[pi].Hidden[k] = append(hm.Parts[pi].Hidden[k], f-first[pi])
				hm.Outfits[k].HiddenFaces++
			}
		}
		for pi := range hm.Parts {
			hp := &hm.Parts[pi]
			for v := range hp.Vertices {
				if i := off[pi] + v; used[i] && !visible[i] {
					hp.Bits[v] |= 1 << k
					hm.Outfits[k].FlaggedVertices++
				}
			}
		}
		for f, t := range tris {
			pi := triPart[f]
			for _, i := range t {
				if hm.Parts[pi].Bits[i-off[pi]]&(1<<k) != 0 {
					hm.Outfits[k].MaskFaces++
					break
				}
			}
		}
	}
	return hm, nil
}

// posedTriangles returns the outfit's triangles in world space with every vertex skinned by the body deltas its joints follow (identity for a joint that follows nothing).
func (o *hmOutfit) posedTriangles(delta map[string]math3d.Mat4) [][3][3]float64 {
	pos := make([][3]float64, len(o.rest))
	for i, dp := range o.parts {
		p := &dp.D.Parts[dp.Pi]
		jm := make([]math3d.Mat4, len(o.follow[i]))
		for j, name := range o.follow[i] {
			jm[j] = math3d.Mat4Identity()
			if m, ok := delta[name]; ok && name != "" {
				jm[j] = m
			}
		}
		for v := range p.Mesh.Positions {
			idx := o.off[i] + v
			m := jm[0]
			if o.skinned[i] {
				m = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm)
			}
			pos[idx] = scenesurfacedeform.SdefVec(m.TransformPoint(o.rest[idx]))
		}
	}
	out := make([][3][3]float64, len(o.tris))
	for f, t := range o.tris {
		out[f] = [3][3]float64{pos[t[0]], pos[t[1]], pos[t[2]]}
	}
	return out
}

// builtClipNames lists the embedded glTF clips of b in the order PoseGLTFClip and NewClipPoser search them, an unnamed clip as animation<N>.
func builtClipNames(b *scenemodel.Built) []string {
	ids := make([]string, 0, len(b.Models))
	for id, m := range b.Models {
		if m != nil && m.Doc != nil {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var out []string
	for _, id := range ids {
		for ai, a := range b.Models[id].Doc.Animations {
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			out = append(out, name)
		}
	}
	return out
}

// ExportHideMaskGLB exports body, with clips anims, as a GLB carrying hm's vertex bitmasks as the FLOAT SCALAR attribute attr (HideMaskAttribute when empty) on every visible primitive. vcolor, one of r, g, b or a (or "" for none), also writes the single outfit's bit into that COLOR_0 channel as 1 or 0; the other channels keep the part's colour, or 1 where it has none.
func ExportHideMaskGLB(body *scenemodel.Built, anims []scenemodel.GLBAnimation, hm HideMask, attr, vcolor string) ([]byte, scenemodel.ExportReport, error) {
	if body == nil {
		return nil, scenemodel.ExportReport{}, errors.New("body is not built")
	}
	if attr == "" {
		attr = HideMaskAttribute
	}
	if !strings.HasPrefix(attr, "_") || len(attr) < 2 {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("attribute %q must start with an underscore and name something", attr)
	}
	ch := -1
	if vcolor != "" {
		ch = strings.Index("rgba", strings.ToLower(vcolor))
		if len(vcolor) != 1 || ch < 0 {
			return nil, scenemodel.ExportReport{}, fmt.Errorf("vertex colour channel must be r, g, b or a, got %q", vcolor)
		}
		if len(hm.Outfits) != 1 {
			return nil, scenemodel.ExportReport{}, fmt.Errorf("a vertex colour channel holds one outfit, got %d", len(hm.Outfits))
		}
	}
	var mm scenemesh.MeshMutator
	for _, d := range body.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			mm.Next = max(mm.Next, d.Parts[pi].MeshID+1)
		}
	}
	for _, hp := range hm.Parts {
		p := &hp.Drawable.Parts[hp.Part]
		m := p.Mesh
		vc := p.VertexColors
		if ch >= 0 {
			old, had := scenemesh.ReadPartLinearColors(p, &p.Mesh)
			vc = make([]math3d.Vec4, hp.Vertices)
			for v := range vc {
				c := [4]float32{1, 1, 1, 1}
				if had {
					c = [4]float32{old[v].X, old[v].Y, old[v].Z, old[v].W}
				}
				c[ch] = float32(hp.Bits[v] & 1)
				vc[v] = math3d.Vec4{X: c[0], Y: c[1], Z: c[2], W: c[3]}
			}
			m.LinearColors = nil
			m.Colors = nil
		}
		vals := make([]float32, hp.Vertices)
		for v, b := range hp.Bits {
			vals[v] = float32(b)
		}
		m.Custom = scenecore1.WithCustomAttribute(m.Custom, attr, 1, vals)
		if err := mm.Set(hp.Drawable, hp.Part, m, vc, p.Skin, "hidemask"); err != nil {
			return nil, scenemodel.ExportReport{}, err
		}
	}
	return sceneexportglb.ExportGLB(body, anims)
}

// VertexAttributeBitWeights reads the FLOAT bitmask attribute name from glb, the file b was loaded from, and returns every visible part's weight per vertex: 1 where any of bits is set, else 0. Each part takes the primitive whose POSITION holds exactly its positions; a part no primitive with the attribute matches weighs 0 everywhere.
func VertexAttributeBitWeights(b *scenemodel.Built, glb []byte, name string, bits []int) (map[*scenemodel.Part][]float64, error) {
	var mask uint32
	for _, bit := range bits {
		if bit < 0 || bit >= HideMaskMaxOutfits {
			return nil, fmt.Errorf("bit %d must be in [0, %d)", bit, HideMaskMaxOutfits)
		}
		mask |= 1 << bit
	}
	prims, err := readPrimitiveAttributesGLB(glb, name)
	if err != nil {
		return nil, err
	}
	if len(prims) == 0 {
		return nil, fmt.Errorf("no primitive has the vertex attribute %s", name)
	}
	used := make([]bool, len(prims))
	out := map[*scenemodel.Part][]float64{}
	for _, dp := range scenecore5.VisibleDrawableParts(b) {
		p := &dp.D.Parts[dp.Pi]
		w := make([]float64, len(p.Mesh.Positions))
		out[p] = w
		for j, pr := range prims {
			if used[j] || pr.width != 1 || !equalPositions(pr.positions, p.Mesh.Positions) {
				continue
			}
			used[j] = true
			for v, x := range pr.values {
				if x >= 0 && uint32(x)&mask != 0 {
					w[v] = 1
				}
			}
			break
		}
	}
	return out, nil
}

// glbPrimitiveAttribute is one primitive's POSITION and FLOAT attribute, width components per vertex.
type glbPrimitiveAttribute struct {
	positions []math3d.Vec3
	values    []float32
	width     int
}

// readPrimitiveAttributesGLB returns the POSITION and the FLOAT vertex attribute name of every primitive of glb that has both, in mesh and primitive order.
func readPrimitiveAttributesGLB(glb []byte, name string) ([]glbPrimitiveAttribute, error) {
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, err
	}
	var out []glbPrimitiveAttribute
	for mi, mesh := range ed.Meshes {
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
			return nil, fmt.Errorf("mesh %d: primitives: %w", mi, err)
		}
		for pi, prim := range prims {
			var attrs map[string]int
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: attributes: %w", mi, pi, err)
			}
			acc, ok := attrs[name]
			posAcc, hasPos := attrs["POSITION"]
			if !ok || !hasPos {
				continue
			}
			vals, w, err := ed.ReadFloatAccessor(acc)
			if err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: %s: %w", mi, pi, name, err)
			}
			pos, err := ed.ReadVec3FloatAccessor(posAcc)
			if err != nil {
				return nil, fmt.Errorf("mesh %d primitive %d: POSITION: %w", mi, pi, err)
			}
			out = append(out, glbPrimitiveAttribute{positions: pos, values: vals, width: w})
		}
	}
	return out, nil
}
