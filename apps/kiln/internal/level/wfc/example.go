package wfc

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Example is what LearnRules read from an example level.
type Example struct {
	Path string `json:"path"`
	// Size is the example's extent in cells.
	Size [3]int `json:"size"`
	// Placed counts its pieces, and Pairs the distinct (variant, face, variant) neighbours learned from it.
	Placed int `json:"placed"`
	Pairs  int `json:"pairs"`
}

// Placement is one tile or piece of a level on the grid.
type Placement struct {
	Cell [3]int
	// Piece names a tile when Tile is set, a piece otherwise.
	Piece string
	Rot   int
	Tile  bool
}

// ReadLevel reads the kit pieces a level scene places: its objects whose model is one of the kit's pieces, by path from the scene's directory or, failing that, by file name. Each must stand on the grid, a whole number of cells from the origin (grid along X and Z, wallHeight along Y), turned only about Y by a quarter turn and not scaled. Cells are relative to the smallest one placed.
func ReadLevel(k *Kit, path string) ([]Placement, [3]int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, [3]int{}, fmt.Errorf("wfc: example: %w", err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: path})
	if err != nil {
		return nil, [3]int{}, fmt.Errorf("wfc: example: %w", err)
	}
	byPath := map[string]int{}
	byBase := map[string][]int{}
	for i, p := range k.Manifest.Pieces {
		if abs, err := filepath.Abs(k.PieceFile(i)); err == nil {
			byPath[abs] = i
		}
		base := strings.ToLower(filepath.Base(p.File))
		byBase[base] = append(byBase[base], i)
	}
	dir := filepath.Dir(path)
	m := k.Manifest
	var out []Placement
	var walk func(objs []sceneformat.ObjectDoc, nested bool) error
	walk = func(objs []sceneformat.ObjectDoc, nested bool) error {
		for _, o := range objs {
			if o.Model != "" {
				if nested {
					return fmt.Errorf("wfc: example %s: %s is a child of another object; place kit pieces at the top of a layer", path, o.ID)
				}
				pi := -1
				if abs, err := filepath.Abs(filepath.Join(dir, filepath.FromSlash(o.Model))); err == nil {
					if i, ok := byPath[abs]; ok {
						pi = i
					}
				}
				if pi < 0 {
					if is := byBase[strings.ToLower(filepath.Base(o.Model))]; len(is) == 1 {
						pi = is[0]
					}
				}
				if pi < 0 {
					return fmt.Errorf("wfc: example %s: %s places %s, which is no piece of the kit", path, o.ID, o.Model)
				}
				pl, err := placementOf(o, m.Grid, m.WallHeight)
				if err != nil {
					return fmt.Errorf("wfc: example %s: %s: %w", path, o.ID, err)
				}
				pl.Piece = m.Pieces[pi].Piece
				out = append(out, pl)
			}
			if err := walk(o.Children, true); err != nil {
				return err
			}
		}
		return nil
	}
	for _, l := range doc.Layers {
		if err := walk(l.Objects, false); err != nil {
			return nil, [3]int{}, err
		}
	}
	if len(out) == 0 {
		return nil, [3]int{}, fmt.Errorf("wfc: example %s places no piece of the kit", path)
	}
	lo, hi := out[0].Cell, out[0].Cell
	for _, p := range out {
		for i := range 3 {
			lo[i], hi[i] = min(lo[i], p.Cell[i]), max(hi[i], p.Cell[i])
		}
	}
	var size [3]int
	for i := range 3 {
		size[i] = hi[i] - lo[i] + 1
	}
	if size[0]*size[1]*size[2] > MaxCells {
		return nil, [3]int{}, fmt.Errorf("wfc: example %s spans %dx%dx%d cells, more than %d", path, size[0], size[1], size[2], MaxCells)
	}
	seen := map[[3]int]string{}
	for i := range out {
		for a := range 3 {
			out[i].Cell[a] -= lo[a]
		}
		if prev, ok := seen[out[i].Cell]; ok {
			return nil, [3]int{}, fmt.Errorf("wfc: example %s places %s and %s in one cell", path, prev, out[i].Piece)
		}
		seen[out[i].Cell] = out[i].Piece
	}
	return out, size, nil
}

func placementOf(o sceneformat.ObjectDoc, grid, height float64) (Placement, error) {
	var p Placement
	if math.Abs(float64(o.RotX)) > 1e-3 || math.Abs(float64(o.RotZ)) > 1e-3 {
		return p, fmt.Errorf("turned about X or Z; kit pieces turn only about Y")
	}
	for _, s := range []*float32{o.ScaleX, o.ScaleY, o.ScaleZ} {
		if s != nil && math.Abs(float64(*s)-1) > 1e-4 {
			return p, fmt.Errorf("scaled; kit pieces keep their size")
		}
	}
	q := float64(o.RotY) / (math.Pi / 2)
	if math.Abs(q-math.Round(q)) > 1e-3 {
		return p, fmt.Errorf("rotY %v is no quarter turn", o.RotY)
	}
	p.Rot = (int(math.Round(q))%4 + 4) % 4 * 90
	for i, v := range [3]float64{float64(o.X) / grid, float64(o.Y) / height, float64(o.PosZ) / grid} {
		step := []float64{grid, height, grid}[i]
		if math.Abs(v-math.Round(v))*step > connectorTolerance {
			return p, fmt.Errorf("stands off the %g m grid at %s = %v", step, []string{"x", "y", "posZ"}[i], []float32{o.X, o.Y, o.PosZ}[i])
		}
		p.Cell[i] = int(math.Round(v))
	}
	return p, nil
}

// LearnRules takes adjacency from an example level: two variants may neighbour across a face only where the example has them so, the space around the example counting as empty cells. The variants are the pieces and turns it places, and the empty cell, each weighted by how often it appears (the empty cell at least once) unless o.Weights names it; for a piece, the weight is shared among its turns as the example shares it.
func LearnRules(k *Kit, path string, o RuleOptions) (*Rules, Example, error) {
	var ex Example
	if len(o.Rotations) > 0 {
		return nil, ex, fmt.Errorf("wfc: an example's turns are those it places; rotations apply to kit rules")
	}
	if err := o.check("piece", k.hasPiece); err != nil {
		return nil, ex, err
	}
	pls, size, err := ReadLevel(k, path)
	if err != nil {
		return nil, ex, err
	}
	ex = Example{Path: path, Size: size, Placed: len(pls)}
	type key struct {
		piece int
		rot   int
	}
	counts := map[key]int{}
	for _, p := range pls {
		counts[key{k.pieceIndex(p.Piece), p.Rot}]++
	}
	keys := make([]key, 0, len(counts))
	for kk := range counts {
		keys = append(keys, kk)
	}
	slices.SortFunc(keys, func(a, b key) int {
		if a.piece != b.piece {
			return a.piece - b.piece
		}
		return a.rot - b.rot
	})
	// The space around the example is empty too, so a packed example still weighs the empty cell as one.
	emptyW := float64(max(size[0]*size[1]*size[2]-len(pls), 1))
	if w, ok := o.Weights[EmptyPiece]; ok {
		emptyW = w
	}
	vs := []Variant{{Piece: EmptyPiece, Weight: emptyW, index: -1}}
	index := map[key]int{}
	perPiece := map[int]int{}
	for _, kk := range keys {
		perPiece[kk.piece] += counts[kk]
	}
	for _, kk := range keys {
		name := k.Manifest.Pieces[kk.piece].Piece
		w := float64(counts[kk])
		if pw, ok := o.Weights[name]; ok {
			w = pw * float64(counts[kk]) / float64(perPiece[kk.piece])
		}
		index[kk] = len(vs)
		vs = append(vs, Variant{Piece: name, Rot: kk.rot, Weight: w, index: kk.piece})
	}
	r := newRules(SourceExample, vs)
	// The grid padded by one empty cell all round.
	pad := [3]int{size[0] + 2, size[1] + 2, size[2] + 2}
	grid := make([]int, pad[0]*pad[1]*pad[2])
	at := func(c [3]int) int { return c[0] + pad[0]*(c[1]+pad[1]*c[2]) }
	for _, p := range pls {
		grid[at([3]int{p.Cell[0] + 1, p.Cell[1] + 1, p.Cell[2] + 1})] = index[key{k.pieceIndex(p.Piece), p.Rot}]
	}
	for z := range pad[2] {
		for y := range pad[1] {
			for x := range pad[0] {
				c := [3]int{x, y, z}
				for _, d := range []int{PosX, PosY, PosZ} {
					nb := [3]int{x + dirStep[d][0], y + dirStep[d][1], z + dirStep[d][2]}
					if nb[0] >= pad[0] || nb[1] >= pad[1] || nb[2] >= pad[2] {
						continue
					}
					r.allow(grid[at(c)], d, grid[at(nb)])
				}
			}
		}
	}
	for a := range vs {
		for d := range 6 {
			ex.Pairs += r.compat[a][d].count()
		}
	}
	return r, ex, nil
}
