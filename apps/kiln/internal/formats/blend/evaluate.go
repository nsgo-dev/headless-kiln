package blend

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// State is the scene's animated values at one frame: each object's transform, pose, shape key values and custom properties, after its actions and NLA and then its drivers.
type State struct {
	Frame   float64
	Objects map[*Object]*ObjectState
	// Problems names each driver Evaluate could not evaluate, which keeps the value its property had, with why.
	Problems []Warning
	sc       *Scene
	ids      map[*Block]any
	seen     map[string]bool
	// set holds the driver curves Evaluate evaluated.
	set map[*FCurve]bool
}

// ObjectState is one object's values at a frame. Moved, PoseMoved and KeysMoved say what animation or drivers set.
type ObjectState struct {
	Transform Transform
	Pose      map[string]Transform
	Keys      map[string]float64
	Props     map[string]float64
	// Influence holds each constraint influence animation or a driver sets, by the constraint's path: constraints["Name"] on the object or pose.bones["Bone"].constraints["Name"] on a bone.
	Influence map[string]float64
	// Data holds the values animation sets on the object's data by path, such as a curve's eval_time.
	Data map[string]float64
	// Modifiers holds the values drivers set on the properties of the object's modifiers, by channel (modifiers["Displace"].strength), for the evaluators that read them to take.
	Modifiers map[Channel]float64
	Moved     bool
	PoseMoved map[string]bool
	KeysMoved bool
	// RestPosition is an armature object in Rest Position at the frame (Object.RestPositionAt), whose Pose then holds every bone's rest transform, as Blender poses none of them, and whose bone constraints are not applied.
	RestPosition bool
}

// Evaluate works out the scene's animated values at frame: each object's, curve's and shape keys' animation layers blended as Blender blends them (AnimData.Blend) over their own values, then their drivers, evaluated over the result in a few passes so a driver reading another driven value sees it.
func (sc *Scene) Evaluate(frame float64) *State {
	st := &State{Frame: frame, Objects: map[*Object]*ObjectState{}, sc: sc, ids: map[*Block]any{}, seen: map[string]bool{}, set: map[*FCurve]bool{}}
	if sc.Value.Valid() {
		st.ids[sc.Value.block] = sc
	}
	for _, o := range sc.Objects {
		os := &ObjectState{Transform: o.Transform, Pose: map[string]Transform{}, Keys: map[string]float64{}, Props: map[string]float64{}, Influence: map[string]float64{}, Data: map[string]float64{}, Modifiers: map[Channel]float64{}, PoseMoved: map[string]bool{}}
		for name, t := range o.Pose {
			os.Pose[name] = t
		}
		for name, p := range idProps(o.Value.f, o.Value.Sub("id").Get("properties")) {
			os.Props[name] = p.f
		}
		st.Objects[o] = os
		st.ids[o.Value.block] = o
		if o.Mesh != nil {
			for _, k := range o.Mesh.ShapeKeys {
				os.Keys[k.Name] = float64(k.Value)
			}
			if kb := o.Mesh.Value.Deref("key"); kb != nil {
				st.ids[kb] = o
			}
		}
		if o.Camera != nil {
			if db := o.Value.Deref("data"); db != nil {
				st.ids[db] = o
			}
		}
		st.animate(o, os)
	}
	for range 3 {
		for _, o := range sc.Objects {
			os := st.Objects[o]
			if o.Anim != nil {
				for _, c := range o.Anim.Drivers {
					st.drive(o, os, c, false)
				}
			}
			if o.Mesh != nil && o.Mesh.KeyAnim != nil {
				for _, c := range o.Mesh.KeyAnim.Drivers {
					st.drive(o, os, c, true)
				}
			}
		}
	}
	// Drivers read a pose channel's own value, which Rest Position keeps; only the bones' matrices go to rest.
	for _, o := range sc.Objects {
		if os := st.Objects[o]; o.RestPositionAt(frame) {
			os.RestPosition = true
			for _, b := range o.Armature.Bones {
				t := restPose()
				if p, ok := os.Pose[b.Name]; ok {
					t.RotMode = p.RotMode
				}
				os.Pose[b.Name] = t
			}
		}
	}
	return st
}

// animate sets the values o's layers blend (AnimData.Blend) over its state.
func (st *State) animate(o *Object, os *ObjectState) {
	if o.Anim != nil {
		vals := o.Blended(st.Frame)
		poses := map[string]*Transform{}
		bone := func(name string) *Transform {
			p := poses[name]
			if p == nil {
				t, ok := os.Pose[name]
				if !ok {
					t = restPose()
				}
				p = &t
				poses[name] = p
			}
			return p
		}
		if SetTransforms(vals, &os.Transform, bone) {
			os.Moved = true
		}
		for name, p := range poses {
			os.Pose[name], os.PoseMoved[name] = *p, true
		}
		for ch, v := range vals {
			if name, ok := customProp(ch.Path); ok {
				os.Props[name] = v
			}
			if key, ok := constraintInfluence(ch.Path); ok {
				os.Influence[key] = v
			}
		}
	}
	if o.DataAnim != nil {
		for ch, v := range o.DataAnim.Blend(st.Frame, "CU", channelDefault(nil)) {
			if ch.Index == 0 {
				os.Data[ch.Path] = v
			}
		}
	}
	if o.Mesh == nil || o.Mesh.KeyAnim == nil {
		return
	}
	for name, v := range o.KeysBlended(st.Frame) {
		os.Keys[name] = v
		os.KeysMoved = true
	}
}

// constraintInfluence takes the constraint's path out of the path of a constraint's influence.
func constraintInfluence(path string) (string, bool) {
	key, ok := strings.CutSuffix(path, ".influence")
	if !ok || !strings.HasPrefix(key, `constraints["`) && !(strings.HasPrefix(key, `pose.bones["`) && strings.Contains(key, `"].constraints["`)) {
		return "", false
	}
	return key, true
}

// restPose is a pose bone's transform in rest pose.
func restPose() Transform {
	t := identityTransform()
	t.RotMode = 0
	return t
}

// customProp returns the name of the custom property a path such as ["amount"] names.
func customProp(path string) (string, bool) {
	if strings.HasPrefix(path, `["`) && strings.HasSuffix(path, `"]`) {
		return strings.ReplaceAll(path[2:len(path)-2], `\"`, `"`), true
	}
	return "", false
}

func (st *State) problem(target, format string, args ...any) {
	w := Warning{Kind: "driver", Target: target, Detail: fmt.Sprintf(format, args...)}
	if key := w.Target + "\x00" + w.Detail; !st.seen[key] {
		st.seen[key] = true
		st.Problems = append(st.Problems, w)
	}
}

// drive evaluates driver curve c of o (of its shape keys when keys is set) and sets the property it drives.
func (st *State) drive(o *Object, os *ObjectState, c *FCurve, keys bool) {
	v, err := st.driverValue(c.Driver)
	if err != nil {
		st.problem(o.Name, "the driver of %s[%d] is not evaluated: %v", c.Path, c.Index, err)
		return
	}
	if len(c.Keys) > 0 || len(c.Samples) > 0 || len(c.Modifiers) > 0 {
		v = c.Eval(v)
	}
	st.set[c] = true
	if keys {
		if name, ok := keyBlockValue(c.Path); ok {
			os.Keys[name], os.KeysMoved = v, true
			return
		}
		if c.Path == "eval_time" && o.Mesh.AbsoluteKeys {
			// Absolute keys take their weights from the evaluation time.
			for name, w := range o.Mesh.AbsoluteKeyValues(v) {
				os.Keys[name] = w
			}
			os.KeysMoved = true
			return
		}
		st.problem(o.Name, "the driven shape key property %s is not set", c.Path)
		return
	}
	if name, ok := customProp(c.Path); ok {
		os.Props[name] = v
		return
	}
	if key, ok := constraintInfluence(c.Path); ok {
		os.Influence[key] = v
		return
	}
	if strings.HasPrefix(c.Path, `modifiers["`) {
		os.Modifiers[Channel{c.Path, c.Index}] = v
		return
	}
	owner, prop, ok := splitPath(c.Path)
	switch {
	case ok && owner == (pathOwner{}) && transformChannels[prop] != nil:
		if dst := transformChannels[prop](&os.Transform); c.Index >= 0 && c.Index < len(dst) {
			dst[c.Index], os.Moved = v, true
			return
		}
	case ok && owner.kind == "pose.bones" && transformChannels[prop] != nil:
		p, found := os.Pose[owner.name]
		if !found {
			p = restPose()
		}
		if dst := transformChannels[prop](&p); c.Index >= 0 && c.Index < len(dst) {
			dst[c.Index] = v
			os.Pose[owner.name], os.PoseMoved[owner.name] = p, true
			return
		}
	}
	st.problem(o.Name, "the driven property %s[%d] is not set", c.Path, c.Index)
}

// Driven copies the values o's drivers set at the state onto t, pose and keys, each left alone when nil: the transform channels they drive on t, the pose bones' channels on pose (a bone missing from pose starting at its state) and the shape key values on keys. It reports whether it set any.
func (st *State) Driven(o *Object, t *Transform, pose map[string]Transform, keys map[string]float64) bool {
	os := st.Objects[o]
	if os == nil {
		return false
	}
	set := false
	if o.Anim != nil {
		for _, c := range o.Anim.Drivers {
			owner, prop, ok := splitPath(c.Path)
			if !st.set[c] || !ok || transformChannels[prop] == nil || c.Index < 0 {
				continue
			}
			switch {
			case owner == (pathOwner{}) && t != nil:
				if src, dst := transformChannels[prop](&os.Transform), transformChannels[prop](t); c.Index < len(dst) {
					dst[c.Index], set = src[c.Index], true
				}
			case owner.kind == "pose.bones" && pose != nil:
				p, found := pose[owner.name]
				if !found {
					p = os.Pose[owner.name]
				}
				from := os.Pose[owner.name]
				if src, dst := transformChannels[prop](&from), transformChannels[prop](&p); c.Index < len(dst) {
					dst[c.Index], set = src[c.Index], true
					pose[owner.name] = p
				}
			}
		}
	}
	if o.Mesh != nil && o.Mesh.KeyAnim != nil && keys != nil {
		for _, c := range o.Mesh.KeyAnim.Drivers {
			if name, ok := keyBlockValue(c.Path); ok && st.set[c] {
				keys[name], set = os.Keys[name], true
			}
			if c.Path == "eval_time" && o.Mesh.AbsoluteKeys && st.set[c] {
				for _, k := range o.Mesh.ShapeKeys[1:] {
					keys[k.Name] = os.Keys[k.Name]
				}
				set = true
			}
		}
	}
	return set
}

// keyBlockValue returns the shape key a path such as key_blocks["Smile"].value names.
func keyBlockValue(path string) (string, bool) {
	owner, prop, ok := splitPath(path)
	return owner.name, ok && owner.kind == "key_blocks" && prop == "value"
}

// driverValue evaluates driver d over st.
// DriverValue evaluates the driver of c at the state, mapped through c's keys, samples and modifiers when it has any, as Blender sets a driven property of any data, such as a light's power or a material's socket.
func (st *State) DriverValue(c *FCurve) (float64, error) {
	if c.Driver == nil {
		return 0, fmt.Errorf("%s[%d] has no driver", c.Path, c.Index)
	}
	v, err := st.driverValue(c.Driver)
	if err != nil {
		return 0, err
	}
	if len(c.Keys) > 0 || len(c.Samples) > 0 || len(c.Modifiers) > 0 {
		v = c.Eval(v)
	}
	return v, nil
}

func (st *State) driverValue(d *Driver) (float64, error) {
	vals := map[string]float64{}
	var all []float64
	for _, v := range d.Vars {
		x, err := st.variable(v)
		if err != nil {
			return 0, fmt.Errorf("variable %s: %w", v.Name, err)
		}
		vals[v.Name] = x
		all = append(all, x)
	}
	switch d.Type {
	case driverScripted:
		e, err := parseDriverExpr(d.Expression)
		if err != nil {
			return 0, fmt.Errorf("expression %q: %w", d.Expression, err)
		}
		if _, ok := vals["frame"]; !ok {
			vals["frame"] = st.Frame
		}
		return e(vals)
	case driverAverage, driverSum, driverMin, driverMax:
		if len(all) == 0 {
			return 0, nil
		}
		out := all[0]
		for _, x := range all[1:] {
			switch d.Type {
			case driverMin:
				out = min(out, x)
			case driverMax:
				out = max(out, x)
			default:
				out += x
			}
		}
		if d.Type == driverAverage {
			out /= float64(len(all))
		}
		return out, nil
	}
	return 0, fmt.Errorf("driver type %d", d.Type)
}

func (st *State) variable(v DriverVar) (float64, error) {
	if len(v.Targets) == 0 {
		return 0, fmt.Errorf("no target")
	}
	t := v.Targets[0]
	switch v.Type {
	case varSingleProp, varContext:
		var x float64
		var err error
		if v.Type == varContext {
			if t.Context != 0 {
				x, err = st.viewLayerProperty(t.Path)
			} else {
				x, err = st.property(st.sc, t.Path)
			}
		} else {
			id, ok := st.ids[t.ID]
			if !ok {
				err = fmt.Errorf("its %s target is not in the scene", t.IDType)
			} else {
				x, err = st.property(id, t.Path)
			}
		}
		if err != nil && t.UseFallback {
			return t.Fallback, nil
		}
		return x, err
	case varTransforms:
		m, rotMode, err := st.targetMatrix(t)
		if err != nil {
			return 0, err
		}
		if t.Channel < 0 || t.Channel > chanRotW || t.RotMode < rotModeAuto || t.RotMode > rotModeSwingX+2 {
			return 0, fmt.Errorf("it reads the transform channel %d in the rotation mode %d, which Blender does not have", t.Channel, t.RotMode)
		}
		return channel(m, t, rotMode), nil
	case varRotDiff, varLocDiff:
		if len(v.Targets) < 2 {
			return 0, fmt.Errorf("it needs two targets")
		}
		a, _, err := st.targetMatrix(v.Targets[0])
		if err != nil {
			return 0, err
		}
		b, _, err := st.targetMatrix(v.Targets[1])
		if err != nil {
			return 0, err
		}
		if v.Type == varLocDiff {
			return math.Sqrt(sq(a[12]-b[12]) + sq(a[13]-b[13]) + sq(a[14]-b[14])), nil
		}
		qa, qb := matQuat(rotationOf(a)), matQuat(rotationOf(b))
		dot := math.Abs(qa[0]*qb[0] + qa[1]*qb[1] + qa[2]*qb[2] + qa[3]*qb[3])
		return 2 * math.Acos(min(dot, 1)), nil
	}
	return 0, fmt.Errorf("variable type %d", v.Type)
}

func sq(x float64) float64 { return x * x }

// pathSteps splits an RNA path such as pose.bones["root"].location[1] or location.x into its names, keys and indices.
func pathSteps(path string) ([]string, error) {
	var out []string
	for i := 0; i < len(path); {
		switch {
		case path[i] == '.':
			i++
		case strings.HasPrefix(path[i:], `["`):
			j := strings.Index(path[i+2:], `"]`)
			if j < 0 {
				return nil, fmt.Errorf("bad path %q", path)
			}
			out = append(out, `"`+path[i+2:i+2+j])
			i += j + 4
		case path[i] == '[':
			j := strings.IndexByte(path[i:], ']')
			if j < 0 {
				return nil, fmt.Errorf("bad path %q", path)
			}
			out = append(out, path[i+1:i+j])
			i += j + 1
		default:
			j := i
			for j < len(path) && path[j] != '.' && path[j] != '[' {
				j++
			}
			out = append(out, path[i:j])
			i = j
		}
	}
	return out, nil
}

// property reads the scalar an RNA path names on id: an object's transform channels, custom properties, pose bones' transform channels and, through data, its camera's lens; a shape key's value; the scene's current frame, custom properties and camera.
// viewLayerProperty reads path of the active view layer: one of its custom properties, the only paths a view layer holds numbers at that kiln reads.
func (st *State) viewLayerProperty(path string) (float64, error) {
	vl := st.sc.viewLayer
	if !vl.Valid() {
		return 0, fmt.Errorf("the scene has no view layer")
	}
	steps, err := pathSteps(path)
	if err != nil {
		return 0, err
	}
	if len(steps) == 1 && strings.HasPrefix(steps[0], `"`) {
		if p, ok := idProps(vl.f, vl.Get("id_properties"))[steps[0][1:]]; ok {
			return p.f, nil
		}
	}
	return 0, fmt.Errorf("the view layer's path %q is not read", path)
}

func (st *State) property(id any, path string) (float64, error) {
	steps, err := pathSteps(path)
	if err != nil {
		return 0, err
	}
	fail := func() (float64, error) { return 0, fmt.Errorf("the path %q is not read", path) }
	switch x := id.(type) {
	case *Scene:
		if len(steps) == 1 && steps[0] == "frame_current" {
			return math.Floor(st.Frame), nil
		}
		if len(steps) == 1 && strings.HasPrefix(steps[0], `"`) {
			if p, ok := idProps(x.Value.f, x.Value.Sub("id").Get("properties"))[steps[0][1:]]; ok {
				return p.f, nil
			}
			return fail()
		}
		if len(steps) > 1 && steps[0] == "camera" && x.Camera != nil {
			return st.property(x.Camera, path[len("camera."):])
		}
	case *Object:
		os := st.Objects[x]
		if len(steps) == 1 && strings.HasPrefix(steps[0], `"`) {
			if v, ok := os.Props[steps[0][1:]]; ok {
				return v, nil
			}
			return fail()
		}
		t := &os.Transform
		if len(steps) >= 3 && steps[0] == "pose" && steps[1] == "bones" && strings.HasPrefix(steps[2], `"`) {
			p, ok := os.Pose[steps[2][1:]]
			if !ok {
				return fail()
			}
			t, steps = &p, steps[3:]
		} else if len(steps) >= 2 && steps[0] == "key_blocks" && strings.HasPrefix(steps[1], `"`) && x.Mesh != nil {
			if v, ok := os.Keys[steps[1][1:]]; ok && len(steps) == 3 && steps[2] == "value" {
				return v, nil
			}
			return fail()
		} else if len(steps) == 1 && steps[0] == "lens" && x.Camera != nil {
			return x.Camera.Lens, nil
		} else if len(steps) == 2 && steps[0] == "data" && steps[1] == "lens" && x.Camera != nil {
			return x.Camera.Lens, nil
		}
		if len(steps) == 2 && transformChannels[steps[0]] != nil {
			vals := transformChannels[steps[0]](t)
			i, err := strconv.Atoi(steps[1])
			if err != nil {
				i = strings.Index("xyz", steps[1])
				if len(vals) == 4 {
					i = strings.Index("wxyz", steps[1])
				}
			}
			if i >= 0 && i < len(vals) {
				return vals[i], nil
			}
		}
	}
	return fail()
}

// targetMatrix returns the matrix of a Transform Channel or difference target in its space, with the rotation mode its own channels take.
func (st *State) targetMatrix(t DriverTarget) (Mat4, int, error) {
	o, ok := st.ids[t.ID].(*Object)
	if !ok {
		return Mat4{}, 0, fmt.Errorf("its target is not an object of the scene")
	}
	os := st.Objects[o]
	if t.Bone != "" {
		if o.Armature == nil {
			return Mat4{}, 0, fmt.Errorf("%s has no bone %s", o.Name, t.Bone)
		}
		b := o.Armature.bone(t.Bone)
		if b == nil {
			return Mat4{}, 0, fmt.Errorf("%s has no bone %s", o.Name, t.Bone)
		}
		pose, ok := os.Pose[b.Name]
		if !ok {
			pose = restPose()
		}
		if t.Space == spaceWorld {
			return st.world(o).Mul(st.bonePosed(o, b)), pose.RotMode, nil
		}
		return pose.Matrix(), pose.RotMode, nil
	}
	switch t.Space {
	case spaceTransform:
		return os.Transform.Matrix(), os.Transform.RotMode, nil
	case spaceLocal:
		return localSpace(o, os.Transform.Matrix()), os.Transform.RotMode, nil
	}
	return st.world(o), os.Transform.RotMode, nil
}

func (a *Armature) bone(name string) *Bone {
	for _, b := range a.Bones {
		if b.Name == name {
			return b
		}
	}
	return nil
}

// localSpace is an object's matrix in Local Space, which includes constraints but not parenting: with no constraints evaluated it is the object's transform when it has a parent, and, as Blender 5.2 reports it, that transform with its own rotation taken back out (its location turned into the object's axes and no rotation left) when it has none.
func localSpace(o *Object, m Mat4) Mat4 {
	if o.Parent != nil {
		return m
	}
	r := rotationOf(m)
	var out Mat4
	for c := range 4 {
		for i := range 3 {
			// Row i of R transposed is column i of R.
			out[c*4+i] = r[i*3]*m[c*4] + r[i*3+1]*m[c*4+1] + r[i*3+2]*m[c*4+2]
		}
		out[c*4+3] = m[c*4+3]
	}
	return out
}

// objectLocal is o's matrix relative to its parent at the state: its parent inverse times its transform.
func (st *State) objectLocal(o *Object) Mat4 {
	m := st.Objects[o].Transform.Matrix()
	if o.Parent != nil {
		m = o.ParentInverse.Mul(m)
	}
	return m
}

// world is o's world matrix at the state, through its parents and the bones it hangs from.
func (st *State) world(o *Object) Mat4 {
	m := st.objectLocal(o)
	if o.Parent == nil {
		return m
	}
	pw := st.world(o.Parent)
	if o.ParentBone != "" && o.Parent.Armature != nil {
		if b := o.Parent.Armature.bone(o.ParentBone); b != nil && !b.Relative {
			bm := st.bonePosed(o.Parent, b)
			bm[12] += bm[4] * b.Length
			bm[13] += bm[5] * b.Length
			bm[14] += bm[6] * b.Length
			pw = pw.Mul(bm)
		}
	}
	return pw.Mul(m)
}

// bonePosed is bone b's posed matrix in armature object o's space at the state, as it inherits its parent's.
func (st *State) bonePosed(o *Object, b *Bone) Mat4 {
	parent := Identity()
	if b.Parent != nil {
		parent = st.bonePosed(o, b.Parent)
	}
	basis := Identity()
	if t, ok := st.Objects[o].Pose[b.Name]; ok {
		basis = t.Matrix()
	}
	return b.PoseMatrix(parent, basis)
}

// rotationOf returns the rotation of m with its scale divided out.
func rotationOf(m Mat4) rot3 {
	var r rot3
	for c := range 3 {
		n := math.Sqrt(sq(m[c*4]) + sq(m[c*4+1]) + sq(m[c*4+2]))
		if n == 0 {
			n = 1
		}
		for k := range 3 {
			r[c*3+k] = m[c*4+k] / n
		}
	}
	if det3(r) < 0 {
		for k := range r {
			r[k] = -r[k]
		}
	}
	return r
}

func det3(r rot3) float64 {
	return r[0]*(r[4]*r[8]-r[7]*r[5]) - r[3]*(r[1]*r[8]-r[7]*r[2]) + r[6]*(r[1]*r[5]-r[4]*r[2])
}

// matQuat returns rotation r as a quaternion (w, x, y, z) with w not negative.
func matQuat(r rot3) [4]float64 {
	// r is column-major: element (row i, column j) is r[j*3+i].
	m := func(i, j int) float64 { return r[j*3+i] }
	var q [4]float64
	tr := m(0, 0) + m(1, 1) + m(2, 2)
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = [4]float64{s / 4, (m(2, 1) - m(1, 2)) / s, (m(0, 2) - m(2, 0)) / s, (m(1, 0) - m(0, 1)) / s}
	case m(0, 0) > m(1, 1) && m(0, 0) > m(2, 2):
		s := math.Sqrt(1+m(0, 0)-m(1, 1)-m(2, 2)) * 2
		q = [4]float64{(m(2, 1) - m(1, 2)) / s, s / 4, (m(0, 1) + m(1, 0)) / s, (m(0, 2) + m(2, 0)) / s}
	case m(1, 1) > m(2, 2):
		s := math.Sqrt(1+m(1, 1)-m(0, 0)-m(2, 2)) * 2
		q = [4]float64{(m(0, 2) - m(2, 0)) / s, (m(0, 1) + m(1, 0)) / s, s / 4, (m(1, 2) + m(2, 1)) / s}
	default:
		s := math.Sqrt(1+m(2, 2)-m(0, 0)-m(1, 1)) * 2
		q = [4]float64{(m(1, 0) - m(0, 1)) / s, (m(0, 2) + m(2, 0)) / s, (m(1, 2) + m(2, 1)) / s, s / 4}
	}
	if q[0] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	return q
}

// matEuler returns rotation r as Euler angles applied in rotation mode order (1 to 6).
func matEuler(r rot3, order int) [3]float64 {
	if order < 1 || order > 6 {
		order = 1
	}
	ax := eulerOrders[order]
	i, j, k := ax[0], ax[1], ax[2]
	// The rotation is Rk Rj Ri; parity flips the signs for the orders that are not cyclic.
	sign := 1.0
	if (j-i+3)%3 != 1 {
		sign = -1
	}
	m := func(row, col int) float64 { return r[col*3+row] }
	var e [3]float64
	e[j] = math.Asin(max(-1, min(1, -sign*m(k, i))))
	e[i] = math.Atan2(sign*m(k, j), m(k, k))
	e[k] = math.Atan2(sign*m(j, i), m(i, i))
	return e
}

// channel reads Transform Channel t's channel from m: a location, a rotation in the target's own or the variable's rotation mode, a scale, the average scale or a W rotation.
func channel(m Mat4, t DriverTarget, ownMode int) float64 {
	ch := t.Channel
	switch {
	case ch < chanRotX:
		return m[12+ch]
	case ch >= chanScaleX && ch < chanScaleAvg:
		c := ch - chanScaleX
		s := math.Sqrt(sq(m[c*4]) + sq(m[c*4+1]) + sq(m[c*4+2]))
		return s
	case ch == chanScaleAvg:
		r := rot3{m[0], m[1], m[2], m[4], m[5], m[6], m[8], m[9], m[10]}
		return math.Cbrt(det3(r))
	}
	r := rotationOf(m)
	mode := t.RotMode
	if mode == rotModeAuto {
		mode = ownMode
		if mode < 1 || mode > 6 {
			mode = rotModeQuaternion
		}
	}
	axis := ch - chanRotX
	switch {
	case mode >= 1 && mode <= 6:
		if ch == chanRotW {
			return 0
		}
		return matEuler(r, mode)[axis]
	case mode == rotModeQuaternion:
		q := matQuat(r)
		if ch == chanRotW {
			return q[0]
		}
		return q[1+axis]
	}
	// Swing and twist about one axis: the twist is the rotation about that axis, the swing what is left.
	tw := mode - rotModeSwingX
	q := matQuat(r)
	twist := [4]float64{q[0], 0, 0, 0}
	twist[1+tw] = q[1+tw]
	if n := math.Hypot(twist[0], twist[1+tw]); n > 0 {
		twist[0], twist[1+tw] = twist[0]/n, twist[1+tw]/n
	} else {
		twist[0] = 1
	}
	// swing = q * conj(twist)
	c := [4]float64{twist[0], -twist[1], -twist[2], -twist[3]}
	swing := [4]float64{
		q[0]*c[0] - q[1]*c[1] - q[2]*c[2] - q[3]*c[3],
		q[0]*c[1] + q[1]*c[0] + q[2]*c[3] - q[3]*c[2],
		q[0]*c[2] - q[1]*c[3] + q[2]*c[0] + q[3]*c[1],
		q[0]*c[3] + q[1]*c[2] - q[2]*c[1] + q[3]*c[0],
	}
	switch {
	case ch == chanRotW:
		return 2 * math.Acos(max(-1, min(1, swing[0])))
	case axis == tw:
		return 2 * math.Atan2(twist[1+tw], twist[0])
	}
	return 2 * math.Asin(max(-1, min(1, swing[1+axis])))
}
