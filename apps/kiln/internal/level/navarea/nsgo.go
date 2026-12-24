package navarea

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// NSGoAgent names the one agent type -engine nsgo writes a mesh for: the agent NSGo Game bakes for when game.yaml declares none.
const NSGoAgent = project.DefaultNavAgent

// NSGoAreas is <stem>.navmesh.areas.json, the areas and costs NSGo Game's navigation mesh file has no place for. PolygonAreas holds one NavArea per polygon of the pathfind3d.NavMesh that navbake3d's Mesh.NavMesh builds, which makes one polygon of each polygon in the file, in file order (one of each detail triangle before NSGo Game #4389), so a game sets them with SetPolygonArea and searches with a NavFilter whose AreaCosts are Areas' costs.
type NSGoAreas struct {
	NavMesh      string     `json:"navMesh"`
	Agent        string     `json:"agent"`
	Areas        []NSGoArea `json:"areas"`
	PolygonAreas []int      `json:"polygonAreas"`
}

// NSGoArea is one kiln area as an NSGo Game NavArea ID and its cost multiplier per metre.
type NSGoArea struct {
	Name string  `json:"name"`
	ID   int     `json:"id"`
	Cost float64 `json:"cost"`
}

// nsgoAreaIDs are NSGo Game's named NavAreas for kiln's built-in areas and the area names that match them; any other area takes the next free ID from nsgoFirstCustomArea.
var nsgoAreaIDs = map[string]pathfind3d.NavArea{
	Walk:       pathfind3d.NavAreaDefault,
	"road":     pathfind3d.NavAreaRoad,
	"grass":    pathfind3d.NavAreaGrass,
	"rough":    pathfind3d.NavAreaMud,
	"mud":      pathfind3d.NavAreaMud,
	"water":    pathfind3d.NavAreaWater,
	"door":     pathfind3d.NavAreaDoor,
	"hazard":   pathfind3d.NavAreaHazard,
	"jump":     pathfind3d.NavAreaJump,
	"climb":    pathfind3d.NavAreaClimb,
	"teleport": pathfind3d.NavAreaTeleport,
}

// nsgoFirstCustomArea is the first NavArea ID after NSGo Game's named ones.
const nsgoFirstCustomArea = pathfind3d.NavAreaTeleport + 1

// nsgoMinTriangle2 is the smallest squared doubled area, in m^4, of a triangle -engine nsgo keeps, well above the 1e-10 pathfind3d's buildNavMesh skips a polygon under, so every polygon written with a triangle stays a polygon of the runtime mesh and PolygonAreas lines up with it.
const nsgoMinTriangle2 = 1e-8

// nsgoStepInset is how far into each polygon, in metres, a step's off-mesh link starts and ends, so each end lies inside the polygon it belongs to.
const nsgoStepInset = 0.05

// NSGoFiles returns the NSGo Game files of nm, named after stem: <stem>.navmesh.yaml, a navbake3d file (version 1, as navbake3d.Parse reads) with one mesh for agent NSGoAgent and every kiln step connection as an off-mesh link; with areas <stem>.navmesh.areas.json, the NSGoAreas the game applies to the mesh; and <stem>.navmesh.scene.yaml, a scene whose navMesh names the mesh by its path from the output directory. The diagnostics say what the files carry differently from kiln's mesh.
func NSGoFiles(nm *scenescatter.NavMeshData, agent Agent, stem string) ([]File, []diag.Diagnostic, error) {
	var ds []diag.Diagnostic
	add := func(sev, field, msg, fix string) {
		ds = append(ds, diag.Diagnostic{Severity: sev, Code: diag.CodeNavmeshNSGo, Stage: diag.StageExport, File: stem + ".navmesh.yaml", Field: field, Message: msg, Fix: fix})
	}

	areaIDs := map[string]pathfind3d.NavArea{}
	var areas []NSGoArea
	used := map[pathfind3d.NavArea]bool{}
	next := int(nsgoFirstCustomArea)
	for _, a := range nm.Areas {
		id, ok := nsgoAreaIDs[a.Name]
		if !ok || used[id] {
			for next <= math.MaxUint8 && used[pathfind3d.NavArea(next)] {
				next++
			}
			if next > math.MaxUint8 {
				return nil, nil, fmt.Errorf("navmesh: -engine nsgo: too many areas, NSGo Game's NavArea is one byte")
			}
			id = pathfind3d.NavArea(next)
		}
		used[id], areaIDs[a.Name] = true, id
		areas = append(areas, NSGoArea{Name: a.Name, ID: int(id), Cost: a.Cost})
	}

	nsgoAgent, agentDs := nsgoAgentType(agent)
	for _, d := range agentDs {
		add(diag.Warning, d[0], d[1], "give kiln navmesh a positive value for it, or set the agent's own value in the game")
	}

	mesh := navbake3d.Mesh{Agent: nsgoAgent}
	vertIndex := map[int]int{}
	vertex := func(vi int) int {
		if i, ok := vertIndex[vi]; ok {
			return i
		}
		v := nm.Vertices[vi]
		vertIndex[vi] = len(mesh.Vertices)
		mesh.Vertices = append(mesh.Vertices, navbake3d.Point{float32(v[0]), float32(v[1]), float32(v[2])})
		return vertIndex[vi]
	}
	var polyAreas []int
	// outline holds each kiln polygon's corners as written, counter-clockwise from above, nil for a polygon left out.
	outline := make([][][3]float64, len(nm.Polys))
	maxVerts, split, dropped, slivers := 3, 0, 0, 0
	for pi := range nm.Polys {
		p := &nm.Polys[pi]
		vs := nsgoCorners(p.Vertices)
		if len(vs) < 3 {
			dropped++
			continue
		}
		pts := make([][3]float64, len(vs))
		for k, vi := range vs {
			v := nm.Vertices[vi]
			pts[k] = [3]float64{float64(float32(v[0])), float64(float32(v[1])), float64(float32(v[2]))}
		}
		if newellY(pts) < 0 {
			for i, j := 0, len(vs)-1; i < j; i, j = i+1, j-1 {
				vs[i], vs[j] = vs[j], vs[i]
				pts[i], pts[j] = pts[j], pts[i]
			}
		}
		id := int(areaIDs[polyArea(p)])
		pieces := nsgoPieces(len(vs))
		if len(pieces) > 1 {
			split++
		}
		kept := false
		for _, piece := range pieces {
			var poly navbake3d.Polygon
			for _, k := range piece {
				poly.Vertices = append(poly.Vertices, vertex(vs[k]))
			}
			for j := 1; j+1 < len(piece); j++ {
				if triangle2(pts[piece[0]], pts[piece[j]], pts[piece[j+1]]) < nsgoMinTriangle2 {
					slivers++
					continue
				}
				poly.Triangles = append(poly.Triangles, navbake3d.Triangle{0, j, j + 1})
			}
			if len(poly.Triangles) == 0 {
				continue
			}
			kept = true
			polyAreas = append(polyAreas, id)
			maxVerts = max(maxVerts, len(piece))
			mesh.Polygons = append(mesh.Polygons, poly)
		}
		if kept {
			outline[pi] = pts
		} else {
			dropped++
		}
	}
	if dropped > 0 || slivers > 0 {
		add(diag.Warning, "polygons", fmt.Sprintf("%d polygons and %d sliver triangles under %g m^2 left out, since NSGo Game's pathfind3d skips a degenerate polygon (pathfind3d/navmesh.go:272 in NSGo Game v0.7.0) and the area list would no longer line up", dropped, slivers, math.Sqrt(nsgoMinTriangle2)/2), "")
	}
	if split > 0 {
		add(diag.Info, "polygons", fmt.Sprintf("%d polygons with more than %d corners split into fans, as navbake3d allows no more (navbake3d/config.go:43 in NSGo Game v0.7.0)", split, navbake3d.MaxVertsPerPolyLimit), "")
	}

	// pathfind3d joins polygons only along a shared 3D edge (pathfind3d/navmesh.go:431 findSharedPortal in NSGo Game v0.7.0), so a kiln step between ledges at different heights becomes a two-way off-mesh link from just inside one to just inside the other.
	for a := range nm.Polys {
		for _, b := range nm.Polys[a].Neighbors {
			if b <= a || outline[a] == nil || outline[b] == nil || nsgoSharesEdge(outline[a], outline[b]) {
				continue
			}
			pa, pb := &nm.Polys[a], &nm.Polys[b]
			start, end := pa.Centroid, pb.Centroid
			if mid, _, ok := nm.NavPortal(a, b); ok {
				start, end = nsgoInset(mid, pa), nsgoInset(mid, pb)
			}
			mesh.Links = append(mesh.Links, navbake3d.OffMeshLink{
				Start:         navbake3d.Point{float32(start[0]), float32(start[1]), float32(start[2])},
				End:           navbake3d.Point{float32(end[0]), float32(end[1]), float32(end[2])},
				Radius:        nsgoStepInset,
				Bidirectional: true,
				Area:          areaIDs[polyArea(pa)],
				UserData:      "step",
			})
		}
	}
	if len(mesh.Links) > 0 {
		add(diag.Info, "meshes[0].links", fmt.Sprintf("%d step connections written as two-way off-mesh links, since NSGo Game joins polygons only along a shared 3D edge (pathfind3d/navmesh.go:431 in NSGo Game v0.7.0)", len(mesh.Links)), "")
	}

	f := &navbake3d.File{
		Version: navbake3d.FormatVersion,
		// Kiln builds its polygons from the level's triangles without a heightfield, so the voxel settings are navbake3d's defaults, recorded because the format requires each to be positive (navbake3d/config.go:145 in NSGo Game v0.7.0); the runtime mesh never reads them.
		Settings: navbake3d.Settings{
			CellSize:               navbake3d.DefaultCellSize,
			CellHeight:             navbake3d.DefaultCellHeight,
			MinRegionArea:          navbake3d.DefaultMinRegionArea,
			MaxEdgeLength:          navbake3d.DefaultMaxEdgeLength,
			MaxSimplificationError: navbake3d.DefaultMaxSimplificationError,
			MaxVertsPerPoly:        maxVerts,
			DetailSampleDistance:   navbake3d.DefaultDetailSampleDistance,
			DetailSampleMaxError:   navbake3d.DefaultDetailSampleMaxError,
			LayerMask:              navbake3d.LayerAll,
		},
		Meshes: []navbake3d.Mesh{mesh},
	}
	data, err := navbake3d.Encode(f)
	if err != nil {
		return nil, nil, fmt.Errorf("navmesh: -engine nsgo: %w", err)
	}
	files := []File{{Name: stem + ".navmesh.yaml", Data: data}}

	if len(areas) > 0 {
		// The areas and their costs go beside the mesh. navbake3d polygons carry an area now (Polygon.Area, pkg/pathfind3d/navbake3d/format.go:92); writing them into the mesh is pending because kiln's sidecar, which the docs tell games to read, also carries the costs and still has no scene field to go in (https://github.com/nsgo-dev/nsgo-game/issues/4227).
		data, err := encodeJSON(NSGoAreas{NavMesh: stem + ".navmesh.yaml", Agent: NSGoAgent, Areas: areas, PolygonAreas: polyAreas})
		if err != nil {
			return nil, nil, err
		}
		files = append(files, File{Name: stem + ".navmesh.areas.json", Data: data})
		add(diag.Info, "polygons", fmt.Sprintf("NSGo Game's navigation mesh file has no polygon areas (navbake3d/format.go:72 in NSGo Game v0.7.0), so the %d areas and their costs are in %s.navmesh.areas.json", len(areas), stem), "after Mesh.NavMesh, call SetPolygonArea(i, polygonAreas[i]) for each polygon and search with a NavFilter whose AreaCosts map each area's id to its cost")
	}

	scene := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: stem + " navigation", NavMesh: stem + ".navmesh.yaml"}
	if err := sceneformat.Validate(scene); err != nil {
		return nil, nil, fmt.Errorf("navmesh: -engine nsgo scene: %w", err)
	}
	sdata, err := sceneformat.Encode(scene)
	if err != nil {
		return nil, nil, fmt.Errorf("navmesh: -engine nsgo scene: %w", err)
	}
	files = append(files, File{Name: stem + ".navmesh.scene.yaml", Data: sdata})
	return files, ds, nil
}

// nsgoAgentType is agent as the navbake3d agent type NSGoAgent, with the field path and message of each value it records in place of a zero, where kiln reads 0 as no erosion, no headroom check, no steps or flat ground only. Height and MaxClimb set the runtime mesh's VerticalTolerance, so a missing height takes navbake3d's default rather than a sliver. A navbake3d File reads a zero radius or maxClimb as kiln does now (pkg/pathfind3d/navbake3d/config.go:58-64); recording zeros as they are is pending with the area migration (https://github.com/nsgo-dev/nsgo-game/issues/4227).
func nsgoAgentType(agent Agent) (navbake3d.AgentType, [][2]string) {
	var notes [][2]string
	val := func(field string, v float64, placeholder float32) float32 {
		if v > 0 {
			return float32(v)
		}
		notes = append(notes, [2]string{"meshes[0].agent." + field, fmt.Sprintf("agent %s 0 recorded as %g, since navbake3d requires a positive %s (navbake3d/config.go:177 in NSGo Game v0.7.0); the polygons are kiln's either way", field, placeholder, field)})
		return placeholder
	}
	return navbake3d.AgentType{
		Name:     NSGoAgent,
		Radius:   val("radius", agent.Radius, 1e-3),
		Height:   val("height", agent.Height, navbake3d.DefaultAgentHeight),
		MaxSlope: val("maxSlope", agent.MaxSlope, 1e-3),
		MaxClimb: val("maxClimb", agent.MaxClimb, 1e-3),
	}, notes
}

// nsgoCorners returns vs without a corner that repeats the one before it, as navbake3d refuses a repeated vertex index.
func nsgoCorners(vs []int) []int {
	out := make([]int, 0, len(vs))
	for _, v := range vs {
		if len(out) > 0 && out[len(out)-1] == v {
			continue
		}
		out = append(out, v)
	}
	for len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	return out
}

// nsgoPieces splits a convex polygon of n corners into fans of at most navbake3d.MaxVertsPerPolyLimit corners, each starting at corner 0.
func nsgoPieces(n int) [][]int {
	limit := navbake3d.MaxVertsPerPolyLimit
	if n <= limit {
		piece := make([]int, n)
		for i := range piece {
			piece[i] = i
		}
		return [][]int{piece}
	}
	var out [][]int
	for k := 1; k+1 < n; k += limit - 2 {
		piece := []int{0}
		for j := k; j < n && j <= k+limit-2; j++ {
			piece = append(piece, j)
		}
		out = append(out, piece)
	}
	return out
}

// newellY is the Y of the Newell normal of the loop pts: positive when it winds counter-clockwise seen from above.
func newellY(pts [][3]float64) float64 {
	var y float64
	for i, a := range pts {
		b := pts[(i+1)%len(pts)]
		y += (a[2] - b[2]) * (a[0] + b[0])
	}
	return y
}

// triangle2 is the squared length of the cross product of triangle abc's edges, four times its squared area.
func triangle2(a, b, c [3]float64) float64 {
	u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	v := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	x, y, z := u[1]*v[2]-u[2]*v[1], u[2]*v[0]-u[0]*v[2], u[0]*v[1]-u[1]*v[0]
	return x*x + y*y + z*z
}

// nsgoSharesEdge reports whether loops a and b, each counter-clockwise from above, have edges that run opposite along one 3D line over more than 1e-4 m, as pathfind3d's findSharedPortal joins its polygons (1e-3 m off the line, NSGo Game v0.7.0 pathfind3d/navmesh.go:64).
func nsgoSharesEdge(a, b [][3]float64) bool {
	const eps, minWidth = 1e-3, 1e-4
	for i := range a {
		a0, a1 := a[i], a[(i+1)%len(a)]
		d := [3]float64{a1[0] - a0[0], a1[1] - a0[1], a1[2] - a0[2]}
		l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		if l < minWidth {
			continue
		}
		u := [3]float64{d[0] / l, d[1] / l, d[2] / l}
		along := func(p [3]float64) (float64, bool) {
			w := [3]float64{p[0] - a0[0], p[1] - a0[1], p[2] - a0[2]}
			t := w[0]*u[0] + w[1]*u[1] + w[2]*u[2]
			r := [3]float64{w[0] - t*u[0], w[1] - t*u[1], w[2] - t*u[2]}
			return t, math.Sqrt(r[0]*r[0]+r[1]*r[1]+r[2]*r[2]) <= eps
		}
		for j := range b {
			b0, b1 := b[j], b[(j+1)%len(b)]
			e := [3]float64{b1[0] - b0[0], b1[1] - b0[1], b1[2] - b0[2]}
			if e[0]*d[0]+e[1]*d[1]+e[2]*d[2] >= 0 {
				continue
			}
			t0, on0 := along(b0)
			t1, on1 := along(b1)
			if !on0 || !on1 {
				continue
			}
			if math.Min(l, math.Max(t0, t1))-math.Max(0, math.Min(t0, t1)) > minWidth {
				return true
			}
		}
	}
	return false
}

// nsgoInset moves mid, a point on p's edge, nsgoStepInset toward p's centroid in XZ, at the height of p's plane there.
func nsgoInset(mid [3]float64, p *scenescatter.NavPoly) [3]float64 {
	c, n := p.Centroid, p.Normal
	dx, dz := c[0]-mid[0], c[2]-mid[2]
	x, z := mid[0], mid[2]
	if d := math.Hypot(dx, dz); d > 1e-9 {
		t := math.Min(nsgoStepInset, 0.5*d) / d
		x, z = x+dx*t, z+dz*t
	}
	y := c[1]
	if math.Abs(n[1]) > 1e-9 {
		y = c[1] - (n[0]*(x-c[0])+n[2]*(z-c[2]))/n[1]
	}
	return [3]float64{x, y, z}
}
