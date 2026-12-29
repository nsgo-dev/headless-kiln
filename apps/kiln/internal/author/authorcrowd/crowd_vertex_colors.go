package authorcrowd

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
)

const (
	// crowdColorGap is how far apart, as crowdColorDist measures it, two vertex colours are before they count as two colours of a character.
	crowdColorGap = 0.15
	// crowdColorShare is the share of a material's vertices a colour needs to be one of its own; a rarer one, such as an eye, moves with the colour nearest to it.
	crowdColorShare = 0.01
)

// CrowdVertexColorRecord documents one colour of a vertex-coloured material, a skin tone or a shirt, and what the variant made of it.
type CrowdVertexColorRecord struct {
	From          string  `json:"from"`
	To            string  `json:"to"`
	Share         float64 `json:"share"`
	Locked        bool    `json:"locked,omitempty"`
	PaletteSwatch string  `json:"paletteSwatch,omitempty"`
}

// crowdColorAccessor is a COLOR_0 accessor and the view of g.Bin it reads.
type crowdColorAccessor struct {
	index                  int
	offset, stride         int
	count, comps, compType int
}

// crowdColorSet is the vertex colours one material draws with.
type crowdColorSet struct {
	accessors []crowdColorAccessor
	// unread says why the colours cannot be changed, empty when they can.
	unread string
}

type crowdAccessorJSON struct {
	BufferView    *int            `json:"bufferView"`
	ByteOffset    int             `json:"byteOffset"`
	ComponentType int             `json:"componentType"`
	Normalized    bool            `json:"normalized"`
	Count         int             `json:"count"`
	Type          string          `json:"type"`
	Sparse        json.RawMessage `json:"sparse"`
}

type crowdViewJSON struct {
	Buffer     int                        `json:"buffer"`
	ByteOffset int                        `json:"byteOffset"`
	ByteLength int                        `json:"byteLength"`
	ByteStride int                        `json:"byteStride"`
	Extensions map[string]json.RawMessage `json:"extensions"`
}

// crowdVertexColors finds the materials whose primitives carry a COLOR_0 with colours in it (crowdColoredMaterials). An accessor two materials share is given to the later one as a copy, so each can be coloured by itself.
func (g *GlbSocketDoc) crowdVertexColors() (map[int]*crowdColorSet, error) {
	if len(g.Doc["meshes"]) == 0 || len(g.Doc["accessors"]) == 0 {
		return nil, nil
	}
	var meshes []map[string]json.RawMessage
	var accessors, views []json.RawMessage
	if err := json.Unmarshal(g.Doc["meshes"], &meshes); err != nil {
		return nil, fmt.Errorf("parse GLB meshes: %w", err)
	}
	if err := json.Unmarshal(g.Doc["accessors"], &accessors); err != nil {
		return nil, fmt.Errorf("parse GLB accessors: %w", err)
	}
	if len(g.Doc["bufferViews"]) > 0 {
		if err := json.Unmarshal(g.Doc["bufferViews"], &views); err != nil {
			return nil, fmt.Errorf("parse GLB bufferViews: %w", err)
		}
	}

	colored := g.crowdColoredMaterials(meshes, accessors, views)
	if len(colored) == 0 {
		return nil, nil
	}
	// The bytes are the source's own, which the other variants read, and a copied accessor is appended to them.
	g.Bin = slices.Clone(g.Bin)
	sets := map[int]*crowdColorSet{}
	owner := map[int]int{}     // accessor -> the material that keeps it
	copies := map[[2]int]int{} // accessor, material -> the copy the material got
	changed := false
	for mi, mesh := range meshes {
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
			return nil, fmt.Errorf("parse GLB mesh %d: %w", mi, err)
		}
		meshChanged := false
		for _, prim := range prims {
			var attrs map[string]int
			mat := -1
			if err := json.Unmarshal(prim["attributes"], &attrs); err != nil {
				continue
			}
			if raw, ok := prim["material"]; ok {
				_ = json.Unmarshal(raw, &mat)
			}
			acc, ok := attrs["COLOR_0"]
			if !ok || !colored[mat] || acc < 0 || acc >= len(accessors) {
				continue
			}
			if c, ok := copies[[2]int{acc, mat}]; ok {
				acc = c
				attrs["COLOR_0"] = c
				prim["attributes"], _ = json.Marshal(attrs)
				meshChanged = true
				continue
			}
			if o, ok := owner[acc]; ok && o == mat {
				continue
			}
			a, unread := g.crowdColorAccessor(accessors, views, acc)
			set := sets[mat]
			if set == nil {
				set = &crowdColorSet{}
				sets[mat] = set
			}
			if unread != "" {
				set.unread = unread
				continue
			}
			if _, ok := owner[acc]; ok {
				a, accessors, views = g.crowdCopyColors(a, accessors, views)
				copies[[2]int{acc, mat}] = a.index
				attrs["COLOR_0"] = a.index
				prim["attributes"], _ = json.Marshal(attrs)
				meshChanged = true
			} else {
				owner[acc] = mat
			}
			set.accessors = append(set.accessors, a)
		}
		if meshChanged {
			mesh["primitives"], _ = json.Marshal(prims)
			changed = true
		}
	}
	if changed {
		g.Doc["meshes"], _ = json.Marshal(meshes)
		g.Doc["accessors"], _ = json.Marshal(accessors)
		g.Doc["bufferViews"], _ = json.Marshal(views)
		var buffers []map[string]json.RawMessage
		if err := json.Unmarshal(g.Doc["buffers"], &buffers); err != nil || len(buffers) == 0 {
			return nil, fmt.Errorf("parse GLB buffers: %w", err)
		}
		buffers[0]["byteLength"] = json.RawMessage(strconv.Itoa(len(g.Bin)))
		g.Doc["buffers"], _ = json.Marshal(buffers)
	}
	return sets, nil
}

// crowdColoredMaterials returns the materials that draw with a COLOR_0 that has colours in it, or that cannot be read. One that is white or grey throughout, such as baked ambient occlusion, only shades the material's own colour, which is varied as without it.
func (g *GlbSocketDoc) crowdColoredMaterials(meshes []map[string]json.RawMessage, accessors, views []json.RawMessage) map[int]bool {
	colored := map[int]bool{}
	for _, mesh := range meshes {
		var prims []struct {
			Attributes map[string]int `json:"attributes"`
			Material   *int           `json:"material"`
		}
		_ = json.Unmarshal(mesh["primitives"], &prims)
		for _, prim := range prims {
			acc, ok := prim.Attributes["COLOR_0"]
			if !ok || prim.Material == nil || colored[*prim.Material] || acc < 0 || acc >= len(accessors) {
				continue
			}
			if a, unread := g.crowdColorAccessor(accessors, views, acc); unread != "" || !g.crowdAllGrey(a) {
				colored[*prim.Material] = true
			}
		}
	}
	return colored
}

// crowdColorAccessor resolves accessor index to the bytes of its colours, or says why it cannot be rewritten in place.
func (g *GlbSocketDoc) crowdColorAccessor(accessors, views []json.RawMessage, index int) (crowdColorAccessor, string) {
	var a crowdAccessorJSON
	if err := json.Unmarshal(accessors[index], &a); err != nil {
		return crowdColorAccessor{}, "its COLOR_0 accessor cannot be read"
	}
	if len(a.Sparse) > 0 {
		return crowdColorAccessor{}, "its COLOR_0 is a sparse accessor"
	}
	if a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(views) {
		return crowdColorAccessor{}, "its COLOR_0 is compressed"
	}
	var v crowdViewJSON
	if err := json.Unmarshal(views[*a.BufferView], &v); err != nil || v.Buffer != 0 || len(v.Extensions) > 0 {
		return crowdColorAccessor{}, "its COLOR_0 is compressed"
	}
	out := crowdColorAccessor{index: index, offset: v.ByteOffset + a.ByteOffset, stride: v.ByteStride, count: a.Count, compType: a.ComponentType}
	switch a.Type {
	case "VEC3":
		out.comps = 3
	case "VEC4":
		out.comps = 4
	default:
		return crowdColorAccessor{}, "its COLOR_0 is a " + a.Type
	}
	size := out.compSize()
	if size == 0 {
		return crowdColorAccessor{}, "its COLOR_0 has an unknown component type"
	}
	if out.stride == 0 {
		out.stride = size * out.comps
	}
	if out.count <= 0 || out.offset < 0 || out.offset+(out.count-1)*out.stride+size*out.comps > len(g.Bin) {
		return crowdColorAccessor{}, "its COLOR_0 reaches outside the file"
	}
	return out, ""
}

func (a crowdColorAccessor) compSize() int {
	switch a.compType {
	case 5121:
		return 1
	case 5123:
		return 2
	case 5126:
		return 4
	}
	return 0
}

// crowdColor reads the linear colour of vertex i.
func (g *GlbSocketDoc) crowdColor(a crowdColorAccessor, i int) [3]float64 {
	var c [3]float64
	at := a.offset + i*a.stride
	for k := range c {
		switch a.compType {
		case 5121:
			c[k] = float64(g.Bin[at+k]) / 255
		case 5123:
			c[k] = float64(binary.LittleEndian.Uint16(g.Bin[at+2*k:])) / 65535
		default:
			c[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(g.Bin[at+4*k:])))
		}
	}
	return c
}

// setCrowdColor writes the linear colour of vertex i and leaves its alpha alone.
func (g *GlbSocketDoc) setCrowdColor(a crowdColorAccessor, i int, c [3]float64) {
	at := a.offset + i*a.stride
	for k, v := range c {
		v = authormorph.Clamp01(v)
		switch a.compType {
		case 5121:
			g.Bin[at+k] = uint8(math.Round(v * 255))
		case 5123:
			binary.LittleEndian.PutUint16(g.Bin[at+2*k:], uint16(math.Round(v*65535)))
		default:
			binary.LittleEndian.PutUint32(g.Bin[at+4*k:], math.Float32bits(float32(v)))
		}
	}
}

func (g *GlbSocketDoc) crowdAllGrey(a crowdColorAccessor) bool {
	for i := range a.count {
		if c := g.crowdColor(a, i); max(c[0], c[1], c[2])-min(c[0], c[1], c[2]) > 0.005 {
			return false
		}
	}
	return true
}

// crowdCopyColors appends a copy of a's colours to the file as an accessor of its own.
func (g *GlbSocketDoc) crowdCopyColors(a crowdColorAccessor, accessors, views []json.RawMessage) (crowdColorAccessor, []json.RawMessage, []json.RawMessage) {
	for len(g.Bin)%4 != 0 {
		g.Bin = append(g.Bin, 0)
	}
	start := len(g.Bin)
	last := (a.count-1)*a.stride + a.compSize()*a.comps
	g.Bin = append(g.Bin, g.Bin[a.offset:a.offset+last]...)
	view := map[string]int{"buffer": 0, "byteOffset": start, "byteLength": last}
	if a.stride != a.compSize()*a.comps || a.stride%4 == 0 {
		view["byteStride"] = a.stride
	}
	rawView, _ := json.Marshal(view)
	var acc map[string]json.RawMessage
	_ = json.Unmarshal(accessors[a.index], &acc)
	acc["bufferView"] = json.RawMessage(strconv.Itoa(len(views)))
	delete(acc, "byteOffset")
	rawAcc, _ := json.Marshal(acc)
	a.index, a.offset = len(accessors), start
	return a, append(accessors, rawAcc), append(views, rawView)
}

// crowdColorCluster is one colour of a material, in sRGB and HSV, and the shift a variant gives it.
type crowdColorCluster struct {
	srgb    [3]float64
	h, s, v float64
	count   int
	locked  bool
	swatch  *crowdSwatch
	dh      float64
	ds, dv  float64
	// hue replaces the hue of the vertices of a grey, which have none of their own.
	hue *float64
}

// crowdColorDist is how unlike two colours are. Value counts for less than hue and saturation, so the shaded and the lit side of one cloth stay one colour.
func crowdColorDist(ah, as, av, bh, bs, bv float64) float64 {
	asin, acos := math.Sincos(ah * math.Pi / 180)
	bsin, bcos := math.Sincos(bh * math.Pi / 180)
	return math.Sqrt((as*acos-bs*bcos)*(as*acos-bs*bcos) + (as*asin-bs*bsin)*(as*asin-bs*bsin) + 0.09*(av-bv)*(av-bv))
}

// crowdColorClusters returns the distinct colours, factor times COLOR_0, that a material's vertices have, the most used first.
func (g *GlbSocketDoc) crowdColorClusters(set *crowdColorSet, factor [4]float64) []*crowdColorCluster {
	type bin struct {
		key   int
		sum   [3]float64
		count int
	}
	bins := map[int]*bin{}
	total := 0
	for _, a := range set.accessors {
		for i := range a.count {
			c := crowdEffectiveSRGB(g.crowdColor(a, i), factor)
			key := 0
			for _, v := range c {
				key = key<<4 | int(math.Round(v*15))
			}
			b := bins[key]
			if b == nil {
				b = &bin{key: key}
				bins[key] = b
			}
			for k, v := range c {
				b.sum[k] += v
			}
			b.count++
			total++
		}
	}
	order := make([]*bin, 0, len(bins))
	for _, b := range bins {
		order = append(order, b)
	}
	slices.SortFunc(order, func(a, b *bin) int { return cmp.Or(cmp.Compare(b.count, a.count), cmp.Compare(a.key, b.key)) })

	var clusters []*crowdColorCluster
	for _, b := range order {
		n := float64(b.count)
		c := &crowdColorCluster{srgb: [3]float64{b.sum[0] / n, b.sum[1] / n, b.sum[2] / n}}
		c.h, c.s, c.v = srgbToHSV(c.srgb[0], c.srgb[1], c.srgb[2])
		near, dist := nearestCrowdColor(clusters, c.h, c.s, c.v)
		if near == nil || dist > crowdColorGap && n >= crowdColorShare*float64(total) {
			clusters = append(clusters, c)
			near = c
		}
		near.count += b.count
	}
	slices.SortStableFunc(clusters, func(a, b *crowdColorCluster) int { return cmp.Compare(b.count, a.count) })
	return clusters
}

func crowdEffectiveSRGB(c [3]float64, factor [4]float64) [3]float64 {
	for k := range c {
		c[k] = LinearToSRGB(c[k] * factor[k])
	}
	return c
}

func nearestCrowdColor(clusters []*crowdColorCluster, h, s, v float64) (*crowdColorCluster, float64) {
	var best *crowdColorCluster
	bestDist := math.Inf(1)
	for _, c := range clusters {
		if d := crowdColorDist(h, s, v, c.h, c.s, c.v); d < bestDist {
			best, bestDist = c, d
		}
	}
	return best, bestDist
}

// shift gives the colour of a vertex of the cluster in the variant, keeping its shading: how much darker or lighter than the cluster's own colour it is.
func (c *crowdColorCluster) shift(h, s, v float64) (r, g, b float64) {
	if c.swatch != nil {
		sh, ss, sv := srgbToHSV(c.swatch.SRGB[0], c.swatch.SRGB[1], c.swatch.SRGB[2])
		if c.v > 0.05 {
			v = sv * v / c.v
		} else {
			v += sv - c.v
		}
		h, s = sh, ss
	}
	if c.hue != nil {
		h = *c.hue
	}
	h = math.Mod(h+c.dh+360, 360)
	return hsvToSRGB(h, authormorph.Clamp01(s+c.ds), authormorph.Clamp01(v+c.dv))
}

// varyCrowdVertexColors gives each distinct colour of a vertex-coloured material its own shift, or its own swatch of the palette, as a material of a plain character gets, and leaves the factor that multiplies them all alone. nextSwatch is called once for each colour that is not locked.
func (g *GlbSocketDoc) varyCrowdVertexColors(set *crowdColorSet, factor [4]float64, opts CrowdOptions, nextSwatch func() *crowdSwatch, rng *rand.Rand) []CrowdVertexColorRecord {
	clusters := g.crowdColorClusters(set, factor)
	total := 0
	for _, c := range clusters {
		total += c.count
		if c.locked = crowdColorLocked(c, opts.LockMaterials); c.locked {
			continue
		}
		c.swatch = nextSwatch()
		c.dh = (rng.Float64()*2 - 1) * opts.HueJitterDeg
		c.ds = (rng.Float64()*2 - 1) * opts.SatJitter
		c.dv = (rng.Float64()*2 - 1) * opts.ValJitter
		hue := rng.Float64() * 360
		if c.swatch == nil && c.s < 0.02 {
			c.hue = &hue
		}
	}
	for _, a := range set.accessors {
		for i := range a.count {
			old := g.crowdColor(a, i)
			srgb := crowdEffectiveSRGB(old, factor)
			h, s, v := srgbToHSV(srgb[0], srgb[1], srgb[2])
			c, _ := nearestCrowdColor(clusters, h, s, v)
			if c.locked {
				continue
			}
			nr, ng, nb := c.shift(h, s, v)
			next := [3]float64{SrgbToLinear(nr), SrgbToLinear(ng), SrgbToLinear(nb)}
			for k := range next {
				if factor[k] > 1e-4 {
					next[k] /= factor[k]
				} else {
					next[k] = old[k]
				}
			}
			g.setCrowdColor(a, i, next)
		}
	}
	records := make([]CrowdVertexColorRecord, len(clusters))
	for i, c := range clusters {
		rec := CrowdVertexColorRecord{From: srgbToHex(c.srgb[0], c.srgb[1], c.srgb[2]), Share: math.Round(float64(c.count)/float64(total)*1e4) / 1e4, Locked: c.locked}
		rec.To = rec.From
		if !c.locked {
			rec.To = srgbToHex(c.shift(c.h, c.s, c.v))
		}
		if c.swatch != nil {
			rec.PaletteSwatch = c.swatch.Name
		}
		records[i] = rec
	}
	return records
}

// crowdColorLocked reports whether one of the -lock-materials names is this colour, written #rrggbb.
func crowdColorLocked(c *crowdColorCluster, locks []string) bool {
	for _, l := range locks {
		rgb, ok := crowdLockColor(l)
		if !ok {
			continue
		}
		h, s, v := srgbToHSV(rgb[0], rgb[1], rgb[2])
		if crowdColorDist(h, s, v, c.h, c.s, c.v) <= crowdColorGap/2 {
			return true
		}
	}
	return false
}

// UnmatchedColorLocks returns the #rrggbb names of locks that no vertex colour of m was locked by.
func (m CrowdManifest) UnmatchedColorLocks() []string {
	var out []string
	for _, l := range m.LockMaterials {
		if _, ok := crowdLockColor(l); !ok {
			continue
		}
		used := false
		for _, v := range m.Variants {
			for _, mat := range v.Materials {
				for _, c := range mat.VertexColors {
					rgb, ok := crowdLockColor(c.From)
					h, s, val := srgbToHSV(rgb[0], rgb[1], rgb[2])
					used = used || ok && crowdColorLocked(&crowdColorCluster{h: h, s: s, v: val}, []string{l})
				}
			}
		}
		if !used {
			out = append(out, l)
		}
	}
	return out
}

// CheckCrowdLocks reports a -lock-materials name that starts with # like a colour but is not #rrggbb.
func CheckCrowdLocks(locks []string) error {
	for _, l := range locks {
		if _, ok := crowdLockColor(l); !ok && strings.HasPrefix(strings.TrimSpace(l), "#") {
			return fmt.Errorf("%q is no #rrggbb colour (write ? for the # of a material name)", l)
		}
	}
	return nil
}

// crowdLockColor reads a #rrggbb of -lock-materials.
func crowdLockColor(s string) ([3]float64, bool) {
	hex, ok := strings.CutPrefix(strings.TrimSpace(s), "#")
	if !ok || len(hex) != 6 {
		return [3]float64{}, false
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return [3]float64{}, false
	}
	return hexSRGB(uint8(n>>16), uint8(n>>8), uint8(n)), true
}
