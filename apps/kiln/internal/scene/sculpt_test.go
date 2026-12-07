package scene

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestBuildSculptMeshRandomClosed builds many random sculpts, as a fuzzer would, and requires every surface that comes out to be closed and manifold: BuildSculptMesh rejects one with open or non-manifold edges, which an oscillating checkerboard-face resolver or a grid clipping the surface produced.
func TestBuildSculptMeshRandomClosed(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	v3 := func() [3]float64 { return [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)} }
	shapes := []string{"sphere", "ellipsoid", "capsule", "box", "torus"}
	ops := []string{"union", "union", "subtract", "intersect"}
	built := 0
	for n := range 160 {
		doc := SculptDoc{
			Version:    SculptVersion,
			Resolution: []int{12, 16, 24, 32}[rng.IntN(4)],
			Smoothness: []float64{0, 0.01, 0.05, 0.1}[rng.IntN(4)],
		}
		if rng.Float64() < 0.3 {
			doc.Mirror = []string{"x", "y", "z"}[rng.IntN(3)]
		}
		for i := range 2 + rng.IntN(7) {
			p := SculptPrimitive{Shape: shapes[rng.IntN(len(shapes))], Op: "union"}
			if i > 0 {
				p.Op = ops[rng.IntN(len(ops))]
			}
			switch p.Shape {
			case "sphere":
				p.Pos, p.Radius = v3(), u(0.02, 0.6)
			case "ellipsoid":
				p.Pos, p.Radii = v3(), [3]float64{u(0.02, 0.6), u(0.02, 0.6), u(0.02, 0.6)}
			case "capsule":
				p.A, p.B, p.Radius, p.RadiusB = v3(), v3(), u(0.01, 0.3), u(0, 0.3)
			case "box":
				p.Pos, p.Size, p.Round = v3(), [3]float64{u(0.02, 1), u(0.02, 1), u(0.02, 1)}, u(0, 0.1)
			case "torus":
				p.Pos, p.Radius, p.TubeRadius = v3(), u(0.1, 0.6), u(0.01, 0.2)
			}
			doc.Primitives = append(doc.Primitives, p)
		}
		mesh, _, err := BuildSculptMesh(&doc, 0)
		switch {
		case err == nil:
			built++
			if b, nm := countOpenEdges(mesh.Indices); b != 0 || nm != 0 {
				t.Errorf("sculpt %d: %d boundary and %d non-manifold edges", n, b, nm)
			}
		case strings.Contains(err.Error(), "empty surface"), strings.Contains(err.Error(), "zero triangles"):
			// Subtract and intersect can legitimately leave nothing.
		default:
			t.Errorf("sculpt %d (%+v): %v", n, doc, err)
		}
	}
	if built < 60 {
		t.Errorf("only %d of 160 random sculpts built a surface, too few to exercise extraction", built)
	}
}

// paintedSculpt is a two-material, three-colour sculpt: a skin body, a shell ellipsoid smooth-unioned onto it, a red mirrored leg with only a colour, and a painting subtract.
func paintedSculpt() *SculptDoc {
	rough := 0.25
	metal := 0.6
	return &SculptDoc{
		Version:    SculptVersion,
		Name:       "beetle",
		Resolution: 28,
		Smoothness: 0.12,
		Mirror:     "x",
		Color:      "#e0b090",
		Materials:  []SculptMaterial{{Name: "shell", Color: "#2b2b30", Roughness: &rough, Metallic: &metal}, {Name: "skin"}},
		Primitives: []SculptPrimitive{
			{Shape: "sphere", Pos: [3]float64{0, 0, 0.45}, Radius: 0.3, Material: "skin"},
			{Shape: "ellipsoid", Pos: [3]float64{0, 0, -0.1}, Radii: [3]float64{0.35, 0.28, 0.45}, Material: "shell"},
			{Shape: "capsule", A: [3]float64{0.3, -0.1, 0}, B: [3]float64{0.6, -0.4, 0}, Radius: 0.07, Color: "#c03020"},
			{Shape: "sphere", Op: "subtract", Pos: [3]float64{0, 0.28, -0.1}, Radius: 0.08, Color: "#2050c0"},
		},
	}
}

// TestSculptBlendWeights checks that Blend's weights are a partition of unity everywhere, that a point deep in one primitive belongs to it alone, and that a point on the plane between two equally near primitives is shared.
func TestSculptBlendWeights(t *testing.T) {
	doc := paintedSculpt()
	doc.Primitives = append(doc.Primitives, SculptPrimitive{Shape: "box", Op: "intersect", Size: [3]float64{3, 3, 3}, K: new(0.0), Material: "skin"})
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(3, 5))
	w := make([]float64, f.Primitives())
	mir := make([]bool, f.Primitives())
	for range 4000 {
		x, y, z := rng.Float64()*2-1, rng.Float64()*2-1, rng.Float64()*2-1
		for _, minK := range []float64{0, 0.3} {
			f.Blend(x, y, z, minK, w, mir)
			sum := 0.0
			for i, wi := range w {
				if wi < 0 || wi > 1 {
					t.Fatalf("Blend(%v, %v, %v) weight %d = %v, want within [0, 1]", x, y, z, i, wi)
				}
				sum += wi
			}
			if math.Abs(sum-1) > 1e-9 {
				t.Fatalf("Blend(%v, %v, %v, minK %v) weights %v sum to %v, want 1", x, y, z, minK, w, sum)
			}
		}
	}
	// Deep inside the skin sphere, far from the shell, the skin owns everything; the leg mirrors, so the -x copy reports its reflection.
	f.Blend(0, 0, 0.7, 0, w, mir)
	if w[0] != 1 {
		t.Errorf("weights deep in the skin sphere = %v, want all on primitive 0", w)
	}
	f.Blend(-0.5, -0.3, 0, 0, w, mir)
	if w[2] != 1 || !mir[2] {
		t.Errorf("weights in the mirrored leg = %v (mirrored %v), want all on primitive 2 from its reflection", w, mir)
	}
}

// TestSculptBlendBand checks that colour is a primitive's own far from any blend and moves strictly between two colours inside the band where two equal spheres meet.
func TestSculptBlendBand(t *testing.T) {
	doc := &SculptDoc{Version: SculptVersion, Smoothness: 0.2, Primitives: []SculptPrimitive{
		{Shape: "sphere", Pos: [3]float64{-0.3, 0, 0}, Radius: 0.4, Color: "#ff0000"},
		{Shape: "sphere", Pos: [3]float64{0.3, 0, 0}, Radius: 0.4, Color: "#0000ff"},
	}}
	f, err := CompileSculpt(doc, 24)
	if err != nil {
		t.Fatal(err)
	}
	w := make([]float64, 2)
	red := func(x float64) float64 {
		f.Blend(x, 0, 0, 0, w, nil)
		return w[0]
	}
	if r := red(-0.75); r != 1 {
		t.Errorf("red weight at the left sphere's far side = %v, want 1", r)
	}
	if r := red(0.75); r != 0 {
		t.Errorf("red weight at the right sphere's far side = %v, want 0", r)
	}
	if r := red(0); r != 0.5 {
		t.Errorf("red weight on the plane between equal spheres = %v, want 0.5", r)
	}
	prev := 2.0
	for x := -0.09; x <= 0.09; x += 0.03 {
		r := red(x)
		if r <= 0 || r >= 1 || r >= prev {
			t.Errorf("red weight at x = %v is %v, want strictly between 0 and 1 and falling (previous %v)", x, r, prev)
		}
		prev = r
	}

	// Painted on the extracted mesh, the far ends keep pure red and pure blue and the waist is a mix.
	sc, paint := paintSculpt(t, doc, 24)
	if !paint.VertexColors || len(paint.Materials) != 1 || paint.GLBMaterialNames != nil {
		t.Fatalf("paint = %+v, want vertex colours on one material with the exporter's names", paint)
	}
	p := sc.Built.Drawables[0].Parts[0]
	if p.Material.BaseColor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("base colour = %v, want white for COLOR_0 to multiply", p.Material.BaseColor)
	}
	var pureRed, pureBlue, mixed bool
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		switch {
		case pos.X < -0.6:
			pureRed = pureRed || c == math3d.Vec4{X: 1, W: 1}
		case pos.X > 0.6:
			pureBlue = pureBlue || c == math3d.Vec4{Z: 1, W: 1}
		case math.Abs(float64(pos.X)) < 0.03:
			mixed = mixed || (c.X > 0.2 && c.X < 0.8 && c.Z > 0.2 && c.Z < 0.8)
		}
	}
	if !pureRed || !pureBlue || !mixed {
		t.Errorf("painted colours: pure red %v, pure blue %v, mixed waist %v; want all", pureRed, pureBlue, mixed)
	}
}

// paintSculpt compiles, polygonises, wraps and paints doc the way kiln sculpt does with no modifiers.
func paintSculpt(t *testing.T, doc *SculptDoc, res int) (*Scene, SculptPaint) {
	t.Helper()
	f, err := CompileSculpt(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: mesh, Material: f.BaseMaterial()}})
	paint, err := PaintSculpt(sc, f, math3d.Mat4Identity(), true)
	if err != nil {
		t.Fatal(err)
	}
	return sc, paint
}

// TestPaintSculptSplitsMaterials checks that a two-material sculpt splits into one part per material, in list order, with each material's roughness and metallic, and that painting is deterministic.
func TestPaintSculptSplitsMaterials(t *testing.T) {
	doc := paintedSculpt()
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	whole, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc, paint := paintSculpt(t, doc, 0)
	wantNames := []string{"default", "shell", "skin"}
	var names []string
	total := 0
	for _, m := range paint.Materials {
		names = append(names, m.Name)
		total += m.Triangles
	}
	if !slices.Equal(names, wantNames) || total != len(whole.Indices)/3 || !paint.VertexColors {
		t.Fatalf("paint = %+v, want materials %v covering all %d triangles, with vertex colours", paint, wantNames, len(whole.Indices)/3)
	}
	if !slices.Equal(paint.GLBMaterialNames, []string{"beetle_default", "beetle_shell", "beetle_skin"}) {
		t.Errorf("GLB material names = %v", paint.GLBMaterialNames)
	}
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 3 || sc.Built.Meshes != 3 || sc.Built.Materials != 3 {
		t.Fatalf("got %d parts (%d meshes, %d materials), want 3", len(parts), sc.Built.Meshes, sc.Built.Materials)
	}
	for i, p := range parts {
		if p.MeshID != uint32(i+1) || p.MaterialID != uint32(i+1) {
			t.Errorf("part %d ids = %d/%d, want %d", i, p.MeshID, p.MaterialID, i+1)
		}
		if len(p.Mesh.Indices)/3 != paint.Materials[i].Triangles || len(p.VertexColors) != len(p.Mesh.Positions) || len(p.Mesh.Normals) != len(p.Mesh.Positions) {
			t.Errorf("part %d: %d triangles, %d colours, %d normals for %d vertices", i, len(p.Mesh.Indices)/3, len(p.VertexColors), len(p.Mesh.Normals), len(p.Mesh.Positions))
		}
		for _, ix := range p.Mesh.Indices {
			if int(ix) >= len(p.Mesh.Positions) {
				t.Fatalf("part %d index %d out of range", i, ix)
			}
		}
	}
	if parts[1].Material.Roughness != 0.25 || parts[1].Material.Metallic != 0.6 || parts[2].Material.Roughness != 0.55 || parts[0].Material.Metallic != 0 {
		t.Errorf("materials = %+v / %+v / %+v, want shell 0.25/0.6 and the rest the document's 0.55/0", parts[0].Material, parts[1].Material, parts[2].Material)
	}
	sc2, paint2 := paintSculpt(t, doc, 0)
	for i := range parts {
		p, q := parts[i], sc2.Built.Drawables[0].Parts[i]
		if !slices.Equal(p.VertexColors, q.VertexColors) || !slices.Equal(p.Mesh.Indices, q.Mesh.Indices) || !slices.Equal(p.Mesh.Positions, q.Mesh.Positions) {
			t.Errorf("part %d differs between runs", i)
		}
	}
	if !slices.Equal(paint.Materials, paint2.Materials) {
		t.Errorf("paint differs between runs: %+v vs %+v", paint.Materials, paint2.Materials)
	}
}

// TestPaintSculptUnsplit checks that painting without a split, as kiln sculpt does for .obj and .stl, keeps the whole mesh as one part with its shared vertices (so it stays closed by index along the material seams) while still reporting every material's triangles.
func TestPaintSculptUnsplit(t *testing.T) {
	doc := paintedSculpt()
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	whole, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := WrapSculptAsScene(doc.Name, []scenemodel.Part{{Mesh: whole, Material: f.BaseMaterial()}})
	paint, err := PaintSculpt(sc, f, math3d.Mat4Identity(), false)
	if err != nil {
		t.Fatal(err)
	}
	_, split := paintSculpt(t, doc, 0)
	if !slices.Equal(paint.Materials, split.Materials) || paint.GLBMaterialNames != nil || !paint.VertexColors {
		t.Fatalf("unsplit paint = %+v, want the split's materials %+v, no glTF names and vertex colours", paint, split.Materials)
	}
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 1 || len(parts[0].Mesh.Positions) != len(whole.Positions) || !slices.Equal(parts[0].Mesh.Indices, whole.Indices) {
		t.Fatalf("got %d parts, want the extracted mesh as one part", len(parts))
	}
	// Count edges by vertex index: a closed mesh uses every edge exactly twice.
	edges := map[[2]uint32]int{}
	idx := parts[0].Mesh.Indices
	for t3 := 0; t3 < len(idx); t3 += 3 {
		for k := range 3 {
			a, b := idx[t3+k], idx[t3+(k+1)%3]
			edges[[2]uint32{min(a, b), max(a, b)}]++
		}
	}
	for e, n := range edges {
		if n != 2 {
			t.Fatalf("edge %v is used %d times by index, want 2", e, n)
		}
	}
}

// TestSculptDefaultMaterialReference checks that `material: default` on a primitive names the document's own material, the same as leaving the key out.
func TestSculptDefaultMaterialReference(t *testing.T) {
	doc := paintedSculpt()
	doc.Primitives[0].Material = "default"
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if f.prims[0].mat != 0 || f.materials[0].name != SculptDefaultMaterialName {
		t.Errorf("primitive 0 uses material %d (%q), want the document's material 0", f.prims[0].mat, f.materials[f.prims[0].mat].name)
	}
}

// TestSculptMaterialErrors checks each material and colour mistake is a *SculptFieldError naming its key.
func TestSculptMaterialErrors(t *testing.T) {
	two := 2.0
	for _, c := range []struct {
		name  string
		edit  func(d *SculptDoc)
		field string
	}{
		{"unknown material", func(d *SculptDoc) { d.Primitives[1].Material = "chitin" }, "primitives[1].material"},
		{"duplicate material", func(d *SculptDoc) { d.Materials[1].Name = "shell" }, "materials[1].name"},
		{"reserved material name", func(d *SculptDoc) { d.Materials[1].Name = " default " }, "materials[1].name"},
		{"empty material name", func(d *SculptDoc) { d.Materials[0].Name = " " }, "materials[0].name"},
		{"bad material colour", func(d *SculptDoc) { d.Materials[0].Color = "#12345" }, "materials[0].color"},
		{"material roughness", func(d *SculptDoc) { d.Materials[1].Roughness = &two }, "materials[1].roughness"},
		{"bad primitive colour", func(d *SculptDoc) { d.Primitives[2].Color = "red" }, "primitives[2].color"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := paintedSculpt()
			c.edit(doc)
			_, err := CompileSculpt(doc, 0)
			var fe *SculptFieldError
			if !errors.As(err, &fe) || fe.Field != c.field {
				t.Errorf("error = %v, want a field error on %s", err, c.field)
			}
		})
	}
}
