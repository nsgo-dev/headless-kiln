package sceneimport

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendconstraint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// modifierFields names, for each kind of modifier whose animated properties kiln bakes, the field of its struct each property sets, by the property's Python name. A property not listed keeps the value the file saved, and the action that animates it is reported.
var modifierFields = map[string]map[string]string{
	"wave":      {"height": "height", "width": "width", "narrowness": "narrow", "speed": "speed", "time_offset": "timeoffs", "start_position_x": "startx", "start_position_y": "starty", "falloff_radius": "falloff", "lifetime": "lifetime", "damping_time": "damp"},
	"hook":      {"strength": "force", "falloff_radius": "falloff"},
	"displace":  {"strength": "strength", "mid_level": "midlevel"},
	"meshcache": {"eval_frame": "eval_frame", "eval_time": "eval_time", "eval_factor": "eval_factor", "factor": "factor"},
	"ocean":     {"time": "time"},
	"build":     {"frame_start": "start", "frame_duration": "length"},
}

// modifierPath splits path, the path of a property of one of an object's modifiers such as modifiers["Wave"].height, into the modifier's name and the property's.
func modifierPath(path string) (name, prop string, ok bool) {
	rest, ok := strings.CutPrefix(path, `modifiers["`)
	if !ok {
		return "", "", false
	}
	name, prop, ok = strings.Cut(rest, `"].`)
	return name, prop, ok && prop != "" && !strings.ContainsAny(prop, ".[")
}

// isModifierPath reports whether path is a property of one of an object's modifiers (modifierPath).
func isModifierPath(path string) bool {
	_, _, ok := modifierPath(path)
	return ok
}

// animatedModifiers returns, by modifier name, the paths of the properties of o's modifiers that the actions o plays animate or its drivers set and modifierFields bakes.
func animatedModifiers(o *blend.Object) map[string][]string {
	var out map[string][]string
	note := func(c *blend.FCurve) {
		name, prop, ok := modifierPath(c.Path)
		if !ok {
			return
		}
		for _, md := range o.Modifiers {
			if md.Name == name && modifierFields[md.Kind][prop] != "" && !slices.Contains(out[name], c.Path) {
				if out == nil {
					out = map[string][]string{}
				}
				out[name] = append(out[name], c.Path)
			}
		}
	}
	for _, st := range o.Anim.Actions() {
		if s := st.Action.SlotFor(st.SlotHandle, "OB"); s != nil {
			for _, c := range s.Curves {
				note(c)
			}
		}
	}
	if o.Anim != nil {
		for _, c := range o.Anim.Drivers {
			note(c)
		}
	}
	return out
}

// animateModifiers sets the properties of o's modifiers that its actions animate or its drivers set, as st evaluates them at its frame, and modifierFields bakes to their values there, a driver's over an action's, and returns what puts the saved values back.
func animateModifiers(o *blend.Object, st *blend.State) func() {
	if animatedModifiers(o) == nil {
		return func() {}
	}
	saved := make([]blend.Value, len(o.Modifiers))
	for i, md := range o.Modifiers {
		saved[i] = md.Value
	}
	vals := o.Blended(st.Frame)
	if os := st.Objects[o]; os != nil {
		maps.Copy(vals, os.Modifiers)
	}
	for ch, v := range vals {
		name, prop, ok := modifierPath(ch.Path)
		if !ok {
			continue
		}
		for i := range o.Modifiers {
			md := &o.Modifiers[i]
			if field := modifierFields[md.Kind][prop]; md.Name == name && field != "" {
				md.Value = md.Value.WithNumber(field, ch.Index, v)
			}
		}
	}
	return func() {
		for i := range o.Modifiers {
			o.Modifiers[i].Value = saved[i]
		}
	}
}

// solvedFrame is the scene evaluated at one frame: its animation and drivers, and from them every object's world matrix and every armature's pose matrices with parents and constraints applied.
type solvedFrame struct {
	st   *blend.State
	pose *blendconstraint.Pose
}

// solvedAt returns the scene evaluated at frame, memoised: its animation and drivers (blend.Scene.Evaluate), then its parents and constraints (blendconstraint.Stacks.Solve).
func (bi *blendImport) solvedAt(frame float64) solvedFrame {
	f := int(frame)
	if s, ok := bi.solved[f]; ok {
		return s
	}
	if bi.cons == nil {
		bi.cons = blendconstraint.Read(bi.sc)
	}
	st := bi.sc.Evaluate(frame)
	s := solvedFrame{st: st, pose: bi.cons.Solve(st)}
	if bi.solved == nil {
		bi.solved = map[int]solvedFrame{}
	}
	bi.solved[f] = s
	return s
}

// bakesProperty reports whether path is a property of one of o's modifiers that o's baked meshes follow over time (modifierFields), in morph targets or in a child per frame, rather than one its clips leave out.
func (bi *blendImport) bakesProperty(o *blend.Object, path string) bool {
	name, prop, ok := modifierPath(path)
	if !ok || (!bi.framed[o] && !slices.ContainsFunc(bi.sims, func(s simAnim) bool { return s.o == o })) {
		return false
	}
	return slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return md.Name == name && modifierFields[md.Kind][prop] != "" })
}

// meshAt returns mesh object o's mesh as its modifiers make it at frame: the objects of placed where the scene's animation, drivers, parents and constraints put them there, armatures posed (placeAt), and the modifier properties o's actions animate and its drivers set at their values there (animateModifiers).
func (bi *blendImport) meshAt(o *blend.Object, placed []*blend.Object, frame float64) *blend.Mesh {
	at := *bi.at
	at.Frame = frame
	s := bi.solvedAt(frame)
	unplace := placeAt(placed, s.pose)
	unanimate := animateModifiers(o, s.st)
	defer unplace()
	defer unanimate()
	return bi.modifiedAt(o, &at, false)
}

// frameNodes hangs below n, the node of mesh object o whose modifier stack changes over time (timeVarying) and makes meshes of different vertex counts over the scene's frame range, as a Build modifier does, a child named after the object and frame for each frame of the range and one, "<object> posed", for the mesh at the frame the scene is posed at, each scaled to nothing but the one the posed frame shows, and records them for simClip, which shows each frame's child in turn as it does a liquid's (fluidAnim). It returns false, leaving o to be drawn as any mesh, when its stack does not change or keeps its vertex count, and when the meshes would hold more than maxMorphDeltas vertices, which is reported.
func (bi *blendImport) frameNodes(o *blend.Object, n *ixNode) bool {
	if o.Mesh == nil || o.Curves != nil || bi.framed[o] {
		return false
	}
	varying, placed := bi.timeVarying(o)
	if len(varying) == 0 {
		return false
	}
	var frames []int
	var meshes []*blend.Mesh
	posed := bi.modifiedAt(o, bi.at, false)
	reshaped := false
	for f := bi.sc.FrameStart; f <= bi.sc.FrameEnd; f++ {
		m := bi.meshAt(o, placed, float64(f))
		frames, meshes = append(frames, f), append(meshes, m)
		reshaped = reshaped || len(m.Positions) != len(posed.Positions) || len(m.FaceOffsets) != len(posed.FaceOffsets)
	}
	if !reshaped {
		// simTargets bakes the same meshes into morph targets.
		bi.timeMeshes[o] = map[int]*blend.Mesh{}
		for i, f := range frames {
			bi.timeMeshes[o][f] = meshes[i]
		}
		return false
	}
	// The frames are drawn once each, without the morph targets a stack that keeps its vertex count would get.
	bi.framed[o] = true
	total := 0
	draw := func(m *blend.Mesh) (ixDraw, bool, bool) {
		if len(m.Positions) == 0 {
			return ixDraw{}, false, true
		}
		if total += len(m.Positions); total > maxMorphDeltas {
			return ixDraw{}, false, false
		}
		return bi.meshDraw(o, m), true, true
	}
	shown := fluidShown(frames, bi.at.Frame)
	node := func(name string, d ixDraw, drawn, visible bool) *ixNode {
		k := &ixNode{name: name, m: hiddenNode}
		if drawn {
			k.draws = []ixDraw{d}
		}
		if visible {
			k.m = polymesh.Identity()
		}
		return k
	}
	tooMany := fmt.Sprintf("the meshes its modifier %q makes over the scene's frames hold more than the %d vertices kiln keeps; the mesh keeps the posed frame", varying[0], maxMorphDeltas)
	fa := fluidAnim{frames: frames}
	for i, f := range frames {
		d, drawn, ok := draw(meshes[i])
		if !ok {
			bi.bd.drop("simulation", o.Name, tooMany)
			return false
		}
		fa.kids = append(fa.kids, node(fmt.Sprintf("%s %d", o.Name, f), d, drawn, i == shown))
	}
	d, drawn, ok := draw(posed)
	if !ok {
		bi.bd.drop("simulation", o.Name, tooMany)
		return false
	}
	fa.outside = node(o.Name+" posed", d, drawn, shown < 0)
	n.kids = append(n.kids, fa.kids...)
	n.kids = append(n.kids, fa.outside)
	bi.fluids = append(bi.fluids, fa)
	return true
}
