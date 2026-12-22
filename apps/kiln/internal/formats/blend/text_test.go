package blend

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
)

// goFonts are the fonts text_b52.blend names beside it, from golang.org/x/image's embedded copies; Go Mono is packed into the file.
var goFonts = map[string][]byte{"Go-Regular.ttf": goregular.TTF, "Go-Bold.ttf": gobold.TTF, "Go-Italic.ttf": goitalic.TTF, "Go-Bold-Italic.ttf": gobolditalic.TTF}

func openGoFont(p string) ([]byte, error) {
	if d, ok := goFonts[path.Base(p)]; ok {
		return d, nil
	}
	return nil, os.ErrNotExist
}

// textGolden is what testdata/gen/make_text_fixtures.py records of the mesh Blender evaluates for each text object.
type textGolden struct {
	Blender string `json:"blender"`
	Objects map[string]struct {
		Vertices      [][3]float64 `json:"vertices"`
		Faces         [][]int32    `json:"faces"`
		MaterialIndex []int32      `json:"materialIndex"`
		Smooth        []bool       `json:"smooth"`
	} `json:"objects"`
}

// TestTextMatchesBlender holds every text object's mesh to Blender's: the same bounds and vertices within 2e-4, as a set since Blender's flat fill orders them its own way, the same side quads with their material and shading, and as many fill triangles per material facing the same way. The tolerance allows the half font unit (1.8e-4 at size 1 in Go Mono) an on-curve point sfnt cannot tell from an implied one can be off by.
func TestTextMatchesBlender(t *testing.T) {
	const tol = 2e-4
	data, err := os.ReadFile("testdata/text_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g textGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	blendData, err := os.ReadFile(filepath.Join("testdata", "text_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := ReadOptions(blendData, Options{Open: openGoFont})
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	// The truncated box and the built-in font are reported, and nothing else.
	reported := map[string]bool{}
	for _, w := range sc.Warnings {
		reported[w.Target] = true
		if w.Target != "box_truncate" && w.Target != "builtin" {
			t.Errorf("warning: %+v", w)
		}
	}
	if !reported["box_truncate"] || !reported["builtin"] {
		t.Errorf("the truncated box and the built-in font are not reported: %+v", sc.Warnings)
	}
	if o := byName["builtin"]; o == nil || o.Mesh == nil || o.Mesh.Faces() == 0 {
		t.Errorf("the built-in font's text has no mesh")
	}
	names := make([]string, 0, len(g.Objects))
	for n := range g.Objects {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		want := g.Objects[name]
		t.Run(name, func(t *testing.T) {
			o := byName[name]
			if o == nil || o.Mesh == nil {
				t.Fatalf("no mesh for %s", name)
			}
			m := o.Mesh
			got := make([][3]float64, len(m.Positions))
			for i, p := range m.Positions {
				got[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
			}
			if len(got) != len(want.Vertices) {
				t.Errorf("%d vertices, Blender has %d", len(got), len(want.Vertices))
			}
			gb, wb := bounds(got), bounds(want.Vertices)
			for k := range 6 {
				if math.Abs(gb[k]-wb[k]) > tol {
					t.Errorf("bounds %v, Blender's %v", gb, wb)
					break
				}
			}
			unmatched, worst := matchPoints(got, want.Vertices, tol)
			if unmatched > 0 {
				t.Errorf("%d of Blender's %d vertices have none of ours within %g", unmatched, len(want.Vertices), tol)
			}
			t.Logf("%d vertices, worst %.1g from Blender's", len(got), worst)
			if m.Faces() != len(want.Faces) {
				t.Errorf("%d faces, Blender has %d", m.Faces(), len(want.Faces))
			}
			gotKinds, wantKinds := map[string]int{}, map[string]int{}
			var gotQuads, wantQuads [][3]float64
			for f := range m.Faces() {
				a, b := m.Face(f)
				gotKinds[faceKind(b-a, m.MaterialIndex[f], !m.SharpFaces[f])]++
				if b-a == 4 {
					gotQuads = append(gotQuads, quadKey(got, m.CornerVerts[a:b], m.MaterialIndex[f]))
				}
			}
			for f, fv := range want.Faces {
				wantKinds[faceKind(len(fv), want.MaterialIndex[f], want.Smooth[f])]++
				if len(fv) == 4 {
					wantQuads = append(wantQuads, quadKey(want.Vertices, fv, want.MaterialIndex[f]))
				}
			}
			if fmt.Sprint(gotKinds) != fmt.Sprint(wantKinds) {
				t.Errorf("faces by corners, material and shading %v, Blender's %v", gotKinds, wantKinds)
			}
			if n, _ := matchPoints(gotQuads, wantQuads, 2*tol); n > 0 {
				t.Errorf("%d of Blender's %d quads have none of ours with the same material and corners within %g", n, len(wantQuads), 2*tol)
			}
			// Every triangle faces +Z or -Z, as Blender's do: the up-facing count per material must agree.
			up := func(pos [][3]float64, fv []int32) bool {
				n := cross3(sub3(pos[fv[1]], pos[fv[0]]), sub3(pos[fv[2]], pos[fv[0]]))
				return n[2] > 0
			}
			gotUp, wantUp := map[int32]int{}, map[int32]int{}
			for f := range m.Faces() {
				a, b := m.Face(f)
				if b-a == 3 && up(got, m.CornerVerts[a:b]) {
					gotUp[m.MaterialIndex[f]]++
				}
			}
			for f, fv := range want.Faces {
				if len(fv) == 3 && up(want.Vertices, fv) {
					wantUp[want.MaterialIndex[f]]++
				}
			}
			if fmt.Sprint(gotUp) != fmt.Sprint(wantUp) {
				t.Errorf("up-facing triangles by material %v, Blender's %v", gotUp, wantUp)
			}
		})
	}
}

func bounds(p [][3]float64) [6]float64 {
	b := [6]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range p {
		for k := range 3 {
			b[k], b[k+3] = min(b[k], v[k]), max(b[k+3], v[k])
		}
	}
	return b
}

func faceKind(corners int, mat int32, smooth bool) string {
	return fmt.Sprintf("%d/%d/%v", corners, mat, smooth)
}

// quadKey stands for a quad by a point: its corners' centre, its corners' spread folded in so quads sharing a centre differ, and its material far off along Z.
func quadKey(pos [][3]float64, fv []int32, mat int32) [3]float64 {
	var c [3]float64
	for _, v := range fv {
		for k := range 3 {
			c[k] += pos[v][k] / 4
		}
	}
	spread := 0.0
	for _, v := range fv {
		spread += math.Abs(pos[v][0]-c[0]) + math.Abs(pos[v][1]-c[1]) + math.Abs(pos[v][2]-c[2])
	}
	return [3]float64{c[0] + spread/8, c[1], c[2] + 1000*float64(mat)}
}

// matchPoints pairs each point of want with an unused point of got within tol, returning how many found none and the largest distance of those that did.
func matchPoints(got, want [][3]float64, tol float64) (int, float64) {
	pair, worst := pairPoints(got, want, tol)
	unmatched := 0
	for _, i := range pair {
		if i < 0 {
			unmatched++
		}
	}
	return unmatched, worst
}

// pairPoints pairs each point of want with the nearest unused point of got within tol, -1 for none, returning the pairing and the largest distance paired.
func pairPoints(got, want [][3]float64, tol float64) ([]int, float64) {
	cell := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	grid := map[[3]int64][]int{}
	for i, p := range got {
		c := cell(p)
		grid[c] = append(grid[c], i)
	}
	used := make([]bool, len(got))
	pair := make([]int, len(want))
	worst := 0.0
	for wi, w := range want {
		c := cell(w)
		best, bd := -1, math.Inf(1)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, i := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if used[i] {
							continue
						}
						p := got[i]
						d := math.Max(math.Abs(p[0]-w[0]), math.Max(math.Abs(p[1]-w[1]), math.Abs(p[2]-w[2])))
						if d <= tol && d < bd {
							best, bd = i, d
						}
					}
				}
			}
		}
		pair[wi] = best
		if best >= 0 {
			used[best] = true
			worst = max(worst, bd)
		}
	}
	return pair, worst
}
