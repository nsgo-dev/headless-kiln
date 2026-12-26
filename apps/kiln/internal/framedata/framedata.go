// Package framedata reads a fighting game's frame data from a rigged model's attack clips: the startup, active and recovery frames and invulnerability windows the clips' events mark, the hitbox each active frame poses, and how far those boxes reach.
package framedata

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The clip events frame data reads: hit_start and hit_end bound an active window and iframe_start and iframe_end an invulnerable one; a clip with no hit_start or hit_end is active for Options.HitActive from each hit event, the one kiln clip attack writes.
const (
	EventHitStart    = "hit_start"
	EventHitEnd      = "hit_end"
	EventHit         = "hit"
	EventIFrameStart = "iframe_start"
	EventIFrameEnd   = "iframe_end"
)

// DefaultHitActive is how long, in seconds, a lone hit event stays active: three frames at 60 fps.
const DefaultHitActive = 0.05

// Window is a run of frames from First to Last, both included, numbered from 0 at the report's fps.
type Window struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

// Volume is a hitbox attached to a bone: Center and Rotation (x, y, z, w) place its frame in the bone's space at the rest pose, a box spans Half along that frame's axes, and a capsule's segment, HalfHeight long each way, runs along its Y axis.
type Volume struct {
	Name       string     `json:"name"`
	Bone       string     `json:"bone"`
	Shape      string     `json:"shape"`
	Center     [3]float64 `json:"center"`
	Rotation   [4]float64 `json:"rotation"`
	Half       [3]float64 `json:"half,omitempty"`
	Radius     float64    `json:"radius,omitempty"`
	HalfHeight float64    `json:"halfHeight,omitempty"`
}

// Shapes a Volume and a Box can have.
const (
	ShapeSphere  = "sphere"
	ShapeCapsule = "capsule"
	ShapeBox     = "obb"
)

// Box is one volume posed on one active frame, in the model's world space (glTF axes, metres): Center and Rotation place the shape, HalfExtents bound it along the rotated axes (a capsule's radius across and its half segment plus radius along Y), and Min and Max are its axis-aligned bounds.
type Box struct {
	Frame       int        `json:"frame"`
	Volume      string     `json:"volume"`
	Shape       string     `json:"shape"`
	Center      [3]float64 `json:"center"`
	Rotation    [4]float64 `json:"rotation"`
	HalfExtents [3]float64 `json:"halfExtents"`
	Radius      float64    `json:"radius,omitempty"`
	HalfHeight  float64    `json:"halfHeight,omitempty"`
	Min         [3]float64 `json:"min"`
	Max         [3]float64 `json:"max"`
}

// Reach is the arc a move's boxes sweep over its active frames: Origin is the root's ground point at frame 0, Distance the farthest any box gets from it across the ground, Forward the farthest along +Z, which the rig faces, MinHeight and MaxHeight the lowest and highest point, and Min and Max the union of the boxes' bounds.
type Reach struct {
	Origin    [3]float64 `json:"origin"`
	Distance  float64    `json:"distance"`
	Forward   float64    `json:"forward"`
	MinHeight float64    `json:"minHeight"`
	MaxHeight float64    `json:"maxHeight"`
	Min       [3]float64 `json:"min"`
	Max       [3]float64 `json:"max"`
}

// Move is one clip's frame data. Startup counts the frames before the first active one, Active the active frames and Recovery those after the last; a clip with only invulnerability has no active frames and counts none of the three.
type Move struct {
	Clip          string   `json:"clip"`
	Duration      float64  `json:"duration"`
	Frames        int      `json:"frames"`
	Startup       int      `json:"startup"`
	Active        int      `json:"active"`
	Recovery      int      `json:"recovery"`
	ActiveWindows []Window `json:"activeWindows"`
	Invulnerable  []Window `json:"invulnerable"`
	Volumes       []string `json:"volumes,omitempty"`
	Boxes         []Box    `json:"boxes,omitempty"`
	Reach         *Reach   `json:"reach,omitempty"`

	// hits and iframes are the windows in seconds, which a sprite sheet at another fps classifies its frames by.
	hits, iframes []span
	// hurt are the Options.Hurt volumes posed on every frame that is not invulnerable, and origin the root's ground point at frame 0 that NSGo measures boxes from.
	hurt   []Box
	origin [3]float64
}

// Report is the frame data of a model's moves at FPS; Root is the node reach is measured from.
type Report struct {
	FPS   int    `json:"fps"`
	Root  string `json:"root,omitempty"`
	Moves []Move `json:"moves"`
}

// Options choose the clips and hitboxes Analyze reads.
type Options struct {
	// FPS is the frame rate frames are counted at.
	FPS int
	// Clip is the one clip to read, or every clip with hit or iframe events when empty.
	Clip string
	// HitActive is how long a lone hit event stays active in seconds; DefaultHitActive when 0.
	HitActive float64
	// Manifest is the kiln hitbox volumes the moves' boxes come from, and Names the volumes to sweep; without Names, its hitbox-role volumes, or else the hand, forearm or upper arm on the side a move's hit event names.
	Manifest *authormeshchest.HitboxManifest
	Names    []string
	// Bone, used instead of Manifest, sweeps a sphere of Radius metres at a bone's or socket's origin.
	Bone   string
	Radius float64
	// Hurt also poses the Manifest's hurtbox-role volumes on every frame of every move that is not invulnerable, for NSGo, whose moves carry their hurtboxes.
	Hurt bool
}

// span is a window in seconds, from start to before end, with the payload of the event that opened it.
type span struct {
	start, end float64
	payload    string
}

// timeEps absorbs the float32 rounding of event times, so an event on a frame's time makes that frame its first.
const timeEps = 1e-6

// Analyze reads the frame data of doc's clips.
func Analyze(doc *gltf.Document, o Options) (*Report, error) {
	if o.FPS < 1 || o.FPS > 240 {
		return nil, fmt.Errorf("framedata: fps must be 1 to 240, got %d", o.FPS)
	}
	if o.HitActive == 0 {
		o.HitActive = DefaultHitActive
	}
	if o.HitActive < 0 || math.IsNaN(o.HitActive) || math.IsInf(o.HitActive, 0) {
		return nil, fmt.Errorf("framedata: hit active time must be positive, got %g", o.HitActive)
	}
	if o.Bone != "" && (o.Radius <= 0 || math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0)) {
		return nil, fmt.Errorf("framedata: radius must be positive, got %g", o.Radius)
	}
	if len(doc.Animations) == 0 {
		return nil, errors.New("framedata: the model has no clips")
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		return nil, fmt.Errorf("framedata: %w", err)
	}
	player.SetLoop(false)

	rep := &Report{FPS: o.FPS, Moves: []Move{}}
	rootNode := -1
	var hurtVols []Volume
	var hurtNodes []int
	if o.Hurt && o.Manifest != nil {
		for _, v := range o.Manifest.Volumes {
			if v.Role != authormeshchest.HitboxRoleHurtbox {
				continue
			}
			n := nodeIndex(doc, v.ParentBone)
			if n < 0 {
				return nil, fmt.Errorf("framedata: hurtbox %q follows %q, which names no node of the model", v.Name, v.ParentBone)
			}
			hurtVols, hurtNodes = append(hurtVols, FromManifest(v)), append(hurtNodes, n)
		}
	}
	names := make([]string, len(doc.Animations))
	for i, an := range doc.Animations {
		names[i] = an.Name
	}
	only := animclipsel.Find(names, o.Clip)
	for ai, an := range doc.Animations {
		if o.Clip != "" && ai != only {
			continue
		}
		clip, err := anim3d.ClipFromGLTF(doc, ai)
		if err != nil {
			return nil, fmt.Errorf("framedata: clip %q: %w", an.Name, err)
		}
		events := slices.Clone(clip.Events)
		slices.SortStableFunc(events, func(a, b anim3d.ClipEvent) int { return cmp.Compare(a.Time, b.Time) })
		hits, err := pairSpans(events, EventHitStart, EventHitEnd)
		if err != nil {
			return nil, fmt.Errorf("framedata: clip %q: %w", an.Name, err)
		}
		if len(hits) == 0 {
			for _, e := range events {
				if e.Name == EventHit {
					hits = append(hits, span{float64(e.Time), float64(e.Time) + o.HitActive, e.Payload})
				}
			}
		}
		iframes, err := pairSpans(events, EventIFrameStart, EventIFrameEnd)
		if err != nil {
			return nil, fmt.Errorf("framedata: clip %q: %w", an.Name, err)
		}
		if len(hits) == 0 && len(iframes) == 0 {
			if o.Clip != "" {
				return nil, fmt.Errorf("framedata: clip %q has no %s/%s, %s or %s/%s events; add them with kiln clip events -add", an.Name, EventHitStart, EventHitEnd, EventHit, EventIFrameStart, EventIFrameEnd)
			}
			continue
		}
		if err := player.Play(ai); err != nil {
			return nil, fmt.Errorf("framedata: clip %q: %w", an.Name, err)
		}
		player.SetLoop(false)
		dur := player.Duration().Seconds()
		m := Move{Clip: an.Name, Duration: r6(dur), Frames: max(1, int(math.Round(dur*float64(o.FPS)))), hits: hits, iframes: iframes}
		active := frameSet(hits, m.Frames, o.FPS)
		m.ActiveWindows = runs(active)
		m.Invulnerable = runs(frameSet(iframes, m.Frames, o.FPS))
		if len(m.ActiveWindows) > 0 {
			first, last := m.ActiveWindows[0].First, m.ActiveWindows[len(m.ActiveWindows)-1].Last
			m.Startup, m.Recovery = first, m.Frames-1-last
			for _, a := range active {
				if a {
					m.Active++
				}
			}
			vols, err := pickVolumes(o, side(hits[0].payload))
			if err != nil {
				return nil, fmt.Errorf("framedata: clip %q: %w", an.Name, err)
			}
			nodes := make([]int, len(vols))
			for i, v := range vols {
				if nodes[i] = nodeIndex(doc, v.Bone); nodes[i] < 0 {
					return nil, fmt.Errorf("framedata: hitbox %q follows %q, which names no node of the model", v.Name, v.Bone)
				}
				m.Volumes = append(m.Volumes, v.Name)
			}
			if rootNode < 0 {
				rootNode = topAncestor(doc, nodes[0])
				rep.Root = doc.Nodes[rootNode].Name
			}
			for k, a := range active {
				if !a {
					continue
				}
				player.Seek(frameTime(k, o.FPS))
				for i, v := range vols {
					m.Boxes = append(m.Boxes, pose(v, mat64(player.WorldTransform(nodes[i])), k))
				}
			}
			player.Seek(0)
			origin := mat64(player.WorldTransform(rootNode)).point([3]float64{})
			m.Reach = reach(m.Boxes, [3]float64{origin[0], 0, origin[2]})
			m.origin = m.Reach.Origin
		}
		if o.Hurt {
			if m.Reach == nil && len(hurtNodes) > 0 {
				root := rootNode
				if root < 0 {
					root = topAncestor(doc, hurtNodes[0])
				}
				player.Seek(0)
				origin := mat64(player.WorldTransform(root)).point([3]float64{})
				m.origin = r6v([3]float64{origin[0], 0, origin[2]})
			}
			inv := frameSet(iframes, m.Frames, o.FPS)
			for k := 0; k < m.Frames && len(hurtVols) > 0; k++ {
				if inv[k] {
					continue
				}
				player.Seek(frameTime(k, o.FPS))
				for i, v := range hurtVols {
					m.hurt = append(m.hurt, pose(v, mat64(player.WorldTransform(hurtNodes[i])), k))
				}
			}
		}
		if m.ActiveWindows == nil {
			m.ActiveWindows = []Window{}
		}
		if m.Invulnerable == nil {
			m.Invulnerable = []Window{}
		}
		rep.Moves = append(rep.Moves, m)
	}
	if len(rep.Moves) == 0 {
		if o.Clip != "" {
			return nil, diag.Usagef("framedata: the model has no clip %q (it has %s)", o.Clip, strings.Join(names, ", "))
		}
		return nil, fmt.Errorf("framedata: no clip has %s/%s, %s or %s/%s events; add them with kiln clip events -add", EventHitStart, EventHitEnd, EventHit, EventIFrameStart, EventIFrameEnd)
	}
	return rep, nil
}

// pairSpans pairs each start event with the end event after it.
func pairSpans(events []anim3d.ClipEvent, start, end string) ([]span, error) {
	var out []span
	open := -1
	for _, e := range events {
		switch e.Name {
		case start:
			if open >= 0 {
				return nil, fmt.Errorf("%s at %gs follows the %s at %gs with no %s between them", start, e.Time, start, out[open].start, end)
			}
			out = append(out, span{start: float64(e.Time), payload: e.Payload})
			open = len(out) - 1
		case end:
			if open < 0 {
				return nil, fmt.Errorf("%s at %gs has no %s before it", end, e.Time, start)
			}
			out[open].end = float64(e.Time)
			open = -1
		}
	}
	if open >= 0 {
		return nil, fmt.Errorf("%s at %gs has no %s after it", start, out[open].start, end)
	}
	return out, nil
}

// frameSet marks the frames of a clip n frames long at fps whose time falls in one of spans; a span shorter than a frame still holds the first frame at or after its start.
func frameSet(spans []span, n, fps int) []bool {
	set := make([]bool, n)
	for _, s := range spans {
		first := int(math.Ceil((s.start - timeEps) * float64(fps)))
		last := int(math.Ceil((s.end-timeEps)*float64(fps))) - 1
		first = min(max(first, 0), n-1)
		last = min(max(last, first), n-1)
		for k := first; k <= last; k++ {
			set[k] = true
		}
	}
	return set
}

// runs returns the runs of set frames in order.
func runs(set []bool) []Window {
	var out []Window
	for k, on := range set {
		switch {
		case !on:
		case len(out) > 0 && out[len(out)-1].Last == k-1:
			out[len(out)-1].Last = k
		default:
			out = append(out, Window{k, k})
		}
	}
	return out
}

// inSpans reports whether t seconds falls in one of spans.
func inSpans(spans []span, t float64) bool {
	for _, s := range spans {
		if t >= s.start-timeEps && t < s.end-timeEps {
			return true
		}
	}
	return false
}

// frameTime is when frame k (from 0) of a clip at fps is posed, rounded to the nanosecond from the whole number k.
func frameTime(k, fps int) time.Duration {
	return time.Duration(math.Round(float64(k) * float64(time.Second) / float64(fps)))
}

// side reads the arm a hit event's payload names, r unless it names the left.
func side(payload string) string {
	switch strings.ToLower(strings.TrimSpace(payload)) {
	case "left", "l":
		return "l"
	}
	return "r"
}

// pickVolumes returns the volumes a move on side sweeps.
func pickVolumes(o Options, side string) ([]Volume, error) {
	if o.Bone != "" {
		return []Volume{{Name: o.Bone, Bone: o.Bone, Shape: ShapeSphere, Rotation: [4]float64{0, 0, 0, 1}, Radius: o.Radius}}, nil
	}
	if o.Manifest == nil || len(o.Manifest.Volumes) == 0 {
		return nil, errors.New("no hitbox volumes to sweep")
	}
	byName := map[string]authormeshchest.HitboxVolume{}
	var names []string
	for _, v := range o.Manifest.Volumes {
		byName[v.Name] = v
		names = append(names, v.Name)
	}
	var out []Volume
	if len(o.Names) > 0 {
		for _, n := range o.Names {
			v, ok := byName[n]
			if !ok {
				return nil, fmt.Errorf("no hitbox volume %q (there are %s)", n, strings.Join(names, ", "))
			}
			out = append(out, FromManifest(v))
		}
		return out, nil
	}
	for _, v := range o.Manifest.Volumes {
		if v.Role == authormeshchest.HitboxRoleHitbox {
			out = append(out, FromManifest(v))
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	for _, base := range []string{"hand", "forearm", "upper_arm"} {
		if v, ok := byName[base+"_"+side]; ok {
			return []Volume{FromManifest(v)}, nil
		}
	}
	return nil, fmt.Errorf("no hitbox-role volume and no hand_%s, forearm_%s or upper_arm_%s volume to sweep; name one with -volume (there are %s)", side, side, side, strings.Join(names, ", "))
}

// FromManifest returns the volume a kiln hitbox manifest entry describes.
func FromManifest(v authormeshchest.HitboxVolume) Volume {
	out := Volume{Name: v.Name, Bone: v.ParentBone, Center: v.LocalCenter, Rotation: v.LocalOrientation, Radius: v.Radius, HalfHeight: v.HalfHeight}
	if out.Rotation == ([4]float64{}) {
		out.Rotation = [4]float64{0, 0, 0, 1}
	}
	switch v.Type {
	case authormeshchest.HitboxShapeSphere:
		out.Shape, out.Rotation = ShapeSphere, [4]float64{0, 0, 0, 1}
	case authormeshchest.HitboxShapeCapsule:
		out.Shape = ShapeCapsule
	default:
		out.Shape = ShapeBox
		if v.Extents != nil {
			out.Half = *v.Extents
		}
	}
	return out
}

// nodeIndex returns the index of the node called name, or -1.
func nodeIndex(doc *gltf.Document, name string) int {
	for i, n := range doc.Nodes {
		if n.Name == name {
			return i
		}
	}
	return -1
}

// topAncestor returns the root of the node tree holding node i.
func topAncestor(doc *gltf.Document, i int) int {
	for seen := 0; seen < len(doc.Nodes); seen++ {
		p := doc.Nodes[i].Parent
		if p < 0 || p >= len(doc.Nodes) {
			break
		}
		i = p
	}
	return i
}

// mat4 is a column-major affine matrix in float64.
type mat4 [16]float64

func mat64(m math3d.Mat4) mat4 {
	var out mat4
	for i, v := range m {
		out[i] = float64(v)
	}
	return out
}

func (m mat4) point(p [3]float64) [3]float64 {
	return [3]float64{
		m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12],
		m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13],
		m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14],
	}
}

func (m mat4) dir(d [3]float64) [3]float64 {
	return [3]float64{
		m[0]*d[0] + m[4]*d[1] + m[8]*d[2],
		m[1]*d[0] + m[5]*d[1] + m[9]*d[2],
		m[2]*d[0] + m[6]*d[1] + m[10]*d[2],
	}
}

// pose places v on a bone whose world matrix is bone, on frame k.
func pose(v Volume, bone mat4, k int) Box {
	rot := quatAxes(v.Rotation)
	var axes [3][3]float64
	var scale [3]float64
	for i := range 3 {
		axes[i] = bone.dir(rot[i])
		scale[i] = length(axes[i])
	}
	axes = orthonormal(axes)
	b := Box{Frame: k, Volume: v.Name, Shape: v.Shape}
	c := bone.point(v.Center)
	var half [3]float64
	switch v.Shape {
	case ShapeSphere:
		axes = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		r := v.Radius * max(scale[0], scale[1], scale[2])
		half = [3]float64{r, r, r}
		b.Radius = r6(r)
	case ShapeCapsule:
		r := v.Radius * max(scale[0], scale[2])
		hh := v.HalfHeight * scale[1]
		half = [3]float64{r, hh + r, r}
		b.Radius, b.HalfHeight = r6(r), r6(hh)
	default:
		half = [3]float64{v.Half[0] * scale[0], v.Half[1] * scale[1], v.Half[2] * scale[2]}
	}
	lo, hi := shapeBounds(v.Shape, c, axes, half, b.Radius, b.HalfHeight)
	b.Center, b.Rotation, b.HalfExtents = r6v(c), r6q(axesQuat(axes)), r6v(half)
	b.Min, b.Max = r6v(lo), r6v(hi)
	return b
}

// shapeBounds returns the axis-aligned bounds of a shape centred at c with axes and half extents half.
func shapeBounds(shape string, c [3]float64, axes [3][3]float64, half [3]float64, r, hh float64) (lo, hi [3]float64) {
	for j := range 3 {
		var e float64
		switch shape {
		case ShapeSphere:
			e = r
		case ShapeCapsule:
			e = math.Abs(axes[1][j])*hh + r
		default:
			for i := range 3 {
				e += math.Abs(axes[i][j]) * half[i]
			}
		}
		lo[j], hi[j] = c[j]-e, c[j]+e
	}
	return lo, hi
}

// reach measures the boxes from origin.
func reach(boxes []Box, origin [3]float64) *Reach {
	if len(boxes) == 0 {
		return nil
	}
	r := &Reach{Origin: r6v(origin), Min: boxes[0].Min, Max: boxes[0].Max}
	dist, fwd := math.Inf(-1), math.Inf(-1)
	for _, b := range boxes {
		for j := range 3 {
			r.Min[j] = min(r.Min[j], b.Min[j])
			r.Max[j] = max(r.Max[j], b.Max[j])
		}
		for _, p := range extremePoints(b) {
			dx, dz := p.at[0]-origin[0], p.at[2]-origin[2]
			dist = max(dist, math.Hypot(dx, dz)+p.pad)
			fwd = max(fwd, dz+p.pad)
		}
	}
	r.Distance, r.Forward = r6(dist), r6(fwd)
	r.MinHeight, r.MaxHeight = r.Min[1], r.Max[1]
	return r
}

// extremePoint is a point of a shape's core and how far its surface lies beyond it in every direction.
type extremePoint struct {
	at  [3]float64
	pad float64
}

// extremePoints are the points whose padded distances bound any convex measure of b: a box's corners, a capsule's segment ends and a sphere's centre.
func extremePoints(b Box) []extremePoint {
	axes := quatAxes(b.Rotation)
	switch b.Shape {
	case ShapeSphere:
		return []extremePoint{{b.Center, b.Radius}}
	case ShapeCapsule:
		var out []extremePoint
		for _, s := range []float64{-1, 1} {
			out = append(out, extremePoint{add(b.Center, mul(axes[1], s*b.HalfHeight)), b.Radius})
		}
		return out
	}
	var out []extremePoint
	for i := range 8 {
		p := b.Center
		for a := range 3 {
			s := -1.0
			if i&(1<<a) != 0 {
				s = 1
			}
			p = add(p, mul(axes[a], s*b.HalfExtents[a]))
		}
		out = append(out, extremePoint{p, 0})
	}
	return out
}

// quatAxes returns the rotated X, Y and Z axes of the unit quaternion q (x, y, z, w).
func quatAxes(q [4]float64) [3][3]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n == 0 {
		return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	x, y, z, w := q[0]/n, q[1]/n, q[2]/n, q[3]/n
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y + z*w), 2 * (x*z - y*w)},
		{2 * (x*y - z*w), 1 - 2*(x*x+z*z), 2 * (y*z + x*w)},
		{2 * (x*z + y*w), 2 * (y*z - x*w), 1 - 2*(x*x+y*y)},
	}
}

// axesQuat returns the unit quaternion (x, y, z, w) that turns X, Y and Z onto the orthonormal axes, w kept non-negative.
func axesQuat(a [3][3]float64) [4]float64 {
	// m[row][col] with the axes as columns.
	m00, m01, m02 := a[0][0], a[1][0], a[2][0]
	m10, m11, m12 := a[0][1], a[1][1], a[2][1]
	m20, m21, m22 := a[0][2], a[1][2], a[2][2]
	var q [4]float64
	switch tr := m00 + m11 + m22; {
	case tr > 0:
		s := 2 * math.Sqrt(tr+1)
		q = [4]float64{(m21 - m12) / s, (m02 - m20) / s, (m10 - m01) / s, s / 4}
	case m00 > m11 && m00 > m22:
		s := 2 * math.Sqrt(1+m00-m11-m22)
		q = [4]float64{s / 4, (m01 + m10) / s, (m02 + m20) / s, (m21 - m12) / s}
	case m11 > m22:
		s := 2 * math.Sqrt(1+m11-m00-m22)
		q = [4]float64{(m01 + m10) / s, s / 4, (m12 + m21) / s, (m02 - m20) / s}
	default:
		s := 2 * math.Sqrt(1+m22-m00-m11)
		q = [4]float64{(m02 + m20) / s, (m12 + m21) / s, s / 4, (m10 - m01) / s}
	}
	if q[3] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// orthonormal makes the axes a right-handed orthonormal frame by Gram-Schmidt from X then Y.
func orthonormal(a [3][3]float64) [3][3]float64 {
	x := norm(a[0])
	y := norm(sub(a[1], mul(x, dot(a[1], x))))
	return [3][3]float64{x, y, cross(x, y)}
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64 { return math.Sqrt(dot(a, a)) }
func norm(a [3]float64) [3]float64 {
	if l := length(a); l > 0 {
		return mul(a, 1/l)
	}
	return a
}

// r6 rounds to six decimals, so reports compare across architectures and never print -0.
func r6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

func r6v(v [3]float64) [3]float64 { return [3]float64{r6(v[0]), r6(v[1]), r6(v[2])} }
func r6q(q [4]float64) [4]float64 { return [4]float64{r6(q[0]), r6(q[1]), r6(q[2]), r6(q[3])} }
