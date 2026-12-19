package authorbuild

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// buildModTestScene is a row of `quads` separate unit quads along +x, two triangles each sharing an edge, with UVs and normals.
func buildModTestScene(quads int) *scenemodel.Built {
	m := render3d.Mesh{}
	for q := range quads {
		x := float32(q) * 2
		base := uint32(len(m.Positions))
		for _, c := range [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			m.Positions = append(m.Positions, math3d.Vec3{X: x + c[0], Y: c[1], Z: float32(q) * 0.1})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: c[0], Y: c[1]})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	b := mexpModBuildScene(scenemodel.Part{Mesh: m, Material: scenemodel.Material{Name: "brick", BaseColor: math3d.Vec4{X: 1, Y: 0.5, Z: 0.2, W: 1}}})
	b.Meshes, b.Materials = 1, 1
	return b
}

func buildModRun(t *testing.T, b *scenemodel.Built, opts BuildModOptions) *buildModResult {
	t.Helper()
	res, err := applyBuildMod(b, opts)
	if err != nil {
		t.Fatalf("applyBuildMod: %v", err)
	}
	return res
}

func buildModRanks(times []float64) []int {
	n := len(times)
	out := make([]int, n)
	for i, v := range times {
		out[i] = int(math.Round(v * float64(n-1)))
	}
	return out
}

func TestBuildModIndexAndReverse(t *testing.T) {
	opts := DefaultBuildModOptions()
	res := buildModRun(t, buildModTestScene(4), opts)
	if res.report.Faces != 8 || res.report.Islands != 4 || res.report.Pieces != 8 || res.report.Vertices != 24 {
		t.Fatalf("report counts = %+v", res.report)
	}
	for f, v := range res.faceTime {
		if want := float64(f) / 7; math.Abs(v-want) > 1e-12 {
			t.Fatalf("index order: face %d time %v, want %v", f, v, want)
		}
	}
	opts.Reverse = true
	rev := buildModRun(t, buildModTestScene(4), opts)
	for f, v := range rev.faceTime {
		if math.Abs(v-(1-res.faceTime[f])) > 1e-12 {
			t.Fatalf("reverse: face %d time %v, want %v", f, v, 1-res.faceTime[f])
		}
	}
}

func TestBuildModRandomPermutationAndSeed(t *testing.T) {
	opts := DefaultBuildModOptions()
	opts.Order, opts.Seed = "random", 7
	a := buildModRanks(buildModRun(t, buildModTestScene(10), opts).faceTime)
	b := buildModRanks(buildModRun(t, buildModTestScene(10), opts).faceTime)
	if !slices.Equal(a, b) {
		t.Fatalf("same seed gave %v and %v", a, b)
	}
	sorted := slices.Clone(a)
	slices.Sort(sorted)
	for i, r := range sorted {
		if r != i {
			t.Fatalf("random ranks %v are not a permutation", a)
		}
	}
	opts.Seed = 8
	c := buildModRanks(buildModRun(t, buildModTestScene(10), opts).faceTime)
	if slices.Equal(a, c) {
		t.Fatalf("seeds 7 and 8 gave the same order %v", a)
	}
	if identity := slices.Equal(a, sorted); identity {
		t.Fatalf("random order equals index order %v", a)
	}
}

func TestBuildModDistanceAndAxis(t *testing.T) {
	opts := DefaultBuildModOptions()
	opts.Order = "distance"
	from := [3]float64{7, 0.5, 0}
	opts.From = &from
	res := buildModRun(t, buildModTestScene(4), opts)
	type fd struct{ d, t float64 }
	var fs []fd
	fi := 0
	for _, pr := range res.prims {
		pos := pr.WorldPos
		for v := 0; v < len(pos); v += 3 {
			var c [3]float64
			for k := range 3 {
				c[k] = (pos[v][k] + pos[v+1][k] + pos[v+2][k]) / 3
			}
			fs = append(fs, fd{math.Sqrt(mexpModDistSq(c, from)), res.faceTime[fi]})
			fi++
		}
	}
	slices.SortFunc(fs, func(a, b fd) int {
		if a.d < b.d {
			return -1
		}
		if a.d > b.d {
			return 1
		}
		return 0
	})
	for i := 1; i < len(fs); i++ {
		if fs[i].t < fs[i-1].t {
			t.Fatalf("distance order not monotone: %+v", fs)
		}
	}
	if fs[0].t != 0 || fs[len(fs)-1].t != 1 {
		t.Fatalf("nearest/farthest times = %v/%v, want 0/1", fs[0].t, fs[len(fs)-1].t)
	}

	opts = DefaultBuildModOptions()
	opts.Order, opts.Axis, opts.Per = "axis", "-x", "island"
	ax := buildModRun(t, buildModTestScene(4), opts)
	// Islands sweep from +x to -x: the last quad builds first.
	if ax.faceTime[6] != 0 || ax.faceTime[0] != 1 {
		t.Fatalf("-x sweep times = %v", ax.faceTime)
	}
}

func TestBuildModPerIsland(t *testing.T) {
	opts := DefaultBuildModOptions()
	opts.Per, opts.Order, opts.Seed = "island", "random", 3
	res := buildModRun(t, buildModTestScene(5), opts)
	if res.report.Pieces != 5 || res.report.Islands != 5 {
		t.Fatalf("pieces=%d islands=%d, want 5", res.report.Pieces, res.report.Islands)
	}
	seen := map[float64]bool{}
	for f := 0; f < len(res.faceTime); f += 2 {
		if res.faceTime[f] != res.faceTime[f+1] {
			t.Fatalf("island faces %d and %d have times %v and %v", f, f+1, res.faceTime[f], res.faceTime[f+1])
		}
		seen[res.faceTime[f]] = true
	}
	if len(seen) != 5 {
		t.Fatalf("islands share times: %v", res.faceTime)
	}
}

// buildModPose returns part 0's positions at t seconds, adding the build targets at the schedule's weights.
func buildModPose(t *testing.T, b *scenemodel.Built, res *buildModResult, at float64) []math3d.Vec3 {
	t.Helper()
	d := b.Drawables[0]
	w := res.schedule.weightsAt(at)
	pos := slices.Clone(d.Parts[0].Mesh.Positions)
	for _, tg := range d.MorphTargets(0) {
		g, err := strconv.Atoi(strings.TrimPrefix(tg.Name, buildModTargetPrefix))
		if err != nil {
			t.Fatalf("target %q is not a build target", tg.Name)
		}
		for v := range pos {
			pos[v] = pos[v].Add(tg.Positions[v].Scale(w[g]))
		}
	}
	return pos
}

func TestBuildModAnimEndsAtInputAndStartsCollapsed(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		b := buildModTestScene(6)
		in := slices.Clone(b.Drawables[0].Parts[0].Mesh.Positions)
		inIdx := slices.Clone(b.Drawables[0].Parts[0].Mesh.Indices)
		opts := DefaultBuildModOptions()
		opts.Start, opts.Length, opts.MaxTargets, opts.Reverse = 10, 48, 5, reverse
		res := buildModRun(t, b, opts)
		if n := len(b.Drawables[0].MorphTargetNames()); n > opts.MaxTargets || n != res.report.MorphTargets || n != 5 {
			t.Fatalf("morph targets = %d (report %d), want 5 <= max", n, res.report.MorphTargets)
		}
		if res.report.StartTime != 10.0/24 || res.report.EndTime != 58.0/24 {
			t.Fatalf("time range = %v..%v", res.report.StartTime, res.report.EndTime)
		}
		built, hidden := res.report.EndTime, res.report.StartTime
		if reverse {
			built, hidden = hidden, built
		}
		full := buildModPose(t, b, res, built)
		for v, p := range full {
			want := in[inIdx[v]]
			if p.Sub(want).Len() > 1e-6 {
				t.Fatalf("reverse=%v built pose vertex %d = %v, want %v", reverse, v, p, want)
			}
		}
		gone := buildModPose(t, b, res, hidden)
		for f := 0; f < len(gone); f += 3 {
			c := in[inIdx[f]].Add(in[inIdx[f+1]]).Add(in[inIdx[f+2]]).Scale(1.0 / 3)
			for k := range 3 {
				if gone[f+k].Sub(c).Len() > 1e-6 {
					t.Fatalf("reverse=%v hidden pose face %d corner %d = %v, want centroid %v", reverse, f/3, k, gone[f+k], c)
				}
			}
		}
		if t0 := buildModPose(t, b, res, 0); !slices.Equal(t0, buildModPose(t, b, res, res.report.StartTime)) {
			t.Fatalf("reverse=%v pose before the start differs from the start", reverse)
		}
	}
}

func TestBuildModGrowScaleAndDrop(t *testing.T) {
	b := buildModTestScene(2)
	in := slices.Clone(b.Drawables[0].Parts[0].Mesh.Positions)
	opts := DefaultBuildModOptions()
	opts.Grow, opts.DropHeight = "drop", 2
	res := buildModRun(t, b, opts)
	idx := []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7}
	for v, p := range buildModPose(t, b, res, 0) {
		want := in[idx[v]].Add(math3d.Vec3{Y: 2})
		if p.Sub(want).Len() > 1e-6 {
			t.Fatalf("drop start vertex %d = %v, want %v", v, p, want)
		}
	}

	b = buildModTestScene(2)
	opts.Grow, opts.Per = "scale", "island"
	res = buildModRun(t, b, opts)
	for v, p := range buildModPose(t, b, res, 0) {
		q := float32(v / 6)
		want := math3d.Vec3{X: q*2 + 0.5, Y: 0.5, Z: q * 0.1}
		if p.Sub(want).Len() > 1e-6 {
			t.Fatalf("scale start vertex %d = %v, want island centre %v", v, p, want)
		}
	}
}

func TestBuildModAttributes(t *testing.T) {
	opts := DefaultBuildModOptions()
	opts.Anim, opts.Attr, opts.Order, opts.Seed = false, "uv1", "random", 4
	b := buildModTestScene(3)
	res := buildModRun(t, b, opts)
	m := b.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != 18 || len(m.UVs) != 18 || len(m.Normals) != 18 || b.Drawables[0].MorphTargetNames() != nil {
		t.Fatalf("uv1 split: %d uv2s, %d uvs, %d normals, targets %v", len(m.UV2s), len(m.UVs), len(m.Normals), b.Drawables[0].MorphTargetNames())
	}
	for v, uv := range m.UV2s {
		if float64(uv.X) != float64(float32(res.faceTime[v/3])) || uv.Y != 0 {
			t.Fatalf("uv1 vertex %d = %v, want face time %v", v, uv, res.faceTime[v/3])
		}
	}

	opts.Attr, opts.Anim = "alpha", true
	b = buildModTestScene(3)
	res = buildModRun(t, b, opts)
	p := b.Drawables[0].Parts[0]
	if len(p.VertexColors) != 18 || len(p.Mesh.UV2s) != 0 {
		t.Fatalf("alpha: %d colors, %d uv2s", len(p.VertexColors), len(p.Mesh.UV2s))
	}
	for v, c := range p.VertexColors {
		if c.X != 1 || c.Y != 1 || c.Z != 1 || float64(c.W) != float64(float32(res.faceTime[v/3])) {
			t.Fatalf("alpha vertex %d = %v, want white with face time %v", v, c, res.faceTime[v/3])
		}
	}
}

func TestBuildModGLBDeterministicWithClip(t *testing.T) {
	opts := DefaultBuildModOptions()
	opts.Order, opts.Seed, opts.Attr, opts.MaxTargets = "random", 11, "uv1", 4
	a, rep, err := BuildModGLB(buildModTestScene(4), opts)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := BuildModGLB(buildModTestScene(4), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("BuildModGLB is not deterministic")
	}
	if rep.MorphTargets != 4 || rep.Keys != 5 || rep.Clip != "build" {
		t.Fatalf("report = %+v", rep)
	}
	doc, err := gltf.Load(a, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "build" {
		t.Fatalf("animations = %+v", doc.Animations)
	}
}

func TestBuildModInvalidOptions(t *testing.T) {
	cases := map[string]func(*BuildModOptions){
		"nothing":  func(o *BuildModOptions) { o.Anim = false },
		"order":    func(o *BuildModOptions) { o.Order = "spiral" },
		"per":      func(o *BuildModOptions) { o.Per = "edge" },
		"attr":     func(o *BuildModOptions) { o.Attr = "uv7" },
		"grow":     func(o *BuildModOptions) { o.Grow = "melt" },
		"axis":     func(o *BuildModOptions) { o.Axis = "w" },
		"length":   func(o *BuildModOptions) { o.Length = 0 },
		"start":    func(o *BuildModOptions) { o.Start = -1 },
		"fps":      func(o *BuildModOptions) { o.FPS = math.NaN() },
		"targets":  func(o *BuildModOptions) { o.MaxTargets = 0 },
		"drop":     func(o *BuildModOptions) { o.Grow, o.DropHeight = "drop", 0 },
		"too many": func(o *BuildModOptions) { o.MaxTargets = MaxBuildModTargets + 1 },
	}
	for name, mut := range cases {
		opts := DefaultBuildModOptions()
		mut(&opts)
		if _, err := applyBuildMod(buildModTestScene(1), opts); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
