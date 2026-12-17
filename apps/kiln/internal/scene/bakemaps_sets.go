package scene

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
		if err != nil || !IsValidBakeSize(n) {
			return nil, fmt.Errorf("set %s size %q must be a power of two between 64 and %d", name, strings.TrimSpace(val), MaxTextureSize)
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
		r, err := j.bake(low, s)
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
		matNames, _ = resolveGLTFMaterials(low)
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
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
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
				name = resolvedPartMaterialName(p, matNames)
				matName = name
			}
			s := byName[name]
			if s == nil {
				s = &bakeSet{name: name, texName: prefix + "_" + sanitizePartFilename(name), parts: map[*scenemodel.Part]bool{}, first: p}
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

// splitBakeUDIMParts splits every visible low-poly part whose triangles lie in more than one UDIM tile into one part per tile, moves each part's UVs into the 0..1 square from its tile, and returns the tile of each part of each visible drawable. A split part gets a fresh MeshID per source MeshID and tile, so instances of one mesh still share their pieces, and parts moved out of their tile lose their coarser LODs, whose UVs would no longer match.
func splitBakeUDIMParts(low *scenemodel.Built) (map[*scenemodel.Drawable][]int, error) {
	var maxMesh uint32
	for _, d := range low.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			maxMesh = max(maxMesh, d.Parts[pi].MeshID)
		}
	}
	splitIDs := map[[2]uint32]uint32{}
	tiles := map[*scenemodel.Drawable][]int{}
	for _, d := range low.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		var parts []scenemodel.Part
		var partTiles []int
		for pi := range d.Parts {
			p := d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				parts = append(parts, p)
				partTiles = append(partTiles, 0)
				continue
			}
			if len(p.Mesh.UVs) != n {
				return nil, fmt.Errorf("bakemaps: low-poly %s part %d has no UVs (%d UVs for %d vertices); pass -unwrap-uv or supply a UV-mapped low-poly mesh", d.Object, pi, len(p.Mesh.UVs), n)
			}
			byTile := map[int][]int{}
			for t := range triangleCount(p.Mesh) {
				var u, v float64
				for k := range 3 {
					vi := 3*t + k
					if len(p.Mesh.Indices) >= 3 {
						vi = int(p.Mesh.Indices[3*t+k])
					}
					u += float64(p.Mesh.UVs[vi].X) / 3
					v += float64(p.Mesh.UVs[vi].Y) / 3
				}
				tile, ok := UDIMTileForUV(u, v)
				if !ok {
					return nil, fmt.Errorf("bakemaps: low-poly %s part %d has a triangle at UV (%.3g, %.3g), outside the UDIM tiles 1001 and up", d.Object, pi, u, v)
				}
				byTile[tile] = append(byTile[tile], t)
			}
			order := make([]int, 0, len(byTile))
			for tile := range byTile {
				order = append(order, tile)
			}
			slices.Sort(order)
			for _, tile := range order {
				sub := p
				if len(order) > 1 {
					sub = extractSubMesh(p, byTile[tile])
					key := [2]uint32{p.MeshID, uint32(tile)}
					id, ok := splitIDs[key]
					if !ok {
						maxMesh++
						id = maxMesh
						splitIDs[key] = id
					}
					sub.MeshID = id
				}
				if du, dv, _ := UDIMTileOffset(tile); du != 0 || dv != 0 {
					uvs := slices.Clone(sub.Mesh.UVs)
					for i := range uvs {
						uvs[i] = math3d.Vec2{X: uvs[i].X - float32(du), Y: uvs[i].Y - float32(dv)}
					}
					sub.Mesh.UVs = uvs
					sub.LODs = nil
				}
				parts = append(parts, sub)
				partTiles = append(partTiles, tile)
			}
		}
		d.Parts = parts
		tiles[d] = partTiles
	}
	low.Meshes = max(low.Meshes, int(maxMesh)+1)
	return tiles, nil
}
