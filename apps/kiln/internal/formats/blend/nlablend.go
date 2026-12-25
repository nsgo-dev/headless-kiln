package blend

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// NLA blending was written from the Blender manual's NLA pages (strip blend modes, influence, blend in and out) and the behaviour of Blender 5.2 observed through bpy (testdata/gen/make_nlablend_fixtures.py), without reference to Blender's source.

// Channel is one element of an animated property: an RNA path such as location or pose.bones["Arm"].scale, and its array index.
type Channel struct {
	Path  string
	Index int
}

// Layer blend modes (Layer.Blend), numbered as bpy's NlaStrip.blend_type and AnimData.action_blend_type enums number them.
const (
	blendReplace  = 0
	blendAdd      = 1
	blendSubtract = 2
	blendMultiply = 3
	blendCombine  = 4
)

// Blend returns the value at frame of every channel d animates through its slots for an ID of type idType, as Blender blends its layers (Layers). Every channel that the active action or a strip of a track that plays animates starts from its default, def, even where no strip plays it, a quaternion's four together; each layer then blends the values its curves take at its frame over the result below by its influence: Replace moves toward them, Add and Subtract add or subtract them, Multiply scales by them, and Combine adds their change from the default, scales a scale by their ratio to it and turns the rotation of a quaternion below, normalized, by theirs. An active action with no NLA tracks under it, or over an NLA switched off, is set in full, a quaternion's component it does not key keeping its own value.
func (d *AnimData) Blend(frame float64, idType string, def func(Channel) float64) map[Channel]float64 {
	if d == nil {
		return nil
	}
	out := map[Channel]float64{}
	// Without NLA tracks to play, or with the NLA switched off, the active action is set in full whatever its blending.
	plain := d.NLAOff || len(d.Tracks) == 0
	start := func(a *Action, handle int) {
		if a == nil {
			return
		}
		if s := a.SlotFor(handle, idType); s != nil {
			for _, c := range s.Curves {
				first, n := c.Index, 1
				if isQuaternion(c.Path) && !plain {
					// A quaternion is animated whole.
					first, n = 0, 4
				}
				for i := range n {
					if ch := (Channel{c.Path, first + i}); !has(out, ch) {
						out[ch] = def(ch)
					}
				}
			}
		}
	}
	if !d.NLAOff {
		for _, t := range d.Tracks {
			if t.Mute || (d.SoloTrack && !t.Solo) {
				continue
			}
			for _, s := range t.Strips {
				if !s.Mute {
					start(s.Action, s.SlotHandle)
				}
			}
		}
	}
	start(d.Action, d.SlotHandle)
	value := func(ch Channel) float64 {
		if v, ok := out[ch]; ok {
			return v
		}
		return def(ch)
	}
	for _, l := range d.Layers(frame) {
		s := l.Action.SlotFor(l.SlotHandle, idType)
		if s == nil {
			continue
		}
		mode, w := l.Blend, l.Influence
		if plain {
			mode, w = blendReplace, 1
		}
		// A quaternion blends whole: the layer gives every component, the ones it does not key at their defaults.
		var quats map[string]*[4]float64
		for _, c := range s.Curves {
			v := c.Eval(l.Frame)
			if isQuaternion(c.Path) && !plain {
				if c.Index < 0 || c.Index > 3 {
					continue
				}
				if quats == nil {
					quats = map[string]*[4]float64{}
				}
				q := quats[c.Path]
				if q == nil {
					q = &[4]float64{}
					for i := range q {
						q[i] = def(Channel{c.Path, i})
					}
					quats[c.Path] = q
				}
				q[c.Index] = v
				continue
			}
			ch := Channel{c.Path, c.Index}
			out[ch] = blendValue(mode, w, value(ch), v, def(ch), isScale(c.Path))
		}
		for path, q := range quats {
			var lower [4]float64
			for i := range lower {
				lower[i] = value(Channel{path, i})
			}
			var r [4]float64
			if mode == blendCombine {
				r = quatMul(quatNormal(lower), quatPow(*q, w))
			} else {
				for i := range r {
					r[i] = blendValue(mode, w, lower[i], q[i], def(Channel{path, i}), false)
				}
			}
			for i, v := range r {
				out[Channel{path, i}] = v
			}
		}
	}
	return out
}

func has(m map[Channel]float64, ch Channel) bool {
	_, ok := m[ch]
	return ok
}

// blendValue blends a layer's value v over the value below, lower, by influence w in mode; def is the channel's default, and scale marks a scale channel, which Combine multiplies.
func blendValue(mode int, w, lower, v, def float64, scale bool) float64 {
	switch mode {
	case blendAdd:
		return lower + v*w
	case blendSubtract:
		return lower - v*w
	case blendMultiply:
		return lower * (1 - w + v*w)
	case blendCombine:
		if scale && def != 0 {
			return lower * math.Pow(v/def, w)
		}
		return lower + (v-def)*w
	default:
		return lower + (v-lower)*w
	}
}

// isQuaternion reports whether path is a quaternion rotation, of an ID or a pose bone, delta or not.
func isQuaternion(path string) bool {
	_, prop, ok := splitPath(path)
	return ok && strings.HasSuffix(prop, "rotation_quaternion")
}

// isScale reports whether path is a scale, of an ID or a pose bone, delta or not.
func isScale(path string) bool {
	_, prop, ok := splitPath(path)
	return ok && (prop == "scale" || prop == "delta_scale")
}

// quatMul is the Hamilton product a b of quaternions (w, x, y, z).
func quatMul(a, b [4]float64) [4]float64 {
	return [4]float64{
		a[0]*b[0] - a[1]*b[1] - a[2]*b[2] - a[3]*b[3],
		a[0]*b[1] + a[1]*b[0] + a[2]*b[3] - a[3]*b[2],
		a[0]*b[2] - a[1]*b[3] + a[2]*b[0] + a[3]*b[1],
		a[0]*b[3] + a[1]*b[2] - a[2]*b[1] + a[3]*b[0],
	}
}

// quatNormal is q scaled to unit length, the identity for 0.
func quatNormal(q [4]float64) [4]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n == 0 {
		return [4]float64{1}
	}
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// quatPow is the rotation q, normalized, scaled to t of its angle about the same axis.
func quatPow(q [4]float64, t float64) [4]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n == 0 {
		return [4]float64{1}
	}
	half := math.Acos(max(-1, min(1, q[0]/n)))
	s := math.Sin(half)
	if s < 1e-12 {
		return [4]float64{1}
	}
	k := math.Sin(t*half) / (s * n)
	return [4]float64{math.Cos(t * half), q[1] * k, q[2] * k, q[3] * k}
}

// channelDefault is the value a channel of an ID with custom properties props blends from: an identity transform's for an object's or a pose bone's transform, a custom property's default, 1 for a constraint's influence and 0 for anything else, such as a shape key's value.
func channelDefault(props map[string]idProp) func(Channel) float64 {
	id := identityTransform()
	return func(ch Channel) float64 {
		if name, ok := customProp(ch.Path); ok {
			return props[name].def
		}
		if _, ok := constraintInfluence(ch.Path); ok {
			return 1
		}
		owner, prop, ok := splitPath(ch.Path)
		if f := transformChannels[prop]; ok && f != nil && (owner == (pathOwner{}) || owner.kind == "pose.bones") {
			if dst := f(&id); ch.Index >= 0 && ch.Index < len(dst) {
				return dst[ch.Index]
			}
		}
		return 0
	}
}

// SetTransforms sets the transform channels among vals: an ID's own on t when t is not nil, and a pose bone's on the transform bone returns for its name when bone is not nil. It reports whether it set any of the ID's own.
func SetTransforms(vals map[Channel]float64, t *Transform, bone func(name string) *Transform) bool {
	set := false
	for ch, v := range vals {
		owner, prop, ok := splitPath(ch.Path)
		f := transformChannels[prop]
		if !ok || f == nil {
			continue
		}
		var dst []float64
		switch {
		case owner == (pathOwner{}) && t != nil:
			dst, set = f(t), true
		case owner.kind == "pose.bones" && bone != nil:
			dst = f(bone(owner.name))
		}
		if ch.Index >= 0 && ch.Index < len(dst) {
			dst[ch.Index] = v
		}
	}
	return set
}

// KeyValues picks the shape key values out of vals by key name.
func KeyValues(vals map[Channel]float64) map[string]float64 {
	out := map[string]float64{}
	for ch, v := range vals {
		if name, ok := keyBlockValue(ch.Path); ok && ch.Index == 0 {
			out[name] = v
		}
	}
	return out
}

// Blended returns the values o's own animation (o.Anim) gives the channels it animates at frame, blended as Blend blends them, each custom property from its default.
func (o *Object) Blended(frame float64) map[Channel]float64 {
	return o.Anim.Blend(frame, "OB", channelDefault(idProps(o.Value.f, o.Value.Sub("id").Get("properties"))))
}

// KeysBlended returns the value the shape key animation of o's mesh gives each key it animates at frame, by key name, blended as Blend blends them. For absolute keys it is every key's weight at the evaluation time the animation gives, none when it does not animate it.
func (o *Object) KeysBlended(frame float64) map[string]float64 {
	if o.Mesh == nil {
		return nil
	}
	return o.Mesh.keysBlended(o.Mesh.KeyAnim, frame)
}

// KeysPlaying returns KeysBlended with action a set as the shape keys' active action through the slot with handle, the NLA tracks playing under it, as Blender's glTF exporter plays a shape key clip.
func (o *Object) KeysPlaying(a *Action, handle int, frame float64) map[string]float64 {
	if o.Mesh == nil || o.Mesh.KeyAnim == nil {
		return nil
	}
	d := *o.Mesh.KeyAnim
	d.Action, d.SlotHandle = a, handle
	return o.Mesh.keysBlended(&d, frame)
}

// keysBlended returns the value d, the animation of m's shape keys, gives each key at frame, as KeysBlended does.
func (m *Mesh) keysBlended(d *AnimData, frame float64) map[string]float64 {
	vals := d.Blend(frame, "KE", channelDefault(nil))
	if !m.AbsoluteKeys {
		return KeyValues(vals)
	}
	t, ok := vals[Channel{"eval_time", 0}]
	if !ok {
		return nil
	}
	return m.AbsoluteKeyValues(t)
}

// AbsoluteKeyValues returns AbsoluteWeights at evaluation time t by key name.
func (m *Mesh) AbsoluteKeyValues(t float64) map[string]float64 {
	out := map[string]float64{}
	for i, w := range m.AbsoluteWeights(t) {
		out[m.ShapeKeys[i+1].Name] = w
	}
	return out
}

// MeshBlended returns the values the actions of mesh object o's data give the mesh's own properties at frame, by channel, blended as Blend blends them, which Mesh.Animated sets; nil for an object without a mesh or whose mesh has no animation.
func (o *Object) MeshBlended(frame float64) map[Channel]float64 {
	if o.Mesh == nil {
		return nil
	}
	return o.DataAnim.Blend(frame, "ME", channelDefault(nil))
}

// RestPositionAt reports whether armature object o shows its bones in rest pose at frame: its armature's Pose Position or Rest Position switch (Armature.RestPosition) as the actions of its data key pose_position at the frame, blended as Blend blends them, else as the file saved it. A driver on the switch is not evaluated.
func (o *Object) RestPositionAt(frame float64) bool {
	if o.Armature == nil {
		return false
	}
	if v, ok := o.DataAnim.Blend(frame, "AR", channelDefault(nil))[Channel{"pose_position", 0}]; ok {
		return int(math.Round(v))&armRestPos != 0
	}
	return o.Armature.RestPosition
}

// ShownPose is the pose bones' transforms of armature object o as Blender shows them in the file as saved: Pose, or none for an armature saved in Rest Position, whose bones all sit at rest.
func (o *Object) ShownPose() map[string]Transform {
	if o.Armature != nil && o.Armature.RestPosition {
		return nil
	}
	return o.Pose
}

// Animated returns a copy of m with the values vals sets on its own properties, by path and element, as the mesh data's actions blend them at a frame (AnimData.Blend with idType ME), and the paths it leaves out, sorted. It follows what AnimAll keys: vertex positions, keyed as vertices[i].co or, from Blender 4.0, as attributes["position"].data[i].vector; UV maps, as uv_layers["name"].data[i].uv or attributes["name"].data[i].vector; colour attributes, as attributes["name"].data[i].color, linear, or .color_srgb, or the same under color_attributes, a byte colour keeping the value Blender stores for it (byteColor); and the values of the other generic attributes, attributes["crease_edge"].data[i].value and the like, which modifiers and Geometry Nodes read, an integer truncated toward zero and a boolean on from 1 up as Blender sets them. Any other property of the mesh is left out. m is left as it is.
func (m *Mesh) Animated(vals map[Channel]float64) (*Mesh, []string) {
	out := *m
	var left []string
	movedPos, cloned := false, map[int]bool{}
	clonedUV, clonedCol := map[int]bool{}, map[int]bool{}
	// attr returns attribute i of out to change, its values copied the first time.
	attr := func(i int) *Attribute {
		if !cloned[i] {
			if len(cloned) == 0 {
				out.Attributes = slices.Clone(out.Attributes)
			}
			cloned[i] = true
			out.Attributes[i].Values = slices.Clone(out.Attributes[i].Values)
		}
		return &out.Attributes[i]
	}
	for ch, v := range vals {
		name, elem, field, ok := meshDataPath(ch.Path)
		if ok && name == "position" && (field == "co" || field == "vector") && elem < len(out.Positions) && ch.Index >= 0 && ch.Index < 3 {
			if !movedPos {
				out.Positions, movedPos = slices.Clone(out.Positions), true
			}
			out.Positions[elem][ch.Index] = float32(v)
			continue
		}
		i := slices.IndexFunc(out.Attributes, func(a Attribute) bool { return a.Name == name })
		if u := slices.IndexFunc(out.UVs, func(u UVMap) bool { return u.Name == name }); ok && u >= 0 && (field == "uv" || field == "vector") {
			if ch.Index < 0 || ch.Index >= 2 || elem >= len(out.UVs[u].Data) {
				continue
			}
			if !clonedUV[u] {
				if len(clonedUV) == 0 {
					out.UVs = slices.Clone(out.UVs)
				}
				clonedUV[u] = true
				out.UVs[u].Data = slices.Clone(out.UVs[u].Data)
			}
			out.UVs[u].Data[elem][ch.Index] = float32(v)
			if i >= 0 && out.Attributes[i].Type == "float2" && (elem+1)*2 <= len(out.Attributes[i].Values) {
				attr(i).Values[elem*2+ch.Index] = float32(v)
			}
			continue
		}
		if c := slices.IndexFunc(out.Colors, func(c ColorAttribute) bool { return c.Name == name }); ok && c >= 0 && (field == "color" || field == "color_srgb") {
			if ch.Index < 0 || ch.Index >= 4 || elem >= len(out.Colors[c].Data) {
				continue
			}
			if ch.Index < 3 && field == "color_srgb" {
				v = srgbToLinearFloat(v)
			}
			if i >= 0 && out.Attributes[i].Type == "byte_color" {
				v = byteColor(v, ch.Index == 3)
			}
			if !clonedCol[c] {
				if len(clonedCol) == 0 {
					out.Colors = slices.Clone(out.Colors)
				}
				clonedCol[c] = true
				out.Colors[c].Data = slices.Clone(out.Colors[c].Data)
			}
			out.Colors[c].Data[elem][ch.Index] = float32(v)
			if i >= 0 && (elem+1)*4 <= len(out.Attributes[i].Values) {
				attr(i).Values[elem*4+ch.Index] = float32(v)
			}
			continue
		}
		if !ok || field == "co" || field == "uv" || field == "color" || field == "color_srgb" || i < 0 || !followedAttribute(&out, out.Attributes[i]) {
			if !slices.Contains(left, ch.Path) {
				left = append(left, ch.Path)
			}
			continue
		}
		a := &out.Attributes[i]
		k := ch.Index
		if field == "value" {
			k = 0
		}
		if k < 0 || k >= a.Components || (elem+1)*a.Components > len(a.Values) {
			continue
		}
		if !cloned[i] {
			a = attr(i)
			out.repoint(*a)
		}
		switch a.Type {
		case "bool":
			v = map[bool]float64{false: 0, true: 1}[v >= 1]
		case "int8", "int16_2d", "int32", "int32_2d":
			v = math.Trunc(v)
		}
		a.Values[elem*a.Components+k] = float32(v)
	}
	slices.Sort(left)
	return &out, left
}

// srgbToLinearFloat is the linear value of sRGB value c, as Blender sets a float colour's color_srgb: none below 0, and above 1 the curve carried on.
func srgbToLinearFloat(c float64) float64 {
	if c < 0.04045 {
		return max(c, 0) / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// byteColor is the linear value Blender keeps when it sets a byte colour's channel to linear value v: v clamped to [0, 1] and stored as a byte, in sRGB but for the alpha.
func byteColor(v float64, alpha bool) float64 {
	v = max(0, min(1, v))
	if alpha {
		return math.Round(v*255) / 255
	}
	s := 12.92 * v
	if v >= 0.0031308 {
		s = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return float64(srgbToLinear(byte(math.Round(s * 255))))
}

// followedAttribute reports whether Animated sets the values of attribute a of m: a number attribute that is neither one of m's UV maps nor a colour.
func followedAttribute(m *Mesh, a Attribute) bool {
	switch a.Type {
	case "bool", "int8", "int16_2d", "int32", "int32_2d", "float", "float2", "float3":
	default:
		return false
	}
	return !slices.ContainsFunc(m.UVs, func(u UVMap) bool { return u.Name == a.Name })
}

// repoint makes the fields that Read took from attribute a, the creases, bevel weights, sharp edges and faces, UV seams and material indices, hold its values.
func (m *Mesh) repoint(a Attribute) {
	bools := func() []bool {
		out := make([]bool, len(a.Values))
		for i, x := range a.Values {
			out[i] = x != 0
		}
		return out
	}
	switch {
	case a.Name == "crease_edge" && a.Domain == "edge" && m.EdgeCrease != nil:
		m.EdgeCrease = a.Values
	case a.Name == "bevel_weight_edge" && a.Domain == "edge" && m.EdgeBevelWeight != nil:
		m.EdgeBevelWeight = a.Values
	case a.Name == "crease_vert" && a.Domain == "point" && m.VertexCrease != nil:
		m.VertexCrease = a.Values
	case a.Name == "bevel_weight_vert" && a.Domain == "point" && m.VertexBevelWeight != nil:
		m.VertexBevelWeight = a.Values
	case a.Name == "sharp_edge" && a.Domain == "edge" && a.Type == "bool":
		m.SharpEdges = bools()
	case a.Name == "sharp_face" && a.Domain == "face" && a.Type == "bool":
		m.SharpFaces = bools()
	case (a.Name == "uv_seam" || a.Name == ".uv_seam") && a.Domain == "edge" && a.Type == "bool":
		m.Seams = bools()
	case a.Name == "material_index" && a.Domain == "face" && a.Type == "int32":
		m.MaterialIndex = make([]int32, len(a.Values))
		for i, x := range a.Values {
			m.MaterialIndex[i] = int32(x)
		}
	}
}

// meshDataPath splits path, the path of a mesh's own property, into the attribute it sets, the element and the field: position, i and co for vertices[i].co, the attribute's name, i and the field after it (value, vector, color or color_srgb) for attributes["name"].data[i].field, the same with color or color_srgb under color_attributes, and the map's name, i and uv for uv_layers["name"].data[i].uv.
func meshDataPath(path string) (name string, elem int, field string, ok bool) {
	if rest, ok := strings.CutPrefix(path, "vertices["); ok {
		idx, f, ok := strings.Cut(rest, "].")
		i, err := strconv.Atoi(idx)
		return "position", i, f, ok && err == nil && i >= 0 && f == "co"
	}
	fields := map[string]map[string]bool{
		`attributes["`:       {"value": true, "vector": true, "color": true, "color_srgb": true},
		`color_attributes["`: {"color": true, "color_srgb": true},
		`uv_layers["`:        {"uv": true},
	}
	for prefix, allowed := range fields {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		name, rest, ok = strings.Cut(rest, `"].data[`)
		if !ok {
			return "", 0, "", false
		}
		idx, field, ok := strings.Cut(rest, "].")
		i, err := strconv.Atoi(idx)
		return name, i, field, ok && err == nil && i >= 0 && allowed[field]
	}
	return "", 0, "", false
}
