package furshell

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sphere returns NSGo Game's built-in sphere, 1 m across with UVs, as a surface.
func sphere(t *testing.T) Surface {
	t.Helper()
	m, err := scenemodel.PrimitiveMesh(sceneformat.MeshSphere)
	if err != nil {
		t.Fatal(err)
	}
	var s Surface
	for i, p := range m.Positions {
		s.Positions = append(s.Positions, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
		s.UVs = append(s.UVs, [2]float64{float64(m.UVs[i].X), float64(m.UVs[i].Y)})
	}
	s.Indices = m.Indices
	return s
}

func smallOptions() Options {
	o := DefaultOptions()
	o.Shells = 8
	o.TexSize = 64
	return o
}

func TestGroomDeterministic(t *testing.T) {
	s := sphere(t)
	o := smallOptions()
	o.Comb = [3]float64{0.5, 0, 0}
	o.Gravity = 0.3
	a, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	for li := range a.Layers {
		la, lb := a.Layers[li], b.Layers[li]
		for i := range la.Positions {
			if la.Positions[i] != lb.Positions[i] {
				t.Fatalf("layer %d vertex %d moved between runs: %v vs %v", li, i, la.Positions[i], lb.Positions[i])
			}
		}
		if la.Mask != nil && !bytes.Equal(la.Mask.Pix, lb.Mask.Pix) {
			t.Fatalf("layer %d's mask differs between runs of one seed", li)
		}
	}
	o.Seed++
	c, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(a.Layers[1].Mask.Pix, c.Layers[1].Mask.Pix) {
		t.Fatal("another seed drew the same strands")
	}
}

func TestGroomCounts(t *testing.T) {
	s := sphere(t)
	for _, n := range []int{MinShells, 16, MaxShells} {
		o := smallOptions()
		o.Shells = n
		r, err := Groom(s, o)
		if err != nil {
			t.Fatal(err)
		}
		tris := len(s.Indices) / 3
		if len(r.Layers) != n+1 || r.Stats.Shells != n || len(r.Stats.Coverage) != n {
			t.Fatalf("-shells %d: %d layers, stats %d shells, %d coverages", n, len(r.Layers), r.Stats.Shells, len(r.Stats.Coverage))
		}
		if r.Stats.Triangles != tris*(n+1) || r.Stats.Vertices != len(s.Positions)*(n+1) || r.Stats.SourceTriangles != tris {
			t.Fatalf("-shells %d: %d triangles and %d vertices, want %d and %d", n, r.Stats.Triangles, r.Stats.Vertices, tris*(n+1), len(s.Positions)*(n+1))
		}
		if r.Layers[0].Mask != nil || r.Layers[n].Height != 1 {
			t.Fatalf("-shells %d: the base has a mask or the outer shell sits at %v", n, r.Layers[n].Height)
		}
	}
	for _, n := range []int{MinShells - 1, MaxShells + 1} {
		o := smallOptions()
		o.Shells = n
		if _, err := Groom(s, o); err == nil {
			t.Errorf("-shells %d was accepted", n)
		}
	}
}

func TestShellCoverageDecreases(t *testing.T) {
	o := smallOptions()
	o.Shells = 16
	r, err := Groom(sphere(t), o)
	if err != nil {
		t.Fatal(err)
	}
	cov := r.Stats.Coverage
	for i := 1; i < len(cov); i++ {
		if cov[i] > cov[i-1] {
			t.Fatalf("shell %d covers %.4f, more than shell %d's %.4f: %v", i+1, cov[i], i, cov[i-1], cov)
		}
	}
	if cov[0] < 0.2 || cov[len(cov)-1] > cov[0]/4 {
		t.Fatalf("coverage runs from %.4f to %.4f, want the roots dense and the tips sparse: %v", cov[0], cov[len(cov)-1], cov)
	}
}

func TestMaskTiles(t *testing.T) {
	o := smallOptions()
	r, err := Groom(sphere(t), o)
	if err != nil {
		t.Fatal(err)
	}
	m := r.Layers[1].Mask
	size := m.Bounds().Dx()
	// A strand drawn across the tile's right edge continues on its left one.
	edge, across := 0, 0
	for y := range size {
		a, b := m.NRGBAAt(size-1, y).A >= 128, m.NRGBAAt(0, y).A >= 128
		if a {
			edge++
			if b {
				across++
			}
		}
	}
	if edge == 0 || across == 0 {
		t.Fatalf("no strand crosses the tile's edge (%d edge texels, %d continuing)", edge, across)
	}
}

func TestCombAndGravityBendTips(t *testing.T) {
	s := sphere(t)
	o := smallOptions()
	o.Length = 0.1
	straight, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	o.Comb = [3]float64{1, 0, 0}
	o.Gravity = 0.5
	bent, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	// The vertex facing +Z leans toward +X and down at the tip, and not at the base.
	best := 0
	for i, p := range s.Positions {
		if p[2] > s.Positions[best][2] {
			best = i
		}
	}
	tip := len(bent.Layers) - 1
	d := sub(bent.Layers[tip].Positions[best], straight.Layers[tip].Positions[best])
	if d[0] < 0.05 || d[1] > -0.03 {
		t.Fatalf("the +Z tip moved %v, want about +0.1 X and -0.05 Y", d)
	}
	if bent.Layers[0].Positions[best] != s.Positions[best] {
		t.Fatal("the base moved")
	}
}

func TestMasksScaleLengthAndRankDensity(t *testing.T) {
	s := sphere(t)
	s.Length = make([]float64, len(s.Positions))
	s.Density = make([]float64, len(s.Positions))
	for i, p := range s.Positions {
		if p[1] > 0 {
			s.Length[i], s.Density[i] = 1, 1
		}
	}
	o := smallOptions()
	r, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Cutoff != RankCutoff || r.Stats.Cutoff != RankCutoff || len(r.Alpha) != len(s.Positions) {
		t.Fatalf("a density mask gave cutoff %v and %d alphas", r.Cutoff, len(r.Alpha))
	}
	tip := r.Layers[len(r.Layers)-1]
	for i, p := range s.Positions {
		if p[1] < -0.1 && tip.Positions[i] != p {
			t.Fatalf("vertex %d under a zero length mask moved to %v", i, tip.Positions[i])
		}
	}
	// Ranked alpha spans the cutoff to opaque, so a vertex alpha below a strand's rank drops it.
	lo, hi := uint8(255), uint8(0)
	for i := 3; i < len(r.Layers[1].Mask.Pix); i += 4 {
		if a := r.Layers[1].Mask.Pix[i]; a > 0 {
			lo, hi = min(lo, a), max(hi, a)
		}
	}
	if lo < uint8(math.Ceil(RankCutoff*255)) || hi < 200 || lo > 60 {
		t.Fatalf("ranked strand alphas run %d-%d", lo, hi)
	}
}

func TestProjectedUVs(t *testing.T) {
	s := sphere(t)
	s.UVs = nil
	r, err := Groom(s, smallOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Stats.ProjectedUVs || r.Stats.UVArea <= 0 {
		t.Fatalf("no UVs gave %+v", r.Stats)
	}
}

func TestFurDocBuilds(t *testing.T) {
	s := sphere(t)
	o := smallOptions()
	o.Length = 0.08
	o.Gravity = 0.4
	r, err := Groom(s, o)
	if err != nil {
		t.Fatal(err)
	}
	fur, want := FurDoc(o, r.Stats.Area, "#3b2a1a", "#c8a070")
	if want != r.Stats.Strands || fur.Count != want || fur.Droop != 0.4 || fur.Length != 0.08 || fur.RootWidth <= 0 {
		t.Fatalf("FurDoc %+v, want %d strands", fur, want)
	}
	doc := &sceneformat.SceneDoc{Version: 4, Name: "fur", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{{ID: "ball", Mesh: sceneformat.MeshSphere, Fur: &fur}}}}}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(parsed, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Furs) != 1 || built.Furs[0].Strands.Count() != fur.Count {
		t.Fatalf("built %d furs, want one of %d strands", len(built.Furs), fur.Count)
	}

	o.Density = 1000
	fur, want = FurDoc(o, r.Stats.Area, "#3b2a1a", "#c8a070")
	if fur.Count != sceneformat.MaxFurCount || want <= sceneformat.MaxFurCount {
		t.Fatalf("a dense groom gave %d of %d strands, want the count clamped to %d", fur.Count, want, sceneformat.MaxFurCount)
	}
}
