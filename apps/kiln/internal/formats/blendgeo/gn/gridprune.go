package gn

import "slices"

// Pruning, as Grid Prune and the nodes that leave leaves with no active voxel do. Written from the Blender manual and the grids Blender 5.2 evaluates for testdata/gen/volume/make_volume_filter_fixtures.py, without reference to Blender's or OpenVDB's source code.

// compareGridValues orders grid values channel by channel, which is how a median of vectors is taken.
func compareGridValues(a, b GridValue) int {
	for k := range a {
		if a[k] < b[k] {
			return -1
		}
		if a[k] > b[k] {
			return 1
		}
	}
	return 0
}

// MedianGridValue returns the lower median of vs, ordered channel by channel; it sorts vs.
func MedianGridValue(vs []GridValue) GridValue {
	slices.SortFunc(vs, compareGridValues)
	return vs[(len(vs)-1)/2]
}

// within reports whether every channel of vs spans at most that channel of tol.
func within(vs []GridValue, tol GridValue) bool {
	lo, hi := vs[0], vs[0]
	for _, v := range vs[1:] {
		for k := range v {
			lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
		}
	}
	for k := range lo {
		if hi[k]-lo[k] > tol[k] {
			return false
		}
	}
	return true
}

// PruneTolerance replaces each leaf whose voxels share one state and span at most tol, channel by channel, by a tile of their median, and then each block of active tiles that fills a tile of the level above and spans at most tol by that tile, of their median, as Grid Prune's Threshold mode does.
func (g *Grid) PruneTolerance(tol GridValue) {
	vs := make([]GridValue, leafVoxels)
	for k, l := range g.leaves {
		if slices.Contains(l.on[:], !l.on[0]) {
			continue
		}
		copy(vs, l.v[:])
		if !within(vs, tol) {
			continue
		}
		delete(g.leaves, k)
		g.tiles[gridTile{k, 1}] = tileValue{MedianGridValue(vs), l.on[0]}
	}
	for level := 1; level < maxTileLvl; level++ {
		n := int(TileExtent(level+1) / TileExtent(level))
		blocks := map[[3]int32][]GridValue{}
		for k, t := range g.tiles {
			if k.level == level && t.on {
				p := align(k.origin, tileLog(level+1))
				blocks[p] = append(blocks[p], t.v)
			}
		}
		for p, vs := range blocks {
			if len(vs) != n*n*n || !within(vs, tol) {
				continue
			}
			for k := range g.tiles {
				if k.level == level && align(k.origin, tileLog(level+1)) == p {
					delete(g.tiles, k)
				}
			}
			g.tiles[gridTile{p, level + 1}] = tileValue{MedianGridValue(vs), true}
		}
	}
}

// PruneInactive drops the leaves that hold no active voxel and the inactive tiles, so that what they covered reads as the background. With signed, one whose value is negative, its first voxel's for a leaf, instead becomes an inactive tile of the negated background, as Grid Prune's SDF mode does for the inside of a level set.
func (g *Grid) PruneInactive(signed bool) {
	inside := tileValue{v: GridValue{-g.Background[0]}}
	for k, t := range g.tiles {
		if t.on {
			continue
		}
		delete(g.tiles, k)
		if signed && t.v[0] < 0 {
			g.tiles[k] = inside
		}
	}
	for k, l := range g.leaves {
		if slices.Contains(l.on[:], true) {
			continue
		}
		delete(g.leaves, k)
		if signed && l.v[0][0] < 0 {
			g.tiles[gridTile{k, 1}] = inside
		}
	}
}

// InTile reports whether a tile, rather than a leaf, covers voxel c.
func (g *Grid) InTile(c [3]int32) bool {
	if g.leaves[align(c, leafLog)] != nil {
		return false
	}
	_, _, ok := g.tileAt(c)
	return ok
}
