package gn

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
)

// Type is a socket's data type, numbered as Blender stores it in a socket's type field.
type Type int8

// The socket types. TFloat to TMatrix and TIntVector are field types, which a value of can vary per element; the rest are passed as single values.
const (
	TFloat      Type = 0
	TVector     Type = 1
	TColor      Type = 2
	TShader     Type = 3
	TBool       Type = 4
	TInt        Type = 6
	TString     Type = 7
	TObject     Type = 8
	TImage      Type = 9
	TGeometry   Type = 10
	TCollection Type = 11
	TTexture    Type = 12
	TMaterial   Type = 13
	TRotation   Type = 14
	TMenu       Type = 15
	TMatrix     Type = 16
	TBundle     Type = 17
	TClosure    Type = 18
	TFont       Type = 19
	TSound      Type = 23
	TIntVector  Type = 24
	// TNone is the type of a socket kiln does not know, such as a group's extend socket.
	TNone Type = -1
)

var typeNames = map[Type]string{TFloat: "float", TVector: "vector", TColor: "color", TShader: "shader", TBool: "boolean", TInt: "integer", TString: "string", TObject: "object", TImage: "image", TGeometry: "geometry", TCollection: "collection", TTexture: "texture", TMaterial: "material", TRotation: "rotation", TMenu: "menu", TMatrix: "matrix", TBundle: "bundle", TClosure: "closure", TFont: "font", TSound: "sound", TIntVector: "integer vector", TNone: "unknown"}

func (t Type) String() string {
	if n, ok := typeNames[t]; ok {
		return n
	}
	return "unknown"
}

// Data reports whether t is a type whose values are held in an Array: the field types, strings and menus.
func (t Type) Data() bool {
	switch t {
	case TFloat, TVector, TColor, TBool, TInt, TRotation, TMatrix, TIntVector, TString, TMenu:
		return true
	}
	return false
}

// IsID reports whether t names a data-block: an object, collection, image, material, texture, font or sound.
func (t Type) IsID() bool {
	switch t {
	case TObject, TCollection, TImage, TMaterial, TTexture, TFont, TSound:
		return true
	}
	return false
}

// Comps is how many numbers one value of t holds in an Array: floats for the float types, int32s for integers, integer vectors and menus, and one bool or string.
func (t Type) Comps() int {
	switch t {
	case TVector, TIntVector:
		return 3
	case TColor, TRotation:
		return 4
	case TMatrix:
		return 16
	}
	return 1
}

// floats reports whether t is held in Array.F.
func (t Type) floats() bool {
	return t == TFloat || t == TVector || t == TColor || t == TRotation || t == TMatrix
}

// ints reports whether t is held in Array.I.
func (t Type) ints() bool { return t == TInt || t == TIntVector || t == TMenu }

// socketTypes maps a socket idname's base, without its subtype suffix, to its type, for sockets whose stored type field kiln does not know.
var socketTypes = map[string]Type{
	"NodeSocketFloat": TFloat, "NodeSocketVector": TVector, "NodeSocketColor": TColor, "NodeSocketShader": TShader, "NodeSocketBool": TBool, "NodeSocketInt": TInt, "NodeSocketString": TString, "NodeSocketObject": TObject, "NodeSocketImage": TImage, "NodeSocketGeometry": TGeometry, "NodeSocketCollection": TCollection, "NodeSocketTexture": TTexture, "NodeSocketMaterial": TMaterial, "NodeSocketRotation": TRotation, "NodeSocketMenu": TMenu, "NodeSocketMatrix": TMatrix, "NodeSocketBundle": TBundle, "NodeSocketClosure": TClosure, "NodeSocketFont": TFont, "NodeSocketSound": TSound, "NodeSocketIntVector": TIntVector,
}

// typeOfIdname returns the type of a socket idname such as NodeSocketFloatFactor or NodeSocketVector2D: the longest known base it starts with.
func typeOfIdname(idname string) Type {
	best, t := 0, TNone
	for base, bt := range socketTypes {
		if strings.HasPrefix(idname, base) && len(base) > best {
			best, t = len(base), bt
		}
	}
	return t
}

// Domain is an attribute domain, numbered as Blender stores it (point, edge, face, corner, curve, instance, layer).
type Domain int8

// The attribute domains.
const (
	Point    Domain = 0
	Edge     Domain = 1
	Face     Domain = 2
	Corner   Domain = 3
	Curve    Domain = 4
	Instance Domain = 5
	Layer    Domain = 6
)

var domainNames = [...]string{"point", "edge", "face", "corner", "curve", "instance", "layer"}

func (d Domain) String() string {
	if d >= 0 && int(d) < len(domainNames) {
		return domainNames[d]
	}
	return "unknown"
}

// DomainByName returns the domain named as blend.Attribute names it, false for none.
func DomainByName(name string) (Domain, bool) {
	for i, n := range domainNames {
		if n == name {
			return Domain(i), true
		}
	}
	return 0, false
}

// DataType is an attribute's storage type, one of the 14 Blender 5.2 has. Each is evaluated as the field Type it maps to (DataType.Type) and stored back in its own precision.
type DataType int8

// The attribute data types.
const (
	DFloat DataType = iota
	DInt
	DBool
	DFloat3
	DFloatCol
	DQuat
	DFloat4x4
	DString
	DInt8
	DInt16x2
	DInt2
	DFloat2
	DFloat4
	DByteColor
)

// dataTypes describes each data type: the name blend.Attribute gives it, the identifier Blender's Python API and nodes use, and the field type it is evaluated as.
var dataTypes = []struct {
	d          DataType
	name, rna  string
	typ        Type
	components int
}{
	{DFloat, "float", "FLOAT", TFloat, 1},
	{DInt, "int32", "INT", TInt, 1},
	{DBool, "bool", "BOOLEAN", TBool, 1},
	{DFloat3, "float3", "FLOAT_VECTOR", TVector, 3},
	{DFloatCol, "float_color", "FLOAT_COLOR", TColor, 4},
	{DQuat, "quaternion", "QUATERNION", TRotation, 4},
	{DFloat4x4, "float4x4", "FLOAT4X4", TMatrix, 16},
	{DString, "string", "STRING", TString, 0},
	{DInt8, "int8", "INT8", TInt, 1},
	{DInt16x2, "int16_2d", "INT16_2D", TIntVector, 2},
	{DInt2, "int32_2d", "INT32_2D", TIntVector, 2},
	{DFloat2, "float2", "FLOAT2", TVector, 2},
	{DFloat4, "float4", "FLOAT4", TVector, 4},
	{DByteColor, "byte_color", "BYTE_COLOR", TColor, 4},
}

// storedDataTypes maps the number a node's settings store an attribute data type as to the data type, as files saved from Blender 5.2 show them.
var storedDataTypes = map[int64]DataType{10: DFloat, 11: DInt, 50: DBool, 48: DFloat3, 47: DFloatCol, 52: DQuat, 20: DFloat4x4, 45: DInt8, 49: DFloat2, 24: DFloat4, 17: DByteColor}

// dataTypeByIndex returns the data type a node's setting stores as number i.
func dataTypeByIndex(i int64) (DataType, bool) {
	d, ok := storedDataTypes[i]
	return d, ok
}

// DataTypeStored is dataTypeByIndex for node packages.
func DataTypeStored(i int64) (DataType, bool) { return dataTypeByIndex(i) }

// Type is the field type the data type is evaluated as.
func (d DataType) Type() Type {
	for _, x := range dataTypes {
		if x.d == d {
			return x.typ
		}
	}
	return TNone
}

// Name is the name blend.Attribute gives the data type, such as float3.
func (d DataType) Name() string {
	for _, x := range dataTypes {
		if x.d == d {
			return x.name
		}
	}
	return ""
}

// Components is how many numbers blend.Attribute holds per element of the data type.
func (d DataType) Components() int {
	for _, x := range dataTypes {
		if x.d == d {
			return x.components
		}
	}
	return 0
}

// DataTypeByName returns the data type blend.Attribute names name (float3), or the Python API does (FLOAT_VECTOR).
func DataTypeByName(name string) (DataType, bool) {
	for _, x := range dataTypes {
		if x.name == name || x.rna == name {
			return x.d, true
		}
	}
	return 0, false
}

// DataTypeOf is the attribute data type a field of type t is stored as, as Blender's modifier outputs store it.
func DataTypeOf(t Type) DataType {
	switch t {
	case TInt:
		return DInt
	case TBool:
		return DBool
	case TVector:
		return DFloat3
	case TColor:
		return DFloatCol
	case TRotation:
		return DQuat
	case TMatrix:
		return DFloat4x4
	case TIntVector:
		return DInt2
	case TString:
		return DString
	}
	return DFloat
}

// Vec3 is a float32 3D vector; Col an RGBA colour, both shared with package blendfunc.
type (
	Vec3 = blendfunc.Vec3
	Col  = blendfunc.Color
)

// Quat is a rotation as a unit quaternion W, X, Y, Z.
type Quat [4]float32

// Mat4 is a 4x4 matrix column by column, as Blender stores matrices: element (row r, column c) is m[c*4+r].
type Mat4 [16]float32

// IVec3 is an integer vector.
type IVec3 [3]int32

// Identity is the identity matrix.
var Identity = Mat4{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

// QuatIdentity is the identity rotation.
var QuatIdentity = Quat{1, 0, 0, 0}
