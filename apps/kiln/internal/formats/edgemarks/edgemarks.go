// Package edgemarks reads, writes and matches the edge marks sidecar (hero.glb.edgemarks.json beside hero.glb), which carries per-edge crease, bevel weight and sharp marks from `kiln edgemark` through `kiln subdiv`, `kiln bevel` and `kiln edgesplit`, since glTF, OBJ, STL and FBX as Kiln writes them have no edge data. Edges are named by their two endpoints in world space, so the marks survive the vertex renumbering, splitting and welding every mesh command does. It imports only the standard library.
package edgemarks

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
)

// Suffix is appended to a model's path to name its sidecar.
const Suffix = ".edgemarks.json"

// Version is the sidecar format version Encode writes and Parse accepts.
const Version = 1

// Path returns the sidecar path of the model at the operating-system path model.
func Path(model string) string {
	return model + Suffix
}

// Mark is what one edge carries, named and ranged as Blender's edge attributes of the same names; a crease between 0 and 1 shapes the surface its own way, not as Blender's sharpness that counts down each level.
type Mark struct {
	// Crease in [0, 1] keeps the edge sharp through Catmull-Clark and Loop subdivision: 1 fully, 0 not at all, values between blending each level's smooth and crease rules.
	Crease float64 `json:"crease,omitempty"`
	// BevelWeight in [0, 1] selects the edge for `kiln bevel -weights` and scales its bevel width.
	BevelWeight float64 `json:"bevelWeight,omitempty"`
	// Sharp splits the vertex normals along the edge in `kiln edgesplit`.
	Sharp bool `json:"sharp,omitempty"`
}

// IsZero reports whether m marks nothing.
func (m Mark) IsZero() bool {
	return m.Crease == 0 && m.BevelWeight == 0 && !m.Sharp
}

// Max combines two marks of one edge, keeping the larger value of each.
func (m Mark) Max(o Mark) Mark {
	return Mark{Crease: max(m.Crease, o.Crease), BevelWeight: max(m.BevelWeight, o.BevelWeight), Sharp: m.Sharp || o.Sharp}
}

func (m Mark) validate() error {
	for _, v := range []struct {
		name string
		v    float64
	}{{"crease", m.Crease}, {"bevelWeight", m.BevelWeight}} {
		if math.IsNaN(v.v) || v.v < 0 || v.v > 1 {
			return fmt.Errorf("%s must be in [0, 1], got %v", v.name, v.v)
		}
	}
	return nil
}

// Edge is one marked edge: its two endpoints in world space, in metres, and its mark.
type Edge struct {
	A [3]float64 `json:"a"`
	B [3]float64 `json:"b"`
	Mark
}

// File is a sidecar document.
type File struct {
	Version int    `json:"version"`
	Edges   []Edge `json:"edges"`
}

// Parse decodes a sidecar strictly: unknown keys, another version, values outside [0, 1], non-finite positions and edges whose ends coincide are errors.
func Parse(data []byte) (*File, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("edge marks: %w", err)
	}
	if dec.More() {
		return nil, errors.New("edge marks: trailing data after the document")
	}
	if f.Version != Version {
		return nil, fmt.Errorf("edge marks: version must be %d, got %d", Version, f.Version)
	}
	for i, e := range f.Edges {
		for _, p := range [2][3]float64{e.A, e.B} {
			for _, c := range p {
				if math.IsNaN(c) || math.IsInf(c, 0) {
					return nil, fmt.Errorf("edge marks: edge %d: positions must be finite", i+1)
				}
			}
		}
		if e.A == e.B {
			return nil, fmt.Errorf("edge marks: edge %d: its two ends are the same point", i+1)
		}
		if err := e.validate(); err != nil {
			return nil, fmt.Errorf("edge marks: edge %d: %w", i+1, err)
		}
	}
	return &f, nil
}

// Read parses the sidecar at path.
func Read(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// ReadIfExists reads the sidecar at path, returning nil without an error when there is none.
func ReadIfExists(path string) (*File, error) {
	f, err := Read(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return f, err
}

// Encode writes edges as a sidecar in canonical form: each edge's ends in ascending order, edges sorted, an edge listed twice merged with Mark.Max and unmarked edges dropped, so equal marks encode to equal bytes.
func Encode(edges []Edge) ([]byte, error) {
	out := Canonical(edges)
	for i, e := range out {
		if err := e.validate(); err != nil {
			return nil, fmt.Errorf("edge marks: edge %d: %w", i+1, err)
		}
	}
	if out == nil {
		out = []Edge{}
	}
	data, err := json.MarshalIndent(File{Version: Version, Edges: out}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Canonical returns edges with each edge's ends in ascending order, sorted, duplicates merged with Mark.Max and unmarked edges dropped.
func Canonical(edges []Edge) []Edge {
	var out []Edge
	for _, e := range edges {
		if e.IsZero() {
			continue
		}
		if comparePoint(e.A, e.B) > 0 {
			e.A, e.B = e.B, e.A
		}
		out = append(out, e)
	}
	slices.SortStableFunc(out, compareEdge)
	merged := out[:0]
	for _, e := range out {
		if n := len(merged); n > 0 && merged[n-1].A == e.A && merged[n-1].B == e.B {
			merged[n-1].Mark = merged[n-1].Max(e.Mark)
			continue
		}
		merged = append(merged, e)
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

func comparePoint(a, b [3]float64) int {
	for k := range 3 {
		if c := cmp.Compare(a[k], b[k]); c != 0 {
			return c
		}
	}
	return 0
}

func compareEdge(a, b Edge) int {
	if c := comparePoint(a.A, b.A); c != 0 {
		return c
	}
	return comparePoint(a.B, b.B)
}

// Tolerance is how far a sidecar endpoint may lie from the vertex it names on a mesh whose world-space bounding box has diagonal diag: 0.01% of it, at least 1 µm, so text formats that round coordinates still match while neighbouring vertices of a dense mesh never do.
func Tolerance(diag float64) float64 {
	return max(diag*1e-4, 1e-6)
}

// Match returns the mark of each edge of a mesh whose two ends lie within Tolerance of a marked edge's ends. coords holds the mesh's vertex positions in world space, edges its edges as pairs of indices into coords; the result is keyed by edges' entries with the lower index first, and an edge that several marks match gets their Mark.Max.
func Match(marks []Edge, coords [][3]float64, edges [][2]uint32) map[[2]uint32]Mark {
	return MatchHits(marks, coords, edges, nil)
}

// MatchHits is Match that also sets hit[i] when marks[i] matches an edge; hit is nil or holds one entry per mark, so a caller matching several meshes can find the marks none of them has.
func MatchHits(marks []Edge, coords [][3]float64, edges [][2]uint32, hit []bool) map[[2]uint32]Mark {
	out := make(map[[2]uint32]Mark)
	if len(marks) == 0 || len(coords) == 0 || len(edges) == 0 {
		return out
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range coords {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	d := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	tol := Tolerance(math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]))

	edgeSet := make(map[[2]uint32]bool, len(edges))
	for _, e := range edges {
		if e[0] != e[1] {
			edgeSet[[2]uint32{min(e[0], e[1]), max(e[0], e[1])}] = true
		}
	}
	cell := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	grid := make(map[[3]int64][]uint32, len(coords))
	for i, p := range coords {
		c := cell(p)
		grid[c] = append(grid[c], uint32(i))
	}
	near := func(p [3]float64) []uint32 {
		var ids []uint32
		c := cell(p)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, i := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						q := coords[i]
						if dd := (q[0]-p[0])*(q[0]-p[0]) + (q[1]-p[1])*(q[1]-p[1]) + (q[2]-p[2])*(q[2]-p[2]); dd <= tol*tol {
							ids = append(ids, i)
						}
					}
				}
			}
		}
		return ids
	}
	for mi, m := range marks {
		if m.IsZero() {
			continue
		}
		as, bs := near(m.A), near(m.B)
		for _, a := range as {
			for _, b := range bs {
				k := [2]uint32{min(a, b), max(a, b)}
				if a == b || !edgeSet[k] {
					continue
				}
				out[k] = out[k].Max(m.Mark)
				if hit != nil {
					hit[mi] = true
				}
			}
		}
	}
	return out
}

// Unhit returns the marks whose hit entry MatchHits left false, such as those of a hidden part, which a command that edits meshes carries to its output unchanged.
func Unhit(marks []Edge, hit []bool) []Edge {
	var out []Edge
	for i, m := range marks {
		if i < len(hit) && !hit[i] {
			out = append(out, m)
		}
	}
	return out
}

// Edges lists marks, keyed by pairs of indices into coords as Match returns them, as world-space edges in canonical order.
func Edges(coords [][3]float64, marks map[[2]uint32]Mark) []Edge {
	out := make([]Edge, 0, len(marks))
	for k, m := range marks {
		if m.IsZero() || int(k[0]) >= len(coords) || int(k[1]) >= len(coords) {
			continue
		}
		out = append(out, Edge{A: coords[k[0]], B: coords[k[1]], Mark: m})
	}
	return Canonical(out)
}
