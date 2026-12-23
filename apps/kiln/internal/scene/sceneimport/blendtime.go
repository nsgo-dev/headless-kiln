package sceneimport

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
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

// animatedModifiers returns, by modifier name, the paths of the properties of o's modifiers that the actions o plays animate and modifierFields bakes.
func animatedModifiers(o *blend.Object) map[string][]string {
	var out map[string][]string
	for _, st := range o.Anim.Actions() {
		s := st.Action.SlotFor(st.SlotHandle, "OB")
		if s == nil {
			continue
		}
		for _, c := range s.Curves {
			name, prop, ok := modifierPath(c.Path)
			if !ok {
				continue
			}
			for _, md := range o.Modifiers {
				if md.Name == name && modifierFields[md.Kind][prop] != "" {
					if out == nil {
						out = map[string][]string{}
					}
					out[name] = append(out[name], c.Path)
				}
			}
		}
	}
	return out
}

// animateModifiers sets the properties of o's modifiers that its actions animate and modifierFields bakes to their values at frame, and returns what puts the saved values back.
func animateModifiers(o *blend.Object, frame float64) func() {
	if animatedModifiers(o) == nil {
		return func() {}
	}
	saved := make([]blend.Value, len(o.Modifiers))
	for i, md := range o.Modifiers {
		saved[i] = md.Value
	}
	for ch, v := range o.Blended(frame) {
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

// bakesProperty reports whether path is a property of one of o's modifiers that o's baked meshes follow over time (modifierFields), in morph targets or in a child per frame, rather than one its clips leave out.
func (bi *blendImport) bakesProperty(o *blend.Object, path string) bool {
	name, prop, ok := modifierPath(path)
	if !ok || (!bi.framed[o] && !slices.ContainsFunc(bi.sims, func(s simAnim) bool { return s.o == o })) {
		return false
	}
	return slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return md.Name == name && modifierFields[md.Kind][prop] != "" })
}

// meshAt returns mesh object o's mesh as its modifiers make it at frame: the objects of placed where their actions put them there (placeAt), and the modifier properties o's actions animate at their values there (animateModifiers).
func (bi *blendImport) meshAt(o *blend.Object, placed []*blend.Object, frame float64) *blend.Mesh {
	at := *bi.at
	at.Frame = frame
	unplace := bi.placeAt(placed, frame)
	unanimate := animateModifiers(o, frame)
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
