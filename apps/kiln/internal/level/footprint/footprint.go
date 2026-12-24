// Package footprint computes the grid placement footprints of NSGo Game's pkg/placement, the engine of `kiln footprint`: the cells a building, prop or sprite covers, from the top-down silhouette of a model's ground contact or the alpha of a sprite, with a pivot, the rotations its shape needs and the adjacency its doors ask for.
package footprint

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/placement"
)

// Pivots: the cell a footprint is placed at and turns about.
const (
	// PivotOrigin is the cell holding the model's origin, which a game stands the model on; for a sprite it is its bottom centre, where NSGo Game sprites stand.
	PivotOrigin = "origin"
	// PivotCenter is the covered cell nearest the centre of the covered cells.
	PivotCenter = "center"
	// PivotBottomCenter is the covered cell of the front row (largest Z, the bottom of a sprite) nearest the centre.
	PivotBottomCenter = "bottom-center"
)

// Pivots lists the pivot choices.
var Pivots = []string{PivotOrigin, PivotCenter, PivotBottomCenter}

// Alignments of the square grid to the model's origin.
const (
	// AlignCenter puts the origin at the centre of a cell, where pkg/placement's grids stand an object.
	AlignCenter = "center"
	// AlignCorner puts the origin on a cell corner, which suits a model with an even number of cells across centred on its origin.
	AlignCorner = "corner"
)

// Rotation choices besides an explicit list.
const (
	// RotationsAuto keeps each rotation whose turned shape, doors included, differs from every earlier one's up to a shift, so a shape that looks the same under a turn does not list it.
	RotationsAuto = "auto"
	// RotationsAll allows every rotation of the lattice.
	RotationsAll = "all"
	// RotationsNone allows only rotation 0.
	RotationsNone = "none"
)

// DefaultDoorTag is the tag a door asks of its entrance cell.
const DefaultDoorTag = "road"

// samplesPerCell is how many samples across a cell's width the coverage is measured with, so a cell's coverage is exact to 1/256 of its area on the square lattice.
const samplesPerCell = 16

// Options control how a footprint is computed.
type Options struct {
	// Name is the footprint's name.
	Name string
	// Lattice is square or hex.
	Lattice placement.Lattice
	// Hex is pointy or flat on the hex lattice.
	Hex string
	// Cell is the distance between neighbouring cell centres in world units, or in pixels for a sprite.
	Cell float64
	// Align places a square grid's cells about the model's origin: center or corner. Hex grids and sprites always use center.
	Align string
	// Coverage is the fraction of a cell's area the silhouette must cover for the cell to be covered, in (0, 1].
	Coverage float64
	// HeightMin, when above zero, counts only the geometry within that height of the model's lowest point as ground contact, so a roof's overhang or a balcony covers no cell.
	HeightMin float64
	// FillHoles covers the inside of a closed outline, such as walls standing on no floor seen from above.
	FillHoles bool
	// Pivot is origin, center or bottom-center.
	Pivot string
	// Rotations is auto, all, none or a comma-separated list such as 0,1.
	Rotations string
	// Requires, Forbids and Adjacent are pkg/placement's tag lists of the footprint.
	Requires, Forbids, Adjacent []string
	// DoorTag is the tag each door's entrance cell, the free cell in front of it, must have; empty asks none.
	DoorTag string
}

// DefaultOptions returns the options kiln footprint starts from.
func DefaultOptions() Options {
	return Options{Lattice: placement.Square, Hex: HexPointy, Cell: 1, Align: AlignCenter, Coverage: 0.5, FillHoles: true, Pivot: PivotOrigin, Rotations: RotationsAuto, DoorTag: DefaultDoorTag}
}

// Validate checks the options, the tag lists by pkg/placement's own rules.
func (o Options) Validate() error {
	turns := o.Lattice.Turns()
	if turns == 0 {
		return fmt.Errorf("lattice must be square or hex, got %q", o.Lattice)
	}
	if o.Lattice == placement.Hex && o.Hex != HexPointy && o.Hex != HexFlat {
		return fmt.Errorf("hex orientation must be pointy or flat, got %q", o.Hex)
	}
	if !(o.Cell > 0) || math.IsInf(o.Cell, 0) {
		return fmt.Errorf("cell size must be above 0, got %g", o.Cell)
	}
	if o.Align != AlignCenter && o.Align != AlignCorner {
		return fmt.Errorf("align must be center or corner, got %q", o.Align)
	}
	if o.Align == AlignCorner && o.Lattice == placement.Hex {
		return errors.New("align corner applies to the square lattice only; hex cells always centre on the origin")
	}
	if !(o.Coverage > 0 && o.Coverage <= 1) {
		return fmt.Errorf("coverage must lie in (0, 1], got %g", o.Coverage)
	}
	if o.HeightMin < 0 || math.IsNaN(o.HeightMin) || math.IsInf(o.HeightMin, 0) {
		return fmt.Errorf("height-min must be 0 or more, got %g", o.HeightMin)
	}
	if !slices.Contains(Pivots, o.Pivot) {
		return fmt.Errorf("pivot must be origin, center or bottom-center, got %q", o.Pivot)
	}
	rots, _, err := parseRotations(o.Rotations, turns)
	if err != nil {
		return err
	}
	probe := placement.Footprint{Name: "probe", Mask: []string{"x"}, Rotations: rots, Requires: o.Requires, Forbids: o.Forbids, Adjacent: appendTag(o.Adjacent, o.DoorTag)}
	if err := placement.Validate(&placement.Document{Version: placement.Version, Lattice: o.Lattice, Footprints: []placement.Footprint{probe}}); err != nil {
		return err
	}
	return nil
}

// Marker is a named point of a model, such as a door: where it is and the horizontal way it faces.
type Marker struct {
	Name string
	// Pos is the marker's position in world space, +Y up.
	Pos [3]float64
	// Forward is the world direction of the marker's local +Z, the way Kiln's props and sockets face.
	Forward [3]float64
}

// Door is a door's cells: the covered cell nearest it and the cell in front of it outside the footprint, each relative to the pivot at rotation 0 (turn them with placement.Lattice.Rotate). The footprint lists each Front as an entrance.
type Door struct {
	Name  string
	Cell  placement.Cell
	Front placement.Cell
	// Enclosed is true when every cell next to the door's cell is covered, so it has no cell in front; Front is then its own cell.
	Enclosed bool
}

// Result is one computed footprint.
type Result struct {
	// Footprint is the placement footprint; meaningful only when OK.
	Footprint placement.Footprint
	// OK is false when a diagnostic refused the footprint: an empty silhouette or a mask over placement.MaxMaskSize.
	OK bool
	// Width and Height are the mask's columns and rows.
	Width, Height int
	// Covered is how many cells the mask covers.
	Covered int
	// Doors are the doors found, in the order their markers came.
	Doors []Door
	// OriginOffset is where the model's origin (a sprite's bottom centre) lies from the centre of the pivot cell on the ground, X and Z (pixels right and down for a sprite), at rotation 0: a game stands the model there.
	OriginOffset [2]float64
	// Diagnostics are the findings, without a file.
	Diagnostics []diag.Diagnostic

	grid    Grid
	min     placement.Cell
	covered map[placement.Cell]bool
	pivot   placement.Cell
	doors   [][2]placement.Cell // door and front cells in grid coordinates
	ground  [][][2]float64      // ground-contact polygons of a model
	full    [][][2]float64      // every polygon of a model, when ground leaves some out
	sprite  [2]*raster          // a sprite's ground and full alpha
	fill    bool
}

// FromTriangles computes the footprint of a model's world-space triangles (+Y up) seen from above, with doors from its markers.
func FromTriangles(tris [][3][3]float64, doors []Marker, o Options) (*Result, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	g := Grid{Lattice: o.Lattice, Hex: o.Hex, Cell: o.Cell}
	if o.Align == AlignCorner {
		g.X0, g.Z0 = o.Cell/2, o.Cell/2
	}
	res := &Result{grid: g, fill: o.FillHoles}
	lowest := math.Inf(1)
	for _, t := range tris {
		lowest = min(lowest, t[0][1], t[1][1], t[2][1])
	}
	cut := o.HeightMin > 0
	res.ground = groundPolygons(tris, cut, lowest+o.HeightMin)
	if cut {
		res.full = groundPolygons(tris, false, 0)
	}
	minX, minZ, maxX, maxZ, ok := polygonBounds(res.ground)
	if !ok {
		return res.refuse(o, diag.CodeFootprintEmpty, fmt.Sprintf("footprint %q has no geometry seen from above", o.Name), "give the model triangles, or a larger -height-min"), nil
	}
	if span := max(maxX-minX, maxZ-minZ) / o.Cell; span > placement.MaxMaskSize+2 {
		return res.tooLarge(o, int(math.Ceil(span))), nil
	}
	step := o.Cell / samplesPerCell
	// Sample edges fall on square cell edges, so a cell's coverage counts whole samples.
	ax, az := g.X0-o.Cell/2, g.Z0-o.Cell/2
	x0 := ax + (math.Floor((minX-ax)/step)-1)*step
	z0 := az + (math.Floor((minZ-az)/step)-1)*step
	r := newRaster(x0, z0, step, int(math.Ceil((maxX-x0)/step))+2, int(math.Ceil((maxZ-z0)/step))+2)
	r.draw(res.ground)
	if o.FillHoles {
		r.fillHoles()
	}
	return res.finish(r, [2]float64{}, doors, o), nil
}

// FromAlpha computes the footprint of a sprite from its alpha: a pixel at least half opaque counts, of only the bottom base rows of pixels when base is above zero, as for the base of a side or three-quarter view sprite. Cells are o.Cell pixels across, their columns from the sprite's left edge and rows ending at its bottom edge.
func FromAlpha(img image.Image, base int, o Options) (*Result, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if o.HeightMin != 0 || o.Align != AlignCenter {
		return nil, errors.New("height-min and align apply to models, not sprites")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return nil, errors.New("the sprite has no pixels")
	}
	full := newRaster(0, 0, 1, w, h)
	for y := range h {
		for x := range w {
			if _, _, _, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA(); a >= 0x8000 {
				full.on[y*w+x] = true
			}
		}
	}
	ground := full
	if base > 0 && base < h {
		ground = newRaster(0, 0, 1, w, h)
		copy(ground.on[(h-base)*w:], full.on[(h-base)*w:])
	}
	g := Grid{Lattice: o.Lattice, Hex: o.Hex, Cell: o.Cell, X0: o.Cell / 2, Z0: float64(h) - o.Cell/2}
	if o.Lattice == placement.Hex {
		g.X0 = float64(w) / 2
	}
	res := &Result{grid: g, fill: o.FillHoles}
	res.sprite = [2]*raster{ground, full}
	if ground == full {
		res.sprite[1] = nil
	}
	rows := h
	if base > 0 && base < h {
		rows = base
	}
	if span := float64(max(w, rows)) / o.Cell; span > placement.MaxMaskSize+2 {
		return res.tooLarge(o, int(math.Ceil(span))), nil
	}
	cov := &raster{x0: 0, z0: 0, step: 1, w: w, h: h, on: slices.Clone(ground.on), wall: make([]bool, w*h)}
	if o.FillHoles {
		cov.fillHoles()
	}
	return res.finish(cov, [2]float64{float64(w) / 2, float64(h) - 0.5}, nil, o), nil
}

func (res *Result) refuse(o Options, code, msg, fix string) *Result {
	res.Footprint.Name = o.Name
	res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: code, Stage: diag.StageInspect, Object: o.Name, Message: msg, Fix: fix})
	return res
}

func (res *Result) tooLarge(o Options, cells int) *Result {
	return res.refuse(o, diag.CodeFootprintTooLarge,
		fmt.Sprintf("footprint %q spans %d cells, more than placement's %d", o.Name, cells, placement.MaxMaskSize),
		"use a larger -cell, split the model into several footprints, or check its scale")
}

// finish turns the samples of r into the footprint: origin is the ground point the origin pivot and OriginOffset use.
func (res *Result) finish(r *raster, origin [2]float64, markers []Marker, o Options) *Result {
	g := res.grid
	hits := map[placement.Cell]int{}
	for j := range r.h {
		for i := range r.w {
			if r.on[j*r.w+i] {
				x, z := r.center(i, j)
				hits[g.CellAt(x, z)]++
			}
		}
	}
	per := r.step * r.step / g.Area()
	res.covered = map[placement.Cell]bool{}
	var cells []placement.Cell
	for c, n := range hits {
		if float64(n)*per >= o.Coverage-1e-9 {
			res.covered[c] = true
			cells = append(cells, c)
		}
	}
	if len(cells) == 0 {
		return res.refuse(o, diag.CodeFootprintEmpty, fmt.Sprintf("footprint %q covers no cell by %g or more of its area", o.Name, o.Coverage), "use a smaller -coverage or -cell")
	}
	sortCells(cells)
	res.pivot = pickPivot(g, cells, origin, o.Pivot)
	lo, hi := res.pivot, res.pivot
	for _, c := range cells {
		lo = placement.Cell{X: min(lo.X, c.X), Y: min(lo.Y, c.Y)}
		hi = placement.Cell{X: max(hi.X, c.X), Y: max(hi.Y, c.Y)}
	}
	res.min = lo
	res.Width, res.Height = hi.X-lo.X+1, hi.Y-lo.Y+1
	if res.Width > placement.MaxMaskSize || res.Height > placement.MaxMaskSize {
		return res.tooLarge(o, max(res.Width, res.Height))
	}
	mask := make([]string, res.Height)
	for y := range res.Height {
		var b strings.Builder
		for x := range res.Width {
			if res.covered[placement.Cell{X: lo.X + x, Y: lo.Y + y}] {
				b.WriteByte('x')
			} else {
				b.WriteByte('.')
			}
		}
		mask[y] = b.String()
	}
	res.Covered = len(cells)
	if !res.covered[res.pivot] {
		res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
			Severity: diag.Info, Code: diag.CodeFootprintPivotOutside, Stage: diag.StageInspect, Object: o.Name,
			Message: fmt.Sprintf("footprint %q's pivot cell (%d,%d) is not covered, so the mask was widened to hold it", o.Name, res.pivot.X-lo.X, res.pivot.Y-lo.Y),
			Fix:     "move the model's origin onto its base, or use -pivot center or bottom-center",
		})
	}
	rel := func(c placement.Cell) placement.Cell {
		return placement.Cell{X: c.X - res.pivot.X, Y: c.Y - res.pivot.Y}
	}
	var fronts []placement.Cell
	for _, m := range markers {
		door, front, enclosed := doorCells(g, res.covered, cells, m)
		res.doors = append(res.doors, [2]placement.Cell{door, front})
		res.Doors = append(res.Doors, Door{Name: m.Name, Cell: rel(door), Front: rel(front), Enclosed: enclosed})
		if enclosed {
			res.Diagnostics = append(res.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning, Code: diag.CodeFootprintDoorEnclosed, Stage: diag.StageInspect, Object: o.Name,
				Message: fmt.Sprintf("footprint %q's door %q opens onto no free cell: every cell next to cell (%d,%d) is covered", o.Name, m.Name, door.X-lo.X, door.Y-lo.Y),
				Fix:     "move the door node to the building's outer wall",
			})
			continue
		}
		fronts = append(fronts, rel(front))
	}
	relCells := make([]placement.Cell, len(cells))
	for i, c := range cells {
		relCells[i] = rel(c)
	}
	rots, auto, _ := parseRotations(o.Rotations, o.Lattice.Turns())
	if auto {
		rots = symmetricRotations(o.Lattice, relCells, fronts)
	}
	// Each door's front cell is an entrance of the footprint, asking DoorTag of the cell itself so the road must run at the door; doors sharing a front share one.
	var entrances []placement.Entrance
	for _, d := range res.Doors {
		c := placement.Cell{X: d.Front.X + res.pivot.X - lo.X, Y: d.Front.Y + res.pivot.Y - lo.Y}
		if d.Enclosed || slices.ContainsFunc(entrances, func(e placement.Entrance) bool { return e.Cell == c }) {
			continue
		}
		e := placement.Entrance{Cell: c}
		if o.DoorTag != "" {
			e.Requires = []string{o.DoorTag}
		}
		entrances = append(entrances, e)
	}
	res.Footprint = placement.Footprint{
		Name: o.Name, Mask: mask, Pivot: placement.Cell{X: res.pivot.X - lo.X, Y: res.pivot.Y - lo.Y}, Rotations: rots,
		Requires: nilIfEmpty(slices.Clone(o.Requires)), Forbids: nilIfEmpty(slices.Clone(o.Forbids)), Adjacent: nilIfEmpty(slices.Clone(o.Adjacent)),
		Entrances: entrances,
	}
	px, pz := g.Center(res.pivot)
	res.OriginOffset = [2]float64{round6(origin[0] - px), round6(origin[1] - pz)}
	res.OK = true
	return res
}

// pickPivot returns the pivot cell; cells are the covered cells in row order.
func pickPivot(g Grid, cells []placement.Cell, origin [2]float64, pivot string) placement.Cell {
	if pivot == PivotOrigin {
		return g.CellAt(origin[0], origin[1])
	}
	var cx, cz float64
	front := math.Inf(-1)
	for _, c := range cells {
		x, z := g.Center(c)
		cx, cz = cx+x, cz+z
		front = max(front, z)
	}
	cx, cz = cx/float64(len(cells)), cz/float64(len(cells))
	best, bestD := cells[0], math.Inf(1)
	for _, c := range cells {
		x, z := g.Center(c)
		var d float64
		if pivot == PivotBottomCenter {
			if z < front-1e-9*g.Cell {
				continue
			}
			d = math.Abs(x - cx)
		} else {
			d = math.Hypot(x-cx, z-cz)
		}
		if d < bestD-1e-9*g.Cell {
			best, bestD = c, d
		}
	}
	return best
}

// doorCells returns the covered cell nearest marker m and the free cell next to it in front of the door: the one nearest the door's position nudged a quarter cell the way it faces. enclosed is true when no cell next to it is free.
func doorCells(g Grid, covered map[placement.Cell]bool, cells []placement.Cell, m Marker) (door, front placement.Cell, enclosed bool) {
	x, z := m.Pos[0], m.Pos[2]
	bestD := math.Inf(1)
	for _, c := range cells {
		cx, cz := g.Center(c)
		if d := math.Hypot(cx-x, cz-z); d < bestD-1e-9*g.Cell {
			door, bestD = c, d
		}
	}
	fx, fz := m.Forward[0], m.Forward[2]
	if l := math.Hypot(fx, fz); l > 1e-6 {
		fx, fz = fx/l, fz/l
	} else {
		fx, fz = 0, 0
	}
	x, z = x+fx*g.Cell/4, z+fz*g.Cell/4
	front, bestD = door, math.Inf(1)
	for _, n := range g.Lattice.Neighbors(door) {
		if covered[n] {
			continue
		}
		nx, nz := g.Center(n)
		if d := math.Hypot(nx-x, nz-z); d < bestD-1e-9*g.Cell {
			front, bestD = n, d
		}
	}
	return door, front, math.IsInf(bestD, 1)
}

func sortCells(cells []placement.Cell) {
	slices.SortFunc(cells, func(a, b placement.Cell) int {
		if a.Y != b.Y {
			return a.Y - b.Y
		}
		return a.X - b.X
	})
}

// appendTag appends tag to tags unless it is empty or already there.
func appendTag(tags []string, tag string) []string {
	if tag == "" || slices.Contains(tags, tag) {
		return tags
	}
	return append(slices.Clip(tags), tag)
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

// round6 rounds to a millionth, so float noise does not reach the JSON.
func round6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}
