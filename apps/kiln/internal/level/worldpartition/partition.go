package worldpartition

import (
	"errors"
	"fmt"
	"math"
	"path"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Model is what one model file of the level covers and costs: its bounds about its own origin and an estimate of the GPU memory its meshes and textures take once loaded.
type Model struct {
	Min, Max  [3]float64
	VRAMBytes int64
}

// Options configures Apply: Models are the level's model files, keyed as ObjectDoc.Model names them; FarGroups the groups whose top-level objects go in the far grid whatever their size, such as kiln hlod's proxies; CellBudget the estimated GPU memory one cell may hold, 0 for no budget.
type Options struct {
	Spec       Spec
	Models     map[string]Model
	FarGroups  []string
	CellBudget int64
	// Resolver loads the models the scene names for NSGo Game's partitioner, as sceneformat.PartitionOptions.Resolver does: game release passes the project's files, so a model object is placed by the centre of the geometry it draws.
	Resolver any
}

// Report is how NSGo Game streams the partitioned level. Cells are the non-empty cells NSGo Game's partitioner makes, in its (grid, z, x) order. Peak is the most estimated GPU memory resident at once with one streaming source at the centre of a non-empty default cell: the cells loaded around it in every grid and the always-loaded objects, each model counted once. Diagnostics are the cells over their object or memory budget, without a file; the caller reports them with its own.
type Report struct {
	Partition    sceneformat.Partition `json:"partition"`
	CellBudget   int64                 `json:"cellBudget,omitempty"`
	Cells        []CellReport          `json:"cells"`
	AlwaysLoaded AlwaysReport          `json:"alwaysLoaded"`
	Objects      []ObjectReport        `json:"objects"`
	Peak         PeakReport            `json:"peak"`
	Diagnostics  []diag.Diagnostic     `json:"-"`

	bounds [4]float64
	models map[string]string
	result *sceneformat.PartitionResult
}

// CellReport is one cell: its grid ("default" or "far"), its coordinates on the XZ plane, the objects it holds (children included), and the estimated GPU memory of its distinct models.
type CellReport struct {
	Grid      string   `json:"grid"`
	X         int      `json:"x"`
	Z         int      `json:"z"`
	Objects   int      `json:"objects"`
	ObjectIDs []string `json:"objectIds"`
	Models    int      `json:"models"`
	VRAMBytes int64    `json:"vramBytes"`
}

// AlwaysReport is what stays loaded wherever the sources are.
type AlwaysReport struct {
	Objects   int      `json:"objects"`
	ObjectIDs []string `json:"objectIds"`
	Models    int      `json:"models"`
	VRAMBytes int64    `json:"vramBytes"`
}

// ObjectReport is where one top-level object streams and why: Grid is "default" or "far", empty for an always-loaded object; Size is the larger side of its XZ bounds.
type ObjectReport struct {
	ID           string     `json:"id"`
	Grid         string     `json:"grid,omitempty"`
	Cell         *[2]int    `json:"cell,omitempty"`
	AlwaysLoaded bool       `json:"alwaysLoaded,omitempty"`
	Reason       string     `json:"reason"`
	Size         float64    `json:"size"`
	Bounds       [4]float64 `json:"bounds"`
	placed       bool
}

// PeakReport is Report.Peak: the memory, the source position (x, z) and the cells loaded there.
type PeakReport struct {
	VRAMBytes int64      `json:"vramBytes"`
	At        [2]float64 `json:"at"`
	Cells     int        `json:"cells"`
}

// gridLabel is a CellKey's grid as reports name it.
func gridLabel(g string) string {
	if g == "" {
		return "default"
	}
	return g
}

// measure is a top-level object's subtree: its world XZ bounds, whether anything in it sits somewhere in the world, and the model files it draws.
type measure struct {
	bounds  [4]float64
	have    bool
	spatial bool
	models  []string
}

// spatialNode reports whether o itself sits somewhere in the world: it draws, lights, emits or collides there.
func spatialNode(o *sceneformat.ObjectDoc) bool {
	if o.Light != nil {
		return o.Light.Kind != sceneformat.LightDirectional
	}
	return o.Model != "" || o.Mesh != "" || o.CSG != nil || o.Terrain != "" || o.GridMap != "" || o.Particles3D != nil || o.Decal != nil || o.Components[sceneformat.Collider3DComponentName] != nil
}

func (m *measure) add(x, z float64) {
	if !m.have {
		m.bounds, m.have = [4]float64{x, z, x, z}, true
		return
	}
	m.bounds = [4]float64{min(m.bounds[0], x), min(m.bounds[1], z), max(m.bounds[2], x), max(m.bounds[3], z)}
}

func measureObject(o *sceneformat.ObjectDoc, models map[string]Model) measure {
	var m measure
	var walk func(o *sceneformat.ObjectDoc, parent math3d.Transform)
	walk = func(o *sceneformat.ObjectDoc, parent math3d.Transform) {
		world := parent.Mul(sceneformat.ObjectLocalTransform3D(o))
		if spatialNode(o) {
			m.spatial = true
			if md, ok := models[o.Model]; ok && o.Model != "" {
				for i := range 8 {
					c := math3d.Vec3{X: float32(pick(i&1 != 0, md.Min[0], md.Max[0])), Y: float32(pick(i&2 != 0, md.Min[1], md.Max[1])), Z: float32(pick(i&4 != 0, md.Min[2], md.Max[2]))}
					p := world.TransformPoint(c)
					m.add(float64(p.X), float64(p.Z))
				}
			} else {
				m.add(float64(world.Pos.X), float64(world.Pos.Z))
			}
		}
		if o.Model != "" && !slices.Contains(m.models, o.Model) {
			m.models = append(m.models, o.Model)
		}
		for i := range o.Children {
			walk(&o.Children[i], world)
		}
	}
	walk(o, math3d.TransformIdentity())
	return m
}

func pick(b bool, lo, hi float64) float64 {
	if b {
		return hi
	}
	return lo
}

func (sp Spec) matches(o *sceneformat.ObjectDoc, layer string) bool {
	for _, mt := range sp.Always {
		switch mt.Kind {
		case "group":
			if slices.Contains(o.Groups, mt.Value) {
				return true
			}
		case "id":
			if ok, _ := path.Match(mt.Value, o.ID); ok {
				return true
			}
		case "layer":
			if layer == mt.Value {
				return true
			}
		}
	}
	return false
}

// Apply partitions doc in place: it sets the partition block from opts.Spec and gives each top-level object, with its subtree, a grid or alwaysLoaded. An object an always= option names, a directional light and an object with nothing placed in the world (a gameplay manager) stay loaded; an object in one of opts.FarGroups goes in the far grid; any other object goes in the default grid when its XZ bounds fit a cell, the far grid when they fit a far cell, and stays loaded otherwise. It then partitions doc with NSGo Game's own PartitionScene, as game release does, and reports the cells it makes.
func Apply(doc *sceneformat.SceneDoc, opts Options) (*Report, error) {
	if doc == nil {
		return nil, errors.New("partition: nil scene")
	}
	sp := opts.Spec
	doc.Partition = sp.Partition()
	rep := &Report{Partition: *doc.Partition.Clone(), CellBudget: opts.CellBudget, models: map[string]string{}}
	first := true
	for li := range doc.Layers {
		layer := &doc.Layers[li]
		for oi := range layer.Objects {
			o := &layer.Objects[oi]
			m := measureObject(o, opts.Models)
			size := 0.0
			if m.have {
				size = max(m.bounds[2]-m.bounds[0], m.bounds[3]-m.bounds[1])
				if first {
					rep.bounds, first = m.bounds, false
				} else {
					rep.bounds = [4]float64{min(rep.bounds[0], m.bounds[0]), min(rep.bounds[1], m.bounds[1]), max(rep.bounds[2], m.bounds[2]), max(rep.bounds[3], m.bounds[3])}
				}
			}
			or := ObjectReport{ID: o.ID, Size: num(size), Bounds: [4]float64{num(m.bounds[0]), num(m.bounds[1]), num(m.bounds[2]), num(m.bounds[3])}, placed: m.have}
			o.Grid, o.AlwaysLoaded = "", false
			switch {
			case sp.matches(o, layer.Name):
				o.AlwaysLoaded, or.Reason = true, "always= option"
			case o.Light != nil && o.Light.Kind == sceneformat.LightDirectional:
				o.AlwaysLoaded, or.Reason = true, "directional light"
			case !m.spatial:
				o.AlwaysLoaded, or.Reason = true, "nothing placed in the world"
			case sp.Far > 0 && slices.ContainsFunc(o.Groups, func(g string) bool { return slices.Contains(opts.FarGroups, g) }):
				o.Grid, or.Reason = FarGrid, "HLOD proxy"
			case size <= sp.CellSize:
				or.Reason = "fits a cell"
			case sp.Far > 0 && size <= sp.Far:
				o.Grid, or.Reason = FarGrid, "larger than a cell"
			case sp.Far > 0:
				o.AlwaysLoaded, or.Reason = true, "larger than a far cell"
			default:
				o.AlwaysLoaded, or.Reason = true, "larger than a cell"
			}
			rep.Objects = append(rep.Objects, or)
			var walk func(o *sceneformat.ObjectDoc)
			walk = func(o *sceneformat.ObjectDoc) {
				if o.Model != "" {
					rep.models[o.ID] = o.Model
				}
				for i := range o.Children {
					walk(&o.Children[i])
				}
			}
			walk(o)
		}
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("partition: %w", err)
	}
	// The cells come from the call game release makes, with the project's models to size each model object.
	res, err := sceneformat.PartitionScene(doc, sceneformat.PartitionOptions{Resolver: opts.Resolver})
	if err != nil {
		return nil, fmt.Errorf("partition: %w", err)
	}
	rep.result = res
	for i := range rep.Objects {
		or := &rep.Objects[i]
		a := res.Assignments[or.ID]
		if a.AlwaysLoaded {
			or.AlwaysLoaded, or.Grid = true, ""
			continue
		}
		or.Grid = gridLabel(a.Grid)
		or.Cell = &[2]int{a.Coord.X, a.Coord.Y}
	}
	vram := func(ids []string) (int, int64) {
		seen := map[string]bool{}
		var total int64
		for _, id := range ids {
			if f, ok := rep.models[id]; ok && !seen[f] {
				seen[f] = true
				total += opts.Models[f].VRAMBytes
			}
		}
		return len(seen), total
	}
	for _, e := range res.Manifest.Cells {
		c := CellReport{Grid: gridLabel(e.Grid), X: e.X, Z: e.Y, Objects: e.ObjectCount, ObjectIDs: slices.Clone(e.ObjectIDs)}
		c.Models, c.VRAMBytes = vram(e.ObjectIDs)
		rep.Cells = append(rep.Cells, c)
		g, _ := doc.Partition.Grid(e.Grid)
		if g.MaxObjectsPerCell > 0 && e.ObjectCount > g.MaxObjectsPerCell {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLevelPartitionCellObjects, Stage: diag.StageExport, Message: fmt.Sprintf("%s cell (%d, %d) holds %d objects, over max=%d", c.Grid, c.X, c.Z, e.ObjectCount, g.MaxObjectsPerCell), Fix: "a smaller cell size, or a higher max"})
		}
		if opts.CellBudget > 0 && c.VRAMBytes > opts.CellBudget {
			rep.Diagnostics = append(rep.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeLevelPartitionCellBudget, Stage: diag.StageExport, Message: fmt.Sprintf("%s cell (%d, %d) needs about %d bytes of GPU memory for %d models, over -cell-budget %d", c.Grid, c.X, c.Z, c.VRAMBytes, c.Models, opts.CellBudget), Fix: "a smaller cell size, lighter models (kiln budgetfit), or a higher -cell-budget"})
		}
	}
	var always []string
	for li := range res.AlwaysLoaded.Layers {
		sceneformat.WalkObjects(res.AlwaysLoaded.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			always = append(always, o.ID)
			return true
		})
	}
	rep.AlwaysLoaded = AlwaysReport{Objects: len(always), ObjectIDs: always}
	if rep.AlwaysLoaded.ObjectIDs == nil {
		rep.AlwaysLoaded.ObjectIDs = []string{}
	}
	rep.AlwaysLoaded.Models, rep.AlwaysLoaded.VRAMBytes = vram(always)
	if rep.Cells == nil {
		rep.Cells = []CellReport{}
	}
	rep.peak(always, opts.Models)
	return rep, nil
}

// peak fills Report.Peak, trying a source at the centre of every non-empty default cell, or of every far cell when the default grid holds nothing.
func (rep *Report) peak(always []string, models map[string]Model) {
	byKey := map[sceneformat.CellKey][]string{}
	for _, e := range rep.result.Manifest.Cells {
		byKey[e.Key()] = e.ObjectIDs
	}
	var at [][2]float64
	for _, grid := range []string{"", FarGrid} {
		g, ok := rep.Partition.Grid(grid)
		if !ok {
			continue
		}
		for _, e := range rep.result.Manifest.Cells {
			if e.Grid == grid {
				at = append(at, [2]float64{(float64(e.X) + 0.5) * g.CellSize, (float64(e.Y) + 0.5) * g.CellSize})
			}
		}
		if len(at) > 0 {
			break
		}
	}
	for i, p := range at {
		keys := rep.LoadedAround(p[0], p[1])
		ids := slices.Clone(always)
		for _, k := range keys {
			ids = append(ids, byKey[k]...)
		}
		seen := map[string]bool{}
		var total int64
		for _, id := range ids {
			if f, ok := rep.models[id]; ok && !seen[f] {
				seen[f] = true
				total += models[f].VRAMBytes
			}
		}
		if i == 0 || total > rep.Peak.VRAMBytes {
			rep.Peak = PeakReport{VRAMBytes: total, At: [2]float64{num(p[0]), num(p[1])}, Cells: len(keys)}
		}
	}
}

// LoadedAround is the non-empty cells of every grid within its load radius of one streaming source at (x, z), sorted by grid and coordinate: what a Streamer settles on there from nothing loaded.
func (rep *Report) LoadedAround(x, z float64) []sceneformat.CellKey {
	return rep.around(x, z, false, false)
}

// around is the cells within the load radius, or with retained the unload radius, of a source at (x, z); with all it keeps cells no object is in.
func (rep *Report) around(x, z float64, retained, all bool) []sceneformat.CellKey {
	have := map[sceneformat.CellKey]bool{}
	for _, e := range rep.result.Manifest.Cells {
		have[e.Key()] = true
	}
	src := []sceneformat.StreamingSource{{X: x, Z: z}}
	var out []sceneformat.CellKey
	for _, g := range rep.Partition.AllGrids() {
		p := g.Partition(rep.Partition.Plane)
		cells := p.Needed(src)
		if retained {
			cells = p.Retained(src)
		}
		for _, c := range cells {
			if k := (sceneformat.CellKey{Grid: g.Name, Coord: c}); all || have[k] {
				out = append(out, k)
			}
		}
	}
	slices.SortFunc(out, func(a, b sceneformat.CellKey) int {
		if a.Grid != b.Grid {
			if a.Grid < b.Grid {
				return -1
			}
			return 1
		}
		if a.Coord.Y != b.Coord.Y {
			return a.Coord.Y - b.Coord.Y
		}
		return a.Coord.X - b.Coord.X
	})
	return out
}

// Result is NSGo Game's partition of the level, as a Streamer takes it in StreamerConfig.Result.
func (rep *Report) Result() *sceneformat.PartitionResult { return rep.result }

// Middle is the centre of the level's XZ bounds, where the preview's source stands without source=.
func (rep *Report) Middle() [2]float64 {
	return [2]float64{num((rep.bounds[0] + rep.bounds[2]) / 2), num((rep.bounds[1] + rep.bounds[3]) / 2)}
}

// num cleans v for reports: 9 significant digits, no negative zero.
func num(v float64) float64 {
	if v == 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	p := math.Pow(10, 9-math.Ceil(math.Log10(math.Abs(v))))
	r := math.Round(v*p) / p
	if r == 0 {
		return 0
	}
	return r
}
