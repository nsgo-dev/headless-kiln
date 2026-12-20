// Package navmesh2d bakes the 2D navigation meshes kiln tilemap and kiln spritephysics write with -navmesh, as Godot's NavigationPolygon bake does, in NSGo Game's own versioned navmesh YAML: it hands a level's walkable outlines, tagged regions and obstacles to NSGo Game's navbake, which shrinks the walkable area by the agent's radius and cuts it into convex polygons, and adds what navbake leaves to its caller: a grid precision that fits the level, the islands the walkable area splits into as a diagnostic, the longest path from a start point and a preview picture.
package navmesh2d

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// MaxRadius bounds an agent's radius, in world units (pixels).
const MaxRadius = 4096

// maxSteps is the largest coordinate, in grid steps, Bake lets a level reach: half of the 2^24 navbake holds exactly, so the obstacles grown by the radius stay inside it too.
const maxSteps = 1 << 23

// Result is a baked mesh: Mesh as navbake.Parse reads it back, YAML its file, Nav the pathfind.NavMesh a game searches, and Islands the polygons of Nav each connected walkable region holds, largest first.
type Result struct {
	Mesh    *navbake.Mesh
	YAML    []byte
	Nav     *pathfind.NavMesh
	Islands [][]int
}

// Report is the JSON report of a baked mesh: its file, the agent radius it was baked for, its polygons, those of them tagged as doors, the islands its walkable area splits into and the preview picture, when one was drawn.
type Report struct {
	File     string  `json:"file"`
	Radius   float64 `json:"radius"`
	Polygons int     `json:"polygons"`
	Doors    int     `json:"doorPolygons,omitempty"`
	Islands  int     `json:"islands"`
	Preview  string  `json:"preview,omitempty"`
}

// Report reports r written to file.
func (r *Result) Report(file string) *Report {
	rep := &Report{File: file, Radius: float64(r.Mesh.Radius), Polygons: r.Nav.PolygonCount(), Islands: len(r.Islands)}
	for i := range rep.Polygons {
		if r.Nav.PolygonArea(i) == pathfind.NavAreaDoor {
			rep.Doors++
		}
	}
	return rep
}

// Bake bakes src for an agent of radius world units and encodes the mesh, on the finest power-of-two grid from navbake.DefaultPrecision up that holds every coordinate of src grown by the radius.
func Bake(src navbake.Source, radius float64) (*Result, error) {
	if !(radius >= 0) || radius > MaxRadius {
		return nil, fmt.Errorf("navmesh: radius %v must be from 0 to %d", radius, MaxRadius)
	}
	extent := 0.0
	grow := func(polys ...[]core.Point) {
		for _, p := range polys {
			for _, v := range p {
				extent = max(extent, math.Abs(float64(v.X)), math.Abs(float64(v.Y)))
			}
		}
	}
	grow(src.Outlines...)
	grow(src.Obstacles...)
	for _, r := range src.Regions {
		grow(r.Polygon)
	}
	step := float64(navbake.DefaultPrecision)
	for (extent+radius)/step > maxSteps {
		step *= 2
	}
	mesh, err := navbake.Bake(src, navbake.Agent{Radius: float32(radius)}, navbake.Options{Precision: float32(step)})
	if err != nil {
		return nil, fmt.Errorf("navmesh: %w", err)
	}
	data, err := mesh.Encode()
	if err != nil {
		return nil, fmt.Errorf("navmesh: %w", err)
	}
	nav := mesh.NavMesh()
	return &Result{Mesh: mesh, YAML: data, Nav: nav, Islands: Islands(nav)}, nil
}

// Islands groups nav's polygons into the regions an edge or off-mesh link connects, either way: each island's polygon indices ascending, the islands by area, largest first, and then by their first polygon.
func Islands(nav *pathfind.NavMesh) [][]int {
	n := nav.PolygonCount()
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := range n {
		for _, j := range nav.Neighbors(i) {
			a, b := find(i), find(j)
			if a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	byRoot := map[int][]int{}
	var roots []int
	for i := range n {
		r := find(i)
		if _, ok := byRoot[r]; !ok {
			roots = append(roots, r)
		}
		byRoot[r] = append(byRoot[r], i)
	}
	islands := make([][]int, len(roots))
	for k, r := range roots {
		islands[k] = byRoot[r]
	}
	areas := make(map[int]float64, len(islands))
	for _, isl := range islands {
		areas[isl[0]] = IslandArea(nav, isl)
	}
	slices.SortStableFunc(islands, func(a, b []int) int {
		if c := cmp.Compare(areas[b[0]], areas[a[0]]); c != 0 {
			return c
		}
		return cmp.Compare(a[0], b[0])
	})
	return islands
}

// IslandArea is the area of the polygons of nav that island lists.
func IslandArea(nav *pathfind.NavMesh, island []int) float64 {
	total := 0.0
	for _, i := range island {
		p := nav.Polygon(i)
		a := 0.0
		for k, v := range p {
			w := p[(k+1)%len(p)]
			a += float64(v.X)*float64(w.Y) - float64(w.X)*float64(v.Y)
		}
		total += math.Abs(a) / 2
	}
	return total
}

// Centroid is the mean of polygon i's vertices, which lies inside it since navbake's polygons are convex.
func Centroid(nav *pathfind.NavMesh, i int) core.Point {
	p := nav.Polygon(i)
	var x, y float64
	for _, v := range p {
		x += float64(v.X)
		y += float64(v.Y)
	}
	n := float64(len(p))
	return core.Point{X: core.Points(x / n), Y: core.Points(y / n)}
}

// Diagnostics reports what an agent cannot do on r's mesh: navmesh-empty, an error, when the radius leaves no walkable area, and navmesh-islands, a warning, when the walkable area splits into islands that no edge or link joins, so an agent on one never reaches the others.
func Diagnostics(r *Result, radiusFlag string) []diag.Diagnostic {
	if len(r.Islands) == 0 {
		return []diag.Diagnostic{{
			Severity: diag.Error, Code: diag.CodeNavmeshEmpty, Stage: diag.StageBake,
			Message: fmt.Sprintf("the navmesh has no walkable area left at radius %g", r.Mesh.Radius),
			Fix:     fmt.Sprintf("lower %s below half the width of the narrowest open space, or open the level up", radiusFlag),
		}}
	}
	if len(r.Islands) == 1 {
		return nil
	}
	total := 0.0
	for _, isl := range r.Islands {
		total += IslandArea(r.Nav, isl)
	}
	main := IslandArea(r.Nav, r.Islands[0])
	at := ""
	for k, isl := range r.Islands[1:] {
		if k == 4 {
			at += fmt.Sprintf(" and %d more", len(r.Islands)-5)
			break
		}
		c := Centroid(r.Nav, isl[0])
		at += fmt.Sprintf(" (%.0f, %.0f)", float64(c.X), float64(c.Y))
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeNavmeshIslands, Stage: diag.StageBake,
		Message: fmt.Sprintf("the navmesh's walkable area splits into %d islands no edge or link joins: the largest holds %.0f%% of it, and an agent there never reaches the others, at%s", len(r.Islands), 100*main/total, at),
		Fix:     fmt.Sprintf("widen the gaps narrower than twice %s, lower it, or join the islands in the game with off-mesh links", radiusFlag),
	}}
}

// LongestPath is the path on nav from start, or the nearest point of the mesh to it, to the centroid of the polygon of its island the path to which is longest, and false when the mesh is empty.
func LongestPath(nav *pathfind.NavMesh, start core.Point) ([]core.Point, bool) {
	from, p, ok := nav.NearestPolygon(start)
	if !ok {
		return nil, false
	}
	var best []core.Point
	bestLen := -1.0
	for _, isl := range Islands(nav) {
		if !slices.Contains(isl, from) {
			continue
		}
		for _, i := range isl {
			path, ok := nav.FindPath(p, Centroid(nav, i))
			if !ok {
				continue
			}
			if l := PathLength(path); l > bestLen {
				best, bestLen = path, l
			}
		}
	}
	return best, best != nil
}

// PathLength is the length of path.
func PathLength(path []core.Point) float64 {
	l := 0.0
	for k := 1; k < len(path); k++ {
		l += math.Hypot(float64(path[k].X-path[k-1].X), float64(path[k].Y-path[k-1].Y))
	}
	return l
}
