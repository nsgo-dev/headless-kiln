package blendhair

// The Explode modifier. This file was written from Blender's manual (Modifiers > Physics > Explode) and from the meshes Blender 5.2 evaluates for an exploding grid and for a cube with no particle system; no Blender source was read to write it.

import (
	"errors"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// explode evaluates the Explode modifier md on mesh m of object o as far as the file allows: with no particle system before it on the stack the modifier leaves m as it is, as Blender does. Otherwise Blender moves each face with the particle emitted from it, from the place and rotation the particle had when born, and the file keeps neither: an emitter's particles are saved only in its point cache, frame by frame, without the face each came from or its state between frames, so the modifier returns an error and is reported.
func explode(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	at := slices.IndexFunc(o.Modifiers, func(x blend.Modifier) bool { return x.Name == md.Name })
	if at < 0 || !slices.ContainsFunc(o.Modifiers[:at], func(x blend.Modifier) bool { return x.Viewport && x.Kind == "particlesystem" }) {
		return m, nil
	}
	return nil, errors.New("it moves each face with the particle emitted from it, from where and how that particle was born, and the file keeps neither the face each particle came from nor its state at birth")
}
