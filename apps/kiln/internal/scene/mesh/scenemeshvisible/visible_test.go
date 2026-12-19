package scenemeshvisible

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// model is a list of triangles named by the face they belong to, with corners welded by position.
type model struct {
	tris  []Tri
	names []string
	ids   map[[3]float64]int32
}

func (m *model) id(p [3]float64) int32 {
	if m.ids == nil {
		m.ids = map[[3]float64]int32{}
	}
	id, ok := m.ids[p]
	if !ok {
		id = int32(len(m.ids))
		m.ids[p] = id
	}
	return id
}

// quad adds the quad of cyclic corners c, wound so its front faces along n.
func (m *model) quad(name string, c [4][3]float64, n [3]float64, occludes bool) {
	for _, t := range [2][3][3]float64{{c[0], c[1], c[2]}, {c[0], c[2], c[3]}} {
		tri := Tri{P: t, Front: true, Occludes: occludes}
		if dot(normal(&tri), n) < 0 {
			tri.P[1], tri.P[2] = tri.P[2], tri.P[1]
		}
		for k := range 3 {
			tri.V[k] = m.id(tri.P[k])
		}
		m.tris = append(m.tris, tri)
		m.names = append(m.names, name)
	}
}

// box adds the six faces of the box from lo to hi, named name+"-x" and so on, facing out, or in when inward.
func (m *model) box(name string, lo, hi [3]float64, inward bool) {
	for a := range 3 {
		u, v := (a+1)%3, (a+2)%3
		for _, side := range []int{-1, 1} {
			var c [4][3]float64
			at := lo[a]
			if side > 0 {
				at = hi[a]
			}
			for k, uv := range [4][2]float64{{lo[u], lo[v]}, {hi[u], lo[v]}, {hi[u], hi[v]}, {lo[u], hi[v]}} {
				c[k][a], c[k][u], c[k][v] = at, uv[0], uv[1]
			}
			var n [3]float64
			n[a] = float64(side)
			if inward {
				n[a] = -n[a]
			}
			sign := "-"
			if side > 0 {
				sign = "+"
			}
			m.quad(name+sign+"xyz"[a:a+1], c, n, true)
		}
	}
}

// building is a walled room split by an interior wall, standing at the far edge of a plaza: the outer shell 4 x 3 x 4 m, the room inside its 0.2 m walls facing in, the interior wall across it at x = 2, and the plaza along the -Z side.
func building() *model {
	m := &model{}
	m.box("outer", [3]float64{0, 0, 0}, [3]float64{4, 3, 4}, false)
	m.box("room", [3]float64{0.2, 0.2, 0.2}, [3]float64{3.8, 2.8, 3.8}, true)
	m.box("wall", [3]float64{1.95, 0.2, 0.2}, [3]float64{2.05, 2.8, 3.8}, false)
	m.quad("plaza", [4][3]float64{{-8, 0, -8}, {12, 0, -8}, {12, 0, -0.5}, {-8, 0, -0.5}}, [3]float64{0, 1, 0}, true)
	return m
}

// plazaEyes stand along the plaza at eye height.
func plazaEyes() [][3]float64 {
	var eyes [][3]float64
	for _, x := range []float64{-6, -3, 0, 2, 4, 7, 10} {
		eyes = append(eyes, [3]float64{x, 1.7, -5})
	}
	return eyes
}

func keep(t *testing.T, m *model, o Options) (map[string]bool, Report) {
	t.Helper()
	k, rep, err := Keep(context.Background(), m.tris, o)
	if err != nil {
		t.Fatal(err)
	}
	// A face counts as kept when any of its triangles is.
	faces := map[string]bool{}
	for i, name := range m.names {
		faces[name] = faces[name] || k[i]
	}
	return faces, rep
}

func expect(t *testing.T, faces map[string]bool, kept, removed []string) {
	t.Helper()
	for _, f := range kept {
		if !faces[f] {
			t.Errorf("%s removed, want it kept", f)
		}
	}
	for _, f := range removed {
		if faces[f] {
			t.Errorf("%s kept, want it removed", f)
		}
	}
}

func allOf(prefix string) []string {
	var out []string
	for _, a := range []string{"x", "y", "z"} {
		out = append(out, prefix+"-"+a, prefix+"+"+a)
	}
	return out
}

// TestPlazaSeesTheFrontOnly holds the cube maps to keeping, from the plaza, the outside faces turned to it and removing the far side's outside face, the roof above eye height, the underside, the room behind the near wall, including its far wall facing the plaza, and the interior wall.
func TestPlazaSeesTheFrontOnly(t *testing.T) {
	m := building()
	faces, rep := keep(t, m, Options{Eyes: plazaEyes(), Resolution: 128})
	removed := append([]string{"outer+z", "outer+y", "outer-y"}, append(allOf("room"), allOf("wall")...)...)
	expect(t, faces, []string{"outer-z", "outer-x", "outer+x", "plaza"}, removed)
	if rep.Viewpoints != 7 || rep.KeptTriangles != 8 || rep.RemovedTriangles != len(m.tris)-8 {
		t.Errorf("report %+v, want 7 viewpoints keeping 8 of %d triangles", rep, len(m.tris))
	}
	// At least the far side's outside face (12 m2), the roof and the underside (16 m2 each).
	if rep.RemovedArea < 12+16+16 {
		t.Errorf("removed %g m2, want at least the far side, roof and underside", rep.RemovedArea)
	}

	// A window in the near wall shows the room's far wall to the plaza.
	glass := building()
	for i, n := range glass.names {
		if n == "outer-z" {
			glass.tris[i].Occludes = false
		}
	}
	faces, _ = keep(t, glass, Options{Eyes: plazaEyes(), Resolution: 128})
	expect(t, faces, []string{"outer-z", "room+z"}, []string{"outer+z", "room-z"})

	// One ring of shared corners around what is kept reaches the far side's outside face, which shares corners with the sides.
	faces, _ = keep(t, m, Options{Eyes: plazaEyes(), Resolution: 128, Grow: 1})
	expect(t, faces, []string{"outer+z", "outer+y", "outer-y"}, allOf("room"))
}

// TestGroundRemovesUndersides holds ground mode to removing the faces turned down at or below the plane alone: the building's underside, not the room's ceiling above it nor the floors facing up.
func TestGroundRemovesUndersides(t *testing.T) {
	m := building()
	zero := 0.0
	for _, o := range []Options{{Ground: &zero}, {GroundAtBottom: true}} {
		faces, rep := keep(t, m, o)
		var kept []string
		for f := range faces {
			if f != "outer-y" {
				kept = append(kept, f)
			}
		}
		expect(t, faces, kept, []string{"outer-y"})
		if rep.RemovedTriangles != 2 || rep.RemovedArea != 16 || rep.Ground == nil || *rep.Ground != 0 {
			t.Errorf("report %+v, want the 16 m2 underside removed at ground 0", rep)
		}
	}
}

// TestRoomViewpointKeepsTheRoom holds a viewpoint inside the room to keeping the room's faces it sees and the interior wall's face toward it, and removing what lies past the wall and the outside of the building.
func TestRoomViewpointKeepsTheRoom(t *testing.T) {
	m := building()
	faces, _ := keep(t, m, Options{Eyes: [][3]float64{{1, 1.5, 2}}, Resolution: 128})
	expect(t, faces, []string{"room-x", "room-y", "room+y", "room-z", "room+z", "wall-x"}, append([]string{"room+x", "wall+x"}, allOf("outer")...))
}

// TestSubpixelTriangle holds a triangle too small to cover a pixel to counting one where its centre is not hidden.
func TestSubpixelTriangle(t *testing.T) {
	m := &model{}
	m.quad("speck", [4][3]float64{{-0.001, -0.001, 5}, {0.001, -0.001, 5}, {0.001, 0.001, 5}, {-0.001, 0.001, 5}}, [3]float64{0, 0, -1}, true)
	eye := [][3]float64{{0, 0, 0}}
	if faces, _ := keep(t, m, Options{Eyes: eye, Resolution: 64}); !faces["speck"] {
		t.Error("an unhidden speck was removed")
	}
	m.quad("screen", [4][3]float64{{-1, -1, 2}, {1, -1, 2}, {1, 1, 2}, {-1, 1, 2}}, [3]float64{0, 0, -1}, true)
	faces, rep := keep(t, m, Options{Eyes: eye, Resolution: 64})
	if faces["speck"] || !faces["screen"] {
		t.Errorf("faces %v, want the speck behind the screen removed", faces)
	}
	if rep.Unseen {
		t.Error("report says nothing was seen")
	}
}

// TestUnseenKeepsAll holds Keep to keeping every triangle when no viewpoint sees any, rather than emptying the model.
func TestUnseenKeepsAll(t *testing.T) {
	m := &model{}
	m.box("outer", [3]float64{0, 0, 0}, [3]float64{4, 3, 4}, false)
	_, rep := keep(t, m, Options{Eyes: [][3]float64{{2, 1.5, 2}}, Resolution: 32})
	if !rep.Unseen || rep.RemovedTriangles != 0 || rep.KeptTriangles != len(m.tris) {
		t.Errorf("report %+v, want every triangle kept as unseen", rep)
	}
}

// TestKeepDeterministic holds Keep to the same answer however many workers render.
func TestKeepDeterministic(t *testing.T) {
	m := building()
	eyes := append(plazaEyes(), [3]float64{1, 1.5, 2}, [3]float64{3, 1.5, 2})
	run := func(procs int) string {
		defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
		k, rep, err := Keep(context.Background(), m.tris, Options{Eyes: eyes, Resolution: 96})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(k, rep.KeptTriangles, rep.RemovedArea)
	}
	one := run(1)
	for _, p := range []int{2, 3, 8} {
		if got := run(p); got != one {
			t.Errorf("GOMAXPROCS %d: %s, want %s", p, got, one)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, o := range []Options{{}, {Eyes: [][3]float64{{0, 0, 0}}, Resolution: MaxResolution + 1}, {Eyes: [][3]float64{{0, 0, 0}}, Grow: -1}} {
		if err := o.Validate(); err == nil {
			t.Errorf("%+v validated", o)
		}
	}
	if _, _, err := Keep(context.Background(), nil, Options{}); err == nil || !strings.Contains(err.Error(), "no viewpoints") {
		t.Errorf("Keep without viewpoints: %v", err)
	}
}
