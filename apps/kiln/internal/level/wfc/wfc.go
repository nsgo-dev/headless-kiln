// Package wfc lays out a level from a modular kit by wave function collapse: one kit tile or piece, turned in quarter turns about +Y, or nothing in every cell of a grid, where neighbours meet only as the kit's tile sockets, its pieces' connectors or an example level allow.
package wfc

import (
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// EmptyPiece names the cell holding no piece. A kit may not name a piece or tile so.
const EmptyPiece = "empty"

// Faces of a cell, in the order a cell's neighbours are listed: +X, -X, +Y, -Y, +Z, -Z. Face d's opposite is d^1.
const (
	PosX = iota
	NegX
	PosY
	NegY
	PosZ
	NegZ
)

// DirNames names the faces as reports give them.
var DirNames = [6]string{"+x", "-x", "+y", "-y", "+z", "-z"}

var dirStep = [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

// Rotations are the turns about +Y a piece may take, in degrees.
var Rotations = []int{0, 90, 180, 270}

// connectorTolerance is how far, in metres, a connector may sit from its cell's face and still count as on it, and the step its position along the face is compared at.
const connectorTolerance = scenevertex.DefaultModularTolerance

// Kit is a modular kit: kit.json and the directory its piece files are named from.
type Kit struct {
	Manifest scenevertex.ModularKitManifest
	// Dir is the directory holding kit.json.
	Dir string
}

// LoadKit reads a kit from a directory holding kit.json, as kiln modular writes it, or from the kit.json file itself.
func LoadKit(path string) (*Kit, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("wfc: kit: %w", err)
	}
	file := path
	if info.IsDir() {
		file = filepath.Join(path, "kit.json")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("wfc: kit: %w", err)
	}
	var m scenevertex.ModularKitManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("wfc: kit %s: %w", file, err)
	}
	k := &Kit{Manifest: m, Dir: filepath.Dir(file)}
	if err := k.validate(); err != nil {
		return nil, fmt.Errorf("wfc: kit %s: %w", file, err)
	}
	return k, nil
}

func (k *Kit) validate() error {
	m := k.Manifest
	if !(m.Grid > 0) || math.IsInf(m.Grid, 0) {
		return fmt.Errorf("grid must be a positive cell size in metres, got %v", m.Grid)
	}
	if !(m.WallHeight > 0) || math.IsInf(m.WallHeight, 0) {
		return fmt.Errorf("wallHeight must be a positive storey height in metres, got %v", m.WallHeight)
	}
	if len(m.Pieces) == 0 {
		return fmt.Errorf("lists no pieces")
	}
	seen := map[string]bool{}
	for _, p := range m.Pieces {
		switch {
		case strings.TrimSpace(p.Piece) == "":
			return fmt.Errorf("a piece has no name")
		case p.Piece == EmptyPiece:
			return fmt.Errorf("a piece is named %q, which stands for a cell left empty", EmptyPiece)
		case seen[p.Piece]:
			return fmt.Errorf("piece %q is listed twice", p.Piece)
		case strings.TrimSpace(p.File) == "":
			return fmt.Errorf("piece %q names no file", p.Piece)
		case p.GridFootprint != [2]int{} && p.GridFootprint != [2]int{1, 1}:
			return fmt.Errorf("piece %q covers %dx%d cells; wfc places pieces of one cell", p.Piece, p.GridFootprint[0], p.GridFootprint[1])
		}
		seen[p.Piece] = true
	}
	tiles := map[string]bool{}
	for _, t := range m.Tiles {
		switch {
		case strings.TrimSpace(t.Tile) == "":
			return fmt.Errorf("a tile has no name")
		case t.Tile == EmptyPiece:
			return fmt.Errorf("a tile is named %q, which stands for a cell left empty", EmptyPiece)
		case tiles[t.Tile]:
			return fmt.Errorf("tile %q is listed twice", t.Tile)
		case !(t.Weight >= 0) || math.IsInf(t.Weight, 0):
			return fmt.Errorf("tile %q: weight must be 0 or more, got %v", t.Tile, t.Weight)
		case len(t.Parts) == 0:
			return fmt.Errorf("tile %q has no parts", t.Tile)
		}
		tiles[t.Tile] = true
		parts := map[string]bool{}
		for _, p := range t.Parts {
			switch {
			case !seen[p.Piece]:
				return fmt.Errorf("tile %q places %q, which the kit has no piece of", t.Tile, p.Piece)
			case parts[p.Piece]:
				return fmt.Errorf("tile %q places %q twice", t.Tile, p.Piece)
			case !slices.Contains(Rotations, p.Rot):
				return fmt.Errorf("tile %q turns %q by %d; want 0, 90, 180 or 270", t.Tile, p.Piece, p.Rot)
			case slices.ContainsFunc(p.Offset[:], func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) }):
				return fmt.Errorf("tile %q offsets %q by %v", t.Tile, p.Piece, p.Offset)
			}
			parts[p.Piece] = true
		}
		for _, c := range t.Sockets {
			if strings.TrimSpace(c.ConnectorType) == "" {
				return fmt.Errorf("tile %q: socket %q has no type", t.Tile, c.Name)
			}
		}
	}
	return nil
}

// HasTiles reports whether kit.json lists tiles.
func (k *Kit) HasTiles() bool { return len(k.Manifest.Tiles) > 0 }

func (k *Kit) tileIndex(name string) int {
	return slices.IndexFunc(k.Manifest.Tiles, func(t scenevertex.ModularKitTile) bool { return t.Tile == name })
}

// PieceFile is the path of piece i's model.
func (k *Kit) PieceFile(i int) string {
	return filepath.Join(k.Dir, filepath.FromSlash(k.Manifest.Pieces[i].File))
}

func (k *Kit) pieceIndex(name string) int {
	return slices.IndexFunc(k.Manifest.Pieces, func(p scenevertex.ModularKitPieceManifest) bool { return p.Piece == name })
}

// Variant is one thing a cell can hold: a kit tile or piece at a turn, or nothing.
type Variant struct {
	// Piece names the tile under tile rules, the piece otherwise.
	Piece string `json:"piece"`
	// Rot is the turn about +Y in degrees, as an object's rotY turns it: 90 takes +X to -Z.
	Rot    int     `json:"rot"`
	Weight float64 `json:"weight"`
	// index is the tile's or piece's index in the kit, -1 for the empty cell.
	index int
}

// Name is the variant as reports and -fixed write it: piece@rot, or empty.
func (v Variant) Name() string {
	if v.index < 0 {
		return EmptyPiece
	}
	return fmt.Sprintf("%s@%d", v.Piece, v.Rot)
}

// Rule sources: where the adjacency came from.
const (
	SourceTiles      = "tiles"
	SourceConnectors = "connectors"
	SourceExample    = "example"
)

// Rules are the variants a cell may hold and which may neighbour which.
type Rules struct {
	// Source is how the adjacency was found: SourceTiles, SourceConnectors or SourceExample. Under SourceTiles the variants are tiles, otherwise pieces.
	Source   string
	Variants []Variant
	// compat[v][d] is the set of variants allowed in the neighbour across face d of a cell holding v.
	compat [][6]bitset
	words  int
	// empty is the empty variant's index, -1 when there is none.
	empty int
}

// Allows reports whether variant b may sit across face d of a cell holding a.
func (r *Rules) Allows(a, d, b int) bool { return r.compat[a][d].has(b) }

// Empty is the index of the empty variant, -1 when the rules have none.
func (r *Rules) Empty() int { return r.empty }

func newRules(source string, vs []Variant) *Rules {
	r := &Rules{Source: source, Variants: vs, words: (len(vs) + 63) / 64, empty: -1}
	r.compat = make([][6]bitset, len(vs))
	for i := range vs {
		for d := range 6 {
			r.compat[i][d] = newBitset(r.words)
		}
		if vs[i].index < 0 {
			r.empty = i
		}
	}
	return r
}

// NewRules makes rules of variants vs, the one named EmptyPiece being the empty cell, letting b sit across face d of a cell holding a wherever allows says so; allows(a, d, b) must equal allows(b, d^1, a). Variants other than the empty cell are their own pieces, so a pin names one by its Piece and any Rot.
func NewRules(source string, vs []Variant, allows func(a, d, b int) bool) *Rules {
	vs = slices.Clone(vs)
	for i := range vs {
		vs[i].index = i
		if vs[i].Piece == EmptyPiece {
			vs[i].index = -1
		}
	}
	r := newRules(source, vs)
	for a := range vs {
		for b := range vs {
			for d := range 6 {
				if allows(a, d, b) {
					r.allow(a, d, b)
				}
			}
		}
	}
	return r
}

func (r *Rules) allow(a, d, b int) {
	r.compat[a][d].set(b)
	r.compat[b][d^1].set(a)
}

// RuleOptions are the weights and turns of the tiles or pieces.
type RuleOptions struct {
	// Weights maps a tile or piece, or EmptyPiece, to how often it is drawn relative to the others; 0 leaves it out unless a cell is pinned to it. Unnamed tiles weigh their kit.json weight, unnamed pieces 1 from the kit, or as often as the example places them.
	Weights map[string]float64
	// Rotations maps a tile or piece to the turns it may take, from Rotations; unnamed ones take all four. Only kit rules take it: an example's turns are those it places.
	Rotations map[string][]int
}

// check validates the options against the names the rules draw from: what is "tile" or "piece", and has reports whether the kit has one so named.
func (o RuleOptions) check(what string, has func(string) bool) error {
	for name, w := range o.Weights {
		if name != EmptyPiece && !has(name) {
			return fmt.Errorf("wfc: weight for %q, which the kit has no %s of", name, what)
		}
		if !(w >= 0) || math.IsInf(w, 0) {
			return fmt.Errorf("wfc: weight of %s must be 0 or more, got %v", name, w)
		}
	}
	for name, rots := range o.Rotations {
		if !has(name) {
			return fmt.Errorf("wfc: rotations for %q, which the kit has no %s of", name, what)
		}
		if len(rots) == 0 {
			return fmt.Errorf("wfc: rotations for %s name no turn", name)
		}
		for _, r := range rots {
			if !slices.Contains(Rotations, r) {
				return fmt.Errorf("wfc: rotation %d of %s: want 0, 90, 180 or 270", r, name)
			}
		}
	}
	return nil
}

func (k *Kit) hasPiece(name string) bool { return k.pieceIndex(name) >= 0 }
func (k *Kit) hasTile(name string) bool  { return k.tileIndex(name) >= 0 }

// KitRules takes adjacency from the kit's connectors. A connector counts on the face of its piece's cell its normal points out of, when it lies on that face: X and Z faces half the grid from the pivot, the -Y face at the pivot's height and the +Y face wallHeight above it. Two pieces may neighbour when the faces they share carry the same connectors at the same places, so a face with none meets only faces with none, the empty cell's among them.
func KitRules(k *Kit, o RuleOptions) (*Rules, error) {
	if err := o.check("piece", k.hasPiece); err != nil {
		return nil, err
	}
	units := make([]socketed, len(k.Manifest.Pieces))
	for i, p := range k.Manifest.Pieces {
		units[i] = socketed{name: p.Piece, weight: 1, sockets: p.Connectors}
	}
	return socketRules(k, SourceConnectors, units, o), nil
}

// TileRules takes adjacency from the sockets of the kit's tiles as KitRules takes it from the pieces' connectors: two tiles may neighbour when the faces they share carry the same sockets at the same places. A cell then holds a tile, every piece of it placed.
func TileRules(k *Kit, o RuleOptions) (*Rules, error) {
	if !k.HasTiles() {
		return nil, fmt.Errorf("wfc: the kit lists no tiles")
	}
	if err := o.check("tile", k.hasTile); err != nil {
		return nil, err
	}
	units := make([]socketed, len(k.Manifest.Tiles))
	for i, t := range k.Manifest.Tiles {
		w := t.Weight
		if w == 0 {
			w = 1
		}
		units[i] = socketed{name: t.Tile, weight: w, sockets: t.Sockets}
	}
	return socketRules(k, SourceTiles, units, o), nil
}

// socketed is a tile or piece as socket rules see it.
type socketed struct {
	name    string
	weight  float64
	sockets []scenevertex.ModularSnapConnector
}

func socketRules(k *Kit, source string, units []socketed, o RuleOptions) *Rules {
	m := k.Manifest
	emptyW := 1.0
	if w, ok := o.Weights[EmptyPiece]; ok {
		emptyW = w
	}
	vs := []Variant{{Piece: EmptyPiece, Weight: emptyW, index: -1}}
	sockets := [][6]string{{}}
	for i, u := range units {
		rots := Rotations
		if rs, ok := o.Rotations[u.name]; ok {
			rots = slices.Clone(rs)
			slices.Sort(rots)
			rots = slices.Compact(rots)
		}
		w := u.weight
		if uw, ok := o.Weights[u.name]; ok {
			w = uw
		}
		for _, rot := range rots {
			vs = append(vs, Variant{Piece: u.name, Rot: rot, Weight: w / float64(len(rots)), index: i})
			sockets = append(sockets, faceSockets(u.sockets, rot/90, m.Grid, m.WallHeight))
		}
	}
	r := newRules(source, vs)
	for a := range vs {
		for b := a; b < len(vs); b++ {
			for d := range 6 {
				if sockets[a][d] == sockets[b][d^1] {
					r.allow(a, d, b)
				}
			}
		}
	}
	return r
}

// faceSockets lists, for each face of a cell whose connectors or sockets are conns, turned quarter quarter turns, the ones on it by type and position along the face, as one comparable string.
func faceSockets(conns []scenevertex.ModularSnapConnector, quarter int, grid, height float64) [6]string {
	var faces [6][]string
	half := grid / 2
	for _, c := range conns {
		pos := turn(c.Position, quarter)
		d, ok := faceOf(turn(c.Normal, quarter))
		if !ok {
			continue
		}
		axis := d / 2
		plane := map[int]float64{PosX: half, NegX: -half, PosZ: half, NegZ: -half, PosY: height, NegY: 0}[d]
		if math.Abs(pos[axis]-plane) > connectorTolerance {
			continue
		}
		u, v := pos[(axis+1)%3], pos[(axis+2)%3]
		if axis == 1 {
			u, v = pos[0], pos[2]
		}
		faces[d] = append(faces[d], fmt.Sprintf("%s(%d,%d)", c.ConnectorType, quantize(u), quantize(v)))
	}
	var out [6]string
	for d := range faces {
		slices.Sort(faces[d])
		out[d] = strings.Join(slices.Compact(faces[d]), "|")
	}
	return out
}

func quantize(v float64) int64 { return int64(math.Round(v / connectorTolerance)) }

// turn rotates v by quarter quarter turns about +Y as rotY turns an object: +X goes to -Z.
func turn(v [3]float64, quarter int) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	for range ((quarter % 4) + 4) % 4 {
		x, z = z, -x
	}
	return [3]float64{x, y, z}
}

// faceOf is the face a unit normal points out of, if it points along an axis.
func faceOf(n [3]float64) (int, bool) {
	for axis := range 3 {
		if math.Abs(math.Abs(n[axis])-1) < 1e-3 && math.Abs(n[(axis+1)%3]) < 1e-3 && math.Abs(n[(axis+2)%3]) < 1e-3 {
			if n[axis] > 0 {
				return 2 * axis, true
			}
			return 2*axis + 1, true
		}
	}
	return 0, false
}

// bitset is a set of variant indices.
type bitset []uint64

func newBitset(words int) bitset { return make(bitset, words) }
func (b bitset) has(i int) bool  { return b[i>>6]&(1<<(uint(i)&63)) != 0 }
func (b bitset) set(i int)       { b[i>>6] |= 1 << (uint(i) & 63) }
func (b bitset) clear(i int)     { b[i>>6] &^= 1 << (uint(i) & 63) }
func (b bitset) count() int {
	n := 0
	for _, w := range b {
		n += bits.OnesCount64(w)
	}
	return n
}
