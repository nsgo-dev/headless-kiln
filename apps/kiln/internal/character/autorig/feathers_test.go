package autorig

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// TestBirdQuills gives each flight feather of a spread wing a bone of its own, on the arm bone it grows from and numbered from the tip in, with the coverts over its root on the same bone and the small ones along the front of the wing on a few between them. A bird whose wings are one surface keeps the bones of the template.
func TestBirdQuills(t *testing.T) {
	c := &creature{}
	trunk := [][3]float64{{0, 0.1, -0.085}, {0, 0.14, -0.02}, {0, 0.175, 0.014}, {0, 0.215, 0.034}, {0, 0.244, 0.05}, {0, 0.262, 0.092}}
	c.add(sweep(trunk, func(t float64) float64 { return 0.012 + 0.03*math.Sin(math.Pi*math.Min(1.1*t, 0.9)) }))
	c.tube("", 0.005, [3]float64{0, 0.262, 0.085}, [3]float64{0, 0.255, 0.135})
	c.tube("", 0.012, [3]float64{0, 0.1, -0.08}, [3]float64{0, 0.06, -0.24})
	for s := range 2 {
		x := sign(s)
		c.tube("", 0.007, [3]float64{x * 0.022, 0.13, 0}, [3]float64{x * 0.025, 0.06, 0}, [3]float64{x * 0.025, 0.03, 0.006}, [3]float64{x * 0.025, 0.027, 0.03})
		c.tube("", 0.008, [3]float64{x * 0.02, 0.21, 0.03}, [3]float64{x * 0.28, 0.22, 0.03})
	}
	plain, err := Fit(TemplateBird, c.m, Options{Resolution: 128})
	if err != nil {
		t.Fatal(err)
	}
	if len(plain.Bones) != len(BirdBones) {
		t.Errorf("a bird without feathers has %d bones, want %d", len(plain.Bones), len(BirdBones))
	}

	const flights = 20
	// feather is a strip from its root at x and z to the rear, leading out to the side, up over the wing, narrow at both ends.
	feather := func(x, out, z, long, wide, up float64) [2]int {
		var m Mesh
		for j := range 5 {
			u, half := float64(j)/4, wide*[]float64{0.1, 0.45, 0.5, 0.45, 0.1}[j]
			m.Positions = append(m.Positions, [3]float64{x + out*u - half, 0.222 + up, z - long*u}, [3]float64{x + out*u + half, 0.2225 + up, z - long*u})
		}
		for j := range int32(4) {
			m.Triangles = append(m.Triangles, [3]int32{2 * j, 2*j + 1, 2*j + 3}, [3]int32{2 * j, 2*j + 3, 2*j + 2})
		}
		from, to := c.add(m)
		return [2]int{from, to}
	}
	var flight, covert, small [2][][2]int
	for s := range 2 {
		x := sign(s)
		for i := range flights {
			at, out := x*(0.275-0.011*float64(i)), 0.0
			if i < 6 {
				out = x * 0.07
			}
			flight[s] = append(flight[s], feather(at, out, 0.025, 0.07, 0.013, 0))
			covert[s] = append(covert[s], feather(at, 0.3*out, 0.027, 0.025, 0.013, 0.003))
			small[s] = append(small[s], feather(at, 0, 0.035, 0.009, 0.012, 0.006))
		}
	}
	r, err := Fit(TemplateBird, c.m, Options{Resolution: 128})
	if err != nil {
		t.Fatal(err)
	}
	on := func(f [2]int) string {
		j := r.Influences[f[0]].Joints[0]
		for v := f[0]; v < f[1]; v++ {
			if in := r.Influences[v]; in.Joints[0] != j || in.Weights[0] != 1 {
				t.Errorf("the feather at %.3f bends", c.m.Positions[f[0]])
				break
			}
		}
		return r.Bones[j].Name
	}
	for s, side := range []string{"Left", "Right"} {
		arms := map[string]bool{}
		for i, f := range flight[s] {
			want := fmt.Sprintf("%sQuill%02d", side, i+1)
			if got := on(f); got != want {
				t.Errorf("flight feather %d of the %s wing is on %s, want %s", i+1, side, got, want)
				continue
			}
			b := r.Bones[r.Influences[f[0]].Joints[0]]
			arms[r.Bones[b.Parent].Name] = true
			if length(sub(b.Head, c.m.Positions[f[0]])) > 0.014 || length(sub(b.Tail, c.m.Positions[f[1]-1])) > 0.014 {
				t.Errorf("%s runs from %.3f to %.3f, not along its feather", want, b.Head, b.Tail)
			}
			if got := on(covert[s][i]); got != side+"WingHand" && (i < 6 || !strings.HasPrefix(got, side+"Covert")) {
				t.Errorf("the covert over %s is on %s", want, got)
			}
		}
		if len(arms) != 3 || !arms[side+"WingUpper"] || !arms[side+"WingLower"] || !arms[side+"WingHand"] {
			t.Errorf("the flight feathers of the %s wing hang on %v, want on the three bones of the arm", side, arms)
		}
		patches := map[string]bool{}
		for _, f := range small[s] {
			if n := on(f); strings.HasPrefix(n, side+"Covert") {
				patches[n] = true
			} else if !strings.HasPrefix(n, side+"Wing") {
				t.Errorf("a small covert of the %s wing is on %s", side, n)
			}
		}
		if len(patches) < 4 || len(patches) > wingPatches {
			t.Errorf("the small coverts of the %s wing have %d joints between them", side, len(patches))
		}
	}
}
