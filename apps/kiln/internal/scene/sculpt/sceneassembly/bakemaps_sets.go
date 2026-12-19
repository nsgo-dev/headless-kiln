package sceneassembly

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvtransform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeSetMode chooses how a bake splits the low-poly mesh into texture sets, each with its own maps and material.
type BakeSetMode string

const (
	// BakeSetsMaterial makes one texture set per low-poly material, named after the material.
	BakeSetsMaterial BakeSetMode = "material"
	// BakeSetsUDIM makes one texture set per UDIM tile the low-poly UVs use, named after the tile number (1001, 1002, ...), and moves each tile's UVs into the 0..1 square its maps cover.
	BakeSetsUDIM BakeSetMode = "udim"
)

// ParseBakeSetMode parses a texture set mode: material, udim, or empty for one atlas.
func ParseBakeSetMode(s string) (BakeSetMode, error) {
	switch m := BakeSetMode(strings.ToLower(strings.TrimSpace(s))); m {
	case "", BakeSetsMaterial, BakeSetsUDIM:
		return m, nil
	}
	return "", fmt.Errorf("texture sets must be material or udim, got %q", s)
}

// ParseBakeSetSizes parses comma-separated name=size pairs, each size a valid bake size.
func ParseBakeSetSizes(spec string) (map[string]int, error) {
	out := map[string]int{}
	for item := range strings.SplitSeq(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		name, val, ok := strings.Cut(item, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("set size %q must be name=size", item)
		}
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil || !scenecore5.IsValidBakeSize(n) {
			return nil, fmt.Errorf("set %s size %q must be a power of two between 64 and %d", name, strings.TrimSpace(val), scenecore3.MaxTextureSize)
		}
		if _, dup := out[name]; dup {
			return nil, fmt.Errorf("set %s is sized twice", name)
		}
		out[name] = n
	}
	return out, nil
}

// BakeSetResult reports one texture set of a bake and holds its images.
type BakeSetResult struct {
	Name         string  `json:"name"`
	Size         int     `json:"size"`
	LowTriangles int     `json:"lowTriangles"`
	UVCoverage   float64 `json:"uvCoverage"`
	RayHitRate   float64 `json:"rayHitRate"`
	Misses       int     `json:"misses"`
	Covered      int     `json:"-"`
	MeanAO       float64 `json:"meanAO,omitempty"`
	// AlphaMode and DoubleSided are the set's low-poly material's, from the high-poly materials the set samples.
	AlphaMode   string                    `json:"alphaMode"`
	DoubleSided bool                      `json:"doubleSided,omitempty"`
	Images      map[string]*image.NRGBA   `json:"-"`
	Images16    map[string]*image.NRGBA64 `json:"-"`
}

// bakeSet is the low-poly parts one texture set bakes, and what the bake found about them.
type bakeSet struct {
	name    string
	texName string
	size    int
	parts   map[*scenemodel.Part]bool
	first   *scenemodel.Part
	mat     bakeLowMaterialInputs
}

// bakeSets bakes each texture set of low onto its own maps and material, and sums the sets into one result.
func (j *bakeJob) bakeSets(low *scenemodel.Built) (BakeMapsResult, error) {
	sets, err := partitionBakeSets(low, j.opts.Sets, j.opts.Name)
	if err != nil {
		return BakeMapsResult{}, err
	}
	if len(sets) == 0 {
		return BakeMapsResult{}, errors.New("bakemaps: low-poly scene has no visible parts")
	}
	names := make([]string, len(sets))
	for i, s := range sets {
		names[i] = s.name
	}
	for name := range j.opts.SetSizes {
		if !slices.Contains(names, name) {
			return BakeMapsResult{}, fmt.Errorf("bakemaps: no texture set %q to size; the sets are %s", name, strings.Join(names, ", "))
		}
	}
	var res BakeMapsResult
	texels, covered, hits := 0, 0, 0
	sumAO := 0.0
	for i, s := range sets {
		s.size = j.opts.Size
		if sz, ok := j.opts.SetSizes[s.name]; ok {
			s.size = sz
		}
		r, err := j.Bake(low, s)
		if err != nil {
			return BakeMapsResult{}, fmt.Errorf("%w (texture set %s)", err, s.name)
		}
		if i == 0 {
			res = r
			res.Size = j.opts.Size
			res.LowTriangles = 0
			res.Misses = 0
			res.Images, res.Images16 = nil, nil
		}
		res.LowTriangles += r.LowTriangles
		res.Misses += r.Misses
		texels += s.size * s.size
		covered += r.Covered
		hits += r.Covered - r.Misses
		sumAO += r.MeanAO * float64(r.Covered)
		res.Sets = append(res.Sets, BakeSetResult{
			Name:         s.name,
			Size:         s.size,
			LowTriangles: r.LowTriangles,
			UVCoverage:   r.UVCoverage,
			RayHitRate:   r.RayHitRate,
			Misses:       r.Misses,
			Covered:      r.Covered,
			MeanAO:       r.MeanAO,
			AlphaMode:    s.first.Material.AlphaMode.String(),
			DoubleSided:  s.first.Material.DoubleSided,
			Images:       r.Images,
			Images16:     r.Images16,
		})
	}
	res.Covered = covered
	res.UVCoverage = math.Round(float64(covered)/float64(texels)*1e4) / 1e4
	res.RayHitRate = 1
	res.MeanAO = 0
	if covered > 0 {
		res.RayHitRate = math.Round(float64(hits)/float64(covered)*1e4) / 1e4
		if j.opts.Maps.AO || j.opts.Maps.ORM {
			res.MeanAO = math.Round(sumAO/float64(covered)*1e4) / 1e4
		}
	}
	return res, nil
}

// partitionBakeSets groups the visible low-poly parts into texture sets, in the order the scene first draws them (UDIM tiles in tile order), and gives each set one material: its own MaterialID and a name, the material's for BakeSetsMaterial and <prefix>_<tile> for BakeSetsUDIM. UDIM mode first splits parts that span tiles.
func partitionBakeSets(low *scenemodel.Built, mode BakeSetMode, prefix string) ([]*bakeSet, error) {
	var tiles map[*scenemodel.Drawable][]int
	var matNames map[*scenemodel.Part]string
	if mode == BakeSetsUDIM {
		var err error
		if tiles, err = splitBakeUDIMParts(low); err != nil {
			return nil, err
		}
	} else {
		matNames, _ = scenelod.ResolveGLTFMaterials(low)
	}
	var maxMat uint32
	for _, d := range low.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			maxMat = max(maxMat, d.Parts[pi].MaterialID)
		}
	}
	byName := map[string]*bakeSet{}
	var sets []*bakeSet
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			var name, matName string
			if mode == BakeSetsUDIM {
				name = strconv.Itoa(tiles[d][pi])
				matName = prefix + "_" + name
			} else {
				name = scenescatter.ResolvedPartMaterialName(p, matNames)
				matName = name
			}
			s := byName[name]
			if s == nil {
				s = &bakeSet{name: name, texName: prefix + "_" + scenescatter.SanitizePartFilename(name), parts: map[*scenemodel.Part]bool{}, first: p}
				byName[name] = s
				sets = append(sets, s)
			}
			s.parts[p] = true
			p.Material.Name = matName
		}
	}
	if mode == BakeSetsUDIM {
		slices.SortFunc(sets, func(a, b *bakeSet) int {
			ai, _ := strconv.Atoi(a.name)
			bi, _ := strconv.Atoi(b.name)
			return ai - bi
		})
	}
	for i, s := range sets {
		id := maxMat + 1 + uint32(i)
		for p := range s.parts {
			p.MaterialID = id
		}
	}
	low.Materials = max(low.Materials, int(maxMat)+1+len(sets))
	return sets, nil
}

// splitBakeUDIMParts splits every visible low-poly part whose triangles lie in more than one UDIM tile into one part per tile, moves each part's UVs into the 0..1 square from its tile, and returns the tile of each part of each visible drawable. A split part gets a fresh MeshID per source MeshID and tile, so instances of one mesh still share their pieces. Morph targets follow the vertices into the pieces; coarser LOD levels are split by the same rule (splitBakeUDIMLODs).
func splitBakeUDIMParts(low *scenemodel.Built) (map[*scenemodel.Drawable][]int, error) {
	var maxMesh uint32
	for _, d := range low.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			maxMesh = max(maxMesh, d.Parts[pi].MeshID)
			for _, lv := range d.Parts[pi].LODs {
				maxMesh = max(maxMesh, lv.MeshID)
			}
		}
	}
	splitIDs := map[[2]uint32]uint32{}
	// splitID is the MeshID of mesh id's piece in tile, the same for every instance of the mesh.
	splitID := func(id uint32, tile int) uint32 {
		key := [2]uint32{id, uint32(tile)}
		if nid, ok := splitIDs[key]; ok {
			return nid
		}
		maxMesh++
		splitIDs[key] = maxMesh
		return maxMesh
	}
	tiles := map[*scenemodel.Drawable][]int{}
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		// The morph targets of each part, nil for a part without targets that fit its vertices.
		var targets [][]scenemodel.MorphTarget
		var weights []float32
		if len(d.MorphTargetNames()) > 0 {
			weights = d.MorphWeights()
			targets = make([][]scenemodel.MorphTarget, len(d.Parts))
			for pi := range d.Parts {
				targets[pi] = d.MorphTargets(pi)
				for _, t := range targets[pi] {
					if n := len(d.Parts[pi].Mesh.Positions); len(t.Positions) != n || (t.Normals != nil && len(t.Normals) != n) {
						targets[pi] = nil
						break
					}
				}
			}
		}
		var parts []scenemodel.Part
		var partTiles []int
		// sources and origins give each new part the part it came from and, for a split piece, the source vertex of each of its vertices.
		var sources []int
		var origins [][]int
		changed := false
		for pi := range d.Parts {
			p := d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				parts, partTiles, sources, origins = append(parts, p), append(partTiles, 0), append(sources, pi), append(origins, nil)
				continue
			}
			if len(p.Mesh.UVs) != n {
				return nil, fmt.Errorf("bakemaps: low-poly %s part %d has no UVs (%d UVs for %d vertices); pass -unwrap-uv or supply a UV-mapped low-poly mesh", d.Object, pi, len(p.Mesh.UVs), n)
			}
			byTile, u, v, ok := udimTriangleTiles(p.Mesh)
			if !ok {
				return nil, fmt.Errorf("bakemaps: low-poly %s part %d has a triangle at UV (%.3g, %.3g), outside the UDIM tiles 1001 and up", d.Object, pi, u, v)
			}
			order := slices.Sorted(maps.Keys(byTile))
			if len(order) == 0 {
				continue
			}
			if du, dv, _ := scenecore.UDIMTileOffset(order[0]); len(order) == 1 && du == 0 && dv == 0 {
				parts, partTiles, sources, origins = append(parts, p), append(partTiles, order[0]), append(sources, pi), append(origins, nil)
				continue
			}
			changed = true
			lods := splitBakeUDIMLODs(p, order, splitID)
			for _, tile := range order {
				sub := p
				var origin []int
				if len(order) > 1 {
					sub, origin = scenescatter.ExtractSubMeshRemap(p, byTile[tile])
					sub.MeshID = splitID(p.MeshID, tile)
				}
				sub.Mesh.UVs = udimShiftUVs(sub.Mesh.UVs, tile)
				sub.LODs = nil
				if coarse := lods[tile]; len(coarse) > 0 {
					lv0 := p.LODs[0]
					lv0.Mesh, lv0.MeshID, lv0.VertexColors, lv0.Skin = sub.Mesh, sub.MeshID, sub.VertexColors, sub.Skin
					lv0.Triangles, lv0.Vertices = uint32(scenecore2.TriangleCount(sub.Mesh)), uint32(len(sub.Mesh.Positions))
					sub.LODs = append([]scenemodel.PartLOD{lv0}, coarse...)
				}
				parts, partTiles, sources, origins = append(parts, sub), append(partTiles, tile), append(sources, pi), append(origins, origin)
			}
		}
		d.Parts = parts
		tiles[d] = partTiles
		if changed && targets != nil {
			for npi := range parts {
				if err := d.SetMorphTargets(npi, remapMorphTargets(targets[sources[npi]], origins[npi])); err != nil {
					return nil, fmt.Errorf("bakemaps: low-poly %s: %w", d.Object, err)
				}
			}
			if err := d.SetMorphWeights(weights); err != nil {
				return nil, fmt.Errorf("bakemaps: low-poly %s: %w", d.Object, err)
			}
		}
	}
	low.Meshes = max(low.Meshes, int(maxMesh)+1)
	return tiles, nil
}

// splitBakeUDIMLODs splits each coarser LOD level of p, which splitBakeUDIMParts cuts into the UDIM tiles tiles, by the same rule and returns each tile's coarser levels with their UVs moved into 0..1, level 1 first. The chain ends, for every tile alike, at the first level that has no UVs, draws nothing in one of the tiles or draws in a tile p does not use, as its pieces would no longer cover what the level draws. A level piece carries no morph targets, as NSGo Game offers no way to give a level its own (https://github.com/nsgo-dev/nsgo-game/issues/4080).
func splitBakeUDIMLODs(p scenemodel.Part, tiles []int, splitID func(uint32, int) uint32) map[int][]scenemodel.PartLOD {
	if len(p.LODs) < 2 {
		return nil
	}
	out := map[int][]scenemodel.PartLOD{}
	for _, lv := range p.LODs[1:] {
		n := len(lv.Mesh.Positions)
		if n == 0 || len(lv.Mesh.UVs) != n {
			break
		}
		byTile, _, _, ok := udimTriangleTiles(lv.Mesh)
		if !ok || len(byTile) != len(tiles) {
			break
		}
		for _, tile := range tiles {
			if len(byTile[tile]) == 0 {
				ok = false
				break
			}
		}
		if !ok {
			break
		}
		for _, tile := range tiles {
			piece := scenemodel.Part{Mesh: lv.Mesh, VertexColors: lv.VertexColors, Skin: lv.Skin, MeshID: lv.MeshID}
			if len(tiles) > 1 {
				piece, _ = scenescatter.ExtractSubMeshRemap(piece, byTile[tile])
				piece.MeshID = splitID(lv.MeshID, tile)
			}
			piece.Mesh.UVs = udimShiftUVs(piece.Mesh.UVs, tile)
			out[tile] = append(out[tile], scenemodel.PartLOD{
				Mesh:           piece.Mesh,
				MeshID:         piece.MeshID,
				VertexColors:   piece.VertexColors,
				Skin:           piece.Skin,
				MinScreenRatio: lv.MinScreenRatio,
				MaxDistance:    lv.MaxDistance,
				Triangles:      uint32(scenecore2.TriangleCount(piece.Mesh)),
				Vertices:       uint32(len(piece.Mesh.Positions)),
			})
		}
	}
	return out
}

// udimTriangleTiles groups m's triangles by the UDIM tile of their UV centroid. When a centroid lies outside the tiles it returns false and that centroid.
func udimTriangleTiles(m render3d.Mesh) (map[int][]int, float64, float64, bool) {
	byTile := map[int][]int{}
	for t := range scenecore2.TriangleCount(m) {
		var u, v float64
		for k := range 3 {
			vi := 3*t + k
			if len(m.Indices) >= 3 {
				vi = int(m.Indices[3*t+k])
			}
			u += float64(m.UVs[vi].X) / 3
			v += float64(m.UVs[vi].Y) / 3
		}
		tile, ok := sceneuvtransform.UDIMTileForUV(u, v)
		if !ok {
			return nil, u, v, false
		}
		byTile[tile] = append(byTile[tile], t)
	}
	return byTile, 0, 0, true
}

// udimShiftUVs returns uvs moved from tile into the 0..1 square, uvs itself when tile is 1001.
func udimShiftUVs(uvs []math3d.Vec2, tile int) []math3d.Vec2 {
	du, dv, _ := scenecore.UDIMTileOffset(tile)
	if du == 0 && dv == 0 {
		return uvs
	}
	out := slices.Clone(uvs)
	for i := range out {
		out[i] = math3d.Vec2{X: out[i].X - float32(du), Y: out[i].Y - float32(dv)}
	}
	return out
}

// remapMorphTargets returns targets on the vertices origin picks, one source vertex per new vertex, or targets as they are when origin is nil.
func remapMorphTargets(targets []scenemodel.MorphTarget, origin []int) []scenemodel.MorphTarget {
	if origin == nil || targets == nil {
		return targets
	}
	out := make([]scenemodel.MorphTarget, len(targets))
	for ti, t := range targets {
		out[ti] = scenemodel.MorphTarget{Name: t.Name, Positions: make([]math3d.Vec3, len(origin))}
		for i, o := range origin {
			out[ti].Positions[i] = t.Positions[o]
		}
		if t.Normals != nil {
			out[ti].Normals = make([]math3d.Vec3, len(origin))
			for i, o := range origin {
				out[ti].Normals[i] = t.Normals[o]
			}
		}
	}
	return out
}
