package blendsim

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Modifiers evaluates the simulation modifiers kiln reads baked caches of, by blend.Modifier.Kind, each at its scene's frame, as Blender shows a baked simulation. Cloth and softbody move the mesh's vertices to their point cache's world positions, taken into the object's space by its world transform; a cache whose point count is not the vertex count of the mesh entering the modifier, or one that is not baked, is an error, and the mesh comes out without its shape keys, which the simulation took in. fluid turns a liquid domain into the liquid mesh its cache holds for the frame (see fluid). collision and surface, which only let other simulations read the mesh as a collider or a force field's surface, leave it as it is, as Blender does; dynamicpaint shows a canvas's baked vertex surfaces as vertex colours, weights or displacement (see dynamicPaint).
var Modifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){
	"cloth":     cached,
	"softbody":  cached,
	"fluid":     fluid,
	"collision": unchanged,
	"surface":   unchanged,
	// The Dynamic Paint modifier shows a canvas's baked vertex surfaces (see dynamicPaint).
	"dynamicpaint": dynamicPaint,
}

// unchanged is a modifier that leaves the mesh as it is.
func unchanged(_ *blend.Object, m *blend.Mesh, _ blend.Modifier) (*blend.Mesh, error) { return m, nil }

// ModifierCache opens the point cache of a Cloth or Soft Body modifier md of object o: the cloth's own, the soft body settings' of the object.
func ModifierCache(o *blend.Object, md blend.Modifier) (*Cache, error) {
	var pc blend.Value
	kind := -1
	switch md.Kind {
	case "cloth":
		pc, kind = md.Value.Get("point_cache"), KindCloth
	case "softbody":
		sb := o.Value.Get("soft")
		if sh := sb.Get("shared"); sh.Valid() && sh.Get("pointcache").Valid() {
			pc = sh.Get("pointcache")
		} else {
			pc = sb.Get("pointcache")
		}
		kind = KindSoftBody
	default:
		return nil, fmt.Errorf("a %s modifier has no point cache kiln reads", md.Kind)
	}
	fileName := ""
	if md.Scene != nil {
		fileName = md.Scene.FileName
	}
	return Open(pc, o.Name, kind, fileName, md.Open)
}

func cached(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	if md.Scene == nil {
		return nil, errors.New("no scene frame was given to read its cache at")
	}
	c, err := ModifierCache(o, md)
	if err != nil {
		return nil, err
	}
	locs, err := c.Locations(md.Scene.Frame)
	if err != nil {
		return nil, err
	}
	if len(locs) != len(m.Positions) {
		return nil, fmt.Errorf("its cache holds %d points, but the mesh entering it has %d vertices", len(locs), len(m.Positions))
	}
	inv, ok := o.World.Inverse()
	if !ok {
		return nil, errors.New("the object's transform has no inverse to take the cache's world positions into its space")
	}
	out := *m
	out.Positions = make([][3]float32, len(locs))
	for i, p := range locs {
		q := inv.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		out.Positions[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
	}
	out.ShapeKeys = nil
	return &out, nil
}
