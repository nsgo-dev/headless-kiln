package scenewall_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// build compiles and extracts the sculpt of data.
func build(t *testing.T, data string) (*sceneclothedit2.SculptField, render3d.Mesh) {
	t.Helper()
	doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(data))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	return f, m
}

// shape is how many pieces m is in, its vertices joined by position, and its Euler characteristic: 2 for one piece without a hole through it.
func shape(m render3d.Mesh) (pieces, euler int) {
	id := map[[3]float32]int{}
	var up []int
	find := func(i int) int {
		for up[i] != i {
			up[i] = up[up[i]]
			i = up[i]
		}
		return i
	}
	at := func(i uint32) int {
		p := m.Positions[i]
		k := [3]float32{p.X, p.Y, p.Z}
		n, ok := id[k]
		if !ok {
			n = len(up)
			id[k], up = n, append(up, n)
		}
		return n
	}
	edges := map[[2]int]bool{}
	for t := 0; t < len(m.Indices); t += 3 {
		v := [3]int{at(m.Indices[t]), at(m.Indices[t+1]), at(m.Indices[t+2])}
		for c := range 3 {
			a, b := v[c], v[(c+1)%3]
			edges[[2]int{min(a, b), max(a, b)}] = true
			up[find(a)] = find(b)
		}
	}
	for i := range up {
		if find(i) == i {
			pieces++
		}
	}
	return pieces, len(up) - len(edges) + len(m.Indices)/3
}

// bowl is a pot .2 m wide with a wall of the given thickness, whose hollow is open above and which ends where the two meet, or where a slanted cut through the whole of it ends it.
func bowl(wall float64, slanted bool, surface string, resolution int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "version: 1\nname: pot\nresolution: %d\nmaterials:\n- {name: m, color: \"#c99a52\"%s}\nprimitives:\n", resolution, surface)
	fmt.Fprintf(&b, "- {name: pot, shape: sphere, material: m, radius: .1}\n")
	fmt.Fprintf(&b, "- {name: hollow, shape: capsule, op: subtract, k: .001, a: [0, 0, 0], b: [0, .3, 0], radius: %g}\n", .1-wall)
	if slanted {
		fmt.Fprintf(&b, "- {name: slant, shape: box, op: subtract, k: .001, pos: [0, .057, 0], size: [.5, .2, .5], rot: [.5, 0, 0]}\n")
	}
	return b.String()
}

// TestThinWallsStayWhole checks that a pot whose wall is half a cell to two cells thick comes out in one piece without holes, with an even rim, for a round and a slanted cut, and that a wall the grid still cannot hold is told of.
func TestThinWallsStayWhole(t *testing.T) {
	const resolution = 64
	cell := .2 / (resolution - 5)
	for _, cells := range []float64{.5, 1, 2} {
		for _, slanted := range []bool{false, true} {
			for _, surface := range []string{"", ", surface: straw"} {
				name := fmt.Sprintf("%g cells slanted %v%s", cells, slanted, surface)
				f, m := build(t, bowl(cells*cell, slanted, surface, resolution))
				if pieces, euler := shape(m); pieces != 1 || euler != 2 {
					t.Errorf("%s: %d pieces with an Euler characteristic of %d, want one without a hole", name, pieces, euler)
				}
				// The rim lies on a plane, and the highest vertex over it in each direction tells how even it is.
				nx, ny, nz := 0.0, 1.0, 0.0
				if slanted {
					ny, nz = math.Cos(.5), math.Sin(.5)
				}
				const sectors = 48
				var top [sectors]float64
				for k := range top {
					top[k] = math.Inf(-1)
				}
				for _, p := range m.Positions {
					k := int((math.Atan2(float64(p.Z), float64(p.X))/(2*math.Pi)+.5)*sectors) % sectors
					top[k] = max(top[k], float64(p.X)*nx+float64(p.Y)*ny+float64(p.Z)*nz)
				}
				lo, hi := math.Inf(1), math.Inf(-1)
				for _, h := range top {
					lo, hi = min(lo, h), max(hi, h)
				}
				if hi-lo > f.Voxel() {
					t.Errorf("%s: the rim is uneven by %.2f cells", name, (hi-lo)/f.Voxel())
				}
				told := false
				for _, d := range sceneclothedit2.SculptNoteDiagnostics("t.sculpt.yaml", nil, f) {
					told = told || d.Code == diag.CodeSculptThinFeature && strings.Contains(d.Message, "hollow") && strings.Contains(d.Message, "the wall it leaves")
				}
				if thin := cells*cell < 1.8*f.Voxel(); told != thin {
					t.Errorf("%s: wall %.2f cells of the grid it was sampled on, told of: %v", name, cells*cell/f.Voxel(), told)
				}
			}
		}
	}
}

// TestThickWallsKeepTheirGrid checks that a cut that leaves no thin wall changes neither the grid nor the field.
func TestThickWallsKeepTheirGrid(t *testing.T) {
	f, _ := build(t, bowl(.04, false, "", 64))
	if f.Resolution() != 64 {
		t.Errorf("a pot with a thick wall was sampled at resolution %d, not 64", f.Resolution())
	}
}
