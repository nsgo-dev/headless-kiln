package gn

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Geometry Nodes modifier: its node group run on the object's geometry with the inputs the modifier sets, each a value or, for a field input set to read an attribute, that attribute; the group's first geometry output is the result, and each of its field outputs with an attribute name set on the modifier is stored on that geometry as an attribute on the output's domain.

// ID property types, as files saved from Blender store them.
const (
	idpString = 0
	idpInt    = 1
	idpFloat  = 2
	idpArray  = 5
	idpGroup  = 6
	idpID     = 7
	idpDouble = 8
	idpBool   = 10
)

// idProp is one ID property of the modifier's settings.
type idProp struct {
	typ    int64
	nums   []float64
	str    string
	id     blend.Value
	isBool bool
	// ints says the property holds whole numbers: an integer or boolean, or an array of them.
	ints bool
}

// readIDProps reads the properties of ID property group g by name.
func readIDProps(g blend.Value) map[string]idProp {
	out := map[string]idProp{}
	if !g.Valid() || g.Int("type") != idpGroup {
		return out
	}
	f := g.File()
	for _, p := range g.Sub("data").List("group") {
		d := p.Sub("data")
		val, val2 := uint32(d.Int("val")), uint32(d.Int("val2"))
		ip := idProp{typ: p.Int("type")}
		switch ip.typ {
		case idpInt, idpBool:
			ip.nums = []float64{float64(int32(val))}
			ip.isBool, ip.ints = ip.typ == idpBool, true
		case idpFloat:
			ip.nums = []float64{float64(math.Float32frombits(val))}
		case idpDouble:
			bits := uint64(val) | uint64(val2)<<32
			if f.Order == binary.BigEndian {
				bits = uint64(val2) | uint64(val)<<32
			}
			ip.nums = []float64{math.Float64frombits(bits)}
		case idpString:
			if b := d.Deref("pointer"); b != nil {
				ip.str = cstr(b.Data)
			}
		case idpID:
			ip.id = d.Get("pointer")
		case idpArray:
			b := d.Deref("pointer")
			n := int(p.Int("len"))
			if b == nil {
				break
			}
			switch p.Int("subtype") {
			case idpFloat:
				for _, x := range f.Float32s(b) {
					ip.nums = append(ip.nums, float64(x))
				}
			case idpInt, idpBool:
				ip.ints = true
				for _, x := range f.Int32s(b) {
					ip.nums = append(ip.nums, float64(x))
				}
			case idpDouble:
				for i := 0; i+8 <= len(b.Data); i += 8 {
					ip.nums = append(ip.nums, math.Float64frombits(f.Order.Uint64(b.Data[i:])))
				}
			}
			if len(ip.nums) > n {
				ip.nums = ip.nums[:n]
			}
		default:
			continue
		}
		out[p.String("name")] = ip
	}
	return out
}

// HasInput reports whether the settings of Geometry Nodes modifier md hold the number ID property id, such as Socket_2, that an input of its node group is saved in and an action or driver can set (blend.Modifier.Inputs).
func HasInput(md blend.Modifier, id string) bool {
	p, ok := readIDProps(md.Value.Sub("settings").Get("properties"))[id]
	return ok && len(p.nums) > 0
}

// animatedInput is the value an action or driver setting the number ID property p to v gives it: v truncated toward zero for whole numbers, and for a boolean on when v is 1 or more, as Blender sets an animated property.
func animatedInput(p idProp, v float64) float64 {
	switch {
	case p.isBool && v >= 1:
		return 1
	case p.isBool:
		return 0
	case p.ints:
		return math.Trunc(v)
	}
	return v
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// propValue converts a modifier property to a value of the interface socket's type, false when it does not hold one.
func propValue(p idProp, is *IfaceSocket) (Value, bool) {
	num := func(i int) float64 {
		if i < len(p.nums) {
			return p.nums[i]
		}
		return 0
	}
	t := is.Type
	switch {
	case t.IsID():
		if p.typ != idpID {
			return Value{}, false
		}
		return Value{Type: t, ID: p.id}, true
	case t == TString:
		if p.typ != idpString {
			return Value{}, false
		}
		return FieldValue(Single(StringValue(p.str))), true
	case len(p.nums) == 0:
		return Value{}, false
	}
	var a *Array
	switch t {
	case TFloat:
		a = FloatValue(float32(num(0)))
	case TInt:
		a = IntValue(int32(num(0)))
	case TBool:
		a = BoolValue(num(0) != 0)
	case TMenu:
		a = MenuValue(int32(num(0)))
	case TVector:
		a = VecValue(Vec3{X: float32(num(0)), Y: float32(num(1)), Z: float32(num(2))})
	case TColor:
		a = ColorValue(Col{R: float32(num(0)), G: float32(num(1)), B: float32(num(2)), A: float32(num(3))})
	case TRotation:
		a = QuatValue(EulerToQuat(Vec3{X: float32(num(0)), Y: float32(num(1)), Z: float32(num(2))}))
	case TIntVector:
		a = IVecValue(IVec3{int32(num(0)), int32(num(1)), int32(num(2))})
	default:
		return Value{}, false
	}
	return FieldValue(Single(a)), true
}

// ModifierInputs returns the inputs the modifier gives tree t, by identifier: geometry g for the first geometry input, and for the others the modifier's value, the one an action or driver sets at the frame where md.Inputs holds it, or the attribute a field input is set to read.
func ModifierInputs(t *Tree, md blend.Modifier, g *Geometry) map[string]Value {
	props := readIDProps(md.Value.Sub("settings").Get("properties"))
	for ch, v := range md.Inputs {
		p, ok := props[ch.Path]
		if !ok || ch.Index < 0 || ch.Index >= len(p.nums) {
			continue
		}
		p.nums = slices.Clone(p.nums)
		p.nums[ch.Index] = animatedInput(p, v)
		props[ch.Path] = p
	}
	in := map[string]Value{}
	geometry := false
	for _, is := range t.Inputs {
		switch {
		case is.Type == TGeometry:
			if !geometry {
				in[is.Identifier] = GeometryValue(g)
				geometry = true
			} else {
				in[is.Identifier] = GeometryValue(&Geometry{})
			}
			continue
		case is.Type.Data() && is.Type != TString && is.Type != TMenu && props[is.Identifier+"_use_attribute"].nums != nil && props[is.Identifier+"_use_attribute"].nums[0] != 0:
			name := props[is.Identifier+"_attribute_name"].str
			in[is.Identifier] = FieldValue(FromInput(is.Type, NamedInput{Name: name, Type: is.Type}))
			continue
		}
		if p, ok := props[is.Identifier]; ok {
			if v, ok := propValue(p, is); ok {
				in[is.Identifier] = v
				continue
			}
		}
		if is.DefaultInput != 0 {
			if mk := ImplicitFields[Implicit(is.DefaultInput)]; mk != nil {
				in[is.Identifier] = FieldValue(mk())
				continue
			}
		}
		in[is.Identifier] = ifaceDefault(is)
	}
	return in
}

// ModifierInput returns what the modifier's settings give input is, apart from animation: its value, with the numbers it is saved as, or the name of the attribute it is set to read; ok is false for an input the settings do not hold.
func ModifierInput(md blend.Modifier, is *IfaceSocket) (v Value, nums []float64, attribute string, ok bool) {
	props := readIDProps(md.Value.Sub("settings").Get("properties"))
	if use := props[is.Identifier+"_use_attribute"].nums; is.Type.Data() && is.Type != TString && is.Type != TMenu && len(use) > 0 && use[0] != 0 {
		return Value{}, nil, props[is.Identifier+"_attribute_name"].str, true
	}
	p, ok := props[is.Identifier]
	if !ok {
		return Value{}, nil, "", false
	}
	v, ok = propValue(p, is)
	return v, p.nums, "", ok
}

// OutputAttribute returns the name of the attribute the modifier stores output is as, "" for none.
func OutputAttribute(md blend.Modifier, is *IfaceSocket) string {
	return readIDProps(md.Value.Sub("settings").Get("properties"))[is.Identifier+"_attribute_name"].str
}

// ErrNoGeometry is returned for a modifier whose group has no Group Output node or no geometry output, which Blender evaluates to an empty mesh with a warning.
var ErrNoGeometry = errors.New("the node group has no geometry output, which Blender evaluates to an empty mesh")

// EvalModifier runs geometry nodes modifier md of object o on mesh m, and the instances and points an earlier one left on it, with the node types of env, returning the mesh it makes with its output attributes stored, carrying the instances and point clouds it makes and naming the curves it leaves out. A node kiln does not evaluate is an UnsupportedError.
func EvalModifier(env *Env, o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	if !md.Value.Get("node_group").Valid() {
		return m, nil
	}
	result, err := EvalModifierGeometry(env, o, m, md)
	if err != nil {
		return nil, err
	}
	e := *env
	e.Scene = md.Scene
	return toBlendGeometry(&e, result, m), nil
}

// EvalModifierGeometry is EvalModifier returning the geometry set the modifier makes.
func EvalModifierGeometry(env *Env, o *blend.Object, m *blend.Mesh, md blend.Modifier) (*Geometry, error) {
	group := md.Value.Get("node_group")
	if !group.Valid() {
		return FromBlendGeometry(m), nil
	}
	t, err := ReadTree(group)
	if err != nil {
		return nil, err
	}
	if t.Out == nil {
		return nil, ErrNoGeometry
	}
	e := *env
	e.Object = o
	e.Evaluate, e.Geometry = md.Evaluate, md.Geometry
	e.Open, e.Warn, e.Differs = md.Open, md.Warn, md.Differs
	if e.cache == nil {
		e.cache = map[any]any{}
	}
	if sc := md.Scene; sc != nil {
		e.Scene = sc
		e.Frame = sc.Frame
		if sc.FPS > 0 {
			e.Time = sc.Frame / sc.FPS
		}
	}
	if err := stepSimulations(&e, t, o, m, md); err != nil {
		return nil, err
	}
	outs, err := Evaluate(&e, t, ModifierInputs(t, md, FromBlendGeometry(m)))
	if err != nil {
		return nil, err
	}
	if md.Memo != nil && e.sim.before != nil {
		md.Memo[simKey{o, md.Name}] = e.sim
	}
	var result *Geometry
	for _, is := range t.Outputs {
		if is.Type == TGeometry {
			result = outs[is.Identifier].Geometry
			break
		}
	}
	if result == nil {
		return nil, ErrNoGeometry
	}
	result, err = StoreOutputs(result, t, outs, readIDProps(md.Value.Sub("settings").Get("properties")))
	if err != nil {
		return nil, err
	}
	return StripAnonymous(result), nil
}

// StoreOutputs returns g with each field output of tree t that the modifier names an attribute for stored on the output's domain of every component of g that has that domain, and of the geometry its instances reference.
func StoreOutputs(g *Geometry, t *Tree, outs map[string]Value, props map[string]idProp) (*Geometry, error) {
	g = g.Copy()
	if g.Instances != nil {
		in := g.Instances.Copy()
		in.References = slices.Clone(in.References)
		for i, r := range in.References {
			if r.Geometry == nil {
				continue
			}
			rg, err := StoreOutputs(r.Geometry, t, outs, props)
			if err != nil {
				return nil, err
			}
			in.References[i] = &Reference{Geometry: rg, Object: r.Object, Collection: r.Collection}
		}
		g.Instances = in
	}
	// Blender evaluates every output on the geometry as it was before storing any of them, then stores them domain by domain, points first.
	order := slices.Clone(t.Outputs)
	slices.SortStableFunc(order, func(a, b *IfaceSocket) int { return int(a.Domain) - int(b.Domain) })
	var mesh *Mesh
	var points *PointCloud
	var curves *Curves
	var inst *Instances
	var sets []func()
	eval := func(comp Component, attrs *Attributes, name string, d Domain, f *Field) error {
		a, err := NewContext(comp, d).EvalFull(f)
		if err != nil {
			return err
		}
		sets = append(sets, func() {
			attrs.Remove(name)
			attrs.Set(&Attribute{Name: name, Domain: d, DataType: DataTypeOf(f.Type), Data: a})
		})
		return nil
	}
	for _, is := range order {
		if !is.Type.Data() || is.Type == TString || is.Type == TMenu {
			continue
		}
		name := props[is.Identifier+"_attribute_name"].str
		v := outs[is.Identifier]
		if name == "" || v.Field == nil {
			continue
		}
		var err error
		if g.Mesh != nil && is.Domain <= Corner {
			if mesh == nil {
				mesh = g.Mesh.Copy()
			}
			err = eval(g.Mesh, &mesh.Attributes, name, is.Domain, v.Field)
		}
		if err == nil && g.Points != nil && is.Domain == Point {
			if points == nil {
				points = g.Points.Copy()
			}
			err = eval(g.Points, &points.Attributes, name, is.Domain, v.Field)
		}
		if err == nil && g.Curves != nil && (is.Domain == Point || is.Domain == Curve) {
			if curves == nil {
				curves = g.Curves.Copy()
			}
			err = eval(g.Curves, &curves.Attributes, name, is.Domain, v.Field)
		}
		if err == nil && g.Instances != nil && is.Domain == Instance {
			if inst == nil {
				inst = g.Instances.Copy()
			}
			err = eval(g.Instances, &inst.Attributes, name, is.Domain, v.Field)
		}
		if err != nil {
			return nil, fmt.Errorf("the output %s: %w", is.Name, err)
		}
	}
	for _, set := range sets {
		set()
	}
	if mesh != nil {
		g.Mesh = mesh
	}
	if points != nil {
		g.Points = points
	}
	if curves != nil {
		g.Curves = curves
	}
	if inst != nil {
		g.Instances = inst
	}
	return g, nil
}

// stepSimulations reads the modifier's bakes into env and, when the tree has a simulation zone without baked frames, evaluates the tree at every frame from the scene's start up to env's frame, so its zones reach env's frame one step at a time. A modifier that kept its state at an earlier frame (blend.Modifier.Keep) goes on from there.
func stepSimulations(env *Env, t *Tree, o *blend.Object, m *blend.Mesh, md blend.Modifier) error {
	env.sim = &simRun{states: map[string]*simState{}, bakes: readBakes(o, md)}
	if m != nil {
		env.sim.mats = m.Materials
	}
	start, _, fps := env.simRange()
	if env.Scene == nil {
		return nil
	}
	start, ok := stepsFrom(t, env.sim.bakes, start)
	if !ok {
		return nil
	}
	if run, ok := md.Memo[simKey{o, md.Name}].(*simRun); ok {
		switch {
		case run.frame < env.Frame:
			env.sim.states, start = maps.Clone(run.states), int(run.frame)+1
		case run.frame == env.Frame:
			env.sim.states, start = maps.Clone(run.before), int(run.frame)
		}
	}
	if n := env.Frame - float64(start); n > MaxSteps {
		return fmt.Errorf("a simulation without a bake steps %.0f frames to frame %g, and kiln steps at most %d", n, env.Frame, MaxSteps)
	}
	for k := start; float64(k) < env.Frame; k++ {
		e := *env
		e.Frame, e.Time = float64(k), float64(k)/fps
		if _, err := Evaluate(&e, t, ModifierInputs(t, md, FromBlendGeometry(m))); err != nil {
			return err
		}
	}
	if md.Keep && env.Frame == math.Trunc(env.Frame) {
		env.sim.frame, env.sim.before = env.Frame, maps.Clone(env.sim.states)
	}
	return nil
}
