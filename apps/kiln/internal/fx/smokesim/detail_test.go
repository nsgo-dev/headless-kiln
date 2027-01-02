package smokesim

import (
	"math"
	"slices"
	"testing"
)

// fireOptions is a small turbulent fire.
func fireOptions(detail float64) Options {
	o := tinyOptions()
	o.Flow, o.Res, o.Domain, o.Turbulence, o.Detail = FlowFire, 32, [3]float64{1, 1, 1}, 0.8, detail
	o.Emitters = []Emitter{{Shape: ShapeBox, Center: [3]float64{0, 0.12, 0}, Size: [3]float64{0.4, 0.1, 0.4}, Temperature: 1, Density: 1, FuelAmount: 1}}
	return o
}

func run(t *testing.T, o Options, frames int) *Sim {
	t.Helper()
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	for range frames {
		s.Frame(1.0/24, 0)
	}
	return s
}

// TestDetailOnlyChangesThePicture: the gas moves the same with the fine grid and without it, so that turning detail on refines a fire instead of making another.
func TestDetailOnlyChangesThePicture(t *testing.T) {
	plain, fine := run(t, fireOptions(0), 12), run(t, fireOptions(1), 12)
	if !slices.Equal(plain.D.VelY(), fine.D.VelY()) || !slices.Equal(plain.Density(), fine.Density()) || !slices.Equal(plain.Fuel, fine.Fuel) {
		t.Fatal("the detail changed the gas itself")
	}
}

// TestDetailKeepsTheSmoke: the fine grid carries about as much smoke as the gas's own, and carries it on working only where there is some.
func TestDetailKeepsTheSmoke(t *testing.T) {
	o := fireOptions(1)
	o.Flow = FlowSmoke
	s := run(t, o, 18)
	coarse, fine := sumOf(s.Density()), sumOf(s.detail.dens)/(fineRatio*fineRatio*fineRatio)
	if coarse == 0 || math.Abs(fine/coarse-1) > 0.25 {
		t.Fatalf("the fine grid holds %.1f cells of smoke against %.1f", fine, coarse)
	}
	live := 0
	for _, on := range s.detail.live {
		if on {
			live++
		}
	}
	if live == 0 || live == len(s.detail.live) {
		t.Fatalf("%d of %d blocks worked on", live, len(s.detail.live))
	}
}

// TestDetailTearsTheFlames: the fine grid's fuel has structure finer than the gas's own cells, where the gas's own, blended between its cells as the picture shows it without detail, is smooth.
func TestDetailTearsTheFlames(t *testing.T) {
	s := run(t, fireOptions(1), 14)
	d, plain := s.detail, make([]float32, len(s.detail.fuel))
	l := s.cellLattice()
	for c := range plain {
		plain[c] = float32(sample(l, s.Fuel, (float64(c%d.nx)+0.5)/fineRatio, (float64(c/d.nx%d.ny)+0.5)/fineRatio, (float64(c/d.nx/d.ny)+0.5)/fineRatio))
	}
	// torn is how far the fine cells of one of the gas's stand apart, as a share of what they hold.
	torn := func(f []float32) float64 {
		apart, sum := 0.0, 0.0
		for k := 0; k < d.nz; k += fineRatio {
			for j := 0; j < d.ny; j += fineRatio {
				for i := 0; i < d.nx; i += fineRatio {
					var part [fineRatio * fineRatio * fineRatio]float64
					mean := 0.0
					for n := range part {
						part[n] = float64(f[i+n%2+d.nx*(j+n/2%2+d.ny*(k+n/4))])
						mean += part[n] / float64(len(part))
					}
					for _, v := range part {
						apart += math.Abs(v - mean)
						sum += v
					}
				}
			}
		}
		return apart / sum
	}
	if fine, smooth := torn(d.fuel), torn(plain); fine < 1.5*smooth {
		t.Fatalf("the fine cells differ by %.3f with detail and %.3f without", fine, smooth)
	}
}

// TestFlamesNarrowUpwards: over a few moments a fire is wider low down than high up, where it ends in tongues, instead of swelling like a cloud.
func TestFlamesNarrowUpwards(t *testing.T) {
	o := fireOptions(1)
	o.Res, o.Domain = 40, [3]float64{1, 2, 1}
	s := run(t, o, 14)
	d := s.detail
	low, high := 0.0, 0.0
	for range 6 {
		s.Frame(1.0/12, 0)
		// How many columns show a flame at each height.
		wide, top := make([]int, d.ny), 0
		for j := range d.ny {
			for i := range d.nx {
				for k := range d.nz {
					if d.flame[i+d.nx*(j+d.ny*k)] > 0.3 {
						wide[j]++
						top = j
						break
					}
				}
			}
		}
		foot := slices.IndexFunc(wide, func(n int) bool { return n > 0 })
		if foot < 0 {
			t.Fatal("the fire went out")
		}
		low, high = low+float64(wide[foot+(top-foot)/4]), high+float64(wide[foot+(top-foot)*3/4])
	}
	if high > 0.8*low {
		t.Fatalf("the flames are %.1f cells wide at a quarter of their height and %.1f at three quarters", low/6, high/6)
	}
}

// TestLicksAreFinerThanTheGrid: a flame's brightness varies within one of the fine grid's cells, more across than along the licks, and nowhere without turbulence.
func TestLicksAreFinerThanTheGrid(t *testing.T) {
	s := run(t, fireOptions(1), 6)
	licks := s.licks()
	across, along := 0.0, 0.0
	for i := range 200 {
		x, y, z := 8+float64(i%10), 3+float64(i/10%5), 12+float64(i/50)
		v := licks(x, y, z)
		across += math.Abs(licks(x+0.25, y, z) - v)
		along += math.Abs(licks(x, y+0.25, z) - v)
	}
	if across < 200*0.05 || along > 0.7*across {
		t.Fatalf("a quarter of a cell across the licks changes the flame by %.3f, along them by %.3f", across/200, along/200)
	}
	o := fireOptions(1)
	o.Turbulence = 0
	if run(t, o, 1).licks() != nil {
		t.Fatal("a fire without turbulence has licks")
	}
}

// TestEddiesSwirl: the eddies neither gather nor thin the gas, average to nothing and repeat.
func TestEddiesSwirl(t *testing.T) {
	tile := eddyTile()
	const h = 1.0 / tileFine
	div, size := 0.0, 0.0
	var mean [3]float64
	for i := range 500 {
		x, y, z := float64(i%8)*1.9+0.1, float64(i/8%8)*1.7+0.2, float64(i/64)*1.3+0.3
		var g [3]float64
		for a := range 3 {
			hi, lo := [3]float64{x, y, z}, [3]float64{x, y, z}
			hi[a] += h
			lo[a] -= h
			hx, hy, hz := eddy(tile, hi[0], hi[1], hi[2])
			lx, ly, lz := eddy(tile, lo[0], lo[1], lo[2])
			d := [3]float32{hx - lx, hy - ly, hz - lz}
			g[a] = float64(d[a])
			size += g[a] * g[a]
		}
		div += (g[0] + g[1] + g[2]) * (g[0] + g[1] + g[2])
		vx, vy, vz := eddy(tile, x, y, z)
		mean[0], mean[1], mean[2] = mean[0]+float64(vx)/500, mean[1]+float64(vy)/500, mean[2]+float64(vz)/500
		if wx, _, _ := eddy(tile, x+tilePeriod, y-tilePeriod, z); math.Abs(float64(wx-vx)) > 1e-4 {
			t.Fatalf("the tile does not repeat at %v %v %v: %v and %v", x, y, z, vx, wx)
		}
	}
	if div > 0.02*size {
		t.Errorf("the eddies gather gas: %.4f of %.4f", div, size)
	}
	for _, m := range mean {
		if math.Abs(m) > 0.25 {
			t.Errorf("the eddies push one way: %v", mean)
		}
	}
}

// TestStirringHasNoSway: the turbulence pushes parts of a jet apart rather than swinging all of it to one side.
func TestStirringHasNoSway(t *testing.T) {
	s := run(t, fireOptions(0), 12)
	var mean, square, n float64
	for _, p := range s.push[0] {
		if p != 0 {
			mean += float64(p)
			square += float64(p) * float64(p)
			n++
		}
	}
	if n == 0 || math.Abs(mean/n) > 0.35*math.Sqrt(square/n) {
		t.Fatalf("the push averages %.4f against %.4f in size over %v cells", mean/n, math.Sqrt(square/n), n)
	}
}

// TestFuelThinsTowardsTheRim: over time a bed gives off more in its middle than at its rim, and never the same everywhere.
func TestFuelThinsTowardsTheRim(t *testing.T) {
	s := run(t, fireOptions(0), 0)
	e := &s.o.Emitters[0]
	middle, rim, least, most := 0.0, 0.0, 1.0, 0.0
	for i := range 60 {
		s.Time = float64(i) / 12
		a, b := s.bed(e, 0, 0.12, 0, s.DX), s.bed(e, 0.19, 0.12, 0, s.DX)
		middle, rim, least, most = middle+a, rim+b, min(least, a), max(most, a)
	}
	if rim > 0.5*middle || most-least < 0.2 {
		t.Fatalf("the middle gives %.1f, from %.2f to %.2f, and the rim %.1f", middle, least, most, rim)
	}
}

// TestLoopBurnsOut: where a loop's end gives way to its start the flames draw back to their hottest gas and stay bright there. Blended as pictures they left a grey veil, and dimmed as a whole a dark red ghost.
func TestLoopBurnsOut(t *testing.T) {
	s, r := run(t, fireOptions(1), 14), testRender()
	r.Width, r.Height = 64, 64
	full, err := s.Render(r)
	if err != nil {
		t.Fatal(err)
	}
	r.share = 0.25
	part, err := s.Render(r)
	if err != nil {
		t.Fatal(err)
	}
	// flames is how many pixels glow and the green of the brightest.
	flames := func(f Frame) (area int, green uint8) {
		for p := 0; p < len(f.Color.Pix); p += 4 {
			if f.Color.Pix[p] > 24 {
				area++
			}
			green = max(green, f.Color.Pix[p+1])
		}
		return area, green
	}
	a, bright := flames(full)
	b, heart := flames(part)
	t.Logf("glowing pixels %d -> %d, brightest green %d -> %d", a, b, bright, heart)
	if b == 0 || b > a*4/5 || int(heart) < int(bright)*3/5 {
		t.Fatalf("a quarter of the gas glows in %d pixels of %d, with a green of %d against %d", b, a, heart, bright)
	}
	pix := []uint8{100, 0, 255, 51}
	join(pix, []uint8{0, 100, 90, 51}, func(int) bool { return true })
	if pix[0] != 100 || pix[1] != 100 || pix[2] != 255 || pix[3] != 92 {
		t.Fatalf("joined to %v", pix)
	}
}
