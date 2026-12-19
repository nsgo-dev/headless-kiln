package scenevetclinic

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// hotspotTestSheet is 2 m wide at 256 texels (128 texels per metre) with a 2-texel margin, 0.015625 m.
const hotspotTestSheet = `
width: 2
size: 256
padding: 2
strips:
  - {name: panel_square, rect: [0, 0, 0.5, 0.5], tags: [panel]}
  - {name: panel_wide, rect: [0.5, 0, 1, 0.25], tags: [panel]}
  - {name: small_square, rect: [0.75, 0.25, 1, 0.5], tags: [panel]}
  - {name: panel_tall, rect: [0.5, 0.25, 0.75, 1], tags: [panel]}
  - {name: edge_strip, rect: [0, 0.9375, 0.5, 1], tags: [edge, tileable-u]}
`

const hotspotTestMargin = 2.0 / 256

func hotspotTestBuilt(mesh render3d.Mesh) *scenemodel.Built {
	return makeTrimTestBuilt(struct {
		obj  string
		mat  string
		mesh render3d.Mesh
	}{obj: "part", mat: "Trim", mesh: mesh})
}

func hotspotTestSpec(t *testing.T) *TrimSheetSpec {
	t.Helper()
	spec, err := ParseTrimSheetSpec([]byte(hotspotTestSheet))
	if err != nil {
		t.Fatalf("parse sheet: %v", err)
	}
	return spec
}

func hotspotRun(t *testing.T, mesh render3d.Mesh, opts HotspotOptions) (*scenemodel.Built, HotspotReport) {
	t.Helper()
	b := hotspotTestBuilt(mesh)
	rep, err := MapBuiltHotspots(b, "", hotspotTestSpec(t), opts)
	if err != nil {
		t.Fatalf("MapBuiltHotspots: %v", err)
	}
	return b, rep
}

func hotspotRectByName(t *testing.T, rep HotspotReport, name string) HotspotRectStats {
	t.Helper()
	for _, r := range rep.Rects {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no rect %q", name)
	return HotspotRectStats{}
}

// hotspotAssertInside checks every island's placed UV bounds sit inside its rect, inset by the margin, except along the axes the rect tiles.
func hotspotAssertInside(t *testing.T, rep HotspotReport) {
	t.Helper()
	const tol = 2e-4
	for _, isl := range rep.Islands {
		if isl.Rect == "" {
			continue
		}
		r := hotspotRectByName(t, rep, isl.Rect)
		lo, hi := isl.UV[0], isl.UV[2]
		if lo < r.U0+hotspotTestMargin-tol || (!r.TileU && hi > r.U1-hotspotTestMargin+tol) {
			t.Errorf("island %s#%d U [%v, %v] outside %s [%v, %v]", isl.Part, isl.Island, lo, hi, r.Name, r.U0, r.U1)
		}
		lo, hi = isl.UV[1], isl.UV[3]
		if hi > r.V1-hotspotTestMargin+tol || (!r.TileV && lo < r.V0+hotspotTestMargin-tol) {
			t.Errorf("island %s#%d V [%v, %v] outside %s [%v, %v]", isl.Part, isl.Island, lo, hi, r.Name, r.V0, r.V1)
		}
	}
}

// hotspotAssertDensity checks every triangle's UV area against its world area at its island's reported density.
func hotspotAssertDensity(t *testing.T, m render3d.Mesh, size int, density func(normal math3d.Vec3, centroid math3d.Vec2) float64) {
	t.Helper()
	for tri := 0; tri < len(m.Indices)/3; tri++ {
		a, b, c := m.Indices[tri*3], m.Indices[tri*3+1], m.Indices[tri*3+2]
		pa, pb, pc := m.Positions[a], m.Positions[b], m.Positions[c]
		world := 0.5 * float64(pb.Sub(pa).Cross(pc.Sub(pa)).Len())
		ua, ub, uc := m.UVs[a], m.UVs[b], m.UVs[c]
		uvArea := 0.5 * math.Abs(float64((ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X)))
		if world < 1e-9 {
			continue
		}
		got := math.Sqrt(uvArea/world) * float64(size)
		cen := math3d.Vec2{X: (ua.X + ub.X + uc.X) / 3, Y: (ua.Y + ub.Y + uc.Y) / 3}
		want := density(pb.Sub(pa).Cross(pc.Sub(pa)).Norm(), cen)
		if math.Abs(got-want) > 1e-3*want {
			t.Errorf("triangle %d density %v texels/m, want %v", tri, got, want)
		}
		// Hotspotting rotates and scales but never mirrors: the UV winding matches a front-facing view (V runs down).
		if (ub.X-ua.X)*(uc.Y-ua.Y)-(ub.Y-ua.Y)*(uc.X-ua.X) > 0 {
			t.Errorf("triangle %d is mirrored in UV", tri)
		}
	}
}

func TestHotspotBoxPicksSquareRect(t *testing.T) {
	b, rep := hotspotRun(t, makeTrimTestBox(0, 0, 0, 1, 1, 1), HotspotOptions{Margin: -1})
	if rep.TargetDensity != 128 || rep.TotalTriangles != 12 || rep.MappedTriangles != 12 || len(rep.Islands) != 6 {
		t.Fatalf("report %+v", rep)
	}
	// A 1 m square face fills the 1 m square rect inside its margin: scale 1 - 2*0.015625.
	for _, isl := range rep.Islands {
		if isl.Rect != "panel_square" || isl.Scale != 0.9688 || isl.Density != 124 || isl.Length != 1 || isl.Breadth != 1 {
			t.Errorf("island %+v", isl)
		}
	}
	hotspotAssertInside(t, rep)
	hotspotAssertDensity(t, b.Drawables[0].Parts[0].Mesh, 256, func(math3d.Vec3, math3d.Vec2) float64 { return 124 })
}

func TestHotspotWideBoxAlignsLongAxis(t *testing.T) {
	// 1 x 0.5 x 1: the four walls are 1 m wide by 0.5 m tall, the caps 1 m square.
	b, rep := hotspotRun(t, makeTrimTestBox(0, 0, 0, 1, 0.5, 1), HotspotOptions{Margin: -1})
	walls := 0
	for _, isl := range rep.Islands {
		switch {
		case isl.Length == 1 && isl.Breadth == 0.5:
			walls++
			if isl.Rect != "panel_wide" {
				t.Errorf("wall %+v, want panel_wide", isl)
			}
			if w, h := isl.UV[2]-isl.UV[0], isl.UV[3]-isl.UV[1]; w < 1.9*h {
				t.Errorf("wall long axis not along U: %v x %v", w, h)
			}
		case isl.Rect != "panel_square":
			t.Errorf("cap %+v, want panel_square", isl)
		}
	}
	if walls != 4 {
		t.Fatalf("got %d walls", walls)
	}
	hotspotAssertInside(t, rep)
	hotspotAssertDensity(t, b.Drawables[0].Parts[0].Mesh, 256, func(_ math3d.Vec3, c math3d.Vec2) float64 {
		if c.X > 0.5 {
			return 0.9375 * 128 // panel_wide: 0.5 m tall less two margins fills 0.234375 UV.
		}
		return 124
	})
}

// makeHotspotBeveledPanel is a 1.5 x 0.5 m plate whose 1.4 x 0.4 m face sits 0.05 m proud on 45-degree chamfers.
func makeHotspotBeveledPanel() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.7, Y: -0.2, Z: 0.05}, {X: 0.7, Y: -0.2, Z: 0.05}, {X: 0.7, Y: 0.2, Z: 0.05}, {X: -0.7, Y: 0.2, Z: 0.05},
		{X: -0.75, Y: -0.25}, {X: 0.75, Y: -0.25}, {X: 0.75, Y: 0.25}, {X: -0.75, Y: 0.25},
	}
	idx := []uint32{
		0, 1, 2, 0, 2, 3, // face
		4, 5, 1, 4, 1, 0, // bottom chamfer
		5, 6, 2, 5, 2, 1, // right chamfer
		6, 7, 3, 6, 3, 2, // top chamfer
		7, 4, 0, 7, 0, 3, // left chamfer
	}
	return render3d.Mesh{Positions: pos, Indices: idx}
}

func TestHotspotBeveledPanel(t *testing.T) {
	b, rep := hotspotRun(t, makeHotspotBeveledPanel(), HotspotOptions{Margin: -1})
	if len(rep.Islands) != 5 || rep.MappedTriangles != 10 {
		t.Fatalf("report %+v", rep)
	}
	for _, isl := range rep.Islands {
		switch {
		case isl.Length == 1.4:
			// The face's 3.5:1 aspect suits the tall rect best, so it turns a quarter so its long axis runs down V.
			if isl.Rect != "panel_tall" || math.Abs(isl.Rotation) != 90 || isl.Tiled != "" {
				t.Errorf("face %+v", isl)
			}
			if w, h := isl.UV[2]-isl.UV[0], isl.UV[3]-isl.UV[1]; h < 3*w {
				t.Errorf("face long axis not along V: %v x %v", w, h)
			}
		default:
			if isl.Rect != "edge_strip" || isl.Tiled != "u" {
				t.Errorf("chamfer %+v", isl)
			}
		}
	}
	hotspotAssertInside(t, rep)
	m := b.Drawables[0].Parts[0].Mesh
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("tangents not regenerated")
	}
	// The chamfers overflow along U, so tell islands apart by facing rather than by where they land.
	hotspotAssertDensity(t, m, 256, func(n math3d.Vec3, _ math3d.Vec2) float64 {
		for _, isl := range rep.Islands {
			if (n.Z > 0.99) == (isl.Rect == "panel_tall") {
				return isl.Density
			}
		}
		return 0
	})
}

func TestHotspotLongStripTilesAlongU(t *testing.T) {
	// A 4 m rail 0.1 m square in section: its sides only fit the strip that tiles along U.
	_, rep := hotspotRun(t, makeTrimTestBox(0, 0, 0, 4, 0.1, 0.1), HotspotOptions{Margin: -1})
	edge := hotspotRectByName(t, rep, "edge_strip")
	sides := 0
	for _, isl := range rep.Islands {
		if isl.Length != 4 {
			continue
		}
		sides++
		// 0.0625 UV less two margins over 0.1 m at 2 m per UV: scale 0.9375, so 4 m runs 1.875 UV from the rect's start.
		if isl.Rect != "edge_strip" || isl.Scale != 0.9375 || isl.Tiled != "u" {
			t.Fatalf("side %+v", isl)
		}
		if math.Abs(isl.UV[0]-(edge.U0+hotspotTestMargin)) > 1e-4 || isl.UV[2] != 1.8828 || isl.UV[2] <= edge.U1 {
			t.Errorf("side U %v..%v, want overflow past %v from %v", isl.UV[0], isl.UV[2], edge.U1, edge.U0+hotspotTestMargin)
		}
		if isl.UV[1] < edge.V0+hotspotTestMargin-1e-4 || isl.UV[3] > edge.V1-hotspotTestMargin+1e-4 {
			t.Errorf("side V %v..%v leaves the strip", isl.UV[1], isl.UV[3])
		}
	}
	if sides != 4 {
		t.Fatalf("got %d sides", sides)
	}
	hotspotAssertInside(t, rep)
}

func TestHotspotTagsAndUVIslands(t *testing.T) {
	_, rep := hotspotRun(t, makeTrimTestBox(0, 0, 0, 1, 1, 1), HotspotOptions{Margin: -1, Tags: []string{"edge"}})
	for _, isl := range rep.Islands {
		if isl.Rect != "edge_strip" {
			t.Fatalf("island %+v left the edge rects", isl)
		}
	}
	b := hotspotTestBuilt(makeTrimTestBox(0, 0, 0, 1, 1, 1))
	if _, err := MapBuiltHotspots(b, "", hotspotTestSpec(t), HotspotOptions{Tags: []string{"none"}}); err == nil {
		t.Fatal("unknown tag accepted")
	}

	// A 2 x 1 m quad whose existing UVs are turned 30 degrees: it moves as one island, keeping its shape, and turns back.
	c, s := float32(math.Cos(math.Pi/6)), float32(math.Sin(math.Pi/6))
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 2}, {X: 2, Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{}, {X: 0.2 * c, Y: -0.2 * s}, {X: 0.2*c - 0.1*s, Y: -0.2*s - 0.1*c}, {X: -0.1 * s, Y: -0.1 * c}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	b, rep = hotspotRun(t, quad, HotspotOptions{Islands: HotspotIslandsUV, Margin: -1})
	if len(rep.Islands) != 1 || rep.Islands[0].Rect != "panel_wide" || rep.Islands[0].Length != 2 || rep.Islands[0].Breadth != 1 || rep.Islands[0].Rotation != -30 {
		t.Fatalf("uv island %+v", rep.Islands)
	}
	hotspotAssertInside(t, rep)
	hotspotAssertDensity(t, b.Drawables[0].Parts[0].Mesh, 256, func(math3d.Vec3, math3d.Vec2) float64 { return rep.Islands[0].Density })

	if _, err := MapBuiltHotspots(hotspotTestBuilt(makeTrimTestBox(0, 0, 0, 1, 1, 1)), "", hotspotTestSpec(t), HotspotOptions{Islands: HotspotIslandsUV}); err == nil {
		t.Fatal("uv islands accepted a mesh without UVs")
	}
}

func TestHotspotDeterministic(t *testing.T) {
	b1, r1 := hotspotRun(t, makeHotspotBeveledPanel(), HotspotOptions{Margin: 3})
	b2, r2 := hotspotRun(t, makeHotspotBeveledPanel(), HotspotOptions{Margin: 3})
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("reports differ:\n%+v\n%+v", r1, r2)
	}
	if !reflect.DeepEqual(b1.Drawables[0].Parts[0].Mesh, b2.Drawables[0].Parts[0].Mesh) {
		t.Fatal("meshes differ between runs")
	}
}
