package gltfvalidate

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// add reports an issue with the code's default severity and message, at a JSON pointer.
func (c *checker) add(code, pointer string, args ...any) {
	c.push(code, pointer, nil, args)
}

// addAt reports a GLB container issue at a byte offset.
func (c *checker) addAt(code string, offset int64, args ...any) {
	c.push(code, "", &offset, args)
}

func (c *checker) push(code, pointer string, offset *int64, args []any) {
	def, ok := codes[code]
	if !ok {
		panic("gltfvalidate: unknown issue code " + code)
	}
	if c.opts.MaxIssues > 0 && len(c.msgs) >= c.opts.MaxIssues {
		c.truncated = true
		return
	}
	msg := def.format
	if len(args) > 0 {
		msg = fmt.Sprintf(def.format, args...)
	}
	c.msgs = append(c.msgs, Message{Code: code, Message: msg, Severity: def.severity, Pointer: pointer, Offset: offset})
}

// once reports an issue only the first time its key is seen, so a data check reports the first bad element of an accessor rather than every one.
func (c *checker) once(key, code, pointer string, args ...any) {
	k := code + "\x00" + key
	if c.reported[k] {
		return
	}
	c.reported[k] = true
	c.add(code, pointer, args...)
}

// obj is one JSON object being checked against its schema: every property read through it is marked, and finish reports the rest as unexpected.
type obj struct {
	c    *checker
	v    *value
	ptr  string
	seen map[string]bool
}

// object returns v as an object to check, or nil with TYPE_MISMATCH when it is not one.
func (c *checker) object(v *value, ptr string) *obj {
	if v == nil {
		return nil
	}
	if v.kind != kindObject {
		c.add("TYPE_MISMATCH", ptr, v.String(), "object")
		return nil
	}
	return &obj{c: c, v: v, ptr: ptr, seen: map[string]bool{}}
}

func (o *obj) p(key string) string { return o.ptr + "/" + escapePointer(key) }

func (o *obj) has(key string) bool {
	_, ok := o.v.vals[key]
	return ok
}

// take marks key as read and returns its value, reporting UNDEFINED_PROPERTY when a required key is missing.
func (o *obj) take(key string, required bool) *value {
	o.seen[key] = true
	v, ok := o.v.vals[key]
	if !ok {
		if required {
			o.c.add("UNDEFINED_PROPERTY", o.ptr, key)
		}
		return nil
	}
	return v
}

func (o *obj) str(key string, required bool) (string, bool) {
	v := o.take(key, required)
	if v == nil {
		return "", false
	}
	if v.kind != kindString {
		o.c.add("TYPE_MISMATCH", o.p(key), v.String(), "string")
		return "", false
	}
	return v.str, true
}

// enum reads a string that should be one of allowed; another string is reported as VALUE_NOT_IN_LIST and returned with false.
func (o *obj) enum(key string, required bool, allowed ...string) (string, bool) {
	s, ok := o.str(key, required)
	if !ok {
		return "", false
	}
	for _, a := range allowed {
		if s == a {
			return s, true
		}
	}
	o.c.add("VALUE_NOT_IN_LIST", o.p(key), strconv.Quote(s), quoteList(allowed))
	return s, false
}

func (o *obj) integer(key string, required bool) (int64, bool) {
	v := o.take(key, required)
	if v == nil {
		return 0, false
	}
	i, ok := v.integer()
	if !ok {
		o.c.add("TYPE_MISMATCH", o.p(key), v.String(), "integer")
		return 0, false
	}
	return i, true
}

// intMin reads an integer of at least min.
func (o *obj) intMin(key string, required bool, min int64) (int64, bool) {
	i, ok := o.integer(key, required)
	if ok && i < min {
		o.c.add("VALUE_NOT_IN_RANGE", o.p(key), strconv.FormatInt(i, 10))
		return i, false
	}
	return i, ok
}

// intEnum reads an integer that should be one of allowed.
func (o *obj) intEnum(key string, required bool, allowed ...int64) (int64, bool) {
	i, ok := o.integer(key, required)
	if !ok {
		return 0, false
	}
	for _, a := range allowed {
		if i == a {
			return i, true
		}
	}
	names := make([]string, len(allowed))
	for n, a := range allowed {
		names[n] = strconv.FormatInt(a, 10)
	}
	o.c.add("VALUE_NOT_IN_LIST", o.p(key), strconv.FormatInt(i, 10), strings.Join(names, ", "))
	return i, false
}

func (o *obj) number(key string, required bool) (float64, bool) {
	v := o.take(key, required)
	if v == nil {
		return 0, false
	}
	if v.kind != kindNumber {
		o.c.add("TYPE_MISMATCH", o.p(key), v.String(), "number")
		return 0, false
	}
	f := v.float()
	if math.IsNaN(f) || math.IsInf(f, 0) {
		o.c.add("VALUE_NOT_IN_RANGE", o.p(key), string(v.num))
		return 0, false
	}
	return f, true
}

// rng is a closed or open interval a number must lie in.
type rng struct {
	lo, hi         float64
	loOpen, hiOpen bool
}

var (
	anyNumber = rng{lo: math.Inf(-1), hi: math.Inf(1)}
	unit01    = rng{lo: 0, hi: 1}
	nonNeg    = rng{lo: 0, hi: math.Inf(1)}
	positive  = rng{lo: 0, hi: math.Inf(1), loOpen: true}
)

func (r rng) contains(f float64) bool {
	if f < r.lo || (r.loOpen && f == r.lo) {
		return false
	}
	return f < r.hi || (!r.hiOpen && f == r.hi)
}

// numIn reads a number that must lie in r.
func (o *obj) numIn(key string, required bool, r rng) (float64, bool) {
	f, ok := o.number(key, required)
	if ok && !r.contains(f) {
		o.c.add("VALUE_NOT_IN_RANGE", o.p(key), fmtNum(f))
		return f, false
	}
	return f, ok
}

func (o *obj) boolean(key string) (bool, bool) {
	v := o.take(key, false)
	if v == nil {
		return false, false
	}
	if v.kind != kindBool {
		o.c.add("TYPE_MISMATCH", o.p(key), v.String(), "boolean")
		return false, false
	}
	return v.b, true
}

// index reads a reference to another object, or -1 when it is absent or not a valid index; whether the index resolves is checked later.
func (o *obj) index(key string, required bool) int {
	v := o.take(key, required)
	if v == nil {
		return -1
	}
	return o.c.indexValue(v, o.p(key))
}

func (c *checker) indexValue(v *value, ptr string) int {
	if v.kind != kindNumber {
		c.add("TYPE_MISMATCH", ptr, v.String(), "integer")
		return -1
	}
	i, ok := v.integer()
	if !ok || i < 0 || i > math.MaxInt32 {
		c.add("INVALID_INDEX", ptr)
		return -1
	}
	return int(i)
}

// array reads an array, reporting EMPTY_ENTITY when it has fewer than minItems elements.
func (o *obj) array(key string, required bool, minItems int) []*value {
	v := o.take(key, required)
	if v == nil {
		return nil
	}
	if v.kind != kindArray {
		o.c.add("TYPE_MISMATCH", o.p(key), v.String(), "array")
		return nil
	}
	if len(v.arr) < minItems {
		o.c.add("EMPTY_ENTITY", o.p(key))
	}
	return v.arr
}

// indices reads a non-empty array of references; with unique, a repeated element is reported as DUPLICATE_ELEMENTS. Invalid elements are -1.
func (o *obj) indices(key string, required, unique bool) ([]int, bool) {
	arr := o.array(key, required, 1)
	if arr == nil {
		return nil, false
	}
	out := make([]int, len(arr))
	seen := map[int]bool{}
	for i, e := range arr {
		ptr := o.p(key) + "/" + strconv.Itoa(i)
		out[i] = o.c.indexValue(e, ptr)
		if unique && out[i] >= 0 {
			if seen[out[i]] {
				o.c.add("DUPLICATE_ELEMENTS", ptr)
			}
			seen[out[i]] = true
		}
	}
	return out, true
}

// numbers reads an array of numbers whose length is one of lengths (any non-empty length when there are none) and whose elements lie in r. It returns nil when the array is absent or malformed.
func (o *obj) numbers(key string, required bool, r rng, lengths ...int) []float64 {
	v := o.take(key, required)
	if v == nil {
		return nil
	}
	if v.kind != kindArray {
		o.c.add("TYPE_MISMATCH", o.p(key), v.String(), "array")
		return nil
	}
	if len(lengths) > 0 && !containsInt(lengths, len(v.arr)) {
		names := make([]string, len(lengths))
		for i, l := range lengths {
			names[i] = strconv.Itoa(l)
		}
		o.c.add("ARRAY_LENGTH_NOT_IN_LIST", o.p(key), len(v.arr), strings.Join(names, ", "))
		return nil
	}
	if len(lengths) == 0 && len(v.arr) == 0 {
		o.c.add("EMPTY_ENTITY", o.p(key))
		return nil
	}
	out := make([]float64, len(v.arr))
	ok := true
	for i, e := range v.arr {
		ptr := o.p(key) + "/" + strconv.Itoa(i)
		if e.kind != kindNumber {
			o.c.add("ARRAY_TYPE_MISMATCH", ptr, e.String(), "number")
			ok = false
			continue
		}
		f := e.float()
		if math.IsNaN(f) || math.IsInf(f, 0) || !r.contains(f) {
			o.c.add("VALUE_NOT_IN_RANGE", ptr, string(e.num))
			ok = false
			continue
		}
		out[i] = f
	}
	if !ok {
		return nil
	}
	return out
}

// objects reads an array of objects; elements that are not objects are reported and come back nil.
func (o *obj) objects(key string, required bool, minItems int) []*obj {
	arr := o.array(key, required, minItems)
	if arr == nil {
		return nil
	}
	out := make([]*obj, len(arr))
	for i, e := range arr {
		out[i] = o.c.object(e, o.p(key)+"/"+strconv.Itoa(i))
	}
	return out
}

func (o *obj) child(key string, required bool) *obj {
	v := o.take(key, required)
	if v == nil {
		return nil
	}
	return o.c.object(v, o.p(key))
}

// finish checks the properties every glTF object may have, name, extras and extensions, with the extensions allowed on objects of kind, and reports every property not read as UNEXPECTED_PROPERTY.
func (o *obj) finish(kind string, owner any) {
	if o == nil {
		return
	}
	o.str("name", false)
	if v := o.take("extras", false); v != nil && v.kind != kindObject {
		o.c.add("NON_OBJECT_EXTRAS", o.p("extras"))
	}
	if ext := o.child("extensions", false); ext != nil {
		o.c.extensions(ext, kind, owner)
	}
	for _, k := range o.v.keys {
		if !o.seen[k] {
			o.c.add("UNEXPECTED_PROPERTY", o.p(k))
		}
	}
}

// extensionName is the pattern of an extension name: an upper-case vendor prefix, an underscore and a name.
var extensionName = regexp.MustCompile(`^[A-Z0-9]+_[A-Za-z0-9_]+$`)

// extensions checks each extension of an object: that it is declared, that it belongs on objects of kind, and, for the extensions the validator knows, its own schema.
func (c *checker) extensions(ext *obj, kind string, owner any) {
	for _, name := range ext.v.keys {
		ext.seen[name] = true
		ptr := ext.p(name)
		if !extensionName.MatchString(name) {
			c.add("INVALID_EXTENSION_NAME_FORMAT", ptr)
		}
		c.extSeen[name] = true
		if !c.extUsed[name] {
			c.add("UNDECLARED_EXTENSION", ptr)
		}
		h, known := extensionHandlers[name]
		if !known {
			continue
		}
		fn, ok := h[kind]
		if !ok {
			c.add("UNEXPECTED_EXTENSION_OBJECT", ptr)
			continue
		}
		if eo := c.object(ext.v.vals[name], ptr); eo != nil {
			fn(c, eo, owner)
			eo.finish(name, owner)
		}
	}
}

func containsInt(s []int, v int) bool {
	for _, e := range s {
		if e == v {
			return true
		}
	}
	return false
}

func quoteList(s []string) string {
	q := make([]string, len(s))
	for i, e := range s {
		q[i] = "'" + e + "'"
	}
	return strings.Join(q, ", ")
}

// fmtNum formats a number for messages: the shortest form that reads back as the same float64.
func fmtNum(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// fmtF32 formats a float32 value for messages.
func fmtF32(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 32)
}
