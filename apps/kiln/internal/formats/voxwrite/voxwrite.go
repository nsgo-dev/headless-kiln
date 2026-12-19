// Package voxwrite writes a grid of coloured voxels as a MagicaVoxel .vox file, following MagicaVoxel-file-format-vox.txt (MAIN, SIZE, XYZI and RGBA) and MagicaVoxel-file-format-vox-extension.txt (the nTRN, nGRP and nSHP scene graph, LAYR and MATL) in the ephtracy/voxel-model repository. It knows the file layout and the palette only; what the voxels are made of is for the voxelizing commands to decide.
//
// Kiln is Y up and MagicaVoxel Z up. Cell (x, y, z) of a grid Size[2] cells deep becomes MagicaVoxel voxel (x, Size[2]-1-z, y): X stays, Kiln's up becomes Z and Kiln's +Z (toward the viewer) becomes MagicaVoxel's -Y. That is the inverse of how Kiln's reader turns a .vox Y up, so a written file reads back into the same cells.
package voxwrite

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// MaxModelSide is the most voxels a model spans along an axis, since XYZI stores each coordinate in a byte; a larger grid is split into models of at most this side.
const MaxModelSide = 256

// paletteSlots is how many colours the palette holds: RGBA's 256 entries are palette indices 1 to 256, but index 0 is empty space and an XYZI colour byte cannot name 256.
const paletteSlots = 255

// Kind is a MagicaVoxel material type, as MATL's _type names it.
type Kind string

const (
	Diffuse Kind = ""
	Metal   Kind = "_metal"
	Glass   Kind = "_glass"
	Emit    Kind = "_emit"
)

// Material is what a palette entry is made of beyond its colour. A Diffuse material writes no MATL chunk; the others write their own fields, Rough with each.
type Material struct {
	Kind Kind
	// Metal is the metalness of a Metal material, Trans the transmission of a Glass one and Rough the roughness of both, each from 0 to 1.
	Metal, Trans, Rough float64
	// IOR is a Glass material's index of refraction (1.5 when 0).
	IOR float64
	// Emit is an Emit material's emission as a multiple of its colour, split into MagicaVoxel's _emit (0 to 1) and _flux (a power from 0 to 4).
	Emit float64
}

// Swatch is a colour, in sRGB, and the material it is made of.
type Swatch struct {
	R, G, B  uint8
	Material Material
}

// Grid is the voxels to write, in Kiln's axes.
type Grid struct {
	// Size is the grid's extent in cells along X, Y (up) and Z.
	Size [3]int
	// Cells holds each cell's index into Swatches plus one, 0 for empty space, X fastest, then Y, then Z.
	Cells    []int32
	Swatches []Swatch
}

// Report describes a written file.
type Report struct {
	// Size is the grid's extent in MagicaVoxel's axes: X, Y and Z (up).
	Size [3]int `json:"size"`
	// Models counts the SIZE and XYZI pairs the grid was split into.
	Models int `json:"models"`
	Voxels int `json:"voxels"`
	// Colors counts the distinct swatches the voxels use and Palette the palette entries they were quantised to.
	Colors  int `json:"colors"`
	Palette int `json:"palette"`
	// Materials counts the palette entries written with a MATL chunk.
	Materials    int          `json:"materials,omitempty"`
	PaletteError PaletteError `json:"paletteError"`
}

// PaletteError is the distance between each voxel's colour and its palette entry's, in sRGB units of 0 to 255 per channel: the mean over voxels and the largest. Both are 0 when the voxels use at most 255 swatches.
type PaletteError struct {
	Mean float64 `json:"mean"`
	Max  float64 `json:"max"`
}

// Encode writes g as a .vox file. The bytes depend only on g.
//
// The palette keeps every swatch when the voxels use at most 255; otherwise each material's swatches are quantised apart, so no palette entry mixes two materials, to a share of the 255 entries in proportion to how many distinct swatches it has (at least one), by a weighted median cut refined by k-means, both in integers.
//
// The grid is split into models of at most MaxModelSide voxels a side, each cut to its filled voxels, and every model is placed by a transform under one group, so the models sit where their voxels were in the grid with the grid centred as one model would be.
func Encode(g *Grid) ([]byte, Report, error) {
	n := 1
	for _, s := range g.Size {
		if s < 1 {
			return nil, Report{}, fmt.Errorf("voxwrite: grid size %v has an empty axis", g.Size)
		}
		n *= s
	}
	if len(g.Cells) != n {
		return nil, Report{}, fmt.Errorf("voxwrite: grid size %v needs %d cells, got %d", g.Size, n, len(g.Cells))
	}
	counts := make([]int, len(g.Swatches))
	voxels := 0
	for _, c := range g.Cells {
		if c == 0 {
			continue
		}
		if c < 0 || int(c) > len(g.Swatches) {
			return nil, Report{}, fmt.Errorf("voxwrite: cell swatch %d is outside 1 to %d", c, len(g.Swatches))
		}
		counts[c-1]++
		voxels++
	}
	if voxels == 0 {
		return nil, Report{}, errors.New("voxwrite: the grid has no voxel")
	}
	pal, err := buildPalette(g.Swatches, counts)
	if err != nil {
		return nil, Report{}, err
	}

	// MagicaVoxel's extent: Kiln's X, Z and Y.
	dims := [3]int{g.Size[0], g.Size[2], g.Size[1]}
	rep := Report{Size: dims, Voxels: voxels, Colors: pal.colors, Palette: len(pal.entries), PaletteError: pal.err}
	at := func(p [3]int) int32 {
		return g.Cells[(p[2]*g.Size[1]+p[1])*g.Size[0]+p[0]]
	}
	// mv is the Kiln cell of MagicaVoxel voxel v.
	mv := func(v [3]int) [3]int { return [3]int{v[0], v[2], dims[1] - 1 - v[1]} }

	var body []byte
	var places [][3]int
	var chunks [3]int
	for i := range 3 {
		chunks[i] = (dims[i] + MaxModelSide - 1) / MaxModelSide
	}
	for cz := range chunks[2] {
		for cy := range chunks[1] {
			for cx := range chunks[0] {
				o := [3]int{cx * MaxModelSide, cy * MaxModelSide, cz * MaxModelSide}
				var hi [3]int
				for i := range 3 {
					hi[i] = min(dims[i], o[i]+MaxModelSide)
				}
				lo, top, filled := hi, o, false
				for z := o[2]; z < hi[2]; z++ {
					for y := o[1]; y < hi[1]; y++ {
						for x := o[0]; x < hi[0]; x++ {
							if at(mv([3]int{x, y, z})) == 0 {
								continue
							}
							filled = true
							p := [3]int{x, y, z}
							for i := range 3 {
								lo[i], top[i] = min(lo[i], p[i]), max(top[i], p[i])
							}
						}
					}
				}
				if !filled {
					continue
				}
				var size [3]int
				for i := range 3 {
					size[i] = top[i] - lo[i] + 1
				}
				var xyzi []byte
				count := 0
				for z := lo[2]; z <= top[2]; z++ {
					for y := lo[1]; y <= top[1]; y++ {
						for x := lo[0]; x <= top[0]; x++ {
							c := at(mv([3]int{x, y, z}))
							if c == 0 {
								continue
							}
							xyzi = append(xyzi, byte(x-lo[0]), byte(y-lo[1]), byte(z-lo[2]), pal.index[c-1])
							count++
						}
					}
				}
				body = chunk(body, "SIZE", i32s(nil, size[0], size[1], size[2]), nil)
				body = chunk(body, "XYZI", append(i32s(nil, count), xyzi...), nil)
				// MagicaVoxel centres a model on floor(size/2) of its grid; this translation puts its voxels at their place in a grid centred the same way.
				var t [3]int
				for i := range 3 {
					t[i] = lo[i] + size[i]/2 - dims[i]/2
				}
				places = append(places, t)
			}
		}
	}
	rep.Models = len(places)

	// The scene graph: root transform 0, group 1, then a transform and a shape per model.
	children := make([]int, len(places))
	for i := range places {
		children[i] = 2 + 2*i
	}
	body = chunk(body, "nTRN", trn(0, 1, -1, nil), nil)
	body = chunk(body, "nGRP", append(i32s(dict(i32s(nil, 1)), len(children)), i32s(nil, children...)...), nil)
	for i, t := range places {
		var frame []string
		if t != [3]int{} {
			frame = []string{"_t", fmt.Sprintf("%d %d %d", t[0], t[1], t[2])}
		}
		body = chunk(body, "nTRN", trn(2+2*i, 3+2*i, 0, frame), nil)
		body = chunk(body, "nSHP", dict(i32s(dict(i32s(nil, 3+2*i)), 1, i)), nil)
	}
	body = chunk(body, "LAYR", i32s(dict(i32s(nil, 0)), -1), nil)

	rgba := make([]byte, 4*256)
	for i, e := range pal.entries {
		copy(rgba[4*i:], []byte{e.R, e.G, e.B, 255})
	}
	for i := len(pal.entries); i < 256; i++ {
		rgba[4*i+3] = 255
	}
	body = chunk(body, "RGBA", rgba, nil)
	for i, e := range pal.entries {
		kv := matl(e.Material)
		if kv == nil {
			continue
		}
		body = chunk(body, "MATL", dict(i32s(nil, i+1), kv...), nil)
		rep.Materials++
	}

	out := append([]byte("VOX "), 150, 0, 0, 0)
	return chunk(out, "MAIN", nil, body), rep, nil
}

// trn is an nTRN node's content: no attributes, reserved -1 and one frame of the key-value pairs kv.
func trn(id, child, layer int, kv []string) []byte {
	b := dict(i32s(nil, id))
	b = i32s(b, child, -1, layer, 1)
	return dict(b, kv...)
}

// matl returns the MATL properties of m in a fixed order, nil for a diffuse material.
func matl(m Material) []string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 32) }
	unit := func(v float64) float64 { return min(1, max(0, v)) }
	switch m.Kind {
	case Metal:
		return []string{"_type", "_metal", "_metal", f(unit(m.Metal)), "_rough", f(unit(m.Rough))}
	case Glass:
		ior := m.IOR
		if ior == 0 {
			ior = 1.5
		}
		// MATL stores the index of refraction less one.
		return []string{"_type", "_glass", "_trans", f(unit(m.Trans)), "_rough", f(unit(m.Rough)), "_ior", f(max(0, ior-1))}
	case Emit:
		s := max(0, m.Emit)
		// MagicaVoxel emits colour × _emit × (1 + _flux), _emit up to 1 and _flux a whole power up to 4.
		flux := min(4, max(0, math.Ceil(s)-1))
		return []string{"_type", "_emit", "_emit", f(min(1, s/(1+flux))), "_flux", f(flux)}
	}
	return nil
}

func chunk(b []byte, id string, content, children []byte) []byte {
	b = append(b, id...)
	b = i32s(b, len(content), len(children))
	return append(append(b, content...), children...)
}

func i32s(b []byte, vs ...int) []byte {
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, uint32(int32(v)))
	}
	return b
}

// dict appends a DICT of the key-value pairs kv.
func dict(b []byte, kv ...string) []byte {
	b = i32s(b, len(kv)/2)
	for _, s := range kv {
		b = append(i32s(b, len(s)), s...)
	}
	return b
}

// palette is the palette of a grid: its entries, palette index i+1 each, and the palette index of each swatch.
type palette struct {
	entries []Swatch
	index   []uint8
	colors  int
	err     PaletteError
}

// colorKey is a distinct swatch the voxels use: its colour, the voxels that use it and the swatches that are it.
type colorKey struct {
	c        [3]int64
	w        int64
	swatches []int
}

func buildPalette(sw []Swatch, counts []int) (*palette, error) {
	type key struct {
		r, g, b uint8
		m       Material
	}
	byKey := map[key]*colorKey{}
	groups := map[Material][]*colorKey{}
	for i, s := range sw {
		if counts[i] == 0 {
			continue
		}
		m := s.Material
		for _, v := range []float64{m.Metal, m.Trans, m.Rough, m.IOR, m.Emit} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("voxwrite: swatch %d has a material value %v that is not finite", i, v)
			}
		}
		k := key{s.R, s.G, s.B, m}
		ck := byKey[k]
		if ck == nil {
			ck = &colorKey{c: [3]int64{int64(s.R), int64(s.G), int64(s.B)}}
			byKey[k] = ck
			groups[s.Material] = append(groups[s.Material], ck)
		}
		ck.w += int64(counts[i])
		ck.swatches = append(ck.swatches, i)
	}
	mats := make([]Material, 0, len(groups))
	for m := range groups {
		mats = append(mats, m)
	}
	slices.SortFunc(mats, compareMaterial)
	if len(mats) > paletteSlots {
		return nil, fmt.Errorf("voxwrite: the voxels use %d materials, more than the %d palette entries", len(mats), paletteSlots)
	}
	total := 0
	for _, m := range mats {
		slices.SortFunc(groups[m], func(a, b *colorKey) int { return slices.Compare(a.c[:], b.c[:]) })
		total += len(groups[m])
	}
	// budget[i] is how many palette entries material i gets: all its colours when they fit, else at least one and the rest handed one at a time to the material with the most colours per entry.
	budget := make([]int, len(mats))
	if total <= paletteSlots {
		for i, m := range mats {
			budget[i] = len(groups[m])
		}
	} else {
		for i := range budget {
			budget[i] = 1
		}
		for left := paletteSlots - len(mats); left > 0; left-- {
			best := -1
			for i, m := range mats {
				n := len(groups[m])
				if budget[i] >= n {
					continue
				}
				if best < 0 || n*budget[best] > len(groups[mats[best]])*budget[i] {
					best = i
				}
			}
			budget[best]++
		}
	}
	p := &palette{index: make([]uint8, len(sw)), colors: total}
	var sumW int64
	var sumD float64
	for i, m := range mats {
		keys := groups[m]
		centres := quantize(keys, budget[i])
		base := len(p.entries)
		for _, c := range centres {
			p.entries = append(p.entries, Swatch{R: uint8(c[0]), G: uint8(c[1]), B: uint8(c[2]), Material: m})
		}
		for _, k := range keys {
			j := nearest(k.c, centres)
			for _, s := range k.swatches {
				p.index[s] = uint8(base + j + 1)
			}
			d := math.Sqrt(float64(dist2(k.c, centres[j])))
			sumW += k.w
			sumD += float64(k.w) * d
			p.err.Max = max(p.err.Max, d)
		}
	}
	p.err.Mean = math.Round(sumD/float64(sumW)*1e6) / 1e6
	p.err.Max = math.Round(p.err.Max*1e6) / 1e6
	return p, nil
}

func compareMaterial(a, b Material) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Metal, b.Metal), cmp.Compare(a.Trans, b.Trans), cmp.Compare(a.Rough, b.Rough), cmp.Compare(a.IOR, b.IOR), cmp.Compare(a.Emit, b.Emit))
}

// kMeansRounds bounds the k-means refinement, which usually settles in a few rounds.
const kMeansRounds = 8

// quantize returns k colours for keys, sorted by colour: keys itself when it holds at most k, else a weighted median cut refined by k-means.
func quantize(keys []*colorKey, k int) [][3]int64 {
	if len(keys) <= k {
		out := make([][3]int64, len(keys))
		for i, key := range keys {
			out[i] = key.c
		}
		return out
	}
	// Median cut: split the box whose widest channel span times weight is largest at its weighted median along that channel.
	boxes := [][]*colorKey{keys}
	for len(boxes) < k {
		best, bestScore, bestAxis := -1, int64(-1), 0
		for i, b := range boxes {
			if len(b) < 2 {
				continue
			}
			axis, span := widest(b)
			var w int64
			for _, key := range b {
				w += key.w
			}
			if s := span * w; s > bestScore {
				best, bestScore, bestAxis = i, s, axis
			}
		}
		if best < 0 {
			break
		}
		b := slices.Clone(boxes[best])
		slices.SortStableFunc(b, func(x, y *colorKey) int {
			return cmp.Or(cmp.Compare(x.c[bestAxis], y.c[bestAxis]), slices.Compare(x.c[:], y.c[:]))
		})
		var w, half int64
		for _, key := range b {
			w += key.w
		}
		cut := 1
		for i, key := range b[:len(b)-1] {
			half += key.w
			cut = i + 1
			if 2*half >= w {
				break
			}
		}
		boxes[best] = b[:cut]
		boxes = append(boxes, b[cut:])
	}
	centres := make([][3]int64, len(boxes))
	for i, b := range boxes {
		centres[i] = mean(b)
	}
	// k-means: move each centre to the weighted mean of the colours nearest it, until none moves.
	assign := make([]int, len(keys))
	for round := range kMeansRounds {
		changed := false
		for i, key := range keys {
			j := nearest(key.c, centres)
			if round == 0 || assign[i] != j {
				assign[i], changed = j, true
			}
		}
		if !changed {
			break
		}
		members := make([][]*colorKey, len(centres))
		for i, key := range keys {
			members[assign[i]] = append(members[assign[i]], key)
		}
		for j, m := range members {
			if len(m) > 0 {
				centres[j] = mean(m)
			}
		}
	}
	slices.SortFunc(centres, func(a, b [3]int64) int { return slices.Compare(a[:], b[:]) })
	return slices.CompactFunc(centres, func(a, b [3]int64) bool { return a == b })
}

// widest returns the channel along which keys' colours spread most, and that spread.
func widest(keys []*colorKey) (int, int64) {
	lo, hi := keys[0].c, keys[0].c
	for _, k := range keys {
		for i := range 3 {
			lo[i], hi[i] = min(lo[i], k.c[i]), max(hi[i], k.c[i])
		}
	}
	axis := 0
	for i := 1; i < 3; i++ {
		if hi[i]-lo[i] > hi[axis]-lo[axis] {
			axis = i
		}
	}
	return axis, hi[axis] - lo[axis]
}

// mean is the weighted mean colour of keys, rounded to the nearest whole value.
func mean(keys []*colorKey) [3]int64 {
	var s [3]int64
	var w int64
	for _, k := range keys {
		for i := range 3 {
			s[i] += k.c[i] * k.w
		}
		w += k.w
	}
	for i := range 3 {
		s[i] = (2*s[i] + w) / (2 * w)
	}
	return s
}

func dist2(a, b [3]int64) int64 {
	var d int64
	for i := range 3 {
		d += (a[i] - b[i]) * (a[i] - b[i])
	}
	return d
}

// nearest returns the index of the centre nearest c, the first of equals.
func nearest(c [3]int64, centres [][3]int64) int {
	best := 0
	for i := 1; i < len(centres); i++ {
		if dist2(c, centres[i]) < dist2(c, centres[best]) {
			best = i
		}
	}
	return best
}
