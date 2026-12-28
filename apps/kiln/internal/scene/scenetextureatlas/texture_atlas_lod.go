package scenetextureatlas

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstitch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rebakeLODPart is a part whose detail levels rebakeMaterialAtlas sets aside while it unwraps and bakes the part's finest level: src is that level as it was, with the UVs the source material was read through, and levels are the part's levels as they were.
type RebakeLODPart struct {
	D   *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi  int
	Src render3d.Mesh
	// MaterialID is the part's source material, which tells the levels' parts that draw it from those that draw another part's.
	MaterialID uint32
	Levels     []scenemodel.PartLOD `json:"-" yaml:"-" xml:"-"`
}

// Restore gives the part its levels back: the finest is the part's rebaked mesh, and every coarser one takes its UV0 from that mesh by newLODUVTransfer, with tangents again when the rebaked mesh has them. What a level draws with another material than the part's takes its UV0 from the part of the same drawable among all, the parts set aside, that had that material. A rigid level of a skinned part, such as a far card, is another surface than the part's, so it keeps its own material and UVs.
func (lp RebakeLODPart) Restore(all []RebakeLODPart) error {
	p := &lp.D.Parts[lp.Pi]
	fine := p.Mesh
	levels := slices.Clone(lp.Levels)
	l0 := &levels[0]
	l0.Mesh, l0.MeshID, l0.VertexColors, l0.Skin = fine, p.MeshID, p.VertexColors, p.Skin
	l0.Triangles, l0.Vertices = uint32(scenecore2.TriangleCount(fine)), uint32(len(fine.Positions))
	transfers := map[int]*scenelod.LodUVTransfer{}
	remap := func(lm *render3d.Mesh, from RebakeLODPart, li int) error {
		t := transfers[from.Pi]
		if t == nil {
			t = newLODUVTransfer(from.Src, from.D.Parts[from.Pi].Mesh)
			transfers[from.Pi] = t
		}
		lm.UVs = t.Transfer(*lm)
		lm.Tangents = nil
		if len(fine.Tangents) > 0 {
			if err := sceneuvpack.RegeneratePartTangents(lm); err != nil {
				return fmt.Errorf("%s part %d LOD %d tangents: %w", lp.D.Object, lp.Pi, li, err)
			}
		}
		return nil
	}
	// source returns the part of the drawable whose finest level has material id, or the part itself.
	source := func(id uint32) RebakeLODPart {
		if id != lp.MaterialID {
			for _, o := range all {
				if o.D == lp.D && o.MaterialID == id {
					return o
				}
			}
		}
		return lp
	}
	for li := 1; li < len(levels); li++ {
		lv := &levels[li]
		if p.Skin != nil && lv.Skin == nil && lv.Material != nil {
			continue
		}
		from := lp
		if lv.Material != nil {
			from = source(lv.MaterialID)
		}
		if err := remap(&lv.Mesh, from, li); err != nil {
			return err
		}
		// The level reads the atlas through the finest level's UVs, so it draws the part's material rather than one of its own.
		lv.Material, lv.MaterialID = nil, 0
		lv.Extra = slices.Clone(lv.Extra)
		for xi := range lv.Extra {
			ex := &lv.Extra[xi]
			if err := remap(&ex.Mesh, source(ex.MaterialID), li); err != nil {
				return err
			}
			m := p.Material
			ex.Material, ex.MaterialID = &m, p.MaterialID
		}
	}
	p.LODs = levels
	return nil
}

// newLODUVTransfer prepares carrying fine's UV0 onto coarser levels. src is the fine level before its new UVs, whose triangles the unwrap kept in order; when its triangle count differs from fine's, seams are crossed by distance alone.
func newLODUVTransfer(src, fine render3d.Mesh) *scenelod.LodUVTransfer {
	t := &scenelod.LodUVTransfer{Fine: &fine, Tris: sceneuvstitch.MeshTriangles(&fine)}
	world := make([][3][3]float64, len(t.Tris))
	box := math3d.AABBEmpty()
	for i, tri := range t.Tris {
		for k, vi := range tri {
			world[i][k] = scenelod.V3(fine.Positions[vi])
			box = box.ExpandPoint(fine.Positions[vi])
		}
	}
	t.Bvh = scenecore8.NewSurfaceBVH(world)
	if len(t.Tris) > 0 {
		t.Slack = 1e-3 * float64(box.Max.Sub(box.Min).Len())
	}
	if srcTris := sceneuvstitch.MeshTriangles(&src); len(srcTris) == len(t.Tris) && len(src.UVs) == len(src.Positions) {
		t.SrcUVs = make([][3]math3d.Vec2, len(srcTris))
		for i, tri := range srcTris {
			for k, vi := range tri {
				t.SrcUVs[i][k] = src.UVs[vi]
			}
		}
	}
	return t
}
