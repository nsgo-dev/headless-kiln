package interiormap

import (
	"bytes"
	"context"
	"image"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func mustVariants(t *testing.T, raw string) []Variant {
	t.Helper()
	vs, err := ParseVariants(raw)
	if err != nil {
		t.Fatal(err)
	}
	return vs
}

func TestParseVariants(t *testing.T) {
	vs := mustVariants(t, "unlit, lit+warm ,lit+curtains+occupied,lit+blinds+cool")
	if len(vs) != 4 || vs[0].Lit || !vs[1].Lit || vs[1].Kelvin != warmKelvin || !vs[2].Curtains || !vs[2].Occupied || !vs[3].Blinds || vs[3].Kelvin != coolKelvin {
		t.Fatalf("parsed %+v", vs)
	}
	for _, bad := range []string{"", "lit+unlit", "warm", "lit+curtains+blinds", "lit,lit", "lit+disco", "occupied+empty"} {
		if _, err := ParseVariants(bad); err == nil {
			t.Errorf("ParseVariants(%q) accepted", bad)
		}
	}
}

func TestBakeAtlasGridAndDeterminism(t *testing.T) {
	opts := AtlasOptions{Rooms: 3, Variants: mustVariants(t, "unlit,lit"), Cell: 24, Depth: 1, Seed: 5, Device: rendercore.DeviceCPU}
	a, rep, err := BakeAtlas(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if a.Bounds() != image.Rect(0, 0, 72, 48) || rep.Cols != 3 || rep.Rows != 2 || rep.Cell != 24 || rep.Width != 72 || rep.Height != 48 || len(rep.Rooms) != 3 {
		t.Fatalf("atlas %v, report %+v", a.Bounds(), rep)
	}
	if math.Abs(rep.BackWall-1.0/3) > 1e-12 || rep.Device != rendercore.DeviceCPU {
		t.Fatalf("report %+v", rep)
	}
	b, _, err := BakeAtlas(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("two bakes of the same options differ")
	}
	// Every cell is a room, not the empty sky.
	for r := range rep.Rows {
		for c := range rep.Cols {
			if meanLuma(a, image.Rect(c*24, r*24, (c+1)*24, (r+1)*24)) < 0.01 {
				t.Errorf("cell %d,%d is black", c, r)
			}
		}
	}
}

func TestBakeAtlasRejectsBadOptions(t *testing.T) {
	vs := mustVariants(t, "lit")
	for _, o := range []AtlasOptions{
		{Rooms: 0, Variants: vs, Cell: 32, Depth: 1},
		{Rooms: MaxRooms + 1, Variants: vs, Cell: 32, Depth: 1},
		{Rooms: 1, Variants: vs, Cell: MinCell - 1, Depth: 1},
		{Rooms: 1, Variants: vs, Cell: 32, Depth: 0},
		{Rooms: 1, Cell: 32, Depth: 1},
	} {
		if _, _, err := BakeAtlas(context.Background(), o); err == nil {
			t.Errorf("BakeAtlas(%+v) accepted", o)
		}
	}
}

// TestBackWallProjection renders a bare room whose back wall is red and side walls green and finds the back wall where BackWallRatio puts it: the centred square 1/(1+2 depth) of the cell wide.
func TestBackWallProjection(t *testing.T) {
	const cell = 64
	for _, depth := range []float64{0.5, 1} {
		room := Room{bare: true, Wall: "#20b020", backWall: "#d02020", Floor: "#202020"}
		a, _, err := BakeAtlas(context.Background(), AtlasOptions{Rooms: 1, Variants: mustVariants(t, "lit"), Cell: cell, Depth: depth, Device: rendercore.DeviceCPU, rooms: []Room{room}})
		if err != nil {
			t.Fatal(err)
		}
		r := BackWallRatio(depth)
		lo := (0.5 - r/2) * cell
		hi := (0.5 + r/2) * cell
		red := func(x, y int) bool {
			c := a.RGBAAt(x, y)
			return int(c.R) > int(c.G)+40 && int(c.R) > int(c.B)+40
		}
		mid := cell / 2
		for _, x := range []int{int(lo) + 3, int(hi) - 3} {
			if !red(x, mid) {
				t.Errorf("depth %g: x=%d inside the back wall [%.1f, %.1f] is %v, not the red back wall", depth, x, lo, hi, a.RGBAAt(x, mid))
			}
			if !red(mid, x) {
				t.Errorf("depth %g: y=%d inside the back wall is %v", depth, x, a.RGBAAt(mid, x))
			}
		}
		for _, x := range []int{int(lo) - 3, int(hi) + 3} {
			if red(x, mid) {
				t.Errorf("depth %g: x=%d outside the back wall [%.1f, %.1f] is red", depth, x, lo, hi)
			}
			if red(mid, x) {
				t.Errorf("depth %g: y=%d outside the back wall is red", depth, x)
			}
		}
	}
}

func TestCellUV(t *testing.T) {
	const depth = 1.0
	r := BackWallRatio(depth)
	// Looking straight in, every point of the window sees the back wall behind it, shrunk towards the centre.
	for _, uv := range [][2]float64{{0, 0}, {0.3, 0.8}, {1, 1}} {
		u, v := CellUV(uv[0], uv[1], [3]float64{0, 0, 1}, depth)
		if math.Abs(u-(0.5+(uv[0]-0.5)*r)) > 1e-12 || math.Abs(v-(0.5+(uv[1]-0.5)*r)) > 1e-12 {
			t.Errorf("straight in at %v: got %g,%g", uv, u, v)
		}
	}
	// From the window's centre at 45 degrees to the left, the ray meets the left wall half way back, which the bake camera saw at 0.5 - 0.5/(1+2*depth*0.5).
	u, v := CellUV(0.5, 0.5, [3]float64{-1, 0, 1}, depth)
	if want := 0.5 - 0.5/(1+depth); math.Abs(u-want) > 1e-12 || math.Abs(v-0.5) > 1e-12 {
		t.Errorf("left wall: got %g,%g, want %g,0.5", u, v, want)
	}
	// A shallow ray reaches the back wall of a room as deep as it is wide, but meets the left wall of a room three times deeper first, which the bake saw nearer the cell's edge.
	shallow := [3]float64{-0.2, 0, 1}
	if u1, _ := CellUV(0.5, 0.5, shallow, 1); math.Abs(u1-(0.5-0.2*BackWallRatio(1))) > 1e-12 {
		t.Errorf("shallow ray, depth 1: u %g", u1)
	}
	if u3, _ := CellUV(0.5, 0.5, shallow, 3); math.Abs(u3-(0.5-0.5/6)) > 1e-12 {
		t.Errorf("shallow ray, depth 3: u %g, want %g", u3, 0.5-0.5/6)
	}
}

func TestVariantsDiffer(t *testing.T) {
	vs := mustVariants(t, "unlit,lit,lit+curtains,lit+occupied,lit+warm,lit+cool,lit+blinds")
	a, _, err := BakeAtlas(context.Background(), AtlasOptions{Rooms: 1, Variants: vs, Cell: 32, Depth: 1, Seed: 3, Device: rendercore.DeviceCPU})
	if err != nil {
		t.Fatal(err)
	}
	cell := func(i int) image.Rectangle { return image.Rect(0, i*32, 32, (i+1)*32) }
	unlit, lit := meanLuma(a, cell(0)), meanLuma(a, cell(1))
	if lit < 1.5*unlit {
		t.Errorf("lit room luma %.3f is not well above unlit %.3f", lit, unlit)
	}
	for i, name := range []string{"", "", "curtains", "occupied", "", "", "blinds"} {
		if name != "" && changed(a, cell(1), cell(i)) < 4 {
			t.Errorf("%s looks the same as lit", name)
		}
	}
	if warm, cool := redOverBlue(a, cell(4)), redOverBlue(a, cell(5)); warm <= cool {
		t.Errorf("warm red/blue %.3f not above cool %.3f", warm, cool)
	}
}

func meanLuma(img *image.RGBA, r image.Rectangle) float64 {
	var s float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			s += (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
		}
	}
	return s / float64(r.Dx()*r.Dy())
}

// changed counts the pixels of cell b more than 30 levels away from cell a in some channel.
func changed(img *image.RGBA, a, b image.Rectangle) int {
	n := 0
	for y := range a.Dy() {
		for x := range a.Dx() {
			ca, cb := img.RGBAAt(a.Min.X+x, a.Min.Y+y), img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			if max(math.Abs(float64(ca.R)-float64(cb.R)), math.Abs(float64(ca.G)-float64(cb.G)), math.Abs(float64(ca.B)-float64(cb.B))) > 30 {
				n++
			}
		}
	}
	return n
}

func redOverBlue(img *image.RGBA, r image.Rectangle) float64 {
	var red, blue float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			red += float64(c.R)
			blue += float64(c.B)
		}
	}
	return red / max(blue, 1)
}

func tagBuilding(t *testing.T, seed int64, litRatio float64, vs []Variant) (*sceneclothedit1.Scene, FacadeReport) {
	t.Helper()
	sc, _, err := scenespline.BuildBuilding(scenespline.BuildingSpec{Style: scenespline.BuildingStyleModern, Floors: 3, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := TagFacade(sc.Built, FacadeOptions{Glass: []string{"glass", "emissive"}, MinSize: DefaultMinWindow, Rooms: 4, Variants: vs, LitRatio: litRatio, Seed: seed})
	if err != nil {
		t.Fatal(err)
	}
	return sc, rep
}

func TestTagFacade(t *testing.T) {
	vs := mustVariants(t, "unlit,lit,lit+curtains")
	sc, rep := tagBuilding(t, 7, 0.4, vs)
	n := len(rep.Windows)
	if n < 12 {
		t.Fatalf("found %d windows on a three-storey modern building", n)
	}
	if want := int(math.Round(0.4 * float64(n))); rep.Lit != want {
		t.Errorf("%d lit windows of %d, want %d", rep.Lit, n, want)
	}
	for room, use := range rep.RoomUse {
		if use != n/4 && use != (n+3)/4 {
			t.Errorf("room %d shows behind %d of %d windows, want an even share", room, use, n)
		}
	}
	for _, w := range rep.Windows {
		if w.Room < 0 || w.Room >= 4 || w.Variant < 0 || w.Variant >= len(vs) || w.Cell != w.Variant*4+w.Room {
			t.Fatalf("window %d: room %d variant %d cell %d", w.Index, w.Room, w.Variant, w.Cell)
		}
		if w.Lit != vs[w.Variant].Lit {
			t.Errorf("window %d: lit %v but variant %s", w.Index, w.Lit, vs[w.Variant].Name)
		}
		if math.Abs(w.Normal[1]) > 1e-9 || w.Width < DefaultMinWindow || w.Height < DefaultMinWindow {
			t.Errorf("window %d: normal %v size %gx%g", w.Index, w.Normal, w.Width, w.Height)
		}
		p := sc.Built.Drawables[w.drawable].Parts[w.part]
		if p.Material.Name != InteriorMaterial {
			t.Fatalf("window %d is in material %q", w.Index, p.Material.Name)
		}
		// Window UVs span 0..1 each way, with v = 0 along the top edge.
		umin, umax, vmin, vmax := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		var topY float32 = -math.MaxFloat32
		var topV float32
		for i := w.verts[0]; i < w.verts[1]; i++ {
			uv := p.Mesh.UVs[i]
			umin, umax = min(umin, float64(uv.X)), max(umax, float64(uv.X))
			vmin, vmax = min(vmin, float64(uv.Y)), max(vmax, float64(uv.Y))
			if p.Mesh.Positions[i].Y > topY {
				topY, topV = p.Mesh.Positions[i].Y, uv.Y
			}
			if uv2 := p.Mesh.UV2s[i]; int(uv2.X) != w.Cell || (uv2.Y == 1) != w.Lit {
				t.Fatalf("window %d vertex %d: TEXCOORD_1 %v, want cell %d lit %v", w.Index, i, uv2, w.Cell, w.Lit)
			}
		}
		if math.Abs(umin) > 1e-5 || math.Abs(umax-1) > 1e-5 || math.Abs(vmin) > 1e-5 || math.Abs(vmax-1) > 1e-5 || topV > 1e-5 {
			t.Errorf("window %d: UVs u %g..%g v %g..%g, top v %g", w.Index, umin, umax, vmin, vmax, topV)
		}
	}

	_, again := tagBuilding(t, 7, 0.4, vs)
	if !reflect.DeepEqual(rep.Windows, again.Windows) {
		t.Error("the same seed assigned windows differently")
	}
	_, other := tagBuilding(t, 8, 0.4, vs)
	same := true
	for i := range other.Windows {
		same = same && other.Windows[i].Cell == rep.Windows[i].Cell
	}
	if same {
		t.Error("seeds 7 and 8 assigned every window the same cell")
	}
}

func TestTagFacadeLitRatioNeedsVariants(t *testing.T) {
	sc, _, err := scenespline.BuildBuilding(scenespline.BuildingSpec{Style: scenespline.BuildingStyleModern, Floors: 2, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	opts := FacadeOptions{Glass: []string{"glass"}, MinSize: DefaultMinWindow, Rooms: 2, Variants: mustVariants(t, "unlit"), LitRatio: 0.5}
	if _, err := TagFacade(sc.Built, opts); err == nil {
		t.Error("lit ratio 0.5 with no lit variant was accepted")
	}
	opts.Variants, opts.LitRatio = mustVariants(t, "lit"), 1
	if _, err := TagFacade(sc.Built, opts); err != nil {
		t.Errorf("all windows lit with only a lit variant: %v", err)
	}
}
