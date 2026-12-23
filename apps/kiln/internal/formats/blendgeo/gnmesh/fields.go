package gnmesh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The field nodes that read a field across a domain: Accumulate Field, Evaluate at Index, Evaluate on Domain, Field Average, Field Variance, Field Min & Max, Attribute Statistic and Sample Index. Each evaluates its fields on the node's domain of the component the result is evaluated on, and the result is interpolated to the context's domain.

// numeric is an element of a float, integer or vector array as float64 components.
func numeric(a *gn.Array, i int) []float64 {
	n := a.Type.Comps()
	out := make([]float64, n)
	switch a.Type {
	case gn.TInt, gn.TIntVector:
		for k := range n {
			out[k] = float64(a.I[i*n+k])
		}
	case gn.TBool:
		if a.B[i] {
			out[0] = 1
		}
	default:
		for k := range n {
			out[k] = float64(a.F[i*n+k])
		}
	}
	return out
}

// setNumeric sets element i of a to v, rounding to the nearest integer for integer arrays.
func setNumeric(a *gn.Array, i int, v []float64) {
	n := a.Type.Comps()
	switch a.Type {
	case gn.TInt, gn.TIntVector:
		for k := range n {
			a.I[i*n+k] = int32(math.Round(v[k]))
		}
	case gn.TBool:
		a.B[i] = v[0] != 0
	default:
		for k := range n {
			a.F[i*n+k] = float32(v[k])
		}
	}
}

// onDomainOf evaluates fields fs on domain d of the context's component, every element its own value; ok is false when the context has no component or the component no such domain.
func onDomainOf(c *gn.Context, d gn.Domain, fs ...*gn.Field) ([]*gn.Array, int, bool, error) {
	if c.Comp == nil {
		return nil, 0, false, nil
	}
	dc := c.On(d)
	if dc.N == 0 {
		return nil, 0, false, nil
	}
	out := make([]*gn.Array, len(fs))
	for k, f := range fs {
		a, err := dc.EvalFull(f)
		if err != nil {
			return nil, 0, false, err
		}
		out[k] = a
	}
	return out, dc.N, true, nil
}

// toContext interpolates a, on domain d, to the context's domain.
func toContext(c *gn.Context, a *gn.Array, d gn.Domain) (*gn.Array, error) {
	if c.Domain == d {
		return a, nil
	}
	return c.Comp.Adapt(a, d, c.Domain)
}

// domainField is a field input computed on domain d, from fields fs evaluated there, and interpolated to the context's domain; where there is no such domain it is the type's zero value.
func domainField(t gn.Type, d gn.Domain, fs []*gn.Field, fn func(in []*gn.Array, n int) *gn.Array) *gn.Field {
	return gn.FromInput(t, input{t: t, fn: func(c *gn.Context) (*gn.Array, error) {
		in, n, ok, err := onDomainOf(c, d, fs...)
		if err != nil || !ok {
			return gn.Zero(t), err
		}
		return toContext(c, fn(in, n), d)
	}})
}

// input is a field input computed by fn.
type input struct {
	t  gn.Type
	fn func(c *gn.Context) (*gn.Array, error)
}

func (in input) Eval(c *gn.Context) (*gn.Array, error) { return in.fn(c) }

// groupsOf returns the element indices of each group of ids, in order of first appearance, and each element's group.
func groupsOf(ids *gn.Array, n int) ([][]int, []int) {
	at := map[int32]int{}
	var groups [][]int
	of := make([]int, n)
	for i := range n {
		id := ids.Int(i)
		g, ok := at[id]
		if !ok {
			g = len(groups)
			at[id] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
		of[i] = g
	}
	return groups, of
}

func accumulateField(x *gn.Exec) error {
	d := gn.Domain(x.Storage().Int("domain"))
	t := x.Node.Out("Leading").Type
	fs, err := fields(x, []string{"Value", "Group Index"}, []gn.Type{t, gn.TInt})
	if err != nil {
		return err
	}
	// sums returns each element's leading or trailing sum, or its group's total.
	sums := func(kind int) func(in []*gn.Array, n int) *gn.Array {
		return func(in []*gn.Array, n int) *gn.Array {
			out := gn.NewArray(t, n)
			groups, _ := groupsOf(in[1], n)
			for _, g := range groups {
				if t == gn.TMatrix {
					acc := gn.Identity
					for _, i := range g {
						prev := acc
						acc = acc.Mul(in[0].Mat(i))
						switch kind {
						case 0:
							out.SetMat(i, acc)
						case 1:
							out.SetMat(i, prev)
						}
					}
					if kind == 2 {
						for _, i := range g {
							out.SetMat(i, acc)
						}
					}
					continue
				}
				acc := make([]float64, t.Comps())
				for _, i := range g {
					if kind == 1 {
						setNumeric(out, i, acc)
					}
					for k, v := range numeric(in[0], i) {
						acc[k] += v
					}
					if kind == 0 {
						setNumeric(out, i, acc)
					}
				}
				if kind == 2 {
					for _, i := range g {
						setNumeric(out, i, acc)
					}
				}
			}
			return out
		}
	}
	x.SetField("Leading", domainField(t, d, fs, sums(0)))
	x.SetField("Trailing", domainField(t, d, fs, sums(1)))
	x.SetField("Total", domainField(t, d, fs, sums(2)))
	return nil
}

// fields returns the node's inputs keys as fields of types ts.
func fields(x *gn.Exec, keys []string, ts []gn.Type) ([]*gn.Field, error) {
	out := make([]*gn.Field, len(keys))
	for k, key := range keys {
		f, err := x.Field(key, ts[k])
		if err != nil {
			return nil, err
		}
		out[k] = f
	}
	return out, nil
}

func fieldAtIndex(x *gn.Exec) error {
	d := gn.Domain(x.Prop("custom1"))
	t := x.Node.Out("Value").Type
	fs, err := fields(x, []string{"Value", "Index"}, []gn.Type{t, gn.TInt})
	if err != nil {
		return err
	}
	x.SetField("Value", gn.FromInput(t, input{t: t, fn: func(c *gn.Context) (*gn.Array, error) {
		in, n, ok, err := onDomainOf(c, d, fs[0])
		if err != nil || !ok {
			return gn.Zero(t), err
		}
		idx, err := c.Eval(fs[1])
		if err != nil {
			return nil, err
		}
		out := gn.NewArray(t, c.N)
		for i := range c.N {
			if j := int(idx.Int(i)); j >= 0 && j < n {
				out.Copy(i, in[0], j)
			}
		}
		return out, nil
	}}))
	return nil
}

func fieldOnDomain(x *gn.Exec) error {
	d := gn.Domain(x.Prop("custom1"))
	t := x.Node.Out("Value").Type
	f, err := x.Field("Value", t)
	if err != nil {
		return err
	}
	x.SetField("Value", domainField(t, d, []*gn.Field{f}, func(in []*gn.Array, _ int) *gn.Array { return in[0] }))
	return nil
}

// stats are a set of values' statistics, each component on its own: mean, median, minimum, maximum, sum and population variance.
type stats struct {
	mean, median, min, max, sum, variance []float64
}

func statsOf(vs [][]float64, comps int) stats {
	s := stats{mean: make([]float64, comps), median: make([]float64, comps), min: make([]float64, comps), max: make([]float64, comps), sum: make([]float64, comps), variance: make([]float64, comps)}
	if len(vs) == 0 {
		return s
	}
	col := make([]float64, len(vs))
	for k := range comps {
		for i, v := range vs {
			col[i] = v[k]
		}
		slices.Sort(col)
		var sum float64
		for _, v := range col {
			sum += v
		}
		n := float64(len(col))
		mean := sum / n
		var sq float64
		for _, v := range col {
			sq += (v - mean) * (v - mean)
		}
		s.sum[k], s.mean[k], s.variance[k] = sum, mean, sq/n
		s.min[k], s.max[k] = col[0], col[len(col)-1]
		if m := len(col) / 2; len(col)%2 == 1 {
			s.median[k] = col[m]
		} else {
			s.median[k] = (col[m-1] + col[m]) / 2
		}
	}
	return s
}

func sqrtAll(v []float64) []float64 {
	out := make([]float64, len(v))
	for k, x := range v {
		out[k] = math.Sqrt(x)
	}
	return out
}

// groupStats sets each output to the statistic pick gives of the element's group of the Value input, on the node's domain.
func groupStats(x *gn.Exec, outs map[string]func(s stats) []float64) error {
	d := gn.Domain(x.Prop("custom2"))
	t := x.Node.Out(firstKey(outs)).Type
	fs, err := fields(x, []string{"Value", "Group Index"}, []gn.Type{t, gn.TInt})
	if err != nil {
		return err
	}
	for out, pick := range outs {
		x.SetField(out, domainField(t, d, fs, func(in []*gn.Array, n int) *gn.Array {
			a := gn.NewArray(t, n)
			groups, _ := groupsOf(in[1], n)
			for _, g := range groups {
				vs := make([][]float64, len(g))
				for k, i := range g {
					vs[k] = numeric(in[0], i)
				}
				v := pick(statsOf(vs, t.Comps()))
				for _, i := range g {
					setNumeric(a, i, v)
				}
			}
			return a
		}))
	}
	return nil
}

func firstKey(m map[string]func(s stats) []float64) string {
	for k := range m {
		return k
	}
	return ""
}

func fieldAverage(x *gn.Exec) error {
	return groupStats(x, map[string]func(s stats) []float64{"Mean": func(s stats) []float64 { return s.mean }, "Median": func(s stats) []float64 { return s.median }})
}

func fieldVariance(x *gn.Exec) error {
	return groupStats(x, map[string]func(s stats) []float64{"Standard Deviation": func(s stats) []float64 { return sqrtAll(s.variance) }, "Variance": func(s stats) []float64 { return s.variance }})
}

func fieldMinAndMax(x *gn.Exec) error {
	return groupStats(x, map[string]func(s stats) []float64{"Min": func(s stats) []float64 { return s.min }, "Max": func(s stats) []float64 { return s.max }})
}

// attributeStatistic sets the statistics of the Attribute input over the selected elements of the node's domain of every component of the geometry that has it, all zero when none is selected.
func attributeStatistic(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	d := gn.Domain(x.Prop("custom2"))
	t := x.Node.Out("Mean").Type
	fs, err := fields(x, []string{"Selection", "Attribute"}, []gn.Type{gn.TBool, t})
	if err != nil {
		return err
	}
	var vs [][]float64
	for _, comp := range g.Components() {
		c := gn.NewContext(comp, d)
		if c.N == 0 {
			continue
		}
		sel, err := c.EvalFull(fs[0])
		if err != nil {
			return err
		}
		val, err := c.EvalFull(fs[1])
		if err != nil {
			return err
		}
		for i := range c.N {
			if sel.Bool(i) {
				vs = append(vs, numeric(val, i))
			}
		}
	}
	s := statsOf(vs, t.Comps())
	rng := make([]float64, len(s.max))
	for k := range rng {
		rng[k] = s.max[k] - s.min[k]
	}
	for out, v := range map[string][]float64{"Mean": s.mean, "Median": s.median, "Sum": s.sum, "Min": s.min, "Max": s.max, "Range": rng, "Standard Deviation": sqrtAll(s.variance), "Variance": s.variance} {
		a := gn.NewArray(t, 1)
		setNumeric(a, 0, v)
		x.SetField(out, gn.Single(a))
	}
	return nil
}

// sampleIndex evaluates the Value input on the node's domain of the first component of the geometry that has it, and reads the element of each Index, clamped to the elements or, unclamped, the zero value out of range.
func sampleIndex(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	st := x.Storage()
	d, clamp := gn.Domain(st.Int("domain")), st.Int("clamp") != 0
	t := x.Node.Out("Value").Type
	fs, err := fields(x, []string{"Value", "Index"}, []gn.Type{t, gn.TInt})
	if err != nil {
		return err
	}
	var vals *gn.Array
	for _, comp := range g.Components() {
		c := gn.NewContext(comp, d)
		if c.N == 0 {
			continue
		}
		if vals, err = c.EvalFull(fs[0]); err != nil {
			return err
		}
		break
	}
	x.SetField("Value", gn.FromInput(t, input{t: t, fn: func(c *gn.Context) (*gn.Array, error) {
		idx, err := c.Eval(fs[1])
		if err != nil {
			return nil, err
		}
		out := gn.NewArray(t, c.N)
		if vals == nil {
			return out, nil
		}
		n := vals.Len()
		for i := range c.N {
			j := int(idx.Int(i))
			if clamp {
				j = max(0, min(n-1, j))
			}
			if j >= 0 && j < n {
				out.Copy(i, vals, j)
			}
		}
		return out, nil
	}}))
	return nil
}
