package smokesim

import (
	"math"
	"runtime"
	"slices"
	"testing"
)

func sum32(v []float32) float64 {
	var s float64
	for _, x := range v {
		s += float64(x)
	}
	return s
}

func TestBakeVolumesMatchTheSimulation(t *testing.T) {
	o := tinyOptions()
	o.Flow = FlowBoth
	native := GridDims(o)
	half, err := VolumeDims(o, 7)
	if err != nil {
		t.Fatal(err)
	}
	if half == native {
		t.Fatalf("VolumeDims(7) kept the simulation's %v", native)
	}
	bake := func(dims [3]int) *BakeResult {
		r, err := Bake(BakeOptions{Sim: o, Render: testRender(), Frames: 5, Substeps: 1, FPS: 24, Volume: &VolumeOptions{Every: 2, Dims: dims, Velocity: true}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	full, coarse := bake([3]int{}), bake(half)
	if len(full.Volumes) != 3 || len(coarse.Volumes) != 3 {
		t.Fatalf("got %d and %d volumes for 5 frames every 2, want 3", len(full.Volumes), len(coarse.Volumes))
	}
	ratio := float64(native[0]*native[1]*native[2]) / float64(half[0]*half[1]*half[2])
	s := newSim(t, o)
	for i := range 5 {
		s.Step()
		if i%2 != 0 {
			continue
		}
		want := sum32(s.Density())
		v, c := full.Volumes[i/2], coarse.Volumes[i/2]
		if v.Frame != i || v.Dims != native || c.Dims != half || v.Flame == nil || len(v.Velocity) != len(v.Density) {
			t.Fatalf("volume %d: frame %d, dims %v and %v, flame %v, %d velocities", i/2, v.Frame, v.Dims, c.Dims, v.Flame != nil, len(v.Velocity))
		}
		if got := sum32(v.Density); got != want {
			t.Fatalf("frame %d: volume density sums to %v, the simulation to %v", i, got, want)
		}
		if got := sum32(c.Density) * ratio; math.Abs(got-want) > 1e-5*max(want, 1) {
			t.Fatalf("frame %d: downsampled density sums to %v x %v = %v, the simulation to %v", i, sum32(c.Density), ratio, got, want)
		}
	}
}

func TestBoxTapsCoverEveryInputOnce(t *testing.T) {
	for _, tc := range [][2]int{{16, 16}, {16, 8}, {16, 7}, {13, 5}, {5, 1}} {
		in, out := tc[0], tc[1]
		cover := make([]float64, in)
		for _, taps := range boxTaps(in, out) {
			var w float64
			for _, tp := range taps {
				w += tp.w
				cover[tp.at] += tp.w * float64(in) / float64(out)
			}
			if math.Abs(w-1) > 1e-12 {
				t.Fatalf("%d->%d: weights sum to %v", in, out, w)
			}
		}
		for c, x := range cover {
			if math.Abs(x-1) > 1e-12 {
				t.Fatalf("%d->%d: input %d covered %v times", in, out, c, x)
			}
		}
	}
}

func TestBakeVolumesDeterministicAndLooped(t *testing.T) {
	o := tinyOptions()
	o.Flow = FlowBoth
	opts := BakeOptions{Sim: o, Render: testRender(), Frames: 4, Substeps: 1, FPS: 24, Loop: true, LoopFrames: 2, Volume: &VolumeOptions{Every: 1, Velocity: true}}
	a, err := Bake(opts)
	if err != nil {
		t.Fatal(err)
	}
	prev := runtime.GOMAXPROCS(1)
	b, err := Bake(opts)
	runtime.GOMAXPROCS(prev)
	if err != nil {
		t.Fatal(err)
	}
	opts.Loop, opts.LoopFrames = false, 0
	plain, err := Bake(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Volumes) != 4 {
		t.Fatalf("got %d volumes, want 4", len(a.Volumes))
	}
	for i := range a.Volumes {
		va, vb := a.Volumes[i], b.Volumes[i]
		if !slices.Equal(va.Density, vb.Density) || !slices.Equal(va.Temperature, vb.Temperature) || !slices.Equal(va.Flame, vb.Flame) || !slices.Equal(va.Velocity, vb.Velocity) {
			t.Fatalf("volume %d differs between runs", i)
		}
		// The loop crossfades the first two frames only, as it does the images.
		if same := slices.Equal(va.Density, plain.Volumes[i].Density); same != (i >= 2) {
			t.Fatalf("volume %d: equal to the unlooped bake = %v", i, same)
		}
	}
}

func TestBakeRejectsVolumeFinerThanTheGrid(t *testing.T) {
	o := tinyOptions()
	if _, err := Bake(BakeOptions{Sim: o, Render: testRender(), Frames: 1, Substeps: 1, FPS: 24, Volume: &VolumeOptions{Every: 1, Dims: [3]int{32, 16, 16}}}); err == nil {
		t.Fatal("a volume finer than the simulation was accepted")
	}
	if _, err := VolumeDims(o, 17); err == nil {
		t.Fatal("VolumeDims accepted more cells than the simulation has")
	}
}
