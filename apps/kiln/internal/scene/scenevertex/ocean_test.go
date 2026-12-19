package scenevertex

import (
	"math"
	"math/cmplx"
	"slices"
	"testing"
)

func TestOceanFFTRoundTrip(t *testing.T) {
	const n = 16
	f, err := newOceanFFT(n)
	if err != nil {
		t.Fatal(err)
	}
	orig := make([]complex128, n*n)
	for i := range orig {
		orig[i] = complex(math.Sin(float64(i)*0.37), math.Cos(float64(i*i)*0.11))
	}
	a := slices.Clone(orig)
	f.transform2D(a, false)
	f.transform2D(a, true)
	for i := range a {
		if d := cmplx.Abs(a[i]/complex(n*n, 0) - orig[i]); d > 1e-12 {
			t.Fatalf("round trip index %d off by %g", i, d)
		}
	}

	// A single forward bin must match the direct DFT.
	b := slices.Clone(orig[:n])
	f.transform(b, false)
	for k := range n {
		var want complex128
		for j := range n {
			want += orig[j] * cmplx.Exp(complex(0, -2*math.Pi*float64(j*k)/n))
		}
		if d := cmplx.Abs(b[k] - want); d > 1e-9 {
			t.Fatalf("bin %d = %v, want %v", k, b[k], want)
		}
	}
	if _, err := newOceanFFT(12); err == nil {
		t.Fatal("expected an error for a non power of two size")
	}
}

func testOceanOptions() OceanOptions {
	o := DefaultOceanOptions()
	o.Resolution = 32
	o.WaveAlignment = 2
	o.Seed = 7
	return o
}

func TestOceanZeroWindIsFlat(t *testing.T) {
	for _, spec := range OceanSpectra() {
		o := testOceanOptions()
		o.WindVelocity = 0
		o.Spectrum = OceanSpectrum(spec)
		oc, err := NewOcean(o)
		if err != nil {
			t.Fatal(err)
		}
		f := oc.Evaluate(1.5)
		for i := range f.Height {
			if f.Height[i] != 0 || f.DispX[i] != 0 || f.DispZ[i] != 0 || f.JacobianMinus[i] != 1 {
				t.Fatalf("%s: zero wind sample %d not flat: h=%g dx=%g dz=%g j=%g", spec, i, f.Height[i], f.DispX[i], f.DispZ[i], f.JacobianMinus[i])
			}
		}
	}
}

func TestOceanSpectraProduceWaves(t *testing.T) {
	for _, spec := range OceanSpectra() {
		o := testOceanOptions()
		o.Spectrum = OceanSpectrum(spec)
		oc, err := NewOcean(o)
		if err != nil {
			t.Fatal(err)
		}
		f := oc.Evaluate(0)
		m := f.MaxDisplacement(false)
		if m < 0.01 || m > 20 || math.IsNaN(m) {
			t.Fatalf("%s: max height %g out of plausible range", spec, m)
		}
		mean := 0.0
		for _, h := range f.Height {
			mean += h
		}
		if math.Abs(mean/float64(len(f.Height))) > 1e-9 {
			t.Fatalf("%s: mean height %g, want 0", spec, mean)
		}
	}
}

func TestOceanDeterministicAndSeeded(t *testing.T) {
	a, _ := NewOcean(testOceanOptions())
	b, _ := NewOcean(testOceanOptions())
	fa, fb := a.Evaluate(2.25), b.Evaluate(2.25)
	if !slices.Equal(fa.Height, fb.Height) || !slices.Equal(fa.DispX, fb.DispX) || !slices.Equal(fa.JacobianMinus, fb.JacobianMinus) {
		t.Fatal("same seed produced different fields")
	}
	o := testOceanOptions()
	o.Seed = 8
	c, _ := NewOcean(o)
	if slices.Equal(fa.Height, c.Evaluate(2.25).Height) {
		t.Fatal("different seeds produced identical heights")
	}
}

func TestOceanLoopPeriod(t *testing.T) {
	o := testOceanOptions()
	o.LoopPeriod = 3
	oc, _ := NewOcean(o)
	f0 := slices.Clone(oc.Evaluate(0.5).Height)
	f1 := oc.Evaluate(3.5).Height
	moved := oc.Evaluate(1.7).Height
	for i := range f0 {
		if math.Abs(f0[i]-f1[i]) > 1e-9 {
			t.Fatalf("sample %d: %g at t and %g one period later", i, f0[i], f1[i])
		}
	}
	if slices.Equal(f0, moved) {
		t.Fatal("looping ocean did not move within its period")
	}
}

func TestOceanMeshWelds(t *testing.T) {
	oc, _ := NewOcean(testOceanOptions())
	f := oc.Evaluate(1)
	sc, stats, err := BuildOceanMesh("sea", f, DefaultOceanFoamCoverage)
	if err != nil {
		t.Fatal(err)
	}
	n := f.N
	side := n + 1
	if stats.Vertices != side*side || stats.Triangles != 2*n*n {
		t.Fatalf("unexpected stats %+v", stats)
	}
	pos := sc.Built.Drawables[0].Parts[0].Mesh.Positions
	for j := range side {
		l, r := pos[j*side], pos[j*side+n]
		if math.Abs(float64(r.X-l.X)-f.Length) > 1e-3 || r.Y != l.Y || math.Abs(float64(r.Z-l.Z)) > 1e-4 {
			t.Fatalf("row %d: left %v and right %v do not weld one tile apart", j, l, r)
		}
	}
}
