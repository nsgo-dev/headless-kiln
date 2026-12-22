package gn

import "fmt"

// Fields, as Blender's geometry nodes have them: a value that is either a single value or a function of the element it is evaluated for. A field is not evaluated where it is made but where a node that takes geometry evaluates it on one of the geometry's domains (a Context), so the same field gives each element of each domain its own value, inputs such as the position or the index of the element reading the geometry there. Function nodes combine fields into new ones lazily; when all of a function's inputs are single values its outputs are computed at once and are single values too.

// Field is a socket value of a data type (Type.Data): a single value, a field input read from the geometry it is evaluated on, or one output of a function of other fields.
type Field struct {
	Type   Type
	single *Array
	input  Input
	op     *op
	out    int
}

// Input is a field input: a value read from the geometry the field is evaluated on, such as the position or the index. Eval returns its values on the context's domain, one per element.
type Input interface {
	Eval(c *Context) (*Array, error)
}

// Single returns the field that is the single value a.
func Single(a *Array) *Field { return &Field{Type: a.Type, single: a} }

// FromInput returns the field of type t that input gives.
func FromInput(t Type, in Input) *Field { return &Field{Type: t, input: in} }

// IsSingle reports whether the field is a single value, which Value returns.
func (f *Field) IsSingle() bool { return f.single != nil }

// Value returns the field's single value, nil for a field that varies.
func (f *Field) Value() *Array { return f.single }

// op is a function of fields that gives one or more fields, each element of its outputs computed from the same element of its inputs.
type op struct {
	name   string
	inputs []*Field
	outs   []Type
	fn     func(c *Call, i int)
}

// Call is one evaluation of a function: In(k) holds input k's values, each n long or a single value, and Out(k) output k's, n long.
type Call struct {
	in  []*Array
	out []*Array
}

func (c *Call) In(k int) *Array  { return c.in[k] }
func (c *Call) Out(k int) *Array { return c.out[k] }

// Shorthands for reading input k and setting output k at element i.

func (c *Call) Float(k, i int) float32 { return c.in[k].Float(i) }
func (c *Call) Int(k, i int) int32     { return c.in[k].Int(i) }
func (c *Call) Bool(k, i int) bool     { return c.in[k].Bool(i) }
func (c *Call) Vec(k, i int) Vec3      { return c.in[k].Vec(i) }
func (c *Call) Color(k, i int) Col     { return c.in[k].Color(i) }
func (c *Call) Quat(k, i int) Quat     { return c.in[k].Quat(i) }
func (c *Call) Mat(k, i int) Mat4      { return c.in[k].Mat(i) }
func (c *Call) IVec(k, i int) IVec3    { return c.in[k].IVec(i) }
func (c *Call) Str(k, i int) string    { return c.in[k].Str(i) }

// Function returns the outputs of function fn of the inputs, of types outs, named name in errors. Every input must already have the type the function reads. When every input is a single value the function runs once and its outputs are single values.
func Function(name string, inputs []*Field, outs []Type, fn func(c *Call, i int)) []*Field {
	o := &op{name: name, inputs: inputs, outs: outs, fn: fn}
	single := true
	for _, in := range inputs {
		single = single && in.IsSingle()
	}
	res := make([]*Field, len(outs))
	if single {
		c := &Call{}
		for _, in := range inputs {
			c.in = append(c.in, in.single)
		}
		for _, t := range outs {
			c.out = append(c.out, NewArray(t, 1))
		}
		fn(c, 0)
		for k := range outs {
			res[k] = Single(c.out[k])
		}
		return res
	}
	for k, t := range outs {
		res[k] = &Field{Type: t, op: o, out: k}
	}
	return res
}

// Map is Function for one output.
func Map(name string, inputs []*Field, out Type, fn func(c *Call, i int)) *Field {
	return Function(name, inputs, []Type{out}, fn)[0]
}

// Context is where fields are evaluated: N elements of one domain of a geometry component, or one element of no geometry, where field inputs take their default values. It keeps each field's values once evaluated, so a field used twice is evaluated once.
type Context struct {
	Comp   Component
	Domain Domain
	N      int
	cache  map[any]*Array
}

// NewContext returns the context of domain d of component comp, nil comp for one element of no geometry.
func NewContext(comp Component, d Domain) *Context {
	n := 1
	if comp != nil {
		n = comp.Size(d)
	}
	return &Context{Comp: comp, Domain: d, N: n, cache: map[any]*Array{}}
}

// Eval returns the field's values on the context: N of them, or one for a single value.
func (c *Context) Eval(f *Field) (*Array, error) {
	switch {
	case f.single != nil:
		return f.single, nil
	case f.input != nil:
		if a, ok := c.cache[f]; ok {
			return a, nil
		}
		a, err := f.input.Eval(c)
		if err != nil {
			return nil, err
		}
		if a.Type != f.Type {
			return nil, fmt.Errorf("a field input gave %s values for a %s field", a.Type, f.Type)
		}
		c.cache[f] = a
		return a, nil
	}
	return c.evalOp(f.op, f.out)
}

func (c *Context) evalOp(o *op, k int) (*Array, error) {
	key := struct {
		o *op
		k int
	}{o, k}
	if a, ok := c.cache[key]; ok {
		return a, nil
	}
	call := &Call{}
	n := 1
	for _, in := range o.inputs {
		a, err := c.Eval(in)
		if err != nil {
			return nil, err
		}
		call.in = append(call.in, a)
		n = max(n, a.Len())
	}
	if n > 1 && n != c.N {
		return nil, fmt.Errorf("%s: an input has %d values on a domain of %d", o.name, n, c.N)
	}
	for _, t := range o.outs {
		call.out = append(call.out, NewArray(t, c.N))
	}
	for i := range c.N {
		o.fn(call, i)
	}
	for j := range o.outs {
		c.cache[struct {
			o *op
			k int
		}{o, j}] = call.out[j]
	}
	return call.out[k], nil
}

// EvalFull is Eval with every element given its own value, a single value repeated N times.
func (c *Context) EvalFull(f *Field) (*Array, error) {
	a, err := c.Eval(f)
	if err != nil {
		return nil, err
	}
	return a.Expand(c.N), nil
}

// On returns the context of domain d of the same component, sharing nothing with c.
func (c *Context) On(d Domain) *Context { return NewContext(c.Comp, d) }
