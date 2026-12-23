package gn

// Lists through function nodes. A list linked to a field input reads, on the context it is evaluated on, item i of the list at element i, wrapping around a shorter list and reading zero from an empty one; a node that reads a list this way gives lists from its field outputs, as long as the longest list it read, each item the field evaluated on a context of no geometry with one element per item. This is how files saved from Blender 5.2 evaluate math on lists.

// listInput is a list read as a field.
type listInput struct{ a *Array }

func (l listInput) Eval(c *Context) (*Array, error) {
	n := l.a.Len()
	out := NewArray(l.a.Type, c.N)
	if n == 0 {
		return out, nil
	}
	for i := range c.N {
		out.Copy(i, l.a, i%n)
	}
	return out, nil
}

// listField reads list a as a field, making the node's field outputs lists.
func (x *Exec) listField(a *Array) *Field {
	x.lists = true
	x.listN = max(x.listN, a.Len())
	return FromInput(a.Type, listInput{a})
}

// listOutputs evaluates each field output of a node that read a list on a list context of the longest list's length, turning it into a list.
func (x *Exec) listOutputs() error {
	c := ListContext(x.listN)
	for s, v := range x.outs {
		if v.Field == nil || !v.Type.Data() {
			continue
		}
		a, err := c.EvalFull(v.Field)
		if err != nil {
			return err
		}
		x.outs[s] = ListValue(a)
	}
	return nil
}

// ListContext is the context fields are evaluated on to make a list of n items: n elements of no geometry, whose index is the item's.
func ListContext(n int) *Context {
	return &Context{N: n, cache: map[any]*Array{}}
}
