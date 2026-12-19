package authorseamrepair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// bumpyGrid is an open height field with one smooth bump, so its curvature is concentrated where sharpening should exaggerate it.
func bumpyGrid(n int) render3d.Mesh {
	var m render3d.Mesh
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			x := float64(i)/float64(n)*2 - 1
			z := float64(j)/float64(n)*2 - 1
			y := 0.2*math.Exp(-(x*x+z*z)/0.08) + 0.01*math.Sin(9*x)*math.Cos(7*z)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
		}
	}
	row := uint32(n + 1)
	for j := uint32(0); j < uint32(n); j++ {
		for i := uint32(0); i < uint32(n); i++ {
			a := j*row + i
			m.Indices = append(m.Indices, a, a+row, a+1, a+1, a+row, a+row+1)
		}
	}
	return m
}

// meanUmbrella is the mean height of each interior vertex above or below its neighbours' average, a discrete mean-curvature measure of the height field; border vertices are skipped because their one-sided neighbourhoods offset them sideways.
func meanUmbrella(m render3d.Mesh) float64 {
	nbs := make([]map[uint32]bool, len(m.Positions))
	for t := 0; t+2 < len(m.Indices); t += 3 {
		for k := range 3 {
			a, b := m.Indices[t+k], m.Indices[t+(k+1)%3]
			if nbs[a] == nil {
				nbs[a] = map[uint32]bool{}
			}
			if nbs[b] == nil {
				nbs[b] = map[uint32]bool{}
			}
			nbs[a][b], nbs[b][a] = true, true
		}
	}
	sum, count := 0.0, 0
	for i, set := range nbs {
		if len(set) < 6 {
			continue
		}
		avg := 0.0
		for j := range set {
			avg += float64(m.Positions[j].Y)
		}
		sum += math.Abs(float64(m.Positions[i].Y) - avg/float64(len(set)))
		count++
	}
	return sum / float64(count)
}

func TestSmoothSharpenExaggeratesCurvature(t *testing.T) {
	in := bumpyGrid(24)
	before := meanUmbrella(in)

	run := func(mode SmoothMode, factor float64) (render3d.Mesh, SmoothReport) {
		opts := DefaultSmoothOptions()
		opts.Mode = mode
		opts.Factor = factor
		opts.RecalcNormals = false
		out, rep, err := SmoothMesh(in, opts)
		if err != nil {
			t.Fatal(err)
		}
		return out, rep
	}

	sharp, rep := run(SmoothSharpen, 0.5)
	if rep.Mode != SmoothSharpen || rep.VerticesMoved == 0 {
		t.Fatalf("report %+v", rep)
	}
	sharper, _ := run(SmoothSharpen, 1)
	smoothed, _ := run(SmoothTaubin, 0.5)
	s, s2, sm := meanUmbrella(sharp), meanUmbrella(sharper), meanUmbrella(smoothed)
	if !(s > before*1.03 && s2 > s*1.03 && sm < before*0.97) {
		t.Fatalf("mean curvature before %.6g, sharpen 0.5 %.6g, sharpen 1 %.6g, taubin %.6g", before, s, s2, sm)
	}

	// The open border is pinned, so the grid keeps its footprint.
	if rep.BoundaryVerticesPinned != 4*24 {
		t.Fatalf("pinned %d boundary vertices, want %d", rep.BoundaryVerticesPinned, 4*24)
	}
	for i, p := range sharp.Positions {
		q := in.Positions[i]
		if math.Abs(float64(p.X-q.X)) > 0.05 || math.Abs(float64(p.Z-q.Z)) > 0.05 {
			t.Fatalf("vertex %d drifted from %v to %v", i, q, p)
		}
	}

	again, _ := run(SmoothSharpen, 0.5)
	for i := range sharp.Positions {
		if sharp.Positions[i] != again.Positions[i] {
			t.Fatalf("vertex %d differs between identical runs", i)
		}
	}

	if _, err := ParseSmoothMode("sharpen"); err != nil {
		t.Fatal(err)
	}
	none, _ := run(SmoothSharpen, 0)
	for i := range none.Positions {
		if none.Positions[i] != in.Positions[i] {
			t.Fatalf("factor 0 moved vertex %d", i)
		}
	}
}
