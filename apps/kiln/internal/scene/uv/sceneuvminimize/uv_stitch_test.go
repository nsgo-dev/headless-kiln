package sceneuvminimize

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstitch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// smartCube is a unit cube Smart-UV-projected into one island per face.
func smartCube(t *testing.T) *scenemodel.Built {
	t.Helper()
	b := makeBuiltSingle("box", makeTestBoxMesh(1, 1, 1))
	if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectSmart, AngleLimit: 66, PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4}}); err != nil {
		t.Fatal(err)
	}
	m := &b.Drawables[0].Parts[0].Mesh
	if _, n := sceneuvstitch.UvIslandLabels(m, sceneuvstitch.MeshTriangles(m)); n != 6 {
		t.Fatalf("smart-projected cube has %d islands, want 6", n)
	}
	return b
}

// continuousEdges counts 3D edges shared by two triangles whose UVs agree at both ends.
func continuousEdges(m *scenemodel.Part) int {
	type end struct{ a, b math3d.Vec2 }
	sides := map[[2]math3d.Vec3][]end{}
	for _, t := range sceneuvstitch.MeshTriangles(&m.Mesh) {
		for k := range 3 {
			x, y := t[k], t[(k+1)%3]
			px, py := m.Mesh.Positions[x], m.Mesh.Positions[y]
			if px.X > py.X || (px.X == py.X && (px.Y > py.Y || (px.Y == py.Y && px.Z > py.Z))) {
				x, y = y, x
				px, py = py, px
			}
			sides[[2]math3d.Vec3{px, py}] = append(sides[[2]math3d.Vec3{px, py}], end{m.Mesh.UVs[x], m.Mesh.UVs[y]})
		}
	}
	n := 0
	for _, s := range sides {
		if len(s) == 2 && s[0] == s[1] {
			n++
		}
	}
	return n
}

func islandBox(m *scenemodel.Part, island int) sceneuvstitch.UVSelection {
	label, _ := sceneuvstitch.UvIslandLabels(&m.Mesh, sceneuvstitch.MeshTriangles(&m.Mesh))
	box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for v, l := range label {
		if l == island {
			uv := m.Mesh.UVs[v]
			box = [4]float64{min(box[0], float64(uv.X)), min(box[1], float64(uv.Y)), max(box[2], float64(uv.X)), max(box[3], float64(uv.Y))}
		}
	}
	return sceneuvstitch.UVSelection{Box: box, HasBox: true}
}

func TestStitchCubeIslands(t *testing.T) {
	b := smartCube(t)
	part := &b.Drawables[0].Parts[0]
	positions := slices.Clone(part.Mesh.Positions)
	indices := slices.Clone(part.Mesh.Indices)
	contBefore := continuousEdges(part)

	rep, err := sceneuvstitch.StitchBuiltUVs(b, "", islandBox(part, 0))
	if err != nil {
		t.Fatal(err)
	}
	if rep.IslandsBefore != 6 || rep.StitchedEdges != 4 || rep.MovedIslands != 4 || rep.IslandsAfter != 2 {
		t.Errorf("stitching one face's seams: %+v, want 6 -> 2 islands over 4 edges", rep)
	}
	if got := continuousEdges(part); got != contBefore+rep.StitchedEdges {
		t.Errorf("continuous edges %d -> %d, want +%d", contBefore, got, rep.StitchedEdges)
	}
	if !slices.Equal(part.Mesh.Positions, positions) || !slices.Equal(part.Mesh.Indices, indices) {
		t.Error("stitch changed positions or triangles")
	}
	if len(part.Mesh.Tangents) != len(part.Mesh.Positions) {
		t.Error("tangents not regenerated")
	}

	all := smartCube(t)
	rep, err = sceneuvstitch.StitchBuiltUVs(all, "", sceneuvstitch.UVSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.IslandsAfter != 1 || rep.StitchedEdges != 5 || rep.MovedIslands != 5 {
		t.Errorf("stitching every seam: %+v, want one island over 5 edges", rep)
	}
	if got := continuousEdges(&all.Drawables[0].Parts[0]); got != contBefore+5 {
		t.Errorf("continuous edges %d after stitching every seam, want %d", got, contBefore+5)
	}

	again := smartCube(t)
	if _, err := sceneuvstitch.StitchBuiltUVs(again, "", sceneuvstitch.UVSelection{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.Drawables[0].Parts[0].Mesh.UVs, all.Drawables[0].Parts[0].Mesh.UVs) {
		t.Error("stitch is not deterministic")
	}

	none := smartCube(t)
	orig := slices.Clone(none.Drawables[0].Parts[0].Mesh.UVs)
	rep, err = sceneuvstitch.StitchBuiltUVs(none, "", sceneuvstitch.UVSelection{Box: [4]float64{5, 5, 6, 6}, HasBox: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.StitchedEdges != 0 || rep.IslandsAfter != 6 || !slices.Equal(none.Drawables[0].Parts[0].Mesh.UVs, orig) {
		t.Errorf("empty selection stitched: %+v", rep)
	}
}

func TestWeldUVs(t *testing.T) {
	b := smartCube(t)
	m := &b.Drawables[0].Parts[0].Mesh
	orig := slices.Clone(m.UVs)
	rep, err := sceneuvstitch.WeldBuiltUVs(b, "", 0, sceneuvstitch.UVSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Moved != 0 || rep.Selected != len(orig) || !slices.Equal(m.UVs, orig) {
		t.Errorf("weld 0 is not a no-op: %+v", rep)
	}

	sel := islandBox(&b.Drawables[0].Parts[0], 0)
	rep, err = sceneuvstitch.WeldBuiltUVs(b, "", 2, sel)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Selected != 4 || rep.Moved != 4 {
		t.Errorf("welding one island: %+v, want 4 selected and moved", rep)
	}
	var first *math3d.Vec2
	for v, uv := range m.UVs {
		if !sel.Has(orig[v]) {
			if uv != orig[v] {
				t.Fatalf("unselected vertex %d moved", v)
			}
			continue
		}
		if first == nil {
			first = &m.UVs[v]
		} else if uv != *first {
			t.Errorf("welded vertex %d at %v, want %v", v, uv, *first)
		}
	}

	if _, err := sceneuvstitch.WeldBuiltUVs(b, "", -1, sceneuvstitch.UVSelection{}); err == nil {
		t.Error("negative weld distance accepted")
	}
}

func TestAlignUVs(t *testing.T) {
	for _, axis := range []sceneuvstitch.UVAlignAxis{sceneuvstitch.UVAlignX, sceneuvstitch.UVAlignY, sceneuvstitch.UVAlignAuto} {
		b := smartCube(t)
		m := &b.Drawables[0].Parts[0].Mesh
		sel := islandBox(&b.Drawables[0].Parts[0], 1)
		sel.Box[3] = sel.Box[1] + (sel.Box[3]-sel.Box[1])*0.25 // a strip wider than tall: auto picks y
		orig := slices.Clone(m.UVs)
		rep, err := sceneuvstitch.AlignBuiltUVs(b, "", axis, sel)
		if err != nil {
			t.Fatal(err)
		}
		want := string(axis)
		if axis == sceneuvstitch.UVAlignAuto {
			want = "y"
		}
		if rep.Axis != want || rep.Selected == 0 {
			t.Fatalf("align %s: %+v, want axis %s", axis, rep, want)
		}
		var line *float32
		for v, uv := range orig {
			if !sel.Has(uv) {
				continue
			}
			c, keep := m.UVs[v].X, m.UVs[v].Y == uv.Y
			if want == "y" {
				c, keep = m.UVs[v].Y, m.UVs[v].X == uv.X
			}
			if !keep {
				t.Errorf("align %s moved vertex %d off its other axis", axis, v)
			}
			if line == nil {
				line = &c
			} else if c != *line {
				t.Errorf("align %s: vertex %d at %v, want %v", axis, v, c, *line)
			}
		}
	}
	if _, err := sceneuvstitch.AlignBuiltUVs(smartCube(t), "", sceneuvstitch.UVAlignX, sceneuvstitch.UVSelection{Box: [4]float64{5, 5, 6, 6}, HasBox: true}); err == nil {
		t.Error("align with nothing selected succeeded")
	}
}

func TestSnapUVsToPixels(t *testing.T) {
	for _, round := range []sceneuvstitch.UVPixelRound{sceneuvstitch.UVPixelCenter, sceneuvstitch.UVPixelCorner} {
		b := smartCube(t)
		m := &b.Drawables[0].Parts[0].Mesh
		rep, err := sceneuvstitch.SnapBuiltUVsToPixels(b, "", 32, 16, round, sceneuvstitch.UVSelection{})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Selected != len(m.UVs) || rep.Moved == 0 {
			t.Errorf("snap %s: %+v", round, rep)
		}
		off := 0.0
		if round == sceneuvstitch.UVPixelCenter {
			off = 0.5
		}
		for v, uv := range m.UVs {
			x, y := float64(uv.X)*32-off, float64(uv.Y)*16-off
			if math.Abs(x-math.Round(x)) > 1e-4 || math.Abs(y-math.Round(y)) > 1e-4 {
				t.Errorf("snap %s: vertex %d at %v is off the texel grid", round, v, uv)
			}
		}
		again := smartCube(t)
		if _, err := sceneuvstitch.SnapBuiltUVsToPixels(again, "", 32, 16, round, sceneuvstitch.UVSelection{}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(again.Drawables[0].Parts[0].Mesh.UVs, m.UVs) {
			t.Errorf("snap %s is not deterministic", round)
		}
	}
	if _, err := sceneuvstitch.SnapBuiltUVsToPixels(smartCube(t), "", 0, 16, sceneuvstitch.UVPixelCenter, sceneuvstitch.UVSelection{}); err == nil {
		t.Error("zero texture width accepted")
	}
}
