package usdread

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// alwaysInline reports whether a rep holds values of type t in its payload whatever their value: the ones of four bytes or fewer and the indices of strings, tokens and asset paths.
func alwaysInline(t crateType) bool {
	switch t {
	case ctBool, ctUChar, ctInt, ctUInt, ctHalf, ctFloat, ctVec2h, ctString, ctToken, ctAsset, ctSpecifier, ctPermission, ctVariability:
		return true
	}
	return false
}

func num(v float64) Value { return Value{Kind: KindNumber, Num: v} }

func text(s string) Value { return Value{Kind: KindString, Str: s} }

func (c *crate) asset(s string) Value {
	return Value{Kind: KindAsset, Str: s, Asset: resolveAsset(c.dir, s)}
}

// scalar reads one number of type t from b.
func scalar(t crateType, b []byte) float64 {
	switch t {
	case ctBool, ctUChar:
		return float64(b[0])
	case ctInt:
		return float64(int32(binary.LittleEndian.Uint32(b)))
	case ctUInt:
		return float64(binary.LittleEndian.Uint32(b))
	case ctInt64:
		return float64(int64(binary.LittleEndian.Uint64(b)))
	case ctUInt64:
		return float64(binary.LittleEndian.Uint64(b))
	case ctHalf:
		return halfToFloat(binary.LittleEndian.Uint16(b))
	case ctFloat:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b))
}

// inline decodes a value held in the low 32 bits of a rep's payload.
func (c *crate) inline(t crateType, x uint32) (Value, error) {
	b := binary.LittleEndian.AppendUint32(nil, x)
	switch t {
	case ctString:
		s, err := c.str(x)
		return text(s), err
	case ctToken:
		s, err := c.token(x)
		return text(s), err
	case ctAsset:
		s, err := c.token(x)
		return c.asset(s), err
	case ctSpecifier, ctPermission, ctVariability:
		return num(float64(x)), nil
	case ctValueBlock:
		return Value{Kind: KindToken, Str: "None"}, nil
	case ctDictionary:
		return Value{Kind: KindDict, Dict: map[string]Value{}}, nil
	case ctVec2h:
		return Value{Kind: KindTuple, Width: 2, Nums: []float64{scalar(ctHalf, b), scalar(ctHalf, b[2:])}}, nil
	case ctInt64:
		return num(float64(int32(x))), nil
	case ctUInt64:
		return num(float64(x)), nil
	case ctDouble, ctTimeCode:
		return num(float64(math.Float32frombits(x))), nil
	}
	n, ok := crateNumeric(t)
	switch {
	case !ok || n.quat:
		return Value{}, nil
	case n.width == 1:
		return num(scalar(n.scalar, b)), nil
	case t >= ctMatrix2d && t <= ctMatrix4d:
		// The diagonal, each entry a signed byte.
		side := int(t-ctMatrix2d) + 2
		m := make([]float64, n.width)
		for i := range side {
			m[i*side+i] = float64(int8(b[i]))
		}
		return Value{Kind: KindTuple, Width: n.width, Nums: m}, nil
	}
	v := make([]float64, n.width)
	for i := range v {
		v[i] = float64(int8(b[i]))
	}
	return Value{Kind: KindTuple, Width: n.width, Nums: v}, nil
}

// value decodes what rep stands for. A value of a type the reader has no use for, such as a spline or an array edit, is a Value of KindNone.
func (c *crate) value(rep uint64) (Value, error) {
	t, payload := crateType(rep>>48), rep&repPayload
	array := rep&repArray != 0
	if !array && (rep&repInlined != 0 || alwaysInline(t)) {
		return c.inline(t, uint32(payload))
	}
	if rep&repArrayEdit != 0 {
		return Value{}, nil
	}
	if array && payload == 0 {
		return Value{Kind: KindList}, nil
	}
	if v := c.values[rep]; v != nil {
		return *v, nil
	}
	if c.open[rep] || len(c.open) > maxNesting {
		return Value{}, errors.New("a value holds itself")
	}
	c.open[rep] = true
	defer delete(c.open, rep)
	r := &crateCursor{b: c.data}
	r.seek(payload)
	var v Value
	var err error
	if array {
		v, err = c.array(r, t, rep&repCompressed != 0)
	} else {
		v, err = c.single(r, t)
	}
	if err == nil {
		err = r.err
	}
	if err == nil {
		err = c.spend(crateValueCost)
	}
	if err != nil {
		return Value{}, err
	}
	c.values[rep] = &v
	return v, nil
}

// numbers reads n elements of num's numbers each, a quaternion's real part moved first, as the text format has it.
func (c *crate) numbers(r *crateCursor, n int, nm crateNumbers) ([]float64, error) {
	if err := c.spend(8 * n * nm.width); err != nil {
		return nil, err
	}
	b := r.bytes(n * nm.width * nm.size)
	if r.err != nil {
		return nil, r.err
	}
	out := make([]float64, n*nm.width)
	for i := range out {
		out[i] = scalar(nm.scalar, b[i*nm.size:])
	}
	if nm.quat {
		for i := 0; i < len(out); i += 4 {
			out[i], out[i+1], out[i+2], out[i+3] = out[i+3], out[i], out[i+1], out[i+2]
		}
	}
	return out, nil
}

// array reads an array of t.
func (c *crate) array(r *crateCursor, t crateType, compressed bool) (Value, error) {
	if c.ver < crate050 {
		r.u32() // the rank, always 1
	}
	var size uint64
	if c.ver < crate070 {
		size = uint64(r.u32())
	} else {
		size = r.u64()
	}
	switch t {
	case ctString, ctToken, ctAsset:
		return c.texts(r, r.fits(size, 4), t)
	}
	nm, ok := crateNumeric(t)
	if !ok || r.err != nil {
		return Value{}, r.err
	}
	if size == 0 {
		return Value{Kind: KindList}, nil
	}
	v := Value{Kind: KindList, Width: nm.width}
	// Shorter arrays are marked compressed and stored as they are.
	const minCompressed = 16
	var err error
	isInt := nm.scalar == ctInt || nm.scalar == ctUInt || nm.scalar == ctInt64 || nm.scalar == ctUInt64
	isFloat := nm.scalar == ctHalf || nm.scalar == ctFloat || nm.scalar == ctDouble
	if !compressed || size < minCompressed || nm.width != 1 || !(isInt && c.ver >= crate050 || isFloat && c.ver >= crate060) {
		v.Nums, err = c.numbers(r, r.fits(size, nm.size*nm.width), nm)
		return v, err
	}
	if size > maxCount {
		return Value{}, errCrateBounds
	}
	n := int(size)
	alloc := func() error {
		if err := c.spend(8 * n); err != nil {
			return err
		}
		v.Nums = make([]float64, n)
		return nil
	}
	if isInt {
		unsigned := nm.scalar == ctUInt || nm.scalar == ctUInt64
		err = decodeInts(r.block(), n, nm.size, alloc, func(i int, x int64) {
			switch {
			case unsigned && nm.size == 4:
				v.Nums[i] = float64(uint32(x))
			case unsigned:
				v.Nums[i] = float64(uint64(x))
			default:
				v.Nums[i] = float64(x)
			}
		})
		return v, err
	}
	switch code := r.u8(); code {
	case 'i':
		// Whole numbers, stored as integers.
		err = decodeInts(r.block(), n, 4, alloc, func(i int, x int64) { v.Nums[i] = float64(x) })
	case 't':
		// Indices into a table of the values that occur.
		var lut []float64
		if lut, err = c.numbers(r, r.fits(uint64(r.u32()), nm.size), nm); err != nil {
			return Value{}, err
		}
		bad := false
		err = decodeInts(r.block(), n, 4, alloc, func(i int, x int64) {
			if x < 0 || x >= int64(len(lut)) {
				bad = true
				return
			}
			v.Nums[i] = lut[x]
		})
		if bad {
			err = errors.New("an array names values its lookup table does not have")
		}
	default:
		if r.err == nil {
			err = fmt.Errorf("an array is packed in an unknown way (%q)", code)
		}
	}
	return v, err
}

// texts reads n indices of strings, tokens or asset paths into a list.
func (c *crate) texts(r *crateCursor, n int, t crateType) (Value, error) {
	v := Value{Kind: KindList}
	if err := c.spend(n * crateValueCost); err != nil {
		return v, err
	}
	for range n {
		x := r.u32()
		if r.err != nil {
			return v, r.err
		}
		var s string
		var err error
		if t == ctToken {
			s, err = c.token(x)
		} else {
			s, err = c.str(x)
		}
		if err != nil {
			return v, err
		}
		it := text(s)
		if t == ctAsset {
			it = c.asset(s)
		}
		v.Items = append(v.Items, it)
	}
	return v, nil
}

// pathList reads n path indices into a list.
func (c *crate) pathList(r *crateCursor, n int) (Value, error) {
	v := Value{Kind: KindList}
	if err := c.spend(n * crateValueCost); err != nil {
		return v, err
	}
	for range n {
		p, err := c.path(r.u32())
		if err != nil {
			return v, err
		}
		if p != "" {
			v.Items = append(v.Items, Value{Kind: KindPath, Str: p})
		}
	}
	return v, r.err
}

// arc reads a reference or payload: an asset with the prim path it targets, or the path alone inside its own layer. The layer offset, and a reference's custom data, are passed over.
func (c *crate) arc(r *crateCursor, payload bool) (Value, error) {
	asset, err := c.str(r.u32())
	if err == nil {
		err = r.err
	}
	if err != nil {
		return Value{}, err
	}
	target, err := c.path(r.u32())
	if err != nil {
		return Value{}, err
	}
	if !payload || c.ver >= crate080 {
		r.bytes(16)
	}
	if !payload {
		if _, err := c.dict(r); err != nil {
			return Value{}, err
		}
	}
	if asset == "" {
		return Value{Kind: KindPath, Str: target}, r.err
	}
	v := c.asset(asset)
	v.Target = target
	return v, r.err
}

// nested reads a value stored apart from the offset that leads to it, leaving r after its rep, and names its type.
func (c *crate) nested(r *crateCursor) (Value, error) {
	c.jump(r)
	rep := r.u64()
	if r.err != nil {
		return Value{}, r.err
	}
	v, err := c.value(rep)
	if v.Type = crateTypeNames[crateType(rep>>48)]; rep&repArray != 0 {
		v.Type += "[]"
	}
	return v, err
}

// jump moves r by the offset it holds, counted from the offset itself.
func (c *crate) jump(r *crateCursor) {
	at := r.pos
	off := int64(r.u64())
	if r.err != nil {
		return
	}
	if off < int64(-at) || off > int64(len(r.b)-at) {
		r.err = errCrateBounds
		return
	}
	r.pos = at + int(off)
}

func (c *crate) dict(r *crateCursor) (Value, error) {
	v := Value{Kind: KindDict, Dict: map[string]Value{}}
	n := r.count(12)
	if err := c.spend(n * crateValueCost); err != nil {
		return v, err
	}
	for range n {
		k, err := c.str(r.u32())
		if err == nil {
			err = r.err
		}
		if err != nil {
			return v, err
		}
		if v.Dict[k], err = c.nested(r); err != nil {
			return v, err
		}
	}
	return v, r.err
}

// listOp reads the lists of a list operation, each by list, and joins those that add items, strongest first; a list operation that only deletes or reorders is a Value of KindNone.
func (c *crate) listOp(r *crateCursor, list func() (Value, error)) (Value, error) {
	const (
		explicit = 1 << iota
		explicitItems
		addedItems
		deletedItems
		orderedItems
		prependedItems
		appendedItems
	)
	bits := r.u8()
	v := Value{Kind: KindList}
	if bits&explicit == 0 && bits&(addedItems|prependedItems|appendedItems) == 0 {
		v.Kind = KindNone
	}
	for _, l := range []struct {
		bit uint8
		op  string
	}{{explicitItems, ""}, {addedItems, "add"}, {prependedItems, "prepend"}, {appendedItems, "append"}, {deletedItems, "delete"}, {orderedItems, "reorder"}} {
		if bits&l.bit == 0 {
			continue
		}
		it, err := list()
		if err != nil {
			return v, err
		}
		if l.bit == deletedItems || l.bit == orderedItems || bits&explicit != 0 && l.bit != explicitItems {
			continue
		}
		if it.Nums != nil {
			v.Nums, v.Width = append(v.Nums[:len(v.Nums):len(v.Nums)], it.Nums...), 1
		}
		if l.bit == prependedItems {
			// Items added the old way are weaker than prepended ones.
			v.Items = append(it.Items, v.Items...)
		} else {
			v.Items = append(v.Items, it.Items...)
		}
		v.Op = l.op
	}
	return v, r.err
}

// single reads a value that is no array and not held in its rep.
func (c *crate) single(r *crateCursor, t crateType) (Value, error) {
	numbers := func(t crateType) func() (Value, error) {
		return func() (Value, error) {
			nm, _ := crateNumeric(t)
			ns, err := c.numbers(r, r.count(nm.size), nm)
			if len(ns) == 0 {
				return Value{Kind: KindList}, err
			}
			return Value{Kind: KindList, Nums: ns, Width: 1}, err
		}
	}
	texts := func(t crateType) func() (Value, error) {
		return func() (Value, error) { return c.texts(r, r.count(4), t) }
	}
	paths := func() (Value, error) { return c.pathList(r, r.count(4)) }
	arcs := func(payload bool) func() (Value, error) {
		return func() (Value, error) {
			v := Value{Kind: KindList}
			n := r.count(8)
			if err := c.spend(n * crateValueCost); err != nil {
				return v, err
			}
			for range n {
				a, err := c.arc(r, payload)
				if err != nil {
					return v, err
				}
				v.Items = append(v.Items, a)
			}
			return v, r.err
		}
	}
	switch t {
	case ctDictionary:
		return c.dict(r)
	case ctTokenListOp:
		return c.listOp(r, texts(ctToken))
	case ctStringListOp:
		return c.listOp(r, texts(ctString))
	case ctPathListOp:
		return c.listOp(r, paths)
	case ctReferenceListOp:
		return c.listOp(r, arcs(false))
	case ctPayloadListOp:
		return c.listOp(r, arcs(true))
	case ctIntListOp, ctInt64ListOp, ctUIntListOp, ctUInt64ListOp:
		return c.listOp(r, numbers(map[crateType]crateType{ctIntListOp: ctInt, ctInt64ListOp: ctInt64, ctUIntListOp: ctUInt, ctUInt64ListOp: ctUInt64}[t]))
	case ctPathVector:
		return paths()
	case ctTokenVector:
		return texts(ctToken)()
	case ctStringVector:
		return texts(ctString)()
	case ctDoubleVector:
		return numbers(ctDouble)()
	case ctPayload:
		return c.arc(r, true)
	case ctValue:
		return c.nested(r)
	case ctVariantSelections:
		v := Value{Kind: KindDict, Dict: map[string]Value{}}
		n := r.count(8)
		if err := c.spend(n * crateValueCost); err != nil {
			return v, err
		}
		for range n {
			k, err := c.str(r.u32())
			if err != nil {
				return v, err
			}
			s, err := c.str(r.u32())
			if err != nil {
				return v, err
			}
			it := text(s)
			it.Type = "string"
			v.Dict[k] = it
		}
		return v, r.err
	}
	nm, ok := crateNumeric(t)
	if !ok {
		return Value{}, nil
	}
	ns, err := c.numbers(r, 1, nm)
	if err != nil {
		return Value{}, err
	}
	if nm.width == 1 {
		return num(ns[0]), nil
	}
	return Value{Kind: KindTuple, Nums: ns, Width: nm.width}, nil
}

// samples reads the time samples rep stands for; with first set only the first sample is decoded and the others are left Values of KindNone, for attributes whose animation no one reads.
func (c *crate) samples(rep uint64, first bool) (*Value, error) {
	if rep&(repArray|repInlined) != 0 {
		return nil, nil
	}
	r := &crateCursor{b: c.data}
	r.seek(rep & repPayload)
	times, err := c.nested(r)
	if err != nil {
		return nil, err
	}
	c.jump(r)
	n := r.count(8)
	if r.err != nil {
		return nil, r.err
	}
	v := &Value{Kind: KindSamples, Times: times.Floats()}
	if n != len(v.Times) {
		return nil, fmt.Errorf("%d time samples at %d times", n, len(v.Times))
	}
	if err := c.spend(n * crateValueCost); err != nil {
		return nil, err
	}
	v.Items = make([]Value, n)
	for i := range v.Items {
		rep := r.u64()
		if i > 0 && first {
			break
		}
		if v.Items[i], err = c.value(rep); err != nil {
			return nil, err
		}
	}
	return v, r.err
}
