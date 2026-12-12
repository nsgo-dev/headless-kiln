package anim

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Clip edits EditClip makes.
const (
	EditMirror  = "mirror"
	EditReverse = "reverse"
	EditRetime  = "retime"
	EditLoop    = "loop"
)

// EditOptions configures EditClip.
type EditOptions struct {
	// Op is EditMirror, EditReverse, EditRetime or EditLoop.
	Op string
	// Clip names the document's animation to edit.
	Clip string
	// Map maps the humanoid roles to the rig's bone names, pairing the left and right bones a mirror swaps; nil uses VRM 1.0 roles with name inference for missing joints. Bones with no role pair by their names' side markers (Left/Right, _l/_r, .L/.R).
	Map *anim3d.BoneMap
	// FPS is the key rate of the result.
	FPS int
	// Speed scales a retime's playback rate, and Start and End trim it to that span of the source in seconds (End 0: the clip's end).
	Speed, Start, End float64
	// Blend is how many seconds at a loop's end ease into its first pose (0: a quarter of the clip).
	Blend float64
}

// MirrorPair is a left bone and the right bone a mirror swaps it with.
type MirrorPair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// EditReport is what EditClip did.
type EditReport struct {
	Op             string  `json:"op"`
	Source         string  `json:"source"`
	SourceDuration float64 `json:"sourceDuration"`
	Duration       float64 `json:"duration"`
	Frames         int     `json:"frames"`
	// Pairs are the bones a mirror swapped.
	Pairs []MirrorPair `json:"pairs,omitempty"`
	// SeamTurn and SeamMove are the largest joint turn in degrees and move in metres between a loop source's last pose and its first, which the loop eases away; Travel is the hips' horizontal travel over the clip, which a loop keeps as root motion.
	SeamTurn float64 `json:"seamTurn,omitempty"`
	SeamMove float64 `json:"seamMove,omitempty"`
	Travel   float64 `json:"travel,omitempty"`
	// Events are the source clip's events the edit carries over, at their new times: a mirror swaps the side they name, a reverse plays them backwards, a retime keeps those in the trimmed span and a loop those within the clip.
	Events []GaitEvent `json:"events,omitempty"`
}

// EditClip returns the named clip of doc mirrored left to right, reversed, retimed or made to loop, sampled at FPS as a LINEAR animation whose channels name the document's nodes. A mirror reflects every bone's model-space turn from its rest pose through the YZ plane onto its counterpart, so it takes a rig standing symmetric about X = 0; a loop eases each joint over the last Blend seconds by the difference between the clip's last and first poses, keeping the hips' travel when they move more than a quarter of their height, so the end pose equals the start pose but for that root motion.
func EditClip(doc *gltf.Document, o EditOptions) (scene.GLBNodeAnimation, EditReport, error) {
	rep := EditReport{Op: o.Op, Source: o.Clip}
	var none scene.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip: fps must be positive")
	}
	ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == o.Clip })
	if ai < 0 {
		var have []string
		for _, a := range doc.Animations {
			if a.Name != "" && !slices.Contains(have, a.Name) {
				have = append(have, a.Name)
			}
		}
		return none, rep, fmt.Errorf("clip %s: the model has no clip %q (it has %v)", o.Op, o.Clip, have)
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip %s: %w", o.Op, err)
	}
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip %s: %w", o.Op, err)
	}
	player.SetLoop(false)
	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("clip %s: %w", o.Op, err)
	}
	src := player.Duration().Seconds()
	rep.SourceDuration = r6(src)
	rp := newRigPose(rig)
	sample := func(t float64) []math3d.Transform {
		player.Seek(time.Duration(math.Round(t * float64(time.Second))))
		return slices.Clone(player.LocalTransforms())
	}

	// at maps a time of the result to the source's; event maps a source event's time to the result's, false for an event the edit drops.
	dur, at := src, func(t float64) float64 { return t }
	event := func(t float64) (float64, bool) { return t, t >= -1e-6 && t <= src+1e-6 }
	switch o.Op {
	case EditMirror, EditLoop:
	case EditReverse:
		at = func(t float64) float64 { return src - t }
		event = func(t float64) (float64, bool) { return src - t, t >= -1e-6 && t <= src+1e-6 }
	case EditRetime:
		speed, start, end := o.Speed, o.Start, o.End
		if speed == 0 {
			speed = 1
		}
		if end == 0 {
			end = src
		}
		if speed <= 0 || start < 0 || end > src+1e-6 || end <= start {
			return none, rep, fmt.Errorf("clip retime: want speed > 0 and 0 <= start < end <= %.6g, the clip's length; got speed %g, start %g, end %g", src, speed, start, end)
		}
		dur = (end - start) / speed
		at = func(t float64) float64 { return start + t*speed }
		event = func(t float64) (float64, bool) { return (t - start) / speed, t >= start-1e-6 && t <= end+1e-6 }
	default:
		return none, rep, fmt.Errorf("clip: unknown edit %q (want mirror, reverse, retime or loop)", o.Op)
	}
	if dur <= 0 {
		return none, rep, fmt.Errorf("clip %s: %q has no length", o.Op, o.Clip)
	}
	c := sampledClip{times: frameTimes(dur, o.FPS)}
	for _, t := range c.times {
		c.frames = append(c.frames, sample(min(src, max(0, at(t)))))
	}
	rep.Duration, rep.Frames = r6(dur), len(c.times)

	switch o.Op {
	case EditMirror:
		m, err := boneMap(doc, rig, o.Map, "rig")
		if err != nil {
			return none, rep, err
		}
		partner, pairs := mirrorPartners(rig, m)
		rep.Pairs = pairs
		for k, f := range c.frames {
			c.frames[k] = rp.mirror(f, partner)
		}
	case EditLoop:
		blend := o.Blend
		if blend <= 0 {
			blend = dur / 4
		}
		if blend > dur {
			return none, rep, fmt.Errorf("clip loop: -blend %g is longer than the clip's %.6g s", blend, dur)
		}
		hips := -1
		m := o.Map
		if m == nil {
			m = inferredBoneMap(doc, rig)
		}
		if b, ok := m.Bones["Hips"]; ok {
			hips, _ = rig.BoneIndex(b)
		}
		rep.SeamTurn, rep.SeamMove, rep.Travel = rp.loop(c, blend, hips)
	}
	an := rp.animation("", c)
	for _, ev := range srcClip.Events {
		t, ok := event(float64(ev.Time))
		if !ok {
			continue
		}
		e := scene.GLBClipEvent{Time: float32(r6(min(dur, max(0, t)))), Name: ev.Name, Payload: ev.Payload, Data: ev.Data}
		if o.Op == EditMirror {
			e.Name, e.Payload = mirrorSide(e.Name), mirrorSide(e.Payload)
			if e.Data != nil {
				e.Data = mirrorSideValue(e.Data).(map[string]any)
			}
		}
		an.Events = append(an.Events, e)
	}
	// A reverse plays the events in the opposite order; the stable sort keeps the order of events at one time.
	slices.SortStableFunc(an.Events, func(a, b scene.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	return an, rep, nil
}

// mirrorSide returns s with every word naming a side swapped for the other, keeping its case: left and right, and a lone l or r, where a word is a run of letters split at a lower-to-upper case change, so hit_left, footL and LeftHand are mirrored but cleft is not.
func mirrorSide(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); {
		if !unicode.IsLetter(rs[i]) {
			b.WriteRune(rs[i])
			i++
			continue
		}
		j := i + 1
		for j < len(rs) && unicode.IsLetter(rs[j]) && !(unicode.IsUpper(rs[j]) && unicode.IsLower(rs[j-1])) {
			j++
		}
		w := string(rs[i:j])
		if o, ok := map[string]string{"left": "right", "right": "left", "l": "r", "r": "l"}[strings.ToLower(w)]; ok {
			switch {
			case w == strings.ToUpper(w):
				o = strings.ToUpper(o)
			case unicode.IsUpper(rs[i]):
				o = strings.ToUpper(o[:1]) + o[1:]
			}
			w = o
		}
		b.WriteString(w)
		i = j
	}
	return b.String()
}

// mirrorSideValue returns a copy of an event's JSON data with mirrorSide applied to every string value in it.
func mirrorSideValue(v any) any {
	switch v := v.(type) {
	case string:
		return mirrorSide(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = mirrorSideValue(x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = mirrorSideValue(x)
		}
		return out
	}
	return v
}

// mirrorPartners returns each joint's counterpart across the body, itself for a joint on the centre line: the bone the map gives the opposite role for a mapped bone, else the bone whose name swaps its side marker. It also lists the left and right pairs, in rig order of the left bone.
func mirrorPartners(rig *anim3d.Rig, m *anim3d.BoneMap) ([]int, []MirrorPair) {
	n := rig.JointCount()
	partner := make([]int, n)
	for j := range partner {
		partner[j] = j
	}
	paired := make([]bool, n)
	var pairs []MirrorPair
	pair := func(l, r int) {
		if paired[l] || paired[r] || l == r {
			return
		}
		partner[l], partner[r] = r, l
		paired[l], paired[r] = true, true
		pairs = append(pairs, MirrorPair{Left: rig.BoneName(l), Right: rig.BoneName(r)})
	}
	for _, role := range anim3d.HumanoidBones {
		rest, ok := strings.CutPrefix(role, "Left")
		if !ok {
			continue
		}
		lb, lok := m.Bones[role]
		rb, rok := m.Bones["Right"+rest]
		if !lok || !rok {
			continue
		}
		l, _ := rig.BoneIndex(lb)
		r, _ := rig.BoneIndex(rb)
		pair(l, r)
	}
	for _, name := range rigBones(rig) {
		j, _ := rig.BoneIndex(name)
		other, left := mirrorName(name)
		if other == "" || !left {
			continue
		}
		if k, ok := rig.BoneIndex(other); ok {
			pair(j, k)
		}
	}
	slices.SortStableFunc(pairs, func(a, b MirrorPair) int {
		ia, _ := rig.BoneIndex(a.Left)
		ib, _ := rig.BoneIndex(b.Left)
		return ia - ib
	})
	return partner, pairs
}

// mirrorName returns the bone name with its side marker swapped and whether name is the left one, or "" when name has no side marker: Left/Right, left/right or LEFT/RIGHT anywhere in it, or a one-letter l, r, L or R joined by _, ., - or a space at its start or end.
func mirrorName(name string) (string, bool) {
	for _, w := range [][2]string{{"Left", "Right"}, {"left", "right"}, {"LEFT", "RIGHT"}} {
		if strings.Contains(name, w[0]) {
			return strings.Replace(name, w[0], w[1], 1), true
		}
		if strings.Contains(name, w[1]) {
			return strings.Replace(name, w[1], w[0], 1), false
		}
	}
	for _, sep := range []string{"_", ".", "-", " "} {
		for _, s := range [][2]string{{"l", "r"}, {"L", "R"}} {
			switch {
			case strings.HasSuffix(name, sep+s[0]):
				return strings.TrimSuffix(name, s[0]) + s[1], true
			case strings.HasSuffix(name, sep+s[1]):
				return strings.TrimSuffix(name, s[1]) + s[0], false
			case strings.HasPrefix(name, s[0]+sep):
				return s[1] + strings.TrimPrefix(name, s[0]), true
			case strings.HasPrefix(name, s[1]+sep):
				return s[0] + strings.TrimPrefix(name, s[1]), false
			}
		}
	}
	return "", false
}

// mirror returns the pose local reflected through the YZ plane: each joint turns from its rest orientation as its partner's turn reflected, and a joint whose translation moves takes its partner's move reflected.
func (p *rigPose) mirror(local []math3d.Transform, partner []int) []math3d.Transform {
	g := p.globals(local)
	out := slices.Clone(local)
	og := make([]math3d.Transform, len(local))
	reflect := func(q math3d.Quat) math3d.Quat { return math3d.Quat{X: q.X, Y: -q.Y, Z: -q.Z, W: q.W} }
	for _, j := range p.order {
		k := partner[j]
		gp := p.parentG(og, j)
		d := reflect(g[k].Rot.Mul(p.restG[k].Rot.Inverse()))
		out[j].Rot = gp.Rot.Inverse().Mul(d.Mul(p.restG[j].Rot)).Norm()
		out[j].Scale = local[k].Scale
		if !local[j].Pos.ApproxEqual(p.restLocal[j].Pos, 1e-6) || !local[k].Pos.ApproxEqual(p.restLocal[k].Pos, 1e-6) {
			mv := g[k].Pos.Sub(p.restG[k].Pos)
			mv.X = -mv.X
			out[j].Pos = gp.Inverse().TransformPoint(p.restG[j].Pos.Add(mv))
		} else {
			out[j].Pos = p.restLocal[j].Pos
		}
		og[j] = gp.Mul(out[j])
	}
	return out
}

// loop eases the frames of c over the last blend seconds by each joint's difference between its last and first local transforms, so the clip ends where it starts; hips, when not -1 and travelling horizontally more than a quarter of their rest height, keep that travel. It returns the seam it closed, as the largest turn in degrees and move in metres, and the hips' horizontal travel.
func (p *rigPose) loop(c sampledClip, blend float64, hips int) (turn, move, travel float64) {
	first, last := c.frames[0], c.frames[len(c.frames)-1]
	n := len(first)
	rot := make([]math3d.Quat, n)
	pos := make([]math3d.Vec3, n)
	scl := make([]math3d.Vec3, n)
	for j := range n {
		q := first[j].Rot.Mul(last[j].Rot.Inverse()).Norm()
		if q.W < 0 {
			q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
		}
		rot[j] = q
		pos[j] = first[j].Pos.Sub(last[j].Pos)
		scl[j] = first[j].Scale.Sub(last[j].Scale)
		if j == hips {
			travel = math.Hypot(float64(pos[j].X), float64(pos[j].Z))
			if travel > 0.25*float64(p.restG[j].Pos.Y) {
				pos[j].X, pos[j].Z = 0, 0
			} else {
				travel = 0
			}
		}
		turn = max(turn, 2*math.Acos(math.Min(1, float64(q.W)))*180/math.Pi)
		move = max(move, float64(pos[j].Len()))
	}
	end := c.times[len(c.times)-1]
	for k, t := range c.times {
		s := (t - (end - blend)) / blend
		if s <= 0 {
			continue
		}
		w := float32(s * s * (3 - 2*s))
		f := c.frames[k]
		for j := range f {
			f[j].Rot = math3d.QuatIdentity().Slerp(rot[j], w).Mul(f[j].Rot).Norm()
			f[j].Pos = f[j].Pos.Add(pos[j].Scale(w))
			f[j].Scale = f[j].Scale.Add(scl[j].Scale(w))
		}
	}
	return r6(turn), r6(move), r6(travel)
}
