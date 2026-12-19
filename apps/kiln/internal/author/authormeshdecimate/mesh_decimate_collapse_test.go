package authormeshdecimate

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdcmMesh(b *scenemodel.Built) *render3d.Mesh { return &b.Drawables[0].Parts[0].Mesh }

func mdcmMirrorDefect(m *render3d.Mesh, axis int) float64 {
	worst := 0.0
	for _, p := range m.Positions {
		q := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		q[axis] = -q[axis]
		best := math.Inf(1)
		for _, o := range m.Positions {
			d := max(math.Abs(float64(o.X)-q[0]), math.Abs(float64(o.Y)-q[1]), math.Abs(float64(o.Z)-q[2]))
			best = min(best, d)
		}
		worst = max(worst, best)
	}
	return worst
}

// mdcmBuildMirrorSphere builds a latitude-longitude sphere whose x < 0 half is the exact mirror image of its x > 0 half, triangles included.
func mdcmBuildMirrorSphere(rings, cols int) *scenemodel.Built {
	b := mdcmBuildOpenGrid(1)
	m := &b.Drawables[0].Parts[0].Mesh
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	half := func(j, k int) uint32 { return uint32(j*(cols+1) + k) }
	for j := 0; j <= rings; j++ {
		phi := math.Pi * float64(j) / float64(rings)
		for k := 0; k <= cols; k++ {
			th := -math.Pi/2 + math.Pi*float64(k)/float64(cols)
			p := math3d.Vec3{X: float32(math.Sin(phi) * math.Cos(th)), Y: float32(math.Cos(phi)), Z: float32(math.Sin(phi) * math.Sin(th))}
			if k == 0 || k == cols || j == 0 || j == rings {
				p.X = 0
			}
			pos = append(pos, p)
			nrm = append(nrm, p.Norm())
			uvs = append(uvs, math3d.Vec2{X: float32(k) / float32(cols), Y: float32(j) / float32(rings)})
		}
	}
	mirror := func(j, k int) uint32 {
		if k == 0 || k == cols {
			return half(j, k)
		}
		return uint32((rings+1)*(cols+1) + j*(cols-1) + k - 1)
	}
	for j := 0; j <= rings; j++ {
		for k := 1; k < cols; k++ {
			p := pos[half(j, k)]
			p.X = -p.X
			pos = append(pos, p)
			nrm = append(nrm, p.Norm())
			uvs = append(uvs, uvs[half(j, k)])
		}
	}
	var idx []uint32
	for j := range rings {
		for k := range cols {
			a, bb, c, d := half(j, k), half(j, k+1), half(j+1, k), half(j+1, k+1)
			idx = append(idx, a, c, bb, bb, c, d)
			a, bb, c, d = mirror(j, k), mirror(j, k+1), mirror(j+1, k), mirror(j+1, k+1)
			idx = append(idx, a, bb, c, bb, d, c)
		}
	}
	*m = render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
	return b
}

func TestMeshDecimateSymmetry(t *testing.T) {
	b := mdcmBuildMirrorSphere(12, 12)
	if d := mdcmMirrorDefect(mdcmMesh(b), 0); d > 1e-6 {
		t.Fatalf("test sphere is not mirror-symmetric: %g", d)
	}
	opts := DefaultMeshDecimateOptions()
	opts.Ratio = 0.3
	opts.Symmetry = "x"
	rep, err := DecimateMeshBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.TrianglesAfter >= rep.TrianglesBefore/2 {
		t.Fatalf("-symmetry x barely decimated: %d -> %d", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if d := mdcmMirrorDefect(mdcmMesh(b), 0); d > 1e-5 {
		t.Fatalf("-symmetry x: a vertex is %g from any mirror image", d)
	}

	// Without -symmetry the same decimation breaks the mirror, so the check above measures the option.
	b = mdcmBuildMirrorSphere(12, 12)
	opts.Symmetry = ""
	if _, err := DecimateMeshBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	if d := mdcmMirrorDefect(mdcmMesh(b), 0); d <= 1e-5 {
		t.Fatalf("plain decimation stayed symmetric (%g); the symmetry test proves nothing", d)
	}
}

// mdcmWeightTop marks the vertices above z = 0 with red, the colour channel -vgroup color:r reads.
func mdcmWeightTop(b *scenemodel.Built) {
	p := &b.Drawables[0].Parts[0]
	p.VertexColors = make([]math3d.Vec4, len(p.Mesh.Positions))
	for i, pos := range p.Mesh.Positions {
		if pos.Z > 0 {
			p.VertexColors[i] = math3d.Vec4{X: 1, W: 1}
		} else {
			p.VertexColors[i] = math3d.Vec4{W: 1}
		}
	}
}

func mdcmTopTriangles(m *render3d.Mesh) int {
	n := 0
	for i := 0; i+2 < len(m.Indices); i += 3 {
		if m.Positions[m.Indices[i]].Z+m.Positions[m.Indices[i+1]].Z+m.Positions[m.Indices[i+2]].Z > 0 {
			n++
		}
	}
	return n
}

func TestMeshDecimateVGroup(t *testing.T) {
	run := func(vgroup string, invert bool) (top, total int) {
		b := mdcmBuildSubdivSphere(t, 2)
		mdcmWeightTop(b)
		opts := DefaultMeshDecimateOptions()
		opts.Ratio = 0.4
		opts.VGroup = vgroup
		opts.VGroupFactor = 10
		opts.InvertVGroup = invert
		rep, err := DecimateMeshBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		return mdcmTopTriangles(mdcmMesh(b)), rep.TrianglesAfter
	}
	plainTop, plainTotal := run("", false)
	top, total := run("color:r", false)
	invTop, _ := run("color:r", true)
	if total != plainTotal {
		t.Fatalf("vertex group changed the budget: %d vs %d triangles", total, plainTotal)
	}
	if top <= plainTop {
		t.Fatalf("weighted top kept %d triangles, unweighted %d", top, plainTop)
	}
	if invTop >= plainTop {
		t.Fatalf("-invert-vgroup top kept %d triangles, unweighted %d", invTop, plainTop)
	}

	b := mdcmBuildSubdivSphere(t, 1)
	opts := DefaultMeshDecimateOptions()
	opts.VGroup = "joint:missing"
	if _, err := DecimateMeshBuilt(b, opts); err == nil {
		t.Fatal("expected an error for a joint no skin has")
	}
}

// mdcmUVDistortion is the largest distance between the UV a decimated mesh carries, at its vertices and triangle centroids, and the UV of the nearest point of the original surface; a corner left with another island's UV shows as a spike.
func mdcmUVDistortion(orig, dec *render3d.Mesh) float64 {
	type sample struct {
		p  [3]float64
		uv [2]float64
	}
	var samples []sample
	for i := 0; i+2 < len(dec.Indices); i += 3 {
		var c sample
		for k := range 3 {
			v := dec.Indices[i+k]
			p, uv := mdcmV(dec.Positions[v]), dec.UVs[v]
			samples = append(samples, sample{p, [2]float64{float64(uv.X), float64(uv.Y)}})
			for a := range 3 {
				c.p[a] += p[a] / 3
			}
			c.uv[0] += float64(uv.X) / 3
			c.uv[1] += float64(uv.Y) / 3
		}
		samples = append(samples, c)
	}
	worst := 0.0
	for _, s := range samples {
		bestD, bestE := math.Inf(1), math.Inf(1)
		for i := 0; i+2 < len(orig.Indices); i += 3 {
			i0, i1, i2 := orig.Indices[i], orig.Indices[i+1], orig.Indices[i+2]
			q, w := mdcmClosestOnTri(s.p, mdcmV(orig.Positions[i0]), mdcmV(orig.Positions[i1]), mdcmV(orig.Positions[i2]))
			d := math.Sqrt((q[0]-s.p[0])*(q[0]-s.p[0]) + (q[1]-s.p[1])*(q[1]-s.p[1]) + (q[2]-s.p[2])*(q[2]-s.p[2]))
			u0, u1, u2 := orig.UVs[i0], orig.UVs[i1], orig.UVs[i2]
			u := w[0]*float64(u0.X) + w[1]*float64(u1.X) + w[2]*float64(u2.X)
			v := w[0]*float64(u0.Y) + w[1]*float64(u1.Y) + w[2]*float64(u2.Y)
			e := math.Hypot(u-s.uv[0], v-s.uv[1])
			switch {
			case d < bestD-1e-6:
				bestD, bestE = d, e
			case d <= bestD+1e-6:
				bestD, bestE = min(bestD, d), min(bestE, e)
			}
		}
		worst = max(worst, bestE)
	}
	return worst
}

// mdcmClosestOnTri returns the point of triangle abc closest to p and its barycentric weights.
func mdcmClosestOnTri(p, a, b, c [3]float64) ([3]float64, [3]float64) {
	sub := func(x, y [3]float64) [3]float64 { return [3]float64{x[0] - y[0], x[1] - y[1], x[2] - y[2]} }
	dot := func(x, y [3]float64) float64 { return x[0]*y[0] + x[1]*y[1] + x[2]*y[2] }
	at := func(w [3]float64) ([3]float64, [3]float64) {
		return [3]float64{w[0]*a[0] + w[1]*b[0] + w[2]*c[0], w[0]*a[1] + w[1]*b[1] + w[2]*c[1], w[0]*a[2] + w[1]*b[2] + w[2]*c[2]}, w
	}
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return at([3]float64{1, 0, 0})
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return at([3]float64{0, 1, 0})
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return at([3]float64{1 - v, v, 0})
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return at([3]float64{0, 0, 1})
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return at([3]float64{1 - w, 0, w})
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return at([3]float64{0, 1 - w, w})
	}
	den := 1 / (va + vb + vc)
	v, w := vb*den, vc*den
	return at([3]float64{1 - v - w, v, w})
}

func mdcmV(p math3d.Vec3) [3]float64 { return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} }

// mdcmSeamPositions returns the positions whose vertices carry more than one UV.
func mdcmSeamPositions(m *render3d.Mesh) map[mdcmPosKey]bool {
	uvs := map[mdcmPosKey]math3d.Vec2{}
	seam := map[mdcmPosKey]bool{}
	for i, p := range m.Positions {
		k := mdcmQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if uv, ok := uvs[k]; ok && uv != m.UVs[i] {
			seam[k] = true
		}
		uvs[k] = m.UVs[i]
	}
	return seam
}

func TestMeshDecimateAttributeAwareSeams(t *testing.T) {
	orig := *mdcmMesh(mdcmBuildSubdivSphere(t, 2))
	run := func(attrWeight float64, allowSeams bool) (*render3d.Mesh, MeshDecimateReport, map[mdcmPosKey]bool) {
		b := mdcmBuildSubdivSphere(t, 2)
		seams := mdcmSeamPositions(mdcmMesh(b))
		opts := DefaultMeshDecimateOptions()
		opts.Ratio = 0.35
		opts.AttrWeight = attrWeight
		opts.AllowSeams = allowSeams
		rep, err := DecimateMeshBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		return mdcmMesh(b), rep, seams
	}
	geo, _, seams := run(0, false)
	attr, rep, _ := run(1, false)
	if len(seams) == 0 {
		t.Fatal("test sphere has no UV seams")
	}
	if rep.LockedVertices < len(seams) {
		t.Fatalf("locked %d vertices, the mesh has %d seam positions", rep.LockedVertices, len(seams))
	}
	if rep.TrianglesAfter >= rep.TrianglesBefore*7/10 {
		t.Fatalf("attribute-aware decimation barely ran: %d -> %d", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	kept := mdcmSeamPositions(attr)
	for k := range seams {
		if !kept[k] {
			t.Fatalf("seam vertex at %v did not survive attribute-aware decimation", k)
		}
	}
	gs, as := mdcmUVDistortion(&orig, geo), mdcmUVDistortion(&orig, attr)
	t.Logf("max UV distortion: geometry-only %.4f, attribute-aware %.4f", gs, as)
	if as >= 0.5*gs {
		t.Fatalf("attribute-aware max UV distortion %.4f is not well below geometry-only %.4f", as, gs)
	}

	allowed, _, _ := run(1, true)
	if len(mdcmSeamPositions(allowed)) >= len(seams) {
		t.Fatalf("-allow-seams kept every seam vertex; the lock is not what preserves them")
	}
}

// mdcmBuildTwoMaterialGrid builds two grids meeting at x = 0, each its own part with its own material.
func mdcmBuildTwoMaterialGrid() *scenemodel.Built {
	b := mdcmBuildOpenGrid(8)
	right := mdcmBuildOpenGrid(8).Drawables[0].Parts[0]
	left := &b.Drawables[0].Parts[0]
	for i := range left.Mesh.Positions {
		left.Mesh.Positions[i].X = (left.Mesh.Positions[i].X - 1) / 2
		// A gentle bulge gives the collapse a geometric cost to rank by.
		p := left.Mesh.Positions[i]
		left.Mesh.Positions[i].Z = 0.1 * float32(math.Cos(float64(p.X*3))*math.Cos(float64(p.Y*2)))
	}
	for i := range right.Mesh.Positions {
		right.Mesh.Positions[i].X = (right.Mesh.Positions[i].X + 1) / 2
		p := right.Mesh.Positions[i]
		right.Mesh.Positions[i].Z = 0.1 * float32(math.Cos(float64(p.X*3))*math.Cos(float64(p.Y*2)))
	}
	right.MaterialID = 1
	right.Material.Name = "right_mat"
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, right)
	b.Materials = 2
	return b
}

func mdcmBorderPositions(m *render3d.Mesh) map[mdcmPosKey]bool {
	out := map[mdcmPosKey]bool{}
	for _, p := range m.Positions {
		if p.X == 0 {
			out[mdcmQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))] = true
		}
	}
	return out
}

func TestMeshDecimateMaterialBorders(t *testing.T) {
	run := func(attrWeight float64) (left, right map[mdcmPosKey]bool, b *scenemodel.Built) {
		b = mdcmBuildTwoMaterialGrid()
		opts := DefaultMeshDecimateOptions()
		opts.Ratio = 0.2
		opts.PreserveBorders = false
		opts.AttrWeight = attrWeight
		if _, err := DecimateMeshBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		return mdcmBorderPositions(&b.Drawables[0].Parts[0].Mesh), mdcmBorderPositions(&b.Drawables[0].Parts[1].Mesh), b
	}
	want := mdcmBorderPositions(&mdcmBuildTwoMaterialGrid().Drawables[0].Parts[0].Mesh)
	left, right, _ := run(1)
	for k := range want {
		if !left[k] || !right[k] {
			t.Fatalf("material border vertex %v lost (left %v, right %v)", k, left[k], right[k])
		}
	}
	geoLeft, _, _ := run(0)
	if len(geoLeft) >= len(want) {
		t.Fatalf("geometry-only decimation kept all %d border vertices; the test proves nothing", len(want))
	}
}

func TestMeshDecimateCollapseDeterminismAndDefaults(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sphere.glb")
	b := mdcmBuildSubdivSphere(t, 2)
	mdcmWeightTop(b)
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	decimate := func(name string, opts MeshDecimateOptions) []byte {
		out := filepath.Join(dir, name)
		if _, err := DecimateMeshGLB(in, out, opts); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	all := DefaultMeshDecimateOptions()
	all.Ratio = 0.3
	all.Symmetry = "x"
	all.VGroup = "color:r"
	all.VGroupFactor = 4
	all.AttrWeight = 0.5
	if !bytes.Equal(decimate("a.glb", all), decimate("b.glb", all)) {
		t.Fatal("collapse options are not deterministic")
	}

	// A vertex group factor or inversion without a vertex group leaves the plain path alone.
	plain := DefaultMeshDecimateOptions()
	idle := plain
	idle.VGroupFactor = 7
	idle.InvertVGroup = true
	if !bytes.Equal(decimate("plain.glb", plain), decimate("idle.glb", idle)) {
		t.Fatal("unset collapse options changed the output")
	}
}

func TestMeshDecimateCollapseInvalidOptions(t *testing.T) {
	for name, mut := range map[string]func(*MeshDecimateOptions){
		"symmetry":       func(o *MeshDecimateOptions) { o.Symmetry = "w" },
		"vgroup":         func(o *MeshDecimateOptions) { o.VGroup = "bone:spine" },
		"vgroup channel": func(o *MeshDecimateOptions) { o.VGroup = "color:q" },
		"factor":         func(o *MeshDecimateOptions) { o.VGroupFactor = -1 },
		"factor nan":     func(o *MeshDecimateOptions) { o.VGroupFactor = math.NaN() },
		"attr-weight":    func(o *MeshDecimateOptions) { o.AttrWeight = -0.5 },
		"allow-seams":    func(o *MeshDecimateOptions) { o.AllowSeams = true },
	} {
		opts := DefaultMeshDecimateOptions()
		mut(&opts)
		if _, err := DecimateMeshBuilt(mdcmBuildSubdivSphere(t, 1), opts); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
