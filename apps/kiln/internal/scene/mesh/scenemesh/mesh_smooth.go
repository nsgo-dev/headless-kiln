package scenemesh

import (
	"context"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SmoothPart is one part smoothParts smooths.
type SmoothPart struct {
	Mesh render3d.Mesh
	// HoldTexture keeps each vertex at its place in the part's texture.
	HoldTexture bool
}

// smoothParts smooths parts, placed where they stand in the world, as TaubinSmoothMesh does each, those that meet as the one surface they are pieces of, so that no gap opens along the border between two materials and the shading runs on across it.
func smoothParts(ctx context.Context, parts []SmoothPart, iters int, keepCreases bool) error {
	surfaces := make([]BorderPart, len(parts))
	for i, p := range parts {
		surfaces[i] = BorderPart{Positions: p.Mesh.Positions, Indices: p.Mesh.Indices}
	}
	borders := MeetingParts(surfaces)
	groups := map[int][]int{}
	for i, g := range borders.Group {
		groups[g] = append(groups[g], i)
	}
	for i := range parts {
		if err := ctx.Err(); err != nil {
			return err
		}
		group := groups[i]
		if len(group) == 0 {
			continue
		}
		var (
			joined render3d.Mesh
			home   []int
			hold   []bool
		)
		normals := true
		for _, pi := range group {
			normals = normals && len(parts[pi].Mesh.Normals) == len(parts[pi].Mesh.Positions)
		}
		for _, pi := range group {
			m := &parts[pi].Mesh
			base := uint32(len(joined.Positions))
			joined.Positions = append(joined.Positions, m.Positions...)
			if normals {
				joined.Normals = append(joined.Normals, m.Normals...)
			}
			if len(m.Indices) > 0 {
				for _, v := range m.Indices {
					joined.Indices = append(joined.Indices, base+v)
				}
			} else {
				for v := range uint32(len(m.Positions) / 3 * 3) {
					joined.Indices = append(joined.Indices, base+v)
				}
			}
			for _, p := range m.Positions {
				h := pi + 1
				if borders.Shared(p) {
					h = 0
				}
				home = append(home, h)
				hold = append(hold, parts[pi].HoldTexture)
			}
		}
		joined = taubinSmooth(joined, home, hold, iters, keepCreases)
		base := 0
		for _, pi := range group {
			m := scenecore2.CloneMesh(parts[pi].Mesh)
			n := len(m.Positions)
			if n >= 3 {
				m.Positions = slices.Clone(joined.Positions[base : base+n])
				m.Normals = slices.Clone(joined.Normals[base : base+n])
			}
			parts[pi].Mesh = m
			base += n
		}
	}
	return nil
}

// ReadsTexture reports whether p's look depends on where its vertices lie in a texture.
func ReadsTexture(p *scenemodel.Part) bool {
	return len(p.Mesh.UVs) > 0 && materialHasTextureMap(p.Material)
}
