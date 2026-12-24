package footprint

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/placement"
)

// box returns the 12 triangles of the closed box from lo to hi.
func box(lo, hi [3]float64) [][3][3]float64 {
	v := func(x, y, z int) [3]float64 {
		p := [3]float64{lo[0], lo[1], lo[2]}
		if x == 1 {
			p[0] = hi[0]
		}
		if y == 1 {
			p[1] = hi[1]
		}
		if z == 1 {
			p[2] = hi[2]
		}
		return p
	}
	quads := [][4][3]int{
		{{0, 0, 0}, {1, 0, 0}, {1, 0, 1}, {0, 0, 1}}, {{0, 1, 0}, {0, 1, 1}, {1, 1, 1}, {1, 1, 0}},
		{{0, 0, 0}, {0, 1, 0}, {1, 1, 0}, {1, 0, 0}}, {{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}},
		{{0, 0, 0}, {0, 0, 1}, {0, 1, 1}, {0, 1, 0}}, {{1, 0, 0}, {1, 1, 0}, {1, 1, 1}, {1, 0, 1}},
	}
	var out [][3][3]float64
	for _, q := range quads {
		c := [4][3]float64{}
		for i, k := range q {
			c[i] = v(k[0], k[1], k[2])
		}
		out = append(out, [3][3]float64{c[0], c[1], c[2]}, [3][3]float64{c[0], c[2], c[3]})
	}
	return out
}

func compute(t *testing.T, tris [][3][3]float64, doors []Marker, edit func(*Options)) *Result {
	t.Helper()
	o := DefaultOptions()
	o.Name = "test"
	if edit != nil {
		edit(&o)
	}
	res, err := FromTriangles(tris, doors, o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func wantOK(t *testing.T, res *Result) {
	t.Helper()
	if !res.OK {
		t.Fatalf("footprint refused: %+v", res.Diagnostics)
	}
}

// lShape is two boxes forming an L of three unit cells from the origin: two along +X, one more toward +Z.
func lShape() [][3][3]float64 {
	return append(box([3]float64{0, 0, 0}, [3]float64{2, 1, 1}), box([3]float64{0, 0, 1}, [3]float64{1, 1.5, 2})...)
}

func TestLShapeMask(t *testing.T) {
	res := compute(t, lShape(), nil, func(o *Options) { o.Align = AlignCorner })
	wantOK(t, res)
	f := res.Footprint
	if want := []string{"xx", "x."}; !slices.Equal(f.Mask, want) {
		t.Fatalf("mask %q, want %q", f.Mask, want)
	}
	if f.Pivot != (placement.Cell{}) || res.Covered != 3 {
		t.Fatalf("pivot %v covered %d, want (0,0) and 3", f.Pivot, res.Covered)
	}
	if want := []int{0, 1, 2, 3}; !slices.Equal(f.Rotations, want) {
		t.Fatalf("rotations %v, want %v: an L looks different at every quarter turn", f.Rotations, want)
	}
	if res.OriginOffset != [2]float64{-0.5, -0.5} {
		t.Fatalf("origin offset %v, want the origin on the pivot cell's corner", res.OriginOffset)
	}
	// Centred cells put the origin in the middle of a cell, so the L's cells are only partly covered and a lower coverage is needed to keep them.
	res = compute(t, lShape(), nil, func(o *Options) { o.Coverage = 0.25 })
	wantOK(t, res)
	if want := []string{"xxx", "xxx", "xx."}; !slices.Equal(res.Footprint.Mask, want) {
		t.Fatalf("centred mask %q, want %q", res.Footprint.Mask, want)
	}
}

func TestPivotChoices(t *testing.T) {
	tris := box([3]float64{-1.5, 0, -1.5}, [3]float64{1.5, 1, 1.5})
	for pivot, want := range map[string]placement.Cell{PivotOrigin: {X: 1, Y: 1}, PivotCenter: {X: 1, Y: 1}, PivotBottomCenter: {X: 1, Y: 2}} {
		res := compute(t, tris, nil, func(o *Options) { o.Pivot = pivot })
		wantOK(t, res)
		if res.Footprint.Pivot != want {
			t.Errorf("pivot %s = %v, want %v", pivot, res.Footprint.Pivot, want)
		}
	}
	res := compute(t, box([3]float64{2.5, 0, 2.5}, [3]float64{3.5, 1, 3.5}), nil, nil)
	wantOK(t, res)
	if want := []string{"....", "....", "....", "...x"}; !slices.Equal(res.Footprint.Mask, want) || res.Footprint.Pivot != (placement.Cell{}) {
		t.Fatalf("mask %q pivot %v, want %q widened to the origin's cell", res.Footprint.Mask, res.Footprint.Pivot, want)
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeFootprintPivotOutside || res.Diagnostics[0].Severity != diag.Info {
		t.Fatalf("diagnostics %+v, want one footprint-pivot-outside info", res.Diagnostics)
	}
}

func TestHexLattice(t *testing.T) {
	for _, hex := range []string{HexPointy, HexFlat} {
		g := Grid{Lattice: placement.Hex, Hex: hex, Cell: 2}
		for _, c := range []placement.Cell{{X: 0, Y: 0}, {X: 3, Y: -2}, {X: -1, Y: 4}} {
			x, z := g.Center(c)
			if got := g.CellAt(x, z); got != c {
				t.Fatalf("%s: CellAt(Center(%v)) = %v", hex, c, got)
			}
			for _, n := range placement.Hex.Neighbors(c) {
				nx, nz := g.Center(n)
				if d := math.Hypot(nx-x, nz-z); math.Abs(d-g.Cell) > 1e-9 {
					t.Fatalf("%s: neighbour %v of %v is %g away, want %g", hex, n, c, d, g.Cell)
				}
			}
		}
	}
	// Three hexagons that meet at a corner, laid exactly over cells (0,0), (1,0) and (0,1), make the hex.yaml tower of pkg/placement's own tests.
	g := Grid{Lattice: placement.Hex, Hex: HexPointy, Cell: 1}
	tris := hexTiles(g, placement.Cell{}, placement.Cell{X: 1}, placement.Cell{Y: 1})
	res := compute(t, tris, nil, func(o *Options) { o.Lattice = placement.Hex })
	wantOK(t, res)
	if want := []string{"xx", "x."}; !slices.Equal(res.Footprint.Mask, want) {
		t.Fatalf("hex mask %q, want %q", res.Footprint.Mask, want)
	}
	if want := []int{0, 1}; !slices.Equal(res.Footprint.Rotations, want) {
		t.Fatalf("hex rotations %v, want %v: a third of a turn brings the triangle of cells back, shifted", res.Footprint.Rotations, want)
	}
}

// hexTiles returns flat hexagons exactly over cells of g.
func hexTiles(g Grid, cells ...placement.Cell) [][3][3]float64 {
	var out [][3][3]float64
	for _, c := range cells {
		cx, cz := g.Center(c)
		k := g.Corners(c)
		for i := range k {
			j := (i + 1) % len(k)
			out = append(out, [3][3]float64{{cx, 0, cz}, {k[i][0], 0, k[i][1]}, {k[j][0], 0, k[j][1]}})
		}
	}
	return out
}

func TestRotationSymmetry(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tris  [][3][3]float64
		doors []Marker
		want  []int
	}{
		{"square", box([3]float64{-1, 0, -1}, [3]float64{1, 1, 1}), nil, nil},
		{"rectangle", box([3]float64{-1, 0, -1.5}, [3]float64{1, 1, 1.5}), nil, []int{0, 1}},
		{"square with a door", box([3]float64{-1, 0, -1}, [3]float64{1, 1, 1}), []Marker{{Name: "door", Pos: [3]float64{0.5, 0, 1}, Forward: [3]float64{0, 0, 1}}}, []int{0, 1, 2, 3}},
	} {
		res := compute(t, tc.tris, tc.doors, func(o *Options) { o.Align = AlignCorner })
		wantOK(t, res)
		if !slices.Equal(res.Footprint.Rotations, tc.want) {
			t.Errorf("%s: rotations %v, want %v", tc.name, res.Footprint.Rotations, tc.want)
		}
	}
	res := compute(t, lShape(), nil, func(o *Options) { o.Align, o.Rotations = AlignCorner, "0,2" })
	if want := []int{0, 2}; !slices.Equal(res.Footprint.Rotations, want) {
		t.Fatalf("explicit rotations %v, want %v", res.Footprint.Rotations, want)
	}
}

func TestHeightMinIgnoresOverhang(t *testing.T) {
	tris := append(box([3]float64{-0.5, 0, -0.5}, [3]float64{0.5, 2, 0.5}), box([3]float64{-1.5, 2, -1.5}, [3]float64{1.5, 2.2, 1.5})...)
	res := compute(t, tris, nil, nil)
	wantOK(t, res)
	if want := []string{"xxx", "xxx", "xxx"}; !slices.Equal(res.Footprint.Mask, want) {
		t.Fatalf("whole-model mask %q, want the roof's %q", res.Footprint.Mask, want)
	}
	res = compute(t, tris, nil, func(o *Options) { o.HeightMin = 1 })
	wantOK(t, res)
	if want := []string{"x"}; !slices.Equal(res.Footprint.Mask, want) {
		t.Fatalf("ground mask %q, want the post's %q", res.Footprint.Mask, want)
	}
}

func TestOpenWallsFillHoles(t *testing.T) {
	// Four walls on no floor, cut below their tops so nothing horizontal is left: seen from above only their outline remains, and filling it covers the room.
	var tris [][3][3]float64
	for _, w := range [][2][3]float64{
		{{-1.5, 0, -1.5}, {1.5, 3, -1.4}}, {{-1.5, 0, 1.4}, {1.5, 3, 1.5}},
		{{-1.5, 0, -1.5}, {-1.4, 3, 1.5}}, {{1.4, 0, -1.5}, {1.5, 3, 1.5}},
	} {
		tris = append(tris, box(w[0], w[1])...)
	}
	res := compute(t, tris, nil, func(o *Options) { o.HeightMin = 1 })
	wantOK(t, res)
	if want := []string{"xxx", "xxx", "xxx"}; !slices.Equal(res.Footprint.Mask, want) {
		t.Fatalf("filled mask %q, want %q", res.Footprint.Mask, want)
	}
	res = compute(t, tris, nil, func(o *Options) { o.HeightMin, o.FillHoles, o.Coverage = 1, false, 0.05 })
	wantOK(t, res)
	if want := []string{"xxx", "x.x", "xxx"}; !slices.Equal(res.Footprint.Mask, want) {
		t.Fatalf("unfilled mask %q, want %q", res.Footprint.Mask, want)
	}
}

// house is a 3 by 2 cell building whose door, on its +Z wall, faces +Z.
func house() ([][3][3]float64, []Marker) {
	return box([3]float64{-1.5, 0, -1.5}, [3]float64{1.5, 2, 0.5}), []Marker{{Name: "door", Pos: [3]float64{0, 0, 0.5}, Forward: [3]float64{0, 0, 1}}}
}

func TestDoorAddsEntranceAndPlaces(t *testing.T) {
	tris, doors := house()
	res := compute(t, tris, doors, nil)
	wantOK(t, res)
	f := res.Footprint
	if want := []string{"xxx", "xxx"}; !slices.Equal(f.Mask, want) || f.Pivot != (placement.Cell{X: 1, Y: 1}) {
		t.Fatalf("mask %q pivot %v, want %q pivot (1,1)", f.Mask, f.Pivot, want)
	}
	if want := []placement.Entrance{{Cell: placement.Cell{X: 1, Y: 2}, Requires: []string{"road"}}}; f.Adjacent != nil || !reflect.DeepEqual(f.Entrances, want) {
		t.Fatalf("adjacent %v entrances %+v, want none and %+v", f.Adjacent, f.Entrances, want)
	}
	want := []Door{{Name: "door", Cell: placement.Cell{}, Front: placement.Cell{Y: 1}}}
	if !reflect.DeepEqual(res.Doors, want) {
		t.Fatalf("doors %+v, want %+v", res.Doors, want)
	}
	// A door node facing sideways at the middle of the cell still opens toward the free side.
	sideways := []Marker{{Name: "entrance", Pos: [3]float64{0, 0, 0}, Forward: [3]float64{1, 0, 0}}}
	if res := compute(t, tris, sideways, nil); res.Doors[0].Front != (placement.Cell{Y: 1}) {
		t.Fatalf("sideways door front %v, want (0,1)", res.Doors[0].Front)
	}

	doc, _, err := Merge(nil, placement.Square, []placement.Footprint{f})
	if err != nil {
		t.Fatal(err)
	}
	place := func(road placement.Cell, rotation int) placement.Result {
		var area placement.Area
		area.AddRect(placement.Cell{}, 12, 12, "grass")
		area.Add(road, "road")
		grid, err := placement.NewGrid[int](doc, &area)
		if err != nil {
			t.Fatal(err)
		}
		return grid.CanPlace("test", placement.Cell{X: 5, Y: 5}, rotation)
	}
	at := placement.Cell{X: 5, Y: 5}
	if r := place(at.Add(res.Doors[0].Front), 0); !r.OK() {
		t.Fatalf("road in front of the door refused: %v", r.Problems)
	}
	if r := place(at.Add(placement.Square.Rotate(res.Doors[0].Front, 1)), 1); !r.OK() {
		t.Fatalf("road in front of the turned door refused: %v", r.Problems)
	}
	if r := place(placement.Cell{X: 10, Y: 10}, 0); r.OK() || r.Problems[0].Reason != placement.EntranceMissingTag {
		t.Fatalf("road far away gave %v, want entrance missing tag", r.Problems)
	}
	// A road along the back wall is not at the door.
	if r := place(at.Add(placement.Cell{Y: -2}), 0); r.OK() || r.Problems[0].Reason != placement.EntranceMissingTag || r.Problems[0].Cell != at.Add(res.Doors[0].Front) {
		t.Fatalf("road behind the house gave %v, want the door's entrance missing its tag", r.Problems)
	}
}

func TestEnclosedDoor(t *testing.T) {
	tris := box([3]float64{-1.5, 0, -1.5}, [3]float64{1.5, 1, 1.5})
	res := compute(t, tris, []Marker{{Name: "door", Forward: [3]float64{0, 0, 1}}}, nil)
	wantOK(t, res)
	if !res.Doors[0].Enclosed || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeFootprintDoorEnclosed {
		t.Fatalf("doors %+v diagnostics %+v, want an enclosed door warning", res.Doors, res.Diagnostics)
	}
}

func TestRefusals(t *testing.T) {
	res := compute(t, nil, nil, nil)
	if res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeFootprintEmpty {
		t.Fatalf("empty model: %+v", res.Diagnostics)
	}
	res = compute(t, box([3]float64{0, 0, 0}, [3]float64{70, 1, 1}), nil, nil)
	if res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodeFootprintTooLarge || res.Diagnostics[0].Severity != diag.Error {
		t.Fatalf("long model: %+v", res.Diagnostics)
	}
	res = compute(t, box([3]float64{-0.5, 0, -0.5}, [3]float64{-0.4, 1, 0.5}), nil, nil)
	if res.OK || res.Diagnostics[0].Code != diag.CodeFootprintEmpty {
		t.Fatalf("thin post: %+v", res.Diagnostics)
	}
	o := DefaultOptions()
	o.Requires, o.Forbids = []string{"soil"}, []string{"soil"}
	if err := o.Validate(); err == nil {
		t.Fatal("a tag both required and forbidden validated")
	}
}

func TestRoundTripAndDeterminism(t *testing.T) {
	tris, doors := house()
	a := compute(t, tris, doors, func(o *Options) { o.Forbids = []string{"water"} })
	rev := slices.Clone(tris)
	slices.Reverse(rev)
	b := compute(t, rev, doors, func(o *Options) { o.Forbids = []string{"water"} })
	l := compute(t, lShape(), nil, func(o *Options) { o.Align = AlignCorner })
	l.Footprint.Name = "corner"
	encode := func(fps ...placement.Footprint) []byte {
		doc, _, err := Merge(nil, placement.Square, fps)
		if err != nil {
			t.Fatal(err)
		}
		data, err := placement.Encode(doc)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	da, db := encode(a.Footprint, l.Footprint), encode(l.Footprint, b.Footprint)
	if string(da) != string(db) {
		t.Fatalf("documents differ:\n%s\n%s", da, db)
	}
	parsed, err := placement.Parse(da)
	if err != nil {
		t.Fatal(err)
	}
	want, _, _ := Merge(nil, placement.Square, []placement.Footprint{a.Footprint, l.Footprint})
	if !reflect.DeepEqual(parsed, want) {
		t.Fatalf("round trip:\n%+v\n%+v", parsed, want)
	}
}

func TestMergeKeepsOthers(t *testing.T) {
	existing := &placement.Document{Version: 1, Lattice: placement.Square, Footprints: []placement.Footprint{
		{Name: "zeta", Mask: []string{"x"}}, {Name: "barn", Mask: []string{"xx"}},
	}}
	doc, replaced, err := Merge(existing, placement.Square, []placement.Footprint{{Name: "barn", Mask: []string{"x"}}, {Name: "alpha", Mask: []string{"x"}}})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range doc.Footprints {
		names = append(names, f.Name)
	}
	if !slices.Equal(names, []string{"alpha", "barn", "zeta"}) || !slices.Equal(replaced, []string{"barn"}) || doc.Footprints[1].Mask[0] != "x" {
		t.Fatalf("names %v replaced %v barn %v", names, replaced, doc.Footprints[1].Mask)
	}
	if _, _, err := Merge(existing, placement.Hex, nil); err == nil {
		t.Fatal("merged a hex footprint into a square document")
	}
	rules, err := ParseTags([]byte("barn: {forbids: [water], adjacent: [road]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	o := rules["barn"].Apply(Options{Adjacent: []string{"road", "fence"}})
	if !slices.Equal(o.Adjacent, []string{"road", "fence"}) || !slices.Equal(o.Forbids, []string{"water"}) {
		t.Fatalf("applied tags %+v", o)
	}
	if _, err := ParseTags([]byte("barn: {near: [road]}\n")); err == nil {
		t.Fatal("an unknown tag list parsed")
	}
}

// cottage is a 48 by 32 sprite: a 16 pixel wide chimney over a 3 cell wide base.
func cottage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	for y := range 32 {
		for x := range 48 {
			if y >= 16 || x >= 16 && x < 32 {
				img.SetNRGBA(x, y, color.NRGBA{200, 120, 80, 255})
			}
		}
	}
	return img
}

func TestSpriteAlpha(t *testing.T) {
	o := DefaultOptions()
	o.Name, o.Cell = "cottage", 16
	res, err := FromAlpha(cottage(), 0, o)
	if err != nil {
		t.Fatal(err)
	}
	wantOK(t, res)
	if want := []string{".x.", "xxx"}; !slices.Equal(res.Footprint.Mask, want) || res.Footprint.Pivot != (placement.Cell{X: 1, Y: 1}) {
		t.Fatalf("mask %q pivot %v, want %q pivot (1,1)", res.Footprint.Mask, res.Footprint.Pivot, want)
	}
	res, err = FromAlpha(cottage(), 16, o)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"xxx"}; !slices.Equal(res.Footprint.Mask, want) || res.OriginOffset != [2]float64{0, 7.5} {
		t.Fatalf("base mask %q offset %v, want %q and the bottom centre 7.5 pixels below the pivot's centre", res.Footprint.Mask, res.OriginOffset, want)
	}
}

func TestPreviewGolden(t *testing.T) {
	tris, doors := house()
	sq := compute(t, tris, doors, nil)
	g := Grid{Lattice: placement.Hex, Hex: HexPointy, Cell: 1}
	hex := compute(t, append(hexTiles(g, placement.Cell{}, placement.Cell{X: 1}, placement.Cell{Y: 1}), box([3]float64{-0.3, 0, -0.3}, [3]float64{0.3, 1, 0.3})...), nil, func(o *Options) { o.Lattice = placement.Hex })
	img := Preview([]*Result{sq, hex}, 6)
	if b := img.Bounds(); b.Dx() > 64 || b.Dy() > 36 {
		t.Fatalf("preview is %dx%d, over the 64x36 golden limit", b.Dx(), b.Dy())
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "preview.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
	if Preview([]*Result{compute(t, nil, nil, nil)}, 6) != nil {
		t.Fatal("a preview of no footprint is not nil")
	}
}
