// Package navarea gives `kiln navmesh` its area types: each material's area, from the surface `kiln surfacetype` tagged it with or its name, the per-area costs, and the Godot, Unity and Unreal files that carry the areas into an engine.
package navarea

import (
	"cmp"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Unwalkable is the area that leaves a material's triangles out of the navigation mesh.
const Unwalkable = "unwalkable"

// Walk is the area of plain walkable ground, cost 1.
const Walk = "walk"

// Builtin returns the built-in areas and their default costs per metre, walk first.
func Builtin() []scenescatter.NavArea {
	return []scenescatter.NavArea{
		{Name: Walk, Cost: 1},
		{Name: "road", Cost: 0.8},
		{Name: "rough", Cost: 1.5},
		{Name: "water", Cost: 3},
		{Name: "hazard", Cost: 5},
	}
}

// Lava is the surface Resolve gives the materials called lava, magma or acid. `kiln surfacetype` has no such surface, since its set is what the engines get physics for, so navarea reads the names itself; a surfacetype -types file may add one of these names.
const Lava = "lava"

// surfaceAreas maps `kiln surfacetype` surfaces and Lava to areas; a surface not listed is walk. Liquids are unwalkable because a water plane usually covers a bed an agent would otherwise walk across on top of it; map water to water to cross it at its surface.
var surfaceAreas = map[string]string{
	"concrete": "road",
	"gravel":   "road",
	"sand":     "rough",
	"snow":     "rough",
	"ice":      "hazard",
	"water":    Unwalkable,
	Lava:       Unwalkable,
}

var lavaWords = []string{"lava", "magma", "acid"}

// solidWords are the words that make a material something in, around or named after a liquid rather than the liquid, beside the words of the solid surfaces, as in river_bed, pool_edge, lava_crust and acid_lime.
var solidWords = []string{"bed", "floor", "ground", "bottom", "bank", "shore", "coast", "wall", "edge", "rim", "crust", "crack", "cracks", "rune", "runes", "tank", "pipe", "paint", "lime"}

// surfaceByName is the surface a material's name gives: Lava or water when the name holds a word for it and none for something solid, else the one `kiln surfacetype -auto` reads.
func surfaceByName(name string) string {
	var rest []string
	liquid, solid := "", false
	for _, w := range authorglb.NameWords(name) {
		// Blender numbers copies, as in Water.001.
		w = strings.TrimRight(strings.ToLower(w), ".0123456789")
		switch {
		case slices.Contains(lavaWords, w):
			liquid = Lava
		case authorglb.InferSurface(w) == "water":
			liquid = cmp.Or(liquid, "water")
		default:
			solid = solid || slices.Contains(solidWords, w)
			rest = append(rest, w)
		}
	}
	if liquid == "" {
		return authorglb.InferSurface(name)
	}
	if s := authorglb.InferSurface(strings.Join(rest, "_")); solid || s != authorglb.SurfaceDefault {
		return s
	}
	return liquid
}

var areaName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// MapRule assigns an area to the materials whose names match a glob.
type MapRule struct {
	Glob string `json:"glob"`
	Area string `json:"area"`
}

// ParseMap parses glob=area pairs separated by commas, such as 'Road*=road,Lava*=hazard'. Globs follow path.Match and ignore case; the first that matches a material wins. An area not built in is new, with cost 1 unless costs say otherwise.
func ParseMap(s string) ([]MapRule, error) {
	var out []MapRule
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		glob, area, ok := strings.Cut(part, "=")
		glob, area = strings.TrimSpace(glob), strings.ToLower(strings.TrimSpace(area))
		if !ok || glob == "" || area == "" {
			return nil, fmt.Errorf("%q: want glob=area", part)
		}
		if _, err := path.Match(strings.ToLower(glob), ""); err != nil {
			return nil, fmt.Errorf("%q: %w", glob, err)
		}
		if !areaName.MatchString(area) {
			return nil, fmt.Errorf("%q: an area name is lower-case letters, digits and underscores", area)
		}
		out = append(out, MapRule{Glob: glob, Area: area})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no glob=area pairs in %q", s)
	}
	return out, nil
}

// ParseCosts parses area=cost pairs separated by commas, such as 'road=0.5,hazard=5'; a cost is a positive multiplier of distance.
func ParseCosts(s string) (map[string]float64, error) {
	out := map[string]float64{}
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		area, val, ok := strings.Cut(part, "=")
		area = strings.ToLower(strings.TrimSpace(area))
		if !ok || area == "" {
			return nil, fmt.Errorf("%q: want area=cost", part)
		}
		if area == Unwalkable {
			return nil, fmt.Errorf("%q: %s has no cost; it leaves the surface out", part, Unwalkable)
		}
		c, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || c <= 0 || c > 1e6 {
			return nil, fmt.Errorf("%q: cost must be a number in (0, 1e6]", part)
		}
		out[area] = c
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no area=cost pairs in %q", s)
	}
	return out, nil
}

// Options configures Resolve.
type Options struct {
	Map   []MapRule
	Costs map[string]float64
}

// Material reports the area one material's triangles take and why.
type Material struct {
	Name string `json:"name"`
	// Surface is one of `kiln surfacetype`'s surfaces or Lava.
	Surface string `json:"surface"`
	// From is where the surface came from: tag (extras.kiln_surface), name (the words of the material's name, as `kiln surfacetype -auto` reads them) or map, when an -area-map glob chose the area.
	From string `json:"from"`
	Area string `json:"area"`
	Rule string `json:"rule,omitempty"`
}

// materials gives each material of in its area: that of the first rule that matches its name, else of its surface.
func materials(in scenescatter.NavMeshInput, rules []MapRule) []Material {
	mats := make([]Material, len(in.Materials))
	for i, m := range in.Materials {
		mat := Material{Name: m.Name, Surface: m.Surface, From: "tag"}
		switch {
		case slices.Contains(lavaWords, m.Surface):
			mat.Surface = Lava
		case m.Surface == "" || m.Surface == authorglb.SurfaceDefault:
			// surfacetype tags what it does not know, such as lava, as the default surface.
			if s := surfaceByName(m.Name); m.Surface == "" || s == Lava {
				mat.Surface, mat.From = s, "name"
			}
		}
		mat.Area = Walk
		if a, ok := surfaceAreas[mat.Surface]; ok {
			mat.Area = a
		}
		lower := strings.ToLower(m.Name)
		for _, r := range rules {
			if ok, _ := path.Match(strings.ToLower(r.Glob), lower); ok {
				mat.Area, mat.From, mat.Rule = r.Area, "map", r.Glob
				break
			}
		}
		mats[i] = mat
	}
	return mats
}

// kind is what m's triangles are to someone walking on them.
func (m Material) kind() ground.Kind {
	switch {
	case m.Area != Unwalkable:
		return ground.Solid
	case m.Surface == Lava:
		return ground.Lava
	case m.Surface == "water":
		return ground.Water
	}
	return ground.Barred
}

// kinds returns the kind of each triangle of in, or nil when all are solid.
func kinds(in scenescatter.NavMeshInput, mats []Material) []ground.Kind {
	var out []ground.Kind
	for ti, mi := range in.TriMaterial {
		if k := mats[mi].kind(); k != ground.Solid {
			if out == nil {
				out = make([]ground.Kind, len(in.TriMaterial))
			}
			out[ti] = k
		}
	}
	return out
}

// Liquid is a material Ground took for a liquid, and so for no floor.
type Liquid struct {
	Material string `json:"material"`
	Surface  string `json:"surface"`
	// Area is the area of its surface seen from above, in square metres.
	Area float64 `json:"area"`
}

// Ground returns what each triangle of in is to someone walking on it, for the commands that look for floor without giving it areas, and the liquids among the materials, largest first. The rules say which materials are floor after all, by any area but Unwalkable, or none. The kinds are nil when every triangle is solid.
func Ground(in scenescatter.NavMeshInput, rules []MapRule) ([]ground.Kind, []Liquid) {
	mats := materials(in, rules)
	area := make([]float64, len(mats))
	for ti, mi := range in.TriMaterial {
		area[mi] += max(0, ground.AreaFromAbove(in.Tris[ti]))
	}
	var liquids []Liquid
	for i, m := range mats {
		if m.kind().Liquid() && area[i] > 0 {
			liquids = append(liquids, Liquid{Material: m.Name, Surface: m.Surface, Area: math.Round(area[i]*100) / 100})
		}
	}
	slices.SortStableFunc(liquids, func(a, b Liquid) int { return cmp.Compare(b.Area, a.Area) })
	return kinds(in, mats), liquids
}

// Outside ends the error of a level without floor by naming the liquids left out of it and how to count one after all; it is empty without liquids.
func Outside(liquids []Liquid) string {
	if len(liquids) == 0 {
		return ""
	}
	names := make([]string, len(liquids))
	for i, l := range liquids {
		names[i] = l.Material
	}
	return fmt.Sprintf(" outside its liquids (%s); -area-map '%s=walk' counts one as floor", strings.Join(names, ", "), names[0])
}

// Resolve gives every triangle of in its area: an opts.Map glob on the material name first, else the area of the material's surface. The area table holds the areas some triangle uses, built-in areas first, with opts.Costs applied.
func Resolve(in scenescatter.NavMeshInput, opts Options) (scenescatter.NavAreaTags, []Material, error) {
	known := map[string]bool{Unwalkable: true}
	for _, a := range Builtin() {
		known[a.Name] = true
	}
	for _, r := range opts.Map {
		known[r.Area] = true
	}
	for name := range opts.Costs {
		if !known[name] {
			return scenescatter.NavAreaTags{}, nil, fmt.Errorf("-area-cost %s: unknown area (built in: %s; add others with -area-map)", name, strings.Join(builtinNames(), ", "))
		}
	}

	mats := materials(in, opts.Map)
	used := map[string]bool{}
	for _, mi := range in.TriMaterial {
		used[mats[mi].Area] = true
	}
	var areas []scenescatter.NavArea
	for _, a := range Builtin() {
		if used[a.Name] {
			areas = append(areas, a)
		}
	}
	for _, r := range opts.Map {
		if used[r.Area] && r.Area != Unwalkable && !slices.ContainsFunc(areas, func(a scenescatter.NavArea) bool { return a.Name == r.Area }) {
			areas = append(areas, scenescatter.NavArea{Name: r.Area, Cost: 1})
		}
	}
	if len(areas) == 0 {
		areas = Builtin()[:1]
	}
	for i := range areas {
		if c, ok := opts.Costs[areas[i].Name]; ok {
			areas[i].Cost = c
		}
	}
	tags := scenescatter.NavAreaTags{Areas: areas, Tri: make([]int, len(in.TriMaterial)), Ground: kinds(in, mats)}
	for ti, mi := range in.TriMaterial {
		tags.Tri[ti] = slices.IndexFunc(areas, func(a scenescatter.NavArea) bool { return a.Name == mats[mi].Area })
		if mats[mi].Area == Unwalkable {
			tags.Tri[ti] = scenescatter.NavAreaUnwalkable
		}
	}
	return tags, mats, nil
}

func builtinNames() []string {
	var out []string
	for _, a := range Builtin() {
		out = append(out, a.Name)
	}
	return out
}
