// Package navarea gives `kiln navmesh` its area types: each material's area, from the surface `kiln surfacetype` tagged it with or its name, the per-area costs, and the Godot, Unity and Unreal files that carry the areas into an engine.
package navarea

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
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

// surfaceAreas maps `kiln surfacetype` surfaces to areas; a surface not listed is walk. Water is unwalkable because a water plane usually covers a bed an agent would otherwise walk across on top of it; map it to water to wade.
var surfaceAreas = map[string]string{
	"concrete": "road",
	"gravel":   "road",
	"sand":     "rough",
	"snow":     "rough",
	"ice":      "hazard",
	"water":    Unwalkable,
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
	Name    string `json:"name"`
	Surface string `json:"surface"`
	// From is where the surface came from: tag (extras.kiln_surface), name (the words of the material's name, as `kiln surfacetype -auto` reads them) or map, when an -area-map glob chose the area.
	From string `json:"from"`
	Area string `json:"area"`
	Rule string `json:"rule,omitempty"`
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

	mats := make([]Material, len(in.Materials))
	for i, m := range in.Materials {
		mat := Material{Name: m.Name, Surface: m.Surface, From: "tag"}
		if mat.Surface == "" {
			mat.Surface, mat.From = authorglb.InferSurface(m.Name), "name"
		}
		mat.Area = Walk
		if a, ok := surfaceAreas[mat.Surface]; ok {
			mat.Area = a
		}
		lower := strings.ToLower(m.Name)
		for _, r := range opts.Map {
			if ok, _ := path.Match(strings.ToLower(r.Glob), lower); ok {
				mat.Area, mat.From, mat.Rule = r.Area, "map", r.Glob
				break
			}
		}
		mats[i] = mat
	}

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
	tags := scenescatter.NavAreaTags{Areas: areas, Tri: make([]int, len(in.TriMaterial))}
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
