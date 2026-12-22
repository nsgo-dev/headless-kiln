// Package gnfunc evaluates the function nodes of Blender's geometry nodes (math on integers, booleans, rotations and matrices, comparison, random values, hashes and constant inputs) and the shader nodes geometry nodes share with materials (math, mixing, colour ramps, curves and the procedural textures), as fields on package gn's evaluator.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_func_fixtures.py, without reference to Blender's source code; the shader nodes evaluate through package blendfunc's ports of Cycles (Apache-2.0).
package gnfunc

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates, with the implicit inputs of those that read one when nothing is linked.
func Nodes() gn.Registry {
	r := gn.Registry{}
	for _, part := range []gn.Registry{inputNodes(), mathNodes(), compareNodes(), colorNodes(), rotationNodes(), matrixNodes(), randomNodes(), textureNodes()} {
		for k, v := range part {
			r[k] = v
		}
	}
	return r
}

type (
	vec3  = blendfunc.Vec3
	color = blendfunc.Color
)

// ins returns inputs keys as fields of type t.
func ins(x *gn.Exec, t gn.Type, keys ...string) ([]*gn.Field, error) { return x.Fields(t, keys...) }

// inputsAt returns the node's inputs at positions idx as fields of type t, for nodes whose inputs share a name.
func inputsAt(x *gn.Exec, t gn.Type, idx ...int) ([]*gn.Field, error) {
	keys := make([]string, len(idx))
	for k, i := range idx {
		if i >= len(x.Node.Inputs) {
			return nil, fmt.Errorf("it has no input %d", i)
		}
		keys[k] = x.Node.Inputs[i].Identifier
	}
	return x.Fields(t, keys...)
}

// set sets output key to field f.
func set(x *gn.Exec, key string, f *gn.Field) { x.SetField(key, f) }

// setAll sets outputs keys to fields fs in order.
func setAll(x *gn.Exec, fs []*gn.Field, keys ...string) {
	for i, k := range keys {
		x.SetField(k, fs[i])
	}
}

// name is the node's name for errors.
func name(x *gn.Exec) string { return x.Node.Idname }

// Float helpers in float32, rounded as Blender's single-precision math rounds them.

func sqrtf(v float32) float32 { return float32(math.Sqrt(float64(v))) }

func dot(a, b vec3) float32 { return float32(a.X*b.X) + float32(a.Y*b.Y) + float32(a.Z*b.Z) }

func length(a vec3) float32 { return sqrtf(dot(a, a)) }

func scale(a vec3, s float32) vec3 { return vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s} }

func add(a, b vec3) vec3 { return vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }

func sub(a, b vec3) vec3 { return vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z} }

// opt returns input key as a field of type t, the single value def when the node has no such socket.
func opt(x *gn.Exec, key string, t gn.Type, def *gn.Array) (*gn.Field, error) {
	if x.Node.In(key) == nil {
		return gn.Single(def), nil
	}
	return x.Field(key, t)
}
