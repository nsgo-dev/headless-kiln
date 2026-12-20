package tilemap

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

// ldtkRuleGroup is a group of LDtk auto-layer rules (https://ldtk.io/json/#ldtk-AutoLayerRuleGroupJson) as LDtk 1.5.3 writes it.
type ldtkRuleGroup struct {
	UID                  int            `json:"uid"`
	Name                 string         `json:"name"`
	Color                *string        `json:"color"`
	Icon                 any            `json:"icon"`
	Active               bool           `json:"active"`
	IsOptional           bool           `json:"isOptional"`
	Rules                []ldtkAutoRule `json:"rules"`
	UsesWizard           bool           `json:"usesWizard"`
	RequiredBiomeValues  []string       `json:"requiredBiomeValues"`
	BiomeRequirementMode int            `json:"biomeRequirementMode"`
}

// ldtkAutoRule is an LDtk auto-layer rule (https://ldtk.io/json/#ldtk-AutoRuleDef) as LDtk 1.5.3 writes it: Pattern is Size by Size IntGrid checks row by row from the top, centred on the cell the rule tiles, each 0 for any value, v for value v or -v for any value but v; OutOfBoundsValue is the value a check past the level's edge reads, the rule failing there when it is nil; and TileRectsIDs lists the tiles the rule picks among, one tile ID each.
type ldtkAutoRule struct {
	UID              int     `json:"uid"`
	Active           bool    `json:"active"`
	Size             int     `json:"size"`
	TileRectsIDs     [][]int `json:"tileRectsIds"`
	Alpha            float64 `json:"alpha"`
	Chance           float64 `json:"chance"`
	BreakOnMatch     bool    `json:"breakOnMatch"`
	Pattern          []int   `json:"pattern"`
	FlipX            bool    `json:"flipX"`
	FlipY            bool    `json:"flipY"`
	XModulo          int     `json:"xModulo"`
	YModulo          int     `json:"yModulo"`
	XOffset          int     `json:"xOffset"`
	YOffset          int     `json:"yOffset"`
	TileXOffset      int     `json:"tileXOffset"`
	TileYOffset      int     `json:"tileYOffset"`
	TileRandomXMin   int     `json:"tileRandomXMin"`
	TileRandomXMax   int     `json:"tileRandomXMax"`
	TileRandomYMin   int     `json:"tileRandomYMin"`
	TileRandomYMax   int     `json:"tileRandomYMax"`
	Checker          string  `json:"checker"`
	TileMode         string  `json:"tileMode"`
	PivotX           float64 `json:"pivotX"`
	PivotY           float64 `json:"pivotY"`
	OutOfBoundsValue *int    `json:"outOfBoundsValue"`
	Invalidated      bool    `json:"invalidated"`
	PerlinActive     bool    `json:"perlinActive"`
	PerlinSeed       float64 `json:"perlinSeed"`
	PerlinScale      float64 `json:"perlinScale"`
	PerlinOctaves    float64 `json:"perlinOctaves"`
}

// ldtkRules is the rule group that tiles map layer layer (Ground or Walls) of ts from the collision IntGrid layer as Build tiles it from the plan: one 3x3 rule per neighbourhood the tileset draws, in the order of its first tile, picking among the tiles drawn for it. The layer's terrain is the wall value for walls and any other value for ground, since the open cells are the IntGrid's empty ones: NSGo Game's LDtk loader makes a cell of value 2 one-way and of values up to 32 a flag of their own (pkg/tilemap/ldtk.go:892 in NSGo Game v0.7.0), so a floor value would change the map's collision. A rule checks the four sides and, for a blob tileset, each corner whose two sides are the terrain, as tileset.ReduceBlob keeps them, and the rest not at all; a cell past the level's edge reads as the terrain, which tiles the edge as Build's repeating its edge cells does, since a side past the edge repeats the cell itself and a corner past it repeats a side the rule already checks. The rules of distinct neighbourhoods never match the same cell, so their order does not matter. next hands out the group's and rules' UIDs.
func ldtkRules(ts *Tileset, layer string, next func() int) ldtkRuleGroup {
	in, outside := ldtkWallValue, ldtkWallValue
	if layer == Ground {
		in, outside = -ldtkWallValue, 0
	}
	g := ldtkRuleGroup{UID: next(), Name: layer, Active: true, Rules: []ldtkAutoRule{}, RequiredBiomeValues: []string{}}
	byMask := map[int]int{}
	for id, mask := range ts.Masks {
		// Build looks up only the reduced blob masks and the side bits of a wang-edge one, so a tile drawn for another mask is never placed.
		if mask < 0 || ts.Layout == tileset.Blob && tileset.ReduceBlob(mask) != mask || ts.Layout == tileset.WangEdge && mask&0xaa != 0 {
			continue
		}
		if r, ok := byMask[mask]; ok {
			g.Rules[r].TileRectsIDs = append(g.Rules[r].TileRectsIDs, []int{id})
			continue
		}
		byMask[mask] = len(g.Rules)
		pattern := make([]int, 9)
		pattern[4] = in
		check := func(k int) {
			d := blobDirs[k]
			pattern[d[0]+1+(d[1]+1)*3] = -in
			if mask&(1<<k) != 0 {
				pattern[d[0]+1+(d[1]+1)*3] = in
			}
		}
		for k := 0; k < 8; k += 2 {
			check(k)
		}
		if ts.Layout == tileset.Blob {
			for k := 1; k < 8; k += 2 {
				if mask&(1<<(k-1)) != 0 && mask&(1<<((k+1)%8)) != 0 {
					check(k)
				}
			}
		}
		oob := outside
		g.Rules = append(g.Rules, ldtkAutoRule{
			UID: next(), Active: true, Size: 3, TileRectsIDs: [][]int{{id}}, Alpha: 1, Chance: 1, BreakOnMatch: true, Pattern: pattern,
			XModulo: 1, YModulo: 1, Checker: "None", TileMode: "Single", OutOfBoundsValue: &oob, PerlinScale: 0.2, PerlinOctaves: 2,
		})
	}
	return g
}

// ldtkMatch is the rule of groups that tiles cell (cx, cy) of the w-wide IntGrid csv, which holds the values has, as LDtk 1.5.3 applies rules (AutoLayerRuleDef.matches and LayerInstance.applyRuleAt): the first active rule, in group and then rule order, whose pattern matches, a rule that needs a value the layer holds nowhere never matching; nil when none does. It evaluates the rules ldtkRules writes, which check values and not IntGrid groups, never flip and tile every cell.
func ldtkMatch(groups []ldtkRuleGroup, csv []int, w int, has map[int]bool, cx, cy int) *ldtkAutoRule {
	h := len(csv) / w
	for gi := range groups {
		if !groups[gi].Active {
			continue
		}
	rules:
		for ri := range groups[gi].Rules {
			r := &groups[gi].Rules[ri]
			if !r.Active || len(r.TileRectsIDs) == 0 {
				continue
			}
			for _, p := range r.Pattern {
				if p > 0 && !has[p] {
					continue rules
				}
			}
			rad := r.Size / 2
			for i, p := range r.Pattern {
				if p == 0 {
					continue
				}
				x, y := cx+i%r.Size-rad, cy+i/r.Size-rad
				var v int
				switch {
				case x >= 0 && x < w && y >= 0 && y < h:
					v = csv[y*w+x]
				case r.OutOfBoundsValue == nil:
					continue rules
				default:
					v = *r.OutOfBoundsValue
				}
				if p > 0 && v != p || p < 0 && v == -p {
					continue rules
				}
			}
			return r
		}
	}
	return nil
}

// ldtkBake is the auto-layer tiles groups place on map m's IntGrid csv for its tile layer tl, in LDtk's display order (the last rule's tiles first), each cell taking the tile Build put there among those its rule offers. A cell whose rule does not offer Build's tile, or that one rule tiles and Build left empty or the other way round, is an error, since the rules would then tile the map differently from Build.
func ldtkBake(groups []ldtkRuleGroup, csv []int, m *Map, tl TileLayer, size int) ([]ldtkTile, error) {
	ts := m.Tileset
	has := map[int]bool{}
	for _, v := range csv {
		has[v] = true
	}
	byRule := map[int][]ldtkTile{}
	for i, c := range tl.Cells {
		x, y := i%m.Width, i/m.Width
		r := ldtkMatch(groups, csv, m.Width, has, x, y)
		switch {
		case r == nil && c.Empty():
			continue
		case r == nil:
			return nil, fmt.Errorf("tilemap: no LDtk rule tiles cell %d,%d of layer %s, which holds tile %d", x, y, tl.Name, c.Tile)
		case c.Empty():
			return nil, fmt.Errorf("tilemap: LDtk rule %d tiles cell %d,%d of layer %s, which holds no tile", r.UID, x, y, tl.Name)
		case !slices.ContainsFunc(r.TileRectsIDs, func(t []int) bool { return t[0] == c.Tile }):
			return nil, fmt.Errorf("tilemap: LDtk rule %d tiles cell %d,%d of layer %s with tiles %v, and the cell holds tile %d", r.UID, x, y, tl.Name, r.TileRectsIDs, c.Tile)
		}
		col, row := ts.Coords(c.Tile)
		byRule[r.UID] = append(byRule[r.UID], ldtkTile{Px: [2]int{x * size, y * size}, Src: [2]int{col * size, row * size}, T: c.Tile, D: []int{r.UID, i}, A: 1})
	}
	out := []ldtkTile{}
	for _, g := range slices.Backward(groups) {
		for _, r := range slices.Backward(g.Rules) {
			out = append(out, byRule[r.UID]...)
		}
	}
	return out, nil
}
