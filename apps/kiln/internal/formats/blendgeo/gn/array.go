package gn

import "fmt"

// Array is a run of values of one data type, one per element of a domain, or a single value that stands for every element (Len 1 broadcast by the accessors). Floats, vectors, colours, rotations and matrices are held in F, integers, integer vectors and menus in I, booleans in B and strings in S, Type.Comps numbers per value.
type Array struct {
	Type Type
	F    []float32
	I    []int32
	B    []bool
	S    []string
}

// NewArray returns an array of n zero values of type t.
func NewArray(t Type, n int) *Array {
	a := &Array{Type: t}
	switch {
	case t.floats():
		a.F = make([]float32, n*t.Comps())
	case t.ints():
		a.I = make([]int32, n*t.Comps())
	case t == TBool:
		a.B = make([]bool, n)
	case t == TString:
		a.S = make([]string, n)
	}
	return a
}

// Len is the array's value count.
func (a *Array) Len() int {
	switch {
	case a.Type.floats():
		return len(a.F) / a.Type.Comps()
	case a.Type.ints():
		return len(a.I) / a.Type.Comps()
	case a.Type == TBool:
		return len(a.B)
	case a.Type == TString:
		return len(a.S)
	}
	return 0
}

// at maps element i to the value that holds it, 0 for a single value.
func (a *Array) at(i int) int {
	if a.Len() == 1 {
		return 0
	}
	return i
}

func (a *Array) Float(i int) float32 { return a.F[a.at(i)] }
func (a *Array) Int(i int) int32     { return a.I[a.at(i)] }
func (a *Array) Bool(i int) bool     { return a.B[a.at(i)] }
func (a *Array) Str(i int) string    { return a.S[a.at(i)] }

func (a *Array) Vec(i int) Vec3 {
	j := a.at(i) * 3
	return Vec3{X: a.F[j], Y: a.F[j+1], Z: a.F[j+2]}
}

func (a *Array) Color(i int) Col {
	j := a.at(i) * 4
	return Col{R: a.F[j], G: a.F[j+1], B: a.F[j+2], A: a.F[j+3]}
}

func (a *Array) Quat(i int) Quat {
	j := a.at(i) * 4
	return Quat(a.F[j : j+4])
}

func (a *Array) Mat(i int) Mat4 {
	j := a.at(i) * 16
	return Mat4(a.F[j : j+16])
}

func (a *Array) IVec(i int) IVec3 {
	j := a.at(i) * 3
	return IVec3(a.I[j : j+3])
}

func (a *Array) SetFloat(i int, v float32) { a.F[i] = v }
func (a *Array) SetInt(i int, v int32)     { a.I[i] = v }
func (a *Array) SetBool(i int, v bool)     { a.B[i] = v }
func (a *Array) SetStr(i int, v string)    { a.S[i] = v }
func (a *Array) SetVec(i int, v Vec3)      { a.F[i*3], a.F[i*3+1], a.F[i*3+2] = v.X, v.Y, v.Z }
func (a *Array) SetColor(i int, v Col)     { copy(a.F[i*4:], []float32{v.R, v.G, v.B, v.A}) }
func (a *Array) SetQuat(i int, v Quat)     { copy(a.F[i*4:], v[:]) }
func (a *Array) SetMat(i int, v Mat4)      { copy(a.F[i*16:], v[:]) }
func (a *Array) SetIVec(i int, v IVec3)    { copy(a.I[i*3:], v[:]) }

// Copy sets element i of a to element j of b, which has the same type.
func (a *Array) Copy(i int, b *Array, j int) {
	j = b.at(j)
	c := a.Type.Comps()
	switch {
	case a.Type.floats():
		copy(a.F[i*c:(i+1)*c], b.F[j*c:])
	case a.Type.ints():
		copy(a.I[i*c:(i+1)*c], b.I[j*c:])
	case a.Type == TBool:
		a.B[i] = b.B[j]
	case a.Type == TString:
		a.S[i] = b.S[j]
	}
}

// Expand returns a with every element its own value, n of them, a itself when it already has n.
func (a *Array) Expand(n int) *Array {
	if a.Len() == n {
		return a
	}
	out := NewArray(a.Type, n)
	for i := range n {
		out.Copy(i, a, i)
	}
	return out
}

// Single values of each type, as one-element arrays.

func FloatValue(v float32) *Array { return &Array{Type: TFloat, F: []float32{v}} }
func IntValue(v int32) *Array     { return &Array{Type: TInt, I: []int32{v}} }
func BoolValue(v bool) *Array     { return &Array{Type: TBool, B: []bool{v}} }
func StringValue(v string) *Array { return &Array{Type: TString, S: []string{v}} }
func MenuValue(v int32) *Array    { return &Array{Type: TMenu, I: []int32{v}} }
func VecValue(v Vec3) *Array      { return &Array{Type: TVector, F: []float32{v.X, v.Y, v.Z}} }
func ColorValue(v Col) *Array     { return &Array{Type: TColor, F: []float32{v.R, v.G, v.B, v.A}} }
func QuatValue(v Quat) *Array     { return &Array{Type: TRotation, F: v[:]} }
func MatValue(v Mat4) *Array      { return &Array{Type: TMatrix, F: v[:]} }
func IVecValue(v IVec3) *Array    { return &Array{Type: TIntVector, I: v[:]} }

// Zero returns the single value of type t a socket of it holds when nothing sets it: zero, the identity rotation or the identity matrix.
func Zero(t Type) *Array {
	switch t {
	case TRotation:
		return QuatValue(QuatIdentity)
	case TMatrix:
		return MatValue(Identity)
	}
	return NewArray(t, 1)
}

func (a *Array) String() string {
	switch {
	case a.Type.floats():
		return fmt.Sprintf("%s%v", a.Type, a.F)
	case a.Type.ints():
		return fmt.Sprintf("%s%v", a.Type, a.I)
	case a.Type == TBool:
		return fmt.Sprintf("%s%v", a.Type, a.B)
	}
	return fmt.Sprintf("%s%q", a.Type, a.S)
}
