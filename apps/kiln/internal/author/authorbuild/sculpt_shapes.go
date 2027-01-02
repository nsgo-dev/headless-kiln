package authorbuild

import (
	"context"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// shapeCrossings counts, for every shape of m, the triangle pairs of sc's mesh that cross with the shape at full weight but not at rest, and records a point where two do. Only triangles the shape moves are tested, against every other; triangles sharing a vertex, welded by position across the parts' seams, are not compared.
func shapeCrossings(sc *sceneclothedit1.Scene, m *scenestable.SculptMorphs) {
	parts := sc.Built.Drawables[0].Parts
	type tri struct {
		part int
		v    [3]uint32
		ids  [3]int32
	}
	weld := map[math3d.Vec3]int32{}
	var tris []tri
	for pi := range parts {
		mesh := &parts[pi].Mesh
		for t := 0; t+2 < len(mesh.Indices); t += 3 {
			tr := tri{part: pi}
			for c := range 3 {
				vi := mesh.Indices[t+c]
				tr.v[c] = vi
				id, ok := weld[mesh.Positions[vi]]
				if !ok {
					id = int32(len(weld))
					weld[mesh.Positions[vi]] = id
				}
				tr.ids[c] = id
			}
			tris = append(tris, tr)
		}
	}
	corners := func(tr tri, si int, w float32) [3]cadcore.Vec3 {
		var vs [3]cadcore.Vec3
		for c, vi := range tr.v {
			p := parts[tr.part].Mesh.Positions[vi]
			if w != 0 {
				p = p.Add(m.Targets[tr.part][si].Positions[vi].Scale(w))
			}
			vs[c] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		return vs
	}
	box := func(vs [3]cadcore.Vec3) cadcore.BBox {
		bb := cadcore.EmptyBBox()
		for _, v := range vs {
			bb.Expand(v)
		}
		return bb
	}
	for si := range m.Shapes {
		info := &m.Shapes[si]
		if info.Eyes {
			// Closing, a lens sinks into the face on purpose, and a painted eye folds up.
			continue
		}
		all := make([]cadcore.BVHTri, len(tris))
		var movedTris []cadcore.BVHTri
		moved := make([]bool, len(tris))
		for ti, tr := range tris {
			vs := corners(tr, si, 1)
			all[ti] = cadcore.BVHTri{V: vs, Bounds: box(vs), Index: ti}
			for _, vi := range tr.v {
				if m.Targets[tr.part][si].Positions[vi] != (math3d.Vec3{}) {
					moved[ti] = true
				}
			}
			if moved[ti] {
				movedTris = append(movedTris, all[ti])
			}
		}
		if len(movedTris) == 0 {
			continue
		}
		bvhAll, bvhMoved := cadcore.NewTriBVH(all), cadcore.NewTriBVH(movedTris)
		for _, op := range bvhMoved.OverlapPairs(bvhAll, 0) {
			a, b := movedTris[op[0]], all[op[1]]
			// A pair of two moved triangles is found from both sides; it is counted once.
			if a.Index == b.Index || (moved[b.Index] && b.Index < a.Index) || shareVertex(tris[a.Index].ids, tris[b.Index].ids) {
				continue
			}
			pt, ok := cadcore.TrisIntersect(a.V, b.V)
			if !ok {
				continue
			}
			if _, rest := cadcore.TrisIntersect(corners(tris[a.Index], si, 0), corners(tris[b.Index], si, 0)); rest {
				continue
			}
			if info.SelfIntersections == 0 {
				info.Crossing = &[3]float64{pt.X, pt.Y, pt.Z}
			}
			info.SelfIntersections++
		}
	}
}

// shareVertex reports whether triangles a and b, by welded vertex ids, share a vertex.
func shareVertex(a, b [3]int32) bool {
	for _, x := range a {
		if x == b[0] || x == b[1] || x == b[2] {
			return true
		}
	}
	return false
}

// SculptShapeFindings morphs sc, the surface of f without mesh modifiers, by each of shapes and returns the morphs and what kiln sculpt reports of them. sc keeps no morph targets, so it still measures as the sculpt at rest.
func SculptShapeFindings(ctx context.Context, file string, raw []byte, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, shapes []*scenestable.SculptShapeField) (*scenestable.SculptMorphs, []diag.Diagnostic, error) {
	if len(shapes) == 0 {
		return nil, nil, nil
	}
	probe := *sc.Built.Drawables[0]
	probe.Parts = slices.Clone(probe.Parts)
	built := *sc.Built
	built.Drawables = []*scenemodel.Drawable{&probe}
	morphed := *sc
	morphed.Built = &built
	m, err := scenestable.MorphSculptCtx(ctx, &morphed, f, shapes, math3d.Mat4Identity(), raw)
	if err != nil {
		return nil, nil, err
	}
	shapeCrossings(&morphed, m)
	return m, scenesculpt.SculptShapeDiagnostics(file, raw, m.Shapes), nil
}

// UseSculptShapes tells own, the ownership of sc, which cuts m, the morphs of shapes over sc, brings to the surface (scenewrinkle.SculptOwnership.UseShapes). m is nil for a sculpt without shapes.
func UseSculptShapes(ctx context.Context, own *scenewrinkle.SculptOwnership, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, shapes []*scenestable.SculptShapeField, m *scenestable.SculptMorphs, toWorld math3d.Mat4) error {
	if m == nil {
		return nil
	}
	fields := make([]*sceneclothedit2.SculptField, len(shapes))
	for i, s := range shapes {
		fields[i] = s.Field
	}
	return own.UseShapes(ctx, sc, f, fields, m.Targets, toWorld)
}
