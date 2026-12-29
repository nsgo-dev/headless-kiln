// Package smear bakes smear frames into a model's clip: on frames where part of the model moves fast, its mesh is stretched back along the path it came by (stretch) or trailed by fading copies of where it just was (ghosts), so a fast swing reads at a low frame rate and in a sprite sheet. Both are per-frame morph targets the clip's weights play, so every engine, and kiln sprite, shows them without a custom shader.
package smear

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Style is how a fast frame is drawn.
type Style string

const (
	// StyleStretch pulls the trailing side of each fast vertex back along its own path, so a limb elongates into the arc it swept.
	StyleStretch Style = "stretch"
	// StyleGhosts trails the fast triangles with translucent copies at where they were over the last frames, the multiple-image smear.
	StyleGhosts Style = "ghosts"
)

// Styles lists the styles in the order kiln smear documents them.
var Styles = []Style{StyleStretch, StyleGhosts}

// Defaults and limits of Options.
const (
	DefaultFPS          = 30
	DefaultThreshold    = 2.0
	DefaultLength       = 2.0
	DefaultGhosts       = 3
	DefaultGhostOpacity = 0.5
	MaxLength           = 16.0
	MaxGhosts           = 8
)

// Options choose the clip, what counts as fast and how a fast frame is drawn.
type Options struct {
	// Clip is the embedded clip to smear; empty picks the model's only clip.
	Clip string
	// FPS is the rate frames are sampled at: velocities are measured between consecutive frames and each smeared frame gets its own morph target.
	FPS int
	// Threshold is the speed in metres per second above which a vertex smears; the smear grows to full at twice it.
	Threshold float64
	// Length is how far back a full smear reaches, in frames of FPS.
	Length float64
	Style  Style
	// Ghosts is the number of copies StyleGhosts trails, spread evenly over Length, and GhostOpacity the first copy's opacity; each further copy fades by 1/Ghosts of it.
	Ghosts       int
	GhostOpacity float64
	// Bones, when set, limits the smear to the vertices these nodes and their descendants weigh: a skinned vertex by the share of its weights on them, a rigid part wholly when its node is under one.
	Bones []string
	// MaxTargets, when above 0, caps the morph targets the smear adds, keeping the strongest and dropping the frames that would play the others.
	MaxTargets int
}

// Frame is one smeared frame.
type Frame struct {
	Frame    int     `json:"frame"`
	Time     float64 `json:"time"`
	Vertices int     `json:"vertices"`
	MaxSpeed float64 `json:"maxSpeed"`
	// Morph is the target the frame plays at Weight: frames whose smears are scaled copies of one shape share its target, named after the first of them.
	Morph  string  `json:"morph,omitempty"`
	Weight float64 `json:"weight,omitempty"`
}

// Report says what Apply baked.
type Report struct {
	Clip  string `json:"clip"`
	Style Style  `json:"style"`
	FPS   int    `json:"fps"`
	// Frames is the number of sampled frames, Vertices the vertices allowed to smear and MaxSpeed the fastest of them on any frame, in metres per second.
	Frames   int     `json:"frames"`
	Vertices int     `json:"vertices"`
	MaxSpeed float64 `json:"maxSpeed"`
	Smeared  []Frame `json:"smeared"`
	// Dropped lists the frames that would smear but whose targets MaxTargets left out, weakest first out.
	Dropped []Frame `json:"dropped,omitempty"`
	// Morphs is the number of distinct morph targets the smeared frames play; a drawable carries only those that move it.
	Morphs int `json:"morphs"`
	// Drawables names the drawables that gained stretch targets; GhostNode the node StyleGhosts added and Triangles the triangles each of its copies draws.
	Drawables []string `json:"drawables,omitempty"`
	GhostNode string   `json:"ghostNode,omitempty"`
	Triangles int      `json:"triangles,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
}

// part is one mesh part sampled over the clip.
type part struct {
	d    *scenemodel.Drawable
	pi   int
	mask []float32
	// rest is each vertex's world position before posing; pos, nrm and inv per frame its world position, unit world normal and the inverse of the linear part of its world matrix.
	rest []math3d.Vec3
	pos  [][]math3d.Vec3
	nrm  [][]math3d.Vec3
	inv  [][]math3d.Mat3
	bind []math3d.Vec3 // normals in the part's own space
}

// Validate fills o's zero fields with the defaults and checks the rest.
func (o *Options) Validate() error {
	if o.FPS == 0 {
		o.FPS = DefaultFPS
	}
	if o.Threshold == 0 {
		o.Threshold = DefaultThreshold
	}
	if o.Length == 0 {
		o.Length = DefaultLength
	}
	if o.Style == "" {
		o.Style = StyleStretch
	}
	if o.Ghosts == 0 {
		o.Ghosts = DefaultGhosts
	}
	if o.GhostOpacity == 0 {
		o.GhostOpacity = DefaultGhostOpacity
	}
	switch {
	case o.FPS < 1 || o.FPS > 240:
		return fmt.Errorf("smear: fps must be 1 to 240, got %d", o.FPS)
	case !(o.Threshold > 0) || math.IsInf(o.Threshold, 0):
		return fmt.Errorf("smear: threshold must be a positive speed, got %v", o.Threshold)
	case !(o.Length > 0) || o.Length > MaxLength:
		return fmt.Errorf("smear: length must be above 0 and at most %v frames, got %v", MaxLength, o.Length)
	case !slices.Contains(Styles, o.Style):
		return fmt.Errorf("smear: style must be stretch or ghosts, got %q", o.Style)
	case o.Ghosts < 1 || o.Ghosts > MaxGhosts:
		return fmt.Errorf("smear: ghosts must be 1 to %d, got %d", MaxGhosts, o.Ghosts)
	case !(o.GhostOpacity > 0) || o.GhostOpacity > 1:
		return fmt.Errorf("smear: ghost opacity must be above 0 and at most 1, got %v", o.GhostOpacity)
	case o.MaxTargets < 0:
		return fmt.Errorf("smear: max targets must be 0 (no limit) or more, got %d", o.MaxTargets)
	}
	return nil
}

// Apply bakes smear frames of clip o.Clip into b: stretch morph targets on the drawables that smear, or a ghost node with its own, and returns the model's clips for scene.ExportGLB with the smeared one playing them. Frame 0 never smears, since a velocity needs the frame before it.
func Apply(b *scenemodel.Built, o Options) (Report, []scenemodel.GLBAnimation, error) {
	var rep Report
	if b == nil {
		return rep, nil, errors.New("smear: scene is not built")
	}
	if err := o.Validate(); err != nil {
		return rep, nil, err
	}
	clips, _ := scenefbx.ModelClips(b, o.FPS)
	clip, err := pickClip(clips, o.Clip)
	if err != nil {
		return rep, nil, err
	}
	dur, _ := scenecore5.GLTFClipDuration(b, clip)
	if dur <= 0 {
		return rep, nil, fmt.Errorf("smear: clip %q has no duration", clip)
	}
	rep = Report{Clip: clip, Style: o.Style, FPS: o.FPS, Smeared: []Frame{}}

	parts, err := collectParts(b, o.Bones)
	if err != nil {
		return rep, nil, err
	}
	for _, p := range parts {
		for _, m := range p.mask {
			if m > 0 {
				rep.Vertices++
			}
		}
	}
	if rep.Vertices == 0 {
		return rep, nil, fmt.Errorf("smear: the -joints nodes %q weigh no vertex", o.Bones)
	}

	times := frameTimes(dur, o.FPS)
	rep.Frames = len(times)
	if err := sample(b, clip, times, parts); err != nil {
		return rep, nil, err
	}

	var plays []play
	var carriers []carrier
	switch o.Style {
	case StyleStretch:
		plays, carriers, err = stretch(parts, times, o, &rep)
	default:
		plays, carriers, err = ghosts(b, parts, times, o, &rep)
	}
	if err != nil {
		return rep, nil, err
	}
	if len(plays) == 0 {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("no vertex moves faster than %g m/s (the fastest moves %.3g m/s): nothing is smeared; lower -threshold", o.Threshold, rep.MaxSpeed))
		return rep, animations(clips), nil
	}
	return rep, playSmears(clips, clip, times, plays, carriers), nil
}

func animations(clips []scenefbx.ModelClip) []scenemodel.GLBAnimation {
	out := make([]scenemodel.GLBAnimation, len(clips))
	for i, mc := range clips {
		out[i] = mc.Animation
	}
	return out
}

// pickClip resolves name, a name or 0-based index, among the model's clips, or the only clip when name is empty.
func pickClip(clips []scenefbx.ModelClip, name string) (string, error) {
	var names []string
	for _, mc := range clips {
		if !slices.Contains(names, mc.Animation.Name) {
			names = append(names, mc.Animation.Name)
		}
	}
	switch {
	case len(names) == 0:
		return "", errors.New("smear: the model has no clips")
	case name != "":
		if i := animclipsel.Find(names, name); i >= 0 {
			return names[i], nil
		}
		return "", diag.Usagef("smear: the model has no clip %q (it has %q)", name, names)
	case len(names) > 1:
		return "", diag.Usagef("smear: the model has %d clips %q; pick one with -clip", len(names), names)
	}
	return names[0], nil
}

// frameTimes is every 1/fps second from 0 up to the clip's end, which is always the last frame.
func frameTimes(dur float64, fps int) []float64 {
	var out []float64
	for k := 0; float64(k)/float64(fps) < dur-max(1e-6, dur*1.2e-7); k++ {
		out = append(out, float64(k)/float64(fps))
	}
	return append(out, dur)
}

// collectParts gathers the visible mesh parts in drawable order with each vertex's smear mask from bones.
func collectParts(b *scenemodel.Built, bones []string) ([]*part, error) {
	var picked []*scene3d.Node
	if len(bones) > 0 {
		byName := map[string]*scene3d.Node{}
		for _, root := range sortedLayers(b) {
			walk(root, func(n *scene3d.Node) {
				if _, ok := byName[n.Name]; !ok {
					byName[n.Name] = n
				}
			})
		}
		for _, name := range bones {
			n := byName[name]
			if n == nil {
				return nil, fmt.Errorf("smear: no node named %q", name)
			}
			picked = append(picked, n)
		}
	}
	under := func(n *scene3d.Node) bool {
		if picked == nil {
			return true
		}
		for cur := n; cur != nil; cur = cur.Parent() {
			if slices.Contains(picked, cur) {
				return true
			}
		}
		return false
	}
	var parts []*part
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !visible(d.Node) {
			continue
		}
		var jointIn []bool
		if d.Skin != nil {
			jointIn = make([]bool, len(d.Skin.Joints))
			for j, jn := range d.Skin.Joints {
				jointIn[j] = jn != nil && under(jn)
			}
		}
		for pi := range d.Parts {
			pt := &d.Parts[pi]
			n := len(pt.Mesh.Positions)
			if n == 0 {
				continue
			}
			p := &part{d: d, pi: pi, mask: make([]float32, n), bind: vertexNormals(pt.Mesh)}
			if skinned(d, pi) {
				for v := range n {
					w := render3d.NormalizeSkinWeights(pt.Skin.Weights[v])
					ws := [4]float32{w.X, w.Y, w.Z, w.W}
					for k, j := range pt.Skin.Joints[v] {
						if int(j) < len(jointIn) && jointIn[j] {
							p.mask[v] += ws[k]
						}
					}
					p.mask[v] = min(p.mask[v], 1)
				}
			} else if under(d.Node) {
				for v := range n {
					p.mask[v] = 1
				}
			}
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("smear: no visible mesh")
	}
	return parts, nil
}

func sortedLayers(b *scenemodel.Built) []*scene3d.Node {
	keys := make([]string, 0, len(b.Layers))
	for k := range b.Layers {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]*scene3d.Node, 0, len(keys))
	for _, k := range keys {
		if b.Layers[k] != nil {
			out = append(out, b.Layers[k])
		}
	}
	return out
}

func walk(n *scene3d.Node, f func(*scene3d.Node)) {
	f(n)
	for _, c := range n.Children() {
		walk(c, f)
	}
}

func visible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

// skinned reports whether part pi of d deforms with d's skin, every vertex with its joints and weights.
func skinned(d *scenemodel.Drawable, pi int) bool {
	p := &d.Parts[pi]
	n := len(p.Mesh.Positions)
	return d.Skin != nil && p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n
}

// vertexNormals returns m's normals, or area-weighted face normals averaged at each vertex when it has none.
func vertexNormals(m render3d.Mesh) []math3d.Vec3 {
	if len(m.Normals) == len(m.Positions) {
		return m.Normals
	}
	out := make([]math3d.Vec3, len(m.Positions))
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		n := m.Positions[b].Sub(m.Positions[a]).Cross(m.Positions[c].Sub(m.Positions[a]))
		out[a], out[b], out[c] = out[a].Add(n), out[b].Add(n), out[c].Add(n)
	}
	for v := range out {
		if out[v].LenSq() > 0 {
			out[v] = out[v].Norm()
		}
	}
	return out
}

// vertexMatrices returns the matrix taking each vertex of p to world space at the current pose: its blended joint matrices when skinned, its node's world matrix when rigid.
func vertexMatrices(p *part, jms map[*scenemodel.Skin][]math3d.Mat4) func(v int) math3d.Mat4 {
	d := p.d
	if !skinned(d, p.pi) {
		wm := d.Node.WorldMatrix()
		return func(int) math3d.Mat4 { return wm }
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = d.Skin.JointMatrices(nil, nil)
		jms[d.Skin] = jm
	}
	ps := d.Parts[p.pi].Skin
	return func(v int) math3d.Mat4 {
		w := render3d.NormalizeSkinWeights(ps.Weights[v])
		ws := [4]float32{w.X, w.Y, w.Z, w.W}
		var out math3d.Mat4
		for k, j := range ps.Joints[v] {
			if ws[k] == 0 {
				continue
			}
			m := math3d.Mat4Identity()
			if int(j) < len(jm) {
				m = jm[j]
			}
			for e := range 16 {
				out[e] += m[e] * ws[k]
			}
		}
		return out
	}
}

// sample poses b at every time and records each part's world positions, normals and inverse matrices.
func sample(b *scenemodel.Built, clip string, times []float64, parts []*part) error {
	restore := scenecore5.SnapshotNodeLocals(b)
	defer restore()
	record := func(p *part, jms map[*scenemodel.Skin][]math3d.Mat4) ([]math3d.Vec3, []math3d.Vec3, []math3d.Mat3, error) {
		mesh := p.d.Parts[p.pi].Mesh
		mf := vertexMatrices(p, jms)
		pos := make([]math3d.Vec3, len(mesh.Positions))
		nrm := make([]math3d.Vec3, len(mesh.Positions))
		inv := make([]math3d.Mat3, len(mesh.Positions))
		for v, x := range mesh.Positions {
			m := mf(v)
			pos[v] = m.TransformPoint(x)
			mi, ok := m.Mat3().Inverse()
			if !ok {
				return nil, nil, nil, fmt.Errorf("smear: vertex %d of %s has a singular world matrix", v, p.d.Object)
			}
			inv[v] = mi
			if n := mi.Transpose().MulVec3(p.bind[v]); n.LenSq() > 0 {
				nrm[v] = n.Norm()
			}
		}
		return pos, nrm, inv, nil
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, p := range parts {
		var err error
		if p.rest, _, _, err = record(p, jms); err != nil {
			return err
		}
	}
	for _, t := range times {
		if _, err := scenecore5.PoseGLTFClip(b, clip, t); err != nil {
			return fmt.Errorf("smear: %w", err)
		}
		jms := map[*scenemodel.Skin][]math3d.Mat4{}
		for _, p := range parts {
			pos, nrm, inv, err := record(p, jms)
			if err != nil {
				return err
			}
			p.pos, p.nrm, p.inv = append(p.pos, pos), append(p.nrm, nrm), append(p.inv, inv)
		}
	}
	return nil
}

// velocity is vertex v's world velocity arriving at frame k, in metres per second; zero at frame 0.
func (p *part) velocity(times []float64, k, v int) math3d.Vec3 {
	if k == 0 {
		return math3d.Vec3{}
	}
	return p.pos[k][v].Sub(p.pos[k-1][v]).Scale(float32(1 / (times[k] - times[k-1])))
}

// past is where vertex v was s frames before frame k, along the straight steps between frames, held at frame 0.
func (p *part) past(k, v int, s float64) math3d.Vec3 {
	j := int(math.Floor(s))
	a := k - j
	if a <= 0 {
		return p.pos[0][v]
	}
	return p.pos[a][v].Lerp(p.pos[a-1][v], float32(s-float64(j)))
}

// strength is how fully vertex v smears at frame k, from 0 at or below the threshold to its mask at twice it, with its velocity and speed.
func (p *part) strength(times []float64, k, v int, threshold float64) (float32, math3d.Vec3, float64) {
	vel := p.velocity(times, k, v)
	sp := float64(vel.Len())
	if p.mask[v] == 0 || sp <= threshold {
		return 0, vel, sp
	}
	return float32(min(1, (sp-threshold)/threshold)) * p.mask[v], vel, sp
}

// frameMaxSpeed records the fastest masked vertex of frame k in rep and returns it.
func frameMaxSpeed(parts []*part, times []float64, k int, rep *Report) float64 {
	fastest := 0.0
	for _, p := range parts {
		for v := range p.mask {
			if p.mask[v] > 0 {
				fastest = max(fastest, float64(p.velocity(times, k, v).Len()))
			}
		}
	}
	rep.MaxSpeed = max(rep.MaxSpeed, fastest)
	return fastest
}

// stretch writes the smeared frames' morph targets onto the drawables they move, moving each fast vertex whose normal faces away from its motion back along its path, by up to Length frames where it faces straight back.
func stretch(parts []*part, times []float64, o Options, rep *Report) ([]play, []carrier, error) {
	cand, frames := stretchFrames(parts, times, o, rep)
	if len(frames) == 0 {
		return nil, nil, nil
	}
	targets, names, plays := settle(rep, "smear", cand, frames, o.MaxTargets)
	var carriers []carrier
	for t, td := range targets {
		for pi, dl := range td.pos {
			if dl == nil {
				continue
			}
			ci := slices.IndexFunc(carriers, func(c carrier) bool { return c.d == parts[pi].d })
			if ci < 0 {
				carriers = append(carriers, carrier{d: parts[pi].d, at: slices.Repeat([]int{-1}, len(targets))})
				ci = len(carriers) - 1
			}
			if c := &carriers[ci]; c.at[t] < 0 {
				c.at[t] = c.n
				c.n++
			}
		}
	}
	for _, c := range carriers {
		d := c.d
		news := make([][]scenemodel.MorphTarget, len(d.Parts))
		for pi := range d.Parts {
			n := len(d.Parts[pi].Mesh.Positions)
			for t, td := range targets {
				if c.at[t] < 0 {
					continue
				}
				mt := scenemodel.MorphTarget{Name: names[t], Positions: make([]math3d.Vec3, n)}
				for i, p := range parts {
					if p.d == d && p.pi == pi && td.pos[i] != nil {
						copy(mt.Positions, td.pos[i])
					}
				}
				news[pi] = append(news[pi], mt)
			}
		}
		if err := appendTargets(d, news); err != nil {
			return nil, nil, err
		}
		rep.Drawables = append(rep.Drawables, label(d))
	}
	return plays, carriers, nil
}

// stretchFrames returns the frames that stretch, each with its deltas in its parts' own space, and records the clip's fastest speed in rep.
func stretchFrames(parts []*part, times []float64, o Options, rep *Report) ([]Frame, []deltas) {
	var cand []Frame
	var frames []deltas
	for k := 1; k < len(times); k++ {
		fastest := frameMaxSpeed(parts, times, k, rep)
		count := 0
		// d holds frame k's morph deltas in each part's own space, nil where nothing moves.
		d := deltas{pos: make([][]math3d.Vec3, len(parts))}
		for pi, p := range parts {
			for v := range p.mask {
				f, vel, sp := p.strength(times, k, v, o.Threshold)
				if f == 0 {
					continue
				}
				trail := -p.nrm[k][v].Dot(vel.Scale(float32(1 / sp)))
				if trail <= 0 {
					continue
				}
				disp := p.past(k, v, float64(f*min(trail, 1))*o.Length).Sub(p.pos[k][v])
				local := p.inv[k][v].MulVec3(disp)
				if float64(local.Len()) < Epsilon {
					continue
				}
				if d.pos[pi] == nil {
					d.pos[pi] = make([]math3d.Vec3, len(p.mask))
				}
				d.pos[pi][v] = local
				count++
			}
		}
		if count > 0 {
			frames = append(frames, d)
			cand = append(cand, Frame{Frame: k, Time: round6(times[k]), Vertices: count, MaxSpeed: round6(fastest)})
		}
	}
	rep.MaxSpeed = round6(rep.MaxSpeed)
	return cand, frames
}

// carrier is a drawable that carries smear targets: at[t] is target t's index among the smear targets it carries, -1 where it lacks it, and n how many it carries.
type carrier struct {
	d  *scenemodel.Drawable
	at []int
	n  int
}

// settle compacts the deltas of the frames cand describes into shared targets, fills rep's Smeared, Dropped, Morphs and budget warning, and returns the targets, their names and each kept frame's play.
func settle(rep *Report, tag string, cand []Frame, frames []deltas, budget int) ([]deltas, []string, []play) {
	targets, uses := compact(frames, budget)
	names := make([]string, len(targets))
	var plays []play
	for i, f := range cand {
		u := uses[i]
		if u.t < 0 {
			rep.Dropped = append(rep.Dropped, f)
			continue
		}
		if names[u.t] == "" {
			names[u.t] = morphName(rep.Clip, tag, f.Frame)
		}
		f.Morph, f.Weight = names[u.t], round6(float64(u.w))
		rep.Smeared = append(rep.Smeared, f)
		plays = append(plays, play{k: f.Frame, t: u.t, w: u.w})
	}
	rep.Morphs = len(targets)
	if len(rep.Dropped) > 0 {
		ks := make([]int, len(rep.Dropped))
		for i, f := range rep.Dropped {
			ks[i] = f.Frame
		}
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("-max-targets %d dropped the smear of %d frames %v, whose targets were the weakest", budget, len(ks), ks))
	}
	return targets, names, plays
}

// ghosts adds a node drawing Ghosts translucent copies of every triangle that is fast on some frame, collapsed to a point at rest, with one morph target per smeared frame placing copy i where the triangle was i*Length/Ghosts frames before, scaled by how fast its corners move.
func ghosts(b *scenemodel.Built, parts []*part, times []float64, o Options, rep *Report) ([]play, []carrier, error) {
	name := rep.Clip + "_smear_ghosts"
	for _, root := range sortedLayers(b) {
		dup := false
		walk(root, func(n *scene3d.Node) { dup = dup || n.Name == name })
		if dup {
			return nil, nil, fmt.Errorf("smear: the model already has a %q node; smear the clip from the unsmeared model", name)
		}
	}
	// on[k][part] marks the triangles all of whose corners smear on frame k; f holds the corners' strengths.
	on := make([][][]bool, len(times))
	str := make([][][]float32, len(times))
	ever := make([][]bool, len(parts))
	for pi, p := range parts {
		ever[pi] = make([]bool, len(p.d.Parts[p.pi].Mesh.Indices)/3)
	}
	var smeared []int
	var cand []Frame
	for k := 1; k < len(times); k++ {
		fastest := frameMaxSpeed(parts, times, k, rep)
		on[k] = make([][]bool, len(parts))
		str[k] = make([][]float32, len(parts))
		tris := 0
		for pi, p := range parts {
			f := make([]float32, len(p.mask))
			for v := range f {
				f[v], _, _ = p.strength(times, k, v, o.Threshold)
			}
			idx := p.d.Parts[p.pi].Mesh.Indices
			on[k][pi] = make([]bool, len(idx)/3)
			for t := range on[k][pi] {
				if f[idx[3*t]] > 0 && f[idx[3*t+1]] > 0 && f[idx[3*t+2]] > 0 {
					on[k][pi][t], ever[pi][t] = true, true
					tris++
				}
			}
			str[k][pi] = f
		}
		if tris > 0 {
			smeared = append(smeared, k)
			cand = append(cand, Frame{Frame: k, Time: round6(times[k]), Vertices: 3 * tris, MaxSpeed: round6(fastest)})
		}
	}
	rep.MaxSpeed = round6(rep.MaxSpeed)
	if len(smeared) == 0 {
		return nil, nil, nil
	}

	root := b.Layers["main"]
	if root == nil {
		if roots := sortedLayers(b); len(roots) > 0 {
			root = roots[0]
		}
	}
	if root == nil {
		return nil, nil, errors.New("smear: the scene has no layer to add the ghosts to")
	}
	node := scene3d.NewNode(name)
	if err := root.AddChild(node); err != nil {
		return nil, nil, err
	}
	toLocal := math3d.Mat4Identity()
	if m, ok := root.WorldMatrix().Inverse(); ok {
		toLocal = m
	}
	toLocalN, _ := toLocal.Mat3().Inverse()
	toLocalN = toLocalN.Transpose()
	var matID, meshID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, pt := range d.Parts {
			matID, meshID = max(matID, pt.MaterialID), max(meshID, pt.MeshID)
			for _, l := range pt.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	gd := &scenemodel.Drawable{Node: node, Object: name}
	// frames[i] holds smeared frame i's deltas on each copy, a slot per part of gd.
	frames := make([]deltas, len(smeared))
	bounds := math3d.AABBEmpty()
	up := math3d.Vec3{Y: 1}
	mats := map[[2]uint32]uint32{}
	for pi, p := range parts {
		var tris []int
		for t, e := range ever[pi] {
			if e {
				tris = append(tris, t)
			}
		}
		if len(tris) == 0 {
			continue
		}
		src := &p.d.Parts[p.pi]
		idx := src.Mesh.Indices
		rest := make([]math3d.Vec3, 3*len(tris))
		mesh := render3d.Mesh{Positions: rest, Normals: make([]math3d.Vec3, len(rest)), Indices: make([]uint32, len(rest))}
		if len(src.Mesh.UVs) == len(p.mask) {
			mesh.UVs = make([]math3d.Vec2, len(rest))
		}
		var colors []math3d.Vec4
		if len(src.VertexColors) == len(p.mask) {
			colors = make([]math3d.Vec4, len(rest))
		}
		for i, t := range tris {
			a, bb, c := idx[3*t], idx[3*t+1], idx[3*t+2]
			centre := toLocal.TransformPoint(p.rest[a].Add(p.rest[bb]).Add(p.rest[c]).Scale(1.0 / 3))
			bounds = bounds.ExpandPoint(centre)
			for j, v := range [3]uint32{a, bb, c} {
				rest[3*i+j] = centre
				mesh.Normals[3*i+j] = up
				mesh.Indices[3*i+j] = uint32(3*i + j)
				if mesh.UVs != nil {
					mesh.UVs[3*i+j] = src.Mesh.UVs[v]
				}
				if colors != nil {
					colors[3*i+j] = src.VertexColors[v]
				}
			}
		}
		for g := 1; g <= o.Ghosts; g++ {
			key := [2]uint32{src.MaterialID, uint32(g)}
			if _, ok := mats[key]; !ok {
				matID++
				mats[key] = matID
			}
			meshID++
			gm := mesh
			gm.LinearColors = colors
			ghost := scenemodel.Part{Mesh: gm, VertexColors: colors, MeshID: meshID, Material: ghostMaterial(src.Material, src.MaterialID, g, o), MaterialID: mats[key]}
			back := o.Length * float64(g) / float64(o.Ghosts)
			for fi, k := range smeared {
				mt := scenemodel.MorphTarget{Positions: make([]math3d.Vec3, len(rest)), Normals: make([]math3d.Vec3, len(rest))}
				for i, t := range tris {
					if !on[k][pi][t] {
						continue
					}
					for j, v := range [3]uint32{idx[3*t], idx[3*t+1], idx[3*t+2]} {
						at := toLocal.TransformPoint(p.past(k, int(v), back*float64(str[k][pi][v])))
						bounds = bounds.ExpandPoint(at)
						mt.Positions[3*i+j] = at.Sub(rest[3*i+j])
						if n := toLocalN.MulVec3(p.nrm[k][v]); n.LenSq() > 0 {
							mt.Normals[3*i+j] = n.Norm().Sub(up)
						}
					}
				}
				frames[fi].pos, frames[fi].nrm = append(frames[fi].pos, mt.Positions), append(frames[fi].nrm, mt.Normals)
			}
			gd.Parts = append(gd.Parts, ghost)
		}
		rep.Triangles += len(tris)
	}
	kept, names, plays := settle(rep, "ghost", cand, frames, o.MaxTargets)
	targets := make([][]scenemodel.MorphTarget, len(gd.Parts))
	for pi := range targets {
		for t, td := range kept {
			targets[pi] = append(targets[pi], scenemodel.MorphTarget{Name: names[t], Positions: td.pos[pi], Normals: td.nrm[pi]})
		}
	}
	// Two still, collapsed triangles at the corners of everywhere the copies go make every copy's rest bounds hold them, so neither an engine nor kiln's occlusion culling drops a copy by its collapsed rest shape.
	anchor := []math3d.Vec3{bounds.Min, bounds.Min, bounds.Min, bounds.Max, bounds.Max, bounds.Max}
	for pi := range gd.Parts {
		m := &gd.Parts[pi].Mesh
		n := uint32(len(m.Positions))
		m.Positions = slices.Concat(m.Positions, anchor)
		m.Normals = slices.Concat(m.Normals, []math3d.Vec3{up, up, up, up, up, up})
		m.Indices = slices.Concat(m.Indices, []uint32{n, n + 1, n + 2, n + 3, n + 4, n + 5})
		if m.UVs != nil {
			m.UVs = slices.Concat(m.UVs, make([]math3d.Vec2, len(anchor)))
		}
		if m.LinearColors != nil {
			m.LinearColors = slices.Concat(m.LinearColors, make([]math3d.Vec4, len(anchor)))
			gd.Parts[pi].VertexColors = m.LinearColors
		}
		for ti := range targets[pi] {
			t := &targets[pi][ti]
			t.Positions = slices.Concat(t.Positions, make([]math3d.Vec3, len(anchor)))
			t.Normals = slices.Concat(t.Normals, make([]math3d.Vec3, len(anchor)))
		}
	}
	for pi, ts := range targets {
		if err := gd.SetMorphTargets(pi, ts); err != nil {
			return nil, nil, fmt.Errorf("smear: ghost part %d: %w", pi, err)
		}
	}
	node.LocalBounds = bounds
	b.Drawables = append(b.Drawables, gd)
	if b.Objects != nil {
		b.Objects[name] = node
	}
	b.Meshes = max(b.Meshes, int(meshID))
	b.Materials += len(mats)
	rep.GhostNode = name
	at := make([]int, len(kept))
	for t := range at {
		at[t] = t
	}
	return plays, []carrier{{d: gd, at: at, n: len(kept)}}, nil
}

// ghostMaterial is m blended at copy g's opacity, without the maps and outline that need tangents or would outline every copy.
func ghostMaterial(m scenemodel.Material, id uint32, g int, o Options) scenemodel.Material {
	base := m.Name
	if base == "" {
		base = fmt.Sprintf("material_%d", id)
	}
	m.Name = fmt.Sprintf("%s_ghost%d", base, g)
	m.BaseColor.W *= float32(o.GhostOpacity * float64(o.Ghosts-g+1) / float64(o.Ghosts))
	m.AlphaMode = render3d.AlphaBlend
	m.AlphaHash = false
	m.NormalTexture, m.NormalScale = nil, 0
	m.HeightTexture, m.Height = nil, render3d.HeightFeature{}
	m.OutlineColor, m.OutlineWidth = math3d.Vec4{}, 0
	return m
}

// appendTargets adds news[pi] after the targets every part of d already has, keeping its weights.
func appendTargets(d *scenemodel.Drawable, news [][]scenemodel.MorphTarget) error {
	existing := d.MorphTargetNames()
	for _, t := range news[0] {
		if slices.Contains(existing, t.Name) {
			return fmt.Errorf("smear: %s already has a morph target named %q; smear the clip from the unsmeared model", label(d), t.Name)
		}
	}
	weights := append(d.MorphWeights(), make([]float32, len(news[0]))...)
	all := make([][]scenemodel.MorphTarget, len(d.Parts))
	for pi := range d.Parts {
		ts := d.MorphTargets(pi)
		if len(ts) != len(existing) {
			ts = make([]scenemodel.MorphTarget, len(existing))
			for i := range ts {
				ts[i] = scenemodel.MorphTarget{Name: existing[i], Positions: make([]math3d.Vec3, len(d.Parts[pi].Mesh.Positions))}
			}
		}
		all[pi] = append(ts, news[pi]...)
	}
	// Clearing first lets each part take the new names without disagreeing with a part not yet rewritten.
	for pi := range d.Parts {
		if err := d.SetMorphTargets(pi, nil); err != nil {
			return err
		}
	}
	for pi := range d.Parts {
		if err := d.SetMorphTargets(pi, all[pi]); err != nil {
			return fmt.Errorf("smear: %w", err)
		}
	}
	return d.SetMorphWeights(weights)
}

// playSmears returns the clips with clip resampled on its keys and the frame times, its weights on each carrier turning the target a frame plays on at that frame, at the frame's weight, and the other clips' weights of the carriers padded with zeros.
func playSmears(clips []scenefbx.ModelClip, clip string, times []float64, plays []play, carriers []carrier) []scenemodel.GLBAnimation {
	at := make([]*play, len(times))
	for i := range plays {
		at[plays[i].k] = &plays[i]
	}
	out := make([]scenemodel.GLBAnimation, 0, len(clips))
	for _, mc := range clips {
		a := mc.Animation
		if a.Name != clip {
			for ci := range a.Channels {
				ch := &a.Channels[ci]
				for _, c := range carriers {
					if ch.Path == scenemodel.GLBPathWeights && ch.Node == c.d.Node {
						for k := range ch.Weights {
							ch.Weights[k] = append(ch.Weights[k], make([]float32, c.n)...)
						}
					}
				}
			}
			out = append(out, a)
			continue
		}
		keys := slices.Clone(a.Times)
		for _, t := range times {
			keys = append(keys, float32(t))
		}
		slices.Sort(keys)
		keys = slices.CompactFunc(keys, func(x, y float32) bool { return math.Abs(float64(x-y)) < 1e-6 })
		a = resample(a, keys)
		for _, c := range carriers {
			d := c.d
			ci := slices.IndexFunc(a.Channels, func(ch scenemodel.GLBChannel) bool {
				return ch.Path == scenemodel.GLBPathWeights && ch.Node == d.Node
			})
			if ci < 0 {
				base := d.MorphWeights()
				base = base[:len(base)-c.n]
				ch := scenemodel.GLBChannel{Node: d.Node, NodeName: d.Node.Name, Path: scenemodel.GLBPathWeights, Weights: make([][]float32, len(keys))}
				for k := range keys {
					ch.Weights[k] = slices.Clone(base)
				}
				a.Channels = append(a.Channels, ch)
				ci = len(a.Channels) - 1
			}
			ch := &a.Channels[ci]
			for k, t := range keys {
				w := make([]float32, c.n)
				j, f := locate(times, float64(t))
				for i, share := range [2]float64{1 - f, f} {
					if j+i >= len(times) || at[j+i] == nil {
						continue
					}
					if l := c.at[at[j+i].t]; l >= 0 {
						w[l] += at[j+i].w * float32(share)
					}
				}
				ch.Weights[k] = append(ch.Weights[k], w...)
			}
		}
		out = append(out, a)
	}
	return out
}

// locate returns the index j of the frame at or before t and how far t is towards frame j+1.
func locate(times []float64, t float64) (int, float64) {
	j := sort.Search(len(times), func(i int) bool { return times[i] > t+1e-6 }) - 1
	j = max(0, min(j, len(times)-1))
	// A key within float32 rounding of a frame is that frame.
	if j+1 >= len(times) || t-times[j] <= 1e-6 {
		return j, 0
	}
	return j, min(1, max(0, (t-times[j])/(times[j+1]-times[j])))
}

// resample returns a with every channel sampled at keys as glTF's LINEAR interpolation plays it: lerp, and slerp for rotations, holding the ends.
func resample(a scenemodel.GLBAnimation, keys []float32) scenemodel.GLBAnimation {
	old := make([]float64, len(a.Times))
	for i, t := range a.Times {
		old[i] = float64(t)
	}
	at := func(t float32) (int, int, float32) {
		j, f := locate(old, float64(t))
		return j, min(j+1, len(old)-1), float32(f)
	}
	out := a
	out.Times = keys
	out.Channels = make([]scenemodel.GLBChannel, len(a.Channels))
	for ci, ch := range a.Channels {
		nc := scenemodel.GLBChannel{Node: ch.Node, NodeName: ch.NodeName, Path: ch.Path}
		for _, t := range keys {
			i, j, f := at(t)
			switch ch.Path {
			case scenemodel.GLBPathTranslation:
				nc.Translations = append(nc.Translations, ch.Translations[i].Lerp(ch.Translations[j], f))
			case scenemodel.GLBPathRotation:
				nc.Rotations = append(nc.Rotations, ch.Rotations[i].Slerp(ch.Rotations[j], f))
			case scenemodel.GLBPathScale:
				nc.Scales = append(nc.Scales, ch.Scales[i].Lerp(ch.Scales[j], f))
			case scenemodel.GLBPathWeights:
				w := slices.Clone(ch.Weights[i])
				for e := range w {
					w[e] += (ch.Weights[j][e] - w[e]) * f
				}
				nc.Weights = append(nc.Weights, w)
			}
		}
		out.Channels[ci] = nc
	}
	out.Pointers = make([]scenemodel.GLBPointerChannel, len(a.Pointers))
	for pi, pc := range a.Pointers {
		comps := len(pc.Values) / max(1, len(a.Times))
		np := scenemodel.GLBPointerChannel{Pointer: pc.Pointer}
		for _, t := range keys {
			i, j, f := at(t)
			for e := range comps {
				x, y := pc.Values[i*comps+e], pc.Values[j*comps+e]
				np.Values = append(np.Values, x+(y-x)*f)
			}
		}
		out.Pointers[pi] = np
	}
	return out
}

func morphName(clip, tag string, k int) string { return fmt.Sprintf("%s_%s_%03d", clip, tag, k) }

func label(d *scenemodel.Drawable) string {
	if d.Node != nil && d.Node.Name != "" {
		return d.Node.Name
	}
	return d.Object
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }
