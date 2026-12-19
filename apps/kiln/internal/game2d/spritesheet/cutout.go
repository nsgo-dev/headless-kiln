package spritesheet

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"math"
	"regexp"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// The views a cutout is drawn from: side looks along +X so the character, facing +Z, faces right; front looks along -Z at its face.
const (
	CutoutSide  = "side"
	CutoutFront = "front"
)

// CutoutOptions are what BakeCutout bakes, as kiln sprite -cutout's flags set them.
type CutoutOptions struct {
	// Scene is the scene or model file holding the rigged character.
	Scene string
	// View is CutoutSide or CutoutFront.
	View string
	// Target is the object id of the character when the scene holds other skinned objects.
	Target string
	// W and H are the box, in pixels, the rest pose fits less Margin on every side; PPM, when above 0, sets the scale in pixels per metre instead.
	W, H   int
	Margin int
	PPM    float64
	// FPS is how often the clips are keyed.
	FPS int
	// Loop marks every clip as looping in the NSGo Game rig; LoopNames only the clips named.
	Loop      bool
	LoopNames []string
	SS, MSAA  int
	Studio    bool
	Shading   string
	POT       bool
	Device    string
	// Image is the atlas page's file name the atlases record.
	Image string
	Load  Loader
	// OnDevice, when set, is called once with the device the first session opened on.
	OnDevice func(rendercore.DeviceInfo)
}

// CutoutBone is one bone of the 2D skeleton in its setup pose, in Spine's convention: X and Y in pixels relative to its parent with +Y up, Rotation in degrees counter-clockwise.
type CutoutBone struct {
	Name     string  `json:"name"`
	Parent   string  `json:"parent,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation"`
	Length   float64 `json:"length"`
	// WorldX, WorldY and WorldRotation are the bone in the skeleton's space, where the root sits at the rest pose's ground anchor.
	WorldX        float64 `json:"worldX"`
	WorldY        float64 `json:"worldY"`
	WorldRotation float64 `json:"worldRotation"`
}

// CutoutPart is one body part: the triangles whose strongest influence is its bone, drawn alone in the rest pose.
type CutoutPart struct {
	Name string `json:"name"`
	Bone string `json:"bone"`
	// Region is where the part sits on the atlas page, [x, y, w, h] in pixels from its top left.
	Region [4]int `json:"region"`
	// Pivot is the bone's joint in the region, in pixels from its top left; it may lie outside the region.
	Pivot [2]float64 `json:"pivot"`
	// Canvas is the region's place in the rest pose, [x, y, w, h] in pixels with +Y down from the ground anchor.
	Canvas [4]int `json:"canvas"`
	// Depth is the part's mean distance along the view, in metres; the parts are drawn from the farthest.
	Depth float64 `json:"depth"`

	// projected is the rest-pose bounding box of the part's vertices on the canvas, [x0, y0, x1, y1].
	projected [4]float64
	// attach is the region attachment in its bone's space, Spine's convention: centre x, y and rotation.
	attach [3]float64
}

// CutoutKey is one key of a bone's timeline: its offset from the setup pose at Time seconds, in pixels (+Y up) and degrees counter-clockwise.
type CutoutKey struct {
	Time     float64
	X, Y     float64
	Rotation float64
}

// CutoutAnimation is one clip of the character, projected into the view.
type CutoutAnimation struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	Loop     bool    `json:"loop,omitempty"`
	Keys     int     `json:"keys"`
	// Bones maps each bone that moves to its keys; a bone whose rotation or translation never leaves the setup pose has none of that channel.
	Bones map[string]*CutoutTimeline `json:"-"`
}

// CutoutTimeline holds one bone's keys, Rotate and Translate empty when that channel stays at the setup pose.
type CutoutTimeline struct {
	Rotate    []CutoutKey
	Translate []CutoutKey
}

// CutoutRig is a baked cutout: the atlas page, the 2D skeleton and the clips.
type CutoutRig struct {
	View string  `json:"view"`
	PPM  float64 `json:"pixelsPerMetre"`
	// Anchor is where the skeleton's origin, the rest pose's ground anchor, lies in the view: metres along its right and up axes (+Z and +Y from the side, +X and +Y from the front).
	Anchor [2]float64 `json:"anchor"`
	Image  string     `json:"image"`
	// Width and Height are the atlas page's size.
	Width  int `json:"width"`
	Height int `json:"height"`
	// Bounds is the setup pose's extent, [x, y, w, h] in Spine's skeleton space (+Y up).
	Bounds     [4]float64        `json:"bounds"`
	Bones      []CutoutBone      `json:"bones"`
	Parts      []CutoutPart      `json:"parts"`
	Animations []CutoutAnimation `json:"animations,omitempty"`
}

// CutoutResult is a baked cutout and what was found along the way.
type CutoutResult struct {
	Sheet       *image.NRGBA
	Rig         *CutoutRig
	Diagnostics []diag.Diagnostic
	Device      rendercore.DeviceInfo
}

func (o *CutoutOptions) validate() error {
	switch o.View {
	case CutoutSide, CutoutFront:
	default:
		return usagef("-cutout must be %s or %s, got %q", CutoutSide, CutoutFront, o.View)
	}
	if o.Scene == "" {
		return usagef("-cutout needs the scene or model file of a rigged character")
	}
	if o.W < 1 || o.H < 1 {
		return usagef("-size must be positive, got %dx%d", o.W, o.H)
	}
	if o.Margin < 0 || 2*o.Margin >= min(o.W, o.H) {
		return usagef("-margin must be at least 0 and leave room in the %dx%d box, got %d", o.W, o.H, o.Margin)
	}
	if !finite(o.PPM) || o.PPM < 0 {
		return usagef("-ppm must be a positive number of pixels per metre, got %v", o.PPM)
	}
	if o.FPS < 1 || o.FPS > animcore.MaxFPS {
		return usagef("-fps must be between 1 and %d, got %d", animcore.MaxFPS, o.FPS)
	}
	if o.SS < 1 || o.SS > rendercore.MaxSS {
		return usagef("-ss must be between 1 and %d, got %d", rendercore.MaxSS, o.SS)
	}
	if o.MSAA != 1 && o.MSAA != 4 {
		return usagef("-msaa must be 1 or 4, got %d", o.MSAA)
	}
	if _, err := rendercore.ParseShading(o.Shading); err != nil {
		return usagef("-shading: %v", err)
	}
	if o.Load == nil {
		return errors.New("spritesheet: no Loader")
	}
	return nil
}

// cutoutView is the orthonormal basis of a view: right and up span the picture, fwd points from the camera into the scene, and toward = right x up points back at the camera, the axis a counter-clockwise turn on the picture turns about.
type cutoutView struct{ right, up, fwd, toward math3d.Vec3 }

func viewBasis(view string) cutoutView {
	if view == CutoutFront {
		return cutoutView{right: math3d.Vec3{X: 1}, up: math3d.Vec3{Y: 1}, fwd: math3d.Vec3{Z: -1}, toward: math3d.Vec3{Z: 1}}
	}
	return cutoutView{right: math3d.Vec3{Z: 1}, up: math3d.Vec3{Y: 1}, fwd: math3d.Vec3{X: 1}, toward: math3d.Vec3{X: -1}}
}

// triSet is the triangles of one mesh, a drawable part or one of its LODs, each with the bone it goes to (-1 for none), and the indices it had when loaded.
type triSet struct {
	mesh  *render3d.Mesh
	orig  []uint32
	bones []int
	// world is each vertex's rest position in world space.
	world []math3d.Vec3
}

// cutoutSubject is the rigged character in a loaded scene: its joints, the 2D bones they become (bone 0 is the root), and its triangles sorted to them.
type cutoutSubject struct {
	b      *scenemodel.Built
	joints []*scene3d.Node // joints[i] is bone i+1
	parent []int           // parent bone of each bone, -1 for the root
	names  []string        // bone names, sanitised and unique
	sets   []triSet        // the subject's meshes
	others []triSet        // every other mesh, hidden while the parts draw
	hidden []*scene3d.Node // terrain nodes hidden while the parts draw
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// BakeCutout bakes the rigged character of o.Scene into a cutout: one picture per body part, packed on one page, a 2D skeleton whose bones sit at the joints projected into the view, and the character's clips projected onto it.
func BakeCutout(o CutoutOptions) (*CutoutResult, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	res := &CutoutResult{}
	sc, ds, err := o.Load(o.Scene)
	res.Diagnostics = append(res.Diagnostics, ds...)
	if err != nil {
		return res, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return res, nil
	}
	if o.Studio {
		scenecore8.ApplyStudioLighting(sc.Built)
	}
	sub, err := findCutoutSubject(sc.Built, o.Target)
	if err != nil {
		return res, err
	}
	v := viewBasis(o.View)

	// Rest-pose extent of the whole character in the view, which sets the scale and the ground anchor.
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range sub.sets {
		forTris(s, func(_ int, a, b, c uint32) {
			for _, vi := range [3]uint32{a, b, c} {
				p := s.world[vi]
				for k, axis := range [3]math3d.Vec3{v.right, v.up, v.fwd} {
					d := float64(p.Dot(axis))
					lo[k], hi[k] = min(lo[k], d), max(hi[k], d)
				}
			}
		})
	}
	if math.IsInf(lo[0], 1) {
		return res, usagef("-cutout: %s has no skinned triangles to cut into parts", o.Scene)
	}
	ppm := o.PPM
	if ppm == 0 {
		ppm = math.Inf(1)
		if w := hi[0] - lo[0]; w > 0 {
			ppm = float64(o.W-2*o.Margin) / w
		}
		if h := hi[1] - lo[1]; h > 0 {
			ppm = min(ppm, float64(o.H-2*o.Margin)/h)
		}
		if math.IsInf(ppm, 1) {
			return res, usagef("-cutout: %s has no extent in the %s view", o.Scene, o.View)
		}
	}
	ax, ay := (lo[0]+hi[0])/2, lo[1]
	canvas := func(p math3d.Vec3) (float64, float64) {
		return (float64(p.Dot(v.right)) - ax) * ppm, -(float64(p.Dot(v.up)) - ay) * ppm
	}

	rig := &CutoutRig{View: o.View, PPM: ppm, Anchor: [2]float64{ax, ay}, Image: o.Image}
	poses := newPoser(sub, v, ax, ay, ppm)
	rig.Bones = poses.setup()

	// Each bone's triangles drawn alone, in the rest pose.
	type partGeom struct {
		box     [4]float64
		depth   float64
		samples int
	}
	geoms := make([]partGeom, len(sub.names))
	for i := range geoms {
		geoms[i].box = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	}
	for _, s := range sub.sets {
		forTris(s, func(t int, a, b, c uint32) {
			g := &geoms[s.bones[t]]
			for _, vi := range [3]uint32{a, b, c} {
				x, y := canvas(s.world[vi])
				g.box = [4]float64{min(g.box[0], x), min(g.box[1], y), max(g.box[2], x), max(g.box[3], y)}
				g.depth += float64(s.world[vi].Dot(v.fwd))
				g.samples++
			}
		})
	}
	depthMid := (lo[2] + hi[2]) / 2
	depthHalf := (hi[2]-lo[2])/2 + 1
	reach := math.Max(hi[0]-lo[0], hi[1]-lo[1]) + 1
	pad := o.Margin + 2
	rOpts := rendercore.Options{SS: o.SS, MSAA: o.MSAA, Transparent: true, Shading: o.Shading, Device: o.Device}
	restore := sub.hideAll()
	defer restore()

	type rendered struct {
		part CutoutPart
		img  image.Image
	}
	var parts []rendered
	deviceSet := false
	for bi, g := range geoms {
		if g.samples == 0 {
			continue
		}
		x0, y0 := int(math.Floor(g.box[0]))-pad, int(math.Floor(g.box[1]))-pad
		x1, y1 := int(math.Ceil(g.box[2]))+pad, int(math.Ceil(g.box[3]))+pad
		w, h := x1-x0, y1-y0
		sub.show(bi)
		cx, cy := (float64(x0)+float64(w)/2)/ppm+ax, -(float64(y0)+float64(h)/2)/ppm+ay
		centre := v.right.Scale(float32(cx)).Add(v.up.Scale(float32(cy))).Add(v.fwd.Scale(float32(depthMid)))
		dist := depthHalf + reach
		cam := scene3d.NewOrthographicCamera(centre.Sub(v.fwd.Scale(float32(dist))), float32(float64(h)/ppm), float32(w)/float32(h), 0.05, float32(dist+depthHalf+1))
		cam.LookAt(centre, v.up)
		ro := rOpts
		ro.W, ro.H = w, h
		sess, err := renderanime.NewSession(sub.b, ro)
		if err != nil {
			return res, err
		}
		if !deviceSet {
			res.Device, deviceSet = sess.DeviceInfo(), true
			if o.OnDevice != nil {
				o.OnDevice(res.Device)
			}
		}
		img, _, err := sess.Frame(cam)
		_ = sess.Close()
		if err != nil {
			return res, err
		}
		tr := AlphaTrimRect(img)
		if tr == nil {
			continue
		}
		crop := image.Rect(tr[0], tr[1], tr[0]+tr[2], tr[1]+tr[3]).Inset(-o.Margin).Intersect(img.Rect)
		jx, jy := rig.Bones[bi].WorldX, -rig.Bones[bi].WorldY
		p := CutoutPart{
			Name:      sub.names[bi],
			Bone:      sub.names[bi],
			Canvas:    [4]int{x0 + crop.Min.X, y0 + crop.Min.Y, crop.Dx(), crop.Dy()},
			Pivot:     [2]float64{round4(jx - float64(x0+crop.Min.X)), round4(jy - float64(y0+crop.Min.Y))},
			Depth:     round4(g.depth / float64(g.samples)),
			projected: g.box,
		}
		parts = append(parts, rendered{part: p, img: img.SubImage(crop)})
	}
	if len(parts) == 0 {
		return res, usagef("-cutout: no part of %s drew any pixels", o.Scene)
	}

	// Farthest first, so nearer parts draw over them.
	slices.SortStableFunc(parts, func(a, b rendered) int { return cmp.Compare(b.part.Depth, a.part.Depth) })
	inputs := make([]mediasprite.SpriteAtlasInput, len(parts))
	for i, p := range parts {
		inputs[i] = mediasprite.SpriteAtlasInput{Name: p.part.Name, Image: p.img}
	}
	packed, err := mediasprite.PackSpriteAtlas(inputs, mediasprite.SpriteAtlasOptions{MaxSize: mediasprite.MaxSpriteAtlasMaxSize, Pad: 2, Extrude: 1, Pow2: o.POT})
	if err != nil {
		return res, fmt.Errorf("-cutout: %w", err)
	}
	at := map[string]mediasprite.SpriteRect{}
	for _, e := range packed.Entries {
		at[e.Name] = e.Frame
	}
	bounds := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	boneIdx := map[string]int{}
	for i, b := range rig.Bones {
		boneIdx[b.Name] = i
	}
	for _, p := range parts {
		cp := p.part
		f := at[cp.Name]
		cp.Region = [4]int{f.X, f.Y, f.W, f.H}
		// The region's centre in the bone's space, and the turn that stands it upright.
		b := rig.Bones[boneIdx[cp.Bone]]
		mx, my := float64(cp.Canvas[0])+float64(cp.Canvas[2])/2, -(float64(cp.Canvas[1]) + float64(cp.Canvas[3])/2)
		lx, ly := rotate2D(mx-b.WorldX, my-b.WorldY, -b.WorldRotation)
		cp.attach = [3]float64{round4(lx), round4(ly), round4(-b.WorldRotation)}
		bounds = [4]float64{min(bounds[0], float64(cp.Canvas[0])), min(bounds[1], -float64(cp.Canvas[1]+cp.Canvas[3])), max(bounds[2], float64(cp.Canvas[0]+cp.Canvas[2])), max(bounds[3], -float64(cp.Canvas[1]))}
		rig.Parts = append(rig.Parts, cp)
	}
	rig.Bounds = [4]float64{bounds[0], bounds[1], bounds[2] - bounds[0], bounds[3] - bounds[1]}
	rig.Width, rig.Height = packed.Width, packed.Height
	res.Sheet = packed.Image

	restore()
	if rig.Animations, err = poses.clips(o); err != nil {
		return res, err
	}
	for _, n := range o.LoopNames {
		if !slices.ContainsFunc(rig.Animations, func(a CutoutAnimation) bool { return a.Name == n }) {
			return res, usagef("-loop=%s: the character has no clip named %q", n, n)
		}
	}
	res.Rig = rig
	return res, nil
}

// rotate2D turns (x, y) counter-clockwise by deg degrees.
func rotate2D(x, y, deg float64) (float64, float64) {
	s, c := math.Sincos(deg * math.Pi / 180)
	return x*c - y*s, x*s + y*c
}

// forTris calls fn with each triangle of s that goes to a bone and its three vertex indices.
func forTris(s triSet, fn func(t int, a, b, c uint32)) {
	for t, bone := range s.bones {
		if bone < 0 {
			continue
		}
		if s.orig == nil {
			fn(t, uint32(3*t), uint32(3*t+1), uint32(3*t+2))
			continue
		}
		fn(t, s.orig[3*t], s.orig[3*t+1], s.orig[3*t+2])
	}
}

// degenerate is the index list of a mesh drawing nothing: one triangle on its first vertex, which every mesh that can upload has.
var degenerate = []uint32{0, 0, 0}

// hideAll leaves every mesh of the scene drawing nothing, and its terrains hidden, until the returned function puts them back.
func (s *cutoutSubject) hideAll() func() {
	for _, set := range append(slices.Clone(s.sets), s.others...) {
		if len(set.mesh.Positions) > 0 {
			set.mesh.Indices = degenerate
		}
	}
	var vis []bool
	for _, n := range s.hidden {
		vis = append(vis, n.Visible)
		n.SetVisible(false)
	}
	done := false
	return func() {
		if done {
			return
		}
		done = true
		for _, set := range append(slices.Clone(s.sets), s.others...) {
			set.mesh.Indices = set.orig
		}
		for i, n := range s.hidden {
			n.SetVisible(vis[i])
		}
	}
}

// show makes the subject's meshes draw bone's triangles alone.
func (s *cutoutSubject) show(bone int) {
	for _, set := range s.sets {
		var idx []uint32
		forTris(set, func(t int, a, b, c uint32) {
			if set.bones[t] == bone {
				idx = append(idx, a, b, c)
			}
		})
		if idx == nil {
			idx = degenerate
		}
		set.mesh.Indices = idx
	}
}

// findCutoutSubject finds the rigged character in b: the visible skinned drawables (under target's object when one is given), the joints of their skins, and the rigid drawables hanging from those joints, each triangle sorted to the joint with the most weight on it.
func findCutoutSubject(b *scenemodel.Built, target string) (*cutoutSubject, error) {
	var under *scene3d.Node
	if target != "" {
		if under = b.Objects[target]; under == nil {
			return nil, usagef("-target: no object %q in the scene", target)
		}
	}
	inTarget := func(n *scene3d.Node) bool { return under == nil || n == under || n.IsDescendantOf(under) }
	sub := &cutoutSubject{b: b, parent: []int{-1}, names: []string{"root"}}
	boneOf := map[*scene3d.Node]int{}
	var order []*scene3d.Node
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || !d.Node.EffectiveVisible() || !inTarget(d.Node) {
			continue
		}
		for _, j := range d.Skin.Joints {
			if j != nil && boneOf[j] == 0 {
				boneOf[j] = -1
				order = append(order, j)
			}
		}
	}
	if len(order) == 0 {
		if target != "" {
			return nil, usagef("-cutout: %q has no visible skinned mesh", target)
		}
		return nil, usagef("-cutout needs a rigged character: the scene has no visible skinned mesh")
	}
	// Bones depth first from the outermost joints, children in the order the skins list them.
	isJoint := map[*scene3d.Node]bool{}
	for _, j := range order {
		isJoint[j] = true
	}
	jointParent := func(n *scene3d.Node) *scene3d.Node {
		for p := n.Parent(); p != nil; p = p.Parent() {
			if isJoint[p] {
				return p
			}
		}
		return nil
	}
	kids := map[*scene3d.Node][]*scene3d.Node{}
	for _, j := range order {
		p := jointParent(j)
		kids[p] = append(kids[p], j)
	}
	used := map[string]bool{"root": true}
	var visit func(n *scene3d.Node, parent int)
	visit = func(n *scene3d.Node, parent int) {
		bi := len(sub.names)
		boneOf[n] = bi
		sub.joints = append(sub.joints, n)
		sub.parent = append(sub.parent, parent)
		name := unsafeName.ReplaceAllString(n.Name, "_")
		if name == "" {
			name = fmt.Sprintf("bone%d", bi)
		}
		for base, k := name, 2; used[name]; k++ {
			name = fmt.Sprintf("%s_%d", base, k)
		}
		used[name] = true
		sub.names = append(sub.names, name)
		for _, c := range kids[n] {
			visit(c, bi)
		}
	}
	for _, r := range kids[nil] {
		visit(r, 0)
	}

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		inSubject := d.Node.EffectiveVisible() && inTarget(d.Node)
		rigid := -1
		if inSubject && d.Skin == nil {
			if j := jointParentOrSelf(d.Node, isJoint); j != nil {
				rigid = boneOf[j]
			} else {
				inSubject = false
			}
		}
		var jm []math3d.Mat4
		if inSubject && d.Skin != nil {
			jm = d.Skin.JointMatrices(nil, nil)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			levels := []struct {
				mesh *render3d.Mesh
				skin *scenemodel.PartSkin
			}{{&p.Mesh, p.Skin}}
			for li := range p.LODs {
				levels = append(levels, struct {
					mesh *render3d.Mesh
					skin *scenemodel.PartSkin
				}{&p.LODs[li].Mesh, p.LODs[li].Skin})
			}
			for _, lv := range levels {
				set := triSet{mesh: lv.mesh, orig: lv.mesh.Indices}
				n := len(lv.mesh.Indices) / 3
				if lv.mesh.Indices == nil {
					n = len(lv.mesh.Positions) / 3
				}
				set.bones = make([]int, n)
				for t := range set.bones {
					set.bones[t] = -1
				}
				if !inSubject || len(lv.mesh.Positions) == 0 {
					sub.others = append(sub.others, set)
					continue
				}
				skinned := d.Skin != nil && lv.skin != nil && len(lv.skin.Joints) == len(lv.mesh.Positions) && len(lv.skin.Weights) == len(lv.mesh.Positions)
				if d.Skin != nil && !skinned {
					sub.others = append(sub.others, set)
					continue
				}
				set.world = make([]math3d.Vec3, len(lv.mesh.Positions))
				world := d.Node.WorldMatrix()
				for vi, pos := range lv.mesh.Positions {
					if !skinned {
						set.world[vi] = world.TransformPoint(pos)
						continue
					}
					var acc math3d.Vec3
					js, ws := lv.skin.Joints[vi], lv.skin.Weights[vi]
					for k, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
						if w != 0 && int(js[k]) < len(jm) {
							acc = acc.Add(jm[js[k]].TransformPoint(pos).Scale(w))
						}
					}
					set.world[vi] = acc
				}
				for t := range set.bones {
					a, bb, c := uint32(3*t), uint32(3*t+1), uint32(3*t+2)
					if set.orig != nil {
						a, bb, c = set.orig[3*t], set.orig[3*t+1], set.orig[3*t+2]
					}
					if !skinned {
						set.bones[t] = rigid
						continue
					}
					set.bones[t] = dominantBone(d.Skin, lv.skin, boneOf, a, bb, c)
				}
				sub.sets = append(sub.sets, set)
			}
		}
	}
	for _, t := range b.TerrainList {
		if t != nil && t.Node != nil {
			sub.hidden = append(sub.hidden, t.Node)
		}
	}
	return sub, nil
}

// jointParentOrSelf returns n when it is a joint, else its nearest ancestor that is, or nil.
func jointParentOrSelf(n *scene3d.Node, isJoint map[*scene3d.Node]bool) *scene3d.Node {
	for ; n != nil; n = n.Parent() {
		if isJoint[n] {
			return n
		}
	}
	return nil
}

// dominantBone returns the bone of the joint with the most weight over the triangle's three vertices, the lowest joint index on a tie, or -1 when none carries weight.
func dominantBone(skin *scenemodel.Skin, ps *scenemodel.PartSkin, boneOf map[*scene3d.Node]int, a, b, c uint32) int {
	var sum map[uint16]float32
	for _, vi := range [3]uint32{a, b, c} {
		js, ws := ps.Joints[vi], ps.Weights[vi]
		for k, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
			if w > 0 {
				if sum == nil {
					sum = map[uint16]float32{}
				}
				sum[js[k]] += w
			}
		}
	}
	best, bestW := -1, float32(0)
	for j, w := range sum {
		if w > bestW || (w == bestW && best >= 0 && int(j) < best) {
			best, bestW = int(j), w
		}
	}
	if best < 0 || best >= len(skin.Joints) || skin.Joints[best] == nil {
		return -1
	}
	return boneOf[skin.Joints[best]]
}
