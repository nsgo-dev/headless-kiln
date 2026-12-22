package gnfunc

import (
	"fmt"
	"math"

	bf "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Random Value and Hash Value, through the Jenkins lookup3 hashes of blendfunc. How each combines its ID, seed and value was found by matching the values Blender 5.2 evaluates (testdata/gen/make_func_fixtures.py), not from its source: a float is hash(seed, ID) mapped to [0, 1]; a vector component k is hash(seed, ID, k); an integer is the lower bound plus hash(ID, seed) modulo the range's size; a boolean is whether hash(ID, seed) mapped to [0, 1] is at most the probability. Hash Value hashes the value's bits (a vector's three components together, a colour's or rotation's four, a matrix's columns of four and then the four column hashes, a string by h = 37 h + byte) and then that hash with the seed.

func randomNodes() gn.Registry {
	return gn.Registry{
		"FunctionNodeRandomValue": {Exec: randomValue, Implicit: map[string]gn.Implicit{"ID": gn.ImplicitIDOrIndex}},
		"FunctionNodeHashValue":   {Exec: hashValue},
	}
}

// unit maps a hash to [0, 1] in float32.
func unit(h uint32) float32 { return float32(h) / float32(0xFFFFFFFF) }

func randomValue(x *gn.Exec) error {
	dt, ok := gn.DataTypeStored(x.Storage().Int("data_type"))
	if !ok {
		return fmt.Errorf("its data type %d is not known", x.Storage().Int("data_type"))
	}
	id, err := x.Field("ID", gn.TInt)
	if err != nil {
		return err
	}
	seed, err := x.Field("Seed", gn.TInt)
	if err != nil {
		return err
	}
	t := dt.Type()
	switch t {
	case gn.TFloat:
		mm, err := ins(x, gn.TFloat, "Min", "Max")
		if err != nil {
			return err
		}
		set(x, "Value", gn.Map(name(x), []*gn.Field{id, seed, mm[0], mm[1]}, gn.TFloat, func(c *gn.Call, i int) {
			r := unit(bf.HashUint2(uint32(c.Int(1, i)), uint32(c.Int(0, i))))
			lo, hi := c.Float(2, i), c.Float(3, i)
			c.Out(0).SetFloat(i, lo+r*(hi-lo))
		}))
	case gn.TVector:
		mm, err := ins(x, gn.TVector, "Min", "Max")
		if err != nil {
			return err
		}
		set(x, "Value", gn.Map(name(x), []*gn.Field{id, seed, mm[0], mm[1]}, gn.TVector, func(c *gn.Call, i int) {
			s, d := uint32(c.Int(1, i)), uint32(c.Int(0, i))
			lo, hi := c.Vec(2, i), c.Vec(3, i)
			r := vec3{X: unit(bf.HashUint3(s, d, 0)), Y: unit(bf.HashUint3(s, d, 1)), Z: unit(bf.HashUint3(s, d, 2))}
			c.Out(0).SetVec(i, vec3{X: lo.X + r.X*(hi.X-lo.X), Y: lo.Y + r.Y*(hi.Y-lo.Y), Z: lo.Z + r.Z*(hi.Z-lo.Z)})
		}))
	case gn.TInt:
		mm, err := ins(x, gn.TInt, "Min", "Max")
		if err != nil {
			return err
		}
		set(x, "Value", gn.Map(name(x), []*gn.Field{id, seed, mm[0], mm[1]}, gn.TInt, func(c *gn.Call, i int) {
			h := bf.HashUint2(uint32(c.Int(0, i)), uint32(c.Int(1, i)))
			lo, hi := min(c.Int(2, i), c.Int(3, i)), max(c.Int(2, i), c.Int(3, i))
			size := uint32(int64(hi) - int64(lo) + 1)
			if size != 0 {
				h %= size
			}
			c.Out(0).SetInt(i, lo+int32(h))
		}))
	case gn.TBool:
		p, err := x.Field("Probability", gn.TFloat)
		if err != nil {
			return err
		}
		set(x, "Value", gn.Map(name(x), []*gn.Field{id, seed, p}, gn.TBool, func(c *gn.Call, i int) {
			c.Out(0).SetBool(i, unit(bf.HashUint2(uint32(c.Int(0, i)), uint32(c.Int(1, i)))) <= c.Float(2, i))
		}))
	default:
		return fmt.Errorf("its data type %s is not known", dt.Name())
	}
	return nil
}

func hashValue(x *gn.Exec) error {
	t := gn.Type(x.Prop("custom1"))
	v, err := x.Field("Value", t)
	if err != nil {
		return err
	}
	seed, err := x.Field("Seed", gn.TInt)
	if err != nil {
		return err
	}
	var key func(c *gn.Call, i int) uint32
	fb := math.Float32bits
	switch t {
	case gn.TInt:
		key = func(c *gn.Call, i int) uint32 { return bf.HashUint(uint32(c.Int(0, i))) }
	case gn.TFloat:
		key = func(c *gn.Call, i int) uint32 { return bf.HashUint(fb(c.Float(0, i))) }
	case gn.TVector:
		key = func(c *gn.Call, i int) uint32 { p := c.Vec(0, i); return bf.HashUint3(fb(p.X), fb(p.Y), fb(p.Z)) }
	case gn.TColor:
		key = func(c *gn.Call, i int) uint32 {
			p := c.Color(0, i)
			return bf.HashUint4(fb(p.R), fb(p.G), fb(p.B), fb(p.A))
		}
	case gn.TRotation:
		key = func(c *gn.Call, i int) uint32 {
			q := c.Quat(0, i)
			return bf.HashUint4(fb(q[0]), fb(q[1]), fb(q[2]), fb(q[3]))
		}
	case gn.TMatrix:
		key = func(c *gn.Call, i int) uint32 {
			m := c.Mat(0, i)
			var cols [4]uint32
			for k := range 4 {
				cols[k] = bf.HashUint4(fb(m[k*4]), fb(m[k*4+1]), fb(m[k*4+2]), fb(m[k*4+3]))
			}
			return bf.HashUint4(cols[0], cols[1], cols[2], cols[3])
		}
	case gn.TString:
		key = func(c *gn.Call, i int) uint32 {
			var h uint32
			for _, b := range []byte(c.Str(0, i)) {
				h = h*37 + uint32(b)
			}
			return h
		}
	default:
		return fmt.Errorf("it hashes a %s, which kiln does not evaluate", t)
	}
	set(x, "Hash", gn.Map(name(x), []*gn.Field{v, seed}, gn.TInt, func(c *gn.Call, i int) {
		c.Out(0).SetInt(i, int32(bf.HashUint2(key(c, i), uint32(c.Int(1, i)))))
	}))
	return nil
}
