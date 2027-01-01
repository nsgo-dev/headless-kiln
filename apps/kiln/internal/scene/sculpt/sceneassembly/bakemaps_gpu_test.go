package sceneassembly

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

// TestBakeGPUShaderCompiles holds the traversal shaders to WGSL NSGo compiles, also on machines without a GPU.
func TestBakeGPUShaderCompiles(t *testing.T) {
	for _, src := range []string{bakeGPUWGSL, bakeRQWGSL, bakeGatherWGSL} {
		if _, err := gpu.CompileWGSL(src); err != nil {
			t.Fatal(err)
		}
	}
}

// bakeTraversals are the GPU traversals a bake runs: the fragment shader, and ray queries where the GPU has them.
var bakeTraversals = []struct {
	name     string
	rayQuery bool
}{{"fragment", false}, {"rayquery", true}}

// openTestBakeGPU uploads bvhs to the hardware GPU for the traversal rayQuery picks, holding later bakes of the test to it, and skips the test on machines without a GPU that runs it.
func openTestBakeGPU(t *testing.T, rayQuery bool, bvhs ...*BakeBVH) *bakeGPU {
	t.Helper()
	old := bakeRayQuery
	bakeRayQuery = rayQuery
	t.Cleanup(func() { bakeRayQuery = old })
	g, info, err := openBakeGPU(rendercore.DeviceAuto, bvhs)
	if err != nil {
		t.Fatal(err)
	}
	if g == nil {
		t.Skipf("no hardware GPU runs the bake traversal: %s", info.Fallback)
	}
	t.Cleanup(g.close)
	if rayQuery && g.rq == nil {
		t.Skipf("the %s GPU %q traces no ray queries", info.Backend, info.Adapter)
	}
	return g
}

// TestBakeGPURaysMatchCPU traces random rays of every kind the bake casts on the GPU, with each traversal, and the CPU, against the test scene plus a duplicate of its pillar and a copy offset by about two float32 steps, as kitbashed meshes have, at the origin and tens of kilometres from it, where float32 positions are coarse: every hit the GPU reports must be the CPU's, triangle and all, and it may miss only a few grazing ones.
func TestBakeGPURaysMatchCPU(t *testing.T) {
	for _, tr := range bakeTraversals {
		for _, at := range []float32{0, 1e4, 1e5} {
			t.Run(tr.name+"/"+strconv.FormatFloat(float64(at), 'g', -1, 32), func(t *testing.T) {
				testBakeGPURaysMatchCPU(t, tr.rayQuery, math3d.Vec3{X: at, Y: at, Z: at})
			})
		}
	}
}

// testBakeGPURaysMatchCPU runs TestBakeGPURaysMatchCPU with the scene and the rays moved by at.
func testBakeGPURaysMatchCPU(t *testing.T, rayQuery bool, at math3d.Vec3) {
	lo, hi := math3d.Vec3{X: 1.15, Y: -1, Z: -0.4}.Add(at), math3d.Vec3{X: 1.6, Y: 1, Z: 0.4}.Add(at)
	shift := math3d.Vec3{X: 2.5e-7, Y: 2.5e-7, Z: 2.5e-7}
	high := bakeTestBuilt([]string{"ball_high", "pillar_high", "pillar_dup", "pillar_near"},
		bakeTestSphere(at, 1, 0.04, 9, 96, 48),
		bakeTestBox(lo, hi), bakeTestBox(lo, hi), bakeTestBox(lo.Add(shift), hi.Add(shift)))
	bvh := buildHighPolyBVH(high, BakeIDMaterial, AllBakeMaps)
	g := openTestBakeGPU(t, rayQuery, bvh)

	rng := rand.New(rand.NewPCG(1, 2))
	unit := func() [3]float64 {
		for {
			v := [3]float64{2*rng.Float64() - 1, 2*rng.Float64() - 1, 2*rng.Float64() - 1}
			if l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]); l > 0.1 && l <= 1 {
				return [3]float64{v[0] / l, v[1] / l, v[2] / l}
			}
		}
	}
	const n = 20000
	want := make([]bakeRay, n)
	for i := range want {
		r := &want[i]
		d := unit()
		switch i % 5 {
		case 0: // a cage ray shot inward from outside the surface
			r.orig = [3]float64{1.3 * d[0], 1.3 * d[1], 1.3 * d[2]}
			r.dir = [3]float64{-d[0], -d[1], -d[2]}
			r.tMax, r.front, r.ref = 0.6, true, d
		case 1: // the same without the facing test
			r.orig = [3]float64{1.3 * d[0], 1.3 * d[1], 1.3 * d[2]}
			r.dir = [3]float64{-d[0], -d[1], -d[2]}
			r.tMax = 0.6
		case 2: // an occlusion ray leaving the surface
			r.orig = [3]float64{1.04 * d[0], 1.04 * d[1], 1.04 * d[2]}
			r.dir, r.tMin, r.tMax, r.any = unit(), 1e-4, 1.5, true
		case 3: // a thickness ray through the inside
			r.orig = [3]float64{0.95 * d[0], 0.95 * d[1], 0.95 * d[2]}
			r.dir, r.tMin, r.tMax = unit(), 1e-4, 3
		default: // a ray shot at the stacked pillar faces from outside
			p := [3]float64{1.15 + 0.45*rng.Float64(), 2*rng.Float64() - 1, 0.8*rng.Float64() - 0.4}
			r.orig = [3]float64{p[0] + 2*d[0], p[1] + 2*d[1], p[2] + 2*d[2]}
			r.dir, r.tMax = [3]float64{-d[0], -d[1], -d[2]}, 3
		}
	}
	for i := range want {
		o := &want[i].orig
		o[0], o[1], o[2] = o[0]+float64(at.X), o[1]+float64(at.Y), o[2]+float64(at.Z)
	}
	got := slices.Clone(want)
	for i := range want {
		traceBakeRayCPU(bvh, &want[i])
	}
	for start := 0; start < n; start += bakeGPUCap {
		batch := got[start:min(n, start+bakeGPUCap)]
		var input []byte
		for i := range batch {
			input = g.roots[bvh].pack(input, &batch[i])
		}
		d := &bakeDispatch{input: padBakeDispatch(input)}
		if err := g.dispatch(d); err != nil {
			t.Fatal(err)
		}
		for j := range batch {
			id, tied := bakeGPUPick(d.out, j)
			resolveBakeRay(bvh, &batch[j], id, tied)
		}
	}
	hits, missed := 0, 0
	for i := range want {
		w, h := want[i], got[i]
		if w.ok {
			hits++
		}
		switch {
		case h.ok && !w.ok:
			t.Fatalf("ray %d: GPU hit where the CPU misses: %+v", i, h.hit)
		case w.ok && !h.ok:
			missed++
		case h.ok && !w.any && h.hit != w.hit:
			t.Fatalf("ray %d: GPU hit %+v, CPU hit %+v", i, h.hit, w.hit)
		}
	}
	t.Logf("%d of %d rays hit on the CPU; the GPU missed %d of them", hits, n, missed)
	if hits < n/4 {
		t.Fatalf("only %d of %d rays hit, too few to test the traversal", hits, n)
	}
	if missed > hits/1000 {
		t.Fatalf("GPU missed %d of the %d hits the CPU finds", missed, hits)
	}
}

// bakeGPUMaxDiffering is the share of covered texels a GPU map may differ from the CPU one in, the tolerance the bakemaps documentation gives.
const bakeGPUMaxDiffering = 0.001

// bakeMapDiffering counts the texels, stride bytes each, two baked images differ in.
func bakeMapDiffering(a, b []uint8, stride int) int {
	differ := 0
	for i := 0; i < len(a); i += stride {
		if !slices.Equal(a[i:i+stride], b[i:i+stride]) {
			differ++
		}
	}
	return differ
}

// TestBakeMapsGPUMatchesCPU bakes on the GPU, with each traversal, and the CPU, with every kind of ray the bake casts, part matching, a bevel that traces on the CPU between GPU batches, and 16-bit maps, and holds every GPU map to bakeGPUMaxDiffering.
func TestBakeMapsGPUMatchesCPU(t *testing.T) {
	for _, tr := range bakeTraversals {
		t.Run(tr.name, func(t *testing.T) {
			testBakeMapsGPUMatchesCPU(t, tr.rayQuery)
		})
	}
}

// testBakeMapsGPUMatchesCPU runs TestBakeMapsGPUMatchesCPU with the traversal rayQuery picks.
func testBakeMapsGPUMatchesCPU(t *testing.T, rayQuery bool) {
	probe, _ := bakeTestScenes()
	openTestBakeGPU(t, rayQuery, buildHighPolyBVH(probe, BakeIDMaterial, AllBakeMaps))
	maps := func(spec string) BakeMapSet {
		m, err := ParseBakeMaps(spec)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	cases := []struct {
		name  string
		opts  BakeMapsOptions
		self  bool
		light bool
	}{
		{"maps", BakeMapsOptions{Size: 128, Maps: maps("normal,ao,curvature,thickness,position,bent-normal,cavity,height,basecolor,orm,shadow,combined"), AA: 2, AOSamples: 16}, false, true},
		{"match-by-name", BakeMapsOptions{Size: 64, Maps: maps("normal,ao,thickness"), MatchByName: true, AOSamples: 8}, false, false},
		{"bevel", BakeMapsOptions{Size: 64, Maps: maps("normal,ao"), BevelRadius: 0.05, BevelSamples: 16, AOSamples: 8}, true, false},
		{"16-bit", BakeMapsOptions{Size: 64, Maps: maps("normal,ao,position"), BitDepth: 16, AA: 4, AOSamples: 8}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bake := func(device string) BakeMapsResult {
				high, low := bakeTestScenes()
				if c.self {
					high = low
				}
				if c.light {
					addBakeTestLight(high)
				}
				opts := c.opts
				opts.Device = device
				res, err := BakeMaps(high, low, opts)
				if err != nil {
					t.Fatalf("%s bake: %v", device, err)
				}
				return res
			}
			cpu, onGPU := bake(rendercore.DeviceCPU), bake(rendercore.DeviceGPU)
			if onGPU.Device.Device != rendercore.DeviceGPU || cpu.Device.Device != rendercore.DeviceCPU {
				t.Fatalf("devices %+v and %+v, want gpu and cpu", onGPU.Device, cpu.Device)
			}
			limit := bakeGPUMaxDiffering * float64(cpu.Covered)
			if d := math.Abs(float64(onGPU.Misses - cpu.Misses)); d > limit {
				t.Errorf("GPU missed %d texels, CPU %d", onGPU.Misses, cpu.Misses)
			}
			for _, name := range cpu.Maps {
				differ := bakeMapDiffering(cpu.Images[name].Pix, onGPU.Images[name].Pix, 4)
				if a, b := cpu.Images16[name], onGPU.Images16[name]; a != nil && b != nil {
					differ = max(differ, bakeMapDiffering(a.Pix, b.Pix, 8))
				}
				t.Logf("%s: %d of %d covered texels differ", name, differ, cpu.Covered)
				if float64(differ) > limit {
					t.Errorf("%s: %d of %d covered texels differ, more than %g%%", name, differ, cpu.Covered, 100*bakeGPUMaxDiffering)
				}
			}
		})
	}
}

// TestBakeMapsDeviceFallback checks that auto bakes on the CPU and records why where there is no hardware GPU, and that gpu fails there.
func TestBakeMapsDeviceFallback(t *testing.T) {
	old := rendercore.NewHardwareRenderer
	rendercore.NewHardwareRenderer = func(int, int, gpu.TextureFormat) (*gpu.HardwareRenderer, error) {
		return nil, gpu.Error{Code: gpu.ErrUnsupported, Message: "simulated machine without a GPU"}
	}
	oldCompute := rendercore.NewComputeRenderer
	rendercore.NewComputeRenderer = func() (*gpu.HardwareRenderer, error) {
		return nil, gpu.Error{Code: gpu.ErrUnsupported, Message: "simulated machine without a GPU"}
	}
	t.Cleanup(func() { rendercore.NewHardwareRenderer, rendercore.NewComputeRenderer = old, oldCompute })

	maps, err := ParseBakeMaps("normal,ao")
	if err != nil {
		t.Fatal(err)
	}
	bake := func(device string) (BakeMapsResult, error) {
		high, low := bakeTestScenes()
		return BakeMaps(high, low, BakeMapsOptions{Size: 64, Maps: maps, AOSamples: 8, Device: device})
	}
	cpu, err := bake(rendercore.DeviceCPU)
	if err != nil {
		t.Fatal(err)
	}
	auto, err := bake(rendercore.DeviceAuto)
	if err != nil {
		t.Fatal(err)
	}
	if auto.Device.Device != rendercore.DeviceCPU || auto.Device.Fallback == "" {
		t.Fatalf("auto device %+v, want cpu with a fallback reason", auto.Device)
	}
	for _, name := range cpu.Maps {
		if !slices.Equal(cpu.Images[name].Pix, auto.Images[name].Pix) {
			t.Errorf("auto %s map differs from the cpu one", name)
		}
	}
	if _, err := bake(rendercore.DeviceGPU); !errors.Is(err, rendercore.ErrNoHardwareGPU) {
		t.Fatalf("gpu bake without a GPU: %v, want ErrNoHardwareGPU", err)
	}
	if _, err := bake("tpu"); err == nil {
		t.Fatal("unknown device accepted")
	}
}

// TestAOTracerGPUMatchesCPU traces the occlusion of points on a floor around a box and before a wall with each GPU traversal and the CPU. The CPU tracer gives TraceHitAO's values bit for bit; the GPU's agree but for a ray or two at a few points, where a ray grazes an edge.
func TestAOTracerGPUMatchesCPU(t *testing.T) {
	var tris [][3][3]float64
	quad := func(a, b, c, d [3]float64) { tris = append(tris, [3][3]float64{a, b, c}, [3][3]float64{a, c, d}) }
	quad([3]float64{-2, 0, -2}, [3]float64{-2, 0, 2}, [3]float64{2, 0, 2}, [3]float64{2, 0, -2})
	quad([3]float64{-2, 0, -1.5}, [3]float64{2, 0, -1.5}, [3]float64{2, 2, -1.5}, [3]float64{-2, 2, -1.5})
	lo, hi := [3]float64{-0.5, 0, -0.5}, [3]float64{0.5, 1, 0.5}
	corner := func(i int) [3]float64 {
		return [3]float64{[2]float64{lo[0], hi[0]}[i&1], [2]float64{lo[1], hi[1]}[i>>1&1], [2]float64{lo[2], hi[2]}[i>>2&1]}
	}
	for _, f := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		quad(corner(f[0]), corner(f[1]), corner(f[2]), corner(f[3]))
	}
	bvh := NewTriangleBVH(tris)
	if len(bvh.Tris) != len(tris) {
		t.Fatalf("NewTriangleBVH kept %d of %d triangles", len(bvh.Tris), len(tris))
	}

	const side, samples = 48, 32
	up := [3]float64{0, 1, 0}
	var points [][3]float64
	for z := range side {
		for x := range side {
			p := [3]float64{-1.9 + 3.8*float64(x)/side, 0, -1.4 + 3.3*float64(z)/side}
			if math.Abs(p[0]) > 0.52 || math.Abs(p[2]) > 0.52 {
				points = append(points, p)
			}
		}
	}
	trace := func(tr *AOTracer) (hit []float64, occluded []int) {
		hit, occluded = make([]float64, len(points)), make([]int, len(points))
		dirs := make([][][3]float64, len(points))
		for i := range points {
			rng := rand.New(rand.NewPCG(uint64(i), 3))
			for range samples {
				d := [3]float64{2*rng.Float64() - 1, rng.Float64(), 2*rng.Float64() - 1}
				l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
				dirs[i] = append(dirs[i], [3]float64{d[0] / l, d[1] / l, d[2] / l})
			}
		}
		if err := tr.Each(t.Context(), len(points), func(i int, trace AOTrace) {
			hit[i] = trace.HitAO(points[i], up, up, 2, 1e-4, samples, i, 0, 0)
			occluded[i] = trace.Occluded([3]float64{points[i][0], 1e-4, points[i][2]}, dirs[i], 1e-6, 3)
		}); err != nil {
			t.Fatal(err)
		}
		return hit, occluded
	}

	cpuHit, cpuOcc := trace(CPUAOTracer(bvh))
	for i, p := range points {
		if want := TraceHitAO(bvh, p, up, up, 2, 1e-4, samples, i, 0, 0); cpuHit[i] != want {
			t.Fatalf("point %d: CPU tracer gives %v, TraceHitAO %v", i, cpuHit[i], want)
		}
	}
	shaded := 0
	for _, v := range cpuHit {
		if v < 1 {
			shaded++
		}
	}
	if shaded < len(points)/4 {
		t.Fatalf("only %d of %d points are occluded at all: the scene tests too little", shaded, len(points))
	}

	for _, tv := range bakeTraversals {
		t.Run(tv.name, func(t *testing.T) {
			old := bakeRayQuery
			bakeRayQuery = tv.rayQuery
			t.Cleanup(func() { bakeRayQuery = old })
			tr, err := OpenAOTracer(rendercore.DeviceAuto, bvh)
			if err != nil {
				t.Fatal(err)
			}
			defer tr.Close()
			if tr.g == nil {
				t.Skipf("no hardware GPU runs the bake traversal: %s", tr.Device.Fallback)
			}
			if tv.rayQuery && tr.g.rq == nil {
				t.Skipf("the %s GPU %q traces no ray queries", tr.Device.Backend, tr.Device.Adapter)
			}
			gpuHit, gpuOcc := trace(tr)
			differ, worst := 0, 0
			for i := range points {
				d := max(int(math.Round(math.Abs(gpuHit[i]-cpuHit[i])*samples)), abs(gpuOcc[i]-cpuOcc[i]))
				if d > 0 {
					differ++
					worst = max(worst, d)
				}
			}
			t.Logf("%d of %d points differ, by at most %d of %d rays", differ, len(points), worst, samples)
			if differ > len(points)/100 || worst > 2 {
				t.Errorf("%d of %d points differ from the CPU, by up to %d of %d rays; want at most 1%% by 2 rays", differ, len(points), worst, samples)
			}
		})
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
