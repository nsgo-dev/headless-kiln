package authormeshchest

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
)

// phullProxyMode returns the BakePhysicsProxyTriangles mode that builds mode's colliders, and false for a mode that fits one collider or a voxel grid's boxes.
func phullProxyMode(mode PhysicsHullMode) (ProxyMode, bool) {
	switch mode {
	case PhysicsHullModeDecompose:
		return ProxyModeVHACD, true
	case PhysicsHullModeOrientedBoxes:
		return ProxyModeBoxes, true
	case PhysicsHullModeCapsules:
		return ProxyModeCapsules, true
	}
	return "", false
}

// phullDecompose splits tris into opts.Mode's compound colliders. With PerPart, a part that encloses no volume gets the convex hull of its vertices.
func phullDecompose(tris []phullTri, opts PhysicsHullOptions) ([]PhysicsHullEntry, float64, error) {
	mode, _ := phullProxyMode(opts.Mode)
	in := make([][3]cadcore.Vec3, len(tris))
	for i, t := range tris {
		for k, v := range t.v {
			in[i][k] = cadcore.Vec3{X: v.x, Y: v.y, Z: v.z}
		}
	}
	m, err := BakePhysicsProxyTriangles(in, ProxyOptions{
		Mode:         mode,
		MaxHulls:     opts.MaxHulls,
		MaxHullVerts: opts.MaxHullVerts,
		Concavity:    opts.Concavity,
		Resolution:   opts.Resolution,
		Margin:       opts.Margin,
	})
	if err != nil {
		if opts.PerPart {
			e := phullBuildConvexEntry(phullCollectGroupVerts(tris), opts.Margin, opts.MaxHullVerts)
			return []PhysicsHullEntry{e}, e.Volume, nil
		}
		return nil, 0, fmt.Errorf("physics hull: %w", err)
	}
	entries := make([]PhysicsHullEntry, len(m.Hulls))
	for i, h := range m.Hulls {
		verts := make([]phullVec3, len(h.verts))
		for k, v := range h.verts {
			verts[k] = phullVec3{v.X, v.Y, v.Z}
		}
		verts, faces := phullEnsureOutwardWinding(verts, h.tris)
		bb := phullPointsBBox(verts)
		e := PhysicsHullEntry{
			Type:      h.Kind,
			Center:    bb.Center().toArr6(),
			Extents:   bb.extents().toArr6(),
			Volume:    h.Volume,
			Concavity: h.Concavity,
			Vertices:  len(verts),
			Triangles: len(faces),
			Bounds:    phullToBounds(bb),
			verts:     verts,
			tris:      faces,
		}
		switch {
		case h.OBB != nil:
			e.Type = string(PhysicsHullModeOBB)
			e.Center, e.Rotation = h.OBB.Center, h.OBB.Rotation[:]
			for k, half := range h.OBB.HalfExtents {
				e.Extents[k] = phullRound6(2 * half)
			}
		case h.Capsule != nil:
			e.Center, e.Axis, e.Radius, e.HalfHeight = h.Capsule.Center, h.Capsule.Axis, h.Capsule.Radius, h.Capsule.HalfHeight
			e.Height = phullRound6(2 * (e.HalfHeight + e.Radius))
		case h.Sphere != nil:
			e.Center, e.Radius = h.Sphere.Center, h.Sphere.Radius
		}
		entries[i] = e
	}
	return entries, m.SingleHullVolume, nil
}

// growProxyCluster moves c's surface out by margin metres.
func growProxyCluster(c *proxyCluster, margin float64) error {
	switch c.shape.Kind {
	case collision.Box:
		c.shape.Half = c.shape.Half.Add(cadcore.Vec3{X: margin, Y: margin, Z: margin})
	case collision.Sphere, collision.Capsule:
		c.shape.Radius += margin
	}
	if len(c.hullTris) == 0 {
		return nil
	}
	pushed := make([]cadcore.Vec3, 0, 3*len(c.hullTris))
	for _, t := range c.hullTris {
		a, b, d := c.hullVerts[t[0]], c.hullVerts[t[1]], c.hullVerts[t[2]]
		out := b.Sub(a).Cross(d.Sub(a))
		if l := out.Len(); l > 0 {
			out = out.Scale(margin / l)
			pushed = append(pushed, a.Add(out), b.Add(out), d.Add(out))
		}
	}
	verts, tris, _, err := buildConvexHull(pushed)
	if err != nil {
		return err
	}
	c.hullVerts, c.hullTris = verts, tris
	return nil
}
