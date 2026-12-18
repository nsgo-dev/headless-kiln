package wfc

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// PieceCount is how many cells one piece fills.
type PieceCount struct {
	Piece string `json:"piece"`
	Count int    `json:"count"`
}

// Placements lists the solved grid's pieces in cell order, leaving out empty cells.
func Placements(r *Rules, res *Result) []Placement {
	var out []Placement
	for z := range res.Size[2] {
		for y := range res.Size[1] {
			for x := range res.Size[0] {
				c := [3]int{x, y, z}
				v := r.Variants[res.Cells[res.Index(c)]]
				if v.index >= 0 {
					out = append(out, Placement{Cell: c, Piece: v.Piece, Rot: v.Rot})
				}
			}
		}
	}
	return out
}

// Counts tallies the placements by piece, in the kit's order.
func Counts(k *Kit, pls []Placement) []PieceCount {
	n := map[string]int{}
	for _, p := range pls {
		n[p.Piece]++
	}
	out := []PieceCount{}
	for _, p := range k.Manifest.Pieces {
		if n[p.Piece] > 0 {
			out = append(out, PieceCount{Piece: p.Piece, Count: n[p.Piece]})
		}
	}
	return out
}

// LevelScene writes the placements as an NSGo Game scene to be saved at scenePath, in or above the kit's directory: one object per piece, its model the kit's file by path from the scene's directory, at its cell's origin (cell x, y, z at x*grid, y*wallHeight, z*grid) turned by rotY, so kiln export -level reads each piece as one prototype.
func LevelScene(k *Kit, pls []Placement, scenePath, name string) ([]byte, error) {
	dir, err := filepath.Abs(filepath.Dir(scenePath))
	if err != nil {
		return nil, err
	}
	models := map[string]string{}
	for i, p := range k.Manifest.Pieces {
		abs, err := filepath.Abs(k.PieceFile(i))
		if err != nil {
			return nil, err
		}
		// A scene names its models by path from its own directory, which may not climb out of it.
		rel, err := filepath.Rel(dir, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("wfc: the level scene must sit in or above the kit's directory, since a scene names its models by path from its own directory; %s is outside %s", abs, dir)
		}
		models[p.Piece] = filepath.ToSlash(rel)
	}
	m := k.Manifest
	objs := make([]sceneformat.ObjectDoc, 0, len(pls))
	for _, p := range pls {
		objs = append(objs, sceneformat.ObjectDoc{
			ID:    fmt.Sprintf("%s_%d_%d_%d", idPart(p.Piece), p.Cell[0], p.Cell[1], p.Cell[2]),
			Model: models[p.Piece],
			X:     float32(float64(p.Cell[0]) * m.Grid),
			Y:     float32(float64(p.Cell[1]) * m.WallHeight),
			PosZ:  float32(float64(p.Cell[2]) * m.Grid),
			RotY:  float32(float64(p.Rot) * math.Pi / 180),
		})
	}
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    name,
		Layers:  []sceneformat.LayerDoc{{Name: "main", Objects: objs}},
	}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("wfc: level scene: %w", err)
	}
	return data, nil
}

// idPart is s with every character but ASCII letters, digits, '_' and '-' replaced by '_'.
func idPart(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	return string(b)
}
