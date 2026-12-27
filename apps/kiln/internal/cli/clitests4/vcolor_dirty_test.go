package clitests4

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// dirtyvcStepMesh is a single stair step extruded along Z: a floor at y=0 for x<0, a riser at x=0 facing -X and a top at y=1 for x>0. The floor-riser edge is concave, the riser-top edge convex, and each face has its own vertices and UV island, so both edges are UV seams.
func dirtyvcStepMesh() render3d.Mesh {
	type seg struct {
		a, b math3d.Vec3
		n    math3d.Vec3
		uv0  float32
	}
	segs := []seg{
		{math3d.Vec3{X: -2}, math3d.Vec3{}, math3d.Vec3{Y: 1}, 0},
		{math3d.Vec3{}, math3d.Vec3{Y: 1}, math3d.Vec3{X: -1}, 0.34},
		{math3d.Vec3{Y: 1}, math3d.Vec3{X: 2, Y: 1}, math3d.Vec3{Y: 1}, 0.67},
	}
	const along, across = 4, 4
	var m render3d.Mesh
	for _, s := range segs {
		base := uint32(len(m.Positions))
		for j := 0; j <= across; j++ {
			z := float32(j) / across * 2
			for i := 0; i <= along; i++ {
				t := float32(i) / along
				p := math3d.Vec3{X: s.a.X + (s.b.X-s.a.X)*t, Y: s.a.Y + (s.b.Y-s.a.Y)*t, Z: z}
				m.Positions = append(m.Positions, p)
				m.Normals = append(m.Normals, s.n)
				m.UVs = append(m.UVs, math3d.Vec2{X: s.uv0 + 0.3*t, Y: 0.05 + 0.9*float32(j)/across})
			}
		}
		for j := range across {
			for i := range along {
				v0 := base + uint32(j*(along+1)+i)
				v1, v2, v3 := v0+1, v0+uint32(along+1)+1, v0+uint32(along+1)
				// Wind each quad so its face normal matches s.n.
				fn := dvcTestCross(dvcTestSub(m.Positions[v1], m.Positions[v0]), dvcTestSub(m.Positions[v2], m.Positions[v0]))
				if fn.X*s.n.X+fn.Y*s.n.Y+fn.Z*s.n.Z >= 0 {
					m.Indices = append(m.Indices, v0, v1, v2, v0, v2, v3)
				} else {
					m.Indices = append(m.Indices, v0, v2, v1, v0, v3, v2)
				}
			}
		}
	}
	return m
}

func dirtyvcPlaneMesh() render3d.Mesh {
	const n = 4
	var m render3d.Mesh
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(i), Z: float32(j)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i) / n, Y: float32(j) / n})
		}
	}
	for j := range n {
		for i := range n {
			v0 := uint32(j*(n+1) + i)
			m.Indices = append(m.Indices, v0, v0+uint32(n+1), v0+uint32(n+2), v0, v0+uint32(n+2), v0+1)
		}
	}
	return m
}

func dvcTestSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func dvcTestCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.Y*b.Z - a.Z*b.Y, Y: a.Z*b.X - a.X*b.Z, Z: a.X*b.Y - a.Y*b.X}
}

func runVColorDirty(t *testing.T, args ...string) authormeshcolorbake.DirtyVCReport {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"vcolor", "-bake", "dirty"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vcolor -bake dirty %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res clitexpack.VcolorResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil || res.Dirty == nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return *res.Dirty
}

func loadVColorPrim(t *testing.T, path string) gltf.Primitive {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.LoadFS(fstest.MapFS{"out.glb": {Data: data}}, "out.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("want one primitive, got %d meshes", len(doc.Meshes))
	}
	return doc.Meshes[0].Primitives[0]
}

// dvcToneAt returns the COLOR_0 red value of every vertex at p.
func dvcToneAt(prim gltf.Primitive, p math3d.Vec3) []float32 {
	var out []float32
	for i, q := range prim.Positions {
		if math.Abs(float64(q.X-p.X)) < 1e-5 && math.Abs(float64(q.Y-p.Y)) < 1e-5 && math.Abs(float64(q.Z-p.Z)) < 1e-5 {
			out = append(out, prim.Colors0[i].X)
		}
	}
	return out
}

func TestVColorDirtyFlatPlaneIsUniformMid(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "plane.glb")
	clitest3.WriteTestGLB(t, in, "plane", dirtyvcPlaneMesh(), nil)
	for _, normalize := range []string{"-normalize=true", "-normalize=false"} {
		out := filepath.Join(dir, "out.glb")
		res := runVColorDirty(t, in, "-o", out, normalize)
		if res.MinTone != 0.5 || res.MaxTone != 0.5 || math.Abs(res.MinAngle-90) > 1e-3 || math.Abs(res.MaxAngle-90) > 1e-3 {
			t.Fatalf("%s: flat plane report %+v, want tone 0.5 and 90 degrees", normalize, res)
		}
		for i, c := range loadVColorPrim(t, out).Colors0 {
			if math.Abs(float64(c.X)-0.5) > 1e-6 || c.X != c.Y || c.Y != c.Z {
				t.Fatalf("%s: vertex %d colour %v, want mid grey", normalize, i, c)
			}
		}
	}
}

func TestVColorDirtyConcaveDarkerAndSeamsWelded(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "step.glb")
	out := filepath.Join(dir, "out.glb")
	m := dirtyvcStepMesh()
	clitest3.WriteTestGLB(t, in, "step", m, nil)
	res := runVColorDirty(t, in, "-o", out, "-blur-iterations", "0")
	if res.Vertices != len(m.Positions) || res.WeldedVertices != len(m.Positions)-2*5 {
		t.Fatalf("vertices %d welded %d, want %d and %d", res.Vertices, res.WeldedVertices, len(m.Positions), len(m.Positions)-10)
	}
	prim := loadVColorPrim(t, out)
	inner := dvcToneAt(prim, math3d.Vec3{Z: 1})
	outer := dvcToneAt(prim, math3d.Vec3{Y: 1, Z: 1})
	flat := dvcToneAt(prim, math3d.Vec3{X: -1, Z: 1})
	if len(inner) != 2 || len(outer) != 2 || len(flat) != 1 {
		t.Fatalf("seam copies: inner %d outer %d flat %d", len(inner), len(outer), len(flat))
	}
	if !(inner[0] < flat[0] && flat[0] < outer[0]) {
		t.Fatalf("want concave %v < flat %v < convex %v", inner[0], flat[0], outer[0])
	}
	// Every pair of seam-split vertices shares one value.
	for i, p := range prim.Positions {
		for j := i + 1; j < len(prim.Positions); j++ {
			if prim.Positions[j] == p && prim.Colors0[i] != prim.Colors0[j] {
				t.Fatalf("seam vertices %d and %d at %v differ: %v vs %v", i, j, p, prim.Colors0[i], prim.Colors0[j])
			}
		}
	}

	// -dirt-only whitens the convex edge and keeps the crevice dark.
	res = runVColorDirty(t, in, "-o", out, "-blur-iterations", "0", "-dirt-only")
	prim = loadVColorPrim(t, out)
	if o := dvcToneAt(prim, math3d.Vec3{Y: 1, Z: 1}); o[0] != 1 {
		t.Fatalf("dirt-only convex tone %v, want 1", o[0])
	}
	if i := dvcToneAt(prim, math3d.Vec3{Z: 1}); i[0] >= 0.5 {
		t.Fatalf("dirt-only concave tone %v, want dark", i[0])
	}
}

func TestVColorDirtyBlurReducesVariance(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "step.glb")
	clitest3.WriteTestGLB(t, in, "step", dirtyvcStepMesh(), nil)
	variance := func(iter string) float64 {
		out := filepath.Join(dir, "blur"+iter+".glb")
		runVColorDirty(t, in, "-o", out, "-normalize=false", "-blur-iterations", iter)
		cs := loadVColorPrim(t, out).Colors0
		mean, sq := 0.0, 0.0
		for _, c := range cs {
			mean += float64(c.X)
		}
		mean /= float64(len(cs))
		for _, c := range cs {
			sq += (float64(c.X) - mean) * (float64(c.X) - mean)
		}
		return sq / float64(len(cs))
	}
	v0, v1, v5 := variance("0"), variance("1"), variance("5")
	if !(v0 > v1 && v1 > v5 && v5 > 0) {
		t.Fatalf("variance by blur passes 0/1/5 = %v %v %v, want strictly decreasing", v0, v1, v5)
	}
}

func TestVColorDirtyDeterministicMultiplyAttrAndBake(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "step.glb")
	m := dirtyvcStepMesh()
	vc := make([]math3d.Vec4, len(m.Positions))
	for i := range vc {
		vc[i] = math3d.Vec4{X: 1, Y: 0.5, Z: 0.25, W: 0.75}
	}
	clitest3.WriteTestGLB(t, in, "step", m, vc)

	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	pa, pb := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	runVColorDirty(t, in, "-o", a, "-png", pa, "-size", "64")
	runVColorDirty(t, in, "-o", b, "-png", pb, "-size", "64")
	for _, pair := range [][2]string{{a, b}, {pa, pb}} {
		x, _ := os.ReadFile(pair[0])
		y, _ := os.ReadFile(pair[1])
		if len(x) == 0 || !bytes.Equal(x, y) {
			t.Fatalf("%s and %s differ between identical runs", pair[0], pair[1])
		}
	}
	replaced := loadVColorPrim(t, a)
	if c := replaced.Colors0[0]; c.X != c.Y || c.W != 0.75 {
		t.Fatalf("replace colour %v, want grey keeping alpha 0.75", c)
	}

	f, err := os.Open(pa)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 64 {
		t.Fatalf("bake size %v", img.Bounds())
	}
	lo, hi := uint32(math.MaxUint32), uint32(0)
	for y := range 64 {
		for x := range 64 {
			r, _, _, _ := img.At(x, y).RGBA()
			lo, hi = min(lo, r), max(hi, r)
		}
	}
	if hi-lo < 0x4000 {
		t.Fatalf("bake has no contrast: %x-%x", lo, hi)
	}

	mul := filepath.Join(dir, "mul.glb")
	runVColorDirty(t, in, "-o", mul, "-blend", "multiply")
	mp := loadVColorPrim(t, mul)
	for i, c := range mp.Colors0 {
		tone := replaced.Colors0[i].X
		if math.Abs(float64(c.X-tone)) > 1e-6 || math.Abs(float64(c.Y-0.5*tone)) > 1e-6 || math.Abs(float64(c.Z-0.25*tone)) > 1e-6 || c.W != 0.75 {
			t.Fatalf("multiply vertex %d = %v, want %v x (1 0.5 0.25 0.75)", i, c, tone)
		}
	}

	attrOut := filepath.Join(dir, "attr.glb")
	res := runVColorDirty(t, in, "-o", attrOut, "-attr", "_DIRT")
	if res.Primitives != 1 {
		t.Fatalf("attr report %+v", res)
	}
	ap := loadVColorPrim(t, attrOut)
	for i, c := range ap.Colors0 {
		if c != vc[i] {
			t.Fatalf("-attr changed COLOR_0 at %d: %v", i, c)
		}
	}
	vals := readScalarAttr(t, attrOut, "_DIRT")
	if len(vals) != len(replaced.Colors0) {
		t.Fatalf("_DIRT has %d values, want %d", len(vals), len(replaced.Colors0))
	}
	for i, v := range vals {
		if math.Abs(float64(v-replaced.Colors0[i].X)) > 1e-6 {
			t.Fatalf("_DIRT[%d] = %v, COLOR_0 replace = %v", i, v, replaced.Colors0[i].X)
		}
	}
}

func readScalarAttr(t *testing.T, path, name string) []float32 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jl := binary.LittleEndian.Uint32(data[12:16])
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			BufferView, ByteOffset, ComponentType, Count int
			Type                                         string
		} `json:"accessors"`
		BufferViews []struct{ ByteOffset, ByteStride int } `json:"bufferViews"`
	}
	if err := json.Unmarshal(data[20:20+jl], &doc); err != nil {
		t.Fatal(err)
	}
	bin := data[20+jl+8:]
	ai, ok := doc.Meshes[0].Primitives[0].Attributes[name]
	if !ok {
		t.Fatalf("no %s attribute", name)
	}
	acc := doc.Accessors[ai]
	if acc.ComponentType != 5126 || acc.Type != "SCALAR" {
		t.Fatalf("%s accessor %+v", name, acc)
	}
	off := doc.BufferViews[acc.BufferView].ByteOffset + acc.ByteOffset
	out := make([]float32, acc.Count)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(bin[off+4*i:]))
	}
	return out
}

func TestVColorDirtyUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "plane.glb")
	clitest3.WriteTestGLB(t, in, "plane", dirtyvcPlaneMesh(), nil)
	out := filepath.Join(dir, "out.glb")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{in, "-o", filepath.Join(dir, "x.obj"), "-attr", "_DIRT"}, ".glb"},
		{[]string{in, "-o", out, "-blur-strength", "0"}, "-blur-strength"},
		{[]string{in, "-o", out, "-blur-iterations", "41"}, "-blur-iterations"},
		{[]string{in, "-o", out, "-clean-angle", "200"}, "-clean-angle"},
		{[]string{in, "-o", out, "-dirt-angle", "90", "-clean-angle", "45"}, "below -clean-angle"},
		{[]string{in, "-o", out, "-attr", "DIRT"}, "underscore"},
		{[]string{in, "-o", out, "-attr", "_DIRT", "-blend", "multiply"}, "-blend"},
		{[]string{in, "-o", out, "-size", "256"}, "-png"},
		{[]string{in, "-o", out, "-png", filepath.Join(dir, "m.jpg")}, ".png"},
		{[]string{in, "-o", out, "-png", filepath.Join(dir, "m.png"), "-size", "4"}, "-size"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"vcolor", "-bake", "dirty"}, c.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%v: exit=%d stderr=%q, want usage error mentioning %q", c.args, code, stderr.String(), c.want)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"vcolor", in, "-bake", "curvature", "-dirt-only", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("-dirt-only without the dirty field: exit %d, want %d", code, clicore.ExitUsage)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("usage errors wrote %s", out)
	}
}
