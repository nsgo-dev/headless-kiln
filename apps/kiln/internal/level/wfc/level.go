package wfc

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// PieceCount is how many cells one tile or piece fills.
type PieceCount struct {
	Piece string `json:"piece"`
	Count int    `json:"count"`
}

// Placements lists the solved grid's tiles or pieces in cell order, leaving out empty cells.
func Placements(r *Rules, res *Result) []Placement {
	var out []Placement
	for z := range res.Size[2] {
		for y := range res.Size[1] {
			for x := range res.Size[0] {
				c := [3]int{x, y, z}
				v := r.Variants[res.Cells[res.Index(c)]]
				if v.index >= 0 {
					out = append(out, Placement{Cell: c, Piece: v.Piece, Rot: v.Rot, Tile: r.Source == SourceTiles})
				}
			}
		}
	}
	return out
}

// Counts tallies the placements by tile or piece, in the kit's order.
func Counts(k *Kit, pls []Placement) []PieceCount {
	n := map[string]int{}
	tiles := false
	for _, p := range pls {
		n[p.Piece]++
		tiles = tiles || p.Tile
	}
	var names []string
	if tiles {
		for _, t := range k.Manifest.Tiles {
			names = append(names, t.Tile)
		}
	} else {
		for _, p := range k.Manifest.Pieces {
			names = append(names, p.Piece)
		}
	}
	out := []PieceCount{}
	for _, name := range names {
		if n[name] > 0 {
			out = append(out, PieceCount{Piece: name, Count: n[name]})
		}
	}
	return out
}

// LevelScene writes the placements as an NSGo Game scene to be saved at scenePath, in or above the kit's directory: one object per piece, its model the kit's file by path from the scene's directory, at its cell's origin (cell x, y, z at x*grid, y*wallHeight, z*grid) turned by rotY, so kiln export -level reads each piece as one prototype. A tile places each of its parts, offset and turned in the tile's frame, as an object of its own named after the tile, its cell and the part's piece.
func LevelScene(k *Kit, pls []Placement, scenePath, name string) ([]byte, error) {
	objs, err := LevelObjects(k, pls, filepath.Dir(scenePath))
	if err != nil {
		return nil, err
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

// LevelObjects are the scene objects LevelScene writes for the placements, for a scene saved in sceneDir: a piece's object, or each part of a tile's, in placement order.
func LevelObjects(k *Kit, pls []Placement, sceneDir string) ([]sceneformat.ObjectDoc, error) {
	dir, err := filepath.Abs(sceneDir)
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
		id := fmt.Sprintf("%s_%d_%d_%d", idPart(p.Piece), p.Cell[0], p.Cell[1], p.Cell[2])
		parts := []scenevertex.ModularTilePart{{Piece: p.Piece}}
		if p.Tile {
			i := k.tileIndex(p.Piece)
			if i < 0 {
				return nil, fmt.Errorf("wfc: the kit has no tile %q", p.Piece)
			}
			parts = m.Tiles[i].Parts
		}
		for _, part := range parts {
			model, ok := models[part.Piece]
			if !ok {
				return nil, fmt.Errorf("wfc: the kit has no piece %q", part.Piece)
			}
			off := turn(part.Offset, p.Rot/90)
			oid := id
			if len(parts) > 1 {
				oid += "_" + idPart(part.Piece)
			}
			objs = append(objs, sceneformat.ObjectDoc{
				ID:    oid,
				Model: model,
				X:     float32(float64(p.Cell[0])*m.Grid + off[0]),
				Y:     float32(float64(p.Cell[1])*m.WallHeight + off[1]),
				PosZ:  float32(float64(p.Cell[2])*m.Grid + off[2]),
				RotY:  float32(float64((p.Rot+part.Rot)%360) * math.Pi / 180),
			})
		}
	}
	return objs, nil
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
