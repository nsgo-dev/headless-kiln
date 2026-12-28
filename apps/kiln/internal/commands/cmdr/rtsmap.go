package cmdr

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/rtsmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// RtsmapCommand writes the NSGo Game RTS grid, fog and minimap of a 3D level.
var RtsmapCommand = &clikit.Command{
	Name:    "rtsmap",
	Args:    "<level.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Sample a 3D level into the grids an NSGo Game RTS or tactics game runs on: walkable and buildable cells, cliff levels and ramps, start and resource locations and vision blockers, written as an rts.Map, its pkg/fog snapshot, a top-down minimap and optionally a Tiled map",
	Define:  rtsmapDefine,
}

const (
	defaultStartNames    = "start,start_*,start.*,start-*,player_start*,playerstart*"
	defaultResourceNames = "resource,resource_*,resource.*,resource-*"
)

type rtsmapResult struct {
	clikit.Result
	Input          string         `json:"input"`
	Map            string         `json:"map,omitempty"`
	Tiled          string         `json:"tiled,omitempty"`
	Fog            string         `json:"fog,omitempty"`
	Minimap        string         `json:"minimap,omitempty"`
	Cols           int            `json:"cols"`
	Rows           int            `json:"rows"`
	Cell           float64        `json:"cell"`
	Origin         [2]float64     `json:"origin"`
	BaseHeight     float64        `json:"baseHeight"`
	LevelHeight    float64        `json:"levelHeight"`
	Levels         int            `json:"levels"`
	Walkable       int            `json:"walkable"`
	Buildable      int            `json:"buildable"`
	Obstacles      int            `json:"obstacles"`
	Cliffs         int            `json:"cliffs"`
	VisionBlockers int            `json:"visionBlockers"`
	Ramps          int            `json:"ramps"`
	SteepSteps     int            `json:"steepSteps,omitempty"`
	OffNav         int            `json:"offNav,omitempty"`
	Terrain        []string       `json:"terrain,omitempty"`
	Markers        []rtsmapMarker `json:"markers"`
}

type rtsmapMarker struct {
	rtsmap.Placed
	Walkable  bool `json:"walkable"`
	Buildable bool `json:"buildable"`
	Level     int  `json:"level"`
}

func rtsmapDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	o := rtsmap.DefaultOptions()
	var (
		outDir, name, navPath, terrain, starts, resources string
		minimapCell                                       int
		asJSON, tiled                                     bool
	)
	fs.StringVar(&outDir, "o", ".", "output `dir` for <name>.rts.yaml, <name>.fog.json and <name>.minimap.png")
	fs.StringVar(&name, "name", "", "file `name` of the outputs (default the input's file name without its extensions)")
	fs.Float64Var(&o.Cell, "cell", o.Cell, "cell side in world `units`; X is the column and Z the row")
	fs.IntVar(&o.Samples, "samples", o.Samples, fmt.Sprintf("vertical rays along each side of a cell (1-%d)", rtsmap.MaxSamples))
	fs.Float64Var(&o.WalkSlope, "walk-slope", o.WalkSlope, "steepest walkable ground in `degrees`; steeper ground, and steps taller than -step and steeper than this, are cliffs")
	fs.Float64Var(&o.BuildSlope, "build-slope", o.BuildSlope, "steepest buildable ground in `degrees`")
	fs.Float64Var(&o.Step, "step", o.Step, "tallest `height` between neighbouring rays a unit steps up, as on stairs")
	fs.Float64Var(&o.ObstacleHeight, "obstacle-height", o.ObstacleHeight, "`height` above the ground at which geometry blocks a cell")
	fs.Float64Var(&o.AgentHeight, "agent-height", o.AgentHeight, "clearance a unit needs: closed geometry wholly above this `height`, such as a closed canopy or bridge, blocks nothing, while a one-sided upward plane counts as solid down to the ground")
	fs.Float64Var(&o.BlockerHeight, "blocker-height", o.BlockerHeight, "`height` above the ground an obstacle reaches to block vision")
	fs.Float64Var(&o.LevelHeight, "level-height", o.LevelHeight, fmt.Sprintf("`height` of one cliff level; the ground may rise at most %d levels above its lowest cell", rtsmap.MaxLevel))
	fs.StringVar(&terrain, "terrain", "", "comma-separated object name `globs`, matched case-insensitively, that are the ground: their highest upward face is the ground and every other object stands on it, so a raised plateau is a cliff level rather than an obstacle (default none: the lowest upward face is the ground)")
	fs.StringVar(&starts, "starts", defaultStartNames, "comma-separated node name `globs`, matched case-insensitively, that mark start locations")
	fs.StringVar(&resources, "resources", defaultResourceNames, "comma-separated node name `globs`, matched case-insensitively, that mark resource locations")
	fs.StringVar(&navPath, "navmesh", "", "kiln navmesh -o JSON `file`: a cell is walkable only when its centre lies on the navigation mesh")
	fs.IntVar(&minimapCell, "minimap-cell", 4, "minimap `pixels` per cell (1-64)")
	fs.BoolVar(&tiled, "tiled", false, "also write <name>.tmj, the grid as a Tiled map whose tile flags and properties a game turns into a pathfind.Grid itself")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("rtsmap needs one level: a model (.glb, .gltf, .obj, .stl, .fbx) or a scene (.scene.yaml)")
		}
		in := args[0]
		if err := o.Validate(); err != nil {
			return clikit.Usagef("%v", err)
		}
		if minimapCell < 1 || minimapCell > 64 {
			return clikit.Usagef("-minimap-cell must lie in 1..64, got %d", minimapCell)
		}
		if name == "" {
			name = rtsmapStem(in)
		}
		if name == "" || strings.ContainsAny(name, `/\`) {
			return clikit.Usagef("-name %q must be a plain file name", name)
		}
		terrainGlobs, startGlobs, resourceGlobs := rtsmapSplitLower(terrain), rtsmapSplitLower(starts), rtsmapSplitLower(resources)
		for _, list := range [][]string{terrainGlobs, startGlobs, resourceGlobs} {
			for _, g := range list {
				if _, err := path.Match(g, ""); err != nil {
					return clikit.Usagef("bad glob %q", g)
				}
			}
		}

		doc := rtsmapResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "rtsmap", Diagnostics: []diag.Diagnostic{}}, Input: in, Markers: []rtsmapMarker{}}
		sc, err := rtsmapLoad(in, &doc)
		if err != nil {
			return err
		}
		var input rtsmap.Input
		for _, wm := range sceneclothedit3.WorldMeshes(sc) {
			mesh := rtsmap.Mesh{Object: wm.Object, Terrain: rtsmapMatch(terrainGlobs, wm.Object)}
			for _, t := range wm.Tris {
				mesh.Tris = append(mesh.Tris, [3][3]float64{wm.Verts[t[0]], wm.Verts[t[1]], wm.Verts[t[2]]})
			}
			if mesh.Terrain {
				doc.Terrain = append(doc.Terrain, wm.Object)
			}
			input.Meshes = append(input.Meshes, mesh)
		}
		if len(terrainGlobs) > 0 && len(doc.Terrain) == 0 {
			return clikit.Usagef("-terrain %q matches no object of %s", terrain, in)
		}
		input.Markers = rtsmapMarkers(sc, startGlobs, resourceGlobs)
		if navPath != "" {
			if input.NavTris, err = rtsmapNavTris(navPath); err != nil {
				return err
			}
		}
		m, err := rtsmap.Build(input, o)
		if err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		if px := rtsmap.MinimapCell(m, minimapCell); px != minimapCell {
			return clikit.Usagef("-minimap-cell %d draws the %dx%d-cell map over %d pixels; use at most %d", minimapCell, m.Cols, m.Rows, rtsmap.MaxMinimapPixels, px)
		}
		rtsmapSummary(m, &doc)
		files, err := rtsmap.Encode(m, name, tiled)
		if err != nil {
			return err
		}
		doc.Ramps, doc.SteepSteps = files.Transitions.Ramps, files.Transitions.Steep
		if doc.SteepSteps > 0 {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeRtsmapSteepStep, Stage: diag.StageExport, File: doc.Input,
				Message: fmt.Sprintf("%d pairs of neighbouring walkable cells lie more than one cliff level apart, which the rts.Map's Grid cannot cross, as it ramps only between neighbouring levels", doc.SteepSteps),
				Fix:     "raise -level-height so walkable ground crosses one level at a time, or lower -walk-slope or -step so the rise becomes a cliff",
			})
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		doc.Map = filepath.Join(outDir, name+".rts.yaml")
		doc.Fog = filepath.Join(outDir, name+".fog.json")
		doc.Minimap = filepath.Join(outDir, name+".minimap.png")
		if err := mediaexr.WriteFile(doc.Map, files.Map); err != nil {
			return err
		}
		if tiled {
			doc.Tiled = filepath.Join(outDir, name+".tmj")
			if err := mediaexr.WriteFile(doc.Tiled, files.Tiled); err != nil {
				return err
			}
		}
		if err := mediaexr.WriteFile(doc.Fog, files.Fog); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(doc.Minimap, rtsmap.Minimap(m, minimapCell)); err != nil {
			return err
		}
		diag.Sort(doc.Diagnostics)
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) { rtsmapText(w, &doc) })
	}
}

// rtsmapLoad loads the model or scene at in.
func rtsmapLoad(in string, doc *rtsmapResult) (*sceneclothedit1.Scene, error) {
	lower := strings.ToLower(in)
	for _, suffix := range []string{".sculpt.yaml", ".cad.yaml", ".assembly.yaml"} {
		if strings.HasSuffix(lower, suffix) {
			return nil, clikit.Usagef("rtsmap reads models and scenes; export %s to a .glb first with kiln export", in)
		}
	}
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
	)
	if ext := filepath.Ext(lower); ext == ".yaml" || ext == ".yml" {
		sc, ds, err = sceneclothedit1.Load(in, scenecore2.LoadOptions{})
	} else {
		abs, aerr := filepath.Abs(in)
		if aerr != nil {
			return nil, aerr
		}
		sc, ds, err = sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	}
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", in, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("load %s: it has errors", in)
	}
	return sc, nil
}

// rtsmapMarkers returns the nodes whose names match the start or resource globs, depth first under each layer in name order; a matching node's children are not searched, so a marker's own parts do not count again.
func rtsmapMarkers(sc *sceneclothedit1.Scene, starts, resources []string) []rtsmap.Marker {
	var out []rtsmap.Marker
	var walk func(n *scene3d.Node)
	walk = func(n *scene3d.Node) {
		kind := ""
		switch {
		case rtsmapMatch(starts, n.Name):
			kind = rtsmap.KindStart
		case rtsmapMatch(resources, n.Name):
			kind = rtsmap.KindResource
		}
		if kind != "" {
			p := n.WorldTransform().Pos
			out = append(out, rtsmap.Marker{Name: n.Name, Kind: kind, Pos: [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}})
			return
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	layers := make([]string, 0, len(sc.Built.Layers))
	for l := range sc.Built.Layers {
		layers = append(layers, l)
	}
	sort.Strings(layers)
	for _, l := range layers {
		walk(sc.Built.Layers[l])
	}
	return out
}

// rtsmapNavTris reads a kiln navmesh -o file as triangles, each polygon a fan.
func rtsmapNavTris(p string) ([][3][3]float64, error) {
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var nm scenescatter.NavMeshData
	if err := json.Unmarshal(data, &nm); err != nil {
		return nil, fmt.Errorf("-navmesh %s: %w", p, err)
	}
	tris := [][3][3]float64{}
	for _, poly := range nm.Polys {
		for _, vi := range poly.Vertices {
			if vi < 0 || vi >= len(nm.Vertices) {
				return nil, fmt.Errorf("-navmesh %s: polygon %d names vertex %d of %d", p, poly.ID, vi, len(nm.Vertices))
			}
		}
		for i := 2; i < len(poly.Vertices); i++ {
			tris = append(tris, [3][3]float64{nm.Vertices[poly.Vertices[0]], nm.Vertices[poly.Vertices[i-1]], nm.Vertices[poly.Vertices[i]]})
		}
	}
	return tris, nil
}

func rtsmapSummary(m *rtsmap.Map, doc *rtsmapResult) {
	doc.Cols, doc.Rows, doc.Cell = m.Cols, m.Rows, m.Cell
	doc.Origin = [2]float64{m.OriginX, m.OriginZ}
	doc.BaseHeight, doc.LevelHeight = m.BaseHeight, m.LevelHeight
	doc.Levels = m.MaxLevel() + 1
	for _, c := range m.Cells {
		count := func(n *int, on bool) {
			if on {
				*n++
			}
		}
		count(&doc.Walkable, c.Walkable)
		count(&doc.Buildable, c.Buildable)
		count(&doc.Obstacles, c.Obstacle)
		count(&doc.Cliffs, c.Cliff)
		count(&doc.VisionBlockers, c.VisionBlocker)
		count(&doc.OffNav, c.OffNav)
	}
	for _, p := range m.Markers {
		c := m.At(p.Col, p.Row)
		doc.Markers = append(doc.Markers, rtsmapMarker{Placed: p, Walkable: c.Walkable, Buildable: c.Buildable, Level: c.Level})
		if p.Kind == rtsmap.KindStart && !c.Walkable {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeRtsmapStartBlocked, Stage: diag.StageInspect, File: doc.Input, Object: p.Name,
				Message: fmt.Sprintf("start location %s lies in cell (%d,%d), which is not walkable", p.Name, p.Col, p.Row),
				Fix:     "move the marker onto open ground, or raise -obstacle-height or -walk-slope if the cell should be walkable",
			})
		}
	}
}

func rtsmapText(w io.Writer, doc *rtsmapResult) {
	fmt.Fprintf(w, "%dx%d cells of %g from (%g, %g): %d walkable, %d buildable, %d obstacles, %d cliffs, %d vision blockers, %d levels, %d ramp cells",
		doc.Cols, doc.Rows, doc.Cell, doc.Origin[0], doc.Origin[1], doc.Walkable, doc.Buildable, doc.Obstacles, doc.Cliffs, doc.VisionBlockers, doc.Levels, doc.Ramps)
	if doc.OffNav > 0 {
		fmt.Fprintf(w, ", %d off the navmesh", doc.OffNav)
	}
	fmt.Fprintln(w)
	for _, p := range doc.Markers {
		fmt.Fprintf(w, "%s %s: cell (%d,%d), level %d", p.Kind, p.Name, p.Col, p.Row, p.Level)
		if !p.Walkable {
			fmt.Fprint(w, ", blocked")
		}
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "map: %s\nfog: %s\nminimap: %s\n", doc.Map, doc.Fog, doc.Minimap)
	if doc.Tiled != "" {
		fmt.Fprintf(w, "tiled: %s\n", doc.Tiled)
	}
}

// rtsmapMatch reports whether name matches one of globs, case-insensitively.
func rtsmapMatch(globs []string, name string) bool {
	lower := strings.ToLower(name)
	for _, g := range globs {
		if ok, _ := path.Match(g, lower); ok {
			return true
		}
	}
	return false
}

func rtsmapSplitLower(s string) []string {
	var out []string
	for _, part := range strings.Split(strings.ToLower(s), ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// rtsmapStem is a file's name without its directory and extensions, such as arena for arena.scene.yaml.
func rtsmapStem(p string) string {
	base := filepath.Base(p)
	if i := strings.IndexByte(base, '.'); i > 0 {
		return base[:i]
	}
	return base
}
